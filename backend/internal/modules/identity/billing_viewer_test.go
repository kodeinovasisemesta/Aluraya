package identity

import "testing"

func TestBillingViewerRoleIsolation(t *testing.T) {
	if !roleValid("billing_viewer") || !roleRequiresMFA("billing_viewer") {
		t.Fatal("billing viewer must be a valid MFA-protected role")
	}
	p := Principal{Role: "billing_viewer"}
	if !hasPermission(p, "billing.read") {
		t.Fatal("billing viewer must be able to read billing")
	}
	for _, denied := range []string{"billing.write", "billing.review", "finance.read", "mpi.read", "pharmacy.dispensing.read", "emr.read", "identity.users.read", "scope.read"} {
		if hasPermission(p, denied) {
			t.Fatalf("billing viewer unexpectedly has %s", denied)
		}
	}
	if len(permissions("billing_viewer")) != 1 {
		t.Fatalf("billing viewer must receive exactly the intended read permission, got %v", permissions("billing_viewer"))
	}
	if !roleRequiresMFA("admin") || roleRequiresMFA("viewer") || roleRequiresMFA("clinician") {
		t.Fatal("existing MFA role policy changed")
	}
}
