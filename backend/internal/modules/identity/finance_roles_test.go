package identity

import (
	"reflect"
	"testing"
)

func TestFinanceRolesLeastPrivilegeAndMFA(t *testing.T) {
	cases := []struct {
		role string
		want []string
	}{
		{"finance_viewer", []string{"finance.read"}},
		{"finance_maker", []string{"finance.read", "finance.write"}},
		{"finance_reviewer", []string{"finance.read", "finance.review", "finance.account.retire"}},
	}
	for _, tc := range cases {
		t.Run(tc.role, func(t *testing.T) {
			if !roleValid(tc.role) || !roleRequiresMFA(tc.role) {
				t.Fatalf("role must be valid and require MFA: %s", tc.role)
			}
			if got := permissions(tc.role); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("unexpected permissions: %v", got)
			}
			for _, denied := range []string{"identity.users.read", "identity.users.write", "billing.read", "billing.write", "mpi.read", "revenue.read", "emr.read", "clinical.privilege.check", "finance.post"} {
				if (Principal{Role: tc.role}).HasPermission(denied) {
					t.Fatalf("unexpected privilege %s", denied)
				}
			}
			for _, configured := range []bool{false, true} {
				cfg := testConfig()
				cfg.RequireAdminMFA = configured
				s := &Service{cfg: cfg}
				if !s.requiresMFA(tc.role) {
					t.Fatalf("MFA bypass with REQUIRE_ADMIN_MFA=%v", configured)
				}
				p := Principal{Role: tc.role}
				if s.mePayload(p)["mfa_setup_required"] != true {
					t.Fatalf("setup not required with REQUIRE_ADMIN_MFA=%v", configured)
				}
				p.MFAAuthenticated = true
				if s.mePayload(p)["mfa_setup_required"] != false {
					t.Fatal("authenticated MFA session still requires setup")
				}
			}
		})
	}
	p := Principal{Role: "finance_maker"}
	if p.HasPermission("finance.review") || p.HasPermission("finance.account.retire") {
		t.Fatal("maker must not review or retire")
	}
	p = Principal{Role: "finance_reviewer"}
	if p.HasPermission("finance.write") || !p.HasPermission("finance.account.retire") {
		t.Fatal("reviewer permissions are incorrect")
	}
	if !(Principal{Role: "admin"}).HasPermission("finance.account.retire") {
		t.Fatal("existing admin must retain retire")
	}
}

func TestExistingRoleMFAPolicyIsUnchanged(t *testing.T) {
	s := &Service{cfg: testConfig()}
	s.cfg.RequireAdminMFA = false
	for _, role := range []string{"admin", "billing_viewer", "billing_return_maker", "viewer", "clinician"} {
		if s.requiresMFA(role) {
			t.Fatalf("existing role %s behavior changed when configuration disabled", role)
		}
	}
	s.cfg.RequireAdminMFA = true
	for _, role := range []string{"admin", "billing_viewer", "billing_return_maker"} {
		if !s.requiresMFA(role) {
			t.Fatalf("existing role %s must follow configured MFA", role)
		}
	}
	for _, role := range []string{"viewer", "clinician"} {
		if s.requiresMFA(role) {
			t.Fatalf("existing role %s must retain behavior", role)
		}
	}
}
