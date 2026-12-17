package finance

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// One serialized item, two concurrent requests, then an in-transit recall.
// Use real role sessions and runtime grants, never a live demo database.
func TestStockTransferCustody(t *testing.T) {
	f := newStockHTTP(t)
	id, call, exec := f.id, f.call, f.exec
	maker := f.user(f.fac, "supply_maker", true)
	checker := f.user(f.fac, "supply_reviewer", true)
	foreign := f.user(id(), "supply_reviewer", true)
	wh, src, dst, item, batch := id(), id(), id(), id(), id()
	exec("INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','FAC','Synthetic facility',?)", f.fac, f.fac, maker.uid)
	exec("INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'warehouse',?,'WH','Synthetic warehouse',?)", wh, f.fac, f.fac, maker.uid)
	for code, loc := range map[string]string{"SRC": src, "DST": dst} {
		exec("INSERT INTO supply.locations VALUES(?,?,?,?,'Synthetic location','{}',true,1,?,now(),now())", loc, f.fac, wh, code, maker.uid)
	}
	exec("INSERT INTO supply.items VALUES(?,?,'SER','Synthetic item','consumable','pcs','pcs',1,true,false,'{}',true,1,?,now(),now())", item, f.fac, maker.uid)
	exec("INSERT INTO supply.batches VALUES(?,?,?,'SYN','SN0001',NULL,'released',1,?,?,now(),now())", batch, f.fac, item, maker.uid, maker.uid)
	type obj = stockJSON
	const base = "supply/transfers"
	const evidence = "Bukti mutasi sintetis"
	call(maker, "supply/receipts", obj{"kind": "receipt", "occurred_at": time.Now().UTC(), "base_quantity": "1", "location_id": src, "batch_id": batch, "idempotency_key": id(), "source_key": id(), "reason": evidence, "evidence_ref": evidence}, 201)
	request := func(doc string) obj {
		return obj{"idempotency_key": id(), "source_key": doc, "batch_id": batch, "from_location_id": src, "to_location_id": dst, "base_quantity": "1", "reason": evidence, "evidence_ref": evidence}
	}
	action := func(v any) obj {
		return obj{"version": v, "idempotency_key": id(), "reason": evidence, "evidence_ref": evidence}
	}
	call(checker, base, request("NEW"), 403)
	bad := request("FRACTION")
	bad["base_quantity"] = "0.5"
	call(maker, base, bad, 422)
	first := call(maker, base, request("SYN-001"), 201)["item"].(obj)
	call(maker, base, request(" syn-001 "), 409)
	path := base + "/" + first["id"].(string)
	call(maker, path+"/dispatch", action(1), 403)
	call(foreign, path+"/dispatch", action(1), 404)
	if len(call(foreign, base, nil, 200)["items"].([]any)) != 0 {
		t.Fatal("cross-facility transfer visible")
	}
	second := call(maker, base, request("SYN-002"), 201)["item"].(obj)

	held := call(maker, "supply/reservations", obj{"batch_id": batch, "location_id": src, "source_key": id(), "idempotency_key": id(), "base_quantity": "1", "reason": evidence}, 201)["item"].(obj)
	call(checker, path+"/dispatch", action(1), 409)
	rows := call(checker, base+"?q=sn0001&location_id="+dst+"&status=requested", nil, 200)["items"].([]any)
	if len(rows) != 2 || rows[0].(obj)["can_dispatch"] != false || rows[0].(obj)["can_reject"] != true {
		t.Fatalf("reservation ignored: %v", rows)
	}
	call(maker, "supply/reservations/"+held["id"].(string)+"/release", obj{"idempotency_key": id(), "version": held["version"], "reason": evidence}, 201)

	results := make(chan int, 2)
	for _, row := range []obj{first, second} {
		raw, e := json.Marshal(action(1))
		f.must(e)
		route := base + "/" + row["id"].(string) + "/dispatch"
		go func() { results <- f.send(checker, route, raw).Code }()
	}
	a, b := <-results, <-results
	if !(a == 201 && b == 409 || b == 201 && a == 409) {
		t.Fatalf("dispatch race: %d %d", a, b)
	}
	transit := call(maker, base+"?status=in_transit", nil, 200)["items"].([]any)
	if len(transit) != 1 || transit[0].(obj)["can_receive"] != true {
		t.Fatalf("missing custody: %v", transit)
	}
	sent := transit[0].(obj)
	path = base + "/" + sent["id"].(string)
	balances := func() []any { return call(maker, "supply/balances?batch_id="+batch, nil, 200)["items"].([]any) }
	if rows := balances(); len(rows) != 1 || rows[0].(obj)["on_hand"] != "0.0000" {
		t.Fatalf("transit credited to a location: %v", rows)
	}

	// A count adjustment cannot duplicate this serial even though all
	// location balances are now zero. An unbound leg is also rejected.
	constraint := func(err error) {
		t.Helper()
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "23514" {
			t.Fatalf("expected custody constraint, got %v", err)
		}
	}
	constraint(f.db.Exec("UPDATE supply.balances SET on_hand=1,version=version+1 WHERE facility_id=? AND batch_id=?", f.fac, batch).Error)
	constraint(f.db.Exec(`INSERT INTO supply.movements(id,facility_id,item_id,batch_id,location_id,kind,delta,group_id,source_domain,source_key,source_revision,leg,evidence_ref,reason,occurred_at,created_by,created_at)
        VALUES(?,?,?,?,?,'transfer_in',1,?,'supply.transfer',?,3,'receive',?,?,now(),?,now())`, id(), f.fac, item, batch, dst, sent["id"], sent["source_key"], evidence, evidence, maker.uid).Error)

	call(checker, "supply/batches/"+batch+"/status", obj{"idempotency_key": id(), "status": "recalled", "reason": evidence, "evidence_ref": evidence, "version": 1}, 201)
	call(maker, path+"/receive", action(2), 409)
	nowBlocked := call(maker, base+"?id="+sent["id"].(string), nil, 200)["items"].([]any)[0].(obj)
	if nowBlocked["can_receive"] != false || nowBlocked["can_return"] != true || nowBlocked["blocked_reason"] == "" {
		t.Fatalf("recall ignored: %v", nowBlocked)
	}
	back := action(2)
	returned := call(maker, path+"/return", back, 201)["item"].(obj)
	if returned["status"] != "returned" || returned["closed_by"] != maker.uid || returned["out_movement_id"] != sent["out_movement_id"] {
		t.Fatalf("return: %v", returned)
	}
	call(maker, path+"/return", back, 200)
	call(maker, path+"/receive", action(2), 409)
	if rows := balances(); len(rows) != 1 || rows[0].(obj)["on_hand"] != "1.0000" || rows[0].(obj)["available"] != "0.0000" || rows[0].(obj)["location_id"] != src {
		t.Fatalf("returned serial released: %v", rows)
	}
	if call(maker, "supply/reconciliation", nil, 200)["consistent"] != true {
		t.Fatal("custody changes not reconciled")
	}
	vals := call(f.viewer, "finance/inventory-valuations", nil, 200)["items"].([]any)
	if len(vals) != 1 || vals[0].(obj)["kind"] != "receipt" {
		t.Fatalf("internal transfer changed facility cost: %v", vals)
	}
}
