package frontdesk

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gorm.io/gorm"
)

// Extend the isolated registration fixture with a credentialed physician and
// approved catalog revision. All subsequent clinical actions use HTTP handlers.
func prepareConditionDoctor(t *testing.T, db *gorm.DB, enc Encounter, doctor, reviewer, hash string) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.Exec("UPDATE iam.users SET role='clinician',password_hash=? WHERE id=? AND facility_id=?", hash, doctor, enc.FacilityID).Error)
	must(db.Exec("UPDATE people.staff SET user_id=? WHERE id=? AND facility_id=?", doctor, enc.DoctorStaffID, enc.FacilityID).Error)
	cred := wfID()
	before, after := time.Now().AddDate(0, 0, -2), time.Now().AddDate(0, 0, 2)
	must(db.Exec(`INSERT INTO people.assignments(id,facility_id,staff_id,unit_id,effective_from,effective_until,created_by,updated_by)
		VALUES(?,?,?,?,?,?,?,?)`, wfID(), enc.FacilityID, enc.DoctorStaffID, enc.UnitID, before, after, doctor, doctor).Error)
	must(db.Exec(`INSERT INTO people.credentials(id,facility_id,staff_id,document_type,number,issuer,valid_from,valid_until,status,created_by,prepared_by,submitted_by,reviewed_by,reviewed_at)
		VALUES(?,?,?,'test','SYN-COND','Synthetic',?,?,'approved',?,?,?,?,now())`, cred, enc.FacilityID, enc.DoctorStaffID, before, after, doctor, doctor, doctor, reviewer).Error)
	must(db.Exec(`INSERT INTO people.privileges(id,facility_id,staff_id,credential_id,unit_id,action_code,effective_from,effective_until,status,created_by,prepared_by,submitted_by,reviewed_by,reviewed_at)
		VALUES(?,?,?,?,?,'SYN_WF_CONSULT',?,?,'approved',?,?,?,?,now())`, wfID(), enc.FacilityID, enc.DoctorStaffID, cred, enc.UnitID, before, after, doctor, doctor, doctor, reviewer).Error)
	for _, entry := range []struct{ kind, code, system, mapping string }{
		{"procedure", "SYN_WF_CONSULT", "SYNTHETIC", "{}"},
		{"diagnosis", "R05", "ICD-10", `{"snomed":{"system":"http://snomed.info/sct","code":"49727002","display":"Synthetic terminology label"},"private_note":"SYN_PRIVATE"}`},
		{"diagnosis", "SYN_UNMAPPED", "LOCAL", "{}"},
	} {
		id := wfID()
		must(db.Exec(`INSERT INTO master.catalog_entries(id,lineage_id,facility_id,kind,code,name,code_system,code_version,effective_from,mapping,status,created_by,reviewed_by)
			VALUES(?,?,?,?,?,'Synthetic catalog label',?,'test',current_date-3,?::jsonb,'active',?,?)`, id, id, enc.FacilityID, entry.kind, entry.code, entry.system, entry.mapping, doctor, reviewer).Error)
	}
}

func testConditionRoundTrip(t *testing.T, call func(string, string, any, int) map[string]any, enc Encounter, partnerEncounter, ihs string) {
	t.Helper()
	base := "emr/encounters/" + enc.ID
	path := base + "/satusehat/conditions"
	partnerID := wfID()
	posts, searches := 0, 0
	var stored map[string]any
	var finished map[string]any
	writes := 0
	var onNextEncounterRead func()
	previous := http.DefaultTransport
	defer func() { http.DefaultTransport = previous }()
	http.DefaultTransport = sandboxRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/fhir-r4/v1/Encounter/"+partnerEncounter {
			if r.Method == http.MethodPut {
				writes++
				expectedVersion, resultVersion := `W/"3"`, "4"
				if writes == 2 {
					expectedVersion, resultVersion = `W/"4"`, "5"
				}
				if writes == 3 {
					expectedVersion, resultVersion = `W/"5"`, "6"
				}
				if r.Header.Get("If-Match") != expectedVersion || json.NewDecoder(r.Body).Decode(&finished) != nil {
					return nil, errors.New("unversioned synthetic encounter finish")
				}
				period := finished["period"].(map[string]any)
				start, startErr := time.Parse(time.RFC3339, period["start"].(string))
				end, endErr := time.Parse(time.RFC3339, period["end"].(string))
				if startErr != nil || endErr != nil || end.Sub(start)%time.Minute != 0 {
					t.Error("expected an exact minute synthetic encounter")
					return nil, errors.New("invalid encounter duration")
				}
				minutes := int64(end.Sub(start) / time.Minute)
				if writes == 1 {
					finished["length"] = map[string]any{"value": minutes, "unit": "minutes", "system": "http://unitsofmeasure.org", "code": "min"}
				} else {
					length, ok := finished["length"].(map[string]any)
					if !ok || length["value"] != float64(minutes) {
						t.Error("corrected duration was not updated with the departure")
						return nil, errors.New("invalid corrected duration")
					}
				}
				finished["meta"] = map[string]string{"versionId": resultVersion}
				return nil, errors.New("synthetic finish committed but response lost")
			}
			if r.Method == http.MethodGet && finished != nil {
				if onNextEncounterRead != nil {
					callback := onNextEncounterRead
					onNextEncounterRead = nil
					callback()
				}
				w := httptest.NewRecorder()
				err := json.NewEncoder(w).Encode(finished)
				return w.Result(), err
			}
		}
		if r.URL.Path == "/fhir-r4/v1/Condition/"+partnerID && r.Method == http.MethodGet {
			w := httptest.NewRecorder()
			err := json.NewEncoder(w).Encode(stored)
			return w.Result(), err
		}
		if r.URL.Path != "/fhir-r4/v1/Condition" {
			return previous.RoundTrip(r)
		}
		if r.URL.Host != "api-satusehat-stg.dto.kemkes.go.id" || r.URL.Scheme != "https" {
			return nil, errors.New("unexpected condition destination")
		}
		switch r.Method {
		case http.MethodPost:
			posts++
			raw, err := io.ReadAll(r.Body)
			if err != nil || json.Unmarshal(raw, &stored) != nil || bytes.Contains(raw, []byte("SYN_PRIVATE")) ||
				!bytes.Contains(raw, []byte("Encounter/"+partnerEncounter)) || !bytes.Contains(raw, []byte("Patient/"+ihs)) ||
				!bytes.Contains(raw, []byte("49727002")) || !bytes.Contains(raw, []byte("R05")) {
				t.Error("Condition did not use the signed codes and registered references")
				return nil, errors.New("invalid synthetic payload")
			}
			stored["id"], stored["meta"] = partnerID, map[string]string{"versionId": "1"}
			return nil, errors.New("synthetic connection lost after commit")
		case http.MethodGet:
			searches++
			if r.URL.Query().Get("encounter") != partnerEncounter || r.URL.Query().Get("subject") != ihs || stored == nil {
				return nil, errors.New("unexpected condition search")
			}
			w := httptest.NewRecorder()
			w.Header().Set("Content-Type", "application/fhir+json")
			err := json.NewEncoder(w).Encode(map[string]any{"resourceType": "Bundle", "type": "searchset", "total": 1, "entry": []any{map[string]any{"resource": stored}}})
			return w.Result(), err
		default:
			return nil, errors.New("unexpected Condition method")
		}
	})
	input := func() map[string]any {
		return map[string]any{"encounter_id": enc.ID, "patient_id": enc.CanonicalPatientID, "patient_version": 1,
			"encounter_version": enc.Version, "identity_confirmed": true, "idempotency_key": wfID()}
	}
	draft := input()
	draft["kind"], draft["title"], draft["occurred_at"] = "assessment", "Synthetic final assessment", time.Now().UTC()
	draft["content"] = map[string]any{"assessment": "SYN_PRIVATE clinical note", "diagnoses": []any{
		map[string]string{"code": "R05", "role": "primary"},
	}}
	doc := call("POST", base+"/documents", draft, 201)["item"].(map[string]any)
	final := input()
	final["version"], final["reason"] = doc["version"], "Synthetic signed review"
	call("POST", "emr/documents/"+doc["id"].(string)+"/finalize", final, 200)
	if view := call("GET", path, nil, 200); len(view["items"].([]any)) != 0 {
		t.Fatal("signed document was offered before the physician selected it for completion")
	}
	review := call("GET", base+"/completion", nil, 200)
	closeVisit := input()
	closeVisit["review_hash"], closeVisit["document_id"], closeVisit["responsible_confirmed"] = review["review_hash"], doc["id"], true
	call("POST", base+"/completion", closeVisit, 201)
	row := func(view map[string]any, code string) map[string]any {
		t.Helper()
		for _, raw := range view["items"].([]any) {
			item := raw.(map[string]any)
			if item["code"] == code {
				return item
			}
		}
		t.Fatalf("missing diagnosis %s", code)
		return nil
	}
	ready := call("GET", path, nil, 200)
	mapped := row(ready, "R05")
	if mapped["can_send"] != true || posts != 0 || searches != 0 {
		t.Fatalf("unexpected eligibility: %v, %v", ready["blockers"], mapped["blockers"])
	}
	send := map[string]any{"action": "send", "diagnosis_key": mapped["diagnosis_key"], "review_token": mapped["review_token"]}
	uncertain := row(call("POST", path, send, 200), "R05")
	if uncertain["status"] != "unknown" || uncertain["can_reconcile"] != true || uncertain["can_send"] != false || posts != 1 {
		t.Fatalf("lost response: %v / %v", uncertain["status"], uncertain["result_code"])
	}
	call("POST", path, send, 409)
	recovered := call("POST", path, map[string]any{"action": "reconcile", "diagnosis_key": mapped["diagnosis_key"], "review_token": uncertain["review_token"]}, 200)
	if got := row(recovered, "R05"); got["status"] != "accepted" || got["partner_id"] != partnerID || got["partner_version"] != "1" {
		t.Fatal("Condition did not recover the stored receipt")
	}
	call("POST", path, send, 200)
	if posts != 1 || searches != 1 {
		t.Fatal("recovery changed the other diagnosis or repeated a partner write")
	}
	finishPath := base + "/satusehat/finished"
	initial := call("GET", finishPath, nil, 200)
	if initial["can_send"] != false || initial["can_record_departure"] != true {
		t.Fatal("finish permitted before explicit departure")
	}
	alignedNow := time.Now().UTC().Truncate(time.Minute).Add(time.Duration(enc.RegisteredAt.Second()) * time.Second)
	departure := map[string]any{"departed_at": alignedNow.Add(-5 * time.Minute), "review_token": initial["review_token"]}
	readyFinish := call("POST", base+"/satusehat/departure", departure, 200)
	if readyFinish["can_send"] != true {
		t.Fatalf("expected closure readiness: %v", readyFinish["blockers"])
	}
	cmd := map[string]any{"action": "send", "review_token": readyFinish["review_token"]}
	pending := call("POST", finishPath, cmd, 200)
	if pending["status"] != "unknown" || pending["can_send"] != false || pending["can_reconcile"] != true || writes != 1 {
		t.Fatalf("uncertain closure did not require reconciliation: %v %v", pending["status"], pending["blockers"])
	}
	call("POST", finishPath, cmd, 409)
	correctionPath := base + "/satusehat/departure/corrections"
	correction := map[string]any{"departed_at": alignedNow.Add(-3 * time.Minute), "reason": "Synthetic corrected departure evidence", "review_token": pending["review_token"]}
	corrected := call("POST", correctionPath, correction, 200)
	if corrected["can_send"] != false || corrected["can_reconcile"] != true || writes != 1 {
		t.Fatal("correcting local departure must preserve reconciliation of the original request")
	}
	call("POST", correctionPath, correction, 409)
	end := call("POST", finishPath, map[string]any{"action": "reconcile", "review_token": corrected["review_token"]}, 200)
	if end["status"] != "accepted" || end["partner_id"] != partnerEncounter || end["partner_version"] != "4" || writes != 1 {
		t.Fatalf("closure receipt missing: %v %v", end["status"], end["blockers"])
	}
	found := false
	for _, blocker := range end["blockers"].([]any) {
		if blocker == "partner_correction_required" {
			found = true
		}
	}
	if !found {
		t.Fatal("corrected local time was shown without an external correction warning")
	}
	call("POST", finishPath, cmd, 200)
	publicationPath := base + "/satusehat/departure/publication"
	readyPublication := call("GET", publicationPath, nil, 200)
	if readyPublication["can_send"] != true {
		t.Fatalf("corrected departure is not ready: %v", readyPublication["blockers"])
	}
	publish := map[string]any{"action": "send", "review_token": readyPublication["review_token"]}
	lostPublication := call("POST", publicationPath, publish, 200)
	if lostPublication["status"] != "unknown" || lostPublication["can_reconcile"] != true || writes != 2 {
		t.Fatal("uncertain correction did not preserve reconciliation")
	}
	call("POST", publicationPath, publish, 409)
	localDuringPending := call("GET", finishPath, nil, 200)
	nextLocal := map[string]any{"departed_at": alignedNow.Add(-time.Minute), "reason": "Synthetic later corrected evidence", "review_token": localDuringPending["review_token"]}
	call("POST", correctionPath, nextLocal, 200)
	lostPublication = call("GET", publicationPath, nil, 200)
	if lostPublication["can_send"] != false || lostPublication["can_reconcile"] != true {
		t.Fatal("local edit enabled sending while previous remote outcome was uncertain")
	}
	foundPublication := call("POST", publicationPath, map[string]any{"action": "reconcile", "review_token": lostPublication["review_token"]}, 200)
	if foundPublication["status"] != "not_sent" || foundPublication["can_send"] != true || foundPublication["partner_id"] != partnerEncounter || foundPublication["partner_version"] != "5" || writes != 2 {
		t.Fatalf("correction receipt missing: %v %v", foundPublication["status"], foundPublication["blockers"])
	}
	nextSend := map[string]any{"action": "send", "review_token": foundPublication["review_token"]}
	nextPending := call("POST", publicationPath, nextSend, 200)
	if nextPending["status"] != "unknown" || nextPending["can_reconcile"] != true || writes != 3 {
		t.Fatal("second correction did not use the previous confirmed version")
	}
	last := call("POST", publicationPath, map[string]any{"action": "reconcile", "review_token": nextPending["review_token"]}, 200)
	if last["status"] != "accepted" || last["partner_version"] != "6" || writes != 3 {
		t.Fatal("second correction did not reconcile against the final version")
	}
	after := call("GET", finishPath, nil, 200)
	for _, blocker := range after["blockers"].([]any) {
		if blocker == "partner_correction_required" {
			t.Fatal("confirmed correction is still shown as outstanding")
		}
	}
	past := alignedNow
	current := call("POST", correctionPath, map[string]any{
		"departed_at": past.Add(-4 * time.Minute), "reason": "Synthetic third local correction", "review_token": after["review_token"],
	}, 200)
	nextReady := call("GET", publicationPath, nil, 200)
	onNextEncounterRead = func() {
		call("POST", correctionPath, map[string]any{
			"departed_at": past.Add(-2 * time.Minute), "reason": "Synthetic concurrent local correction", "review_token": current["review_token"],
		}, 200)
	}
	call("POST", publicationPath, map[string]any{"action": "send", "review_token": nextReady["review_token"]}, 409)
	if writes != 3 || onNextEncounterRead != nil {
		t.Fatal("source changed during partner preflight but an outdated PUT was attempted")
	}
}
