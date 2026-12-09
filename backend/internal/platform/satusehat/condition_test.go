package satusehat

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const diagnosisSource = "14060edb-2cc7-44c2-81f1-fa46b7d62e0b"
const partnerDiagnosis = "f0250c8e-f592-4836-9449-e7dd8feaaf36"

func conditionFixture(t *testing.T, handler func(http.ResponseWriter, *http.Request, ConditionInput)) (*Client, ConditionInput) {
	t.Helper()
	var in ConditionInput
	client, source := configuredClinicalClient(t, func(w http.ResponseWriter, r *http.Request) { handler(w, r, in) })
	in = ConditionInput{
		Registration: source, ExternalEncounterID: remoteID, SourceID: diagnosisSource,
		ICD10Code: "R51", ICD10Display: "Headache", SNOMEDCode: "25064002", SNOMEDDisplay: "Headache (finding)",
		RecordedAt: source.RegisteredAt.Add(12 * time.Minute),
	}
	return client, in
}

func validVisit(in ConditionInput) encounterResource {
	visit := in.Registration.arrived()
	visit.ID = in.ExternalEncounterID
	return visit
}

func TestConditionCreatedAndRecoveredFromUncertainWrite(t *testing.T) {
	for _, loseResponse := range []bool{false, true} {
		t.Run(fmt.Sprintf("lost=%v", loseResponse), func(t *testing.T) {
			var reads, writes, searches atomic.Int32
			var stored conditionResource
			client, in := conditionFixture(t, func(w http.ResponseWriter, r *http.Request, in ConditionInput) {
				switch {
				case r.Method == "GET" && r.URL.Path == encounterPath+"/"+remoteID:
					reads.Add(1)
					_ = json.NewEncoder(w).Encode(validVisit(in))
				case r.Method == "POST" && r.URL.Path == conditionPath:
					writes.Add(1)
					payload, err := io.ReadAll(r.Body)
					if err != nil || json.Unmarshal(payload, &stored) != nil {
						t.Error("invalid Condition body")
						return
					}
					var fields map[string]json.RawMessage
					_ = json.Unmarshal(payload, &fields)
					if r.URL.RawQuery != "" || r.Header.Get("Content-Type") != "application/json" || len(fields) != 8 ||
						stored.ResourceType != "Condition" || stored.Subject.Reference != "Patient/"+testIHS ||
						stored.Recorder.Reference != "Practitioner/N10000001" || stored.Encounter.Reference != "Encounter/"+remoteID ||
						stored.RecordedDate != "2026-01-15T01:12:00Z" || len(stored.Category) != 1 || len(stored.Category[0].Coding) != 1 ||
						stored.Category[0].Coding[0] != (coding{conditionCategory, "encounter-diagnosis", "Encounter Diagnosis"}) ||
						len(stored.Identifier) != 1 || stored.Identifier[0] != (identifier{"http://sys-ids.kemkes.go.id/condition/1000004", diagnosisSource}) ||
						len(stored.Code.Coding) != 2 || stored.Code.Coding[0] != (coding{icd10System, "R51", "Headache"}) ||
						stored.Code.Coding[1] != (coding{snomedSystem, "25064002", "Headache (finding)"}) {
						t.Error("incorrect minimal Condition payload")
					}
					stored.ID = partnerDiagnosis
					stored.Meta = &versionMeta{VersionID: "7"}
					stored.Code.Coding[0], stored.Code.Coding[1] = stored.Code.Coding[1], stored.Code.Coding[0]
					if loseResponse {
						w.WriteHeader(504)
						return
					}
					w.WriteHeader(201)
					_ = json.NewEncoder(w).Encode(stored)
				case r.Method == "GET" && r.URL.Path == conditionPath:
					searches.Add(1)
					want := url.Values{"subject": {testIHS}, "encounter": {remoteID}}
					if r.URL.Query().Encode() != want.Encode() {
						t.Error("search left the original encounter and patient")
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"resourceType": "Bundle", "type": "searchset", "total": 1, "entry": []any{map[string]any{"resource": stored}}})
				default:
					t.Error("unexpected endpoint for Condition")
					w.WriteHeader(404)
				}
			})
			got := client.CreateCondition(t.Context(), testFacility, in)
			if loseResponse {
				if got.Status != "unknown" {
					t.Fatalf("ambiguous write became %s", got.Status)
				}
				got = client.ReconcileCondition(t.Context(), testFacility, in)
			}
			want := EncounterOutcome{Status: "accepted", ExternalID: partnerDiagnosis, ExternalVersion: "7"}
			if got != want || reads.Load() != 1 || writes.Load() != 1 || (searches.Load() == 1) != loseResponse {
				t.Fatalf("result %+v, reads/writes/searches %d/%d/%d", got, reads.Load(), writes.Load(), searches.Load())
			}
		})
	}
}

func TestConditionRefusedCreate(t *testing.T) {
	for _, status := range []int{http.StatusMethodNotAllowed, http.StatusUnsupportedMediaType, http.StatusPreconditionRequired} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			var posts atomic.Int32
			client, in := conditionFixture(t, func(w http.ResponseWriter, r *http.Request, in ConditionInput) {
				switch {
				case r.Method == http.MethodGet && r.URL.Path == encounterPath+"/"+remoteID:
					_ = json.NewEncoder(w).Encode(validVisit(in))
				case r.Method == http.MethodPost && r.URL.Path == conditionPath:
					posts.Add(1)
					w.WriteHeader(status)
				default:
					t.Error("unexpected partner request")
					w.WriteHeader(http.StatusNotFound)
				}
			})
			if out := client.CreateCondition(t.Context(), testFacility, in); out != (EncounterOutcome{Status: "rejected"}) || posts.Load() != 1 {
				t.Fatalf("refused POST yielded %+v with %d attempts", out, posts.Load())
			}
		})
	}
}

func TestConditionRejectsUncertainSourceAndReceipts(t *testing.T) {
	client, in := conditionFixture(t, func(http.ResponseWriter, *http.Request, ConditionInput) { t.Error("invalid source reached remote") })
	for _, edit := range []func(*ConditionInput){
		func(v *ConditionInput) { v.SourceID = "invalid" },
		func(v *ConditionInput) { v.ExternalEncounterID = "00000000-0000-0000-0000-000000000000" },
		func(v *ConditionInput) { v.ICD10Code = "LOCAL_DX" }, func(v *ConditionInput) { v.SNOMEDCode = "" },
		func(v *ConditionInput) { v.ICD10Display = "line\nbreak" }, func(v *ConditionInput) { v.SNOMEDDisplay = "" },
		func(v *ConditionInput) { v.Registration.PatientIHS = "not-sandbox" },
		func(v *ConditionInput) { v.RecordedAt = v.Registration.RegisteredAt.Add(-time.Minute) },
		func(v *ConditionInput) { v.RecordedAt = time.Now().Add(time.Hour) },
		func(v *ConditionInput) { v.Registration.Mapping.PractitionerID = "another" },
	} {
		x := in
		edit(&x)
		if got := client.CreateCondition(t.Context(), testFacility, x); got.Status != "rejected" {
			t.Errorf("invalid source got %s", got.Status)
		}
	}
	if client.CanReconcileCondition(unitID, in) || client.CreateCondition(t.Context(), unitID, in).Status != "rejected" {
		t.Fatal("cross-facility condition permitted")
	}
	for name, edit := range map[string]func(*conditionResource){
		"broken id":          func(r *conditionResource) { r.ID = "invalid" },
		"wrong patient":      func(r *conditionResource) { r.Subject.Reference = "Patient/other" },
		"wrong encounter":    func(r *conditionResource) { r.Encounter.Reference = "Encounter/" + locationID },
		"wrong recorder":     func(r *conditionResource) { r.Recorder.Reference = "Practitioner/other" },
		"changed category":   func(r *conditionResource) { r.Category[0].Coding[0].Code = "problem-list-item" },
		"wrong code":         func(r *conditionResource) { r.Code.Coding[1].Code = "111111" },
		"wrong display":      func(r *conditionResource) { r.Code.Coding[0].Display = "another term" },
		"ambiguous code":     func(r *conditionResource) { r.Code.Coding = append(r.Code.Coding, r.Code.Coding[0]) },
		"wrong source":       func(r *conditionResource) { r.Identifier[0].Value = unitID },
		"wrong signing time": func(r *conditionResource) { r.RecordedDate = in.RecordedAt.Add(time.Minute).Format(time.RFC3339) },
		"invalidated": func(r *conditionResource) {
			r.VerificationStatus = &concept{Coding: []coding{{System: conditionValidation, Code: "entered-in-error"}}}
		},
		"unknown modifier":  func(r *conditionResource) { r.ModifierExtension = []json.RawMessage{json.RawMessage(`{}`)} },
		"malformed version": func(r *conditionResource) { r.Meta = &versionMeta{VersionID: "a/b"} },
	} {
		t.Run(name, func(t *testing.T) {
			record := in.clinicalRecord()
			record.ID = partnerDiagnosis
			edit(&record)
			if out := in.verifyCondition(record); out.Status != "needs_review" || out.ExternalID != "" {
				t.Fatal("wrong resource accepted")
			}
		})
	}
}

func TestConditionReadsOriginalEncounterBeforeSending(t *testing.T) {
	for _, tc := range []string{"missing", "different uuid", "other patient", "changed doctor", "cancelled"} {
		t.Run(tc, func(t *testing.T) {
			c, src := conditionFixture(t, func(w http.ResponseWriter, r *http.Request, in ConditionInput) {
				if r.Method != "GET" || r.URL.Path != encounterPath+"/"+remoteID {
					t.Error("unexpected Condition dispatch")
					return
				}
				v := validVisit(in)
				switch tc {
				case "missing":
					w.WriteHeader(404)
					return
				case "different uuid":
					v.ID = locationID
				case "other patient":
					v.Subject.Reference = "Patient/another"
				case "changed doctor":
					v.Participant = nil
				case "cancelled":
					v.Status = "cancelled"
				}
				_ = json.NewEncoder(w).Encode(v)
			})
			if c.CreateCondition(t.Context(), testFacility, src).Status != "rejected" {
				t.Fatal("should allow corrected explicit retry before any diagnosis write")
			}
		})
	}
}

func TestConditionSearchChecksWholeEncounter(t *testing.T) {
	for _, name := range []string{"found on second", "no match", "duplicate identifier", "identity mismatch", "dropped encounter", "different encounter", "different subject", "different resource"} {
		t.Run(name, func(t *testing.T) {
			var requests atomic.Int32
			c, src := conditionFixture(t, func(w http.ResponseWriter, r *http.Request, in ConditionInput) {
				requests.Add(1)
				if r.Method != "GET" || r.URL.Path != conditionPath || r.URL.Query().Get("encounter") != remoteID || r.URL.Query().Get("subject") != testIHS {
					t.Error("out-of-scope search")
					return
				}
				page := 1
				if r.URL.Query().Has("page") {
					page, _ = strconv.Atoi(r.URL.Query().Get("page"))
				}
				row := in.clinicalRecord()
				row.ID = partnerDiagnosis
				if page == 1 {
					row.ID = locationID
				}
				if (page == 1 && name != "duplicate identifier") || name == "no match" {
					row.Identifier[0].Value = staffID
				}
				if page == 2 && name == "identity mismatch" {
					row.Encounter.Reference = "Encounter/" + locationID
				}
				out := map[string]any{"resourceType": "Bundle", "type": "searchset", "total": 2, "entry": []any{map[string]any{"resource": row}}}
				if page == 1 {
					query := url.Values{"subject": {testIHS}, "encounter": {remoteID}, "page": {"2"}}
					switch name {
					case "dropped encounter":
						query.Del("encounter")
					case "different encounter":
						query.Set("encounter", locationID)
					case "different subject":
						query.Set("subject", "P00000000000")
					}
					target := "?" + query.Encode()
					if name == "different resource" {
						target = encounterPath + target
					}
					out["link"] = []any{map[string]any{"relation": "next", "url": target}}
				}
				_ = json.NewEncoder(w).Encode(out)
			})
			out := c.ReconcileCondition(t.Context(), testFacility, src)
			expected := "needs_review"
			if name == "found on second" {
				expected = "accepted"
				if out.ExternalID != partnerDiagnosis {
					t.Error("matched wrong resource")
				}
			}
			if name == "no match" {
				expected = "not_found"
			}
			if out.Status != expected {
				t.Errorf("got %s, want %s", out.Status, expected)
			}
			if (strings.HasPrefix(name, "different") || name == "dropped encounter") && requests.Load() != 1 {
				t.Error("followed unscoped continuation")
			}
		})
	}
}
