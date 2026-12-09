package master_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"aluraya/backend/internal/modules/identity"
	"aluraya/backend/internal/modules/master"
	masterapi "aluraya/backend/internal/modules/master/api"
	"aluraya/backend/internal/modules/pharmacy"
	"aluraya/backend/internal/platform/audit"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var _ masterapi.Resolver = (*master.Service)(nil)

// This suite exercises real session/CSRF middleware, PostgreSQL constraints and
// transactions. Fixtures are synthetic and retained in the disposable database:
// historical reference rows deliberately cannot be deleted by runtime.
func TestMasterPharmacyIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to a migrated disposable _test PostgreSQL database")
	}
	u, err := url.Parse(dsn)
	if err != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("master integration tests require a disposable _test database")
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
	newID := func() string {
		t.Helper()
		id, err := audit.NewID()
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	auth, err := identity.New(db, identity.Config{Environment: "development", SessionTTL: time.Hour, TrustedOrigins: []string{"http://localhost:3000"}, EncryptionKey: bytes.Repeat([]byte{0x71}, 32), RequireAdminMFA: false})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	auth.RegisterRoutes(mux)
	masterService := master.New(db)
	masterService.RegisterRoutes(mux, auth)
	pharmacy.New(db).RegisterRoutes(mux, auth)
	facility, unit, otherFacility, otherUnit := newID(), newID(), newID(), newID()
	password := "synthetic-master-test-password"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	type session struct {
		cookie *http.Cookie
		csrf   string
		ip     string
	}
	call := func(method, path string, payload any, a *session) *httptest.ResponseRecorder {
		data, _ := json.Marshal(payload)
		r := httptest.NewRequest(method, path, bytes.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://localhost:3000")
		if a != nil {
			r.AddCookie(a.cookie)
			r.Header.Set("X-CSRF-Token", a.csrf)
			r.RemoteAddr = a.ip
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	response := func(w *httptest.ResponseRecorder, want int) map[string]any {
		t.Helper()
		if w.Code != want {
			t.Fatalf("want HTTP %d, got %d: %s", want, w.Code, w.Body.String())
		}
		var result map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	item := func(w *httptest.ResponseRecorder, want int) map[string]any {
		t.Helper()
		return response(w, want)["item"].(map[string]any)
	}
	user := func(facilityID, unitID, role string) *session {
		t.Helper()
		id := newID()
		u := identity.User{ID: id, Email: "master-" + id + "@example.test", Name: "Synthetic master tester", Role: role, FacilityID: facilityID, UnitID: unitID, Active: true, PasswordHash: string(hash), MFALastStep: -1, RecoveryHashes: json.RawMessage(`[]`)}
		if err := db.Create(&u).Error; err != nil {
			t.Fatal(err)
		}
		ip, _ := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
		ip[0], ip[1] = 0xfd, 0x00
		a := &session{ip: net.JoinHostPort(net.IP(ip).String(), "10000")}
		requestData, _ := json.Marshal(map[string]any{"email": u.Email, "password": password})
		r := httptest.NewRequest("POST", "/api/v1/auth/login", bytes.NewReader(requestData))
		r.RemoteAddr = a.ip
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "http://localhost:3000")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		data := response(w, http.StatusOK)
		a.cookie, a.csrf = w.Result().Cookies()[0], data["csrf_token"].(string)
		return a
	}
	maker, reviewer, editor := user(facility, unit, "admin"), user(facility, unit, "admin"), user(facility, unit, "admin")
	outsider, reader := user(otherFacility, otherUnit, "admin"), user(facility, unit, "clinician")
	org := "/api/v1/master/organization/"
	response(call("GET", org+"units", nil, nil), 401)
	response(call("POST", org+"facilities", map[string]any{"id": otherFacility, "code": "SYN", "name": "Synthetic facility"}, maker), 422)
	f := item(call("POST", org+"facilities", map[string]any{"code": "SYN", "name": "Synthetic facility"}, maker), 201)
	if f["id"] != facility {
		t.Fatal("facility bootstrap did not use authenticated facility ID")
	}
	item(call("POST", org+"facilities", map[string]any{"code": "SYN", "name": "Other synthetic facility"}, outsider), 201)
	item(call("POST", org+"units", map[string]any{"id": otherUnit, "code": "OUTSIDE", "name": "Outside unit", "parent_id": otherFacility}, outsider), 201)
	response(call("POST", org+"units", map[string]any{"id": newID(), "code": "BAD", "name": "Invalid adoption", "parent_id": facility}, maker), 422)
	mainUnit := item(call("POST", org+"units", map[string]any{"id": unit, "code": "SYN-UNIT", "name": "Synthetic unit", "parent_id": facility}, maker), 201)
	if mainUnit["id"] != unit {
		t.Fatal("unit bootstrap did not adopt authenticated unit ID")
	}
	response(call("POST", org+"units", map[string]any{"code": "syn-unit", "name": "Duplicate case", "parent_id": facility}, maker), 409)
	response(call("POST", org+"rooms", map[string]any{"code": "BAD", "name": "Wrong parent type", "parent_id": facility}, maker), 422)
	response(call("POST", org+"rooms", map[string]any{"code": "BAD", "name": "Outside parent", "parent_id": otherUnit}, maker), 422)
	room := item(call("POST", org+"rooms", map[string]any{"code": "ROOM", "name": "Synthetic room", "parent_id": unit}, maker), 201)
	bed := item(call("POST", org+"beds", map[string]any{"code": "BED", "name": "Synthetic bed", "parent_id": room["id"]}, maker), 201)
	item(call("POST", org+"warehouses", map[string]any{"code": "WH", "name": "Synthetic warehouse", "parent_id": facility}, maker), 201)
	item(call("POST", org+"service-classes", map[string]any{"code": "CLASS", "name": "Synthetic service class", "parent_id": facility}, maker), 201)
	response(call("PATCH", org+"units/"+unit, map[string]any{"version": 1, "active": false}, maker), 409)
	response(call("PATCH", org+"facilities/"+facility, map[string]any{"version": 1, "active": false}, maker), 409)
	response(call("PATCH", org+"units/"+otherUnit, map[string]any{"version": 1, "name": "Outside tamper"}, maker), 404)
	response(call("POST", org+"units", map[string]any{"code": "DENIED", "name": "Forbidden write", "parent_id": facility}, reader), 403)
	response(call("GET", org+"units?limit=101", nil, maker), 422)
	if len(response(call("GET", org+"units?q=OUTSIDE", nil, maker), 200)["items"].([]any)) != 0 {
		t.Fatal("name/code search escaped authenticated facility scope")
	}
	ctx := context.Background()
	if err := masterService.ValidateUnit(ctx, nil, facility, unit); err != nil {
		t.Fatal("active local unit rejected: ", err)
	}
	if err := masterService.ValidateUnit(ctx, nil, facility, otherUnit); err == nil {
		t.Fatal("cross-facility unit accepted")
	}
	// Optimistic updates serialize correctly under concurrent requests.
	var wg sync.WaitGroup
	results := make(chan int, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- call("PATCH", org+"units/"+unit, map[string]any{"version": 1, "name": "Concurrent unit edit"}, maker).Code
		}()
	}
	wg.Wait()
	close(results)
	counts := map[int]int{}
	for status := range results {
		counts[status]++
	}
	if counts[200] != 1 || counts[409] != 1 {
		t.Fatalf("optimistic updates: %v", counts)
	}
	// Database uniqueness is authoritative for concurrent creates too.
	createResults := make(chan int, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			createResults <- call("POST", org+"units", map[string]any{"code": "RACE-CODE", "name": "Concurrent create", "parent_id": facility}, maker).Code
		}()
	}
	wg.Wait()
	close(createResults)
	counts = map[int]int{}
	for status := range createResults {
		counts[status]++
	}
	if counts[201] != 1 || counts[409] != 1 {
		t.Fatalf("concurrent code uniqueness: %v", counts)
	}
	item(call("PATCH", org+"beds/"+bed["id"].(string), map[string]any{"version": 1, "active": false}, maker), 200)
	item(call("PATCH", org+"rooms/"+room["id"].(string), map[string]any{"version": 1, "active": false}, maker), 200)
	item(call("PATCH", org+"units/"+unit, map[string]any{"version": 2, "active": false}, maker), 200)
	if err := masterService.ValidateUnit(ctx, nil, facility, unit); err == nil {
		t.Fatal("inactive unit accepted")
	}
	response(call("POST", org+"rooms", map[string]any{"code": "INACTIVE", "name": "Inactive parent", "parent_id": unit}, maker), 422)
	item(call("PATCH", org+"units/"+unit, map[string]any{"version": 3, "active": true}, maker), 200)

	today := time.Now().In(time.FixedZone("Asia/Jakarta", 7*60*60))
	for _, resource := range []struct {
		path, table string
		pharmacy    bool
	}{{"/api/v1/master/catalogs", "master.catalog_entries", false}, {"/api/v1/pharmacy/formulary", "pharmacy.formulary", true}} {
		t.Run(resource.table, func(t *testing.T) {
			payload := map[string]any{"code": "SYN-" + newID(), "name": "Synthetic reference original", "code_system": "synthetic-test", "code_version": "test-v1", "effective_from": today.Format("2006-01-02"), "mapping": map[string]any{"synthetic": true}}
			if resource.pharmacy {
				payload["dosage_form"], payload["strength"], payload["base_unit"], payload["dispense_unit"], payload["conversion_factor"] = "tablet", "100 mg", "tablet", "strip", "10.000000"
			} else {
				payload["kind"] = "procedure"
			}
			created := item(call("POST", resource.path, payload, maker), 201)
			id := created["id"].(string)
			path := resource.path + "/" + id
			response(call("POST", resource.path, payload, maker), 409)
			if !resource.pharmacy && masterService.ValidateAction(ctx, nil, facility, payload["code"].(string)) == nil {
				t.Fatal("draft procedure usable as active action")
			}
			payload["version"], payload["name"] = 1, "Synthetic reference edited"
			item(call("PATCH", path, payload, editor), 200)
			response(call("PATCH", path, payload, maker), 409)
			item(call("POST", path+"/submit", map[string]any{"version": 2}, maker), 200)
			response(call("POST", path+"/approve", map[string]any{"version": 3}, maker), 403)
			response(call("POST", path+"/approve", map[string]any{"version": 3}, editor), 403)
			response(call("POST", path+"/approve", map[string]any{"version": 3}, outsider), 404)
			active := item(call("POST", path+"/approve", map[string]any{"version": 3}, reviewer), 200)
			if active["status"] != "active" || active["effective_from"] != today.Format("2006-01-02") {
				t.Fatalf("unexpected active/date response: %v", active)
			}
			if !resource.pharmacy && masterService.ValidateAction(ctx, nil, facility, strings.ToLower(payload["code"].(string))) != nil {
				t.Fatal("effective procedure lookup should be case-insensitive")
			}
			payload["version"] = 4
			response(call("PATCH", path, payload, maker), 409)
			if err := db.Exec("UPDATE "+resource.table+" SET name='tampered',version=version+1 WHERE id=?", id).Error; err == nil {
				t.Fatal("database allowed published content mutation")
			}
			revision := item(call("POST", path+"/revise", map[string]any{"version": 4}, maker), 201)
			if revision["id"] == id || revision["revision"] != float64(2) || revision["status"] != "draft" {
				t.Fatalf("revision not a new retained record: %v", revision)
			}
			response(call("POST", path+"/revise", map[string]any{"version": 4}, maker), 409)
			newPath := resource.path + "/" + revision["id"].(string)
			payload["version"], payload["name"] = 1, "Synthetic revision two"
			item(call("PATCH", newPath, payload, maker), 200)
			item(call("POST", newPath+"/submit", map[string]any{"version": 2}, maker), 200)
			item(call("POST", newPath+"/approve", map[string]any{"version": 3}, reviewer), 200)
			var old struct{ Name, Status string }
			if err := db.Table(resource.table).Select("name,status").Where("id=?", id).Take(&old).Error; err != nil || old.Name != "Synthetic reference edited" || old.Status != "retired" {
				t.Fatalf("old revision not preserved: %+v %v", old, err)
			}
			var audits int64
			if err := db.Table("audit.events").Where("object_id=? AND action LIKE ?", id, "%.created").Count(&audits).Error; err != nil || audits != 1 {
				t.Fatalf("expected atomic create audit, got %d (%v)", audits, err)
			}
			if len(response(call("GET", resource.path+"?q="+payload["code"].(string), nil, outsider), 200)["items"].([]any)) != 0 {
				t.Fatal("catalog search escaped facility scope")
			}
			// Planned future entries cannot replace the currently effective revision.
			delete(payload, "version")
			payload["code"], payload["effective_from"] = "FUTURE-"+newID(), today.AddDate(0, 0, 2).Format("2006-01-02")
			future := item(call("POST", resource.path, payload, maker), 201)
			futurePath := resource.path + "/" + future["id"].(string)
			item(call("POST", futurePath+"/submit", map[string]any{"version": 1}, maker), 200)
			response(call("POST", futurePath+"/approve", map[string]any{"version": 2}, reviewer), 422)
			payload["code"], payload["effective_from"] = "DATE-"+newID(), "2026-02-30"
			response(call("POST", resource.path, payload, maker), 422)
			if resource.pharmacy {
				payload["effective_from"] = today.Format("2006-01-02")
				for _, invalid := range []any{"0", "-1", "1e3", "1.1234567", "100000000000000", 1.2} {
					payload["conversion_factor"] = invalid
					response(call("POST", resource.path, payload, maker), 422)
				}
			}
		})
	}
	var role string
	if err := db.Raw("SELECT current_user").Scan(&role).Error; err != nil {
		t.Fatal(err)
	}
	if role == "aluraya_runtime" {
		for _, table := range []string{"master.organization_nodes", "master.catalog_entries", "pharmacy.formulary"} {
			if err := db.Exec(fmt.Sprintf("DELETE FROM %s WHERE false", table)).Error; err == nil {
				t.Fatalf("runtime can delete %s", table)
			}
		}
	}
}
