package files

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"aluraya/backend/internal/modules/identity"
	"aluraya/backend/internal/platform/audit"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type testScanner struct{ err error }

func (s testScanner) Scan(_ context.Context, r io.Reader) error {
	_, _ = io.Copy(io.Discard, r)
	return s.err
}

func TestUploadNamesAndMIME(t *testing.T) {
	if got := cleanName("../../private\\report\r\n.txt"); got != "report.txt" {
		t.Fatalf("unsafe name: %q", got)
	}
	if got := cleanName(strings.Repeat("界", 181)); len([]rune(got)) != 180 {
		t.Fatal("filename length not bounded")
	}
	for _, value := range []string{"<svg xmlns='http://www.w3.org/2000/svg'></svg>", "<!DOCTYPE html><html></html>", strings.Repeat(" ", 600) + "<script>alert(1)</script>"} {
		if safeText([]byte(value)) {
			t.Fatal("active content accepted as plain text")
		}
	}
	if !safeText([]byte("Synthetic patient-free text.")) {
		t.Fatal("plain text rejected")
	}
	if _, ok := permittedMIME([]byte("<html>test</html>")); ok {
		t.Fatal("HTML MIME accepted")
	}
	if _, ok := permittedMIME([]byte("%PDF-1.7\n")); !ok {
		t.Fatal("PDF header rejected")
	}
}

func TestStorageRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(dir, "quarantine")); err != nil {
		t.Fatal(err)
	}
	if _, err := New(&gorm.DB{}, Config{StorageDir: dir, MaxBytes: 1024}, testScanner{}); err == nil {
		t.Fatal("symlink storage accepted")
	}
}

func TestFilesScopeQuarantineAndRevocation(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not configured")
	}
	u, err := url.Parse(dsn)
	if err != nil || !strings.HasSuffix(strings.Trim(u.Path, "/"), "_test") {
		t.Fatal("files integration tests require a dedicated _test database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("cannot open test database")
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()
	auth, err := identity.New(db, identity.Config{Environment: "test", SessionTTL: time.Hour, TrustedOrigins: []string{"http://localhost:3100"}, EncryptionKey: bytes.Repeat([]byte{1}, 32), RequireAdminMFA: false})
	if err != nil {
		t.Fatal(err)
	}
	store, err := New(db, Config{StorageDir: t.TempDir(), MaxBytes: 1024}, testScanner{})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	auth.RegisterRoutes(mux)
	store.RegisterRoutes(mux, auth)
	facility, _ := audit.NewID()
	unit, _ := audit.NewID()
	type login struct {
		cookie   *http.Cookie
		csrf, id string
	}
	createUser := func(facility, unit string) login {
		t.Helper()
		id, _ := audit.NewID()
		email := "files-" + id + "@example.test"
		password := "Synthetic-Files-Test-Password-44!"
		hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES (?,?,?,?,?,?,?)`, id, email, "Synthetic file tester", string(hash), "admin", facility, unit).Error; err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(map[string]string{"email": email, "password": password})
		req := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewReader(body))
		req.Header.Set("Origin", "http://localhost:3100")
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "192.0.2.40:12345"
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatalf("login failed: %d", w.Code)
		}
		var result struct {
			CSRF string `json:"csrf_token"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		cookies := w.Result().Cookies()
		if len(cookies) == 0 || result.CSRF == "" {
			t.Fatal("missing session or CSRF")
		}
		return login{cookies[0], result.CSRF, id}
	}
	owner := createUser(facility, unit)
	otherFacility, _ := audit.NewID()
	otherUnit, _ := audit.NewID()
	other := createUser(otherFacility, otherUnit)
	upload := func(name, contents string) *httptest.ResponseRecorder {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		part, err := writer.CreateFormFile("file", name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(part, contents)
		_ = writer.Close()
		r := httptest.NewRequest("POST", "/api/v1/files", &body)
		r.AddCookie(owner.cookie)
		r.Header.Set("Origin", "http://localhost:3100")
		r.Header.Set("X-CSRF-Token", owner.csrf)
		r.Header.Set("Content-Type", writer.FormDataContentType())
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	download := func(id string, user login) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/v1/files/"+id+"/download", nil)
		r.AddCookie(user.cookie)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	w := upload("../../note.txt", "Synthetic clean file.")
	if w.Code != 201 {
		t.Fatalf("clean upload: status %d", w.Code)
	}
	var clean File
	_ = json.Unmarshal(w.Body.Bytes(), &clean)
	if clean.Status != "clean" || clean.OriginalName != "note.txt" {
		t.Fatal("incorrect clean file metadata")
	}
	if got := download(clean.ID, owner); got.Code != 200 || got.Body.String() != "Synthetic clean file." || !strings.HasPrefix(got.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal("authorized download failed")
	}
	if got := download(clean.ID, other); got.Code != 404 {
		t.Fatalf("cross-facility access allowed: %d", got.Code)
	}
	if err := db.Exec("UPDATE iam.users SET facility_id=?,unit_id=?,role='clinician' WHERE id=?", facility, unit, other.id).Error; err != nil {
		t.Fatal(err)
	}
	if got := download(clean.ID, other); got.Code != 404 {
		t.Fatalf("non-owner file access allowed: %d", got.Code)
	}
	if err := db.Exec("UPDATE iam.users SET role='viewer' WHERE id=?", other.id).Error; err != nil {
		t.Fatal(err)
	}
	if got := download(clean.ID, other); got.Code != 403 {
		t.Fatalf("action permission bypass: %d", got.Code)
	}
	if got := upload("large.txt", strings.Repeat("x", 1025)); got.Code != 413 {
		t.Fatal("oversized upload accepted")
	}
	if got := upload("bad.svg", "<svg></svg>"); got.Code != 415 {
		t.Fatal("SVG accepted")
	}
	store.scanner = testScanner{ErrInfected}
	w = upload("eicar.txt", "Synthetic scanner test.")
	if w.Code != 422 {
		t.Fatal("infected upload accepted")
	}
	var infected File
	_ = json.Unmarshal(w.Body.Bytes(), &infected)
	if got := download(infected.ID, owner); got.Code != 404 {
		t.Fatal("quarantine downloaded")
	}
	store.scanner = testScanner{errors.New("offline")}
	w = upload("unscanned.txt", "Synthetic scanner test.")
	if w.Code != 503 {
		t.Fatal("offline scanner accepted upload")
	}
	var failed File
	_ = json.Unmarshal(w.Body.Bytes(), &failed)
	if got := download(failed.ID, owner); got.Code != 404 {
		t.Fatal("unscanned upload downloaded")
	}
	if err := os.WriteFile(filepath.Join(store.cfg.StorageDir, "ready", clean.ID), []byte(strings.Repeat("x", int(clean.ByteSize))), 0600); err != nil {
		t.Fatal(err)
	}
	if got := download(clean.ID, owner); got.Code != 503 {
		t.Fatal("tampered file downloaded")
	}
	if err := db.Exec("UPDATE iam.users SET active=false WHERE id=?", owner.id).Error; err != nil {
		t.Fatal(err)
	}
	if got := download(clean.ID, owner); got.Code != 401 {
		t.Fatal("revoked account retains download access")
	}
}
