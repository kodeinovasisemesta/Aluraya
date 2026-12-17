package finance

import "testing"

func TestClosingReadiness(t *testing.T) {
	current := bookSummary{Native: true, Ended: true}
	if len(current.blockers(false)) != 0 {
		t.Error("empty past period is eligible")
	}
	current.Unposted = 1
	current.PendingSuppliers = 1
	current.PendingPayroll = 1
	current.PendingReversals = 1
	current.MissingJournals = 1
	current.PendingAssets = 1
	current.PendingPurchaseReceipts = 1
	current.DepreciationDue = 1
	if len(current.blockers(false)) != 8 {
		t.Error("show all outstanding work together")
	}
	if len(current.blockers(true)) != 0 {
		t.Error("new pending work must not deadlock a reopening")
	}
	current.OtherPeriods = 1
	current.Native = false
	current.Ended = false
	if len(current.blockers(false)) != 11 || len(current.blockers(true)) != 2 {
		t.Error("calendar and owner checks")
	}
}

func TestPeriodCloseCalendar(t *testing.T) {
	type obj = stockJSON
	f := newStockHTTP(t)
	const reason = "Pemeriksaan kalender uji"
	f.approve("gl-owner", obj{"mode": "native", "reason": reason, "evidence_ref": "SYN-BOOK"})
	plan := func(code, first, last string) obj {
		return obj{"code": code, "name": "Simulasi " + code, "start_date": first, "end_date": last}
	}
	const base = "finance/periods/"
	jan := base + f.approve("periods", plan("JAN", "2024-01-01", "2024-01-31"))["id"].(string)
	feb := base + f.approve("periods", plan("FEB", "2024-02-01", "2024-02-29"))["id"].(string)
	payload := func(path string) obj {
		t.Helper()
		review := f.call(f.viewer, path+"/book-check", nil, 200)["item"].(obj)
		return obj{"reason": reason, "check_hash": review["check_hash"], "version": review["period"].(obj)["version"]}
	}
	f.call(f.foreign, jan+"/book-check", nil, 404)
	f.call(f.foreign, jan+"/close-request", payload(jan), 404)
	f.call(f.viewer, jan+"/close-request", payload(jan), 403)
	f.call(f.maker, feb+"/close-request", payload(feb), 409)
	f.call(f.admin, jan+"/close-request", payload(jan), 200)
	f.call(f.admin, jan+"/close-approve", payload(jan), 403)
	f.call(f.reviewer, jan+"/cancel", obj{"version": 4, "reason": reason}, 409)
	f.call(f.reviewer, jan+"/close-approve", payload(jan), 200)
	f.call(f.maker, feb+"/close-request", payload(feb), 200)
	f.call(f.reviewer, feb+"/close-approve", payload(feb), 200)
	f.call(f.maker, jan+"/reopen-request", payload(jan), 409)
	f.call(f.reviewer, feb+"/cancel", obj{"version": 5, "reason": reason}, 409)
	for _, body := range []obj{plan("OVERLAP", "2024-01-31", "2024-02-15"), plan("EARLIER", "2023-12-01", "2023-12-31")} {
		row := f.call(f.maker, "finance/periods", body, 201)["item"].(obj)
		path := base + row["id"].(string)
		f.call(f.maker, path+"/submit", obj{"version": 1}, 200)
		f.call(f.reviewer, path+"/approve", obj{"version": 2}, 409)
	}
	for _, path := range []string{feb, jan} {
		f.call(f.maker, path+"/reopen-request", payload(path), 200)
		f.call(f.reviewer, path+"/reopen-approve", payload(path), 200)
		if p := f.call(f.viewer, path, nil, 200)["item"].(obj); p["status"] != "open" || p["book_requested_by"] != nil {
			t.Fatalf("expected reopened period, got %v", p["status"])
		}
	}
}
