package finance

import (
	"strings"
	"testing"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/modules/people"
	"aluraya/backend/internal/platform/worklist"
)

// Exercise both module boundaries using synthetic accounts, the real session
// middleware, PostgreSQL grants, approvals and the registered HTTP handlers.
func TestPayrollToLedger(t *testing.T) {
	f := newStockHTTP(t)
	type obj = stockJSON
	const path = "people/payroll-runs"
	const proof = "SYN-PAYROLL-PRIVATE"
	hr, supervisor := f.user(f.fac, "hr_maker", true), f.user(f.fac, "hr_reviewer", true)
	maker, reviewer := f.user(f.fac, "payroll_maker", true), f.user(f.fac, "payroll_reviewer", true)
	task := func(who stockActor, role, key string, want bool) {
		t.Helper()
		p := identityapi.Principal{ID: who.uid, Role: role, FacilityID: f.fac, MFAEnabled: true, MFAAuthenticated: true}
		var tasks worklist.List
		f.must(people.WorkforceTasks(f.db, p, &tasks))
		f.must(JournalTasks(f.db, p, &tasks))
		for _, row := range tasks {
			if row.Key == key {
				if !want || row.Count < 1 || row.TargetID == "" {
					t.Fatalf("unexpected task %s", key)
				}
				return
			}
		}
		if want {
			t.Fatalf("no task %s", key)
		}
	}
	unit := f.id()
	f.exec("INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','FAC','Synthetic facility',?)", f.fac, f.fac, hr.uid)
	f.exec("INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'unit',?,'UNIT','Synthetic unit',?)", unit, f.fac, f.fac, hr.uid)
	now := time.Now().In(time.FixedZone("WIB", 7*3600))
	day := time.Date(now.Year(), now.Month()-1, 2, 8, 0, 0, 0, now.Location())
	period := day.Format("2006-01")
	check := func(row, want obj) {
		t.Helper()
		for k, v := range want {
			if row[k] != v {
				t.Fatalf("%s want %v got %v", k, v, row[k])
			}
		}
	}
	step := func(version int) obj {
		return obj{"version": version, "reason": proof, "evidence_ref": proof, "idempotency_key": f.id()}
	}
	schedule := func(code string, staff string) string {
		t.Helper()
		assignment := f.id()
		f.exec("INSERT INTO people.staff(id,facility_id,employee_code,name,profession,created_by,updated_by) VALUES(?,?,?,'Synthetic employee','doctor',?,?)", staff, f.fac, code, hr.uid, hr.uid)
		f.exec("INSERT INTO people.assignments(id,facility_id,unit_id,staff_id,effective_from,created_by,updated_by) VALUES(?,?,?,?,?,?,?)", assignment, f.fac, unit, staff, day.AddDate(0, -1, 0), hr.uid, hr.uid)
		b := step(0)
		b["assignment_id"], b["starts_at"], b["ends_at"] = assignment, day, day.Add(8*time.Hour)
		shift := f.call(hr, "people/shifts", b, 201)["item"].(obj)
		uri := "people/shifts/" + shift["id"].(string) + "/"
		f.call(supervisor, uri+"approve", step(1), 201)
		return uri
	}
	record := func(version, extra int) obj {
		b := step(version)
		b["attendance_status"] = "present"
		b["clock_in"], b["clock_out"] = day, day.Add(8*time.Hour+time.Duration(extra)*time.Minute)
		return b
	}
	staff1, staff2 := f.id(), f.id()
	uri, other := schedule("SYN-E01", staff1), schedule("SYN-E02", staff2)
	task(hr, "hr_maker", "attendance_enter", true)
	f.call(hr, uri+"record", record(2, 30), 201)
	task(supervisor, "hr_reviewer", "attendance_review", true)
	leave := step(2)
	leave["attendance_status"] = "leave"
	f.call(hr, other+"record", leave, 201)
	f.call(supervisor, other+"approve", step(3), 201)
	for _, unauthorized := range []stockActor{hr, supervisor, f.admin, f.maker, f.reviewer, f.viewer, f.user(f.fac, "payroll_maker", false)} {
		f.call(unauthorized, path, nil, 403)
	}
	get := func() obj { return f.call(maker, path+"/inputs?period="+period, nil, 200) }
	x := get()
	check(x["items"].([]any)[0].(obj), obj{"open_count": float64(1)})
	line1 := obj{"staff_id": staff1, "base_pay": "1000000", "minute_rate": "500", "overtime_rate": "1000", "service_fee": "50000", "service_ref": "MED-X01", "deductions": "20000"}
	line2 := obj{"staff_id": staff2, "base_pay": "500000", "minute_rate": "100", "overtime_rate": "200", "service_fee": "0", "service_ref": "", "deductions": "0"}
	b := obj{"period": period, "version": 0, "request_key": f.id(), "input_hash": x["input_hash"], "lines": []obj{line1, line2}, "evidence_ref": proof}
	f.call(maker, path, b, 409)
	f.call(supervisor, uri+"approve", step(3), 201)
	f.call(maker, path, b, 409) // stale preview
	x = get()
	check(x["items"].([]any)[0].(obj), obj{"paid_minutes": float64(480), "overtime_minutes": float64(30), "open_count": float64(0)})
	b["input_hash"] = x["input_hash"]
	draft := f.call(maker, path, b, 201)["item"].(obj)
	check(draft, obj{"status": "draft", "gross": "1820000", "net": "1800000"})
	check(f.call(maker, path, b, 200), obj{"replayed": true})
	line1["base_pay"] = "999999"
	f.call(maker, path, b, 409)
	line1["base_pay"] = "1000000"
	check(get(), obj{"locked": true})
	task(reviewer, "payroll_reviewer", "payroll_review", true)
	task(hr, "hr_maker", "payroll_review", false)
	f.call(hr, uri+"record", record(4, 45), 409)
	run := path + "/" + draft["id"].(string)
	f.call(f.user(f.id(), "payroll_maker", true), run, nil, 404)
	f.call(f.admin, run, nil, 403)
	decision := func(version any) obj { return obj{"version": version, "request_key": f.id(), "review_ref": proof} }
	f.call(maker, run+"/approve", decision(1), 403)
	f.call(reviewer, run+"/return", decision(1), 200)
	check(get(), obj{"locked": false})
	task(maker, "payroll_maker", "payroll_revise", true)
	f.call(hr, uri+"record", record(4, 45), 201)
	f.call(supervisor, uri+"approve", step(5), 201)
	b["version"], b["request_key"], b["input_hash"] = 1, f.id(), get()["input_hash"]
	second := f.call(maker, path, b, 201)["item"].(obj)
	check(second, obj{"status": "draft", "gross": "1835000", "net": "1815000"})
	old := f.call(reviewer, run, nil, 200)
	check(old["item"].(obj), obj{"status": "superseded", "gross": "1820000"})
	check(old["lines"].([]any)[0].(obj), obj{"overtime_minutes": float64(30), "service_ref": "MED-X01"})
	f.call(reviewer, run+"/approve", decision(1), 409)
	b["version"], b["request_key"] = 2, f.id()
	final := f.call(maker, path, b, 201)["item"].(obj)
	runID := final["id"].(string)
	finalPath := path + "/" + runID
	// An account linked to a beneficiary may see the decision but cannot sign it.
	beneficiary := f.user(f.fac, "payroll_reviewer", true)
	f.exec("UPDATE people.staff SET user_id=? WHERE id=?", beneficiary.uid, staff1)
	f.call(beneficiary, finalPath+"/approve", decision(3), 403)
	approve := decision(3)
	check(f.call(reviewer, finalPath+"/approve", approve, 200)["item"].(obj), obj{"status": "approved", "net": "1815000"})
	check(f.call(reviewer, finalPath+"/approve", approve, 200), obj{"replayed": true})
	f.call(reviewer, finalPath+"/approve", decision(3), 409)
	f.call(hr, uri+"record", record(6, 60), 409)
	b["version"], b["request_key"] = 3, f.id()
	f.call(maker, path, b, 409)
	res := f.send(reviewer, finalPath, nil)
	if !strings.Contains(res.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("payslip must not be cached")
	}
	check(f.response(finalPath, res, 200)["lines"].([]any)[0].(obj), obj{"net": "1315000", "overtime_minutes": float64(45), "service_fee": "50000", "minute_rate": "500"})
	var payloads []string
	f.must(f.db.Raw("SELECT payload::text FROM platform.outbox_events WHERE facility_id=? AND kind='people.payroll_posted.v1'", f.fac).Scan(&payloads).Error)
	if len(payloads) != 1 || strings.Contains(payloads[0], proof) || strings.Contains(payloads[0], staff1) || strings.Contains(payloads[0], "1815000") {
		t.Fatal("invalid payroll event")
	}
	var n int
	f.must(f.db.Raw("SELECT count(*) FROM people.payroll_payables WHERE facility_id=?", f.fac).Scan(&n).Error)
	if n != 1 {
		t.Fatal("duplicate payable")
	}
	task(f.maker, "finance_maker", "payroll_finance_prepare", true)
	task(reviewer, "payroll_reviewer", "payroll_review", false)
	testPayrollTreasury(t, f, runID)
	task(f.maker, "finance_maker", "payroll_finance_prepare", false)
}
