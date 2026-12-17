package finance

import (
	"testing"
	"time"
)

// Called by the People-to-ledger scenario after People has approved a real
// payroll calculation. The Finance fixture has a distinct maker and reviewer.
func testPayrollTreasury(t *testing.T, f stockHTTP, runID string) {
	t.Helper()
	type obj = stockJSON
	const base = "finance/payroll"
	const proof = "Bukti sintetis penggajian"
	id, call, approve := f.id, f.call, f.approve
	maker, reviewer, viewer := f.maker, f.reviewer, f.viewer
	poster := f.user(f.fac, "finance_poster", true)
	path := base + "/" + runID
	check := func(row, want obj) {
		t.Helper()
		for k, v := range want {
			if row[k] != v {
				t.Fatalf("%s: want %v, got %v", k, v, row)
			}
		}
	}
	list := func(url string, n int) []any {
		t.Helper()
		items := call(viewer, url, nil, 200)["items"].([]any)
		if len(items) != n {
			t.Fatalf("%s expected %d, got %v", url, n, items)
		}
		return items
	}
	initial := list(base+"?run_id="+runID, 1)[0].(obj)
	check(initial, obj{"id": runID, "status": "accrual_due", "version": float64(0), "can_submit": false, "can_review": false,
		"staff_id": nil, "staff_name": nil, "employee_code": nil, "lines": nil, "created_by": nil, "approved_by": nil})
	if len(call(f.foreign, base+"?run_id="+runID, nil, 200)["items"].([]any)) > 0 {
		t.Fatal("foreign payroll visible")
	}
	start, end := initial["period_start"].(string), initial["period_end"].(string)
	gross, net, retained := initial["gross"].(string), initial["net"].(string), initial["deductions"].(string)
	date := time.Now().In(time.FixedZone("WIB", 7*3600)).Format(time.DateOnly)
	approve("gl-owner", obj{"mode": "native", "reason": proof, "evidence_ref": "SYN-OWNER"})
	period := approve("periods", obj{"code": "PAY_PERIOD", "name": "Synthetic payroll period", "start_date": start, "end_date": date})["id"].(string)
	pending := func(n int) {
		t.Helper()
		data := call(viewer, "finance/periods/"+period+"/book-check", nil, 200)["item"].(obj)
		check(data["summary"].(obj), obj{"pending_payroll": float64(n)})
	}
	pending(1)
	for _, a := range [][3]string{{"GROSS", "expense", "debit"}, {"SALARY", "liability", "credit"}, {"WITHHELD", "liability", "credit"}, {"PAYBANK", "asset", "debit"}} {
		f.accounts[a[0]] = approve("accounts", obj{"code": a[0], "name": "Synthetic " + a[0], "category": a[1], "normal_balance": a[2]})["id"].(string)
	}
	post := func(row obj, kind, amount, dr, cr, day string) {
		t.Helper()
		source := row["settlement_id"].(string)
		d := call(viewer, "finance/settlements/"+source, nil, 200)["item"].(obj)
		check(d, obj{"kind": "payroll_" + kind, "method": "internal", "party": "facility", "amount": amount, "source_id": row["id"]})
		check(d["mapping_snapshot"].(obj), obj{"run_id": runID, "accounting_date": day, "staff_id": nil})
		lines := d["lines"].([]any)
		check(lines[0].(obj), obj{"account_code": dr, "dr": amount, "cr": "0.0000"})
		check(lines[1].(obj), obj{"account_code": cr, "dr": "0.0000", "cr": net})
		if kind == "accrual" && retained != "0.0000" {
			if len(lines) != 3 {
				t.Fatal("missing withheld liability")
			}
			check(lines[2].(obj), obj{"account_code": "WITHHELD", "cr": retained})
		} else if len(lines) != 2 {
			t.Fatal("unexpected posting lines")
		}
		journal := func(date string) obj {
			return obj{"source_kind": "settlement", "source_id": source, "period_id": period, "accounting_date": date, "reason": proof, "evidence_ref": "SYN-PAYROLL", "idempotency_key": id()}
		}
		call(maker, "finance/journals", journal(start), 409)
		doc := approve("journals", journal(day))
		posted := call(poster, "finance/journals/"+doc["id"].(string)+"/post", obj{"version": doc["version"], "request_key": id()}, 200)
		call(maker, "finance/reversal-proposals", obj{"entry_id": posted["entry_id"], "period_id": period, "accounting_date": day, "reason": proof, "evidence_ref": "SYN-REVERSE", "idempotency_key": id()}, 409)
	}
	submit := func() obj {
		o := obj{"version": 0, "request_key": id(), "expense_account": "GROSS", "payable_account": "SALARY", "evidence_ref": proof}
		if retained != "0.0000" {
			o["deduction_account"] = "WITHHELD"
		}
		return o
	}
	review := func(version int) obj { return obj{"version": version, "request_key": id(), "review_ref": proof} }
	call(f.foreign, path+"/accrue", submit(), 404)
	call(viewer, path+"/accrue", submit(), 403)
	noMFA := f.user(f.fac, "finance_maker", false)
	call(noMFA, base, nil, 403)
	call(noMFA, path+"/funds", nil, 403)
	call(noMFA, path+"/accrue", submit(), 403)
	invalid := submit()
	invalid["expense_account"] = "DRUG"
	call(maker, path+"/accrue", invalid, 409)
	create := submit()
	check(call(f.admin, path+"/accrue", create, 200)["item"].(obj), obj{"status": "accrual_submitted", "can_review": false})
	check(call(f.admin, path+"/accrue", create, 200), obj{"replayed": true})
	create["evidence_ref"] = "Bukti yang berbeda"
	call(f.admin, path+"/accrue", create, 409)
	call(f.admin, path+"/approve", review(1), 403)
	decision := review(1)
	approved := call(reviewer, path+"/approve", decision, 200)["item"].(obj)
	check(approved, obj{"status": "accrual_approved"})
	check(call(reviewer, path+"/approve", decision, 200), obj{"replayed": true})
	call(maker, path+"/accrue", submit(), 409)
	pay := func(version int, statement any) obj {
		return obj{"version": version, "request_key": id(), "statement_id": statement, "evidence_ref": proof}
	}
	call(maker, path+"/pay", pay(2, id()), 409)
	pending(1)
	post(approved["accrual"].(obj), "accrual", gross, "GROSS", "SALARY", end)
	pending(0)
	check(list(base+"?run_id="+runID, 1)[0].(obj), obj{"status": "payment_due"})
	call(reviewer, "finance/accounts/"+f.accounts["SALARY"]+"/retire", obj{"version": 3, "reason": proof}, 409)
	bank := approve("cash-bank-accounts", obj{"kind": "bank", "code": "PAYBANK", "name": "Rekening gaji uji", "coa_account_id": f.accounts["PAYBANK"], "opening_date": start, "opening_amount": net, "opening_evidence": "SYN-OPENING", "request_key": id(), "bank_name": "Bank sintetis", "account_last4": "8787"})["id"].(string)
	bankPath := "cash-bank-accounts/" + bank
	approve(bankPath+"/cutoff", obj{"cutoff_at": start + "T00:00:00+07:00", "evidence_ref": "SYN-CUTOFF", "request_key": id()})
	statement := func(ref, amount string) obj {
		return approve(bankPath+"/statement-lines", obj{"reference": ref, "direction": "out", "booked_date": date, "binding_kind": "none", "amount": amount, "evidence_ref": "SYN-STATEMENT", "request_key": id()})
	}
	wrong := statement("SYN-OTHER", "987654321")
	call(maker, path+"/pay", pay(2, wrong["id"]), 409)
	line := statement("SYN-PAY-01", net)
	statementID := line["id"].(string)
	check(list(path+"/funds?q=SYN-PAY", 1)[0].(obj), obj{"statement_id": statementID, "amount": net})
	reconcile := func(status string, settlement any) {
		t.Helper()
		row := list("finance/"+bankPath+"/reconciliation-worklist?status=payroll_"+status, 1)[0].(obj)
		check(row, obj{"statement_id": statementID, "settlement_id": settlement})
		if settlement != nil {
			check(row, obj{"source_valid": true})
		}
		check(call(viewer, "finance/"+bankPath+"/statement-lines/"+statementID, nil, 200)["item"].(obj), obj{"payroll_status": status})
	}
	check(call(maker, path+"/pay", pay(2, statementID), 200)["item"].(obj), obj{"status": "payment_submitted"})
	pending(1)
	list("finance/supplier-documents/funds?q=SYN-PAY", 0)
	reconcile("submitted", nil)
	call(reviewer, path+"/return", review(3), 200)
	list("finance/supplier-documents/funds?q=SYN-PAY", 1)
	pending(0)
	call(maker, path+"/pay", pay(4, statementID), 200)
	call(maker, path+"/pay", pay(4, statementID), 409)
	decision = review(5)
	paid := call(reviewer, path+"/approve", decision, 200)["item"].(obj)["payment"].(obj)
	check(call(reviewer, path+"/approve", decision, 200), obj{"replayed": true})
	call(maker, path+"/pay", pay(6, statementID), 409)
	reconcile("approved", paid["settlement_id"])
	call(f.user(f.fac, "finance_reviewer", true), "finance/"+bankPath+"/statement-lines/"+statementID+"/void", obj{"version": line["version"], "reason": proof}, 409)
	position := func(applied, balance string) {
		t.Helper()
		pos := call(viewer, "finance/"+bankPath+"/coverage", nil, 200)["position"].(obj)
		check(pos, obj{"approved_payroll_payments": net, "applied_payroll_payments": applied, "linked_balance": balance})
	}
	position("0.0000", net)
	post(paid, "payment", net, "SALARY", "PAYBANK", date)
	pending(0)
	position(net, "0.0000")
	check(list(base+"?statement_id="+statementID, 1)[0].(obj), obj{"status": "paid"})
	check(list("finance/"+bankPath+"/activity", 1)[0].(obj), obj{"kind": "payroll_payment", "journal_status": "posted"})
	check(call(viewer, "finance/cash-flow?period_id="+period, nil, 200)["item"].(obj), obj{"document_count": float64(1), "unclassified_count": float64(0)})
	var n int64
	f.must(f.db.Table("finance.native_ledger_entries").Where("facility_id=?", f.fac).Count(&n).Error)
	if n != 2 {
		t.Fatalf("expected 2 payroll postings, got %d", n)
	}
}
