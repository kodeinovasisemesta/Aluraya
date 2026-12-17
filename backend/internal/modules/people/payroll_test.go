package people

import (
	"testing"
	"time"
)

func TestPayrollWholeRupiah(t *testing.T) {
	hours := PayAttendance{StaffID: "a", PaidMinutes: 480, OvertimeMinutes: 45}
	base := payrollEntry{"a", PayParts{"1000000", "500", "1000", "50000", "med-12", "20000"}}
	x := base
	g, c, e := x.calculate(hours)
	if e != nil || g != 1335000 || c != 20000 || x.ServiceRef != "MED-12" {
		t.Fatalf("gross=%d deduction=%d err=%v", g, c, e)
	}
	for _, modify := range []func(*payrollEntry){
		func(x *payrollEntry) { x.BasePay = "-1" },
		func(x *payrollEntry) { x.ServiceRef = "" },
		func(x *payrollEntry) { x.OvertimeRate = "10.5" },
		func(x *payrollEntry) { x.MinuteRate = "9999999999999999" },
		func(x *payrollEntry) { x.ServiceFee = "0" },
		func(x *payrollEntry) { x.Deductions = "1335000" },
	} {
		x = base
		modify(&x)
		if _, _, err := x.calculate(hours); err == nil {
			t.Error("invalid payroll accepted")
		}
	}
	second := base
	second.StaffID = "b"
	second.ServiceRef = "MED-12"
	inputs := []PayAttendance{hours, {StaffID: "b"}}
	for _, list := range [][]payrollEntry{{base}, {base, base}, {base, second}} {
		if _, _, _, err := buildPayRows(inputs, list); err == nil {
			t.Error("incomplete, duplicate employee or repeated service accepted")
		}
	}
}
func TestPayrollCalendarWIB(t *testing.T) {
	boundary := time.Date(2026, 12, 31, 17, 0, 0, 0, time.UTC)
	if _, err := payPeriod("2026-12", boundary.Add(-time.Second)); err == nil {
		t.Fatal("admitted open month")
	}
	if v, err := payPeriod("2026-12", boundary); err != nil || v != "2026-12-01" {
		t.Fatal("WIB month end rejected")
	}
	for _, v := range []string{"2026-00", "2026-13", "2027-01", "2027-1", "2026-10-11"} {
		if _, err := payPeriod(v, boundary); err == nil {
			t.Fatal("invalid payroll period")
		}
	}
}
