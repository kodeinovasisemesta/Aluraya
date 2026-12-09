package identity

import "testing"

func TestScopedCashierRoles(t *testing.T) {
	cases := []struct{ role, allowed string }{
		{"billing_cashier", "billing.cashier.write"},
		{"billing_shift_reviewer", "billing.shift.review"},
	}
	for _, tc := range cases {
		t.Run(tc.role, func(t *testing.T) {
			if !roleValid(tc.role) || !roleRequiresMFA(tc.role) {
				t.Fatal("role must be valid and require MFA")
			}
			p := Principal{Role: tc.role}
			if !hasPermission(p, "billing.read") || !hasPermission(p, tc.allowed) || len(permissions(tc.role)) != 2 {
				t.Fatalf("unexpected grants: %v", permissions(tc.role))
			}
			for _, denied := range []string{"billing.write", "billing.review", "billing.return_credit.write", "billing.return_credit.review", "finance.read", "mpi.read", "pharmacy.dispensing.read", "emr.read", "identity.users.read"} {
				if hasPermission(p, denied) {
					t.Fatalf("unexpected grant %s", denied)
				}
			}
			if tc.role == "billing_cashier" && hasPermission(p, "billing.shift.review") {
				t.Fatal("cashier cannot review a shift")
			}
			if tc.role == "billing_shift_reviewer" && hasPermission(p, "billing.cashier.write") {
				t.Fatal("reviewer cannot receive payments")
			}
		})
	}
}
