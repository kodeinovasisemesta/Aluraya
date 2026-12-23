package finance

import (
	"testing"
)

// Prices come from real orders placed and approved through the Supply API.
func TestPurchasePricesIntegrationH4(t *testing.T) {
	type obj = stockJSON
	const evidence = "Bukti riwayat harga sintetis"
	const orders, prices = "supply/purchase-orders", "supply/purchase-prices"
	f := newStockHTTP(t)
	buyer, checker := f.user(f.fac, "supply_maker", true), f.user(f.fac, "supply_reviewer", true)
	stranger := f.user(f.id(), "supply_maker", true)
	item := f.id()
	f.exec("INSERT INTO supply.items VALUES(?,?,'KASA','Kasa steril','consumable','pcs','pcs',1,false,false,'{}',true,1,?,now(),now())", item, f.fac, buyer.uid)
	vendor := func(code string) any {
		return f.call(buyer, "supply/suppliers", obj{"idempotency_key": f.id(), "code": code, "name": "Vendor " + code, "evidence_ref": evidence}, 201)["item"].(obj)["id"]
	}
	order := func(supplier any, number, price string, decisions ...string) {
		t.Helper()
		po := f.call(buyer, orders, obj{"idempotency_key": f.id(), "supplier_id": supplier, "po_number": number, "evidence_ref": evidence,
			"lines": []obj{{"item_id": item, "kind": "inventory", "quantity": "5", "unit_price": price}}}, 201)["item"].(obj)
		for _, action := range decisions {
			po = f.call(checker, orders+"/"+po["id"].(string)+"/"+action, obj{"idempotency_key": f.id(), "reason": evidence, "version": po["version"]}, 201)["item"].(obj)
		}
	}
	one, two := vendor("PT-A"), vendor("PT-B")
	order(one, "PO-1", "100", "approve")
	order(two, "PO-2", "80", "approve")
	order(one, "PO-3", "120", "approve")
	order(two, "PO-4", "1", "approve", "cancel") // cancelled before any delivery
	order(two, "PO-5", "2")                      // not approved yet

	rows := f.call(buyer, prices, nil, 200)["items"].([]any)
	if len(rows) != 1 {
		t.Fatalf("summary: %v", rows)
	}
	for k, want := range map[string]any{"order_count": float64(3), "supplier_count": float64(2), "last_price": "120.0000", "previous_price": "80.0000",
		"change_percent": "50.00", "lowest_price": "80.0000", "highest_price": "120.0000", "po_number": "PO-3", "supplier_code": "PT-A"} {
		if got := rows[0].(obj)[k]; got != want {
			t.Errorf("%s: %v, want %v", k, got, want)
		}
	}
	for q, want := range map[string]int{"kasa": 1, "pt-b": 1, "tidak-ada": 0} {
		if n := len(f.call(buyer, prices+"?q="+q, nil, 200)["items"].([]any)); n != want {
			t.Errorf("search %s: %d rows", q, n)
		}
	}
	history := f.call(buyer, prices+"/"+item+"/orders", nil, 200)["items"].([]any)
	if len(history) != 3 || history[1].(obj)["change_percent"] != "-20.00" || history[2].(obj)["previous_price"] != nil {
		t.Fatalf("history: %v", history)
	}
	suppliers := f.call(buyer, prices+"/"+item+"/suppliers", nil, 200)["items"].([]any)
	if len(suppliers) != 2 || suppliers[0].(obj)["supplier_code"] != "PT-B" || suppliers[1].(obj)["last_price"] != "120.0000" || suppliers[1].(obj)["lowest_price"] != "100.0000" {
		t.Fatalf("cheapest supplier first: %v", suppliers)
	}
	if n := len(f.call(stranger, prices, nil, 200)["items"].([]any)); n != 0 {
		t.Fatal("another facility sees prices")
	}
	f.call(stranger, prices+"/"+item+"/orders", nil, 404)
	f.call(buyer, prices+"/x/orders", nil, 422)
	f.call(f.viewer, prices, nil, 403)
}
