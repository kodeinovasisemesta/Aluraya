package people

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"aluraya/backend/internal/modules/identity"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/modules/master"
	"aluraya/backend/internal/platform/audit"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestTemporalBounds(t *testing.T) {
	now := time.Now().UTC()
	end := now.Add(time.Hour)
	if !covers(now, &end, now) || covers(now, &end, end) || covers(now, &end, now.Add(-time.Nanosecond)) {
		t.Fatal("assignment must include its start and exclude its end")
	}
	if !activePeriod(now, end, now) || activePeriod(now, end, end) || period(end, &now) || period(time.Time{}, nil) {
		t.Fatal("invalid interval or exclusive expiry accepted")
	}
}

// These fixtures deliberately remain in the dedicated _test database. No real
// patient data or clinical actions are involved; administrators are synthetic.
func TestPeopleIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to a migrated dedicated _test PostgreSQL database")
	}
	u, err := url.Parse(dsn)
	if err != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("People fixtures require a dedicated database ending in _test")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("connect test PostgreSQL")
	}
	raw, err := db.DB()
	if err != nil {
		t.Fatal(err)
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
	now := time.Now().UTC().Truncate(time.Second)
	facility, otherFacility, unit, foreignUnit := id(), id(), id(), id()
	admin, reviewer, clinician, viewer, foreignUser := id(), id(), id(), id(), id()
	password := "synthetic-people-test-password"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ id, role, facility, unit string }{
		{admin, "admin", facility, unit}, {reviewer, "admin", facility, unit},
		{clinician, "clinician", facility, unit}, {viewer, "viewer", facility, unit},
		{foreignUser, "admin", otherFacility, foreignUnit},
	} {
		if err := db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,?,?,?,?,?)`, row.id, row.id+"@example.test", "Synthetic People Test", string(hash), row.role, row.facility, row.unit).Error; err != nil {
			t.Fatal("insert synthetic account: ", err)
		}
	}
	for _, row := range []struct{ facility, unit, actor string }{{facility, unit, admin}, {otherFacility, foreignUnit, foreignUser}} {
		if err := db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','SYNTHETIC','Synthetic facility',?)`, row.facility, row.facility, row.actor).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'unit',?,'SYNTHETIC','Synthetic unit',?)`, row.unit, row.facility, row.facility, row.actor).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, code := range []string{"TEST.PROCEDURE", "TEST.FUTURE"} {
		catalogID := id()
		if err := db.Exec(`INSERT INTO master.catalog_entries(id,lineage_id,facility_id,kind,code,name,code_system,code_version,effective_from,status,created_by,reviewed_by) VALUES(?,?,?,'procedure',?,'Synthetic procedure','SYNTHETIC','1',?,'active',?,?)`, catalogID, catalogID, facility, code, now.Add(-24*time.Hour).Format("2006-01-02"), admin, reviewer).Error; err != nil {
			t.Fatal(err)
		}
	}
	// MFA/origin/session behavior is covered by Identity's own tests. This local
	// development-only configuration lets this test focus on domain separation.
	access, err := identity.New(db, identity.Config{Environment: "development", SessionTTL: time.Hour, TrustedOrigins: []string{"http://localhost:3000"}, EncryptionKey: bytes.Repeat([]byte{7}, 32), RequireAdminMFA: false})
	if err != nil {
		t.Fatal(err)
	}
	s := New(db, master.New(db), identityapi.ValidateUser)
	s.now = func() time.Time { return now }
	mux := http.NewServeMux()
	access.RegisterRoutes(mux)
	s.RegisterRoutes(mux, access)
	type auth struct {
		cookie *http.Cookie
		csrf   string
	}
	call := func(method, path string, body any, a *auth) *httptest.ResponseRecorder {
		var payload []byte
		if body != nil {
			payload, _ = json.Marshal(body)
		}
		r := httptest.NewRequest(method, path, bytes.NewReader(payload))
		r.RemoteAddr = "[fd00:" + strings.ReplaceAll(admin[:8], "-", "")[:4] + "::1]:3333"
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://localhost:3000")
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
			t.Fatalf("expected HTTP %d, got %d: %s", status, w.Code, w.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body
	}
	item := func(w *httptest.ResponseRecorder, status int) map[string]any {
		t.Helper()
		return object(w, status)["item"].(map[string]any)
	}
	login := func(user string) *auth {
		t.Helper()
		w := call("POST", "/api/v1/auth/login", map[string]any{"email": user + "@example.test", "password": password}, nil)
		body := object(w, 200)
		return &auth{cookie: w.Result().Cookies()[0], csrf: body["csrf_token"].(string)}
	}
	a, b, c, v, outside := login(admin), login(reviewer), login(clinician), login(viewer), login(foreignUser)
	object(call("GET", "/api/v1/people/staff", nil, nil), 401)
	object(call("GET", "/api/v1/people/staff", nil, c), 403)
	object(call("GET", "/api/v1/people/privilege-check?unit_id="+unit+"&action_code=TEST.PROCEDURE", nil, v), 403)
	check := func(a *auth, action string, want bool) {
		t.Helper()
		data := object(call("GET", "/api/v1/people/privilege-check?unit_id="+unit+"&action_code="+action, nil, a), 200)
		if data["allowed"] != want || data["clinical_privilege_verified"] != want || data["patient_relationship_verified"] != false {
			t.Fatalf("unexpected privilege evidence: %+v", data)
		}
	}
	check(a, "TEST.PROCEDURE", false) // Platform administrator is not a clinical privilege.
	object(call("POST", "/api/v1/people/staff", map[string]any{"employee_code": "INVALID", "name": "Foreign link", "profession": "doctor", "user_id": foreignUser}, a), 422)
	staff := item(call("POST", "/api/v1/people/staff", map[string]any{"employee_code": "SYNTHETIC", "name": "Synthetic Doctor", "profession": "doctor", "user_id": clinician}, a), 201)
	staffID := staff["id"].(string)
	object(call("POST", "/api/v1/people/staff", map[string]any{"employee_code": "UNKNOWN", "name": "Strict input", "profession": "doctor", "role": "admin"}, a), 422)
	object(call("POST", "/api/v1/people/assignments", map[string]any{"staff_id": staffID, "unit_id": foreignUnit, "effective_from": now.Add(-time.Hour)}, a), 422)
	object(call("POST", "/api/v1/people/assignments", map[string]any{"staff_id": staffID, "unit_id": unit, "effective_from": now, "effective_until": now.Add(-time.Hour)}, a), 422)
	assignment := item(call("POST", "/api/v1/people/assignments", map[string]any{"staff_id": staffID, "unit_id": unit, "effective_from": now.Add(-time.Hour), "effective_until": now.Add(4 * time.Hour)}, a), 201)
	object(call("PATCH", "/api/v1/people/staff/"+staffID, map[string]any{"version": 1, "name": "Wrong scope"}, outside), 404)
	listed := object(call("GET", "/api/v1/people/staff?q=Synthetic&limit=100", nil, outside), 200)
	if len(listed["items"].([]any)) != 0 {
		t.Fatal("staff search crossed facility scope")
	}
	object(call("GET", "/api/v1/people/staff?limit=101", nil, a), 422)
	object(call("GET", "/api/v1/people/privilege-check?unit_id="+unit+"&action_code=TEST.PROCEDURE&user_id="+clinician, nil, a), 403)
	credential := item(call("POST", "/api/v1/people/credentials", map[string]any{"staff_id": staffID, "document_type": "SYNTHETIC", "number": "TEST-ONLY", "issuer": "Synthetic committee", "valid_from": now.Add(-time.Hour), "valid_until": now.Add(3 * time.Hour)}, a), 201)
	credentialID := credential["id"].(string)
	credential = item(call("POST", "/api/v1/people/credentials/"+credentialID+"/submit", map[string]any{"version": 1}, a), 200)
	object(call("POST", "/api/v1/people/credentials/"+credentialID+"/approve", map[string]any{"version": 2}, a), 403)
	credential = item(call("POST", "/api/v1/people/credentials/"+credentialID+"/approve", map[string]any{"version": 2}, b), 200)
	object(call("PATCH", "/api/v1/people/credentials/"+credentialID, map[string]any{"version": 3, "number": "OVERWRITE"}, a), 409)
	correction := map[string]any{"staff_id": staffID, "document_type": "SYNTHETIC", "number": "CORRECTION", "issuer": "Synthetic committee", "valid_from": now.Add(-time.Hour), "valid_until": now.Add(3 * time.Hour), "supersedes_id": credentialID}
	object(call("POST", "/api/v1/people/credentials", correction, a), 409)
	check(c, "TEST.PROCEDURE", false)
	createGrant := func(action string, from, until time.Time) map[string]any {
		t.Helper()
		grant := item(call("POST", "/api/v1/people/privileges", map[string]any{"staff_id": staffID, "credential_id": credentialID, "unit_id": unit, "action_code": action, "effective_from": from, "effective_until": until}, a), 201)
		return item(call("POST", "/api/v1/people/privileges/"+grant["id"].(string)+"/submit", map[string]any{"version": 1}, a), 200)
	}
	grant := createGrant("TEST.PROCEDURE", now.Add(-time.Minute), now.Add(time.Hour))
	grantID := grant["id"].(string)
	object(call("POST", "/api/v1/people/privileges/"+grantID+"/approve", map[string]any{"version": 2}, a), 403)
	// Two concurrent approvals of the same version must yield one approval and
	// one stale conflict, never two transitions/audit records.
	var wg sync.WaitGroup
	statuses := make(chan int, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses <- call("POST", "/api/v1/people/privileges/"+grantID+"/approve", map[string]any{"version": 2}, b).Code
		}()
	}
	wg.Wait()
	close(statuses)
	counts := map[int]int{}
	for status := range statuses {
		counts[status]++
	}
	if counts[200] != 1 || counts[409] != 1 {
		t.Fatalf("concurrent approval result: %+v", counts)
	}
	var approvals int64
	if err := db.Table("audit.events").Where("object_id=? AND action='people.privileges.approve'", grantID).Count(&approvals).Error; err != nil || approvals != 1 {
		t.Fatalf("approval audit was not atomic: %d %v", approvals, err)
	}
	check(c, "test.procedure", true)
	object(call("PATCH", "/api/v1/people/privileges/"+grantID, map[string]any{"version": 3, "action_code": "TEST.FUTURE"}, a), 409)
	object(call("PATCH", "/api/v1/people/assignments/"+assignment["id"].(string), map[string]any{"version": 1, "active": false}, a), 200)
	check(c, "TEST.PROCEDURE", false)
	object(call("PATCH", "/api/v1/people/assignments/"+assignment["id"].(string), map[string]any{"version": 1, "active": true}, a), 409)
	object(call("PATCH", "/api/v1/people/assignments/"+assignment["id"].(string), map[string]any{"version": 2, "active": true}, a), 200)
	check(c, "TEST.PROCEDURE", true)
	future := createGrant("TEST.FUTURE", now.Add(10*time.Minute), now.Add(time.Hour))
	item(call("POST", "/api/v1/people/privileges/"+future["id"].(string)+"/approve", map[string]any{"version": 2}, b), 200)
	check(c, "TEST.FUTURE", false)
	s.now = func() time.Time { return now.Add(10 * time.Minute) }
	check(c, "TEST.FUTURE", true)
	s.now = func() time.Time { return now.Add(time.Hour) }
	check(c, "TEST.PROCEDURE", false)
	s.now = func() time.Time { return now }
	item(call("POST", "/api/v1/people/privileges/"+grantID+"/revoke", map[string]any{"version": 3, "reason": "Synthetic revoke test"}, b), 200)
	check(c, "TEST.PROCEDURE", false)
	item(call("POST", "/api/v1/people/credentials/"+credentialID+"/revoke", map[string]any{"version": 3, "reason": "Synthetic credential revoke"}, b), 200)
	replacement := item(call("POST", "/api/v1/people/credentials", correction, a), 201)
	if replacement["id"] == credentialID || replacement["status"] != "draft" || replacement["supersedes_id"] != credentialID {
		t.Fatal("correction must preserve the revoked record and create a draft replacement")
	}
	s.now = func() time.Time { return now.Add(10 * time.Minute) }
	check(c, "TEST.FUTURE", false)
	if _, err := s.Check(context.Background(), clinician, facility, foreignUnit, "TEST.PROCEDURE"); err != nil {
		t.Fatal(err)
	}
}
