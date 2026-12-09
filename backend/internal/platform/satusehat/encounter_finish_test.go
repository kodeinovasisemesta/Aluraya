package satusehat

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestFinishLostResponseReconcilesWithoutDuplicateWrite(t *testing.T) {
	var in EncounterFinishInput
	var saved map[string]json.RawMessage
	writes := 0
	client, reg := configuredClinicalClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == conditionPath+"/"+partnerDiagnosis:
			condition := in.Diagnoses[0].Source.clinicalRecord()
			condition.ID = partnerDiagnosis
			_ = json.NewEncoder(w).Encode(condition)
		case r.URL.Path == encounterPath+"/"+remoteID && r.Method == http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			if saved != nil {
				_ = json.NewEncoder(w).Encode(saved)
				return
			}
			record := progressedResource(in.Progress)
			_ = json.NewEncoder(w).Encode(struct {
				encounterResource
				Language string `json:"language"`
			}{record, "id"})
		case r.URL.Path == encounterPath+"/"+remoteID && r.Method == http.MethodPut:
			writes++
			if r.Header.Get("If-Match") != `W/"3"` || json.NewDecoder(r.Body).Decode(&saved) != nil {
				t.Error("missing version guard or invalid body")
				w.WriteHeader(400)
				return
			}
			if string(saved["language"]) != `"id"` {
				t.Error("partner field not preserved")
			}
			saved["meta"] = json.RawMessage(`{"versionId":"4"}`)
			w.WriteHeader(http.StatusGatewayTimeout)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(400)
		}
	})
	started := reg.RegisteredAt.Add(10 * time.Minute)
	source := ConditionInput{Registration: reg, ExternalEncounterID: remoteID, SourceID: diagnosisSource, ICD10Code: "R51", ICD10Display: "Headache", SNOMEDCode: "25064002", SNOMEDDisplay: "Headache (finding)", RecordedAt: started.Add(time.Minute)}
	in = EncounterFinishInput{Progress: EncounterProgressInput{Registration: reg, ExternalID: remoteID, ExternalVersion: "3", StartedAt: started}, CompletedAt: started.Add(2 * time.Minute), Diagnoses: []EncounterFinishDiagnosis{{ConditionID: partnerDiagnosis, Role: "primary", Source: source}}}
	lateDocumentation := in
	lateDocumentation.Diagnoses = append([]EncounterFinishDiagnosis(nil), in.Diagnoses...)
	lateDocumentation.Diagnoses[0].Source.RecordedAt = in.CompletedAt.Add(time.Minute)
	if !client.CanReconcileEncounterFinish(testFacility, lateDocumentation) {
		t.Fatal("diagnosis signed after documented departure was rejected")
	}
	if got := client.UpdateEncounterFinish(t.Context(), testFacility, in); got.Status != "unknown" {
		t.Fatalf("expected unknown, got %+v", got)
	}
	if got := client.ReconcileEncounterFinish(t.Context(), testFacility, in); got.Status != "accepted" || got.ExternalVersion != "4" {
		t.Fatalf("expected accepted, got %+v", got)
	}
	if got := client.UpdateEncounterFinish(t.Context(), testFacility, in); got.Status != "found" || writes != 1 {
		t.Fatalf("repeat changed remote: %+v writes %d", got, writes)
	}
}

func TestFinishRejectsDuplicateOrUnmatchedConditions(t *testing.T) {
	var in EncounterFinishInput
	writes := 0
	client, reg := configuredClinicalClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			writes++
			w.WriteHeader(500)
			return
		}
		if r.URL.Path == encounterPath+"/"+remoteID {
			record := progressedResource(in.Progress)
			_ = json.NewEncoder(w).Encode(record)
			return
		}
		if r.URL.Path == conditionPath+"/"+partnerDiagnosis {
			record := in.Diagnoses[0].Source.clinicalRecord()
			record.ID = partnerDiagnosis
			record.Subject.Reference = "Patient/P99999999999"
			_ = json.NewEncoder(w).Encode(record)
			return
		}
		w.WriteHeader(404)
	})
	started := reg.RegisteredAt.Add(10 * time.Minute)
	source := ConditionInput{Registration: reg, ExternalEncounterID: remoteID, SourceID: diagnosisSource, ICD10Code: "R51", ICD10Display: "Headache", SNOMEDCode: "25064002", SNOMEDDisplay: "Headache (finding)", RecordedAt: started.Add(time.Minute)}
	in = EncounterFinishInput{Progress: EncounterProgressInput{Registration: reg, ExternalID: remoteID, ExternalVersion: "3", StartedAt: started}, CompletedAt: started.Add(2 * time.Minute), Diagnoses: []EncounterFinishDiagnosis{{ConditionID: partnerDiagnosis, Role: "primary", Source: source}}}
	if out := client.UpdateEncounterFinish(t.Context(), testFacility, in); out.Status != "rejected" || writes != 0 {
		t.Fatalf("unmatched Condition: %+v", out)
	}
	in.Diagnoses = append(in.Diagnoses, in.Diagnoses[0])
	in.Diagnoses[1].Role = "secondary"
	if client.CanReconcileEncounterFinish(testFacility, in) {
		t.Fatal("duplicate ID accepted")
	}
}
