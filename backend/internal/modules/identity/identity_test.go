package identity

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"aluraya/backend/internal/platform/audit"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testConfig() Config {
	return Config{Environment: "development", SessionTTL: time.Hour, TrustedOrigins: []string{"http://localhost:3000"}, EncryptionKey: bytes.Repeat([]byte{0x42}, 32), RequireAdminMFA: true}
}

func TestCryptoAndTOTPReplay(t *testing.T) {
	s := &Service{cfg: testConfig()}
	encrypted, err := s.encrypt("JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := s.decrypt(encrypted)
	if err != nil || plain != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("encryption roundtrip failed: %v", err)
	}
	other := &Service{cfg: testConfig()}
	other.cfg.EncryptionKey = bytes.Repeat([]byte{0x13}, 32)
	if _, err := other.decrypt(encrypted); err == nil {
		t.Fatal("different key decrypted secret")
	}
	// RFC 6238 SHA-1 vector at 59 seconds: eight digit 94287082; six digit profile 287082.
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	code, err := totpCode(secret, 1)
	if err != nil || code != "287082" {
		t.Fatalf("TOTP vector failed %s %v", code, err)
	}
	if step, ok := validTOTP(secret, code, time.Unix(59, 0), -1); !ok || step != 1 {
		t.Fatal("valid TOTP rejected")
	}
	if _, ok := validTOTP(secret, code, time.Unix(59, 0), 1); ok {
		t.Fatal("replayed TOTP accepted")
	}
	if s.csrf("first-session") == s.csrf("other-session") {
		t.Fatal("CSRF tokens not session-bound")
	}
	if _, err := passwordHash("too-short"); err == nil {
		t.Fatal("short password accepted")
	}
	if _, err := passwordHash(strings.Repeat("x", 73)); err == nil {
		t.Fatal("bcrypt truncated password accepted")
	}
}

func TestConfigAndOriginValidation(t *testing.T) {
	c := testConfig()
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	c.Environment = "production"
	if err := c.validate(); err == nil {
		t.Fatal("insecure production origin accepted")
	}
	c.TrustedOrigins = []string{"https://hospital.example"}
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	c.RequireAdminMFA = false
	if err := c.validate(); err == nil {
		t.Fatal("production admin MFA disabled")
	}
	s := &Service{cfg: testConfig()}
	r := httptest.NewRequest("POST", "http://localhost:8080", nil)
	r.Header.Set("Origin", "http://localhost:3000")
	if !s.originAllowed(r) {
		t.Fatal("valid origin rejected")
	}
	r.Header.Set("Origin", "http://localhost:3000.attacker.example")
	if s.originAllowed(r) {
		t.Fatal("lookalike origin accepted")
	}
	r.Header.Del("Origin")
	if s.originAllowed(r) {
		t.Fatal("mutation without origin accepted")
	}
	t.Setenv("IDENTITY_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{2}, 32)))
	t.Setenv("APP_ENV", "development")
	t.Setenv("TRUSTED_ORIGINS", "http://localhost:3000")
	t.Setenv("SESSION_TTL", "8h")
	t.Setenv("REQUIRE_ADMIN_MFA", "true")
	if _, err := ConfigFromEnv(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SESSION_TTL", "1000h")
	if _, err := ConfigFromEnv(); err == nil {
		t.Fatal("excessive session duration accepted")
	}
}

func TestIdentityIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to a migrated disposable PostgreSQL database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("connect test database")
	}
	raw, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	ctx := context.Background()
	svc, err := New(db, testConfig())
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	svc.RegisterRoutes(mux)
	id := func() string {
		v, e := audit.NewID()
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	facility, unit, otherUnit, patient := id(), id(), id(), id()
	adminID := id()
	// The limiter is durable in PostgreSQL. A run-specific synthetic IPv6
	// address prevents repeated/concurrent test runs sharing an IP bucket.
	ipBytes, err := hex.DecodeString(strings.ReplaceAll(adminID, "-", ""))
	if err != nil {
		t.Fatal(err)
	}
	ipBytes[0], ipBytes[1] = 0xfd, 0x00
	remoteAddr := net.JoinHostPort(net.IP(ipBytes).String(), "10000")
	password := "synthetic-very-strong-password"
	ph, err := passwordHash(password)
	if err != nil {
		t.Fatal(err)
	}
	admin := User{ID: adminID, Email: "admin-" + adminID + "@example.test", Name: "Synthetic Admin", Role: "admin", FacilityID: facility, UnitID: unit, Active: true, PasswordHash: ph, MFALastStep: -1, RecoveryHashes: json.RawMessage(`[]`)}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatal("create test admin: ", err)
	}
	createdIDs := []string{adminID}
	t.Cleanup(func() {
		for _, uid := range createdIDs {
			_ = db.Where("user_id = ?", uid).Delete(&Grant{}).Error
			_ = db.Where("user_id = ?", uid).Delete(&session{}).Error
			_ = db.Delete(&User{}, "id = ?", uid).Error
		}
	})
	type auth struct {
		cookie *http.Cookie
		csrf   string
	}
	call := func(method, path string, body any, a *auth, csrfOverride string) *httptest.ResponseRecorder {
		var data []byte
		if body != nil {
			data, _ = json.Marshal(body)
		}
		r := httptest.NewRequest(method, path, bytes.NewReader(data))
		r.RemoteAddr = remoteAddr
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://localhost:3000")
		if a != nil {
			r.AddCookie(a.cookie)
			token := a.csrf
			if csrfOverride != "" {
				token = csrfOverride
			}
			r.Header.Set("X-CSRF-Token", token)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	object := func(w *httptest.ResponseRecorder, status int) map[string]any {
		t.Helper()
		if w.Code != status {
			t.Fatalf("expected %d got %d: %s", status, w.Code, w.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body
	}
	login := func(email string) *auth {
		t.Helper()
		w := call("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": password}, nil, "")
		data := object(w, 200)
		cookies := w.Result().Cookies()
		if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
			t.Fatal("unsafe session cookie")
		}
		return &auth{cookie: cookies[0], csrf: data["csrf_token"].(string)}
	}
	if err := svc.Bootstrap(ctx, "new-admin@example.test", password, "Another Admin", facility, unit); err == nil {
		t.Fatal("bootstrap accepted nonempty database")
	}
	a := login(admin.Email)
	object(call("GET", "/api/v1/admin/users", nil, a, ""), 403)
	setup := object(call("POST", "/api/v1/auth/mfa/setup", map[string]any{}, a, ""), 200)
	secret := setup["secret"].(string)
	code, err := totpCode(secret, svc.now().Unix()/30)
	if err != nil {
		t.Fatal(err)
	}
	confirmed := object(call("POST", "/api/v1/auth/mfa/confirm", map[string]string{"code": code}, a, ""), 200)
	recovery := confirmed["recovery_codes"].([]any)
	if len(recovery) != 8 {
		t.Fatal("recovery codes missing")
	}
	object(call("GET", "/api/v1/admin/users", nil, a, ""), 200)
	object(call("POST", "/api/v1/admin/users", map[string]any{}, a, "wrong-csrf"), 403)
	clinicianEmail := "clinician-" + id() + "@example.test"
	created := object(call("POST", "/api/v1/admin/users", map[string]any{"email": clinicianEmail, "name": "Synthetic Clinician", "password": password, "role": "clinician", "facility_id": facility, "unit_id": unit}, a, ""), 201)
	clinicianID := created["user"].(map[string]any)["id"].(string)
	createdIDs = append(createdIDs, clinicianID)
	c := login(clinicianEmail)
	object(call("GET", "/api/v1/admin/users", nil, c, ""), 403)
	object(call("POST", "/api/v1/admin/users", map[string]any{"email": "outside@example.test", "name": "Outside", "password": password, "role": "viewer", "facility_id": id(), "unit_id": unit}, a, ""), 403)
	check := func(targetUnit, targetPatient, targetFacility string) bool {
		t.Helper()
		d := object(call("GET", "/api/v1/access/check?unit_id="+targetUnit+"&patient_id="+targetPatient+"&facility_id="+targetFacility+"&action=records.read", nil, c, ""), 200)
		return d["allowed"].(bool)
	}
	if !check(unit, patient, facility) || check(otherUnit, patient, facility) || check(unit, patient, id()) {
		t.Fatal("role/unit/facility scope incorrect")
	}
	g := object(call("POST", "/api/v1/break-glass", map[string]any{"patient_id": patient, "unit_id": otherUnit, "reason": "Synthetic emergency scope test", "duration_minutes": 15}, c, ""), 201)
	grantID := g["grant"].(map[string]any)["id"].(string)
	if !check(otherUnit, patient, facility) || check(otherUnit, id(), facility) {
		t.Fatal("break-glass not bound to patient")
	}
	object(call("POST", "/api/v1/break-glass/"+grantID+"/review", map[string]string{"decision": "accepted", "note": "Self review disallowed"}, c, ""), 403)
	object(call("POST", "/api/v1/break-glass/"+grantID+"/review", map[string]string{"decision": "rejected", "note": "Synthetic review rejection"}, a, ""), 200)
	if check(otherUnit, patient, facility) {
		t.Fatal("rejected grant remains active")
	}
	object(call("PATCH", "/api/v1/admin/users/"+clinicianID, map[string]bool{"active": false}, a, ""), 200)
	object(call("GET", "/api/v1/auth/me", nil, c, ""), 401)
	object(call("GET", "/api/v1/audit/events", nil, a, ""), 200)
	var role string
	if err := db.Raw("SELECT current_user").Scan(&role).Error; err != nil {
		t.Fatal(err)
	}
	if role == "aluraya_runtime" {
		if err := db.Exec("UPDATE audit.events SET outcome='tampered' WHERE false").Error; err == nil {
			t.Fatal("runtime role can mutate audit")
		}
	}
	object(call("POST", "/api/v1/auth/logout", map[string]any{}, a, ""), 200)
	object(call("GET", "/api/v1/auth/me", nil, a, ""), 401)
	// A TOTP confirmed at setup cannot be replayed as a second login.
	object(call("POST", "/api/v1/auth/login", map[string]string{"email": admin.Email, "password": password, "mfa_code": code}, nil, ""), 401)
	w := call("POST", "/api/v1/auth/login", map[string]string{"email": admin.Email, "password": password, "recovery_code": recovery[0].(string)}, nil, "")
	object(w, 200)
	object(call("POST", "/api/v1/auth/login", map[string]string{"email": admin.Email, "password": password, "recovery_code": recovery[0].(string)}, nil, ""), 401)
	var entropy [32]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		t.Fatal(err)
	}
}
