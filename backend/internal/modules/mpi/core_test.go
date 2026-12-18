package mpi

import (
	"aluraya/backend/internal/modules/identity"
	"aluraya/backend/internal/platform/audit"
	"bytes"
	"context"
	"encoding/json"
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

func TestMPIValidationAndDateBounds(t *testing.T) {
	now := time.Date(2026, 11, 24, 18, 0, 0, 0, time.UTC)
	today := "2026-11-25"
	future := "2026-11-26"
	if !dateValid(&today, now) || dateValid(&future, now) {
		t.Fatal("birth date must follow Asia/Jakarta calendar day")
	}
	in := PatientInput{Name: "Synthetic Unknown", Sex: "unknown", IdentityKind: "unknown", IdentityStatus: "temporary"}
	if normalizeInput(&in, now) != nil {
		t.Fatal("temporary unknown identity without NIK/DOB rejected")
	}
	in.IdentityStatus = "verified"
	if normalizeInput(&in, now) == nil {
		t.Fatal("unknown/verified identity accepted")
	}
	query := SearchInput{}
	if query.valid(now) == nil {
		t.Fatal("empty search accepted")
	}
	query = SearchInput{Name: "A"}
	if query.valid(now) == nil {
		t.Fatal("one-character name search accepted")
	}
}

func TestMPICoreIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set migrated dedicated _test TEST_DATABASE_URL")
	}
	u, e := url.Parse(dsn)
	if e != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("MPI synthetic fixtures require dedicated _test database")
	}
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal("connect test PostgreSQL")
	}
	raw, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = raw.Close() })
	id := func() string {
		t.Helper()
		v, e := audit.NewID()
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	facility, foreignFacility, unit := id(), id(), id()
	admin, checker, clinician, foreign := id(), id(), id(), id()
	password := "synthetic-mpi-test-password"
	passwordHash, e := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if e != nil {
		t.Fatal(e)
	}
	for _, row := range []struct{ id, role, facility string }{{admin, "admin", facility}, {checker, "admin", facility}, {clinician, "clinician", facility}, {foreign, "admin", foreignFacility}} {
		if e = db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,?,?,?,?,?)`, row.id, row.id+"@example.test", "Synthetic MPI Test", string(passwordHash), row.role, row.facility, unit).Error; e != nil {
			t.Fatal(e)
		}
	}
	access, e := identity.New(db, identity.Config{Environment: "development", SessionTTL: time.Hour, TrustedOrigins: []string{"http://localhost:3000"}, EncryptionKey: bytes.Repeat([]byte{9}, 32), RequireAdminMFA: false})
	if e != nil {
		t.Fatal(e)
	}
	svc := New(db)
	mux := http.NewServeMux()
	access.RegisterRoutes(mux)
	svc.RegisterRoutes(mux, access)
	type auth struct {
		cookie *http.Cookie
		csrf   string
	}
	call := func(method, path string, body any, a *auth, key string) *httptest.ResponseRecorder {
		var payload []byte
		if body != nil {
			payload, _ = json.Marshal(body)
		}
		r := httptest.NewRequest(method, path, bytes.NewReader(payload))
		r.RemoteAddr = "[fd01:" + admin[:4] + "::1]:4444"
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://localhost:3000")
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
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
		var body map[string]any
		if e := json.Unmarshal(w.Body.Bytes(), &body); e != nil {
			t.Fatal(e)
		}
		return body
	}
	patient := func(w *httptest.ResponseRecorder, status int) map[string]any {
		t.Helper()
		return object(w, status)["patient"].(map[string]any)
	}
	login := func(user string) *auth {
		t.Helper()
		w := call("POST", "/api/v1/auth/login", map[string]any{"email": user + "@example.test", "password": password}, nil, "")
		body := object(w, 200)
		return &auth{cookie: w.Result().Cookies()[0], csrf: body["csrf_token"].(string)}
	}
	a, b, c, outside := login(admin), login(checker), login(clinician), login(foreign)
	object(call("POST", "/api/v1/mpi/patients/search", map[string]any{"name": "Synthetic"}, nil, ""), 401)
	object(call("POST", "/api/v1/mpi/patients/search", map[string]any{"name": "Synthetic"}, c, ""), 403)
	object(call("POST", "/api/v1/mpi/patients/search", map[string]any{}, a, ""), 422)
	dob := "2001-02-03"
	input := map[string]any{"name": "Synthetic Same Name", "birth_date": dob, "sex": "unknown", "identity_status": "unverified", "identity_kind": "known", "verification_source": "patient_statement", "evidence_note": "Synthetic registration statement"}
	first := patient(call("POST", "/api/v1/mpi/patients", input, a, ""), 201)
	second := patient(call("POST", "/api/v1/mpi/patients", input, a, ""), 201)
	if first["id"] == second["id"] || first["mrn"] == second["mrn"] {
		t.Fatal("same names/DOB must remain distinct identities and MRNs")
	}
	if first["birth_date"] != dob {
		t.Fatalf("PostgreSQL date serialized incorrectly: %v", first["birth_date"])
	}
	firstID := first["id"].(string)
	detail := object(call("GET", "/api/v1/mpi/patients/"+firstID, nil, a, ""), 200)
	if detail["patient"].(map[string]any)["birth_date"] != dob {
		t.Fatal("detail birth date was not YYYY-MM-DD")
	}
	object(call("GET", "/api/v1/mpi/patients/"+firstID, nil, outside, ""), 404)
	found := object(call("POST", "/api/v1/mpi/patients/search", map[string]any{"name": "Synthetic Same Name", "birth_date": dob}, a, ""), 200)
	if len(found["items"].([]any)) != 2 {
		t.Fatal("multiattribute search lost equal-name identities")
	}
	page := object(call("POST", "/api/v1/mpi/patients/search", map[string]any{"name": "Synthetic Same Name", "limit": 1}, a, ""), 200)
	if page["has_more"] != true || len(page["items"].([]any)) != 1 {
		t.Fatal("bounded source pagination did not expose continuation")
	}
	found = object(call("POST", "/api/v1/mpi/patients/search", map[string]any{"name": "Synthetic Same Name"}, outside, ""), 200)
	if len(found["items"].([]any)) != 0 {
		t.Fatal("search crossed facility scope")
	}
	matches := object(call("POST", "/api/v1/mpi/patients/matches", map[string]any{"name": "Synthetic Same Name", "birth_date": dob, "sex": "unknown"}, a, ""), 200)
	if len(matches["candidates"].([]any)) != 2 || matches["auto_merge"] != false {
		t.Fatal("deterministic candidate matching failed")
	}
	for _, entry := range matches["candidates"].([]any) {
		if entry.(map[string]any)["score"].(float64) != 70 {
			t.Fatal("name/DOB match score changed")
		}
	}
	unknown := patient(call("POST", "/api/v1/mpi/patients", map[string]any{"name": "Synthetic Unknown 01", "sex": "unknown", "identity_kind": "unknown", "identity_status": "temporary"}, a, ""), 201)
	if unknown["birth_date"] != nil {
		t.Fatal("unknown identity invented a birth date")
	}
	foreignPatient := patient(call("POST", "/api/v1/mpi/patients", map[string]any{"name": "Synthetic Foreign Mother", "sex": "female"}, outside, ""), 201)
	t.Run("recent patient pages", func(t *testing.T) {
		const route = "/api/v1/mpi/patients/recent"
		object(call("GET", route, nil, nil, ""), 401)
		object(call("GET", route, nil, c, ""), 403)
		object(call("GET", route+"?facility_id="+facility, nil, outside, ""), 422)

		// Other-facility patients are newer than the tied records. The merged
		// alias is newer still. Neither may displace a canonical preview.
		tied := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
		lo, hi := id(), id()
		if hi < lo {
			lo, hi = hi, lo
		}
		patientRow := func(pid string) Patient {
			return Patient{ID: pid, FacilityID: foreignFacility, MRN: "SYN-" + pid, Name: "Synthetic Recent", Sex: "unknown", BirthDate: &dob, IdentityStatus: "unverified", IdentityKind: "known", VerificationSource: "unknown", Status: "active", Version: 1, CreatedBy: foreign, UpdatedBy: foreign, CreatedAt: tied, UpdatedAt: tied}
		}
		alias := patientRow(id())
		alias.Status, alias.MergedInto, alias.CreatedAt = "merged", &lo, time.Now().UTC()
		alias.UpdatedAt = alias.CreatedAt
		rows := []Patient{patientRow(lo), patientRow(hi), alias}
		if err := db.Create(&rows).Error; err != nil {
			t.Fatal(err)
		}
		firstPage := call("GET", route+"?limit=2", nil, outside, "")
		page := object(firstPage, 200)
		items := page["items"].([]any)
		if firstPage.Header().Get("Cache-Control") != "private, no-store" || page["has_more"] != true || page["limit"] != float64(2) || page["offset"] != float64(0) || len(items) != 2 {
			t.Fatal("unexpected first page metadata")
		}
		newest, tiedHigh := items[0].(map[string]any), items[1].(map[string]any)
		if newest["id"] != foreignPatient["id"] || newest["birth_date"] != nil || len(newest) != 7 || tiedHigh["id"] != hi || tiedHigh["birth_date"] != dob {
			t.Fatal("recent patients not scoped, ordered or projected correctly")
		}
		last := object(call("GET", route+"?limit=2&offset=2", nil, outside, ""), 200)
		items = last["items"].([]any)
		if last["has_more"] != false || last["offset"] != float64(2) || len(items) != 1 || items[0].(map[string]any)["id"] != lo {
			t.Fatal("unexpected final page")
		}
		empty := object(call("GET", route+"?offset=3", nil, outside, ""), 200)
		if empty["has_more"] != false || len(empty["items"].([]any)) != 0 {
			t.Fatal("expected an empty array beyond the last patient")
		}
		var count int64
		if err := db.Table("audit.events").Where("facility_id=? AND actor_id=? AND action=?", foreignFacility, foreign, "mpi.patient.recent").Count(&count).Error; err != nil || count != 3 {
			t.Fatal("expected one audit event per successful page", err)
		}
	})
	object(call("POST", "/api/v1/mpi/patients", map[string]any{"name": "Synthetic Infant", "sex": "unknown", "identity_kind": "infant", "identity_status": "temporary", "infant_of_patient_id": foreignPatient["id"]}, a, ""), 422)
	infant := patient(call("POST", "/api/v1/mpi/patients", map[string]any{"name": "Synthetic Infant 01", "sex": "unknown", "identity_kind": "infant", "identity_status": "temporary", "infant_of_patient_id": firstID, "related_people": []any{map[string]any{"name": "Synthetic Guardian", "relationship": "guardian", "related_patient_id": firstID, "evidence_type": "patient_statement", "evidence_reference": "Synthetic relation statement"}}}, a, ""), 201)
	if len(infant["related_people"].([]any)) != 1 {
		t.Fatal("related-person evidence missing")
	}
	if _, exists := infant["portal_access"]; exists {
		t.Fatal("identity relation must not imply portal access")
	}
	object(call("POST", "/api/v1/mpi/patients", map[string]any{"name": "Synthetic Verified", "sex": "unknown", "identity_status": "verified"}, a, ""), 422)
	nik := "0000000000000042"
	identified := patient(call("POST", "/api/v1/mpi/patients", map[string]any{"name": "Synthetic Identifier", "sex": "other", "identifiers": []any{map[string]any{"system": "NIK", "value": nik}}}, a, ""), 201)
	object(call("POST", "/api/v1/mpi/patients", map[string]any{"name": "Synthetic Duplicate Identifier", "sex": "unknown", "identifiers": []any{map[string]any{"system": "nik", "value": nik}}}, a, ""), 409)
	matches = object(call("POST", "/api/v1/mpi/patients/matches", map[string]any{"identifier": map[string]any{"system": "nik", "value": nik}}, a, ""), 200)
	if len(matches["candidates"].([]any)) != 1 || matches["candidates"].([]any)[0].(map[string]any)["score"].(float64) != 100 {
		t.Fatal("identifier candidates missing deterministic evidence")
	}
	// A retry key protects concurrent/no-NIK registration without conflating two
	// real patients who happen to share names and dates.
	key := id()
	var wg sync.WaitGroup
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); results <- call("POST", "/api/v1/mpi/patients", input, a, key) }()
	}
	wg.Wait()
	close(results)
	counts := map[int]int{}
	var replayID string
	for w := range results {
		counts[w.Code]++
		row := patient(w, w.Code)
		if replayID != "" && replayID != row["id"] {
			t.Fatal("registration retry created another identity")
		}
		replayID = row["id"].(string)
	}
	if counts[201] != 1 || counts[200] != 1 {
		t.Fatalf("idempotent concurrent registration: %+v", counts)
	}
	changed := map[string]any{"name": "Changed Retry Body", "sex": "unknown"}
	object(call("POST", "/api/v1/mpi/patients", changed, a, key), 409)
	correction := object(call("POST", "/api/v1/mpi/patients/"+firstID+"/corrections", map[string]any{"version": 1, "reason": "Synthetic demographic correction", "verification_source": "document_seen", "evidence_note": "Synthetic test document examined", "patch": map[string]any{"name": "Synthetic Corrected Name", "identity_status": "verified"}}, a, ""), 201)["correction"].(map[string]any)
	correctionID := correction["id"].(string)
	before := object(call("GET", "/api/v1/mpi/patients/"+firstID, nil, a, ""), 200)["patient"].(map[string]any)
	if before["name"] != input["name"] {
		t.Fatal("proposal changed demographics before independent review")
	}
	object(call("POST", "/api/v1/mpi/corrections/"+correctionID+"/approve", map[string]any{"version": 1}, a, ""), 403)
	object(call("POST", "/api/v1/mpi/corrections/"+correctionID+"/approve", map[string]any{"version": 1}, outside, ""), 404)
	approved := object(call("POST", "/api/v1/mpi/corrections/"+correctionID+"/approve", map[string]any{"version": 1, "note": "Synthetic independent review"}, b, ""), 200)["patient"].(map[string]any)
	if approved["name"] != "Synthetic Corrected Name" || approved["version"] != float64(2) || approved["verified_by"] != checker || approved["birth_date"] != dob {
		t.Fatal("reviewed correction failed to preserve date/version/provenance")
	}
	object(call("POST", "/api/v1/mpi/corrections/"+correctionID+"/approve", map[string]any{"version": 1}, b, ""), 409)
	snapshots := object(call("GET", "/api/v1/mpi/patients/"+firstID+"/snapshots", nil, a, ""), 200)["items"].([]any)
	if len(snapshots) != 2 || snapshots[1].(map[string]any)["payload"].(map[string]any)["name"] != input["name"] {
		t.Fatal("immutable original identity snapshot missing")
	}
	object(call("POST", "/api/v1/mpi/patients/"+firstID+"/corrections", map[string]any{"version": 1, "reason": "Synthetic stale proposal", "verification_source": "unknown", "patch": map[string]any{"phone": "021123456"}}, a, ""), 409)
	identifiedID := identified["id"].(string)
	retire := object(call("POST", "/api/v1/mpi/patients/"+identifiedID+"/corrections", map[string]any{"version": 1, "reason": "Synthetic identifier retirement", "verification_source": "document_seen", "patch": map[string]any{"identifiers": []any{}}}, a, ""), 201)["correction"].(map[string]any)
	object(call("POST", "/api/v1/mpi/corrections/"+retire["id"].(string)+"/approve", map[string]any{"version": 1}, b, ""), 200)
	var retired int64
	if e = db.Table("mpi.identifiers").Where("patient_id=? AND active=false AND retired_at IS NOT NULL", identifiedID).Count(&retired).Error; e != nil || retired != 1 {
		t.Fatal("identifier claim history was lost")
	}
	queue := object(call("GET", "/api/v1/mpi/corrections?status=approved", nil, a, ""), 200)["items"].([]any)
	if len(queue) != 2 {
		t.Fatal("facility review history not available")
	}
	if _, e = svc.ResolveReference(context.Background(), nil, facility, firstID); e == nil {
		t.Fatal("cross-module reference resolution accepted missing caller transaction")
	}
	if _, e = svc.ResolveReference(context.Background(), db, facility, firstID); e == nil {
		t.Fatal("cross-module resolver accepted a standalone database handle")
	}
	// An exact identifier sorted after >500 same-name patients must still be
	// selected before the broad retrieval cap, with truncation disclosed.
	wideFacility := id()
	broad := make([]Patient, 501)
	for i := range broad {
		pid := id()
		broad[i] = Patient{ID: pid, FacilityID: wideFacility, MRN: "SYN-" + pid, Name: "Synthetic Broad Name", Sex: "unknown", IdentityStatus: "unverified", IdentityKind: "known", VerificationSource: "unknown", Status: "active", Version: 1, CreatedBy: admin, UpdatedBy: admin, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	}
	exactID := "ffffffff-ffff-4fff-8fff-" + strings.ReplaceAll(id(), "-", "")[:12]
	broad = append(broad, Patient{ID: exactID, FacilityID: wideFacility, MRN: "SYN-EXACT", Name: "Synthetic Broad Name", BirthDate: &dob, Sex: "unknown", IdentityStatus: "unverified", IdentityKind: "known", VerificationSource: "unknown", Status: "active", Version: 1, CreatedBy: admin, UpdatedBy: admin, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})
	if e = db.CreateInBatches(&broad, 100).Error; e != nil {
		t.Fatal(e)
	}
	if e = db.Create(&Identifier{ID: id(), FacilityID: wideFacility, PatientID: exactID, System: "passport", Value: "SYNTHETIC-EXACT", NormalizedValue: "SYNTHETIC-EXACT", Active: true, CreatedBy: admin, CreatedAt: time.Now().UTC()}).Error; e != nil {
		t.Fatal(e)
	}
	// A separate synthetic account scopes the wide candidate fixture; existing
	// identity assertions above remain isolated from its large result set.
	wideAdmin := id()
	if e = db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,?,?,?,?,?)`, wideAdmin, wideAdmin+"@example.test", "Synthetic Wide MPI", string(passwordHash), "admin", wideFacility, unit).Error; e != nil {
		t.Fatal(e)
	}
	wideAuth := login(wideAdmin)
	wide := object(call("POST", "/api/v1/mpi/patients/matches", map[string]any{"name": "Synthetic Broad Name", "identifier": map[string]any{"system": "passport", "value": "SYNTHETIC-EXACT"}, "limit": 1}, wideAuth, ""), 200)
	if wide["truncated"] != true || len(wide["candidates"].([]any)) != 1 || wide["candidates"].([]any)[0].(map[string]any)["patient"].(map[string]any)["id"] != exactID {
		t.Fatal("strong exact candidate was lost behind broad result cap")
	}
	wide = object(call("POST", "/api/v1/mpi/patients/matches", map[string]any{"name": "Synthetic Broad Name", "birth_date": dob, "sex": "female", "limit": 1}, wideAuth, ""), 200)
	if wide["truncated"] != true || wide["candidates"].([]any)[0].(map[string]any)["patient"].(map[string]any)["id"] != exactID {
		t.Fatal("exact name+DOB candidate lost without an external identifier")
	}
	var canUpdate bool
	if e = db.Raw("SELECT has_table_privilege(current_user,'mpi.snapshots','UPDATE')").Scan(&canUpdate).Error; e != nil || canUpdate {
		t.Fatal("runtime can mutate historical snapshots")
	}
	var logs []struct{ Details string }
	if e = db.Raw("SELECT details::text FROM audit.events WHERE facility_id=?", facility).Scan(&logs).Error; e != nil {
		t.Fatal(e)
	}
	for _, row := range logs {
		if strings.Contains(row.Details, nik) || strings.Contains(row.Details, "Synthetic Same Name") {
			t.Fatal("audit leaked sensitive search/body identifiers")
		}
	}
	t.Run("IHS sandbox lifecycle", func(t *testing.T) {
		actors := map[string]*auth{"operator": a, "reviewer": b, "clinician": c, "foreign": outside}
		testIHSSandbox(t, svc, facility, func(actor, method, route string, body any) *httptest.ResponseRecorder {
			return call(method, "/api/v1/mpi"+route, body, actors[actor], "")
		})
	})

}
