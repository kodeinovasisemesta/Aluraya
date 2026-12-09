package emr

import (
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"testing"
	"time"
)

func TestAcuteAssessmentUsesPublishedManualProtocol(t *testing.T) {
	id := "01a20957-65bb-4b53-b65a-16bca54e142c"
	hash := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	body := `{"purpose":"emergency_triage","levels":[{"code":"SYN_A","label":"Synthetic level A"}]}`
	protocol := func() json.RawMessage {
		b, _ := json.Marshal(map[string]any{"id": id, "content_hash": hash, "content_type": "application/json", "body": body})
		return b
	}
	service := New(nil, Ports{ResolveTemplate: func(context.Context, *gorm.DB, string, string) (json.RawMessage, error) { return protocol(), nil }})
	newContent := func() Content {
		return Content{Assessment: "Synthetic observed assessment", Triage: &TriageAssessment{ProtocolDocumentID: id, ProtocolHash: hash, LevelCode: "SYN_A", Source: "manual_clinician", ProtocolSnapshot: json.RawMessage(`{"client":"untrusted"}`)}}
	}
	c := newContent()
	if e := service.validateAcuteContent(context.Background(), nil, "facility", "assessment", &c); e != nil {
		t.Fatal(e)
	}
	if string(c.Triage.ProtocolSnapshot) != string(protocol()) {
		t.Fatal("client-controlled protocol snapshot was retained")
	}
	for _, mutate := range []func(*Content){func(c *Content) { c.Triage.LevelCode = "SYN_UNKNOWN" }, func(c *Content) { c.Triage.Source = "automatic_score" }, func(c *Content) {
		c.Triage.ProtocolHash = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	}} {
		c := newContent()
		mutate(&c)
		if e := service.validateAcuteContent(context.Background(), nil, "facility", "assessment", &c); e == nil {
			t.Fatal("unapproved source/level/hash accepted")
		}
	}
	c = newContent()
	if e := service.validateAcuteContent(context.Background(), nil, "facility", "soap", &c); e == nil {
		t.Fatal("triage attached to wrong document kind")
	}
	body = `{"purpose":"emergency_triage","levels":[{"code":"SYN_A","label":"A"},{"code":"SYN_A","label":"duplicate"}]}`
	c = newContent()
	if e := service.validateAcuteContent(context.Background(), nil, "facility", "assessment", &c); e == nil {
		t.Fatal("ambiguous duplicate protocol levels accepted")
	}
	service.ports.ResolveTemplate = func(context.Context, *gorm.DB, string, string) (json.RawMessage, error) {
		return nil, errors.New("published source retired")
	}
	c = newContent()
	if e := service.validateAcuteContent(context.Background(), nil, "facility", "assessment", &c); e == nil {
		t.Fatal("retired protocol accepted")
	}
}

func TestAcuteOutcomeRequiresExplicitDocumentAndEvent(t *testing.T) {
	s := New(nil, Ports{})
	now := time.Now().UTC()
	for _, v := range []struct {
		code, kind, destination string
		valid                   bool
	}{{"discharged", "discharge_summary", "", true}, {"referred", "medical_letter", "SYN_DESTINATION", true}, {"deceased", "medical_letter", "", true}, {"deceased", "soap", "", false}, {"discharged", "medical_letter", "", false}, {"referred", "medical_letter", "", false}, {"paid", "discharge_summary", "", false}} {
		c := Content{Outcome: &EpisodeOutcome{Code: v.code, EventAt: now, DestinationRef: v.destination}}
		e := s.validateAcuteContent(context.Background(), nil, "facility", v.kind, &c)
		if (e == nil) != v.valid {
			t.Fatalf("%s/%s validation %v", v.code, v.kind, e)
		}
	}
	c := Content{Outcome: &EpisodeOutcome{Code: "deceased", EventAt: now.Add(time.Hour)}}
	if e := s.validateAcuteContent(context.Background(), nil, "facility", "medical_letter", &c); e == nil {
		t.Fatal("future clinical event accepted")
	}
}
