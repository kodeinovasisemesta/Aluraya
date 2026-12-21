package emr

import (
	"aluraya/backend/internal/modules/frontdesk"
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	"aluraya/backend/internal/modules/identity"
	"aluraya/backend/internal/modules/mpi"
	"aluraya/backend/internal/platform/audit"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestClinicalCoreIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires migrated dedicated _test PostgreSQL")
	}
	u, e := url.Parse(dsn)
	if e != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("dedicated _test database required")
	}
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal("connect testDB")
	}
	sql, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = sql.Close() })
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	id := func() string { v, e := audit.NewID(); must(e); return v }
	ctx := context.Background()
	facility, unit, staff, actor, other := id(), id(), id(), id(), id()
	now := time.Now().UTC().Truncate(time.Second)
	password := "Synthetic Clinical Core Password"
	hash, e := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	must(e)
	for _, a := range []string{actor, other} {
		must(db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,?,?,'clinician',?,?)`, a, a+"@example.test", "Synthetic Clinical Doctor", string(hash), facility, unit).Error)
	}
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','SYN_CORE_FAC','Synthetic Clinical Facility',?)`, facility, facility, actor).Error)
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'unit',?,'SYN_CORE_UNIT','Synthetic Clinical Unit',?)`, unit, facility, facility, actor).Error)
	must(db.Exec(`INSERT INTO people.staff(id,facility_id,employee_code,name,profession,user_id,created_by,updated_by) VALUES(?,?,'SYN_CORE_DOC','Synthetic Clinical Doctor','doctor',?,?,?)`, staff, facility, actor, actor, actor).Error)
	patient := mpi.Patient{ID: id(), FacilityID: facility, MRN: "SYN-" + id(), Name: "Synthetic Clinical Patient", Sex: "unknown", IdentityStatus: "unverified", IdentityKind: "known", VerificationSource: "unknown", Status: "active", Version: 1, Phone: "+62000099888", Email: "private-clinical@example.test", CreatedBy: actor, UpdatedBy: actor, CreatedAt: now, UpdatedAt: now}
	must(db.Create(&patient).Error)
	doctorJSON, _ := json.Marshal(frontdesk.DoctorRef{ID: staff, UserID: actor, Name: "Synthetic Clinical Doctor", UnitID: unit, ActionCode: "SYN_CORE_CONSULT", Version: 1})
	schedule := frontdesk.Schedule{ID: id(), FacilityID: facility, Code: "SYN_CORE_SESSION", Name: "Synthetic Clinical Session", UnitID: unit, DoctorStaffID: staff, ActionCode: "SYN_CORE_CONSULT", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour), Quota: 5, Status: "published", PublishedAt: &now, Version: 1, UnitSnapshot: json.RawMessage(`{}`), DoctorSnapshot: doctorJSON, CreatedBy: actor, UpdatedBy: actor, CreatedAt: now, UpdatedAt: now}
	must(db.Create(&schedule).Error)
	scheduleJSON, _ := json.Marshal(schedule)
	booking := frontdesk.Booking{ID: id(), FacilityID: facility, ScheduleID: schedule.ID, OriginalPatientID: patient.ID, CanonicalPatientID: patient.ID, UnitID: unit, DoctorStaffID: staff, ServiceDate: now.Format("2006-01-02"), PatientSnapshot: json.RawMessage(`{}`), ScheduleSnapshot: scheduleJSON, CoverageSnapshot: json.RawMessage(`{}`), Priority: "normal", Status: "booked", Version: 1, CreatedBy: actor, UpdatedBy: actor, CreatedAt: now, UpdatedAt: now}
	must(db.Create(&booking).Error)
	encounter := frontdesk.Encounter{ID: id(), FacilityID: facility, BookingID: booking.ID, ScheduleID: schedule.ID, OriginalPatientID: patient.ID, CanonicalPatientID: patient.ID, UnitID: unit, DoctorStaffID: staff, ServiceDate: booking.ServiceDate, PatientSnapshot: json.RawMessage(`{}`), ScheduleSnapshot: scheduleJSON, CoverageSnapshot: json.RawMessage(`{}`), AdministrativeStatus: "registered", ClinicalStatus: "not_documented", FinancialStatus: "not_invoiced", Version: 1, RegisteredBy: actor, UpdatedBy: actor, RegisteredAt: now, UpdatedAt: now}
	must(db.Create(&encounter).Error)
	must(db.Model(&booking).Updates(map[string]any{"status": "checked_in", "encounter_id": encounter.ID, "version": 2}).Error)
	mpiSvc := mpi.New(db)
	fdSvc := frontdesk.New(db, frontdesk.Ports{})
	qualified := true
	ports := Ports{Encounters: fdSvc, Worklist: fdSvc, MPIResolver: mpiSvc, MPIReferences: mpiSvc, MPIIdentitySnapshots: mpiSvc, MPIReferenceGroups: mpiSvc, AuthorizeDoctor: func(ctx context.Context, tx *gorm.DB, f, a, s, u, action string, at time.Time) (json.RawMessage, error) {
		if !qualified || f != facility || a != actor || s != staff || u != unit || !emrTx(tx) {
			return nil, errors.New("not qualified")
		}
		return json.RawMessage(`{"name":"Synthetic Clinical Doctor","privilege_version":1}`), nil
	}, ResolveCatalog: func(ctx context.Context, tx *gorm.DB, f, kind, code string, at time.Time) (json.RawMessage, error) {
		if f != facility || !strings.HasPrefix(code, "SYN_CORE_") {
			return nil, errors.New("not approved")
		}
		return json.Marshal(map[string]any{"id": id(), "kind": kind, "code": code, "name": "Synthetic Reference", "version": 1})
	}, ResolveDrug: func(ctx context.Context, tx *gorm.DB, f, code string, at time.Time) (json.RawMessage, error) {
		return json.RawMessage(`{"code":"SYN_CORE_DRUG"}`), nil
	}, ResolveTemplate: func(ctx context.Context, tx *gorm.DB, f, template string) (json.RawMessage, error) {
		if f != facility {
			return nil, errors.New("foreign template")
		}
		return json.Marshal(map[string]any{"id": template, "type": "clinical_template", "status": "active", "body": "Synthetic consent form", "sha256": strings.Repeat("a", 64)})
	}}
	svc := New(db, ports)
	svc.now = func() time.Time { return now }
	access, e := identity.New(db, identity.Config{Environment: "development", SessionTTL: time.Hour, TrustedOrigins: []string{"http://localhost:3000"}, EncryptionKey: bytes.Repeat([]byte{13}, 32), RequireAdminMFA: false})
	must(e)
	mux := http.NewServeMux()
	access.RegisterRoutes(mux)
	svc.RegisterRoutes(mux, access)
	type session struct {
		cookie *http.Cookie
		csrf   string
	}
	call := func(method, path string, body any, a *session) *httptest.ResponseRecorder {
		var raw []byte
		if body != nil {
			raw, _ = json.Marshal(body)
		}
		r := httptest.NewRequest(method, "/api/v1/emr/"+path, bytes.NewReader(raw))
		if strings.HasPrefix(path, "auth/") {
			r = httptest.NewRequest(method, "/api/v1/"+path, bytes.NewReader(raw))
		}
		r.RemoteAddr = "[fd07:" + actor[:4] + "::1]:1234"
		r.Header.Set("Origin", "http://localhost:3000")
		r.Header.Set("Content-Type", "application/json")
		if a != nil {
			r.AddCookie(a.cookie)
			r.Header.Set("X-CSRF-Token", a.csrf)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	object := func(w *httptest.ResponseRecorder, status int) map[string]any {
		t.Helper()
		if w.Code != status {
			t.Fatalf("expected HTTP%d got%d: %s", status, w.Code, w.Body.String())
		}
		var value map[string]any
		must(json.Unmarshal(w.Body.Bytes(), &value))
		return value
	}
	item := func(w *httptest.ResponseRecorder, status int) map[string]any {
		t.Helper()
		return object(w, status)["item"].(map[string]any)
	}
	login := func(a string) *session {
		w := call("POST", "auth/login", map[string]any{"email": a + "@example.test", "password": password}, nil)
		value := object(w, 200)
		return &session{cookie: w.Result().Cookies()[0], csrf: value["csrf_token"].(string)}
	}
	a, b := login(actor), login(other)
	object(call("GET", "encounters/"+encounter.ID+"/context", nil, nil), 401)
	object(call("GET", "encounters/"+encounter.ID+"/context", nil, b), 403)
	bound := object(call("GET", "encounters/"+encounter.ID+"/context", nil, a), 200)
	if strings.Contains(string(mustJSON(bound)), patient.Phone) {
		t.Fatal("clinical context leaked contact")
	}
	contextInput := ContextInput{EncounterID: encounter.ID, PatientID: patient.ID, PatientVersion: 1, EncounterVersion: 1, IdentityConfirmed: true}
	input := DocumentInput{ContextInput: contextInput, IdempotencyKey: id(), Kind: "soap", Title: "Synthetic SOAP", OccurredAt: now, Content: Content{Subjective: "Synthetic symptom statement", Objective: "Synthetic examination statement", Assessment: "Synthetic assessment", Plan: "Synthetic plan without treatment recommendation", Diagnoses: []Diagnosis{{Code: "SYN_CORE_DX", Role: "primary"}}, Vitals: []Vital{{Code: "temperature", Value: "36.5000", Unit: "C", OccurredAt: now}}}}
	bad := input
	bad.PatientID = id()
	object(call("POST", "encounters/"+encounter.ID+"/documents", bad, a), 409)
	created := item(call("POST", "encounters/"+encounter.ID+"/documents", input, a), 201)
	docID := created["id"].(string)
	if item(call("POST", "encounters/"+encounter.ID+"/documents", input, a), 200)["id"] != docID {
		t.Fatal("create replay changed document")
	}
	edits := make(chan *httptest.ResponseRecorder, 2)
	var wg sync.WaitGroup
	for _, text := range []string{"Synthetic plan first edit", "Synthetic plan second edit"} {
		wg.Add(1)
		go func(text string) {
			defer wg.Done()
			edit := input
			edit.IdempotencyKey = emrID()
			edit.Version = 1
			edit.Content.Plan = text
			edits <- call("PATCH", "documents/"+docID, edit, a)
		}(text)
	}
	wg.Wait()
	close(edits)
	success, conflicts := 0, 0
	for w := range edits {
		if w.Code == 200 {
			success++
		} else if w.Code == 409 {
			conflicts++
		} else {
			t.Fatalf("edit response%d:%s", w.Code, w.Body.String())
		}
	}
	if success != 1 || conflicts != 1 {
		t.Fatal("parallel edits did not yield one winner")
	}
	action := ActionInput{ContextInput: contextInput, IdempotencyKey: id(), Version: 2}
	final := item(call("POST", "documents/"+docID+"/finalize", action, a), 200)
	if final["status"] != "final" || len(final["sha256"].(string)) != 64 {
		t.Fatal("final evidence missing")
	}
	proof := final["attestation"].(map[string]any)
	evidence, e := canonicalEvidence(proof["evidence"])
	must(e)
	sum := sha256.Sum256(evidence)
	if hex.EncodeToString(sum[:]) != final["sha256"] {
		t.Fatal("canonical final evidence does not reproduce")
	}
	finalEdit := input
	finalEdit.Version = 3
	finalEdit.IdempotencyKey = id()
	object(call("PATCH", "documents/"+docID, finalEdit, a), 409)
	if e = db.Model(&Document{}).Where("id=?", docID).Update("title", "tampered").Error; e == nil {
		t.Fatal("SQL overwrote final document")
	}
	if e = db.Model(&DocumentHistory{}).Where("document_id=?", docID).Update("action", "tampered").Error; e == nil {
		t.Fatal("runtime rewrote document history")
	}
	export := call("GET", "documents/"+docID+"/export?format=markdown", nil, a)
	if export.Code != 200 || !strings.Contains(export.Body.String(), "bukan TTE tersertifikasi") || !strings.Contains(export.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal("authorized export proof unavailable")
	}
	object(call("GET", "documents/"+docID+"/export", nil, b), 403)
	addendum := map[string]any{}
	raw := mustJSON(input)
	must(json.Unmarshal(raw, &addendum))
	addendum["idempotency_key"] = id()
	addendum["reason"] = "Synthetic clarification of original final note"
	newDoc := item(call("POST", "documents/"+docID+"/addenda", addendum, a), 201)
	if newDoc["addendum_of_id"] != docID {
		t.Fatal("addendum lost original ref")
	}
	original := object(call("GET", "documents/"+docID, nil, a), 200)["item"].(map[string]any)
	if original["sha256"] != final["sha256"] {
		t.Fatal("addendum changed original")
	}
	// Current treatment context may read validated historical notes, not another
	// episode's unfinished drafts, even when authored by the same doctor.
	oldBooking := booking
	oldBooking.ID = id()
	oldBooking.Status = "cancelled"
	oldBooking.EncounterID = nil
	oldBooking.Version = 1
	must(db.Create(&oldBooking).Error)
	oldEncounter := encounter
	oldEncounter.ID = id()
	oldEncounter.BookingID = oldBooking.ID
	oldEncounter.AdministrativeStatus = "completed"
	must(db.Create(&oldEncounter).Error)
	historicalInput := input
	historicalInput.EncounterID = oldEncounter.ID
	historicalInput.IdempotencyKey = id()
	historical := item(call("POST", "encounters/"+oldEncounter.ID+"/documents", historicalInput, a), 201)
	historicalID := historical["id"].(string)
	containsDoc := func(value map[string]any, wanted string) bool {
		for _, v := range value["documents"].([]any) {
			if v.(map[string]any)["id"] == wanted {
				return true
			}
		}
		return false
	}
	timeline := object(call("GET", "encounters/"+encounter.ID+"/timeline", nil, a), 200)
	if containsDoc(timeline, historicalID) || !containsDoc(timeline, docID) {
		t.Fatal("timeline exposed another episode draft or omitted final note")
	}
	historicalFinal := ActionInput{ContextInput: historicalInput.ContextInput, IdempotencyKey: id(), Version: 1}
	item(call("POST", "documents/"+historicalID+"/finalize", historicalFinal, a), 200)
	timeline = object(call("GET", "encounters/"+encounter.ID+"/timeline", nil, a), 200)
	if !containsDoc(timeline, historicalID) {
		t.Fatal("timeline omitted authorized same-patient final history")
	}
	safety := SafetyInput{ContextInput: contextInput, IdempotencyKey: id(), AllergyStatus: "reviewed_none", Allergies: []Allergy{}, Problems: []ProblemEntry{{Code: "SYN_CORE_DX", Status: "active"}}, Source: "Synthetic patient interview", ReviewedAt: now}
	review := item(call("PUT", "encounters/"+encounter.ID+"/safety", safety, a), 200)
	if review["version"] != float64(1) {
		t.Fatal("safety initial version")
	}
	updateSafety := safety
	updateSafety.Version = 1
	updateSafety.IdempotencyKey = id()
	updateSafety.Source = "Synthetic second reviewed interview"
	if item(call("PUT", "encounters/"+encounter.ID+"/safety", updateSafety, a), 200)["version"] != float64(2) {
		t.Fatal("safety revision did not advance")
	}
	stale := safety
	stale.IdempotencyKey = id()
	stale.Version = 1
	object(call("PUT", "encounters/"+encounter.ID+"/safety", stale, a), 409)
	consent := ConsentInput{ContextInput: contextInput, IdempotencyKey: id(), ActionCode: "SYN_CORE_PROC", TemplateID: id(), Status: "granted", SignatoryType: "representative", SignatoryName: "Synthetic Representative", Relationship: "parent", AuthoritySource: "staff reviewed local record", AuthorityReference: "SYN-AUTHORITY", EvidenceReference: "SYN-PAPER-CONSENT", DecisionAt: now}
	consented := item(call("POST", "encounters/"+encounter.ID+"/consents", consent, a), 201)
	consentID := consented["id"].(string)
	must(db.Transaction(func(tx *gorm.DB) error {
		return svc.requireOrderConsent(ctx, tx, facility, encounter.ID, consent.ActionCode, consentID)
	}))
	revocation := ActionInput{ContextInput: contextInput, IdempotencyKey: id(), Version: 1, Reason: "Synthetic patient withdrawn consent decision"}
	revoked := item(call("POST", "consents/"+consentID+"/revoke", revocation, a), 200)
	if revoked["status"] != "revoked" {
		t.Fatal("consent not revoked")
	}
	consentList := object(call("GET", "encounters/"+encounter.ID+"/consents", nil, a), 200)
	events := consentList["history"].([]any)
	if len(events) != 2 {
		t.Fatal("consent initial decision/revocation missing from clinical history")
	}
	if events[0].(map[string]any)["snapshot"].(map[string]any)["status"] != "granted" || events[1].(map[string]any)["snapshot"].(map[string]any)["status"] != "revoked" {
		t.Fatal("consent decision history changed")
	}
	if e = db.Transaction(func(tx *gorm.DB) error {
		return svc.requireOrderConsent(ctx, tx, facility, encounter.ID, consent.ActionCode, consentID)
	}); e == nil {
		t.Fatal("revoked consent accepted by order")
	}
	qualified = false
	object(call("GET", "documents/"+docID, nil, a), 403)
	object(call("POST", "encounters/"+encounter.ID+"/documents", input, a), 403)
	qualified = true
	rollbackInput := input
	rollbackInput.IdempotencyKey = id()
	var before, after int64
	must(db.Model(&Document{}).Where("facility_id=?", facility).Count(&before).Error)
	_, _, _, e = svc.operation(ctx, identity.Principal{ID: actor, FacilityID: facility}, "core.rollback", rollbackInput.IdempotencyKey, rollbackInput, 201, func(tx *gorm.DB) (any, error) {
		doc, e := svc.createDocument(ctx, tx, identity.Principal{ID: actor, FacilityID: facility}, rollbackInput, nil, "", "test")
		if e != nil {
			return nil, e
		}
		return doc, errors.New("synthetic error after clinical writes and audit")
	})
	if e == nil {
		t.Fatal("injected failure committed")
	}
	must(db.Model(&Document{}).Where("facility_id=?", facility).Count(&after).Error)
	if before != after {
		t.Fatal("failed transaction retained document")
	}
	svc.RegisterOutpatientCompletion(mux, access)
	testConditionPublication(t, svc, identity.Principal{ID: actor, FacilityID: facility, Role: "clinician"}, contextInput, func(method, path string, payload any) map[string]any {
		w := call(method, path, payload, a)
		if w.Code != 200 && w.Code != 201 {
			t.Fatalf("setup %s %s: %d %s", method, path, w.Code, w.Body.String())
		}
		return object(w, w.Code)
	})

	// F3: a consultant reads only; a co-care doctor also writes own SOAP/visite.
	role := "consultant"
	svc.SetCareTeam(func(_ context.Context, tx *gorm.DB, f, enc, user string) (frontdeskapi.CareTeamMember, error) {
		if !emrTx(tx) || f != facility || enc != encounter.ID || user != other || role == "" {
			return frontdeskapi.CareTeamMember{}, errors.New("not in care team")
		}
		return frontdeskapi.CareTeamMember{ConsultationID: id(), StaffID: id(), Role: role, Snapshot: json.RawMessage(`{"name":"Synthetic Consultant"}`)}, nil
	})
	if got := call("GET", "encounters/"+encounter.ID+"/context", nil, b); got.Code != 200 || !strings.Contains(got.Body.String(), `"team_role":"consultant"`) {
		t.Fatalf("consultant context %d %s", got.Code, got.Body.String())
	}
	object(call("GET", "encounters/"+encounter.ID+"/documents", nil, b), 200)
	object(call("GET", "documents/"+docID, nil, b), 200)
	teamDoc := input
	teamDoc.IdempotencyKey = id()
	object(call("POST", "encounters/"+encounter.ID+"/documents", teamDoc, b), 403)
	role = "co_care"
	teamDoc.IdempotencyKey = id()
	if got := item(call("POST", "encounters/"+encounter.ID+"/documents", teamDoc, b), 201); got["author_id"] != other {
		t.Fatalf("co-care document author %+v", got["author_id"])
	}
	letter := teamDoc
	letter.IdempotencyKey, letter.Kind = id(), "medical_letter"
	object(call("POST", "encounters/"+encounter.ID+"/documents", letter, b), 403)
	role = ""
	object(call("GET", "encounters/"+encounter.ID+"/context", nil, b), 403)
	svc.SetCareTeam(nil)
}
func mustJSON(v any) []byte {
	raw, e := json.Marshal(v)
	if e != nil {
		panic(e)
	}
	return raw
}
func TestCanonicalClinicalEvidence(t *testing.T) {
	a, e := canonicalEvidence(json.RawMessage(`{"z":9007199254740993,"nested":{"b":2,"a":1}}`))
	if e != nil {
		t.Fatal(e)
	}
	b, e := canonicalEvidence(json.RawMessage(`{"nested":{"a":1,"b":2},"z":9007199254740993}`))
	if e != nil || !bytes.Equal(a, b) || !bytes.Contains(a, []byte("9007199254740993")) {
		t.Fatal("canonical evidence lost precision or key stability")
	}
}

func TestClinicalContentValidation(t *testing.T) {
	svc := New(nil, Ports{})
	clock := time.Date(2026, 11, 24, 4, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return clock }
	if _, e := svc.validateContent(context.Background(), nil, "", "soap", Content{}, false); e != nil {
		t.Fatal("incomplete draft should save")
	}
	if _, e := svc.validateContent(context.Background(), nil, "", "soap", Content{}, true); e == nil {
		t.Fatal("incomplete SOAP finalized")
	}
	complete := Content{Subjective: "Synthetic subject", Objective: "Synthetic objective", Assessment: "Synthetic assessment", Plan: "Synthetic plan"}
	if _, e := svc.validateContent(context.Background(), nil, "", "soap", complete, true); e != nil {
		t.Fatal(e)
	}
	for _, v := range []Vital{{Code: "temperature", Value: "NaN", Unit: "C", OccurredAt: clock}, {Code: "spo2", Value: "101", Unit: "%", OccurredAt: clock}, {Code: "weight", Value: "-1", Unit: "kg", OccurredAt: clock}, {Code: "temperature", Value: "36.5", Unit: "K", OccurredAt: clock}, {Code: "heart_rate", Value: "60", Unit: "beats/min", OccurredAt: clock.Add(time.Hour)}} {
		c := complete
		c.Vitals = []Vital{v}
		if _, e := svc.validateContent(context.Background(), nil, "", "soap", c, true); e == nil {
			t.Fatal("invalid vital accepted")
		}
	}
}
