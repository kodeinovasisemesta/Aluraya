package mpi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func assertValidationField(t *testing.T, err error, field string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected validation error on %s", field)
	}
	rec := httptest.NewRecorder()
	mpiFailure(rec, err)
	var body struct {
		Error map[string]string `json:"error"`
	}
	if e := json.Unmarshal(rec.Body.Bytes(), &body); e != nil {
		t.Fatal(e)
	}
	if rec.Code != http.StatusUnprocessableEntity || body.Error["code"] != "INVALID_MPI_DATA" || body.Error["field"] != field {
		t.Fatalf("expected 422 on %s, got %d on %s", field, rec.Code, body.Error["field"])
	}
	if body.Error["message"] == "" || strings.Contains(rec.Body.String(), "PRIVATE_TEST_VALUE") {
		t.Fatal("expected a message without submitted values")
	}
}

func TestMPISearchValidationFields(t *testing.T) {
	now := time.Date(2026, 11, 24, 17, 0, 0, 0, time.UTC)
	future, today := "2026-11-26", "2026-11-25"
	valid := IdentifierInput{System: "passport", Value: "PRIVATE_TEST_VALUE"}
	badNIK := IdentifierInput{System: " NIK ", Value: "PRIVATE_TEST_VALUE"}
	for _, tc := range []struct {
		field string
		input SearchInput
	}{
		{"query", SearchInput{Sex: "unknown"}},
		{"query", SearchInput{Query: "x"}},
		{"mrn", SearchInput{MRN: "1"}},
		{"name", SearchInput{Name: " x "}},
		{"birth_date", SearchInput{BirthDate: &future}},
		{"sex", SearchInput{Sex: "invalid"}},
		{"phone", SearchInput{Phone: "+62 12"}},
		{"phone", SearchInput{Phone: strings.Repeat("1", 41)}},
		{"identifier.value", SearchInput{Identifier: &badNIK}},
		{"identifiers.1.value", SearchInput{Identifiers: []IdentifierInput{valid, badNIK}}},
		{"identifiers.0.system", SearchInput{Identifiers: []IdentifierInput{{System: "1", Value: "value"}}}},
		{"identifiers", SearchInput{Identifiers: make([]IdentifierInput, 21)}},
		{"exclude_patient_id", SearchInput{ExcludePatientID: "invalid"}},
		{"limit", SearchInput{Limit: 101}},
		{"offset", SearchInput{Offset: -1}},
	} {
		t.Run(tc.field, func(t *testing.T) { assertValidationField(t, tc.input.valid(now), tc.field) })
	}
	// A partial search need not satisfy registration-only rules.
	for _, in := range []SearchInput{{BirthDate: &today}, {Phone: "+62 123"}, {Identifiers: []IdentifierInput{valid, valid}}} {
		if err := in.valid(now); err != nil {
			t.Fatalf("valid partial search rejected: %v", err)
		}
	}
}

func TestMPIPatientValidationFields(t *testing.T) {
	now := time.Date(2026, 11, 24, 17, 0, 0, 0, time.UTC)
	invalidDate := "2026-02-29"
	for _, tc := range []struct {
		field  string
		change func(*PatientInput)
	}{
		{"name", func(p *PatientInput) { p.Name = " " }},
		{"birth_date", func(p *PatientInput) { p.BirthDate = &invalidDate }},
		{"sex", func(p *PatientInput) { p.Sex = "" }},
		{"identity_status", func(p *PatientInput) { p.IdentityKind = "unknown" }},
		{"identity_kind", func(p *PatientInput) { p.IdentityKind = "invalid" }},
		{"verification_source", func(p *PatientInput) { p.IdentityStatus = "verified" }},
		{"evidence_note", func(p *PatientInput) {
			p.IdentityStatus = "verified"
			p.VerificationSource = "document_seen"
			p.EvidenceNote = "abcd"
		}},
		{"phone", func(p *PatientInput) { p.Phone = "12-34" }},
		{"email", func(p *PatientInput) { p.Email = "PRIVATE_TEST_VALUE" }},
		{"address", func(p *PatientInput) { p.Address = strings.Repeat("x", 2001) }},
		{"identifiers.0.value", func(p *PatientInput) { p.Identifiers = []IdentifierInput{{System: "nik", Value: "123"}} }},
		{"identifiers.1.value", func(p *PatientInput) {
			p.Identifiers = []IdentifierInput{{System: "passport", Value: "ab cd"}, {System: " PASSPORT ", Value: "AB  CD"}}
		}},
	} {
		t.Run(tc.field, func(t *testing.T) {
			in := PatientInput{Name: "Synthetic", Sex: "unknown"}
			tc.change(&in)
			assertValidationField(t, normalizeInput(&in, now), tc.field)
		})
	}
}

func TestMPIRelatedValidationFields(t *testing.T) {
	now := time.Date(2026, 11, 24, 17, 0, 0, 0, time.UTC)
	sameInstant := now.In(time.FixedZone("WIB", 7*60*60))
	person := RelatedInput{Name: "Synthetic", Relationship: "Guardian", EvidenceType: "Document", EvidenceReference: "Reference"}
	for _, tc := range []struct {
		field  string
		change func(*RelatedInput)
	}{
		{"name", func(r *RelatedInput) { r.Name = "x" }},
		{"relationship", func(r *RelatedInput) { r.Relationship = "" }},
		{"evidence_type", func(r *RelatedInput) { r.EvidenceType = "x" }},
		{"evidence_reference", func(r *RelatedInput) { r.EvidenceReference = "" }},
		{"phone", func(r *RelatedInput) { r.Phone = "+1234" }},
		{"email", func(r *RelatedInput) { r.Email = "PRIVATE_TEST_VALUE" }},
		{"related_patient_id", func(r *RelatedInput) { id := "PRIVATE_TEST_VALUE"; r.RelatedPatientID = &id }},
		{"valid_from", func(r *RelatedInput) { r.ValidFrom = &time.Time{} }},
		{"valid_until", func(r *RelatedInput) { r.ValidFrom = &now; r.ValidUntil = &sameInstant }},
		{"valid_until", func(r *RelatedInput) { r.ValidUntil = &now }},
	} {
		t.Run(tc.field, func(t *testing.T) {
			in := PatientInput{Name: "Synthetic", Sex: "unknown", RelatedPeople: []RelatedInput{person, person}}
			tc.change(&in.RelatedPeople[1])
			assertValidationField(t, normalizeInput(&in, now), "related_people.1."+tc.field)
		})
	}
	later := now.Add(time.Second)
	person.ValidUntil = &later
	in := PatientInput{Name: "Synthetic", Sex: "unknown", RelatedPeople: []RelatedInput{person}}
	if err := normalizeInput(&in, now); err != nil {
		t.Fatal("valid end time after implicit start rejected")
	}
}

func TestMPIUnscopedErrorsOmitField(t *testing.T) {
	for _, err := range []error{mpiInvalid("Invalid"), mpiConflict("Conflict"), mpiForbidden("FORBIDDEN", "Denied")} {
		rec := httptest.NewRecorder()
		mpiFailure(rec, err)
		if strings.Contains(rec.Body.String(), `"field"`) {
			t.Fatal("unexpected field for general error")
		}
	}
}
