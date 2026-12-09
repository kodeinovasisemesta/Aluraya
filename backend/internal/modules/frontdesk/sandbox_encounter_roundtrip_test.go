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

	"aluraya/backend/internal/modules/emr"
	"aluraya/backend/internal/modules/identity"
	identityapi "aluraya/backend/internal/modules/identity/api"
	masterapi "aluraya/backend/internal/modules/master/api"
	"aluraya/backend/internal/modules/mpi"
	peopleapi "aluraya/backend/internal/modules/people/api"
	"aluraya/backend/internal/platform/satusehat"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// Capture only the sandbox boundary. All local HTTP handlers, session checks,
// FHIR serialization, identity matching and publication persistence run normally.
type sandboxRoundTrip func(*http.Request) (*http.Response, error)

func (f sandboxRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func testEncounterRoundTrip(t *testing.T, desk *Service, p identityapi.Principal, enc Encounter) {
	t.Helper()
	const nik = "9271060312000001"
	const ihs = "P02478375538"
	const origin = "http://localhost:3000"
	remoteID := wfID()
	for key, value := range map[string]string{
		"SATUSEHAT_MODE": "sandbox", "SATUSEHAT_SANDBOX_FACILITY_ID": p.FacilityID,
		"SATUSEHAT_SANDBOX_UNIT_ID": enc.UnitID, "SATUSEHAT_SANDBOX_STAFF_ID": enc.DoctorStaffID,
		"SATUSEHAT_SANDBOX_LOCATION_ID": wfID(), "SATUSEHAT_SANDBOX_ORGANIZATION_ID": "10000004",
		"SATUSEHAT_SANDBOX_PRACTITIONER_ID": "10009880728", "SATUSEHAT_SANDBOX_CLIENT_ID": "synthetic-client",
		"SATUSEHAT_SANDBOX_CLIENT_SECRET": "synthetic-token-secret",
	} {
		t.Setenv(key, value)
	}
	partner, err := satusehat.NewFromEnv("test")
	if err != nil {
		t.Fatal(err)
	}

	posts, searches := 0, 0
	reads, patches := 0, 0
	var stored map[string]any
	oldTransport := http.DefaultTransport
	defer func() { http.DefaultTransport = oldTransport }()
	http.DefaultTransport = sandboxRoundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api-satusehat-stg.dto.kemkes.go.id" || r.URL.Scheme != "https" {
			return nil, errors.New("unexpected sandbox destination")
		}
		out := httptest.NewRecorder()
		out.Header().Set("Content-Type", "application/json")
		var data any
		switch {
		case r.URL.Path == "/oauth2/v1/accesstoken" && r.Method == "POST":
			data = map[string]any{"access_token": "local-token", "token_type": "Bearer", "expires_in": "3600"}
		case r.URL.Path == "/fhir-r4/v1/Patient" && r.Method == "GET":
			if r.URL.Query().Get("identifier") != "https://fhir.kemkes.go.id/id/nik|"+nik {
				return nil, errors.New("unexpected synthetic patient search")
			}
			data = map[string]any{"resourceType": "Bundle", "type": "searchset", "total": 1, "entry": []any{map[string]any{"resource": map[string]any{
				"resourceType": "Patient", "active": true, "id": ihs, "identifier": []any{
					map[string]string{"system": "https://fhir.kemkes.go.id/id/nik", "value": nik},
					map[string]string{"system": "https://fhir.kemkes.go.id/id/ihs-number", "value": ihs},
				},
			}}}}
		case r.URL.Path == "/fhir-r4/v1/Encounter" && r.Method == "POST":
			posts++
			body, readErr := io.ReadAll(r.Body)
			if readErr != nil || json.Unmarshal(body, &stored) != nil || bytes.Contains(body, []byte(nik)) || bytes.Contains(body, []byte("Synthetic Workflow Patient")) {
				t.Error("invalid registration payload")
				return nil, errors.New("invalid payload")
			}
			stored["id"] = remoteID
			stored["meta"] = map[string]string{"versionId": "2"}
			// The partner committed, but the client never received its response.
			return nil, errors.New("synthetic response lost")
		case r.URL.Path == "/fhir-r4/v1/Encounter" && r.Method == "GET":
			searches++
			if r.URL.Query().Get("subject") != ihs || stored == nil {
				return nil, errors.New("unexpected reconciliation query")
			}
			data = map[string]any{"resourceType": "Bundle", "type": "searchset", "total": 1, "entry": []any{map[string]any{"resource": stored}}}
		case r.URL.Path == "/fhir-r4/v1/Encounter/"+remoteID && r.Method == "GET":
			reads++
			data = stored
		case r.URL.Path == "/fhir-r4/v1/Encounter/"+remoteID && r.Method == "PATCH":
			patches++
			var ops []struct {
				Op, Path string
				Value    any
			}
			if r.Header.Get("If-Match") != `W/"2"` || stored["status"] != "arrived" ||
				json.NewDecoder(r.Body).Decode(&ops) != nil || len(ops) != 2 {
				t.Error("expected a versioned update of the existing arrival")
				return nil, errors.New("invalid update")
			}
			for _, op := range ops {
				if op.Op != "replace" || (op.Path != "/status" && op.Path != "/statusHistory") {
					t.Error("unexpected change outside the two status fields")
					return nil, errors.New("unexpected patch")
				}
				stored[op.Path[1:]] = op.Value
			}
			stored["meta"] = map[string]string{"versionId": "3"}
			return nil, errors.New("synthetic update response lost after commit")
		default:
			return nil, errors.New("unexpected sandbox operation")
		}
		if err := json.NewEncoder(out).Encode(data); err != nil {
			return nil, err
		}
		return out.Result(), nil
	})

	// The workflow fixture has already checked in this synthetic patient.
	db := desk.db
	err = db.Exec("INSERT INTO mpi.identifiers (id,facility_id,patient_id,system,value,normalized_value,created_by) VALUES (?,?,?,'nik',?,?,?)", wfID(), p.FacilityID, enc.CanonicalPatientID, nik, nik, p.ID).Error
	if err != nil {
		t.Fatal(err)
	}
	userID, password := wfID(), "synthetic-encounter-roundtrip-password"
	email := userID + "@example.test"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Exec("INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,'Synthetic integration operator',?,'admin',?,?)", userID, email, string(hash), p.FacilityID, enc.UnitID).Error; err != nil {
		t.Fatal(err)
	}
	access, err := identity.New(db, identity.Config{Environment: "test", SessionTTL: time.Hour, TrustedOrigins: []string{origin}, EncryptionKey: bytes.Repeat([]byte{4}, 32)})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	access.RegisterRoutes(mux)
	patients := mpi.New(db)
	patients.SetIHSProvider(partner)
	patients.RegisterRoutes(mux, access)
	desk.RegisterWorkflowRoutes(mux, access)
	desk.RegisterSandboxEncounter(mux, access, partner, patients.CurrentSandboxIHS)
	desk.RegisterSandboxEncounterProgress(mux, access, partner, patients.CurrentSandboxIHS)
	clinical := emr.New(db, emr.Ports{Encounters: desk, MPIResolver: patients, MPIReferences: patients, MPIIdentitySnapshots: patients,
		AuthorizeDoctor: peopleapi.ValidateClinicalDoctor, ResolveCatalog: masterapi.LookupClinicalReference})
	clinical.RegisterRoutes(mux, access)
	clinical.RegisterOutpatientCompletion(mux, access)
	clinical.RegisterSandboxConditions(mux, access, partner, desk.SandboxConditionEncounter(partner, patients.CurrentSandboxIHS))
	clinical.RegisterSandboxFinished(mux, access, partner, desk.SandboxConditionEncounter(partner, patients.CurrentSandboxIHS), desk.SandboxFinishedEncounter(partner, patients.CurrentSandboxIHS))
	clinical.RegisterSandboxDeparturePublication(mux, access, partner, desk.SandboxConditionEncounter(partner, patients.CurrentSandboxIHS), desk.SandboxFinishedEncounter(partner, patients.CurrentSandboxIHS))
	var cookie *http.Cookie
	var csrf string
	call := func(method, path string, body any, expected int) map[string]any {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(method, "/api/v1/"+path, bytes.NewReader(payload))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		r.RemoteAddr = "[fd01:" + userID[:4] + "::3]:1444"
		if cookie != nil {
			r.AddCookie(cookie)
			r.Header.Set("X-CSRF-Token", csrf)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != expected {
			t.Fatalf("%s %s returned %d (%s)", method, path, w.Code, w.Body.String())
		}
		if path == "auth/login" {
			cookie = w.Result().Cookies()[0]
		}
		var result map[string]any
		if err = json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	csrf = call("POST", "auth/login", map[string]string{"email": email, "password": password}, 200)["csrf_token"].(string)
	registration := "frontdesk/encounters/" + enc.ID + "/satusehat"
	ihsPath := "mpi/patients/" + enc.CanonicalPatientID + "/ihs"
	if state := call("GET", registration, nil, 200); state["can_send"] != false {
		t.Fatal("missing MPI evidence should prevent dispatch")
	}
	before := call("GET", ihsPath, nil, 200)
	matched := call("POST", ihsPath, map[string]any{"patient_version": before["patient_version"], "revision": before["revision"]}, 200)
	if matched["ihs_id"] != ihs {
		t.Fatal("expected a confirmed sandbox subject")
	}
	ready := call("GET", registration, nil, 200)
	if ready["can_send"] != true {
		t.Fatalf("registration prerequisites: %v", ready["blockers"])
	}
	send := map[string]any{"action": "send", "review_token": ready["review_token"]}
	unknown := call("POST", registration, send, 200)
	if unknown["status"] != "unknown" || unknown["can_send"] != false || unknown["can_reconcile"] != true {
		t.Fatal("ambiguous create allowed a duplicate send")
	}
	call("POST", registration, send, 409)
	recovered := call("POST", registration, map[string]any{"action": "reconcile", "review_token": unknown["review_token"]}, 200)
	if recovered["status"] != "accepted" || recovered["partner_id"] != remoteID || recovered["partner_version"] != "2" || recovered["source_changed"] != false {
		t.Fatalf("receipt mismatch: status %v blockers %v", recovered["status"], recovered["blockers"])
	}
	if replay := call("POST", registration, send, 200); replay["partner_id"] != remoteID || posts != 1 || searches != 1 {
		t.Fatal("replaying lost create did not reuse the recovered receipt")
	}
	var attempts, receipts int64
	if err = db.Table("frontdesk.sandbox_encounter_attempts").Where("encounter_id=?", enc.ID).Count(&attempts).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Table("frontdesk.sandbox_encounter_receipts").Where("encounter_id=?", enc.ID).Count(&receipts).Error; err != nil {
		t.Fatal(err)
	}
	if attempts != 2 || receipts != 1 {
		t.Fatal("expected one send, one reconciliation and one receipt")
	}

	progress := registration + "/in-progress"
	if v := call("GET", progress, nil, 200); v["can_send"] != false || v["doctor_started_at"] != nil {
		t.Fatal("arrival alone made the doctor start publishable")
	}
	// Use the normal authenticated queue actions, including the interrupted and
	// resumed service. The second start must preserve the original clinical time.
	previousClock := desk.now
	defer func() { desk.now = previousClock }()
	clock := enc.RegisteredAt.Add(10 * time.Minute).UTC()
	desk.now = func() time.Time { return clock }
	var firstStart time.Time
	for _, stage := range []string{"registration", "clinic", "doctor"} {
		var ticket QueueTicket
		if err := db.Where("facility_id=? AND encounter_id=? AND stage=?", p.FacilityID, enc.ID, stage).Take(&ticket).Error; err != nil {
			t.Fatal(err)
		}
		actions := []string{"call", "start", "finish"}
		if stage == "doctor" {
			actions = []string{"call", "start", "skip", "call", "start"}
		}
		for _, action := range actions {
			clock = clock.Add(time.Minute)
			command := map[string]any{"version": ticket.Version, "idempotency_key": wfID()}
			if action == "skip" {
				command["reason"] = "Synthetic pause"
			}
			res := call("POST", "frontdesk/queue/"+ticket.ID+"/"+action, command, 200)
			ticket.Version = int64(res["item"].(map[string]any)["version"].(float64))
			if stage == "doctor" && action == "start" && firstStart.IsZero() {
				firstStart = clock
			}
		}
	}
	progressReady := call("GET", progress, nil, 200)
	stamp, _ := progressReady["doctor_started_at"].(string)
	start, parseErr := time.Parse(time.RFC3339Nano, stamp)
	if parseErr != nil || !start.Equal(firstStart) || progressReady["can_send"] != true || patches != 0 || reads != 0 {
		t.Fatalf("expected first service time with explicit dispatch: %v %v", progressReady["status"], progressReady["blockers"])
	}
	update := map[string]any{"action": "send", "review_token": progressReady["review_token"]}
	lost := call("POST", progress, update, 200)
	if lost["status"] != "unknown" || lost["can_send"] != false || lost["can_reconcile"] != true || patches != 1 {
		t.Fatal("ambiguous PATCH did not require read-only recovery")
	}
	call("POST", progress, update, 409)
	confirmed := call("POST", progress, map[string]any{"action": "reconcile", "review_token": lost["review_token"]}, 200)
	if confirmed["status"] != "accepted" || confirmed["partner_version"] != "3" || confirmed["partner_id"] != remoteID {
		t.Fatalf("doctor start was not recovered: %v %v", confirmed["status"], confirmed["result_code"])
	}
	replay := call("POST", progress, update, 200)
	arrival := call("GET", registration, nil, 200)
	if posts != 1 || searches != 1 || reads != 2 || patches != 1 || replay["partner_id"] != remoteID || arrival["partner_version"] != "2" {
		t.Fatal("replay or reconciliation changed the registration receipt or repeated partner writes")
	}
	lookupFinished := desk.SandboxFinishedEncounter(partner, patients.CurrentSandboxIHS)
	if err = db.Transaction(func(tx *gorm.DB) error {
		binding, err := lookupFinished(t.Context(), tx, p.FacilityID, enc.ID)
		if err != nil {
			return err
		}
		if len(binding.Blockers) != 0 || binding.PartnerID != remoteID || binding.ProgressVersion != "3" ||
			binding.Progress.ExternalID != remoteID || !binding.Progress.StartedAt.Equal(firstStart) {
			t.Fatal("finished encounter binding lost the acknowledged doctor-start source")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// Audit records use local references, never the upstream identifier or NIK.
	var count int64
	if err = db.Table("audit.events").Where("facility_id=? AND action LIKE 'frontdesk.sandbox_encounter.%' AND (details::text LIKE ? OR details::text LIKE ?)", p.FacilityID, "%"+nik+"%", "%"+ihs+"%").Count(&count).Error; err != nil || count != 0 {
		t.Fatal("unexpected patient data in publication audit")
	}

	conditionPath := "emr/encounters/" + enc.ID + "/satusehat/conditions"
	call("GET", conditionPath, nil, 403) // the integration operator has no treating relationship
	prepareConditionDoctor(t, db, enc, p.ID, userID, string(hash))
	cookie, csrf = nil, ""
	csrf = call("POST", "auth/login", map[string]string{"email": p.ID + "@example.test", "password": password}, 200)["csrf_token"].(string)
	testConditionRoundTrip(t, call, enc, remoteID, ihs)
}
