package finance

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"aluraya/backend/internal/modules/frontdesk"
	"aluraya/backend/internal/modules/identity"
	masterapi "aluraya/backend/internal/modules/master/api"
	"aluraya/backend/internal/modules/people"
	"aluraya/backend/internal/modules/supply"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type stockActor struct{ uid, token, csrf string }
type stockJSON = map[string]any

type stockHTTP struct {
	db                                      *gorm.DB
	must                                    func(error)
	id                                      func() string
	exec                                    func(string, ...any)
	send                                    func(stockActor, string, []byte) *httptest.ResponseRecorder
	response                                func(string, *httptest.ResponseRecorder, int) stockJSON
	call                                    func(stockActor, string, stockJSON, int) stockJSON
	user                                    func(string, string, bool) stockActor
	fac                                     string
	maker, reviewer, viewer, admin, foreign stockActor
	approve                                 func(string, stockJSON) stockJSON
	accounts                                map[string]string
}

// The valuation and supplier tests each own a separate facility, real MFA
// sessions and runtime database grants. Only physical stock history is seeded.
func newStockHTTP(t *testing.T) stockHTTP {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires disposable migrated _test TEST_DATABASE_URL")
	}
	if u, e := url.Parse(dsn); e != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("requires disposable _test database")
	}
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal("open test database")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	pool, e := db.DB()
	must(e)
	t.Cleanup(func() { _ = pool.Close() })
	id := func() string { v, err := audit.NewID(); must(err); return v }
	exec := func(sql string, args ...any) { t.Helper(); must(db.Exec(sql, args...).Error) }
	const origin = "https://example.test"
	access, e := identity.New(db, identity.Config{Environment: "test", SessionTTL: time.Hour, TrustedOrigins: []string{origin}, EncryptionKey: make([]byte, 32), RequireAdminMFA: true})
	must(e)
	router := httpserver.New(httpserver.Options{Logger: slog.New(slog.DiscardHandler)})
	access.RegisterRoutes(router.Mux)
	people.New(db, nil, nil).RegisterRoutes(router.Mux, access)
	service := New(db)
	service.RegisterRoutes(router.Mux, access)
	frontdesk.New(db, frontdesk.Ports{}).RegisterRoutes(router.Mux, access)
	service.RegisterSettlementRoutes(router.Mux, access)
	supply.New(db, supply.Ports{ResolveWarehouse: masterapi.LookupSupplyWarehouse}).RegisterRoutes(router.Mux, access)
	type object = stockJSON
	send := func(actor stockActor, path string, data []byte) *httptest.ResponseRecorder {
		method := http.MethodPost
		if data == nil {
			method = http.MethodGet
		}
		req := httptest.NewRequest(method, "/api/v1/"+path, bytes.NewReader(data))
		req.AddCookie(&http.Cookie{Name: "aluraya_session", Value: actor.token})
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", actor.csrf)
		w := httptest.NewRecorder()
		router.Handler.ServeHTTP(w, req)
		return w
	}
	response := func(path string, w *httptest.ResponseRecorder, want int) object {
		t.Helper()
		if w.Code != want {
			t.Fatalf("%s: want %d, got %d %s", path, want, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "private-stock-") {
			t.Fatal("private stock reference leaked")
		}
		var out object
		must(json.Unmarshal(w.Body.Bytes(), &out))
		return out
	}
	call := func(actor stockActor, path string, body object, want int) object {
		t.Helper()
		var data []byte
		if body != nil {
			raw, err := json.Marshal(body)
			must(err)
			data = raw
		}
		return response(path, send(actor, path, data), want)
	}
	user := func(facility, role string, mfa bool) stockActor {
		actor := stockActor{uid: id()}
		token := sha256.Sum256([]byte(id()))
		actor.token = base64.RawURLEncoding.EncodeToString(token[:])
		exec("INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active,mfa_secret) VALUES(?,?,'Synthetic Finance','unused',?,?,?,true,'synthetic')", actor.uid, actor.uid+"@example.test", role, facility, id())
		exec("INSERT INTO iam.sessions(token_hash,user_id,mfa_authenticated,expires_at,created_at) VALUES(?,?,?,now()+interval '1 hour',now())", fmt.Sprintf("%x", sha256.Sum256([]byte(actor.token))), actor.uid, mfa)
		actor.csrf = call(actor, "auth/me", nil, 200)["csrf_token"].(string)
		return actor
	}
	fac := id()
	maker, reviewer, viewer := user(fac, "finance_maker", true), user(fac, "finance_reviewer", true), user(fac, "finance_viewer", true)
	admin, foreign := user(fac, "admin", true), user(id(), "finance_maker", true)

	approve := func(path string, body object) object {
		t.Helper()
		path = "finance/" + path
		doc := call(maker, path, body, 201)["item"].(object)
		if path != "finance/gl-owner" && !strings.HasSuffix(path, "/cutoff") {
			path += "/" + doc["id"].(string)
		}
		next := call(maker, path+"/submit", object{"version": doc["version"]}, 200)["item"].(object)
		return call(reviewer, path+"/approve", object{"version": next["version"]}, 200)["item"].(object)
	}
	accounts := map[string]string{}
	for _, a := range []struct{ code, category, side string }{
		{"DRUG", "asset", "debit"}, {"OTHER", "asset", "debit"}, {"OPEN", "equity", "credit"}, {"GRNI", "liability", "credit"},
		{"HPP", "expense", "debit"}, {"USE", "expense", "debit"}, {"LOSS", "expense", "debit"}, {"VAR", "expense", "debit"},
	} {
		accounts[a.code] = approve("accounts", object{"code": a.code, "name": "Synthetic " + a.code, "category": a.category, "normal_balance": a.side})["id"].(string)
	}

	return stockHTTP{db: db, must: must, id: id, exec: exec, send: send, response: response, call: call,
		user: user, fac: fac, maker: maker, reviewer: reviewer, viewer: viewer, admin: admin, foreign: foreign,
		approve: approve, accounts: accounts}
}

func TestInventoryValuationIntegration(t *testing.T) {
	type object = stockJSON
	const base = "finance/inventory-valuations"
	f := newStockHTTP(t)
	db, must, id, exec, fac := f.db, f.must, f.id, f.exec, f.fac
	user, call, send, response, approve := f.user, f.call, f.send, f.response, f.approve
	maker, reviewer, viewer, admin, foreign := f.maker, f.reviewer, f.viewer, f.admin, f.foreign
	accounts := f.accounts
	flow, keys := valuationMovements(t, f)
	submit := func(i int, version int) object {
		m := flow[i]
		return object{"version": version, "request_key": id(), "amount": m.cost, "inventory_account": "DRUG", "offset_account": m.offset, "evidence_ref": "ACQ/2025/001"}
	}
	review := func(version int) object {
		return object{"version": version, "request_key": id(), "review_ref": "CHK/2025/001"}
	}
	path := func(i int, action string) string { return base + "/" + keys[i] + "/" + action }
	count := func(table string, want int) {
		t.Helper()
		var n int64
		must(db.Table(table).Where("facility_id=?", fac).Count(&n).Error)
		if n != int64(want) {
			t.Fatalf("%s: want %d, got %d", table, want, n)
		}
	}
	// The first unvalued movement gates all later costs in the same batch.
	page := call(viewer, base+"?q=TEST&limit=1", nil, 200)
	if page["has_more"] != true || page["summary"].(object)["unvalued_count"] != float64(len(flow)) {
		t.Fatalf("expected all nonzero, non-transfer movements: %+v", page)
	}
	if rows := call(foreign, base, nil, 200)["items"].([]any); len(rows) != 0 {
		t.Fatal("cross-facility read")
	}
	call(viewer, base+"?status=invalid", nil, 422)
	call(foreign, path(0, "submit"), submit(0, 0), 404)
	call(viewer, path(0, "submit"), submit(0, 0), 403)
	call(user(fac, "finance_maker", false), path(0, "submit"), submit(0, 0), 403)
	call(maker, path(1, "submit"), submit(1, 0), 409)
	wrong := submit(0, 0)
	wrong["amount"] = "12.34567"
	call(maker, path(0, "submit"), wrong, 422)
	wrong = submit(0, 0)
	wrong["offset_account"] = "HPP"
	call(maker, path(0, "submit"), wrong, 409)
	// Even a user with both permissions must obtain independent review.
	initial := submit(0, 0)
	call(admin, path(0, "submit"), initial, 200)
	if call(admin, path(0, "submit"), initial, 200)["replayed"] != true {
		t.Fatal("expected submission replay")
	}
	initial["amount"] = "31.0000"
	call(admin, path(0, "submit"), initial, 409)
	call(admin, path(0, "approve"), review(1), 403)
	var pg *pgconn.PgError
	err := db.Exec(`UPDATE finance.inventory_valuations SET status='approved',version=2,reviewed_by=?,review_ref='No session proof',request_key=? WHERE facility_id=? AND movement_id=?`, reviewer.uid, id(), fac, keys[0]).Error
	if !errors.As(err, &pg) || pg.Code != "42501" {
		t.Fatalf("approval must require a verified session: %v", err)
	}
	override := review(1)
	override["amount"] = "99.00"
	call(reviewer, path(0, "approve"), override, 422)
	call(maker, path(0, "approve"), review(1), 403)
	call(reviewer, path(0, "approve"), review(2), 409)
	call(reviewer, path(0, "return"), review(1), 200)
	call(reviewer, path(0, "approve"), review(1), 409)
	count("finance.settlement_intents", 0)

	var sources []string
	for i, m := range flow {
		pending := call(viewer, base+"?status=pending", nil, 200)["items"].([]any)
		version := 0
		if i == 0 {
			version = 2 // returned for correction
		} else {
			if len(pending) != 1 || pending[0].(object)["movement_id"] != keys[i] {
				t.Fatalf("wrong pending row #%d: %+v", i, pending)
			}
			row := pending[0].(object)
			if row["inventory_locked"] != true || row["inventory_account"] != "DRUG" {
				t.Fatalf("inventory account changed: %+v", row)
			}
			if (strings.HasPrefix(m.delta, "-") || m.kind == "return") && row["amount"] != m.cost {
				t.Fatalf("wrong projected amount for #%d: %+v", i, row)
			}
		}
		if i == 1 {
			changed := submit(i, 0)
			changed["inventory_account"] = "OTHER"
			call(maker, path(i, "submit"), changed, 409)
		}
		if i == 2 || i == 4 {
			changed := submit(i, 0)
			changed["amount"] = "9.0000"
			call(maker, path(i, "submit"), changed, 409)
		}
		if m.kind == "return" {
			changed := submit(i, 0)
			changed["offset_account"] = "USE"
			call(maker, path(i, "submit"), changed, 409)
		}
		proposal := call(maker, path(i, "submit"), submit(i, version), 200)["item"].(object)
		if proposal["status"] != "submitted" || proposal["version"] != float64(version+1) || proposal["amount"] != m.cost {
			t.Fatal(proposal)
		}
		count("finance.settlement_intents", i)
		decision := review(version + 1)
		url := path(i, "approve")
		var result object
		if i == 2 {
			// A duplicate confirmation in flight must not duplicate the HPP source.
			raw, err := json.Marshal(decision)
			must(err)
			done := make(chan *httptest.ResponseRecorder, 2)
			for range 2 {
				go func() { done <- send(reviewer, url, raw) }()
			}
			result = response(url, <-done, 200)
			retry := response(url, <-done, 200)
			if result["replayed"] == retry["replayed"] || result["item"].(object)["settlement_id"] != retry["item"].(object)["settlement_id"] {
				t.Fatal("concurrent confirmation did not replay")
			}
			call(reviewer, url, review(version+1), 409)
		} else {
			result = call(reviewer, url, decision, 200)
		}
		v := result["item"].(object)
		if v["status"] != "approved" || v["amount"] != m.cost || v["value_after"] != m.value || v["quantity_after"] != m.quantity || v["offset_dimension"] != m.dimension {
			t.Fatalf("unexpected valuation #%d: %+v", i, v)
		}
		var source SettlementIntent
		must(db.Where("facility_id=? AND source_id=? AND kind='inventory_cost'", fac, keys[i]).Take(&source).Error)
		if source.ID != v["settlement_id"] || source.Method != "internal" || source.Party != "facility" || source.Amount != m.cost || source.InvoiceID != nil || source.PaymentID != nil || source.PatientID != "" {
			t.Fatalf("incorrect source for movement #%d", i)
		}
		detail := call(viewer, "finance/settlements/"+source.ID, nil, 200)["item"].(object)
		if detail["source_id"] != keys[i] || detail["kind"] != "inventory_cost" || detail["amount"] != m.cost {
			t.Fatalf("incorrect journal link for movement #%d", i)
		}
		if i == 0 {
			call(foreign, "finance/settlements/"+source.ID, nil, 404)
		}
		var lines []Line
		must(json.Unmarshal(source.Lines, &lines))
		dr, cr := "DRUG", m.offset
		if strings.HasPrefix(m.delta, "-") {
			dr, cr = cr, dr
		}
		if len(lines) != 2 || lines[0].AccountCode != dr || lines[0].DR != m.cost || lines[1].AccountCode != cr || lines[1].CR != m.cost {
			t.Fatalf("incorrect journal for #%d: %+v", i, lines)
		}
		sources = append(sources, source.ID)
	}
	call(foreign, path(0, "history"), nil, 404)
	history := call(viewer, path(0, "history"), nil, 200)["items"].([]any)
	if len(history) != 4 {
		t.Fatalf("unexpected opening history: %+v", history)
	}
	for i, status := range []string{"approved", "submitted", "returned", "submitted"} {
		row := history[i].(object)
		if row["status"] != status || row["version"] != float64(4-i) || row["inventory_account"] != "DRUG" || row["offset_account"] != "OPEN" {
			t.Fatalf("unexpected history row: %+v", row)
		}
	}
	verifyInventorySourceGuards(t, db, fac, keys[0])
	count("finance.inventory_valuation_history", 2*len(flow)+2)
	count("finance.settlement_intents", len(flow))
	count("finance.journals", 0)
	count("revenue.charges", 0)
	count("revenue.billing_payments", 0)
	if db.Exec("UPDATE finance.inventory_valuations SET amount=1 WHERE facility_id=? AND movement_id=?", fac, keys[0]).Error == nil {
		t.Fatal("approved cost mutated")
	}
	all := call(viewer, base+"?status=approved&limit=1", nil, 200)
	totals := all["summary"].(object)
	if totals["inventory_value"] != "85.7143" || totals["net_cogs"] != "14.2857" || totals["unit_expense"] != "21.6667" || totals["batch_count"] != float64(1) || totals["unvalued_count"] != float64(0) {
		t.Fatal(totals)
	}
	checkPosting := func(count int, posted, difference string) {
		t.Helper()
		page := call(viewer, base+"?status=unposted&limit=50", nil, 200)
		summary := page["summary"].(object)
		if summary["unposted_count"] != float64(count) || summary["posted_inventory_value"] != posted || summary["inventory_difference"] != difference {
			t.Fatalf("posted inventory mismatch: %+v", summary)
		}
		rows := page["items"].([]any)
		if len(rows) != count {
			t.Fatalf("expected %d unposted costs, got %d", count, len(rows))
		}
		for _, raw := range rows {
			row := raw.(object)
			if row["status"] != "approved" || row["journal_status"] == "posted" || row["amount"] == "0.0000" || row["settlement_id"] == nil {
				t.Fatalf("invalid unposted movement: %+v", row)
			}
		}
	}
	checkPosting(len(flow), "0.0000", "85.7143")
	// Post the same approved sources through the real native ledger. The asset
	// balance must equal the valuation including returns, loss and adjustments.
	poster := user(fac, "finance_poster", true)
	const reason = "Synthetic valuation approval"
	approve("gl-owner", object{"mode": "native", "reason": reason, "evidence_ref": "SYN-OWNER"})
	period := approve("periods", object{"code": "SYN_PERIOD", "name": "Synthetic period", "start_date": "2025-01-01", "end_date": "2025-01-31"})["id"].(string)
	for i, source := range sources {
		journal := approve("journals", object{"source_kind": "settlement", "source_id": source, "period_id": period, "accounting_date": "2025-01-03", "reason": reason, "evidence_ref": "SYN-VALUE", "idempotency_key": id()})
		if i == 0 {
			page := call(viewer, base+"?status=unposted&limit=1", nil, 200)
			if row := page["items"].([]any)[0].(object); row["journal_status"] != "approved" || row["movement_id"] != keys[0] {
				t.Fatalf("expected first source awaiting posting: %+v", row)
			}
		}
		posted := call(poster, "finance/journals/"+journal["id"].(string)+"/post", object{"version": journal["version"], "request_key": id()}, 200)
		if i == 0 {
			checkPosting(len(flow)-1, "25.0000", "60.7143")
		}
		if i == 2 {
			call(maker, "finance/reversal-proposals", object{"entry_id": posted["entry_id"], "period_id": period, "accounting_date": "2025-01-04", "reason": reason, "evidence_ref": "SYN-CORRECTION", "idempotency_key": id()}, 409)
		}
	}
	checkPosting(0, "85.7143", "0.0000")
	for _, raw := range call(viewer, base+"?status=approved", nil, 200)["items"].([]any) {
		if raw.(object)["journal_status"] != "posted" {
			t.Fatalf("expected posted status: %+v", raw)
		}
	}
	for _, code := range []string{"DRUG", "HPP", "USE"} {
		call(reviewer, "finance/accounts/"+accounts[code]+"/retire", object{"version": 3, "reason": reason}, 409)
	}
	trial := call(viewer, "finance/trial-balance?period_id="+period, nil, 200)["item"].(object)
	if trial["balanced"] != true || trial["document_count"] != float64(len(flow)) || trial["totals"].(object)["assets"] != totals["inventory_value"] {
		t.Fatal(trial)
	}
	for code, dim := range map[string]string{"HPP": "net_cogs", "USE": "unit_expense"} {
		matched := false
		for _, raw := range trial["accounts"].([]any) {
			row := raw.(object)
			if row["account_code"] == code && row["closing_dr"] == totals[dim] {
				matched = true
			}
		}
		if !matched {
			t.Fatalf("missing movement expense %s in trial balance", code)
		}
	}
	// Empty the pool, receive a cost smaller than the precision per unit, then
	// deplete it again. A rounded zero must preserve the movement but skip the
	// journal, and the last issue must consume the full remaining value.
	const dispensing = "pharmacy.dispensing"
	add := func(kind, domain, delta string, issue any) string {
		key := id()
		exec(`INSERT INTO supply.movements (id,facility_id,item_id,batch_id,location_id,group_id,source_domain,kind,delta,issue_movement_id,
  source_key,source_revision,leg,evidence_ref,reason,occurred_at,created_by,created_at)
  SELECT ?,facility_id,item_id,batch_id,location_id,?,?,?,?::numeric,?::uuid,?,1,'single',evidence_ref,reason,
   '2025-01-04T00:00:00Z',created_by,clock_timestamp() FROM supply.movements WHERE id=?`, key, id(), domain, kind, delta, issue, id(), keys[0])
		return key
	}
	var lastIssue string
	for _, m := range []valuedMovement{
		{dispensing, "issue", "-6", "HPP", "cogs", "85.7143", "0.0000", "0.0000"},
		{"supply.receipt", "receipt", "3", "GRNI", "purchase_clearing", "0.0001", "3.0000", "0.0001"},
		{dispensing, "issue", "-1", "HPP", "cogs", "0.0000", "2.0000", "0.0001"},
		{dispensing, "issue", "-2", "HPP", "cogs", "0.0001", "0.0000", "0.0000"},
	} {
		lastIssue = add(m.kind, m.domain, m.delta, nil)
		payload := object{"version": 0, "request_key": id(), "amount": m.cost, "inventory_account": "DRUG", "offset_account": m.offset, "evidence_ref": "ACQ/2025/099"}
		call(maker, base+"/"+lastIssue+"/submit", payload, 200)
		row := call(reviewer, base+"/"+lastIssue+"/approve", review(1), 200)["item"].(object)
		if row["amount"] != m.cost || row["value_after"] != m.value || row["quantity_after"] != m.quantity || (row["settlement_id"] == nil) != (m.cost == "0.0000") {
			t.Fatalf("rounding remainder mismatch: %+v", row)
		}
	}
	over := add("return", dispensing, "2.0001", lastIssue)
	blocked := call(viewer, base+"?status=blocked", nil, 200)["items"].([]any)
	if len(blocked) != 1 || blocked[0].(object)["movement_id"] != over {
		t.Fatalf("expected blocked excess return, got %+v", blocked)
	}
	call(maker, base+"/"+over+"/submit", submit(2, 0), 409)
	count("finance.settlement_intents", len(flow)+3)
	checkPosting(3, "85.7143", "-85.7143")
}

type valuedMovement struct {
	domain, kind, delta, offset, dimension, cost, quantity, value string
}

func valuationMovements(t *testing.T, f stockHTTP) ([]valuedMovement, []string) {
	fac, maker, id, exec := f.fac, f.maker.uid, f.id, f.exec
	t.Helper()
	item, batch, warehouse, store, unit := id(), id(), id(), id(), id()
	exec("INSERT INTO supply.items VALUES(?,?,'TEST','Test drug','drug','ml','ml',1,false,false,'{}',true,1,?,now(),now())", item, fac, maker)
	exec("INSERT INTO supply.batches VALUES(?,?,?,'SYN','',NULL,'released',1,?,?,now(),now())", batch, fac, item, maker, maker)
	exec("INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','FAC','Synthetic facility',?)", fac, fac, maker)
	exec("INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'warehouse',?,'WH','Synthetic warehouse',?)", warehouse, fac, fac, maker)
	for code, location := range map[string]string{"STORE": store, "UNIT": unit} {
		exec("INSERT INTO supply.locations VALUES(?,?,?,?,'Test location','{}',true,1,?,now(),now())", location, fac, warehouse, code, maker)
	}
	// The first issue rounds 50.00015 up to 50.0002. Receiving cheaper
	// stock before three partial returns must not revalue the original issue.
	const dispensing = "pharmacy.dispensing"
	flow := []valuedMovement{
		{"supply.receipt", "opening", "2.5", "OPEN", "inventory_opening", "25.0000", "2.5000", "25.0000"},
		{"supply.receipt", "receipt", "3.5", "GRNI", "purchase_clearing", "75.0003", "6.0000", "100.0003"},
		{dispensing, "issue", "-3", "HPP", "cogs", "50.0002", "3.0000", "50.0001"},
		{"supply.receipt", "receipt", "3", "GRNI", "purchase_clearing", "30.0000", "6.0000", "80.0001"},
		{dispensing, "return", "1", "HPP", "cogs", "16.6667", "7.0000", "96.6668"},
		{dispensing, "return", "1", "HPP", "cogs", "16.6668", "8.0000", "113.3336"},
		{dispensing, "return", "1", "HPP", "cogs", "16.6667", "9.0000", "130.0003"},
		{"care.consumption", "issue", "-1.5", "USE", "unit_expense", "21.6667", "7.5000", "108.3336"},
		{"pharmacy.disposal", "destruction", "-0.5", "LOSS", "stock_loss", "7.2222", "7.0000", "101.1114"},
		{"supply.count", "adjustment", "-0.5", "VAR", "stock_variance", "7.2222", "6.5000", "93.8892"},
		{"supply.count", "adjustment", "0.5", "VAR", "stock_variance", "6.1108", "7.0000", "100.0000"},
		{dispensing, "issue", "-1", "HPP", "cogs", "14.2857", "6.0000", "85.7143"},
	}
	keys := make([]string, len(flow))
	for i := range keys {
		keys[i] = id()
	}
	add := func(key, location, group, domain, kind, delta string, source any) {
		t.Helper()
		exec(`INSERT INTO supply.movements (id,facility_id,item_id,batch_id,location_id,group_id,source_domain,kind,delta,issue_movement_id,
  source_key,source_revision,leg,evidence_ref,reason,occurred_at,cutoff_at,created_by,created_at)
  VALUES (?,?,?,?,?,?,?,?,?,?,?,1,'single','private-stock-reference','private-stock-note',
   CASE WHEN ?='opening' THEN '2025-01-02T00:00:00Z'::timestamptz ELSE '2025-01-03T00:00:00Z'::timestamptz END,CASE WHEN ?='opening' THEN '2025-01-02T01:00:00Z'::timestamptz END,?,clock_timestamp())`,
			key, fac, item, batch, location, group, domain, kind, delta, source, "private-stock-"+id(), kind, kind, maker)
	}
	for i, m := range flow {
		if i == 2 {
			// Exercise real custody changes. Only the six units in the two
			// prior acquisition rows exist at the time of this hand-off.
			exec("INSERT INTO supply.balances VALUES(?,?,?,?,?,6,0,1,now())", id(), fac, item, batch, store)
			worker := f.user(fac, "supply_maker", true)
			inspector := f.user(fac, "supply_reviewer", true)
			req := f.call(worker, "supply/transfers", stockJSON{"idempotency_key": id(), "source_key": id(), "from_location_id": store, "to_location_id": unit, "batch_id": batch, "base_quantity": "2", "evidence_ref": "SYN-TRANSFER", "reason": "Synthetic transfer"}, 201)["item"].(stockJSON)
			path := "supply/transfers/" + req["id"].(string) + "/"
			action := func(v int) stockJSON {
				return stockJSON{"idempotency_key": id(), "version": v, "evidence_ref": "SYN-TRANSFER", "reason": "Synthetic transfer"}
			}
			f.call(inspector, path+"dispatch", action(1), 201)
			f.call(worker, path+"receive", action(2), 201)
			add(id(), store, id(), "supply.count", "adjustment", "0", nil)
		}
		location := store
		if m.domain == "care.consumption" || m.kind == "destruction" {
			location = unit
		}
		var source any
		if m.kind == "return" {
			source = keys[2]
		}
		add(keys[i], location, id(), m.domain, m.kind, m.delta, source)
	}
	return flow, keys
}
