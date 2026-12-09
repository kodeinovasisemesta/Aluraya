package identity

import "testing"

func TestInvoiceVoidReviewerPermissionsAndMFA(t *testing.T) {
	role := "billing_invoice_void_reviewer"
	if !roleValid(role) || !roleRequiresMFA(role) {
		t.Fatal("the scoped invoice void reviewer must be valid and require MFA")
	}
	p := Principal{Role: role}
	for _, permission := range []string{"billing.read", "billing.invoice_void.review"} {
		if !p.HasPermission(permission) {
			t.Fatalf("missing permission %q", permission)
		}
	}
	for _, permission := range []string{"billing.write", "billing.review", "billing.invoice_void.write", "billing.invoice.write", "billing.return_credit.review", "billing.shift.review", "mpi.read", "pharmacy.dispensing.read", "identity.users.write"} {
		if p.HasPermission(permission) {
			t.Fatalf("unexpected permission %q", permission)
		}
	}
	if len(permissions(role)) != 2 {
		t.Fatalf("unexpected reviewer permissions: %v", permissions(role))
	}
}
