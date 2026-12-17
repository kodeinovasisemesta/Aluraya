package finance

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestFixedAssetInput(t *testing.T) {
	now := time.Date(2026, 12, 16, 17, 0, 0, 0, time.UTC)
	opening := assetSubmission{RequestKey: "12345678-9abc-4def-8020-123456789abc", Kind: "asset_opening", AccountingDate: "2026-12-17",
		Code: "DEMO_ASSET", Name: "Alat uji", Cost: "1200000", Residual: "120000", LifeMonths: 12, AssetAccount: "A", OpeningAccount: "O",
		ExpenseAccount: "E", AccumulatedAccount: "C", EvidenceRef: "SYN-ASSET-01"}
	if e := opening.normalize(now); e != nil || opening.Cost != "1200000.0000" {
		t.Fatalf("valid opening: %v", e)
	}
	for label, mutate := range map[string]func(*assetSubmission){
		"invalid date":      func(a *assetSubmission) { a.AccountingDate = "2026-02-29" },
		"future":            func(a *assetSubmission) { a.AccountingDate = "2026-12-18" },
		"negative residual": func(a *assetSubmission) { a.Residual = "-1" },
		"no basis":          func(a *assetSubmission) { a.Residual = a.Cost },
		"nonpositive life":  func(a *assetSubmission) { a.LifeMonths = 0 },
		"duplicate COA":     func(a *assetSubmission) { a.OpeningAccount = "a" },
		"overprecision":     func(a *assetSubmission) { a.Cost = "1000000.00001" },
		"zero installments": func(a *assetSubmission) { a.Cost = "120000.0001" },
		"mixed kinds":       func(a *assetSubmission) { a.Kind = "asset_depreciation"; a.Amount = "100"; a.AssetID = a.RequestKey },
	} {
		t.Run(label, func(t *testing.T) {
			bad := opening
			mutate(&bad)
			if bad.normalize(now) == nil {
				t.Error("accepted invalid parameters")
			}
		})
	}
}

func TestFixedAssetsIntegration(t *testing.T) {
	const base = "finance/fixed-assets"
	const reason = "Simulasi pencatatan aset sintetis"
	type obj = stockJSON
	f := newStockHTTP(t)
	id, call, approve := f.id, f.call, f.approve
	maker, reviewer, viewer := f.maker, f.reviewer, f.viewer
	poster := f.user(f.fac, "finance_poster", true)
	other := f.user(id(), "finance_reviewer", true)
	unverified := f.user(f.fac, "finance_maker", false)
	today := time.Now().In(time.FixedZone("WIB", 7*3600))
	start := time.Date(today.Year(), today.Month()-2, 1, 0, 0, 0, 0, today.Location())
	date := start.Format(time.DateOnly)
	approve("gl-owner", obj{"mode": "native", "reason": reason, "evidence_ref": "SYN-OWNER"})
	approve("accounts", obj{"code": "ACCUM", "name": "Akumulasi penyusutan", "category": "asset", "normal_balance": "credit"})
	body := obj{"request_key": id(), "kind": "asset_opening", "accounting_date": date, "code": "FA01", "name": "Alat uji", "cost": "1000", "residual": "90", "life_months": 3, "asset_account": "OTHER", "opening_account": "OPEN", "expense_account": "USE", "accumulated_account": "ACCUM", "evidence_ref": reason}
	review := func() obj { return obj{"version": 1, "request_key": id(), "review_ref": reason} }
	decide := func(doc obj, action string) obj {
		t.Helper()
		path := base + "/" + doc["id"].(string) + "/" + action
		req := review()
		result := call(reviewer, path, req, 200)["item"].(obj)
		replay := call(reviewer, path, req, 200)
		if replay["replayed"] != true || replay["item"].(obj)["settlement_id"] != result["settlement_id"] {
			t.Fatal("review replay mismatch")
		}
		return result
	}
	call(unverified, base, body, 403)
	call(viewer, base, body, 403)
	call(maker, base, body, 409)
	period := approve("periods", obj{"code": "ASSET_PERIOD", "name": "Synthetic asset period", "start_date": date, "end_date": today.Format(time.DateOnly)})["id"]
	body["accumulated_account"] = "DRUG"
	call(maker, base, body, 409)
	body["accumulated_account"] = "ACCUM"
	first := call(f.admin, base, body, 200)["item"].(obj)
	firstPath := base + "/" + first["id"].(string)
	call(f.admin, firstPath+"/approve", review(), 403)
	call(other, firstPath+"/approve", review(), 404)
	err := f.db.Exec(`UPDATE finance.fixed_asset_documents SET status='approved',version=2,reviewed_by=?,
        review_ref='Missing verified session', request_key=? WHERE facility_id=? AND id=?`, reviewer.uid, id(), f.fac, first["id"]).Error
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "42501" {
		t.Fatalf("expected verified session requirement: %v", err)
	}
	call(reviewer, firstPath+"/approve", obj{"version": 2, "request_key": id(), "review_ref": reason}, 409)
	call(maker, base, body, 409)
	if len(call(f.foreign, base, nil, 200)["items"].([]any)) != 0 {
		t.Fatal("foreign access")
	}
	decide(first, "return")
	opening := call(maker, base, body, 200)["item"].(obj)
	if call(maker, base, body, 200)["replayed"] != true {
		t.Fatal("opening not replayed")
	}
	body["name"] = "Changed name"
	call(maker, base, body, 409)
	row := decide(opening, "approve")
	post := func(doc obj) {
		t.Helper()
		source := doc["settlement_id"].(string)
		input := obj{"source_kind": "settlement", "source_id": source, "period_id": period, "accounting_date": doc["accounting_date"], "reason": reason, "evidence_ref": "SYN-FIXED", "idempotency_key": id()}
		journal := approve("journals", input)
		posted := call(poster, "finance/journals/"+journal["id"].(string)+"/post", obj{"version": journal["version"], "request_key": id()}, 200)
		call(maker, "finance/reversal-proposals", obj{"entry_id": posted["entry_id"], "period_id": period, "accounting_date": doc["accounting_date"], "reason": reason, "evidence_ref": "SYN-REVERSE", "idempotency_key": id()}, 409)
	}
	dep := obj{"kind": "asset_depreciation", "request_key": id(), "asset_id": opening["id"], "evidence_ref": reason, "amount": "303.3333", "accounting_date": date}
	call(maker, base, dep, 409)
	call(maker, "finance/journals", obj{"source_kind": "settlement", "source_id": row["settlement_id"], "period_id": period,
		"accounting_date": today.Format(time.DateOnly), "reason": reason, "evidence_ref": "SYN-FIXED", "idempotency_key": id()}, 409)
	post(row)
	call(reviewer, "finance/accounts/"+f.accounts["USE"]+"/retire", obj{"version": 3, "reason": reason}, 409)
	dep["amount"] = "303.3334"
	call(maker, base, dep, 409)
	for index, amount := range []string{"303.3333", "303.3333", "303.3334"} {
		due := call(viewer, base+"?filter=due&q=FA01", nil, 200)["items"].([]any)
		if len(due) != 1 || due[0].(obj)["next_amount"] != amount || due[0].(obj)["next_due"] != start.AddDate(0, index, 0).Format(time.DateOnly) {
			t.Fatalf("wrong installment: %v", due)
		}
		dep["amount"] = amount
		dep["accounting_date"] = due[0].(obj)["next_due"]
		dep["request_key"] = id()
		// Simultaneous retries must return the same installment, with one replay.
		responses := make(chan *httptest.ResponseRecorder, 2)
		payload, e := json.Marshal(dep)
		f.must(e)
		for i := 0; i < 2; i++ {
			go func() { responses <- f.send(maker, base, payload) }()
		}
		r1, r2 := f.response(base, <-responses, 200), f.response(base, <-responses, 200)
		current := r1["item"].(obj)
		if current["id"] != r2["item"].(obj)["id"] || r1["replayed"] == r2["replayed"] {
			t.Fatal("concurrent requests did not replay the same result")
		}
		dep["request_key"] = id()
		call(maker, base, dep, 409)
		approved := decide(current, "approve")
		if len(call(viewer, base+"?filter=due", nil, 200)["items"].([]any)) != 0 {
			t.Fatal("advanced before posting")
		}
		post(approved)
	}
	final := call(viewer, base+"?filter=register", nil, 200)
	summary := final["summary"].(obj)
	if summary["cost"] != "1000.0000" || summary["depreciated"] != "910.0000" || summary["book_value"] != "90.0000" || summary["due"] != float64(0) {
		t.Fatalf("incorrect final balances: %v", summary)
	}
	call(maker, base, dep, 409)
	trial := call(viewer, "finance/trial-balance?period_id="+period.(string), nil, 200)
	totals := trial["item"].(obj)["totals"].(obj)
	if flow := call(viewer, "finance/cash-flow?period_id="+period.(string), nil, 200)["item"].(obj); flow["document_count"] != float64(0) {
		t.Fatalf("non-cash asset transaction in cash flow: %v", flow)
	}
	if totals["assets"] != "90.0000" || totals["net_income"] != "-910.0000" {
		t.Fatalf("check contra asset in ledger: %v", totals)
	}
}

func TestFixedAssetPurchase(t *testing.T) {
	const base = "finance/fixed-assets"
	const reason = "Simulasi aset dari penerimaan PO"
	type obj = stockJSON
	f := newStockHTTP(t)
	id, call, approve := f.id, f.call, f.approve
	maker, reviewer, viewer := f.maker, f.reviewer, f.viewer
	poster := f.user(f.fac, "finance_poster", true)
	approve("gl-owner", obj{"mode": "native", "reason": reason, "evidence_ref": "SYN-OWNER"})
	approve("accounts", obj{"code": "ACCUM", "name": "Akumulasi penyusutan", "category": "asset", "normal_balance": "credit"})
	period := approve("periods", obj{"code": "ASSET_PO", "name": "Penerimaan aset", "start_date": "2024-01-01", "end_date": "2024-01-31"})["id"].(string)
	periodPath := "finance/periods/" + period
	book := func(pending float64) obj {
		t.Helper()
		b := call(viewer, periodPath+"/book-check", nil, 200)["item"].(obj)
		if b["summary"].(obj)["pending_purchase_receipts"] != pending {
			t.Fatalf("unexpected PO closing check: %v", b)
		}
		return obj{"reason": reason, "version": b["period"].(obj)["version"], "check_hash": b["check_hash"]}
	}
	// Use a synthetic, already-approved order so dates also test WIB and book closing.
	item, batch, warehouse, location := id(), id(), id(), id()
	vendor, po, line, receipt := id(), id(), id(), id()
	f.exec("INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','FAC','Synthetic facility',?)", f.fac, f.fac, maker.uid)
	f.exec("INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'warehouse',?,'WH','Synthetic warehouse',?)", warehouse, f.fac, f.fac, maker.uid)
	f.exec("INSERT INTO supply.locations VALUES(?,?,?,'STORE','Test location','{}',true,1,?,now(),now())", location, f.fac, warehouse, maker.uid)
	f.exec("INSERT INTO supply.items VALUES(?,?,'SYN','Test asset','consumable','pcs','pcs',1,true,false,'{}',true,1,?,now(),now())", item, f.fac, maker.uid)
	addSerial := func(batch, serial string) {
		t.Helper()
		f.exec("INSERT INTO supply.batches VALUES(?,?,?,?,?,NULL,'released',1,?,?,now(),now())", batch, f.fac, item, serial, serial, maker.uid, reviewer.uid)
	}
	addSerial(batch, "SN1")
	f.exec("INSERT INTO supply.suppliers VALUES(?,?,'VENDOR','Test vendor',?,?,now())", vendor, f.fac, reason, maker.uid)
	f.exec(`INSERT INTO supply.purchase_orders(id,facility_id,supplier_id,po_number,evidence_ref,created_by,created_at)
	       VALUES(?,?,?,'PO1',?,?,'2024-01-01T01:00Z')`, po, f.fac, vendor, reason, maker.uid)
	f.exec(`INSERT INTO supply.purchase_order_lines(id,facility_id,po_id,line_number,item_id,item_name,kind,quantity,unit_price)
	       VALUES(?,?,?,1,?,'Test asset','asset',2,100.1234)`, line, f.fac, po, item)
	f.exec("UPDATE supply.purchase_orders SET approved_by=?,approved_at='2024-01-01T01:30Z',approval_reason=? WHERE id=?", reviewer.uid, reason, po)
	receive := func(receipt, batch string) error {
		return f.db.Exec(`INSERT INTO supply.purchase_receipts(id,facility_id,line_id,batch_id,location_id,receipt_number,quantity,evidence_ref,occurred_at,created_by,created_at)
	       VALUES(?,?,?,?,?,'GR1',1,?,'2024-01-01T17:05Z',?,now())`, receipt, f.fac, line, batch, location, reason, maker.uid).Error
	}
	f.must(receive(receipt, batch))
	call(maker, periodPath+"/close-request", book(1), 409)
	query := base + "?filter=purchases&q=sn1&receipt_id=" + receipt
	if rows := call(f.foreign, query, nil, 200)["items"].([]any); len(rows) != 0 {
		t.Fatal("foreign receipt exposed")
	}
	call(viewer, base+"?receipt_id=bad", nil, 422)
	rows := call(viewer, query, nil, 200)["items"].([]any)
	if len(rows) != 1 || rows[0].(obj)["amount"] != "100.1234" || rows[0].(obj)["accounting_date"] != "2024-01-02" || rows[0].(obj)["po_number"] != "PO1" {
		t.Fatalf("wrong receipt details: %+v", rows)
	}
	purchase := func() obj {
		return obj{"request_key": id(), "kind": "asset_opening", "receipt_id": receipt, "accounting_date": "2024-01-02", "code": "PC01", "name": "Test asset",
			"cost": "100.1234", "residual": "10", "life_months": 1, "asset_account": "OTHER", "opening_account": "GRNI", "expense_account": "USE", "accumulated_account": "ACCUM", "evidence_ref": reason}
	}
	for field, value := range map[string]string{"receipt_id": id(), "accounting_date": "2024-01-01", "opening_account": "OPEN", "cost": "100.1235"} {
		input := purchase()
		input[field] = value
		call(maker, base, input, 409)
	}
	review := func() obj { return obj{"version": 1, "request_key": id(), "review_ref": reason} }
	first := call(f.admin, base, purchase(), 200)["item"].(obj)
	docPath := base + "/" + first["id"].(string)
	call(f.admin, docPath+"/approve", review(), 403)
	if len(call(viewer, query, nil, 200)["items"].([]any)) != 0 {
		t.Fatal("claimed receipt still available")
	}
	dup := purchase()
	dup["code"] = "PC02"
	call(maker, base, dup, 409)
	call(reviewer, docPath+"/return", review(), 200)
	if len(call(viewer, query, nil, 200)["items"].([]any)) != 1 {
		t.Fatal("returned proposal blocks receipt")
	}
	request := purchase()
	second := call(maker, base, request, 200)["item"].(obj)
	if call(maker, base, request, 200)["replayed"] != true {
		t.Fatal("purchase not replayed")
	}
	card := call(reviewer, base+"/"+second["id"].(string)+"/approve", review(), 200)["item"].(obj)
	if card["receipt_id"] != receipt || card["serial_number"] != "SN1" || card["po_number"] != "PO1" {
		t.Fatal("receipt missing from card")
	}
	book(0)
	call(maker, base, dup, 409)
	var n int64
	f.must(f.db.Table("finance.settlement_intents").Where(`facility_id=? AND source_id=? AND amount=100.1234
	   AND mapping_snapshot->>'receipt_id'=? AND lines->0->>'dimension'='fixed_asset'
	   AND lines->1->>'dimension'='purchase_clearing' AND lines->1->>'account_code'='GRNI'`, f.fac, card["id"], receipt).Count(&n).Error)
	if n != 1 {
		t.Fatal("acquisition must credit purchase clearing exactly once")
	}
	post := func(doc obj) {
		t.Helper()
		j := approve("journals", obj{"source_kind": "settlement", "source_id": doc["settlement_id"], "period_id": period, "accounting_date": doc["accounting_date"], "reason": reason, "evidence_ref": "SYN-ASSET", "idempotency_key": id()})
		call(poster, "finance/journals/"+j["id"].(string)+"/post", obj{"version": j["version"], "request_key": id()}, 200)
	}
	post(card)
	dep := obj{"kind": "asset_depreciation", "request_key": id(), "asset_id": card["id"], "evidence_ref": reason, "amount": "90.1234", "accounting_date": "2024-01-02", "receipt_id": receipt}
	call(maker, base, dep, 422)
	delete(dep, "receipt_id")
	submitted := call(maker, base, dep, 200)["item"].(obj)
	post(call(reviewer, base+"/"+submitted["id"].(string)+"/approve", review(), 200)["item"].(obj))
	register := call(viewer, base+"?filter=register&receipt_id="+receipt, nil, 200)["items"].([]any)
	if len(register) != 1 || register[0].(obj)["book_value"] != "10.0000" {
		t.Fatalf("bad final card: %v", register)
	}
	// The asset is fully depreciated but its vendor has not invoiced yet.
	call(reviewer, "finance/accounts/"+f.accounts["GRNI"]+"/retire", obj{"version": 3, "reason": reason}, 409)
	call(maker, periodPath+"/close-request", book(0), 200)
	call(reviewer, periodPath+"/close-approve", book(0), 200)
	another := id()
	addSerial(another, "SN2")
	var pg *pgconn.PgError
	if err := receive(id(), another); !errors.As(err, &pg) || pg.ConstraintName != "purchase_receipt_period" {
		t.Fatalf("backdated receipt reached closed period: %v", err)
	}
}
