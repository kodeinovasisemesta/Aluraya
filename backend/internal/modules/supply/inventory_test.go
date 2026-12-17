package supply

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"aluraya/backend/internal/modules/identity"
	supplyapi "aluraya/backend/internal/modules/supply/api"
	"aluraya/backend/internal/platform/audit"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// This exercises real PostgreSQL locks, owner transaction handles and SQL role
// restrictions. No fixture is written to an existing application database.
func TestSupplyInventoryIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires migrated dedicated _test PostgreSQL")
	}
	u, err := url.Parse(dsn)
	if err != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("dedicated _test database required")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("connect dedicated test database")
	}
	rawDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rawDB.Close() })
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	id := func() string { value, err := audit.NewID(); must(err); return value }
	ctx := context.Background()
	facility, unit, actor, reviewer, viewer, warehouse := id(), id(), id(), id(), id(), id()
	now := time.Now().UTC().Truncate(time.Second)
	password := "Synthetic Supply Test Password"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	must(err)
	for _, user := range []struct{ id, role string }{{actor, "admin"}, {reviewer, "admin"}, {viewer, "viewer"}} {
		must(db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,?, ?,?,?,?)`, user.id, user.id+"@example.test", "Synthetic Supply Actor", string(hash), user.role, facility, unit).Error)
	}
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','SYN_SUP_FAC','Synthetic Supply Facility',?)`, facility, facility, actor).Error)
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'unit',?,'SYN_SUP_UNIT','Synthetic Supply Unit',?)`, unit, facility, facility, actor).Error)
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'warehouse',?,'SYN_SUP_WH','Synthetic Supply Warehouse',?)`, warehouse, facility, facility, actor).Error)
	var warehouseActive atomic.Bool
	warehouseActive.Store(true)
	actualTx := func(tx *gorm.DB) bool {
		if tx == nil || tx.Statement == nil {
			return false
		}
		_, ok := tx.Statement.ConnPool.(gorm.TxCommitter)
		return ok
	}
	ports := Ports{
		ResolveWarehouse: func(_ context.Context, tx *gorm.DB, f, w string) (json.RawMessage, error) {
			if !actualTx(tx) || f != facility || w != warehouse || !warehouseActive.Load() {
				return nil, errors.New("inactive/foreign warehouse or nontransaction reference")
			}
			return json.Marshal(map[string]any{"id": warehouse, "code": "SYN_WAREHOUSE", "name": "Synthetic Supply Warehouse", "version": 1})
		},
		ResolveDrug: func(_ context.Context, tx *gorm.DB, f, code string, _ time.Time) (json.RawMessage, error) {
			if !actualTx(tx) || f != facility || code != "SYN_DRUG" {
				return nil, errors.New("unapproved drug")
			}
			return json.Marshal(map[string]any{"id": warehouse, "kind": "drug", "code": code, "name": "Synthetic Stock Drug", "version": 3, "revision": 2, "dosage_form": "SYNTHETIC", "strength": "SIMULATION", "base_unit": "SYN_UNIT", "dispense_unit": "SYN_PACK", "conversion_factor": "12.000000"})
		},
	}
	svc := New(db, ports)
	svc.now = func() time.Time { return now }
	access, err := identity.New(db, identity.Config{Environment: "development", SessionTTL: time.Hour, TrustedOrigins: []string{"http://localhost:3000"}, EncryptionKey: bytes.Repeat([]byte{19}, 32), RequireAdminMFA: false})
	must(err)
	mux := http.NewServeMux()
	access.RegisterRoutes(mux)
	svc.RegisterRoutes(mux, access)
	type session struct {
		cookie *http.Cookie
		csrf   string
	}
	call := func(method, path string, body any, user *session) *httptest.ResponseRecorder {
		var encoded []byte
		if body != nil {
			encoded, _ = json.Marshal(body)
		}
		prefix := "/api/v1/supply/"
		if strings.HasPrefix(path, "auth/") {
			prefix = "/api/v1/"
		}
		r := httptest.NewRequest(method, prefix+path, bytes.NewReader(encoded))
		r.RemoteAddr = "[fd08:" + actor[:4] + "::1]:2234"
		r.Header.Set("Origin", "http://localhost:3000")
		r.Header.Set("Content-Type", "application/json")
		if user != nil {
			r.AddCookie(user.cookie)
			r.Header.Set("X-CSRF-Token", user.csrf)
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
		var result map[string]any
		must(json.Unmarshal(w.Body.Bytes(), &result))
		return result
	}
	item := func(w *httptest.ResponseRecorder, status int) map[string]any {
		t.Helper()
		return object(w, status)["item"].(map[string]any)
	}
	login := func(actor string) *session {
		w := call("POST", "auth/login", map[string]any{"email": actor + "@example.test", "password": password}, nil)
		response := object(w, 200)
		return &session{w.Result().Cookies()[0], response["csrf_token"].(string)}
	}
	a, b, v := login(actor), login(reviewer), login(viewer)
	object(call("GET", "items", nil, nil), 401)
	object(call("GET", "items", nil, v), 403)
	newItem := func(serial bool) map[string]any {
		t.Helper()
		return item(call("POST", "items", map[string]any{"idempotency_key": id(), "code": "SYN_" + id(), "name": "Synthetic Supply Consumable", "kind": "consumable", "base_unit": "SYN_UNIT", "dispense_unit": "SYN_UNIT", "conversion_factor": "1.000000", "serial_tracked": serial, "expiry_required": true}, a), 201)
	}
	newLocation := func() map[string]any {
		t.Helper()
		return item(call("POST", "locations", map[string]any{"idempotency_key": id(), "warehouse_id": warehouse, "code": "SYN_" + id(), "name": "Synthetic Supply Location"}, a), 201)
	}
	newBatch := func(stockItem map[string]any, expiry, status string) map[string]any {
		t.Helper()
		serial := ""
		if stockItem["serial_tracked"] == true {
			serial = "SYN_SERIAL_" + id()
		}
		created := item(call("POST", "batches", map[string]any{"idempotency_key": id(), "item_id": stockItem["id"], "code": "SYN_" + id(), "serial_number": serial, "expires_on": expiry, "status": status, "evidence_ref": "SYN_EVIDENCE", "reason": "Synthetic batch verification evidence"}, a), 201)
		if created["expires_on"] != expiry {
			t.Fatal("expiry date transport changed format")
		}
		return created
	}
	expiry := now.AddDate(0, 1, 0).Format("2006-01-02")
	loc, otherLoc, stockItem := newLocation(), newLocation(), newItem(false)
	batch := newBatch(stockItem, expiry, "released")
	receiptBody := func(batch, location map[string]any, quantity string) map[string]any {
		return map[string]any{"idempotency_key": id(), "batch_id": batch["id"], "location_id": location["id"], "base_quantity": quantity, "kind": "receipt", "source_key": "SYN_RECEIPT_" + id(), "evidence_ref": "SYN_RECEIVING_DOCUMENT", "occurred_at": now.Add(-time.Minute).Format(time.RFC3339), "reason": "Synthetic physical receipt evidence"}
	}
	receive := func(batch, location map[string]any, quantity string) map[string]any {
		t.Helper()
		return object(call("POST", "receipts", receiptBody(batch, location, quantity), a), 201)
	}
	balance := func(batch, location map[string]any) map[string]any {
		t.Helper()
		response := object(call("GET", "balances?batch_id="+batch["id"].(string)+"&location_id="+location["id"].(string), nil, a), 200)
		rows := response["items"].([]any)
		if len(rows) != 1 {
			t.Fatalf("expected one balance, got%d", len(rows))
		}
		return rows[0].(map[string]any)
	}
	command := func(batch, location map[string]any, quantity string) supplyapi.Command {
		return supplyapi.Command{SourceDomain: "pharmacy.dispensing", SourceKey: "SYN_SOURCE_" + id(), SourceRevision: 1, BatchID: batch["id"].(string), LocationID: location["id"].(string), BaseQuantity: quantity, Reason: "Synthetic verified inventory source", EvidenceRef: "SYN_INTERNAL_SOURCE_EVIDENCE"}
	}
	reserve := func(cmd supplyapi.Command) (result supplyapi.Result, err error) {
		err = db.Transaction(func(tx *gorm.DB) error {
			var e error
			result, e = svc.Reserve(ctx, tx, facility, actor, cmd, "synthetic-request")
			return e
		})
		return
	}
	procurementUser := func(role string) *session {
		t.Helper()
		staffID := id()
		must(db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,?, ?,?,?,?)`,
			staffID, staffID+"@example.test", "Synthetic Procurement Actor", string(hash), role, facility, unit).Error)
		return login(staffID)
	}
	t.Run("planning reserves once and locks an independent award to the PO", func(t *testing.T) {
		type obj = map[string]any
		const evidence = "Bukti perencanaan sintetis"
		maker, reviewer := procurementUser("supply_maker"), procurementUser("supply_reviewer")
		object(call("GET", "budgets", nil, v), 403)
		body := obj{"idempotency_key": id(), "center_code": "CC-001", "center_name": "Instalasi Gizi", "year": planningYear(now), "ceiling": "100", "evidence_ref": evidence}
		object(call("POST", "budgets", body, maker), 403)
		plan := item(call("POST", "budgets", body, reviewer), 201)
		object(call("POST", "budgets", body, reviewer), 200)
		body["idempotency_key"] = id()
		object(call("POST", "budgets", body, reviewer), 409)
		body["year"] = planningYear(now) + 1
		future := item(call("POST", "budgets", body, reviewer), 201)
		check := func(reserved, committed, received, available string) {
			t.Helper()
			rows := object(call("GET", "budgets?q=gizi&id="+plan["id"].(string), nil, maker), 200)["items"].([]any)
			if len(rows) != 1 {
				t.Fatal("missing budget")
			}
			row := rows[0].(obj)
			if row["reserved"] != reserved || row["committed"] != committed || row["received"] != received || row["available"] != available {
				t.Fatalf("incorrect balance %+v", row)
			}
		}
		check("0.0000", "0.0000", "0.0000", "100.0000")
		request := func(number string) obj {
			return obj{"idempotency_key": id(), "request_number": number, "budget_id": plan["id"], "item_id": stockItem["id"], "kind": "inventory", "quantity": "4", "estimated_price": "25", "reason": evidence}
		}
		tooEarly := request("PR-FUTURE")
		tooEarly["budget_id"] = future["id"]
		object(call("POST", "requisitions", tooEarly, maker), 409)
		// Two users competing for the same last rupiah cannot both reserve it.
		competition := make(chan *httptest.ResponseRecorder, 2)
		for _, number := range []string{"PR-A", "PR-B"} {
			body := request(number)
			go func() { competition <- call("POST", "requisitions", body, a) }()
		}
		first, second := <-competition, <-competition
		if first.Code != 201 {
			first, second = second, first
		}
		r := item(first, 201)
		object(second, 409)
		check("100.0000", "0.0000", "0.0000", "0.0000")
		path := "requisitions/" + r["id"].(string) + "/"
		supplier := func(code string) any {
			return item(call("POST", "suppliers", obj{"idempotency_key": id(), "code": code, "name": "Pemasok " + code, "evidence_ref": evidence}, maker), 201)["id"]
		}
		vendor1, vendor2 := supplier("V-1"), supplier("V-2")
		bid := func(vendor any, price string, version int) obj {
			return obj{"idempotency_key": id(), "supplier_id": vendor, "unit_price": price, "version": version, "evidence_ref": evidence}
		}
		quote1 := item(call("POST", path+"quotes", bid(vendor1, "27", 1), b), 201)["quotes"].([]any)[0].(obj)
		award := func(q obj, version int) obj {
			return obj{"idempotency_key": id(), "version": version, "quote_id": q["id"], "reason": evidence}
		}
		object(call("POST", path+"award", award(quote1, 2), reviewer), 409)
		object(call("POST", path+"quotes", bid(vendor1, "22", 2), maker), 409)
		object(call("POST", path+"quotes", bid(vendor2, "22", 1), maker), 409)
		quote2 := item(call("POST", path+"quotes", bid(vendor2, "22.50", 2), maker), 201)["quotes"].([]any)[0].(obj)
		if quote2["supplier_id"] != vendor2 || quote2["amount"] != "90.0000" {
			t.Fatal("comparison not sorted by exact amount")
		}
		object(call("POST", path+"award", award(quote1, 3), reviewer), 409)
		object(call("POST", path+"award", award(quote2, 3), a), 403)
		object(call("POST", path+"award", award(quote2, 3), b), 403)
		object(call("POST", path+"award", award(quote2, 3), reviewer), 201)
		check("90.0000", "0.0000", "0.0000", "10.0000")
		convert := obj{"idempotency_key": id(), "version": 4, "po_number": "PO-PR", "evidence_ref": evidence, "unit_price": "1"}
		object(call("POST", path+"order", convert, maker), 422)
		delete(convert, "unit_price")
		po := item(call("POST", path+"order", convert, maker), 201)
		if po["requisition_id"] != r["id"] || po["request_number"] != r["request_number"] || po["center_code"] != "CC-001" || po["supplier_id"] != vendor2 || po["total"] != "90.0000" {
			t.Fatalf("invalid planned order %+v", po)
		}
		object(call("POST", path+"order", convert, maker), 200)
		convert["idempotency_key"], convert["version"] = id(), 5
		object(call("POST", path+"order", convert, maker), 409)
		decision := func(v int) obj { return obj{"idempotency_key": id(), "version": v, "reason": evidence} }
		object(call("POST", path+"decline", decision(5), reviewer), 409)
		check("0.0000", "90.0000", "0.0000", "10.0000")
		poPath := "purchase-orders/" + po["id"].(string) + "/"
		object(call("POST", poPath+"approve", decision(1), reviewer), 201)
		delivery := obj{"idempotency_key": id(), "version": 2, "line_id": po["lines"].([]any)[0].(obj)["id"], "batch_id": newBatch(stockItem, expiry, "released")["id"], "location_id": loc["id"], "quantity": "1", "receipt_number": "RECV-PR", "occurred_at": now, "evidence_ref": evidence}
		object(call("POST", poPath+"receive", delivery, maker), 201)
		check("0.0000", "67.5000", "22.5000", "10.0000")
		object(call("POST", poPath+"cancel", decision(3), reviewer), 201)
		check("0.0000", "0.0000", "22.5000", "77.5000")
		rows := object(call("GET", "requisitions?q=PO-PR&id="+r["id"].(string), nil, reviewer), 200)["items"].([]any)
		if len(rows) != 1 || rows[0].(obj)["status"] != "cancelled" || rows[0].(obj)["po_id"] != po["id"] {
			t.Fatal("lost PO trace")
		}
		retry := request("PR-DECLINE")
		retry["estimated_price"] = "10"
		other := item(call("POST", "requisitions", retry, maker), 201)
		check("40.0000", "0.0000", "22.5000", "37.5000")
		object(call("POST", "requisitions/"+other["id"].(string)+"/decline", decision(1), reviewer), 201)
		check("0.0000", "0.0000", "22.5000", "77.5000")
		if err := db.Exec("UPDATE supply.purchase_budgets SET ceiling=1000 WHERE id=?", plan["id"]).Error; err == nil {
			t.Fatal("runtime changed a budget")
		}
	})
	t.Run("PO review partial receipts duplicate serial safeguards and cancellation", func(t *testing.T) {
		a, b := procurementUser("supply_maker"), procurementUser("supply_reviewer")
		warehouseUser := procurementUser("gudang")
		object(call("GET", "items", nil, warehouseUser), 200)
		object(call("GET", "suppliers", nil, warehouseUser), 403)
		object(call("GET", "purchase-orders", nil, warehouseUser), 403)
		object(call("POST", "purchase-orders", nil, warehouseUser), 403)
		object(call("POST", "purchase-orders", nil, b), 403)
		object(call("GET", "purchase-orders", nil, v), 403)
		object(call("POST", "suppliers", nil, v), 403)
		vendorInput := map[string]any{"idempotency_key": id(), "code": "sup-1", "name": "Pemasok Uji", "evidence_ref": "Dokumen pemasok sintetis"}
		vendor := item(call("POST", "suppliers", vendorInput, a), 201)
		if vendor["code"] != "SUP-1" {
			t.Fatal("supplier code must be canonical")
		}
		vendorInput["idempotency_key"] = id()
		object(call("POST", "suppliers", vendorInput, a), 409)
		serialItem := newItem(true)
		stockBatch := newBatch(stockItem, expiry, "released")
		assetBatch := newBatch(serialItem, expiry, "released")
		stockSerial := newBatch(serialItem, expiry, "released")
		receive(stockSerial, loc, "1")
		inventoryLine := map[string]any{"item_id": stockItem["id"], "kind": "inventory", "quantity": "2.5", "unit_price": "12.5"}
		assetLine := map[string]any{"item_id": serialItem["id"], "kind": "asset", "quantity": "2", "unit_price": "2400"}
		create := map[string]any{"idempotency_key": id(), "supplier_id": vendor["id"], "po_number": "po-1",
			"evidence_ref": "Dokumen order sintetis", "lines": []any{inventoryLine, assetLine}}
		inventoryLine["kind"] = "asset"
		object(call("POST", "purchase-orders", create, a), 422)
		inventoryLine["kind"] = "inventory"
		inventoryLine["unit_price"] = "0.0001"
		object(call("POST", "purchase-orders", create, a), 422)
		inventoryLine["unit_price"] = "12.5"
		order := item(call("POST", "purchase-orders", create, a), 201)
		if order["total"] != "4831.2500" || order["status"] != "submitted" || order["mine"] != true {
			t.Fatalf("invalid PO total/status: %v", order)
		}
		create["idempotency_key"] = id()
		object(call("POST", "purchase-orders", create, a), 409)
		poID := order["id"].(string)
		path := "purchase-orders/" + poID + "/"
		getOrder := func(status string) map[string]any {
			t.Helper()
			rows := object(call("GET", "purchase-orders?status="+status+"&id="+poID+"&q=pemasok", nil, b), 200)["items"].([]any)
			if len(rows) != 1 {
				t.Fatalf("missing order for status %s", status)
			}
			return rows[0].(map[string]any)
		}
		if getOrder("submitted")["mine"] != false {
			t.Fatal("reviewer cannot be the order maker")
		}
		lines := order["lines"].([]any)
		delivery := func(n string, version, index int, lot map[string]any, quantity string) map[string]any {
			return map[string]any{"idempotency_key": id(), "version": version, "line_id": lines[index].(map[string]any)["id"],
				"batch_id": lot["id"], "location_id": loc["id"], "quantity": quantity, "receipt_number": n,
				"evidence_ref": "Dokumen penerimaan sintetis", "occurred_at": now.Format(time.RFC3339)}
		}
		decision := func(version int) map[string]any {
			return map[string]any{"idempotency_key": id(), "version": version, "reason": "Pemeriksaan pesanan sintetis"}
		}
		object(call("POST", path+"receive", delivery("r1", 1, 0, stockBatch, "1"), a), 409)
		object(call("POST", path+"approve", decision(1), a), 403)
		object(call("POST", path+"receive", delivery("r1", 1, 0, stockBatch, "1"), b), 403)
		object(call("POST", path+"approve", decision(1), b), 201)
		object(call("POST", path+"receive", delivery("r1", 2, 0, stockBatch, "3"), a), 409)
		object(call("POST", path+"receive", delivery("r1", 2, 0, assetBatch, "1"), a), 409)
		object(call("POST", path+"receive", delivery("r1", 2, 0, newBatch(stockItem, expiry, "quarantine"), "1"), a), 409)
		badDay := delivery("r1", 2, 0, stockBatch, "1")
		badDay["occurred_at"] = now.Add(-24 * time.Hour)
		object(call("POST", path+"receive", badDay, a), 422)
		first := delivery("r1", 2, 0, stockBatch, "1.2")
		partial := item(call("POST", path+"receive", first, a), 201)
		object(call("POST", path+"receive", first, a), 200)
		if partial["status"] != "partial" || partial["version"] != float64(3) || partial["lines"].([]any)[0].(map[string]any)["remaining"] != "1.3000" {
			t.Fatalf("bad progress: %v", partial)
		}
		object(call("POST", path+"receive", delivery("R1", 3, 0, stockBatch, "1.2"), a), 409)
		if balance(stockBatch, loc)["on_hand"] != "1.2000" {
			t.Fatal("duplicate delivery changed stock")
		}
		object(call("POST", path+"receive", delivery("r2", 3, 1, assetBatch, "2"), a), 422)
		object(call("POST", path+"receive", delivery("r2", 3, 1, stockSerial, "1"), a), 409)
		object(call("POST", path+"receive", delivery("r1", 3, 1, assetBatch, "1"), a), 201)
		object(call("POST", path+"receive", delivery("r2", 4, 1, assetBatch, "1"), a), 409)
		object(call("POST", "receipts", receiptBody(assetBatch, loc, "1"), a), 409)
		var stockCount int64
		must(db.Table("supply.movements").Where("batch_id=?", assetBatch["id"]).Count(&stockCount).Error)
		if stockCount != 0 {
			t.Fatal("capital asset generated a stock entry")
		}
		object(call("POST", path+"cancel", decision(3), b), 409)
		object(call("POST", path+"cancel", decision(4), a), 403)
		object(call("POST", path+"cancel", decision(4), b), 201)
		result := getOrder("cancelled")
		cancelled := result["lines"].([]any)[0].(map[string]any)
		if cancelled["cancelled"] != "1.3000" || cancelled["remaining"] != "0.0000" || len(result["receipts"].([]any)) != 2 {
			t.Fatalf("cancellation changed delivered quantities: %v", result)
		}
		object(call("POST", path+"receive", delivery("r2", 5, 0, stockBatch, "1"), a), 409)
		// A creator with both grants still cannot decide their own order.
		// Two receivers racing the same final quantity can post only one entry.
		admin := procurementUser("admin")
		create["idempotency_key"], create["po_number"], create["lines"] = id(), "PO-FINAL", []any{inventoryLine}
		order = item(call("POST", "purchase-orders", create, admin), 201)
		lines = order["lines"].([]any)
		path = "purchase-orders/" + order["id"].(string) + "/"
		object(call("POST", path+"approve", decision(1), admin), 403)
		object(call("POST", path+"approve", decision(1), b), 201)
		competition := make(chan int, 2)
		for _, number := range []string{"F-1", "F-2"} {
			payload := delivery(number, 2, 0, stockBatch, "2.5")
			go func() { competition <- call("POST", path+"receive", payload, a).Code }()
		}
		one, two := <-competition, <-competition
		if !((one == 201 && two == 409) || (one == 409 && two == 201)) || balance(stockBatch, loc)["on_hand"] != "3.7000" {
			t.Fatalf("concurrent delivery results %d %d", one, two)
		}
		object(call("POST", path+"cancel", decision(3), b), 409)
		if err := db.Exec("UPDATE supply.purchase_order_lines SET unit_price=1 WHERE po_id=?", poID).Error; err == nil {
			t.Fatal("runtime edited approved PO price")
		}
		if err := db.Exec("DELETE FROM supply.purchase_receipts WHERE facility_id=?", facility).Error; err == nil {
			t.Fatal("runtime removed delivery evidence")
		}
	})

	t.Run("facility search and object scope", func(t *testing.T) {
		foreignFacility, foreignID := id(), id()
		foreignItem := Item{ID: foreignID, FacilityID: foreignFacility, Code: "SYN_FOREIGN", Name: "Synthetic Foreign Supply Marker", Kind: "consumable", BaseUnit: "SYN_UNIT", DispenseUnit: "SYN_UNIT", ConversionFactor: "1.000000", SourceSnapshot: json.RawMessage(`{}`), Active: true, Version: 1, CreatedBy: actor, CreatedAt: now, UpdatedAt: now}
		must(db.Create(&foreignItem).Error)
		foreignBatch := Batch{ID: id(), FacilityID: foreignFacility, ItemID: foreignID, Code: "SYN_FOREIGN_BATCH", Status: "released", Version: 1, CreatedBy: actor, StatusBy: actor, CreatedAt: now, UpdatedAt: now}
		must(db.Create(&foreignBatch).Error)
		object(call("GET", "batches/"+foreignBatch.ID, nil, a), 404)
		response := object(call("GET", "items?q=Synthetic&limit=100", nil, a), 200)
		encoded, _ := json.Marshal(response)
		if strings.Contains(string(encoded), foreignID) || strings.Contains(string(encoded), "Foreign Supply Marker") {
			t.Fatal("search OR condition escaped facility scope")
		}
	})

	t.Run("owner units exact amounts source receipts opening cutoff", func(t *testing.T) {
		drug := item(call("POST", "items", map[string]any{"idempotency_key": id(), "code": "SYN_LINKED_DRUG", "name": "Synthetic Linked Drug", "kind": "drug", "drug_code": "SYN_DRUG", "serial_tracked": false, "expiry_required": true}, a), 201)
		if drug["conversion_factor"] != "12.000000" || drug["base_unit"] != "SYN_UNIT" || drug["dispense_unit"] != "SYN_PACK" {
			t.Fatal("source units/conversion not retained exactly")
		}
		object(call("PATCH", "items/"+drug["id"].(string), map[string]any{"idempotency_key": id(), "version": 1, "name": "Synthetic Linked Drug", "active": true, "base_unit": "tamper"}, a), 422)
		medication := newBatch(drug, expiry, "quarantine")
		receive(medication, loc, "1")
		medBalance := balance(medication, loc)
		object(call("POST", "disposals", map[string]any{"idempotency_key": id(), "document_number": "SYN-RX", "batch_id": medication["id"], "location_id": loc["id"], "balance_version": medBalance["version"], "batch_version": medBalance["batch_version"], "base_quantity": "1", "witness_ref": "Synthetic witness", "reason": "Drug belongs to pharmacy workflow", "evidence_ref": "Synthetic document"}, a), 409)
		huge := newBatch(stockItem, expiry, "released")
		body := receiptBody(huge, loc, "9007199254740993.1234")
		first := object(call("POST", "receipts", body, a), 201)
		if first["balance"].(map[string]any)["on_hand"] != "9007199254740993.1234" {
			t.Fatal("quantity lost precision above JS safe integer")
		}
		replay := object(call("POST", "receipts", body, a), 200)
		if replay["movement"].(map[string]any)["id"] != first["movement"].(map[string]any)["id"] {
			t.Fatal("receipt retry duplicated movement")
		}
		body["base_quantity"] = "9007199254740993.1233"
		object(call("POST", "receipts", body, a), 409)
		body["idempotency_key"] = id()
		object(call("POST", "receipts", body, a), 409)
		for _, invalid := range []any{"NaN", "Infinity", "1e2", "0.00001", "-1", "0", 1.25} {
			bad := receiptBody(huge, loc, "1")
			bad["base_quantity"] = invalid
			object(call("POST", "receipts", bad, a), 422)
		}
		openingBatch := newBatch(stockItem, expiry, "released")
		opening := receiptBody(openingBatch, loc, "2.5000")
		opening["kind"] = "opening"
		opening["cutoff_at"] = now.Add(-30 * time.Second).Format(time.RFC3339)
		object(call("POST", "receipts", opening, a), 201)
		object(call("POST", "receipts", receiptBody(openingBatch, loc, "1"), a), 409)
		opening["idempotency_key"] = id()
		opening["source_key"] = id()
		object(call("POST", "receipts", opening, a), 409)
	})

	t.Run("last unit concurrency source binding release and issue", func(t *testing.T) {
		receive(batch, loc, "1")
		var wg sync.WaitGroup
		type outcome struct {
			cmd    supplyapi.Command
			result supplyapi.Result
			err    error
		}
		out := make(chan outcome, 6)
		for range 6 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				cmd := command(batch, loc, "1")
				result, err := reserve(cmd)
				out <- outcome{cmd, result, err}
			}()
		}
		wg.Wait()
		close(out)
		var winner outcome
		successes := 0
		for result := range out {
			if result.err == nil {
				successes++
				winner = result
			}
		}
		if successes != 1 {
			t.Fatalf("last unit had%d winners", successes)
		}
		if row := balance(batch, loc); row["on_hand"] != "1.0000" || row["reserved"] != "1.0000" || row["available"] != "0.0000" {
			t.Fatal("reservation does not reconcile")
		}
		retry, err := reserve(winner.cmd)
		must(err)
		if retry.ReservationID != winner.result.ReservationID {
			t.Fatal("internal retry changed reservation")
		}
		conflict := winner.cmd
		conflict.BaseQuantity = "0.5"
		if _, err := reserve(conflict); err == nil {
			t.Fatal("same source revision payload conflict accepted")
		}
		foreign := winner.cmd
		foreign.SourceRevision++
		foreign.BatchID = newBatch(stockItem, expiry, "released")["id"].(string)
		if _, err := reserve(foreign); err == nil {
			t.Fatal("source key rebound to different batch across revisions")
		}
		issue := winner.cmd
		issue.ReservationID = winner.result.ReservationID
		issue.ExpectedVersion = winner.result.Version
		var issued supplyapi.Result
		must(db.Transaction(func(tx *gorm.DB) error {
			var err error
			issued, err = svc.Issue(ctx, tx, facility, actor, issue, "synthetic-issue")
			return err
		}))
		if row := balance(batch, loc); row["on_hand"] != "0.0000" || row["reserved"] != "0.0000" {
			t.Fatal("issue did not consume physical and reserved together")
		}
		must(db.Transaction(func(tx *gorm.DB) error {
			replay, err := svc.Issue(ctx, tx, facility, actor, issue, "synthetic-retry")
			if err == nil && replay.MovementID != issued.MovementID {
				t.Fatal("issue retry duplicated movement")
			}
			return err
		}))
		returned := command(batch, loc, "1")
		returned.IssueMovementID = issued.MovementID
		must(db.Transaction(func(tx *gorm.DB) error {
			_, err := svc.Return(ctx, tx, facility, actor, returned, "synthetic-return")
			return err
		}))
		must(db.Transaction(func(tx *gorm.DB) error {
			result, err := svc.Return(ctx, tx, facility, actor, returned, "synthetic-return-retry")
			if err == nil && !result.Replayed {
				t.Fatal("return source replay was not identified")
			}
			return err
		}))
		if row := balance(batch, loc); row["on_hand"] != "1.0000" || row["available"] != "0.0000" || row["batch_status"] != "quarantine" {
			t.Fatal("return silently became available")
		}
		tooMuch := returned
		tooMuch.SourceKey = id()
		if err := db.Transaction(func(tx *gorm.DB) error {
			_, err := svc.Return(ctx, tx, facility, actor, tooMuch, "synthetic-over-return")
			return err
		}); err == nil {
			t.Fatal("cumulative return exceeded actual issued stock")
		}
		current := object(call("GET", "batches/"+batch["id"].(string), nil, a), 200)["item"].(map[string]any)
		releaseBatch := map[string]any{"idempotency_key": id(), "version": current["version"], "status": "released", "reason": "Synthetic independent inspection evidence", "evidence_ref": "SYN_INSPECTION"}
		object(call("POST", "batches/"+batch["id"].(string)+"/status", releaseBatch, a), 403)
		releaseBatch["idempotency_key"] = id()
		item(call("POST", "batches/"+batch["id"].(string)+"/status", releaseBatch, b), 201)
		if balance(batch, loc)["available"] != "1.0000" {
			t.Fatal("independent inspection did not release eligible stock")
		}
		second := command(batch, loc, "1")
		newReserve, err := reserve(second)
		must(err)
		second.ReservationID = newReserve.ReservationID
		second.ExpectedVersion = newReserve.Version
		var secondIssue supplyapi.Result
		must(db.Transaction(func(tx *gorm.DB) error {
			var err error
			secondIssue, err = svc.Issue(ctx, tx, facility, actor, second, "second-source-issue")
			return err
		}))
		rebound := returned
		rebound.SourceRevision++
		rebound.IssueMovementID = secondIssue.MovementID
		if err := db.Transaction(func(tx *gorm.DB) error {
			_, err := svc.Return(ctx, tx, facility, actor, rebound, "source-return-rebind")
			return err
		}); err == nil {
			t.Fatal("return source key rebound to another issue across revisions")
		}
		properReturn := command(batch, loc, "1")
		properReturn.IssueMovementID = secondIssue.MovementID
		must(db.Transaction(func(tx *gorm.DB) error {
			_, err := svc.Return(ctx, tx, facility, actor, properReturn, "second-proper-return")
			return err
		}))
		current = object(call("GET", "batches/"+batch["id"].(string), nil, a), 200)["item"].(map[string]any)
		releaseBatch["idempotency_key"] = id()
		releaseBatch["version"] = current["version"]
		item(call("POST", "batches/"+batch["id"].(string)+"/status", releaseBatch, b), 201)
		newReserve, err = reserve(command(batch, loc, "1"))
		must(err)
		release := command(batch, loc, "1")
		release.ReservationID = newReserve.ReservationID
		release.ExpectedVersion = newReserve.Version
		must(db.Transaction(func(tx *gorm.DB) error {
			_, err := svc.Release(ctx, tx, facility, actor, release, "synthetic-release")
			return err
		}))
		if row := balance(batch, loc); row["on_hand"] != "1.0000" || row["reserved"] != "0.0000" || row["available"] != "1.0000" {
			t.Fatal("release moved physical stock")
		}
	})

	t.Run("blocked batches warehouse and serial constraints", func(t *testing.T) {
		for _, status := range []string{"quarantine", "released"} {
			expiryDate := expiry
			if status == "released" {
				expiryDate = day(now)
			}
			blocked := newBatch(stockItem, expiryDate, status)
			receive(blocked, loc, "2")
			if status == "released" {
				svc.now = func() time.Time { return now.AddDate(0, 0, 2) }
			}
			if _, err := reserve(command(blocked, loc, "1")); err == nil {
				t.Fatal("blocked stock reserved")
			}
			if balance(blocked, loc)["available"] != "0.0000" {
				t.Fatal("blocked stock exposed available")
			}
			svc.now = func() time.Time { return now }
		}
		recall := newBatch(stockItem, expiry, "released")
		receive(recall, loc, "2")
		hold := command(recall, loc, "1")
		reservation, err := reserve(hold)
		must(err)
		item(call("POST", "batches/"+recall["id"].(string)+"/status", map[string]any{"idempotency_key": id(), "version": 1, "status": "recalled", "reason": "Synthetic manufacturer recall evidence", "evidence_ref": "SYN_RECALL"}, a), 201)
		if row := balance(recall, loc); row["available"] != "0.0000" || row["reserved"] != "1.0000" {
			t.Fatal("recall hid reservation or exposed available stock")
		}
		hold.ReservationID = reservation.ReservationID
		hold.ExpectedVersion = reservation.Version
		if err := db.Transaction(func(tx *gorm.DB) error {
			_, err := svc.Issue(ctx, tx, facility, actor, hold, "blocked-issue")
			return err
		}); err == nil {
			t.Fatal("recalled reservation consumed")
		}
		must(db.Transaction(func(tx *gorm.DB) error {
			_, err := svc.Release(ctx, tx, facility, actor, hold, "blocked-release")
			return err
		}))
		warehouseActive.Store(false)
		if _, err := reserve(command(batch, loc, "1")); err == nil {
			t.Fatal("inactive warehouse reserved")
		}
		warehouseActive.Store(true)
		serialItem := newItem(true)
		serialBatch := newBatch(serialItem, expiry, "released")
		object(call("POST", "receipts", receiptBody(serialBatch, loc, "0.5"), a), 422)
		receive(serialBatch, loc, "1")
		object(call("POST", "receipts", receiptBody(serialBatch, otherLoc, "1"), a), 409)
		object(call("POST", "batches", map[string]any{"idempotency_key": id(), "item_id": serialItem["id"], "code": "SYN_" + id(), "serial_number": serialBatch["serial_number"], "expires_on": expiry, "status": "released", "evidence_ref": "SYN_EVIDENCE", "reason": "Synthetic duplicate serial evidence"}, a), 409)
	})

	t.Run("transfer count review stale snapshots and reconciliation", func(t *testing.T) {
		countBatch := newBatch(stockItem, expiry, "released")
		receive(countBatch, loc, "10")
		transfer := map[string]any{"idempotency_key": id(), "batch_id": countBatch["id"], "from_location_id": loc["id"], "to_location_id": otherLoc["id"], "base_quantity": "2.5000", "source_key": id(), "evidence_ref": "SYN_TRANSFER", "reason": "Synthetic actual physical transfer evidence"}
		req := item(call("POST", "transfers", transfer, a), 201)
		if req["status"] != "requested" || balance(countBatch, loc)["on_hand"] != "10.0000" {
			t.Fatal("request moved stock")
		}
		handoff := func(v any) map[string]any {
			return map[string]any{"idempotency_key": id(), "version": v, "reason": "Synthetic transfer evidence", "evidence_ref": "SYN_RECEIPT"}
		}
		path := "transfers/" + req["id"].(string) + "/"
		object(call("POST", path+"dispatch", handoff(1), a), 403)
		sent := item(call("POST", path+"dispatch", handoff(1), b), 201)
		if sent["status"] != "in_transit" || sent["out_movement_id"] == nil || sent["in_movement_id"] != nil || balance(countBatch, loc)["on_hand"] != "7.5000" {
			t.Fatal("dispatch did not isolate transit stock")
		}
		object(call("POST", path+"receive", handoff(2), b), 403)
		proof := handoff(2)
		received := item(call("POST", path+"receive", proof, a), 201)
		if received["status"] != "received" || received["in_movement_id"] == nil || balance(countBatch, otherLoc)["on_hand"] != "2.5000" {
			t.Fatal("receipt missing its transfer leg")
		}
		object(call("POST", path+"receive", proof, a), 200)
		object(call("POST", "transfers", transfer, a), 200)
		stockCount := func(quantity string) map[string]any {
			row := balance(countBatch, loc)
			cutoff := item(call("POST", "counts", map[string]any{"idempotency_key": id(), "batch_id": countBatch["id"], "location_id": loc["id"], "balance_version": row["version"], "reason": "Synthetic cutoff before count", "evidence_ref": "SYN_CUTOFF"}, a), 201)
			if cutoff["status"] != "cutoff" || cutoff["counted_quantity"] != nil {
				t.Fatalf("counted before cutoff: %v", cutoff)
			}
			return item(call("POST", "counts/"+cutoff["id"].(string)+"/submit", map[string]any{"idempotency_key": id(), "version": cutoff["version"], "counted_quantity": quantity, "reason": "Synthetic witnessed physical stock count", "evidence_ref": "SYN_COUNT"}, a), 201)
		}
		count := stockCount("7")
		approval := map[string]any{"idempotency_key": id(), "version": count["version"], "reason": "Synthetic independent count review", "evidence_ref": "SYN_REVIEW"}
		object(call("POST", "counts/"+count["id"].(string)+"/approve", approval, a), 403)
		reserveCmd := command(countBatch, loc, "1")
		held, err := reserve(reserveCmd)
		must(err)
		approval["idempotency_key"] = id()
		object(call("POST", "counts/"+count["id"].(string)+"/approve", approval, b), 409)
		item(call("POST", "counts/"+count["id"].(string)+"/reject", approval, b), 201)
		tooLow := stockCount("0")
		approval["idempotency_key"] = id()
		approval["version"] = tooLow["version"]
		object(call("POST", "counts/"+tooLow["id"].(string)+"/approve", approval, b), 409)
		reserveCmd.ReservationID = held.ReservationID
		reserveCmd.ExpectedVersion = held.Version
		must(db.Transaction(func(tx *gorm.DB) error {
			_, err := svc.Release(ctx, tx, facility, actor, reserveCmd, "count-release")
			return err
		}))
		item(call("POST", "counts/"+tooLow["id"].(string)+"/cancel", approval, a), 201)
		validCount := stockCount("7")
		approval["idempotency_key"] = id()
		approval["version"] = validCount["version"]
		item(call("POST", "counts/"+validCount["id"].(string)+"/approve", approval, b), 201)
		if balance(countBatch, loc)["on_hand"] != "7.0000" {
			t.Fatal("approved count did not create exact adjustment")
		}
		var beforeMovements int64
		must(db.Table("supply.movements").Where("facility_id=?", facility).Count(&beforeMovements).Error)
		transfer["idempotency_key"] = id()
		transfer["source_key"] = id()
		transfer["base_quantity"] = "1"
		req = item(call("POST", "transfers", transfer, a), 201)
		path = "transfers/" + req["id"].(string) + "/"
		var writes atomic.Int64
		const failSecondTransferEvent = "synthetic_supply_transfer_second_event"
		must(db.Callback().Raw().Before("gorm:raw").Register(failSecondTransferEvent, func(tx *gorm.DB) {
			if strings.Contains(tx.Statement.SQL.String(), "INSERT INTO platform.outbox_events") && writes.Add(1) == 2 {
				tx.AddError(errors.New("synthetic failure after transfer movement and evidence"))
			}
		}))
		failedTransfer := call("POST", path+"dispatch", handoff(1), b)
		must(db.Callback().Raw().Remove(failSecondTransferEvent))
		object(failedTransfer, 503)
		rejected := item(call("POST", path+"reject", handoff(1), b), 201)
		if rejected["status"] != "rejected" || rejected["out_movement_id"] != nil {
			t.Fatal("blocked rollback/rejection")
		}
		object(call("POST", path+"receive", handoff(2), a), 409)
		var afterMovements int64
		must(db.Table("supply.movements").Where("facility_id=?", facility).Count(&afterMovements).Error)
		if beforeMovements != afterMovements || balance(countBatch, loc)["on_hand"] != "7.0000" || balance(countBatch, otherLoc)["on_hand"] != "2.5000" {
			t.Fatal("failed transfer left one leg, balance or ledger effect")
		}
		if reconciled := object(call("GET", "reconciliation?limit=100", nil, a), 200); reconciled["consistent"] != true {
			t.Fatal("ledger/reservation reconciliation failed")
		}
	})

	t.Run("cutoff author stale batch and zero delta", func(t *testing.T) {
		type obj = map[string]any
		const proof = "Synthetic physical inventory"
		lot := newBatch(stockItem, expiry, "released")
		receive(lot, loc, "4")
		snapshot := func() obj {
			return obj{"idempotency_key": id(), "batch_id": lot["id"], "location_id": loc["id"], "balance_version": balance(lot, loc)["version"], "reason": proof, "evidence_ref": proof}
		}
		decision := func(ver any) obj {
			return obj{"idempotency_key": id(), "version": ver, "reason": proof, "evidence_ref": proof}
		}
		input := snapshot()
		cutoff := item(call("POST", "counts", input, a), 201)
		if item(call("POST", "counts", input, a), 200)["id"] != cutoff["id"] {
			t.Fatal("replayed cutoff duplicated")
		}
		object(call("POST", "counts", snapshot(), a), 409)
		bad := snapshot()
		bad["counted_quantity"] = "1"
		object(call("POST", "counts", bad, a), 422)
		path := "counts/" + cutoff["id"].(string) + "/"
		object(call("POST", path+"approve", decision(1), b), 409)
		submit := decision(1)
		submit["counted_quantity"] = "4"
		object(call("POST", path+"submit", submit, b), 403)
		change := decision(lot["version"])
		change["status"] = "quarantine"
		item(call("POST", "batches/"+lot["id"].(string)+"/status", change, b), 201)
		object(call("POST", path+"submit", submit, a), 409)
		rows := object(call("GET", "counts?status=cutoff&id="+cutoff["id"].(string), nil, b), 200)["items"].([]any)
		if len(rows) != 1 || rows[0].(obj)["stale"] != true || rows[0].(obj)["counted_quantity"] != nil {
			t.Fatalf("stale snapshot not shown: %v", rows)
		}
		item(call("POST", path+"cancel", decision(1), a), 201)
		cutoff = item(call("POST", "counts", snapshot(), a), 201)
		path = "counts/" + cutoff["id"].(string) + "/"
		submit["idempotency_key"] = id()
		pending := item(call("POST", path+"submit", submit, a), 201)
		if pending["expected_quantity"] != "4.0000" || pending["counted_quantity"] != "4.0000" || pending["counted_at"] == nil {
			t.Fatalf("missing physical result %v", pending)
		}
		approved := item(call("POST", path+"approve", decision(pending["version"]), b), 201)
		if approved["status"] != "approved" || approved["movement_id"] != nil || balance(lot, loc)["version"] != cutoff["balance_version"] {
			t.Fatal("zero variance caused artificial movement")
		}
		rows = object(call("GET", "counts?q="+lot["code"].(string)+"&status=approved", nil, b), 200)["items"].([]any)
		if len(rows) != 1 || rows[0].(obj)["delta"] != "0.0000" || rows[0].(obj)["stale"] != false {
			t.Fatalf("invalid zero variance %v", rows)
		}
		if events := object(call("GET", path+"history", nil, b), 200)["items"].([]any); len(events) != 3 {
			t.Fatalf("history lost %v", events)
		}
	})

	t.Run("recall impact and independent disposal", func(t *testing.T) {
		type obj = map[string]any
		const proof = "Synthetic disposal document"
		lot := newBatch(stockItem, expiry, "released")
		receive(lot, loc, "4.5")
		receive(lot, otherLoc, "1")
		maker, checker := procurementUser("supply_maker"), procurementUser("supply_reviewer")
		decision := func(ver any) obj {
			return obj{"idempotency_key": id(), "version": ver, "reason": proof, "evidence_ref": proof}
		}
		request := func(batch obj, qty string) obj {
			row := balance(batch, loc)
			return obj{"idempotency_key": id(), "document_number": "DEST-" + id(), "batch_id": batch["id"], "location_id": loc["id"], "balance_version": row["version"], "batch_version": row["batch_version"], "base_quantity": qty, "witness_ref": "Synthetic witness", "reason": proof, "evidence_ref": proof}
		}
		object(call("POST", "disposals", request(lot, "1"), maker), 409)
		hold := command(lot, loc, "1")
		held, e := reserve(hold)
		must(e)
		change := decision(lot["version"])
		change["status"] = "recalled"
		batchPath := "batches/" + lot["id"].(string)
		item(call("POST", batchPath+"/status", change, checker), 201)
		impact := object(call("GET", batchPath, nil, maker), 200)["impact"].(obj)
		if impact["on_hand"] != "5.5000" || impact["reserved"] != "1.0000" || impact["active_reservations"] != float64(1) || impact["location_count"] != float64(2) {
			t.Fatalf("incorrect recall impact: %v", impact)
		}
		impacted := object(call("GET", "balances?control=recall&q="+lot["code"].(string), nil, maker), 200)["items"].([]any)
		if len(impacted) != 2 || impacted[0].(obj)["item_kind"] != "consumable" || impacted[0].(obj)["available"] != "0.0000" {
			t.Fatalf("incorrect recall stock %v", impacted)
		}
		object(call("POST", "disposals", request(lot, "3.5001"), maker), 409)
		missing := request(lot, "1")
		delete(missing, "witness_ref")
		object(call("POST", "disposals", missing, maker), 422)
		body := request(lot, "3.5")
		object(call("POST", "disposals", body, checker), 403)
		proposed := item(call("POST", "disposals", body, maker), 201)
		if proposed["status"] != "pending" || balance(lot, loc)["on_hand"] != "4.5000" {
			t.Fatal("stock destroyed before approval")
		}
		if item(call("POST", "disposals", body, maker), 200)["id"] != proposed["id"] {
			t.Fatal("request replay mismatch")
		}
		object(call("POST", "disposals", request(lot, "1"), maker), 409)
		object(call("POST", "counts", obj{"idempotency_key": id(), "batch_id": lot["id"], "location_id": loc["id"], "balance_version": body["balance_version"], "reason": proof, "evidence_ref": proof}, maker), 409)
		path := "disposals/" + proposed["id"].(string) + "/"
		object(call("POST", path+"approve", decision(1), maker), 403)
		object(call("POST", path+"cancel", decision(1), a), 403)
		object(call("POST", path+"approve", decision(2), checker), 409)
		// Releasing a reservation also invalidates a proposed disposal.
		must(db.Transaction(func(tx *gorm.DB) error {
			_, err := svc.Release(ctx, tx, facility, actor, supplyapi.Command{SourceDomain: "pharmacy.dispensing", SourceKey: hold.SourceKey, SourceRevision: 2, ReservationID: held.ReservationID, ExpectedVersion: held.Version, Reason: proof}, "disposal-release")
			return err
		}))
		object(call("POST", path+"approve", decision(1), checker), 409)
		item(call("POST", path+"reject", decision(1), checker), 201)
		body = request(lot, "3.5")
		proposed = item(call("POST", "disposals", body, a), 201)
		path = "disposals/" + proposed["id"].(string) + "/"
		object(call("POST", path+"approve", decision(1), a), 403)
		approve := decision(1)
		completed := make(chan *httptest.ResponseRecorder, 2)
		for range 2 {
			go func() { completed <- call("POST", path+"approve", approve, checker) }()
		}
		first, second := <-completed, <-completed
		if first.Code == 200 {
			first, second = second, first
		}
		result := item(first, 201)
		if replay := item(second, 200); result["movement_id"] == nil || replay["movement_id"] != result["movement_id"] || balance(lot, loc)["on_hand"] != "1.0000" {
			t.Fatal("destruction not exactly once")
		}
		if err := db.Exec("UPDATE supply.disposals SET version=version+1,base_quantity=1 WHERE id=?", result["id"]).Error; err == nil {
			t.Fatal("approved document modified")
		}
		rows := object(call("GET", "disposals?status=approved&q="+body["document_number"].(string), nil, a), 200)["items"].([]any)
		if len(rows) != 1 || rows[0].(obj)["delta"] != "-3.5000" || rows[0].(obj)["movement_id"] != result["movement_id"] {
			t.Fatalf("incomplete disposal details %v", rows)
		}
		if events := object(call("GET", path+"history", nil, checker), 200)["items"].([]any); len(events) != 2 {
			t.Fatalf("invalid disposal history %v", events)
		}
		if summary := object(call("GET", batchPath, nil, maker), 200)["impact"].(obj); summary["destroyed"] != "3.5000" || summary["on_hand"] != "2.0000" {
			t.Fatalf("wrong aggregate impact %v", summary)
		}
		duplicate := request(lot, "1")
		duplicate["document_number"] = strings.ToLower(body["document_number"].(string))
		object(call("POST", "disposals", duplicate, a), 409)
		if rows := object(call("GET", "reconciliation?batch_id="+lot["id"].(string), nil, a), 200); rows["consistent"] != true {
			t.Fatal("unbalanced stock ledger after disposal")
		}

	})
	t.Run("caller transaction active actor audit outbox and immutable SQL", func(t *testing.T) {
		atomicBatch := newBatch(stockItem, expiry, "released")
		receive(atomicBatch, loc, "4")
		cmd := command(atomicBatch, loc, "1")
		if _, err := svc.Reserve(ctx, db, facility, actor, cmd, "nontransaction"); err == nil {
			t.Fatal("internal API accepted nontransaction DB")
		}
		if err := db.Transaction(func(tx *gorm.DB) error {
			_, err := svc.Reserve(ctx, tx, id(), actor, cmd, "foreign-facility")
			return err
		}); err == nil {
			t.Fatal("foreign facility actor accepted")
		}
		must(db.Exec("UPDATE iam.users SET active=false WHERE id=?", reviewer).Error)
		if err := db.Transaction(func(tx *gorm.DB) error {
			_, err := svc.Reserve(ctx, tx, facility, reviewer, cmd, "inactive-actor")
			return err
		}); err == nil {
			t.Fatal("inactive actor accepted")
		}
		must(db.Exec("UPDATE iam.users SET active=true WHERE id=?", reviewer).Error)
		badDomain := cmd
		badDomain.SourceDomain = "untrusted.source"
		if _, err := reserve(badDomain); err == nil {
			t.Fatal("unsupported source domain accepted")
		}
		counts := func() []int64 {
			t.Helper()
			result := []int64{}
			for _, table := range []string{"supply.reservations", "supply.history", "supply.source_receipts", "supply.source_bindings", "supply.requests", "supply.movements", "audit.events", "platform.outbox_events"} {
				var n int64
				must(db.Table(table).Where("facility_id=?", facility).Count(&n).Error)
				result = append(result, n)
			}
			return result
		}
		before := counts()
		rollback := errors.New("synthetic caller rollback after domain/audit/outbox")
		err := db.Transaction(func(tx *gorm.DB) error {
			if _, err := svc.Reserve(ctx, tx, facility, actor, cmd, "caller-rollback"); err != nil {
				return err
			}
			return rollback
		})
		if !errors.Is(err, rollback) {
			t.Fatal(err)
		}
		after := counts()
		for i := range before {
			if before[i] != after[i] {
				t.Fatal("caller rollback left reservation/audit/outbox")
			}
		}
		if balance(atomicBatch, loc)["reserved"] != "0.0000" {
			t.Fatal("caller rollback left materialized reserved")
		}
		for _, table := range []string{"audit.events", "platform.outbox_events", "supply.source_receipts"} {
			callback := "synthetic_supply_fail_" + strings.ReplaceAll(table, ".", "_")
			if table != "platform.outbox_events" {
				must(db.Callback().Create().Before("gorm:create").Register(callback, func(tx *gorm.DB) {
					if tx.Statement.Table == table || (tx.Statement.Schema != nil && tx.Statement.Schema.Table == table) {
						tx.AddError(errors.New("synthetic injected persistence failure"))
					}
				}))
			} else {
				must(db.Callback().Raw().Before("gorm:raw").Register(callback, func(tx *gorm.DB) {
					if strings.Contains(tx.Statement.SQL.String(), "INSERT INTO "+table) {
						tx.AddError(errors.New("synthetic injected persistence failure"))
					}
				}))
			}
			before = counts()
			failing := command(atomicBatch, loc, "1")
			_, err := reserve(failing)
			if table != "platform.outbox_events" {
				must(db.Callback().Create().Remove(callback))
			} else {
				must(db.Callback().Raw().Remove(callback))
			}
			if err == nil {
				t.Fatalf("injected%s failure was ignored", table)
			}
			after = counts()
			for i := range before {
				if before[i] != after[i] {
					t.Fatalf("%s failure left domain/audit/outbox", table)
				}
			}
		}
		if err := db.Exec("UPDATE supply.movements SET reason='tampered' WHERE facility_id=?", facility).Error; err == nil {
			t.Fatal("runtime rewrote ledger")
		}
		if err := db.Exec("DELETE FROM supply.movements WHERE facility_id=?", facility).Error; err == nil {
			t.Fatal("runtime deleted ledger")
		}
		if err := db.Exec("UPDATE supply.history SET reason='tampered' WHERE facility_id=?", facility).Error; err == nil {
			t.Fatal("runtime rewrote history")
		}
		privateCommand := command(atomicBatch, loc, "1")
		privateCommand.Reason = "SYN_PRIVATE_INVENTORY_REASON_MARKER"
		_, err = reserve(privateCommand)
		must(err)
		for _, check := range []struct{ table, field string }{{"audit.events", "details"}, {"platform.outbox_events", "payload"}} {
			var leaked int64
			must(db.Table(check.table).Where("facility_id=? AND "+check.field+"::text LIKE ?", facility, "%SYN_PRIVATE_INVENTORY_REASON_MARKER%").Count(&leaked).Error)
			if leaked != 0 {
				t.Fatal("general audit/outbox leaked inventory reason")
			}
		}
		if reconciled := object(call("GET", "reconciliation?limit=100", nil, a), 200); reconciled["consistent"] != true {
			t.Fatal("final ledger/materialized balances disagree")
		}
	})
}
