package identity

import (
	"encoding/json"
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

func TestFinancePostingIsDedicatedAndCanBeNarrowed(t *testing.T) {
	role := Role{Code: "finance_poster", BaseRole: "finance_poster", System: true, Active: true}
	want := []string{"finance.read", "finance.post", "finance.reverse"}
	if !roleValid(role.Code) || !reflect.DeepEqual(rolePermissionList(role), want) {
		t.Fatal("posting requires a separate system role with a minimal permission set")
	}
	for _, grant := range []string{"finance.post", "finance.reverse"} {
		if assignable(grant) {
			t.Fatalf("%s must not be assignable to a hospital role", grant)
		}
		for _, code := range []string{"admin", "finance_maker", "finance_reviewer", "finance_viewer"} {
			if (Principal{Role: code}).HasPermission(grant) {
				t.Fatalf("%s must not have %s", code, grant)
			}
		}
	}
	account := User{Permissions: json.RawMessage(`["finance.read","finance.post","finance.review"]`)}
	p := Principal{Role: role.Code, Permissions: effectivePermissions(role, account)}
	if !p.HasPermission("finance.post") || p.HasPermission("finance.reverse") || p.HasPermission("finance.review") {
		t.Fatal("poster account permission override must only narrow the role")
	}
	s := &Service{cfg: testConfig()}
	s.cfg.RequireAdminMFA = false
	if !s.requiresPrincipalMFA(p) {
		t.Fatal("poster must enroll even when local administrator MFA is optional")
	}
}

func TestCustomFinanceMFAFollowsEffectiveAccess(t *testing.T) {
	for _, base := range []string{"viewer", "clinician", "admin"} {
		role := Role{Code: "custom_finance", BaseRole: base, Active: true, Permissions: json.RawMessage(`["scope.read","finance.read","finance.write"]`)}
		account := User{Permissions: json.RawMessage(`["scope.read","finance.read"]`)}
		p := Principal{Role: base, RoleCode: role.Code, Permissions: effectivePermissions(role, account)}
		for _, enabled := range []bool{false, true} {
			s := &Service{cfg: testConfig()}
			s.cfg.RequireAdminMFA = enabled
			if !p.HasPermission("finance.read") || p.HasPermission("finance.write") || s.mePayload(p)["mfa_setup_required"] != true {
				t.Fatalf("incorrect effective Finance access for %s, admin MFA %v", base, enabled)
			}
			narrow := p
			narrow.Permissions = effectivePermissions(role, User{Permissions: json.RawMessage(`["scope.read"]`)})
			if narrow.HasPermission("finance.read") || s.requiresPrincipalMFA(narrow) != (base == "admin" && enabled) {
				t.Fatalf("revoked finance access must leave only the base MFA policy for %s", base)
			}
		}
	}
}
