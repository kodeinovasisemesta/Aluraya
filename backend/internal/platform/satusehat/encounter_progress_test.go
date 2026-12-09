package satusehat

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func progressFixture(t *testing.T, handler func(http.ResponseWriter, *http.Request, EncounterProgressInput)) (*Client, EncounterProgressInput) {
	t.Helper()
	var input EncounterProgressInput
	c, reg := configuredEncounterClientAt(t, encounterPath+"/"+remoteID, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			t.Error("unexpected query for exact resource")
		}
		handler(w, r, input)
	})
	input = EncounterProgressInput{Registration: reg, ExternalID: remoteID, ExternalVersion: "2", StartedAt: reg.RegisteredAt.Add(35 * time.Minute)}
	return c, input
}

func registeredResource(in EncounterProgressInput) encounterResource {
	r := in.Registration.arrived()
	r.ID, r.Meta = remoteID, &versionMeta{VersionID: "2"}
	return r
}

func progressedResource(in EncounterProgressInput) encounterResource {
	r := registeredResource(in)
	start := in.StartedAt.UTC().Format(time.RFC3339)
	r.Status = "in-progress"
	r.Meta.VersionID = "3"
	r.StatusHistory[0].Period.End = start
	r.StatusHistory = append(r.StatusHistory, statusHistory{Status: "in-progress", Period: period{Start: start}})
	return r
}

func TestProgressWriteLostThenRecoveredByExactRead(t *testing.T) {
	var patches, reads atomic.Int32
	c, in := progressFixture(t, func(w http.ResponseWriter, r *http.Request, in EncounterProgressInput) {
		if r.Method == http.MethodGet {
			reads.Add(1)
			record := registeredResource(in)
			if patches.Load() != 0 {
				record = progressedResource(in)
			}
			w.Header().Set("ETag", `W/"`+record.Meta.VersionID+`"`)
			// Simulate an extra property managed exclusively by the partner.
			_ = json.NewEncoder(w).Encode(struct {
				encounterResource
				Language string `json:"language"`
			}{record, "id"})
			return
		}
		if r.Method != http.MethodPatch || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("If-Match") != `W/"2"` {
			t.Error("unexpected write method, encoding, or version guard")
		}
		var ops []struct {
			Op, Path string
			Value    json.RawMessage
		}
		if json.NewDecoder(r.Body).Decode(&ops) != nil || len(ops) != 2 ||
			ops[0].Op != "replace" || ops[0].Path != "/status" || string(ops[0].Value) != `"in-progress"` ||
			ops[1].Op != "replace" || ops[1].Path != "/statusHistory" {
			t.Error("write scope exceeds allowed transition")
			w.WriteHeader(400)
			return
		}
		expect, _ := json.Marshal(progressedResource(in).StatusHistory)
		if string(ops[1].Value) != string(expect) {
			t.Error("expected UTC transition with closed arrival and open doctor period")
		}
		patches.Add(1)
		w.WriteHeader(http.StatusGatewayTimeout)
	})
	if got := c.UpdateEncounterProgress(t.Context(), testFacility, in); got != (EncounterOutcome{Status: "unknown"}) {
		t.Fatalf("lost write: %+v", got)
	}
	accepted := EncounterOutcome{Status: "accepted", ExternalID: remoteID, ExternalVersion: "3"}
	if got := c.ReconcileEncounterProgress(t.Context(), testFacility, in); got != accepted {
		t.Fatalf("read-back: %+v", got)
	}
	observed := EncounterOutcome{Status: "found", ExternalID: remoteID, ExternalVersion: "3"}
	if got := c.UpdateEncounterProgress(t.Context(), testFacility, in); got != observed {
		t.Fatalf("existing milestone reported as a write: %+v", got)
	}
	if reads.Load() != 3 || patches.Load() != 1 {
		t.Fatalf("expected three reads and one write, got %d and %d", reads.Load(), patches.Load())
	}
}

func TestProgressPreflightAndWriteOutcomes(t *testing.T) {
	cases := []struct {
		name     string
		get, put int
		reply    string
		want     string
		write    bool
	}{
		{"valid update", 200, 200, "progressed", "accepted", true},
		{"version race", 200, 412, "", "needs_review", true},
		{"conflict", 200, 409, "", "needs_review", true},
		{"method refused", 200, 405, "", "rejected", true},
		{"media type refused", 200, 415, "", "rejected", true},
		{"precondition required", 200, 428, "", "rejected", true},
		{"rate limit", 200, 429, "", "unknown", true},
		{"accepted without representation", 200, 204, "", "unknown", true},
		{"echoed arrival", 200, 200, "arrived", "needs_review", true},
		{"same version after write", 200, 200, "unversioned_change", "needs_review", true},
		{"invalid body", 200, 200, "bad", "unknown", true},
		{"unconfirmed error", 200, 400, "bad", "unknown", true},
		{"explicit validation failure", 200, 422, `{"resourceType":"OperationOutcome","issue":[{"severity":"error","code":"invalid"}]}`, "rejected", true},
		{"missing original", 404, 0, "", "needs_review", false},
		{"deleted original", 410, 0, "", "needs_review", false},
		{"unavailable before write", 503, 0, "", "rejected", false},
		{"read redirect", 307, 0, "", "needs_review", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var writes atomic.Int32
			c, in := progressFixture(t, func(w http.ResponseWriter, r *http.Request, in EncounterProgressInput) {
				if r.Method == http.MethodGet {
					w.WriteHeader(tc.get)
					_ = json.NewEncoder(w).Encode(registeredResource(in))
					return
				}
				if r.Method != http.MethodPatch {
					t.Error("unexpected method")
				}
				writes.Add(1)
				w.WriteHeader(tc.put)
				rec := progressedResource(in)
				switch tc.reply {
				case "progressed":
				case "arrived":
					rec = registeredResource(in)
				case "unversioned_change":
					rec.Meta.VersionID = "2"
				default:
					fmt.Fprint(w, tc.reply)
					return
				}
				_ = json.NewEncoder(w).Encode(rec)
			})
			if tc.name == "valid update" {
				in.ExternalVersion = "" // Historic arrival receipts can omit the version.
			}
			got := c.UpdateEncounterProgress(t.Context(), testFacility, in)
			if got.Status != tc.want || (writes.Load() > 0) != tc.write ||
				(got.Status == "accepted" && (got.ExternalID != remoteID || got.ExternalVersion != "3")) {
				t.Fatalf("outcome %+v, writes %d", got, writes.Load())
			}
		})
	}
}

func TestProgressRefusesConflictingHistoryOrIdentity(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*encounterResource)
	}{
		{"changed original version", func(r *encounterResource) { r.Meta.VersionID = "3" }},
		{"missing version", func(r *encounterResource) { r.Meta = nil }},
		{"wrong visit", func(r *encounterResource) { r.Identifier[0].Value = unitID }},
		{"wrong remote ID", func(r *encounterResource) { r.ID = locationID }},
		{"wrong patient", func(r *encounterResource) { r.Subject.Reference = "Patient/P00000000001" }},
		{"wrong organization", func(r *encounterResource) { r.ServiceProvider.Reference = "Organization/another" }},
		{"wrong practitioner", func(r *encounterResource) { r.Participant[0].Individual.Reference = "Practitioner/N876" }},
		{"unexpected status", func(r *encounterResource) { r.Status = "cancelled" }},
		{"multiple arrived periods", func(r *encounterResource) { r.StatusHistory = append(r.StatusHistory, r.StatusHistory[0]) }},
		{"arrival already closed", func(r *encounterResource) { r.StatusHistory[0].Period.End = r.Period.Start }},
		{"progress without history", func(r *encounterResource) { r.Status = "in-progress" }},
		{"closed visit with missing timeline", func(r *encounterResource) { r.Status = "finished" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, in := progressFixture(t, func(w http.ResponseWriter, r *http.Request, in EncounterProgressInput) {
				if r.Method != http.MethodGet {
					t.Error("mutated conflicting resource")
				}
				rec := registeredResource(in)
				tc.edit(&rec)
				_ = json.NewEncoder(w).Encode(rec)
			})
			if got := c.UpdateEncounterProgress(t.Context(), testFacility, in); got != (EncounterOutcome{Status: "needs_review"}) {
				t.Fatalf("conflicting preflight: %+v", got)
			}
		})
	}
}

func TestProgressReadGuardAndOriginalEvidence(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"unchanged", "not_found"}, {"extension", "needs_review"}, {"etag mismatch", "needs_review"},
		{"oversized", "needs_review"}, {"already observed", "accepted"}, {"finished", "accepted"}, {"wrong start", "needs_review"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, in := progressFixture(t, func(w http.ResponseWriter, r *http.Request, in EncounterProgressInput) {
				if r.Method != http.MethodGet {
					t.Error("reconciliation wrote patient data")
				}
				rec := registeredResource(in)
				switch tc.name {
				case "extension":
					data, _ := json.Marshal(rec)
					fmt.Fprint(w, strings.Replace(string(data), `"statusHistory":[{`, `"statusHistory":[{"extension":[{"url":"urn:example","valueString":"test"}],`, 1))
					return
				case "etag mismatch":
					w.Header().Set("ETag", `W/"9"`)
				case "oversized":
					_, _ = io.WriteString(w, strings.Repeat("?", (1<<20)+1))
					return
				case "already observed":
					rec = progressedResource(in)
					rec.Meta.VersionID = in.ExternalVersion
				case "wrong start":
					rec = progressedResource(in)
					rec.StatusHistory[1].Period.Start = rec.Period.Start
				case "finished":
					rec = progressedResource(in)
					rec.Status = "finished"
					rec.Period.End = in.StartedAt.Add(time.Hour).UTC().Format(time.RFC3339)
					rec.StatusHistory[1].Period.End = rec.Period.End
					rec.StatusHistory = append(rec.StatusHistory, statusHistory{Status: "finished", Period: period{Start: rec.Period.End}})
				}
				_ = json.NewEncoder(w).Encode(rec)
			})
			if got := c.ReconcileEncounterProgress(t.Context(), testFacility, in); got.Status != tc.want {
				t.Fatalf("%+v", got)
			}
		})
	}
}

func TestProgressScopeAndChronology(t *testing.T) {
	c, base := progressFixture(t, func(http.ResponseWriter, *http.Request, EncounterProgressInput) {
		t.Error("unexpected external request")
	})
	for _, edit := range []func(*EncounterProgressInput){
		func(in *EncounterProgressInput) { in.ExternalID = "??" },
		func(in *EncounterProgressInput) { in.ExternalVersion = `1","2` },
		func(in *EncounterProgressInput) { in.StartedAt = in.Registration.RegisteredAt.Add(-time.Second) },
		func(in *EncounterProgressInput) { in.Registration.PatientIHS = "wrong" },
		func(in *EncounterProgressInput) { in.Registration.Mapping.OrganizationID = "other" },
	} {
		in := base
		edit(&in)
		if c.CanReconcileEncounterProgress(testFacility, in) ||
			c.ReconcileEncounterProgress(t.Context(), testFacility, in).Status != "unavailable" ||
			c.UpdateEncounterProgress(t.Context(), testFacility, in).Status != "rejected" {
			t.Fatal("invalid source accepted")
		}
	}
	if c.UpdateEncounterProgress(t.Context(), unitID, base).Status != "rejected" {
		t.Fatal("cross-facility update")
	}
	moved := base
	moved.Registration.Mapping.LocationID = unitID
	if !c.CanReconcileEncounterProgress(testFacility, moved) || c.UpdateEncounterProgress(t.Context(), testFacility, moved).Status != "rejected" {
		t.Fatal("old unit mapping allowed a write or prevented historical reconciliation")
	}
}
