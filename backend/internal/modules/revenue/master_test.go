package revenue

import (
	"aluraya/backend/internal/modules/identity"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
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

func TestRevenueMastersPricingIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set migrated dedicated _test TEST_DATABASE_URL")
	}
	u, e := url.Parse(dsn)
	if e != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("synthetic Revenue fixtures require _test DB")
	}
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal("connect PostgreSQL test DB")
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
	facility, foreignFacility, classID, foreignClass := id(), id(), id(), id()
	admin, reviewer, clinician, foreign := id(), id(), id(), id()
	password := "synthetic-revenue-test-password"
	hash, e := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if e != nil {
		t.Fatal(e)
	}
	for _, row := range []struct{ id, role, facility string }{{admin, "admin", facility}, {reviewer, "admin", facility}, {clinician, "clinician", facility}, {foreign, "admin", foreignFacility}} {
		if e = db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,?,?,?,?,?)`, row.id, row.id+"@example.test", "Synthetic Revenue Test", string(hash), row.role, row.facility, id()).Error; e != nil {
			t.Fatal(e)
		}
	}
	// The root adapter integration tests exercise real Master/Pharmacy boundaries.
	// These ports isolate Revenue's approval and historical pricing behavior.
	sourceVersion := int64(1)
	ports := Ports{Environment: "test", ResolveService: func(ctx context.Context, tx *gorm.DB, f, kind, code, date string) (revenueapi.ResourceRef, error) {
		if f != facility || !kindValid(kind) || !strings.HasPrefix(code, "SYNTHETIC_") {
			return revenueapi.ResourceRef{}, revInvalid("foreign service")
		}
		if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
			return revenueapi.ResourceRef{}, revInvalid("actual transaction required")
		}
		return revenueapi.ResourceRef{ID: classID, Kind: kind, Code: code, Name: "Synthetic service", Version: sourceVersion}, nil
	}, ResolveClass: func(ctx context.Context, tx *gorm.DB, f, id string) (revenueapi.ResourceRef, error) {
		if f != facility || id != classID {
			return revenueapi.ResourceRef{}, revInvalid("foreign class")
		}
		return revenueapi.ResourceRef{ID: id, Kind: "service_class", Code: "SYNTHETIC_CLASS", Name: "Synthetic class", Version: 1}, nil
	}}
	s := New(db, ports)
	clock := time.Now().UTC().Truncate(time.Second)
	s.now = func() time.Time { return clock }
	start := today(clock.AddDate(0, 0, -1))
	tomorrow := today(clock.AddDate(0, 0, 1))
	access, e := identity.New(db, identity.Config{Environment: "development", SessionTTL: time.Hour, TrustedOrigins: []string{"http://localhost:3000"}, EncryptionKey: bytes.Repeat([]byte{11}, 32), RequireAdminMFA: false})
	if e != nil {
		t.Fatal(e)
	}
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
		r.RemoteAddr = "[fd05:" + admin[:4] + "::1]:5555"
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
			t.Fatalf("expected HTTP%d got%d: %s", status, w.Code, w.Body.String())
		}
		var body map[string]any
		if e := json.Unmarshal(w.Body.Bytes(), &body); e != nil {
			t.Fatal(e)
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
	a, b, c, outside := login(admin), login(reviewer), login(clinician), login(foreign)
	object(call("GET", "/api/v1/revenue/tariffs", nil, nil), 401)
	object(call("GET", "/api/v1/revenue/tariffs", nil, c), 403)
	payer := item(call("POST", "/api/v1/revenue/guarantors", map[string]any{"code": "SYNTHETIC_PAYER", "name": "Synthetic insurance", "kind": "insurance"}, a), 201)
	payerID := payer["id"].(string)
	contractBody := map[string]any{"code": "SYNTHETIC_CONTRACT", "name": "Synthetic per-quote contract", "currency": "IDR", "guarantor_id": payerID, "coverage_percent": "80.0000", "coverage_cap": "100.0000", "discount_percent": "10.0000", "discount_cap": "20.0000", "effective_from": start}
	fractional := map[string]any{}
	for k, v := range contractBody {
		fractional[k] = v
	}
	fractional["coverage_cap"] = "0.9000"
	object(call("POST", "/api/v1/revenue/contracts", fractional, a), 422)
	contract := item(call("POST", "/api/v1/revenue/contracts", contractBody, a), 201)
	contractID := contract["id"].(string)
	item(call("POST", "/api/v1/revenue/contracts/"+contractID+"/submit", map[string]any{"version": 1}, a), 200)
	object(call("POST", "/api/v1/revenue/contracts/"+contractID+"/approve", map[string]any{"version": 2}, a), 403)
	item(call("POST", "/api/v1/revenue/contracts/"+contractID+"/approve", map[string]any{"version": 2}, b), 200)
	tariffBody := map[string]any{"code": "SYNTHETIC_TARIFF", "name": "Synthetic unit tariff", "currency": "IDR", "service_kind": "procedure", "service_code": "SYNTHETIC_SERVICE", "service_class_id": classID, "contract_id": contractID, "price": "100.5000", "effective_from": start}
	bad := map[string]any{}
	for k, v := range tariffBody {
		bad[k] = v
	}
	bad["service_class_id"] = foreignClass
	object(call("POST", "/api/v1/revenue/tariffs", bad, a), 422)
	bad["service_class_id"] = classID
	bad["price"] = 100.5
	object(call("POST", "/api/v1/revenue/tariffs", bad, a), 422)
	tariff := item(call("POST", "/api/v1/revenue/tariffs", tariffBody, a), 201)
	tariffID := tariff["id"].(string)
	item(call("POST", "/api/v1/revenue/tariffs/"+tariffID+"/submit", map[string]any{"version": 1}, a), 200)
	object(call("POST", "/api/v1/revenue/tariffs/"+tariffID+"/approve", map[string]any{"version": 2}, a), 403)
	tariff = item(call("POST", "/api/v1/revenue/tariffs/"+tariffID+"/approve", map[string]any{"version": 2}, b), 200)
	object(call("GET", "/api/v1/revenue/tariffs/"+tariffID, nil, outside), 404)
	patch := map[string]any{}
	for k, v := range tariffBody {
		patch[k] = v
	}
	patch["version"] = 3
	patch["price"] = "0"
	object(call("PATCH", "/api/v1/revenue/tariffs/"+tariffID, patch, a), 409)
	quoteBody := map[string]any{"tariff_id": tariffID, "contract_id": contractID, "service_class_id": classID, "quantity": "2.5000", "occurred_at": clock}
	quote := object(call("POST", "/api/v1/revenue/quotes", quoteBody, a), 201)["quote"].(map[string]any)
	quoteID := quote["id"].(string)
	price := quote["price_snapshot"].(map[string]any)
	if price["net_amount"] != "231.0000" || price["payer_amount"] != "100.0000" || price["patient_amount"] != "131.0000" || price["unrounded_net_amount"] != "231.2500" {
		t.Fatalf("exact per-quote split wrong: %+v", price)
	}
	t.Run("outpatient procedure pricing preview", func(t *testing.T) {
		ctx := context.Background()
		tx := db.Begin()
		defer tx.Rollback()
		in := revenueapi.ProcedureCharge{
			OrderID: id(), SourceID: id(), PatientID: id(), ServiceCode: "SYNTHETIC_SERVICE", Quantity: "2.5000",
			OccurredAt: clock, TariffID: tariffID, ContractID: &contractID, GuarantorID: &payerID, ServiceClassID: &classID,
		}
		preview, err := s.PreviewProcedureTariff(ctx, tx, facility, in)
		if err != nil || preview == nil || len(preview.Token) != 64 || preview.TariffID != tariffID || preview.UnitPrice != "100.5000" ||
			preview.NetAmount != "231.0000" || preview.PatientAmount != "131.0000" || preview.PayerAmount != "100.0000" {
			t.Fatalf("wrong procedure split: %+v, %v", preview, err)
		}
		for _, change := range []func(*revenueapi.ProcedureCharge){
			func(v *revenueapi.ProcedureCharge) { v.ServiceClassID = &foreignClass },
			func(v *revenueapi.ProcedureCharge) { v.GuarantorID = &foreign },
			func(v *revenueapi.ProcedureCharge) { v.ContractID = nil },
			func(v *revenueapi.ProcedureCharge) { v.OccurredAt = clock.AddDate(0, 0, -3) },
		} {
			altered := in
			change(&altered)
			if result, err := s.PreviewProcedureTariff(ctx, tx, facility, altered); err != nil || result != nil {
				t.Fatalf("unexpected cross-context preview: %+v, %v", result, err)
			}
		}
		reject := func(v revenueapi.ProcedureCharge) {
			t.Helper()
			_, err := s.CaptureProcedure(ctx, tx, facility, v, admin, id())
			if problem, ok := err.(*chargeProblem); !ok || problem.Status != 409 {
				t.Fatalf("expected monetary conflict before capture, got %v", err)
			}
		}
		in.AutoTariffToken = &preview.Token
		altered := in
		altered.OccurredAt = clock.Add(-time.Second)
		reject(altered)
		altered = in
		altered.OrderID = id()
		reject(altered)
		// A general rate becomes available after the contract-only preview.
		if err = tx.Exec(`INSERT INTO revenue.tariffs(id,facility_id,lineage_id,revision,code,name,currency,service_kind,service_code,price,service_snapshot,effective_from,status,created_by,updated_by,submitted_by,reviewed_by,reviewed_at)
              VALUES(?,?,?,1,'SYN_GENERAL','General','IDR','procedure','SYNTHETIC_SERVICE',125,'{}',?,'active',?,?,?,?,now())`, id(), facility, id(), start, admin, admin, admin, reviewer).Error; err != nil {
			t.Fatal(err)
		}
		reject(in)
		var count int64
		if err = tx.Model(&Quote{}).Where("facility_id=?", facility).Count(&count).Error; err != nil || count != 1 {
			t.Fatalf("preview or rejected capture created quotes: %d %v", count, err)
		}
	})
	t.Run("supporting service tariffs include effective WIB date", func(t *testing.T) {
		tx := db.Begin()
		defer tx.Rollback()
		at := time.Date(2026, 12, 16, 17, 0, 0, 0, time.UTC)
		for kind, list := range map[string]func(context.Context, *gorm.DB, string, time.Time, int, int) ([]json.RawMessage, error){
			"examination": s.ListDiagnosticTariffs,
			"drug":        s.ListDispensingTariffs,
		} {
			if err := tx.Exec(`INSERT INTO revenue.tariffs(id,facility_id,lineage_id,revision,code,name,currency,service_kind,service_code,price,service_snapshot,effective_from,status,created_by,updated_by,submitted_by,reviewed_by,reviewed_at)
                  VALUES(?,?,?,1,?,'General','IDR',?,'SYNTHETIC_SERVICE',125,'{}','2026-12-17','active',?,?,?,?,now())`, id(), facility, id(), "SYN_"+kind, kind, admin, admin, admin, reviewer).Error; err != nil {
				t.Fatal(err)
			}
			items, err := list(context.Background(), tx, facility, at.Add(-time.Second), 100, 0)
			if err != nil || len(items) != 0 {
				t.Fatalf("early %s tariff %v", kind, err)
			}
			items, err = list(context.Background(), tx, facility, at, 100, 0)
			var row struct {
				PricedOn string `json:"priced_on"`
				Kind     string `json:"service_kind"`
			}
			if err != nil || len(items) != 1 || json.Unmarshal(items[0], &row) != nil || row.Kind != kind || row.PricedOn != "2026-12-17" {
				t.Fatalf("wrong %s day: %+v, %v", kind, row, err)
			}
		}
	})
	competing := map[string]any{}
	for k, v := range tariffBody {
		competing[k] = v
	}
	competing["code"] = "SYNTHETIC_COMPETING"
	other := item(call("POST", "/api/v1/revenue/tariffs", competing, a), 201)
	otherID := other["id"].(string)
	item(call("POST", "/api/v1/revenue/tariffs/"+otherID+"/submit", map[string]any{"version": 1}, a), 200)
	object(call("POST", "/api/v1/revenue/tariffs/"+otherID+"/approve", map[string]any{"version": 2}, b), 409)
	revised := item(call("POST", "/api/v1/revenue/tariffs/"+tariffID+"/revise", map[string]any{"version": 3}, a), 201)
	newID := revised["id"].(string)
	newBody := map[string]any{}
	for k, v := range tariffBody {
		newBody[k] = v
	}
	newBody["version"] = 1
	newBody["effective_from"] = tomorrow
	newBody["price"] = "200.0000"
	item(call("PATCH", "/api/v1/revenue/tariffs/"+newID, newBody, a), 200)
	item(call("POST", "/api/v1/revenue/tariffs/"+newID+"/submit", map[string]any{"version": 2}, a), 200)
	item(call("POST", "/api/v1/revenue/tariffs/"+newID+"/approve", map[string]any{"version": 3}, b), 200)
	beforeCutover := object(call("POST", "/api/v1/revenue/quotes", quoteBody, a), 201)["quote"].(map[string]any)["price_snapshot"].(map[string]any)
	if beforeCutover["unit_price"] != "100.5000" {
		t.Fatal("future replacement retired current price early")
	}
	saved := object(call("GET", "/api/v1/revenue/quotes/"+quoteID, nil, a), 200)["quote"].(map[string]any)["price_snapshot"].(map[string]any)
	if saved["unit_price"] != "100.5000" {
		t.Fatal("historical quote floated after tariff revision")
	}
	oldEvent := clock
	clock = clock.AddDate(0, 0, 1)
	quoteBody["tariff_id"] = newID
	quoteBody["occurred_at"] = clock
	afterCutover := object(call("POST", "/api/v1/revenue/quotes", quoteBody, a), 201)["quote"].(map[string]any)["price_snapshot"].(map[string]any)
	if afterCutover["unit_price"] != "200.0000" {
		t.Fatal("new tariff not selected at cutover")
	}
	quoteBody["tariff_id"] = tariffID
	object(call("POST", "/api/v1/revenue/quotes", quoteBody, a), 409)
	quoteBody["occurred_at"] = oldEvent
	object(call("POST", "/api/v1/revenue/quotes", quoteBody, a), 201)
	packageBody := map[string]any{"code": "SYNTHETIC_PACKAGE", "name": "Synthetic fixed package", "currency": "IDR", "price": "125.5000", "effective_from": start, "components": []any{map[string]any{"service_kind": "procedure", "service_code": "SYNTHETIC_SERVICE", "quantity": "1", "included": true}, map[string]any{"service_kind": "examination", "service_code": "SYNTHETIC_EXCLUDED", "quantity": "1", "included": false}}}
	pack := item(call("POST", "/api/v1/revenue/packages", packageBody, a), 201)
	packID := pack["id"].(string)
	item(call("POST", "/api/v1/revenue/packages/"+packID+"/submit", map[string]any{"version": 1}, a), 200)
	item(call("POST", "/api/v1/revenue/packages/"+packID+"/approve", map[string]any{"version": 2}, b), 200)
	sourceVersion = 2
	packageQuote := object(call("POST", "/api/v1/revenue/quotes", map[string]any{"package_id": packID, "quantity": "1", "occurred_at": clock}, a), 201)["quote"].(map[string]any)["price_snapshot"].(map[string]any)
	component := packageQuote["package_snapshot"].(map[string]any)["components"].([]any)[0].(map[string]any)
	if component["source_ref"].(map[string]any)["version"] != float64(1) || packageQuote["net_amount"] != "126.0000" {
		t.Fatal("package components or fixed price floated")
	}
	// Concurrent competing keys cannot both activate on overlapping dates.
	ids := []string{}
	for _, code := range []string{"SYNTHETIC_RACE_A", "SYNTHETIC_RACE_B"} {
		body := map[string]any{"code": code, "name": "Synthetic race tariff", "currency": "IDR", "service_kind": "procedure", "service_code": "SYNTHETIC_RACE", "price": "1", "effective_from": start}
		v := item(call("POST", "/api/v1/revenue/tariffs", body, a), 201)
		rid := v["id"].(string)
		item(call("POST", "/api/v1/revenue/tariffs/"+rid+"/submit", map[string]any{"version": 1}, a), 200)
		ids = append(ids, rid)
	}
	var wg sync.WaitGroup
	results := make(chan int, 2)
	for _, rid := range ids {
		wg.Add(1)
		go func(rid string) {
			defer wg.Done()
			results <- call("POST", "/api/v1/revenue/tariffs/"+rid+"/approve", map[string]any{"version": 2}, b).Code
		}(rid)
	}
	wg.Wait()
	close(results)
	counts := map[int]int{}
	for status := range results {
		counts[status]++
	}
	if counts[200] != 1 || counts[409] != 1 {
		t.Fatalf("date-overlap approval race: %+v", counts)
	}
	if e = db.Exec("UPDATE revenue.tariffs SET price='NaN'::numeric WHERE id=?", tariffID).Error; e == nil {
		t.Fatal("database accepted NaN money")
	}
	if e = db.Exec("UPDATE revenue.contracts SET coverage_cap=0.9 WHERE id=?", contractID).Error; e == nil {
		t.Fatal("database accepted fractional coverage cap")
	}
	var canUpdate bool
	if e = db.Raw("SELECT has_table_privilege(current_user,'revenue.quotes','UPDATE')").Scan(&canUpdate).Error; e != nil || canUpdate {
		t.Fatal("runtime can overwrite immutable quote")
	}
}
