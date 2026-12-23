package finance

import (
	"strings"
	"testing"
)

func TestLedgerReportBindMarkers(t *testing.T) {
	if n := strings.Count(accountLedgerSQL, "?"); n != 6 {
		t.Fatalf("account ledger has %d bind markers", n)
	}
	if n := strings.Count(journalReportSQL, "?"); n != 4 {
		t.Fatalf("journal report has %d bind markers", n)
	}
}

func TestLedgerReportsIntegrationH2(t *testing.T) {
	type obj = stockJSON
	f := newLedgerFixture(t)
	accum := f.accounts["ACCUM"]
	if accum == "" {
		f.must(f.db.Raw("SELECT id FROM finance.accounts WHERE facility_id=? AND code='ACCUM'", f.fac).Scan(&accum).Error)
	}
	ledger := func(period, account string) obj {
		t.Helper()
		return f.call(f.viewer, "finance/account-ledger?period_id="+period+"&account_id="+account, nil, 200)["item"].(obj)
	}
	totals := ledger(f.second, accum)["totals"].(obj)
	// A credit account reads positive on its normal side.
	if totals["opening"] != "303.3333" || totals["total_cr"] != "303.3333" || totals["closing"] != "606.6666" {
		t.Fatalf("credit account: %v", totals)
	}
	use := ledger(f.second, f.accounts["USE"])
	rows := use["rows"].([]any)
	if len(rows) != 1 || rows[0].(obj)["balance"] != "606.6666" || rows[0].(obj)["source_type"] != "asset_depreciation" || use["totals"].(obj)["opening"] != "303.3333" {
		t.Fatalf("debit account: %v", use)
	}
	if empty := ledger(f.second, f.accounts["DRUG"]); len(empty["rows"].([]any)) != 0 || empty["totals"].(obj)["closing"] != "0.0000" {
		t.Fatalf("untouched account: %v", empty)
	}
	// Closing of one period is the opening of the next.
	if before := ledger(f.first, f.accounts["OTHER"])["totals"].(obj)["closing"]; before != "1000.0000" || ledger(f.second, f.accounts["OTHER"])["totals"].(obj)["opening"] != before {
		t.Fatalf("balance not carried: %v", before)
	}

	report := f.call(f.viewer, "finance/journal-report?all=true&period_id="+f.first, nil, 200)["item"].(obj)
	docs := report["rows"].([]any)
	if report["row_count"] != float64(2) || len(docs) != 2 || report["totals"].(obj)["total_dr"] != "1303.3333" || report["totals"].(obj)["total_cr"] != "1303.3333" {
		t.Fatalf("journal report: %v", report)
	}
	if lines := docs[0].(obj)["lines"].([]any); len(lines) != 2 || lines[0].(obj)["account_name"] == "" {
		t.Fatalf("journal lines: %v", docs[0])
	}
	page := f.call(f.viewer, "finance/journal-report?limit=1&offset=1&period_id="+f.first, nil, 200)["item"].(obj)
	if len(page["rows"].([]any)) != 1 || page["row_count"] != float64(2) {
		t.Fatalf("journal page: %v", page)
	}
	f.call(f.viewer, "finance/account-ledger?period_id="+f.first, nil, 422)
	f.call(f.foreign, "finance/account-ledger?period_id="+f.first+"&account_id="+accum, nil, 404)
	f.call(f.foreign, "finance/journal-report?period_id="+f.first, nil, 404)
}
