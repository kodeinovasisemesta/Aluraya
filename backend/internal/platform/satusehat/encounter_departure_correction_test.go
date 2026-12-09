package satusehat

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func correctionFixture(t *testing.T, handler func(http.ResponseWriter, *http.Request, EncounterDepartureCorrectionInput)) (*Client, EncounterDepartureCorrectionInput) {
	t.Helper()
	var in EncounterDepartureCorrectionInput
	c, reg := configuredClinicalClient(t, func(w http.ResponseWriter, r *http.Request) { handler(w, r, in) })
	start := reg.RegisteredAt.Add(10 * time.Minute)
	source := ConditionInput{Registration: reg, ExternalEncounterID: remoteID, SourceID: diagnosisSource,
		ICD10Code: "R51", ICD10Display: "Headache", SNOMEDCode: "25064002",
		SNOMEDDisplay: "Headache (finding)", RecordedAt: start.Add(time.Minute)}
	in = EncounterDepartureCorrectionInput{Original: EncounterFinishInput{
		Progress:    EncounterProgressInput{Registration: reg, ExternalID: remoteID, ExternalVersion: "3", StartedAt: start},
		CompletedAt: start.Add(2 * time.Minute),
		Diagnoses:   []EncounterFinishDiagnosis{{ConditionID: partnerDiagnosis, Role: "primary", Source: source}},
	}, ExternalVersion: "4", CorrectedAt: start.Add(3 * time.Minute)}
	return c, in
}

func correctionRecord(in EncounterDepartureCorrectionInput) map[string]any {
	p := progressedResource(in.Original.Progress)
	p.Status = "finished"
	p.Meta.VersionID = in.ExternalVersion
	p.Period.End = in.Original.CompletedAt.UTC().Format(time.RFC3339)
	p.StatusHistory[1].Period.End = p.Period.End
	p.StatusHistory = append(p.StatusHistory, statusHistory{Status: "finished", Period: period{Start: p.Period.End}})
	b, _ := json.Marshal(p)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	out["diagnosis"] = in.Original.diagnoses()
	out["extension"] = []any{map[string]any{"url": "http://example.test/facility", "valueString": "retain"}}
	return out
}

func TestDepartureCorrectionLostResponseAndReplay(t *testing.T) {
	var saved map[string]any
	writes := 0
	client, in := correctionFixture(t, func(w http.ResponseWriter, r *http.Request, in EncounterDepartureCorrectionInput) {
		switch {
		case r.URL.Path == conditionPath+"/"+partnerDiagnosis:
			rec := in.Original.Diagnoses[0].Source.clinicalRecord()
			rec.ID = partnerDiagnosis
			_ = json.NewEncoder(w).Encode(rec)
		case r.URL.Path == encounterPath+"/"+remoteID && r.Method == http.MethodGet:
			if saved == nil {
				saved = correctionRecord(in)
			}
			_ = json.NewEncoder(w).Encode(saved)
		case r.URL.Path == encounterPath+"/"+remoteID && r.Method == http.MethodPut:
			writes++
			if r.Header.Get("If-Match") != `W/"4"` || json.NewDecoder(r.Body).Decode(&saved) != nil {
				t.Error("missing version or invalid corrected Encounter")
				w.WriteHeader(400)
				return
			}
			if saved["extension"] == nil {
				t.Error("unrelated field lost")
			}
			saved["meta"] = map[string]string{"versionId": "5"}
			w.WriteHeader(http.StatusGatewayTimeout)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(400)
		}
	})
	if out := client.UpdateEncounterDepartureCorrection(t.Context(), testFacility, in); out.Status != "unknown" {
		t.Fatalf("lost response: %+v", out)
	}
	if out := client.ReconcileEncounterDepartureCorrection(t.Context(), testFacility, in); out.Status != "accepted" || out.ExternalVersion != "5" {
		t.Fatalf("reconciliation: %+v", out)
	}
	if out := client.UpdateEncounterDepartureCorrection(t.Context(), testFacility, in); out.Status != "found" || writes != 1 {
		t.Fatalf("repeat wrote again: %+v", out)
	}
}

func TestDepartureCorrectionRejectsStaleOrUnrelatedRemoteData(t *testing.T) {
	for _, variant := range []string{"stale", "patient", "condition", "precondition", "unavailable", "duration", "location_end", "class_end"} {
		t.Run(variant, func(t *testing.T) {
			writes := 0
			client, in := correctionFixture(t, func(w http.ResponseWriter, r *http.Request, in EncounterDepartureCorrectionInput) {
				if r.URL.Path == conditionPath+"/"+partnerDiagnosis {
					condition := in.Original.Diagnoses[0].Source.clinicalRecord()
					condition.ID = partnerDiagnosis
					if variant == "condition" {
						condition.Subject.Reference = "Patient/P99999999999"
					}
					_ = json.NewEncoder(w).Encode(condition)
					return
				}
				if r.Method == http.MethodPut {
					writes++
					w.WriteHeader(http.StatusPreconditionFailed)
					return
				}
				if variant == "unavailable" {
					w.WriteHeader(503)
					return
				}
				rec := correctionRecord(in)
				if variant == "stale" {
					rec["meta"] = map[string]string{"versionId": "6"}
				}
				if variant == "patient" {
					rec["subject"] = map[string]string{"reference": "Patient/P99999999999"}
				}
				if variant == "duration" {
					rec["length"] = map[string]any{"value": 2, "unit": "minutes"}
				}
				if variant == "location_end" || variant == "class_end" {
					encoded, _ := json.Marshal(rec)
					var normalized map[string]any
					_ = json.Unmarshal(encoded, &normalized)
					field := "location"
					if variant == "class_end" {
						field = "classHistory"
					}
					records := normalized[field].([]any)
					first := records[0].(map[string]any)
					period, ok := first["period"].(map[string]any)
					if !ok {
						period = map[string]any{}
					}
					period["end"] = in.Original.CompletedAt.Format(time.RFC3339)
					first["period"] = period
					rec = normalized
				}
				_ = json.NewEncoder(w).Encode(rec)
			})
			out := client.UpdateEncounterDepartureCorrection(t.Context(), testFacility, in)
			want := "needs_review"
			if variant == "condition" || variant == "unavailable" {
				want = "rejected"
			}
			if out.Status != want || (variant == "precondition") != (writes == 1) {
				t.Fatalf("status %s writes %d", out.Status, writes)
			}
		})
	}
}

func TestDepartureCorrectionRejectsInvalidSource(t *testing.T) {
	client, in := correctionFixture(t, func(w http.ResponseWriter, r *http.Request, in EncounterDepartureCorrectionInput) {
		t.Error("invalid source triggered partner request")
	})
	for _, tc := range []EncounterDepartureCorrectionInput{
		{Original: in.Original, ExternalVersion: "", CorrectedAt: in.CorrectedAt},
		{Original: in.Original, ExternalVersion: "4", CorrectedAt: in.Original.Progress.StartedAt.Add(-time.Second)},
		{Original: in.Original, ExternalVersion: "4", CorrectedAt: in.Original.CompletedAt.Add(500 * time.Millisecond)},
	} {
		if client.CanReconcileEncounterDepartureCorrection(testFacility, tc) {
			t.Fatal("invalid correction source eligible")
		}
	}
}

func TestDepartureCorrectionsChainUsesLastConfirmedReceipt(t *testing.T) {
	var saved map[string]any
	var inputs []EncounterDepartureCorrectionInput
	writes := 0
	client, first := correctionFixture(t, func(w http.ResponseWriter, r *http.Request, in EncounterDepartureCorrectionInput) {
		switch {
		case r.URL.Path == conditionPath+"/"+partnerDiagnosis:
			rec := in.Original.Diagnoses[0].Source.clinicalRecord()
			rec.ID = partnerDiagnosis
			_ = json.NewEncoder(w).Encode(rec)
		case r.URL.Path == encounterPath+"/"+remoteID && r.Method == http.MethodGet:
			if saved == nil {
				saved = correctionRecord(in)
			}
			_ = json.NewEncoder(w).Encode(saved)
		case r.URL.Path == encounterPath+"/"+remoteID && r.Method == http.MethodPut:
			writes++
			version := "4"
			if writes == 2 {
				version = "5"
			}
			if r.Header.Get("If-Match") != `W/"`+version+`"` || json.NewDecoder(r.Body).Decode(&saved) != nil {
				t.Error("correction did not use latest confirmed partner version")
				w.WriteHeader(412)
				return
			}
			next := "5"
			if writes == 2 {
				next = "6"
			}
			saved["meta"] = map[string]string{"versionId": next}
			_ = json.NewEncoder(w).Encode(saved)
		default:
			w.WriteHeader(400)
		}
	})
	inputs = append(inputs, first)
	second := first
	second.Original.CompletedAt = first.CorrectedAt
	second.ExternalVersion = "5"
	second.CorrectedAt = first.CorrectedAt.Add(time.Minute)
	inputs = append(inputs, second)
	for i, input := range inputs {
		out := client.UpdateEncounterDepartureCorrection(t.Context(), testFacility, input)
		if out.Status != "accepted" || out.ExternalVersion != []string{"5", "6"}[i] {
			t.Fatalf("correction %d: %+v", i, out)
		}
	}
	if writes != 2 {
		t.Fatalf("unexpected partner writes: %d", writes)
	}
}

func TestDepartureCorrectionMinuteLengthSurvivesLostResponse(t *testing.T) {
	var saved map[string]any
	writes := 0
	client, input := correctionFixture(t, func(w http.ResponseWriter, r *http.Request, in EncounterDepartureCorrectionInput) {
		switch {
		case r.URL.Path == conditionPath+"/"+partnerDiagnosis:
			condition := in.Original.Diagnoses[0].Source.clinicalRecord()
			condition.ID = partnerDiagnosis
			_ = json.NewEncoder(w).Encode(condition)
		case r.URL.Path == encounterPath+"/"+remoteID && r.Method == http.MethodGet:
			if saved == nil {
				saved = correctionRecord(in)
				saved["length"] = map[string]any{"value": 12, "unit": "minutes", "system": "http://unitsofmeasure.org", "code": "min"}
			}
			_ = json.NewEncoder(w).Encode(saved)
		case r.URL.Path == encounterPath+"/"+remoteID && r.Method == http.MethodPut:
			writes++
			if r.Header.Get("If-Match") != `W/"4"` || json.NewDecoder(r.Body).Decode(&saved) != nil {
				t.Error("invalid version or corrected encounter")
				w.WriteHeader(http.StatusPreconditionFailed)
				return
			}
			duration := saved["length"].(map[string]any)
			if duration["value"] != float64(13) || duration["unit"] != "minutes" || saved["extension"] == nil {
				t.Error("duration or unrelated metadata was changed incorrectly")
			}
			saved["meta"] = map[string]string{"versionId": "5"}
			w.WriteHeader(http.StatusGatewayTimeout)
		default:
			t.Error("unexpected request")
			w.WriteHeader(http.StatusBadRequest)
		}
	})
	present, result := client.PreflightEncounterDepartureCorrection(t.Context(), testFacility, input)
	if result.Status != "ready" || !present || writes != 0 {
		t.Fatalf("preflight: %+v, present %v", result, present)
	}
	input.LengthPresent = &present
	if result = client.UpdateEncounterDepartureCorrection(t.Context(), testFacility, input); result.Status != "unknown" || writes != 1 {
		t.Fatalf("update: %+v, writes %d", result, writes)
	}
	duration := saved["length"]
	delete(saved, "length")
	if result = client.ReconcileEncounterDepartureCorrection(t.Context(), testFacility, input); result.Status != "needs_review" {
		t.Fatalf("missing confirmed duration accepted: %+v", result)
	}
	saved["length"] = map[string]any{"value": 12, "unit": "minutes", "system": "http://unitsofmeasure.org", "code": "min"}
	if result = client.ReconcileEncounterDepartureCorrection(t.Context(), testFacility, input); result.Status != "needs_review" {
		t.Fatalf("incorrect duration accepted: %+v", result)
	}
	saved["length"] = duration
	if result = client.ReconcileEncounterDepartureCorrection(t.Context(), testFacility, input); result.Status != "accepted" || result.ExternalVersion != "5" || writes != 1 {
		t.Fatalf("reconciliation: %+v, writes %d", result, writes)
	}
}

func TestDepartureDurationPreflightRejectsAmbiguousValues(t *testing.T) {
	for _, variant := range []string{"wrong_elapsed", "unknown_unit", "comparator", "extension", "fraction", "subminute"} {
		t.Run(variant, func(t *testing.T) {
			writes := 0
			client, input := correctionFixture(t, func(w http.ResponseWriter, r *http.Request, in EncounterDepartureCorrectionInput) {
				if r.Method == http.MethodPut {
					writes++
					t.Error("invalid duration was sent")
				}
				rec := correctionRecord(in)
				length := map[string]any{"value": 12, "unit": "minutes", "system": "http://unitsofmeasure.org", "code": "min"}
				switch variant {
				case "wrong_elapsed":
					length["value"] = 11
				case "unknown_unit":
					length["code"] = "h"
				case "comparator":
					length["comparator"] = "<"
				case "extension":
					length["extension"] = []any{map[string]string{"url": "http://example.test/custom"}}
				case "fraction":
					length["value"] = 12.5
				}
				rec["length"] = length
				_ = json.NewEncoder(w).Encode(rec)
			})
			if variant == "subminute" {
				input.CorrectedAt = input.CorrectedAt.Add(time.Second)
			}
			_, result := client.PreflightEncounterDepartureCorrection(t.Context(), testFacility, input)
			if result.Status != "needs_review" || writes != 0 {
				t.Fatalf("%s: %+v, writes %d", variant, result, writes)
			}
		})
	}
}

func TestDepartureAbsentLengthPreservesSecondPrecision(t *testing.T) {
	var stored map[string]any
	client, input := correctionFixture(t, func(w http.ResponseWriter, r *http.Request, in EncounterDepartureCorrectionInput) {
		switch {
		case r.URL.Path == conditionPath+"/"+partnerDiagnosis:
			condition := in.Original.Diagnoses[0].Source.clinicalRecord()
			condition.ID = partnerDiagnosis
			_ = json.NewEncoder(w).Encode(condition)
		case r.Method == http.MethodGet:
			if stored == nil {
				stored = correctionRecord(in)
			}
			_ = json.NewEncoder(w).Encode(stored)
		case r.Method == http.MethodPut:
			_ = json.NewDecoder(r.Body).Decode(&stored)
			if _, exists := stored["length"]; exists {
				t.Error("absent duration was invented")
			}
			stored["meta"] = map[string]string{"versionId": "5"}
			_ = json.NewEncoder(w).Encode(stored)
		}
	})
	input.CorrectedAt = input.CorrectedAt.Add(11 * time.Second)
	present, result := client.PreflightEncounterDepartureCorrection(t.Context(), testFacility, input)
	if result.Status != "ready" || present {
		t.Fatalf("preflight: %+v, present %v", result, present)
	}
	input.LengthPresent = &present
	if result = client.UpdateEncounterDepartureCorrection(t.Context(), testFacility, input); result.Status != "accepted" {
		t.Fatalf("second precision correction failed: %+v", result)
	}
}

func TestLegacyDepartureAttemptReconcilesOnlyWithoutDuration(t *testing.T) {
	var stored map[string]any
	client, original := correctionFixture(t, func(w http.ResponseWriter, r *http.Request, in EncounterDepartureCorrectionInput) {
		if stored == nil {
			stored = correctionRecord(in)
		}
		_ = json.NewEncoder(w).Encode(stored)
	})
	// A persisted attempt from before length preflight has no marker field.
	encoded, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var legacy EncounterDepartureCorrectionInput
	if err = json.Unmarshal(encoded, &legacy); err != nil || legacy.LengthPresent != nil {
		t.Fatal("legacy persisted source was not read correctly")
	}
	stored = correctionRecord(legacy)
	end := legacy.CorrectedAt.UTC().Format(time.RFC3339)
	period := stored["period"].(map[string]any)
	period["end"] = end
	history := stored["statusHistory"].([]any)
	history[1].(map[string]any)["period"].(map[string]any)["end"] = end
	history = append(history[:2], map[string]any{"status": "finished", "period": map[string]any{"start": end}})
	stored["statusHistory"] = history
	stored["meta"] = map[string]string{"versionId": "5"}
	if result := client.ReconcileEncounterDepartureCorrection(t.Context(), testFacility, legacy); result.Status != "accepted" {
		t.Fatalf("legacy attempt did not reconcile: %+v", result)
	}
	stored["length"] = map[string]any{"value": 12, "unit": "minutes", "system": "http://unitsofmeasure.org", "code": "min"}
	if result := client.ReconcileEncounterDepartureCorrection(t.Context(), testFacility, legacy); result.Status != "needs_review" {
		t.Fatalf("legacy missing-length invariant was not enforced: %+v", result)
	}
}

func TestDepartureNullLengthPreservesLegacyBehavior(t *testing.T) {
	var stored map[string]any
	client, input := correctionFixture(t, func(w http.ResponseWriter, r *http.Request, in EncounterDepartureCorrectionInput) {
		switch {
		case r.URL.Path == conditionPath+"/"+partnerDiagnosis:
			condition := in.Original.Diagnoses[0].Source.clinicalRecord()
			condition.ID = partnerDiagnosis
			_ = json.NewEncoder(w).Encode(condition)
		case r.Method == http.MethodGet:
			if stored == nil {
				stored = correctionRecord(in)
				stored["length"] = nil
			}
			_ = json.NewEncoder(w).Encode(stored)
		case r.Method == http.MethodPut:
			_ = json.NewDecoder(r.Body).Decode(&stored)
			length, exists := stored["length"]
			if !exists || length != nil {
				t.Error("null duration was not preserved")
			}
			stored["meta"] = map[string]string{"versionId": "5"}
			w.WriteHeader(http.StatusGatewayTimeout)
		}
	})
	present, result := client.PreflightEncounterDepartureCorrection(t.Context(), testFacility, input)
	if result.Status != "ready" || present {
		t.Fatalf("null duration preflight: %+v", result)
	}
	input.LengthPresent = &present
	if result = client.UpdateEncounterDepartureCorrection(t.Context(), testFacility, input); result.Status != "unknown" {
		t.Fatalf("update: %+v", result)
	}
	if result = client.ReconcileEncounterDepartureCorrection(t.Context(), testFacility, input); result.Status != "accepted" {
		t.Fatalf("null duration reconciliation: %+v", result)
	}
}
