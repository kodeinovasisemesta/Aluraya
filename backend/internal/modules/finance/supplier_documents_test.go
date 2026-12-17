package finance

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// This is an HTTP exercise with a real native ledger. Two receipts with a
// revised acquisition price become one invoice, settled in two instalments.
func TestSupplierDocumentsIntegration(t *testing.T) {
	const base = "finance/supplier-documents"
	const stock = "finance/inventory-valuations"
	const funds = "cash-bank-accounts"
	const reason = "Synthetic supplier approval"
	type obj = stockJSON
	f := newStockHTTP(t)
	id, call, approve := f.id, f.call, f.approve
	maker, reviewer, viewer := f.maker, f.reviewer, f.viewer
	poster := f.user(f.fac, "finance_poster", true)
	noMFA := f.user(f.fac, "finance_maker", false)
	foreignReviewer := f.user(id(), "finance_reviewer", true)
	_, keys := valuationMovements(t, f.fac, maker.uid, id, f.exec)

	assertFields := func(row, want obj) {
		t.Helper()
		for key, value := range want {
			if row[key] != value {
				t.Fatalf("%s: want %v, got %v in %+v", key, value, row[key], row)
			}
		}
	}
	list := func(path string, count int) []any {
		t.Helper()
		rows := call(viewer, path, nil, 200)["items"].([]any)
		if len(rows) != count {
			t.Fatalf("%s: want %d items, got %+v", path, count, rows)
		}
		return rows
	}
	summary := func(want obj) {
		t.Helper()
		// Listing a filtered page cannot alter facility totals.
		page := call(viewer, base+"?status=open&limit=1", nil, 200)
		assertFields(page["summary"].(obj), want)
	}
	stockSummary := func(value, posted, difference string, unposted int) {
		t.Helper()
		page := call(viewer, stock, nil, 200)
		assertFields(page["summary"].(obj), obj{"inventory_value": value, "posted_inventory_value": posted, "inventory_difference": difference, "unposted_corrections": float64(unposted)})
	}
	approve("gl-owner", obj{"mode": "native", "reason": reason, "evidence_ref": "SYN-OWNER"})
	// Record old receipts and new corrections together in the current open period.
	today := time.Now().In(time.FixedZone("WIB", 7*3600))
	date := today.Format(time.DateOnly)
	period := approve("periods", obj{"code": "AP_PERIOD", "name": "Synthetic AP period", "start_date": today.AddDate(0, 0, -1).Format(time.DateOnly), "end_date": date})["id"].(string)
	post := func(row obj, kind, amount, debit, credit string) {
		t.Helper()
		source := row["settlement_id"].(string)
		doc := call(viewer, "finance/settlements/"+source, nil, 200)["item"].(obj)
		assertFields(doc, obj{"kind": kind, "method": "internal", "party": "facility", "amount": amount, "invoice_id": nil, "payment_id": nil})
		if kind != "inventory_cost" {
			assertFields(doc, obj{"source_id": row["id"], "source_key": "supplier:" + kind + ":" + row["id"].(string)})
			assertFields(doc["mapping_snapshot"].(obj), obj{"reference": row["reference"]})
		}
		lines := doc["lines"].([]any)
		if len(lines) != 2 {
			t.Fatalf("unexpected source lines: %+v", lines)
		}
		assertFields(lines[0].(obj), obj{"account_code": debit, "dr": amount, "cr": "0.0000"})
		assertFields(lines[1].(obj), obj{"account_code": credit, "dr": "0.0000", "cr": amount})
		journal := approve("journals", obj{"source_kind": "settlement", "source_id": source, "period_id": period, "accounting_date": date, "reason": reason, "evidence_ref": "SYN-PAYABLE", "idempotency_key": id()})
		posted := call(poster, "finance/journals/"+journal["id"].(string)+"/post", obj{"version": journal["version"], "request_key": id()}, 200)
		if kind != "inventory_cost" {
			call(maker, "finance/reversal-proposals", obj{"entry_id": posted["entry_id"], "period_id": period, "accounting_date": date, "reason": reason, "evidence_ref": "SYN-REVERSE", "idempotency_key": id()}, 409)
		}
	}
	review := func() obj { return obj{"version": 1, "request_key": id(), "review_ref": reason} }
	decide := func(doc obj, action string) obj {
		t.Helper()
		req := review()
		path := base + "/" + doc["id"].(string) + "/" + action
		row := call(reviewer, path, req, 200)["item"].(obj)
		if action == "approve" {
			assertFields(row, obj{"status": "approved", "version": float64(2)})
			retry := call(reviewer, path, req, 200)
			if retry["replayed"] != true || retry["item"].(obj)["settlement_id"] != row["settlement_id"] {
				t.Fatal("approval replay created a new source")
			}
		} else {
			assertFields(row, obj{"status": "returned", "settlement_id": nil})
		}
		return row
	}
	valuation := func(i int, amount, offset string) obj {
		t.Helper()
		path := stock + "/" + keys[i]
		call(maker, path+"/submit", obj{"version": 0, "request_key": id(), "amount": amount, "inventory_account": "DRUG", "offset_account": offset, "evidence_ref": "SYN-RECEIPT"}, 200)
		return call(reviewer, path+"/approve", review(), 200)["item"].(obj)
	}
	correction := func(ref, old, total string) obj {
		return obj{"kind": "price_correction", "movement_ids": []string{keys[1]}, "request_key": id(), "reference": ref, "previous_amount": old, "amount": total, "evidence_ref": "SYN-REVISED"}
	}

	// Opening 2.5 units + receiving 3.5. Correct down then up before
	// the next issue. Both deltas post, without rewriting the original.
	post(valuation(0, "25", "OPEN"), "inventory_cost", "25.0000", "DRUG", "OPEN")
	post(valuation(1, "95", "GRNI"), "inventory_cost", "95.0000", "DRUG", "GRNI")
	stockSummary("120.0000", "120.0000", "0.0000", 0)
	call(reviewer, "finance/accounts/"+f.accounts["GRNI"]+"/retire", obj{"version": 3, "reason": reason}, 409)
	assertFields(list(base+"/receipts?q=TEST", 1)[0].(obj), obj{"movement_id": keys[1], "amount": "95.0000", "can_correct": true})
	for _, path := range []string{base, base + "/receipts", base + "/funds"} {
		if rows := call(f.foreign, path, nil, 200)["items"].([]any); len(rows) != 0 {
			t.Fatalf("cross-facility list %s", path)
		}
	}
	call(viewer, base+"?status=unknown", nil, 422)
	body := correction("CORR-1", "95", "55")
	call(noMFA, base, body, 403)
	call(viewer, base, body, 403)
	call(maker, base, correction("BAD", "95", "55.00001"), 422)
	first := call(f.admin, base, body, 200)["item"].(obj)
	assertFields(first, obj{"status": "submitted", "amount": "40.0000", "previous_amount": "95.0000", "corrected_amount": "55.0000", "mine": true})
	if call(f.admin, base, body, 200)["replayed"] != true {
		t.Fatal("expected request replay")
	}
	body["amount"] = "65"
	call(f.admin, base, body, 409)
	path := base + "/" + first["id"].(string) + "/approve"
	call(f.admin, path, review(), 403)
	call(foreignReviewer, path, review(), 404)
	// A valid reviewer ID alone must never be enough to approve a document.
	err := f.db.Exec(`UPDATE finance.supplier_documents SET status='approved',version=2,reviewed_by=?,
		review_ref='Unverified review', request_key=? WHERE facility_id=? AND id=?`, reviewer.uid, id(), f.fac, first["id"]).Error
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "42501" {
		t.Fatalf("expected verified session requirement: %v", err)
	}
	stale := review()
	stale["version"] = 2
	call(reviewer, path, stale, 409)
	call(maker, base, correction("CORR-2", "95", "60"), 409)
	call(maker, stock+"/"+keys[2]+"/submit", obj{"version": 0, "request_key": id(), "amount": "60", "inventory_account": "DRUG", "offset_account": "HPP", "evidence_ref": "SYN-DISPENSE"}, 409)

	first = decide(first, "approve")
	stockSummary("80.0000", "120.0000", "-40.0000", 1)
	post(first, "price_correction", "40.0000", "GRNI", "DRUG")
	stockSummary("80.0000", "80.0000", "0.0000", 0)
	call(maker, base, correction("STALE", "95", "65"), 409)
	second := decide(call(maker, base, correction("CORR-2", "55", "65"), 200)["item"].(obj), "approve")
	stockSummary("90.0000", "80.0000", "10.0000", 1)
	post(second, "price_correction", "10.0000", "DRUG", "GRNI")
	approved := list(stock+"?status=approved", 2)
	assertFields(approved[1].(obj), obj{"amount": "95.0000", "effective_amount": "65.0000", "value_after": "90.0000"})
	assertFields(list(stock+"?status=pending", 1)[0].(obj), obj{"movement_id": keys[2], "amount": "45.0000"})
	post(valuation(2, "45", "HPP"), "inventory_cost", "45.0000", "HPP", "DRUG")
	call(maker, base, correction("TOO-LATE", "65", "75"), 409)
	assertFields(list(base+"/receipts", 1)[0].(obj), obj{"amount": "65.0000", "can_correct": false})
	post(valuation(3, "30", "GRNI"), "inventory_cost", "30.0000", "DRUG", "GRNI")
	stockSummary("75.0000", "75.0000", "0.0000", 0)

	// Returned proposals release both the receipt reservation and supplier reference.
	ap := approve("accounts", obj{"code": "AP", "name": "Synthetic payables", "category": "liability", "normal_balance": "credit"})
	invoice := func() obj {
		return obj{"kind": "supplier_invoice", "movement_ids": []string{keys[1], keys[3]}, "reference": "INV/TEST-01", "supplier_code": "SYN-01", "supplier_name": "Synthetic supplier", "invoice_date": "2025-01-04", "due_date": "2025-01-05", "payable_account": "AP", "amount": "95", "request_key": id(), "evidence_ref": "SYN-INVOICE"}
	}
	wrong := invoice()
	wrong["amount"] = "125"
	call(maker, base, wrong, 409)
	wrong = invoice()
	wrong["due_date"] = "2025-01-03"
	call(maker, base, wrong, 422)
	wrong = invoice()
	wrong["movement_ids"] = []string{keys[1], keys[1]}
	call(maker, base, wrong, 422)
	pending := call(maker, base, invoice(), 200)["item"].(obj)
	assertFields(pending, obj{"debit_account": "GRNI", "credit_account": "AP", "outstanding": "0.0000"})
	list(base+"/receipts", 0)
	wrong = correction("ALREADY-RESERVED", "30", "35")
	wrong["movement_ids"] = []string{keys[3]}
	call(maker, base, wrong, 409)
	wrong = invoice()
	wrong["reference"] = "ANOTHER"
	call(maker, base, wrong, 409)
	decide(pending, "return")
	list(base+"/receipts", 2)
	pending = call(maker, base, invoice(), 200)["item"].(obj)
	bill := decide(pending, "approve")
	billID := bill["id"].(string)
	const agingPath = "finance/supplier-aging"
	const cashPath = "finance/cash-flow?period_id="
	aging := func(want obj) obj {
		t.Helper()
		row := call(viewer, agingPath+"?supplier_code=syn-01&limit=1", nil, 200)["item"].(obj)
		assertFields(row, want)
		return row
	}
	aging(obj{"outstanding": "95.0000", "invoice_count": float64(1), "overdue": "95.0000", "reserved": "0.0000"})
	call(viewer, agingPath+"?as_of=2025-02-30", nil, 422)
	call(viewer, agingPath+"?as_of=9998-12-31", nil, 422)
	call(viewer, agingPath+"?supplier_code=%25", nil, 422)
	call(viewer, cashPath+"bad", nil, 422)
	call(f.foreign, cashPath+period, nil, 404)
	outsider := f.user(f.fac, "clinician", true)
	call(outsider, cashPath+period, nil, 403)
	call(outsider, agingPath, nil, 403)
	for _, empty := range []obj{
		call(viewer, agingPath+"?as_of=2025-01-05", nil, 200)["item"].(obj),
		call(viewer, agingPath+"?supplier_code=other", nil, 200)["item"].(obj),
		call(f.foreign, agingPath, nil, 200)["item"].(obj),
	} {
		assertFields(empty, obj{"outstanding": "0.0000", "invoice_count": float64(0)})
	}
	if len(bill["receipts"].([]any)) != 2 {
		t.Fatal("missing invoice receipts")
	}
	list(base+"/receipts", 0)
	list(base+"?q=INV&status=returned", 1)
	summary(obj{"outstanding": "95.0000", "overdue": "95.0000", "posted_payable": "0.0000", "difference": "95.0000", "unposted_count": float64(1)})
	post(bill, "supplier_invoice", "95.0000", "GRNI", "AP")
	verifySupplierSourceGuards(t, f.db, f.fac, billID)
	foreignPage := call(f.foreign, base, nil, 200)
	assertFields(foreignPage["summary"].(obj), obj{"outstanding": "0.0000", "posted_payable": "0.0000", "overdue": "0.0000"})
	if len(foreignPage["items"].([]any)) != 0 {
		t.Fatal("supplier documents visible to another facility")
	}
	summary(obj{"posted_payable": "95.0000", "difference": "0.0000"})
	call(reviewer, "finance/accounts/"+ap["id"].(string)+"/retire", obj{"version": ap["version"], "reason": reason}, 409)

	// Master opening amounts are not native journals. Payments affect the
	// linked cash position only after their own native posting.
	makeFund := func(kind, code string) string {
		t.Helper()
		coa := approve("accounts", obj{"code": code, "name": "Synthetic " + code, "category": "asset", "normal_balance": "debit"})
		payload := obj{"kind": kind, "code": code, "name": "Source " + code, "coa_account_id": coa["id"], "opening_date": "2025-01-01", "opening_amount": "120", "opening_evidence": "SYN-OPENING", "request_key": id()}
		if kind == "bank" {
			payload["bank_name"] = "Synthetic bank"
			payload["account_last4"] = "7777"
		}
		key := approve(funds, payload)["id"].(string)
		approve(funds+"/"+key+"/cutoff", obj{"cutoff_at": "2025-01-01T00:00:00+07:00", "evidence_ref": "SYN-CUTOFF", "request_key": id()})
		return key
	}
	cash, bank := makeFund("cash", "CASH"), makeFund("bank", "BANK")
	lines := funds + "/" + bank + "/statement-lines"
	// Existing approved bank references can begin with punctuation.
	statement := approve(lines, obj{"reference": "._-OUT-01", "direction": "out", "booked_date": "2025-01-07", "binding_kind": "none", "amount": "60", "evidence_ref": "SYN-STATEMENT", "request_key": id()})
	list(base+"/funds", 2)
	assertFields(list(base+"/funds?q=OUT-01", 1)[0].(obj), obj{"amount": "60.0000", "cash_account_id": bank, "statement_id": statement["id"]})
	payment := func(account, ref, amount string) obj {
		payload := obj{"kind": "supplier_payment", "invoice_id": billID, "cash_account_id": account, "paid_at": "2025-01-07T09:00:00+07:00", "reference": ref, "amount": amount, "evidence_ref": "SYN-PAYMENT", "request_key": id()}
		if account == bank {
			payload["statement_id"] = statement["id"]
		}
		return payload
	}
	position := func(key, total, posted, balance string) {
		t.Helper()
		res := call(viewer, "finance/"+funds+"/"+key+"/coverage", nil, 200)
		assertFields(res["position"].(obj), obj{"approved_supplier_payments": total, "applied_supplier_payments": posted, "linked_balance": balance})
	}
	reconcile := func(status string, supplierStatus, settlementID any) {
		t.Helper()
		worklist := "finance/" + funds + "/" + bank + "/reconciliation-worklist"
		rec := call(viewer, worklist+"?status="+status, nil, 200)
		assertFields(rec["summary"].(obj), obj{status: float64(1), "total": float64(1), "source_inconsistent": float64(0)})
		row := rec["items"].([]any)[0].(obj)
		assertFields(row, obj{"statement_id": statement["id"], "status": status, "settlement_id": settlementID})
		if settlementID != nil {
			assertFields(row, obj{"source_valid": true})
		}
		detail := call(viewer, "finance/"+lines+"/"+statement["id"].(string), nil, 200)["item"].(obj)
		assertFields(detail, obj{"supplier_status": supplierStatus})
		assertFields(list("finance/"+lines, 1)[0].(obj), obj{"supplier_status": supplierStatus})
	}
	activity := func(account string, payment obj) {
		t.Helper()
		row := list("finance/"+funds+"/"+account+"/activity", 1)[0].(obj)
		assertFields(row, obj{"kind": "supplier_payment", "binding_id": payment["id"], "source_id": payment["id"], "payment_id": nil, "settlement_id": payment["settlement_id"], "journal_status": "posted", "cutoff_relation": "at_or_after"})
	}
	wrong = payment(bank, "._-OUT-01", "60")
	wrong["paid_at"] = "2025-01-07T18:00:00Z" // Jan 8 in Jakarta
	call(maker, base, wrong, 409)
	call(maker, base, payment(bank, "._-OUT-01", "50"), 409)
	call(maker, base, payment(bank, "OUT-01", "60"), 409)
	call(maker, base, payment(cash, "._-OUT-01", "60"), 422)
	call(maker, base, payment(cash, "TOO-MUCH", "95.0001"), 409)
	testConcurrentSupplierReservations(t, f, payment(cash, "CASH-A", "60"), payment(cash, "CASH-B", "60"))
	pending = list(base+"?status=submitted", 1)[0].(obj)
	assertFields(list(base+"?status=overdue", 1)[0].(obj), obj{"available": "35.0000", "outstanding": "95.0000"})
	aging(obj{"reserved": "60.0000", "outstanding": "95.0000"})
	decide(pending, "return")
	cashDoc := decide(call(maker, base, payment(cash, "CASH-35", "35"), 200)["item"].(obj), "approve")
	call(maker, base, payment(cash, "CASH-35", "10"), 409)
	position(cash, "35.0000", "0.0000", "120.0000")
	partial := aging(obj{"reserved": "0.0000", "outstanding": "60.0000"})
	assertFields(partial["invoices"].([]any)[0].(obj), obj{"id": billID, "paid": "35.0000", "bucket": "over_90"})
	assertFields(call(viewer, cashPath+period, nil, 200)["item"].(obj), obj{"document_count": float64(0)})
	summary(obj{"paid": "35.0000", "outstanding": "60.0000", "posted_payable": "95.0000", "difference": "-35.0000"})
	post(cashDoc, "supplier_payment", "35.0000", "AP", "CASH")
	position(cash, "35.0000", "35.0000", "85.0000")
	activity(cash, cashDoc)
	summary(obj{"posted_payable": "60.0000", "difference": "0.0000"})

	pending = call(maker, base, payment(bank, "._-OUT-01", "60"), 200)["item"].(obj)
	list(base+"/funds?q=OUT-01", 0)
	reconcile("supplier_submitted", "submitted", nil)
	call(maker, base, payment(bank, "._-OUT-01", "60"), 409)
	decide(pending, "return")
	reconcile("statement_unmatched_approved", nil, nil)
	list(base+"/funds?q=OUT-01", 1)
	pending = call(maker, base, payment(bank, "._-OUT-01", "60"), 200)["item"].(obj)
	bankDoc := decide(pending, "approve")
	reconcile("supplier_approved", "approved", bankDoc["settlement_id"])
	call(f.user(f.fac, "finance_reviewer", true), "finance/"+lines+"/"+statement["id"].(string)+"/void", obj{"version": statement["version"], "reason": reason}, 409)
	list(base+"?status=open", 0)
	list(base+"?status=overdue", 0)
	position(bank, "60.0000", "0.0000", "120.0000")
	summary(obj{"outstanding": "0.0000", "overdue": "0.0000", "paid": "95.0000", "posted_payable": "60.0000", "difference": "-60.0000"})
	post(bankDoc, "supplier_payment", "60.0000", "AP", "BANK")
	aging(obj{"invoice_count": float64(0), "outstanding": "0.0000"})
	flow := call(viewer, cashPath+period+"&limit=1", nil, 200)["item"].(obj)
	assertFields(flow, obj{"document_count": float64(2), "unclassified_count": float64(0), "transfer_count": float64(0)})
	assertFields(flow["totals"].(obj), obj{"opening": "0.0000", "inflow": "0.0000", "outflow": "95.0000", "net": "-95.0000", "closing": "-95.0000"})
	if len(flow["documents"].([]any)) != 1 {
		t.Fatal("cash flow page size")
	}
	assertFields(flow["breakdown"].([]any)[0].(obj), obj{"activity": "operating", "source_type": "supplier_payment", "outflow": "95.0000"})
	position(bank, "60.0000", "60.0000", "60.0000")
	activity(bank, bankDoc)
	summary(obj{"posted_payable": "0.0000", "difference": "0.0000", "submitted_count": float64(0), "unposted_count": float64(0)})
	stockSummary("75.0000", "75.0000", "0.0000", 0)
	list(base+"?status=unposted", 0)
	list(base+"?invoice_id="+billID+"&status=approved", 2)
	list(base+"?invoice_id="+id(), 0)
	call(viewer, base+"?invoice_id=invalid", nil, 422)
	for _, table := range []string{"revenue.billing_payments", "revenue.charges"} {
		var count int64
		f.must(f.db.Table(table).Where("facility_id=?", f.fac).Count(&count).Error)
		if count != 0 {
			t.Fatalf("unexpected patient billing entries in %s", table)
		}
	}
	trial := call(viewer, "finance/trial-balance?period_id="+period, nil, 200)["item"].(obj)
	assertFields(trial, obj{"balanced": true, "document_count": float64(9)})
	assertFields(trial["totals"].(obj), obj{"liabilities": "0.0000", "expense": "45.0000"})
	cleared := 0
	for _, raw := range trial["accounts"].([]any) {
		row := raw.(obj)
		if row["account_code"] == "AP" || row["account_code"] == "GRNI" {
			assertFields(row, obj{"closing_dr": "0.0000", "closing_cr": "0.0000"})
			cleared++
		}
	}
	if cleared != 2 {
		t.Fatal("both AP and GRNI should appear in trial balance")
	}
}

// Concurrent requests from two makers must not reserve more than the
// outstanding debt. Run the actual middleware and v1 route on each goroutine.
func testConcurrentSupplierReservations(t *testing.T, f stockHTTP, left, right stockJSON) {
	t.Helper()
	const path = "finance/supplier-documents"
	done := make(chan *httptest.ResponseRecorder, 2)
	start := make(chan struct{})
	actors := []stockActor{f.maker, f.user(f.fac, "finance_maker", true)}
	for index, body := range []stockJSON{left, right} {
		payload, err := json.Marshal(body)
		f.must(err)
		go func() {
			<-start
			done <- f.send(actors[index], path, payload)
		}()
	}
	close(start)
	one, two := <-done, <-done
	if one.Code != 200 {
		one, two = two, one
	}
	f.response(path, one, 200)
	f.response(path, two, 409)
}
