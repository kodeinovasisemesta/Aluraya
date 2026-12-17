package finance

import (
	"testing"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/modules/supply"
	"aluraya/backend/internal/platform/worklist"
)

// Exercise the actual supply and finance HTTP handlers. Apart from master data
// no balance, quantity, budget, valuation or journal is seeded directly.
func TestWarehouseToLedger(t *testing.T) {
	type obj = stockJSON
	const ev = "Simulasi pengendalian gudang"
	f := newStockHTTP(t)
	id, call := f.id, f.call
	buyer, checker := f.user(f.fac, "supply_maker", true), f.user(f.fac, "supply_reviewer", true)
	poster := f.user(f.fac, "finance_poster", true)
	now := time.Now().In(time.FixedZone("WIB", 7*3600))
	date := now.Format(time.DateOnly)
	f.approve("gl-owner", obj{"mode": "native", "reason": ev, "evidence_ref": ev})
	period := f.approve("periods", obj{"code": "WAREHOUSE", "name": "Gudang", "start_date": now.AddDate(0, 0, -1).Format(time.DateOnly), "end_date": date})["id"]
	wh, src, dst, item, batch := id(), id(), id(), id(), id()
	f.exec("INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','FAC','Synthetic facility',?)", f.fac, f.fac, buyer.uid)
	f.exec("INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'warehouse',?,'WH','Synthetic warehouse',?)", wh, f.fac, f.fac, buyer.uid)
	for code, location := range map[string]string{"SRC": src, "DST": dst} {
		f.exec("INSERT INTO supply.locations VALUES(?,?,?,?, 'Test location','{}',true,1,?,now(),now())", location, f.fac, wh, code, buyer.uid)
	}
	f.exec("INSERT INTO supply.items VALUES(?,?,'SKU','Barang uji','consumable','pcs','pcs',1,false,false,'{}',true,1,?,now(),now())", item, f.fac, buyer.uid)
	f.exec("INSERT INTO supply.batches VALUES(?,?,?,'B01','',NULL,'released',1,?,?,now(),now())", batch, f.fac, item, buyer.uid, checker.uid)
	one := func(who stockActor, path string) obj {
		t.Helper()
		rows := call(who, path, nil, 200)["items"].([]any)
		if len(rows) != 1 {
			t.Fatalf("%s: expected one row, got %d", path, len(rows))
		}
		return rows[0].(obj)
	}
	post := func(who stockActor, path string, in obj) obj {
		t.Helper()
		in["idempotency_key"] = id()
		return call(who, "supply/"+path, in, 201)["item"].(obj)
	}
	verify := func(row, want obj) {
		t.Helper()
		for key, value := range want {
			if row[key] != value {
				t.Fatalf("%s expected %v, received %v", key, value, row[key])
			}
		}
	}
	task := func(who stockActor, role, key, want string) {
		t.Helper()
		p := identityapi.Principal{ID: who.uid, FacilityID: f.fac, Role: role}
		var rows worklist.List
		f.must(supply.WarehouseTasks(f.db, p, &rows))
		f.must(JournalTasks(f.db, p, &rows))
		got := ""
		for _, r := range rows {
			if r.Key == key {
				got = r.TargetID
			}
		}
		if got != want {
			t.Fatalf("%s alert %s got %s want %s", role, key, got, want)
		}
	}
	rule := obj{"item_id": item, "location_id": dst, "minimum": "2", "target": "8", "active": true, "evidence_ref": ev, "idempotency_key": id()}
	call(buyer, "supply/reorder-rules", rule, 403)
	call(f.user(f.fac, "ipsrs_reviewer", true), "supply/reorder-rules", nil, 403)
	created := post(checker, "reorder-rules", rule)
	rid := created["id"].(string)
	call(checker, "supply/reorder-rules", rule, 200)
	rule["idempotency_key"] = id()
	call(checker, "supply/reorder-rules", rule, 409)
	rule["version"] = 1
	rule["active"] = false
	post(checker, "reorder-rules", rule)
	task(buyer, "supply_maker", "stock_reorder", "")
	rule["active"], rule["idempotency_key"] = true, id()
	call(checker, "supply/reorder-rules", rule, 409)
	rule["version"] = 2
	post(checker, "reorder-rules", rule)
	task(buyer, "supply_maker", "stock_reorder", rid)
	foreign := f.user(id(), "supply_maker", true)
	if len(call(foreign, "supply/reorder-rules?id="+rid, nil, 200)["items"].([]any)) > 0 {
		t.Fatal("foreign rule exposed")
	}

	const val = "finance/inventory-valuations"
	valueAndPost := func(mid, amount, offset, dr, cr string) {
		t.Helper()
		path := val + "/" + mid
		if offset != "GRNI" {
			task(f.maker, "finance_maker", "stock_cost_prepare", mid)
		}
		call(f.maker, path+"/submit", obj{"version": 0, "inventory_account": "DRUG", "offset_account": offset, "amount": amount, "evidence_ref": ev, "request_key": id()}, 200)
		if offset != "GRNI" {
			task(f.reviewer, "finance_reviewer", "stock_cost_review", mid)
		}
		decision := obj{"version": 1, "review_ref": ev, "request_key": id()}
		approved := call(f.reviewer, path+"/approve", decision, 200)["item"].(obj)
		replay := call(f.reviewer, path+"/approve", decision, 200)
		verify(replay, obj{"replayed": true})
		source := approved["settlement_id"].(string)
		lines := call(f.viewer, "finance/settlements/"+source, nil, 200)["item"].(obj)["lines"].([]any)
		verify(lines[0].(obj), obj{"account_code": dr, "dr": amount})
		verify(lines[1].(obj), obj{"account_code": cr, "cr": amount})
		journal := f.approve("journals", obj{"source_kind": "settlement", "source_id": source, "period_id": period, "accounting_date": date, "reason": ev, "evidence_ref": ev, "idempotency_key": id()})
		call(poster, "finance/journals/"+journal["id"].(string)+"/post", obj{"version": journal["version"], "request_key": id()}, 200)
		verify(one(f.viewer, val+"?status=all&movement_id="+mid), obj{"journal_status": "posted", "settlement_id": source})
	}
	receipt := call(buyer, "supply/receipts", obj{"kind": "receipt", "occurred_at": time.Now().UTC(), "base_quantity": "10", "location_id": src, "batch_id": batch, "idempotency_key": id(), "source_key": id(), "reason": ev, "evidence_ref": ev}, 201)
	valueAndPost(receipt["movement"].(obj)["id"].(string), "100.0000", "GRNI", "DRUG", "GRNI")
	transfer := post(buyer, "transfers", obj{"batch_id": batch, "from_location_id": src, "to_location_id": dst, "base_quantity": "4", "source_key": id(), "reason": ev, "evidence_ref": ev})
	tid := transfer["id"].(string)
	task(checker, "supply_reviewer", "transfer_dispatch", tid)
	forecast := func(want obj) { t.Helper(); verify(one(buyer, "supply/reorder-rules?id="+rid), want) }
	forecast(obj{"in_transit": "0.0000", "suggested": "8.0000"})
	action := func(v any) obj { return obj{"version": v, "reason": ev, "evidence_ref": ev} }
	post(checker, "transfers/"+tid+"/dispatch", action(1))
	task(buyer, "supply_maker", "transfer_receive", tid)
	forecast(obj{"available": "0.0000", "in_transit": "4.0000", "suggested": "0.0000"})
	task(buyer, "supply_maker", "stock_reorder", "")
	post(buyer, "transfers/"+tid+"/receive", action(2))
	forecast(obj{"available": "4.0000", "in_transit": "0.0000"})
	held := post(buyer, "reservations", obj{"batch_id": batch, "location_id": dst, "source_key": id(), "base_quantity": "2", "reason": ev})
	forecast(obj{"available": "2.0000", "excluded": "2.0000", "suggested": "6.0000"})
	post(buyer, "reservations/"+held["id"].(string)+"/release", obj{"version": held["version"], "reason": ev})
	snapshot := func() obj {
		bal := one(buyer, "supply/balances?batch_id="+batch+"&location_id="+dst)
		return obj{"batch_id": batch, "location_id": dst, "balance_version": bal["version"], "reason": ev, "evidence_ref": ev}
	}
	for _, qty := range []string{"5", "3", "3"} {
		count := post(buyer, "counts", snapshot())
		cid := count["id"].(string)
		task(buyer, "supply_maker", "stock_count_enter", cid)
		submit := action(count["version"])
		submit["counted_quantity"] = qty
		pending := post(buyer, "counts/"+cid+"/submit", submit)
		task(checker, "supply_reviewer", "stock_count_review", cid)
		result := post(checker, "counts/"+cid+"/approve", action(pending["version"]))
		if pending["expected_quantity"] == "3.0000" {
			if result["movement_id"] != nil {
				t.Fatal("zero variance produced movement")
			}
			continue
		}
		mid := result["movement_id"].(string)
		verify(one(f.viewer, val+"?status=corrections"), obj{"count_id": cid, "movement_id": mid, "count_actual": qty + ".0000", "offset_dimension": "stock_variance"})
		if qty == "5" {
			valueAndPost(mid, "10.0000", "VAR", "DRUG", "VAR")
		} else {
			valueAndPost(mid, "20.0000", "VAR", "VAR", "DRUG")
		}
	}
	recalled := action(1)
	recalled["status"] = "recalled"
	post(checker, "batches/"+batch+"/status", recalled)
	forecast(obj{"available": "0.0000", "excluded": "3.0000", "suggested": "8.0000"})
	destroy := snapshot()
	destroy["batch_version"], destroy["base_quantity"], destroy["document_number"], destroy["witness_ref"] = 2, "3", "BA-001", ev
	doc := post(buyer, "disposals", destroy)
	did := doc["id"].(string)
	task(checker, "supply_reviewer", "stock_disposal_review", did)
	result := post(checker, "disposals/"+did+"/approve", action(doc["version"]))
	mid := result["movement_id"].(string)
	verify(one(f.viewer, val+"?status=corrections&q=BA-001"), obj{"disposal_id": did, "movement_id": mid, "offset_dimension": "stock_loss"})
	valueAndPost(mid, "30.0000", "LOSS", "LOSS", "DRUG")
	forecast(obj{"available": "0.0000", "excluded": "0.0000", "suggested": "8.0000"})
	page := call(f.viewer, val+"?status=all", nil, 200)
	if len(page["items"].([]any)) != 4 {
		t.Fatal("double valuation or missing cost")
	}
	verify(page["summary"].(obj), obj{"inventory_value": "60.0000", "inventory_difference": "0.0000", "unposted_count": float64(0)})
}
