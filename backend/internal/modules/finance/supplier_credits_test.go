package finance

import (
	"testing"
	"time"
)

// Full HTTP path with a competing quote, physical return, credit, and payment
// of just the net invoice. No direct edits to PO, stock, AP or ledger records.
func TestPurchaseCreditToLedger(t *testing.T) {
	type obj = stockJSON
	const ev = "Bukti sintetis pengadaan"
	const ap = "finance/supplier-documents"
	const rt = "supply/purchase-returns"
	const val = "finance/inventory-valuations"
	f := newStockHTTP(t)
	call, id := f.call, f.id
	buyer, checker := f.user(f.fac, "supply_maker", true), f.user(f.fac, "supply_reviewer", true)
	poster := f.user(f.fac, "finance_poster", true)
	now := time.Now().In(time.FixedZone("WIB", 7*3600))
	date := now.Format(time.DateOnly)
	check := func(row, want obj) {
		t.Helper()
		for k, v := range want {
			if row[k] != v {
				t.Fatalf("%s expected %v, got %v in %v", k, v, row[k], row)
			}
		}
	}
	first := func(path string) obj {
		t.Helper()
		rows := call(f.viewer, path, nil, 200)["items"].([]any)
		if len(rows) != 1 {
			t.Fatalf("%s expected one row, got %v", path, rows)
		}
		return rows[0].(obj)
	}
	supply := func(actor stockActor, path string, body obj) obj {
		t.Helper()
		body["idempotency_key"] = id()
		return call(actor, "supply/"+path, body, 201)["item"].(obj)
	}
	f.approve("gl-owner", obj{"mode": "native", "reason": ev, "evidence_ref": "TEST-GL"})
	period := f.approve("periods", obj{"code": "RETURN", "name": "Periode retur", "start_date": now.AddDate(0, 0, -1).Format(time.DateOnly), "end_date": date})["id"].(string)
	for _, a := range [][3]string{{"AP", "liability", "credit"}, {"BANK", "asset", "debit"}} {
		f.accounts[a[0]] = f.approve("accounts", obj{"code": a[0], "name": "Uji " + a[0], "category": a[1], "normal_balance": a[2]})["id"].(string)
	}
	warehouse, location, item, batch := id(), id(), id(), id()
	f.exec("INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','FAC','Synthetic facility',?)", f.fac, f.fac, buyer.uid)
	f.exec("INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'warehouse',?,'WH','Synthetic warehouse',?)", warehouse, f.fac, f.fac, buyer.uid)
	f.exec("INSERT INTO supply.locations VALUES(?,?,?,'STORE','Test location','{}',true,1,?,now(),now())", location, f.fac, warehouse, buyer.uid)
	f.exec("INSERT INTO supply.items VALUES(?,?,'STOK','Barang uji','consumable','pcs','pcs',1,false,false,'{}',true,1,?,now(),now())", item, f.fac, buyer.uid)
	f.exec("INSERT INTO supply.batches VALUES(?,?,?,'B01','',NULL,'released',1,?,?,now(),now())", batch, f.fac, item, buyer.uid, checker.uid)
	budget := supply(checker, "budgets", obj{"center_code": "CC-01", "center_name": "Gudang utama", "year": now.Year(), "ceiling": "100", "evidence_ref": ev})
	// Replenishment creates a regular budgeted request. Neither a replay nor
	// converting to a PO may duplicate the quantity in the destination forecast.
	rule := supply(checker, "reorder-rules", obj{"item_id": item, "location_id": location, "minimum": "1", "target": "4", "active": true, "evidence_ref": ev})
	forecast := func(available, incoming string) {
		t.Helper()
		rows := call(buyer, "supply/reorder-rules?id="+rule["id"].(string), nil, 200)["items"].([]any)
		check(rows[0].(obj), obj{"available": available, "outstanding": incoming, "projected": "4.0000", "suggested": "0.0000"})
	}
	check(rule, obj{"suggested": "4.0000", "version": float64(1)})
	// A prior-year request without a PO can no longer be ordered. It must
	// not hide the current shortage even if the reviewer hasn't closed it.
	previous := id()
	f.exec(`INSERT INTO supply.purchase_budgets (id,facility_id,center_id,year,ceiling,evidence_ref,created_by,created_at)
	 SELECT ?,facility_id,center_id,year-1,ceiling,evidence_ref,created_by,created_at-interval '1 year'
	 FROM supply.purchase_budgets WHERE id=?`, previous, budget["id"])
	f.exec(`INSERT INTO supply.purchase_requisitions (id,facility_id,budget_id,request_number,item_id,kind,quantity,
	 estimated_price,reason,created_by,created_at,reorder_rule_id) VALUES (?,?,?,'PR-OLD',?,'inventory',4,25,?,?,now()-interval '1 year',?)`,
		id(), f.fac, previous, item, ev, buyer.uid, rule["id"])
	input := obj{"request_number": "PR-01", "budget_id": budget["id"], "item_id": item, "quantity": "4", "kind": "inventory", "estimated_price": "25", "reason": ev, "reorder_rule_id": rule["id"], "reorder_version": 1}
	req := supply(buyer, "requisitions", input)
	check(req, obj{"destination_code": "STORE", "reorder_rule_id": rule["id"]})
	call(buyer, "supply/requisitions", input, 200)
	input["request_number"], input["idempotency_key"] = "PR-02", id()
	call(buyer, "supply/requisitions", input, 409)
	forecast("0.0000", "4.0000")
	uri := "requisitions/" + req["id"].(string) + "/"
	for n, v := range []string{"V-1", "V-2"} {
		vendor := supply(buyer, "suppliers", obj{"code": v, "name": "Vendor " + v, "evidence_ref": ev})
		req = supply(buyer, uri+"quotes", obj{"version": req["version"], "supplier_id": vendor["id"], "unit_price": []string{"25", "22.50"}[n], "evidence_ref": ev})
	}
	winner := req["quotes"].([]any)[0].(obj)
	req = supply(checker, uri+"award", obj{"version": req["version"], "quote_id": winner["id"], "reason": ev})
	po := supply(buyer, uri+"order", obj{"version": req["version"], "po_number": "PO-01", "evidence_ref": ev})
	uri = "purchase-orders/" + po["id"].(string) + "/"
	po = supply(checker, uri+"approve", obj{"version": po["version"], "reason": ev})
	check(po, obj{"destination_id": location, "destination_code": "STORE"})
	forecast("0.0000", "4.0000")
	call(buyer, "supply/"+uri+"receive", obj{"idempotency_key": id(), "version": po["version"], "line_id": po["lines"].([]any)[0].(obj)["id"], "batch_id": batch, "location_id": id(), "quantity": "1", "receipt_number": "SJ-INVALID", "occurred_at": time.Now().UTC(), "evidence_ref": ev}, 409)
	po = supply(buyer, uri+"receive", obj{"version": po["version"], "line_id": po["lines"].([]any)[0].(obj)["id"], "batch_id": batch, "location_id": location, "quantity": "4", "receipt_number": "SJ-01", "occurred_at": time.Now().UTC(), "evidence_ref": ev})
	forecast("4.0000", "0.0000")
	receipt := po["receipts"].([]any)[0].(obj)["receipt_id"].(string)
	check(po["receipts"].([]any)[0].(obj), obj{"return_payable_open": false})
	trace := func() obj { return first("finance/procurement?q=PR-01") }
	check(trace(), obj{"center_code": "CC-01", "requisition_id": req["id"], "amount": "90.0000"})
	approvePost := func(path, dr, cr string) obj {
		t.Helper()
		row := call(f.reviewer, path+"/approve", obj{"version": 1, "review_ref": ev, "request_key": id()}, 200)["item"].(obj)
		source := row["settlement_id"].(string)
		lines := call(f.viewer, "finance/settlements/"+source, nil, 200)["item"].(obj)["lines"].([]any)
		check(lines[0].(obj), obj{"account_code": dr, "dr": row["amount"]})
		check(lines[1].(obj), obj{"account_code": cr, "cr": row["amount"]})
		j := f.approve("journals", obj{"source_kind": "settlement", "source_id": source, "period_id": period, "accounting_date": date, "reason": ev, "evidence_ref": "SYN-TEST", "idempotency_key": id()})
		call(poster, "finance/journals/"+j["id"].(string)+"/post", obj{"version": j["version"], "request_key": id()}, 200)
		return row
	}
	valuation := func(movement, amount, offset string, code int) {
		t.Helper()
		call(f.maker, val+"/"+movement+"/submit", obj{"version": 0, "inventory_account": "DRUG", "offset_account": offset, "amount": amount, "evidence_ref": ev, "request_key": id()}, code)
	}
	valuation(receipt, "90", "GRNI", 200)
	approvePost(val+"/"+receipt, "DRUG", "GRNI")
	bill := call(f.maker, ap, obj{"kind": "supplier_invoice", "reference": "INV-01", "supplier_code": "V-2", "supplier_name": "Vendor V-2", "invoice_date": date, "due_date": date, "movement_ids": []string{receipt}, "payable_account": "AP", "request_key": id(), "amount": "90", "evidence_ref": ev}, 200)["item"].(obj)
	approvePost(ap+"/"+bill["id"].(string), "GRNI", "AP")
	balance := func(out, available string) {
		t.Helper()
		check(first(ap+"?kind=supplier_invoice"), obj{"outstanding": out, "available": available})
	}
	submit := func(qty string) obj {
		return obj{"receipt_id": receipt, "quantity": qty, "occurred_at": time.Now().UTC(), "reference": "RT-01", "reason": ev, "evidence_ref": ev, "idempotency_key": id()}
	}
	pending := func(n float64) {
		t.Helper()
		result := call(f.viewer, "finance/periods/"+period+"/book-check", nil, 200)["item"].(obj)
		check(result["summary"].(obj), obj{"pending_purchase_receipts": n})
	}
	pending(0)
	call(buyer, rt, submit("5"), 409)
	ret := call(buyer, rt, submit("1"), 201)["item"].(obj)
	queue := func() []any {
		return call(checker, "supply/purchase-orders?status=pending_returns", nil, 200)["items"].([]any)
	}
	pending(1)
	waiting := queue()
	if len(waiting) != 1 {
		t.Fatalf("pending return queue %v", waiting)
	}
	check(waiting[0].(obj), obj{"id": po["id"], "status": "received", "pending_returns": float64(1)})
	check(waiting[0].(obj)["receipts"].([]any)[0].(obj), obj{"return_remaining": "3.0000", "return_payable_open": true})
	page := call(checker, rt+"?po_id="+po["id"].(string), nil, 200)["items"].([]any)
	if len(page) != 1 {
		t.Fatalf("return list %v", page)
	}
	check(page[0].(obj), obj{"id": ret["id"], "mine": false, "status": "submitted"})
	balance("90.0000", "67.5000")
	supply(checker, "purchase-returns/"+ret["id"].(string)+"/reject", obj{"version": 1, "reason": ev})
	if len(queue()) != 0 {
		t.Fatal("rejected return still queued")
	}
	pending(0)
	balance("90.0000", "90.0000")
	body := submit("1")
	ret = call(buyer, rt, body, 201)["item"].(obj)
	check(call(buyer, rt, body, 200)["item"].(obj), obj{"id": ret["id"]})
	review := obj{"version": 1, "reason": ev, "idempotency_key": id()}
	path := rt + "/" + ret["id"].(string) + "/approve"
	ret = call(checker, path, review, 201)["item"].(obj)
	check(call(checker, path, review, 200)["item"].(obj), obj{"movement_id": ret["movement_id"]})
	var stock string
	f.must(f.db.Raw("SELECT on_hand::text FROM supply.balances WHERE facility_id=? AND batch_id=?", f.fac, batch).Scan(&stock).Error)
	if stock != "3.0000" {
		t.Fatalf("stock %s", stock)
	}
	credit := func(amount string) obj {
		return obj{"kind": "supplier_credit", "return_id": ret["id"], "reference": "NK-01", "amount": amount, "credited_at": time.Now().UTC(), "evidence_ref": ev, "request_key": id()}
	}
	call(f.maker, ap, credit("22.50"), 409)
	movement := ret["movement_id"].(string)
	check(first(val+"?receipt_id="+receipt), obj{"return_reference": "RT-01", "amount": "22.5000", "offset_account": "GRNI"})
	valuation(movement, "22.50", "VAR", 409)
	valuation(movement, "22.50", "GRNI", 200)
	approvePost(val+"/"+movement, "GRNI", "DRUG")
	check(first(ap+"/returns?receipt_id="+receipt), obj{"return_id": ret["id"], "invoice_reference": "INV-01", "amount": "22.5000"})
	call(f.foreign, ap, credit("22.50"), 409)
	pending(1)
	old := credit("22.50")
	old["credited_at"] = time.Now().Add(-24 * time.Hour).UTC()
	call(f.maker, ap, old, 409)
	call(f.maker, ap, credit("22.51"), 409)
	bad := credit("22.50")
	bad["invoice_id"] = bill["id"]
	call(f.maker, ap, bad, 422)
	rejected := call(f.maker, ap, credit("22.50"), 200)["item"].(obj)
	call(f.reviewer, ap+"/"+rejected["id"].(string)+"/return", obj{"request_key": id(), "version": 1, "review_ref": ev}, 200)
	balance("90.0000", "67.5000")
	note := credit("22.50")
	doc := call(f.maker, ap, note, 200)["item"].(obj)
	check(doc, obj{"return_reference": "RT-01", "invoice_id": bill["id"], "debit_account": "AP", "credit_account": "GRNI"})
	check(call(f.maker, ap, note, 200), obj{"replayed": true})
	call(f.maker, ap, credit("22.50"), 409)
	aging := func() obj { return call(f.viewer, "finance/supplier-aging", nil, 200)["item"].(obj) }
	check(aging(), obj{"reserved": "22.5000", "outstanding": "90.0000"})
	bank := f.approve("cash-bank-accounts", obj{"kind": "bank", "code": "BANK", "name": "Rekening uji", "coa_account_id": f.accounts["BANK"], "bank_name": "Bank uji", "account_last4": "9999", "opening_date": "2025-01-01", "opening_amount": "500", "opening_evidence": "SYN-OPENING", "request_key": id()})["id"].(string)
	bankURI := "cash-bank-accounts/" + bank
	f.approve(bankURI+"/cutoff", obj{"cutoff_at": "2025-01-01T00:00:00+07:00", "evidence_ref": "SYN-CUTOFF", "request_key": id()})
	payment := func(ref, amount string, status int) obj {
		t.Helper()
		statement := f.approve(bankURI+"/statement-lines", obj{"reference": ref, "direction": "out", "booked_date": date, "binding_kind": "none", "amount": amount, "evidence_ref": "SYN-STATEMENT", "request_key": id()})
		return call(f.maker, ap, obj{"kind": "supplier_payment", "request_key": id(), "invoice_id": bill["id"], "cash_account_id": bank, "statement_id": statement["id"], "reference": ref, "amount": amount, "paid_at": time.Now().UTC(), "evidence_ref": ev}, status)
	}
	pending(1)
	payment("OVER", "90", 409)
	approvePost(ap+"/"+doc["id"].(string), "AP", "GRNI")
	pending(0)
	balance("67.5000", "67.5000")
	check(aging()["invoices"].([]any)[0].(obj), obj{"reserved": "0.0000", "outstanding": "67.5000", "paid": "0.0000", "credited": "22.5000"})
	pay := payment("NET", "67.50", 200)["item"].(obj)
	approvePost(ap+"/"+pay["id"].(string), "AP", "BANK")
	balance("0.0000", "0.0000")
	settled := call(buyer, "supply/purchase-orders?id="+po["id"].(string), nil, 200)["items"].([]any)[0].(obj)
	check(settled["receipts"].([]any)[0].(obj), obj{"return_remaining": "3.0000", "return_payable_open": false})
	afterPaid := submit("1")
	afterPaid["reference"] = "RT-02"
	call(buyer, rt, afterPaid, 409)
	budgets := call(buyer, "supply/budgets", nil, 200)["items"].([]any)
	check(budgets[0].(obj), obj{"received": "90.0000", "available": "10.0000", "reserved": "0.0000", "committed": "0.0000"})
	check(call(f.viewer, ap, nil, 200)["summary"].(obj), obj{"paid": "67.5000", "credited": "22.5000", "difference": "0.0000", "posted_payable": "0.0000"})
	result := trace()
	check(result["payments"].([]any)[0].(obj), obj{"matched": true})
	history := result["returns"].([]any)[0].(obj)
	check(history, obj{"credit_status": "approved", "credit_reference": "NK-01"})
	if history["valuation_entry_id"] == nil || history["credit_entry_id"] == nil {
		t.Fatal("missing return postings")
	}
	trial := call(f.viewer, "finance/trial-balance?period_id="+period, nil, 200)["item"].(obj)
	check(trial, obj{"balanced": true, "document_count": float64(5)})
	for _, raw := range trial["accounts"].([]any) {
		a := raw.(obj)
		switch a["account_code"] {
		case "AP", "GRNI":
			check(a, obj{"closing_dr": "0.0000", "closing_cr": "0.0000"})
		case "DRUG":
			check(a, obj{"closing_dr": "67.5000"})
		}
	}
	check(call(f.viewer, "finance/cash-flow?period_id="+period, nil, 200)["item"].(obj)["totals"].(obj), obj{"outflow": "67.5000"})
}
