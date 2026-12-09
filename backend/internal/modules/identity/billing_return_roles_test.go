package identity

import "testing"

func TestBillingReturnRolesLeastPrivilege(t *testing.T) {
	for _, tc := range []struct{ role, allowed, denied string }{
		{"billing_return_maker", "billing.return_credit.write", "billing.return_credit.review"},
		{"billing_return_reviewer", "billing.return_credit.review", "billing.return_credit.write"},
	} {
		if !roleValid(tc.role) || !roleRequiresMFA(tc.role) {
			t.Fatalf("%s must be valid and MFA-protected", tc.role)
		}
		p := Principal{Role: tc.role}
		if !hasPermission(p, "billing.read") || !hasPermission(p, tc.allowed) || hasPermission(p, tc.denied) {
			t.Fatalf("incorrect separation for %s", tc.role)
		}
		for _, denied := range []string{"billing.write", "billing.review", "finance.read", "mpi.read", "pharmacy.dispensing.read", "emr.read", "identity.users.read", "scope.read"} {
			if hasPermission(p, denied) {
				t.Fatalf("%s unexpectedly grants %s", tc.role, denied)
			}
		}
		if len(permissions(tc.role)) != 2 {
			t.Fatalf("%s unexpectedly has extra permissions", tc.role)
		}
	}
}
