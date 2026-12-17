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
