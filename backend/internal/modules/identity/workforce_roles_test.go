package identity

import "testing"

func TestWorkforceSeparation(t *testing.T) {
	s := &Service{cfg: testConfig()}
	s.cfg.RequireAdminMFA = false
	s.cfg.LocalDemoPasswordOnly = true
	for _, role := range []string{"admin", "clinician", "hr_maker", "hr_reviewer", "payroll_maker", "payroll_reviewer", "finance_maker", "finance_reviewer", "finance_poster", "finance_viewer"} {
		p := Principal{Role: role, Email: "staff.test@aluraya.local", localDemoPasswordOnly: true}
		pay := role == "payroll_maker" || role == "payroll_reviewer"
		hr := role == "hr_maker" || role == "hr_reviewer"
		if p.HasPermission("people.payroll.read") != pay || p.HasPermission("people.attendance.read") != (hr || pay) ||
			p.HasPermission("people.payroll.write") != (role == "payroll_maker") || p.HasPermission("people.payroll.review") != (role == "payroll_reviewer") ||
			p.HasPermission("people.attendance.write") != (role == "hr_maker") || p.HasPermission("people.attendance.review") != (role == "hr_reviewer") {
			t.Errorf("workforce permission mismatch for %s", role)
		}
		if (pay || hr) && (!roleValid(role) || !s.requiresPrincipalMFA(p) || p.HasPermission("finance.write") || p.HasPermission("identity.users.write")) {
			t.Errorf("incorrect grants or MFA for %s", role)
		}
	}
}
