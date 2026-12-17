package identity

import "testing"

func TestInvoiceOfficerPermissionsAndMFA(t *testing.T) {
	role := "billing_invoice_officer"
	if !roleValid(role) || !roleRequiresMFA(role) {
		t.Fatal("invoice officer must be a valid role requiring MFA")
	}
	p := Principal{Role: role}
	for _, permission := range []string{"billing.read", "billing.invoice.write", "billing.invoice_void.write", "billing.procedure.charge"} {
		if !p.HasPermission(permission) {
			t.Fatalf("invoice officer missing %s", permission)
		}
	}
	for _, permission := range []string{"billing.write", "billing.review", "billing.cashier.write", "billing.return_credit.write", "mpi.read", "pharmacy.dispensing.read", "identity.users.write"} {
		if p.HasPermission(permission) {
			t.Fatalf("invoice officer must not have %s", permission)
		}
	}
	if len(permissions(role)) != 4 {
		t.Fatal("invoice officer has unexpected permissions")
	}
}
