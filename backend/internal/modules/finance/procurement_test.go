package finance

import (
	"testing"
	"time"
)

// Exercise real Supply and Finance handlers with independent authenticated
// users. Only warehouse/item masters are fixtures, never purchases or postings.
func TestProcurementToLedger(t *testing.T) {
	type obj = stockJSON
	const evidence = "Bukti pengadaan sintetis"
	const orders = "supply/purchase-orders"
	const trace = "finance/procurement"
	const ap = "finance/supplier-documents"
	const assets = "finance/fixed-assets"
	const bankPath = "cash-bank-accounts"
	f := newStockHTTP(t)
	call, id, approve := f.call, f.id, f.approve
	maker, reviewer, viewer := f.maker, f.reviewer, f.viewer
	buyer, checker, poster := f.user(f.fac, "supply_maker", true), f.user(f.fac, "supply_reviewer", true), f.user(f.fac, "finance_poster", true)
	today := time.Now().In(time.FixedZone("WIB", 7*3600))
	date := today.Format(time.DateOnly)
	check := func(row obj, want obj) {
		t.Helper()
		for k, v := range want {
			if row[k] != v {
				t.Fatalf("%s expected %v, got %v in %v", k, v, row[k], row)
			}
		}
	}
	list := func(path string, count int) []any {
		t.Helper()
		rows := call(viewer, path, nil, 200)["items"].([]any)
		if len(rows) != count {
			t.Fatalf("%s expected %d rows, got %v", path, count, rows)
		}
		return rows
	}
	approve("gl-owner", obj{"mode": "native", "reason": evidence, "evidence_ref": "SYN-OWNER"})
	period := approve("periods", obj{"code": "PO_PERIOD", "name": "Periode pembelian", "start_date": today.AddDate(0, 0, -1).Format(time.DateOnly), "end_date": date})["id"].(string)
	account := func(code, category, side string) any {
		return approve("accounts", obj{"code": code, "name": "Synthetic " + code, "category": category, "normal_balance": side})["id"]
	}
	account("AP", "liability", "credit")
	account("ACCUM", "asset", "credit")
	bankCOA := account("BANK", "asset", "debit")
	warehouse, location := id(), id()
	f.exec("INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','FAC','Synthetic facility',?)", f.fac, f.fac, buyer.uid)
	f.exec("INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'warehouse',?,'WH','Synthetic warehouse',?)", warehouse, f.fac, f.fac, buyer.uid)
	f.exec("INSERT INTO supply.locations VALUES(?,?,?,'STORE','Test location','{}',true,1,?,now(),now())", location, f.fac, warehouse, buyer.uid)
	master := func(code, serial string) (string, string) {
		item, batch := id(), id()
		f.exec("INSERT INTO supply.items VALUES(?,?,?,?,'consumable','pcs','pcs',1,?,false,'{}',true,1,?,now(),now())", item, f.fac, code, "Barang "+code, serial != "", buyer.uid)
		f.exec("INSERT INTO supply.batches VALUES(?,?,?,?,?,NULL,'released',1,?,?,now(),now())", batch, f.fac, item, "B-"+code, serial, buyer.uid, checker.uid)
		return item, batch
	}
	item, batch := master("STOK", "")
	fixed, serial := master("ALAT", "S-PO-01")
	vendor := call(buyer, "supply/suppliers", obj{"idempotency_key": id(), "code": "PT-01", "name": "Vendor uji", "evidence_ref": evidence}, 201)["item"].(obj)
	po := call(buyer, orders, obj{"idempotency_key": id(), "supplier_id": vendor["id"], "po_number": "PO-001", "evidence_ref": evidence, "lines": []obj{
		{"item_id": item, "kind": "inventory", "quantity": "5", "unit_price": "10.50"},
		{"item_id": fixed, "kind": "asset", "quantity": "1", "unit_price": "100"},
	}}, 201)["item"].(obj)
	path := orders + "/" + po["id"].(string)
	po = call(checker, path+"/approve", obj{"idempotency_key": id(), "reason": evidence, "version": po["version"]}, 201)["item"].(obj)
	receive := func(line int, batch, number, qty string) string {
		t.Helper()
		req := obj{"idempotency_key": id(), "version": po["version"], "line_id": po["lines"].([]any)[line].(obj)["id"], "batch_id": batch, "location_id": location, "quantity": qty, "receipt_number": number, "occurred_at": time.Now().UTC(), "evidence_ref": evidence}
		po = call(buyer, path+"/receive", req, 201)["item"].(obj)
		call(buyer, path+"/receive", req, 200)
		for _, raw := range po["receipts"].([]any) {
			r := raw.(obj)
			if r["receipt_number"] == number {
				return r["receipt_id"].(string)
			}
		}
		t.Fatal("receipt missing")
		return ""
	}
	first := receive(0, batch, "SJ-01", "2")
	check(po, obj{"status": "partial"})
	second := receive(0, batch, "SJ-02", "3")
	asset := receive(1, serial, "SJ-03", "1")
	check(po, obj{"status": "received"})
	list(trace+"?q=po-001", 3)
	list(trace+"?q=s-po-01", 1)
	call(viewer, trace+"?receipt_id=oops", nil, 422)
	if len(call(f.foreign, trace+"?receipt_id="+first, nil, 200)["items"].([]any)) != 0 {
		t.Fatal("foreign receipt visible")
	}
	list(ap+"/receipts", 0)
	const valuations = "finance/inventory-valuations"
	list(valuations, 2)
	decide := func(path string) obj {
		t.Helper()
		return call(reviewer, path+"/approve", obj{"request_key": id(), "version": 1, "review_ref": evidence}, 200)["item"].(obj)
	}
	post := func(row obj, dr, cr string) {
		t.Helper()
		source := row["settlement_id"].(string)
		lines := call(viewer, "finance/settlements/"+source, nil, 200)["item"].(obj)["lines"].([]any)
		check(lines[0].(obj), obj{"account_code": dr, "dr": row["amount"]})
		check(lines[1].(obj), obj{"account_code": cr, "cr": row["amount"]})
		j := approve("journals", obj{"source_kind": "settlement", "source_id": source, "period_id": period, "accounting_date": date, "reason": evidence, "evidence_ref": "SYN-PURCHASE", "idempotency_key": id()})
		call(poster, "finance/journals/"+j["id"].(string)+"/post", obj{"version": j["version"], "request_key": id()}, 200)
	}
	value := func(receipt, amount string) {
		t.Helper()
		v := list(valuations+"?receipt_id="+receipt, 1)[0].(obj)
		check(v, obj{"po_number": "PO-001", "purchase_amount": amount, "supplier_name": "Vendor uji"})
		request := obj{"request_key": id(), "amount": "1", "version": 0, "inventory_account": "DRUG", "offset_account": "GRNI", "evidence_ref": evidence}
		uri := valuations + "/" + receipt
		call(maker, uri+"/submit", request, 409)
		request["amount"], request["request_key"] = amount, id()
		call(maker, uri+"/submit", request, 200)
		post(decide(uri), "DRUG", "GRNI")
	}
	value(first, "21.0000")
	value(second, "31.5000")
	card := call(maker, assets, obj{"kind": "asset_opening", "request_key": id(), "receipt_id": asset, "code": "ALAT01", "name": "Barang ALAT", "cost": "100", "accounting_date": date, "residual": "0", "life_months": 12, "asset_account": "OTHER", "opening_account": "GRNI", "accumulated_account": "ACCUM", "expense_account": "USE", "evidence_ref": evidence}, 200)["item"].(obj)
	post(decide(assets+"/"+card["id"].(string)), "OTHER", "GRNI")
	checkPurchasedEquipment(t, f, card["id"].(string), location, today)
	list(ap+"/receipts?q=PO-001", 3)
	check(list(ap+"/receipts?receipt_id="+asset, 1)[0].(obj), obj{"purchase_kind": "asset", "can_correct": false, "amount": "100.0000"})
	call(maker, ap, obj{"kind": "price_correction", "reference": "CORR01", "request_key": id(), "movement_ids": []string{first}, "amount": "1", "previous_amount": "21", "evidence_ref": evidence}, 409)
	invoice := func(code, amount string) obj {
		return obj{"kind": "supplier_invoice", "movement_ids": []string{first, asset, second}, "supplier_code": code, "supplier_name": "Vendor uji", "invoice_date": date, "due_date": date, "payable_account": "AP", "request_key": id(), "reference": "FT-01", "amount": amount, "evidence_ref": evidence}
	}
	call(maker, ap, invoice("PT-02", "152.50"), 409)
	call(maker, ap, invoice("PT-01", "152.51"), 409)
	submitted := call(maker, ap, invoice("PT-01", "152.50"), 200)["item"].(obj)
	call(maker, ap, invoice("PT-01", "152.50"), 409)
	list(ap+"/receipts", 0)
	call(reviewer, ap+"/"+submitted["id"].(string)+"/return", obj{"request_key": id(), "version": 1, "review_ref": evidence}, 200)
	list(ap+"/receipts", 3)
	bill := call(maker, ap, invoice("PT-01", "152.50"), 200)["item"].(obj)
	for _, r := range bill["receipts"].([]any) {
		check(r.(obj), obj{"po_number": "PO-001"})
	}
	bill = decide(ap + "/" + bill["id"].(string))
	post(bill, "GRNI", "AP")
	bank := approve(bankPath, obj{"kind": "bank", "code": "BANK", "name": "Rekening uji", "coa_account_id": bankCOA, "bank_name": "Bank uji", "account_last4": "9999", "opening_date": "2025-01-01", "opening_amount": "500", "opening_evidence": "SYN-OPENING", "request_key": id()})["id"].(string)
	bankURI := bankPath + "/" + bank
	approve(bankURI+"/cutoff", obj{"cutoff_at": "2025-01-01T00:00:00+07:00", "evidence_ref": "SYN-CUTOFF", "request_key": id()})
	statement := approve(bankURI+"/statement-lines", obj{"reference": "OUT-01", "direction": "out", "booked_date": date, "binding_kind": "none", "amount": "152.50", "evidence_ref": "SYN-STATEMENT", "request_key": id()})
	payment := obj{"kind": "supplier_payment", "request_key": id(), "invoice_id": bill["id"], "cash_account_id": bank, "statement_id": statement["id"], "reference": "OUT-01", "amount": "152.50", "paid_at": time.Now().UTC(), "evidence_ref": evidence}
	pending := call(maker, ap, payment, 200)["item"].(obj)
	current := func() obj { return list(trace+"?receipt_id="+asset, 1)[0].(obj) }
	check(current()["payments"].([]any)[0].(obj), obj{"matched": false, "status": "submitted"})
	paid := decide(ap + "/" + pending["id"].(string))
	check(current()["payments"].([]any)[0].(obj), obj{"matched": true, "entry_id": nil, "statement_id": statement["id"]})
	check(list("finance/"+bankURI+"/reconciliation-worklist?status=supplier_approved", 1)[0].(obj), obj{"source_valid": true, "statement_id": statement["id"]})
	list("finance/"+bankURI+"/reconciliation-worklist?statement_id="+id(), 0)
	list("finance/"+bankURI+"/reconciliation-worklist?statement_id="+statement["id"].(string), 1)
	post(paid, "AP", "BANK")
	list(ap+"?receipt_id="+first+"&status=approved", 2)
	list(ap+"?statement_id="+statement["id"].(string), 1)
	list(ap+"?statement_id="+id(), 0)
	call(viewer, ap+"?statement_id=no", nil, 422)
	for _, r := range list(trace, 3) {
		row := r.(obj)
		check(row, obj{"recognition_status": "approved", "invoice_status": "approved", "invoice_id": bill["id"], "outstanding": "0.0000"})
		if row["receipt_entry_id"] == nil || row["invoice_entry_id"] == nil || row["payments"].([]any)[0].(obj)["entry_id"] == nil {
			t.Fatal("incomplete journal trail")
		}
	}
	check(call(viewer, "finance/"+bankURI+"/coverage", nil, 200)["position"].(obj), obj{"linked_balance": "347.5000"})
	cashFlow := call(viewer, "finance/cash-flow?period_id="+period, nil, 200)["item"].(obj)
	check(cashFlow, obj{"document_count": float64(1), "unclassified_count": float64(1)})
	check(cashFlow["totals"].(obj), obj{"outflow": "152.5000"})
	trial := call(viewer, "finance/trial-balance?period_id="+period, nil, 200)["item"].(obj)
	check(trial, obj{"balanced": true, "document_count": float64(5)})
	check(trial["totals"].(obj), obj{"liabilities": "0.0000"})
	for _, raw := range trial["accounts"].([]any) {
		r := raw.(obj)
		switch r["account_code"] {
		case "GRNI", "AP":
			check(r, obj{"closing_dr": "0.0000", "closing_cr": "0.0000"})
		case "DRUG":
			check(r, obj{"closing_dr": "52.5000"})
		case "OTHER":
			check(r, obj{"closing_dr": "100.0000"})
		}
	}
}
