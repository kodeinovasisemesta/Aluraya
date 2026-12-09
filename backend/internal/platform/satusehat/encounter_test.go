package satusehat

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	visitID    = "6f48c162-1328-4455-b766-0704a64c9691"
	unitID     = "074fd0c1-f987-48b4-9803-933cb429cd49"
	staffID    = "58c89a8d-d24e-410f-9b1b-8eabe57bbde6"
	locationID = "c9cc07b8-2786-49a0-aa67-f1b3a0c58928"
	remoteID   = "e69e232e-7326-46a2-bec0-96382b39626e"
)

func configuredEncounterClient(t *testing.T, handle http.HandlerFunc) (*Client, EncounterInput) {
	t.Helper()
	return configuredEncounterClientAt(t, encounterPath, handle)
}

func configuredEncounterClientAt(t *testing.T, path string, handle http.HandlerFunc) (*Client, EncounterInput) {
	t.Helper()
	return configuredClinicalClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path {
			t.Error("unexpected partner endpoint")
			w.WriteHeader(400)
			return
		}
		handle(w, r)
	})
}

func configuredClinicalClient(t *testing.T, handle http.HandlerFunc) (*Client, EncounterInput) {
	t.Helper()
	t.Setenv("SATUSEHAT_SANDBOX_ORGANIZATION_ID", "1000004")
	t.Setenv("SATUSEHAT_SANDBOX_UNIT_ID", unitID)
	t.Setenv("SATUSEHAT_SANDBOX_STAFF_ID", staffID)
	t.Setenv("SATUSEHAT_SANDBOX_LOCATION_ID", locationID)
	t.Setenv("SATUSEHAT_SANDBOX_PRACTITIONER_ID", "N10000001")
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == tokenPath {
			fmt.Fprint(w, testAuth)
			return
		}
		if r.Header.Get("Authorization") != "Bearer sample-token" {
			t.Error("unexpected partner request")
			w.WriteHeader(400)
			return
		}
		handle(w, r)
	})
	mapping, ok := c.EncounterMapping(testFacility, unitID, staffID)
	if !ok {
		t.Fatal("required encounter mapping missing")
	}
	return c, EncounterInput{EncounterID: visitID, PatientIHS: testIHS, UnitID: unitID, StaffID: staffID, Mapping: mapping,
		RegisteredAt: time.Date(2026, 1, 15, 8, 0, 0, 123456000, time.FixedZone("WIB", 7*60*60))}
}

func TestEncounterConfigurationAndScope(t *testing.T) {
	var dispatched atomic.Int32
	c, in := configuredEncounterClient(t, func(w http.ResponseWriter, r *http.Request) { dispatched.Add(1) })
	t.Setenv("SATUSEHAT_SANDBOX_PRACTITIONER_ID", "")
	if _, err := NewFromEnv("test"); err == nil {
		t.Fatal("partial mapping accepted")
	}
	for _, k := range []string{"ORGANIZATION_ID", "UNIT_ID", "LOCATION_ID", "STAFF_ID"} {
		t.Setenv("SATUSEHAT_SANDBOX_"+k, "")
	}
	identityOnly, err := NewFromEnv("test")
	if err != nil || identityOnly.ModeForFacility(testFacility) != "sandbox" || identityOnly.EncounterConfigured(testFacility) {
		t.Fatal("IHS-only configuration failed")
	}
	if c.EncounterConfigured(staffID) || !c.EncounterConfigured(testFacility) {
		t.Fatal("mapping crossed facility")
	}
	if got := c.CreateEncounter(t.Context(), staffID, in); got.Status != "rejected" {
		t.Fatal("foreign facility")
	}
	if got := c.ReconcileEncounter(t.Context(), staffID, in); got.Status != "unavailable" {
		t.Fatal("foreign reconciliation")
	}
	for _, alter := range []func(*EncounterInput){
		func(v *EncounterInput) { v.UnitID = staffID }, func(v *EncounterInput) { v.StaffID = unitID },
		func(v *EncounterInput) { v.EncounterID = "bad" }, func(v *EncounterInput) { v.PatientIHS = testNIK },
		func(v *EncounterInput) { v.Mapping.OrganizationID = "another-org" }, func(v *EncounterInput) { v.Mapping.LocationID = unitID },
		func(v *EncounterInput) { v.RegisteredAt = time.Time{} },
	} {
		v := in
		alter(&v)
		if got := c.CreateEncounter(t.Context(), testFacility, v); got.Status != "rejected" {
			t.Fatalf("dispatched invalid context")
		}
	}
	stale := in
	stale.Mapping.OrganizationID = "another-org"
	if c.CanReconcileEncounter(testFacility, stale) {
		t.Fatal("frozen organization crossed scope")
	}
	stale = in
	stale.StaffID = unitID
	stale.Mapping.PractitionerID = "N99999"
	if !c.CanReconcileEncounter(testFacility, stale) {
		t.Fatal("historic mapping unavailable in original organization")
	}
	if dispatched.Load() != 0 {
		t.Fatal("unexpected external dispatch")
	}
}

func TestEncounterCreateRegistration(t *testing.T) {
	var posts atomic.Int32
	c, in := configuredEncounterClient(t, func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		if r.Method != "POST" || r.URL.RawQuery != "" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("unexpected Encounter POST")
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error("request read")
			return
		}
		var e encounterResource
		if json.Unmarshal(raw, &e) != nil {
			t.Error("bad request body")
			return
		}
		if e.ID != "" || e.Status != "arrived" || e.Class.Code != "AMB" || e.Class.System != actCodeSystem ||
			len(e.ClassHistory) != 1 || e.ClassHistory[0].Class != e.Class || e.ClassHistory[0].Period != e.Period ||
			len(e.StatusHistory) != 1 || e.StatusHistory[0].Status != "arrived" || e.StatusHistory[0].Period != e.Period ||
			e.Period.Start != "2026-01-15T01:00:00Z" || e.Subject.Reference != "Patient/"+testIHS ||
			len(e.Participant) != 1 || e.Participant[0].Individual.Reference != "Practitioner/N10000001" ||
			len(e.Location) != 1 || e.Location[0].Location.Reference != "Location/"+locationID ||
			e.ServiceProvider.Reference != "Organization/1000004" || len(e.Identifier) != 1 ||
			e.Identifier[0] != (identifier{"http://sys-ids.kemkes.go.id/encounter/1000004", visitID}) {
			t.Error("incorrect referral/arrival mapping")
		}
		for _, private := range []string{testNIK, staffID, unitID, testFacility, "diagnosis", "finished", "/Condition", "client_secret"} {
			if strings.Contains(string(raw), private) {
				t.Error("unexpected visit payload field")
			}
		}
		e.ID = remoteID
		e.Meta = &versionMeta{VersionID: "v1"}
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(e)
	})
	want := EncounterOutcome{Status: "accepted", ExternalID: remoteID, ExternalVersion: "v1"}
	if got := c.CreateEncounter(t.Context(), testFacility, in); got != want || posts.Load() != 1 {
		t.Fatalf("valid receipt rejected: %+v", got)
	}
}

func TestEncounterUncertainWrites(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		body string
		want string
	}{
		{"server timeout", 504, "synthetic private upstream", "unknown"},
		{"method refused", 405, "", "rejected"},
		{"media type refused", 415, "", "rejected"},
		{"missing precondition", 428, "", "rejected"},
		{"identifier conflict", 409, `{"resourceType":"OperationOutcome"}`, "unknown"},
		{"malformed receipt", 201, "complete-looking header only", "unknown"},
		{"unverified id", 201, `{"resourceType":"Encounter","id":"` + remoteID + `"}`, "needs_review"},
		{"redirect", 307, "", "unknown"},
		{"proxy validation text", 400, "gateway text", "unknown"},
		{"upstream validation failure", 422, `{"resourceType":"OperationOutcome","issue":[{"severity":"error","code":"invalid","diagnostics":"private"}]}`, "rejected"},
		{"duplicate mixed with invalid", 400, `{"resourceType":"OperationOutcome","issue":[{"severity":"error","code":"invalid"},{"severity":"error","code":"duplicate"}]}`, "needs_review"},
		{"oversized", 200, strings.Repeat("z", 1<<20+1), "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var posts atomic.Int32
			c, in := configuredEncounterClient(t, func(w http.ResponseWriter, r *http.Request) {
				posts.Add(1)
				w.Header().Set("Location", "https://invalid.example/")
				w.WriteHeader(tc.code)
				fmt.Fprint(w, tc.body)
			})
			if got := c.CreateEncounter(t.Context(), testFacility, in); got != (EncounterOutcome{Status: tc.want}) || posts.Load() != 1 {
				t.Fatalf("unexpected outcome: %+v, posts %d", got, posts.Load())
			}
		})
	}
}

func TestEncounterLostAcknowledgementReconciliation(t *testing.T) {
	var saved encounterResource
	var posts, gets atomic.Int32
	c, in := configuredEncounterClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
			posts.Add(1)
			if json.NewDecoder(r.Body).Decode(&saved) != nil {
				t.Error("missing visit")
				return
			}
			saved.ID = remoteID
			w.WriteHeader(http.StatusGatewayTimeout)
		case http.MethodGet:
			gets.Add(1)
			if len(r.URL.Query()) != 1 || r.URL.Query().Get("subject") != testIHS {
				t.Error("wrong reconciliation query")
			}
			saved.Status = "in-progress"
			other := saved
			other.ID = unitID
			other.Identifier = []identifier{{"http://sys-ids.kemkes.go.id/encounter/1000004", unitID}}
			body := map[string]any{"resourceType": "Bundle", "type": "searchset", "total": 2, "entry": []any{map[string]any{"resource": other}, map[string]any{"resource": saved}}}
			_ = json.NewEncoder(w).Encode(body)
		default:
			t.Error("unexpected request")
		}
	})
	if got := c.CreateEncounter(t.Context(), testFacility, in); got.Status != "unknown" {
		t.Fatal("uncertain create accepted")
	}
	if got := c.ReconcileEncounter(t.Context(), testFacility, in); got != (EncounterOutcome{Status: "accepted", ExternalID: remoteID}) {
		t.Fatalf("read-back failed %+v", got)
	}
	if posts.Load() != 1 || gets.Load() != 1 {
		t.Fatal("lookup emitted an extra write")
	}
}

func TestEncounterIncompleteOrWrongReconciliation(t *testing.T) {
	in := EncounterInput{}
	var change func(*encounterResource)
	var total int
	var next bool
	c, source := configuredEncounterClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Error("expected lookup")
			return
		}
		visit := in.arrived()
		visit.ID = remoteID
		change(&visit)
		entry := map[string]any{"resource": visit}
		bundle := map[string]any{"resourceType": "Bundle", "type": "searchset", "total": total}
		if total > 0 {
			bundle["entry"] = []any{entry}
		}
		if next {
			bundle["link"] = []any{map[string]any{"relation": "next", "url": "https://invalid.example/next"}}
		}
		_ = json.NewEncoder(w).Encode(bundle)
	})
	in = source
	for _, tc := range []struct {
		name  string
		total int
		next  bool
		edit  func(*encounterResource)
		want  string
	}{
		{"empty", 0, false, func(*encounterResource) {}, "not_found"},
		{"wrong visit", 1, false, func(e *encounterResource) { e.Identifier[0].Value = unitID }, "not_found"},
		{"unrelated subject", 1, false, func(e *encounterResource) { e.Subject.Reference = "Patient/P00000000001" }, "needs_review"},
		{"incomplete identifier", 1, false, func(e *encounterResource) { e.Identifier = nil }, "needs_review"},
		{"wrong agency", 1, false, func(e *encounterResource) { e.ServiceProvider.Reference = "Organization/9" }, "needs_review"},
		{"wrong class", 1, false, func(e *encounterResource) { e.Class.Code = "IMP" }, "needs_review"},
		{"wrong doctor", 1, false, func(e *encounterResource) { e.Participant[0].Individual.Reference = "Practitioner/99" }, "needs_review"},
		{"wrong location", 1, false, func(e *encounterResource) { e.Location = nil }, "needs_review"},
		{"wrong arrival time", 1, false, func(e *encounterResource) { e.Period.Start = "2026-01-14T01:00:00Z" }, "needs_review"},
		{"invalid remote ID", 1, false, func(e *encounterResource) { e.ID = "local-id" }, "needs_review"},
		{"entered in error", 1, false, func(e *encounterResource) { e.Status = "entered-in-error" }, "needs_review"},
		{"multiple identifiers in source namespace", 1, false, func(e *encounterResource) {
			e.Identifier = append(e.Identifier, identifier{e.Identifier[0].System, unitID})
		}, "needs_review"},
		{"more results", 2, false, func(*encounterResource) {}, "needs_review"},
		{"another page", 1, true, func(*encounterResource) {}, "needs_review"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			change, total, next = tc.edit, tc.total, tc.next
			if got := c.ReconcileEncounter(context.Background(), testFacility, in); got != (EncounterOutcome{Status: tc.want}) {
				t.Fatalf("unexpected result %+v", got)
			}
		})
	}
}

func TestEncounterReconciliationRejectsDuplicateResources(t *testing.T) {
	var source EncounterInput
	c, in := configuredEncounterClient(t, func(w http.ResponseWriter, r *http.Request) {
		first := source.arrived()
		first.ID = remoteID
		second := first
		second.ID = locationID
		entries := []any{map[string]any{"resource": first}, map[string]any{"resource": second}}
		_ = json.NewEncoder(w).Encode(map[string]any{"resourceType": "Bundle", "type": "searchset", "total": 2, "entry": entries})
	})
	source = in
	if got := c.ReconcileEncounter(t.Context(), testFacility, in); got != (EncounterOutcome{Status: "needs_review"}) {
		t.Fatalf("ambiguous partner identifier attached: %+v", got)
	}
}
