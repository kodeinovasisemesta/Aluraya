package finance

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestBuildStatement(t *testing.T) {
	report := func(accounts, totals string, n int64) balanceReport {
		return balanceReport{Accounts: json.RawMessage(accounts), Totals: json.RawMessage(totals), AccountCount: n}
	}
	const accounts = `[
 {"account_id":"a","account_code":"1200","account_name":"Alat","category":"asset","total_dr":"0","total_cr":"0","closing_dr":"1000","closing_cr":"0"},
 {"account_id":"b","account_code":"1290","account_name":"Akumulasi","category":"asset","total_dr":"0","total_cr":"100","closing_dr":"0","closing_cr":"300"},
 {"account_id":"c","account_code":"3000","account_name":"Modal","category":"equity","total_dr":"0","total_cr":"0","closing_dr":"0","closing_cr":"1000"},
 {"account_id":"d","account_code":"5000","account_name":"Penyusutan","category":"expense","total_dr":"100","total_cr":"0","closing_dr":"300","closing_cr":"0"},
 {"account_id":"e","account_code":"5100","account_name":"Nihil","category":"expense","total_dr":"0","total_cr":"0","closing_dr":"0","closing_cr":"0"}]`
	const totals = `{"revenue":"0","expense":"100","net_income":"-100","assets":"700","liabilities":"0","equity":"1000","unclosed_income":"-300"}`
	out, err := buildStatement(report(accounts, totals, 5), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Assets) != 2 || out.Assets[1].Current.String() != "-300.0000" || len(out.Expense) != 1 || out.Expense[0].Current.String() != "100.0000" {
		t.Fatalf("lines: %+v", out)
	}
	if out.Totals.EarlierIncome.Current.String() != "-200.0000" || out.Totals.Equity.Current.String() != "700.0000" || out.Totals.LiabilitiesAndEquity.Current.Cmp(out.Totals.Assets.Current) != 0 {
		t.Fatalf("totals: %+v", out.Totals)
	}
	if _, err = buildStatement(report(accounts, totals, 6), nil); err == nil {
		t.Fatal("a cut account list was accepted")
	}
	if _, err = buildStatement(report(accounts, strings.Replace(totals, `"700"`, `"701"`, 1), 5), nil); err == nil {
		t.Fatal("an unbalanced position was accepted")
	}
}

// ledgerFixture posts an asset opening of 1000 in the first month and
// depreciation of 303.3333 in each of two months.
type ledgerFixture struct {
	stockHTTP
	first, second, foreignPeriod string
	start                        time.Time
}

func newLedgerFixture(t *testing.T) ledgerFixture {
	t.Helper()
	type obj = stockJSON
	const reason = "Simulasi laporan keuangan sintetis"
	f := newStockHTTP(t)
	poster := f.user(f.fac, "finance_poster", true)
	today := time.Now().In(time.FixedZone("WIB", 7*3600))
	start := time.Date(today.Year(), today.Month()-3, 1, 0, 0, 0, 0, today.Location())
	day := func(v time.Time) string { return v.Format(time.DateOnly) }
	f.approve("gl-owner", obj{"mode": "native", "reason": reason, "evidence_ref": "SYN-OWNER"})
	f.approve("accounts", obj{"code": "ACCUM", "name": "Akumulasi penyusutan", "category": "asset", "normal_balance": "credit"})
	month := func(code string, n int) string {
		from := start.AddDate(0, n, 0)
		return f.approve("periods", obj{"code": code, "name": "Periode " + code, "start_date": day(from), "end_date": day(from.AddDate(0, 1, -1))})["id"].(string)
	}
	out := ledgerFixture{stockHTTP: f, first: month("LAP_1", 0), second: month("LAP_2", 1), start: start}
	record := func(period string, body obj) obj {
		t.Helper()
		body["request_key"], body["evidence_ref"] = f.id(), reason
		doc := f.call(f.maker, "finance/fixed-assets", body, 200)["item"].(obj)
		doc = f.call(f.reviewer, "finance/fixed-assets/"+doc["id"].(string)+"/approve", obj{"version": 1, "request_key": f.id(), "review_ref": reason}, 200)["item"].(obj)
		journal := f.approve("journals", obj{"source_kind": "settlement", "source_id": doc["settlement_id"], "period_id": period, "accounting_date": doc["accounting_date"], "reason": reason, "evidence_ref": "SYN-LAPORAN", "idempotency_key": f.id()})
		f.call(poster, "finance/journals/"+journal["id"].(string)+"/post", obj{"version": journal["version"], "request_key": f.id()}, 200)
		return doc
	}
	asset := record(out.first, obj{"kind": "asset_opening", "accounting_date": day(start), "code": "FA01", "name": "Alat uji", "cost": "1000", "residual": "90", "life_months": 3,
		"asset_account": "OTHER", "opening_account": "OPEN", "expense_account": "USE", "accumulated_account": "ACCUM"})
	for i, period := range []string{out.first, out.second} {
		record(period, obj{"kind": "asset_depreciation", "asset_id": asset["id"], "amount": "303.3333", "accounting_date": day(start.AddDate(0, i, 0))})
	}
	return out
}

func TestFinancialStatementsIntegrationH1(t *testing.T) {
	type obj = stockJSON
	f := newLedgerFixture(t)
	path := "finance/financial-statements?period_id="
	pair := func(report obj, name string) [2]string {
		v := report["totals"].(obj)[name].(obj)
		return [2]string{v["current"].(string), v["previous"].(string)}
	}
	first := f.call(f.viewer, path+f.first, nil, 200)["item"].(obj)
	if first["previous_period"] != nil || pair(first, "net_income") != [2]string{"-303.3333", "0.0000"} {
		t.Fatalf("first period: %v", first)
	}
	second := f.call(f.viewer, path+f.second, nil, 200)["item"].(obj)
	for name, want := range map[string][2]string{
		"expense": {"303.3333", "303.3333"}, "net_income": {"-303.3333", "-303.3333"}, "assets": {"393.3334", "696.6667"},
		"earlier_income": {"-303.3333", "0.0000"}, "liabilities_and_equity": {"393.3334", "696.6667"},
	} {
		if got := pair(second, name); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	trial := f.call(f.viewer, "finance/trial-balance?period_id="+f.second, nil, 200)["item"].(obj)["totals"].(obj)
	if trial["assets"] != pair(second, "assets")[0] || trial["net_income"] != pair(second, "net_income")[0] {
		t.Fatalf("statement differs from trial balance: %v", trial)
	}
	assets := second["assets"].([]any)
	if len(assets) != 2 || assets[0].(obj)["account_code"] != "ACCUM" || assets[0].(obj)["current"] != "-606.6666" {
		t.Fatalf("asset lines: %v", assets)
	}
	f.call(f.foreign, path+f.second, nil, 404)
	f.call(f.viewer, path+"x", nil, 422)

	f.call(f.viewer, "finance/reports/income-statement/"+f.second+"/prints", obj{}, 201)
	if again := f.call(f.viewer, "finance/reports/income-statement/"+f.second+"/prints", obj{}, 201); again["reprint"] != true || again["sequence"] != float64(2) {
		t.Fatalf("reprint: %v", again)
	}
	f.call(f.foreign, "finance/reports/balance-sheet/"+f.second+"/prints", obj{}, 404)
	f.call(f.viewer, "finance/reports/cash-flow/"+f.second+"/prints", obj{}, 404)
	f.call(f.viewer, "finance/reports/account-ledger/"+f.accounts["USE"]+"/prints", obj{}, 201)
}
