package identity

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestSupplySystemRolesAreScoped(t *testing.T) {
	for role, action := range map[string]string{"supply_maker": "write", "supply_reviewer": "review"} {
		builtIn := Role{Code: role, BaseRole: role, System: true, Active: true}
		want := []string{"supply.read", "supply." + action, "supply.procurement.read", "supply.procurement." + action}
		if !roleValid(role) || !slices.Equal(rolePermissionList(builtIn), want) {
			t.Fatalf("unexpected permissions for %s: %v", role, rolePermissionList(builtIn))
		}
		narrowed := effectivePermissions(builtIn, User{Permissions: json.RawMessage(`["supply.read","finance.read","identity.users.write"]`)})
		if !slices.Equal(narrowed, []string{"supply.read"}) {
			t.Fatalf("permissions escaped role: %v", narrowed)
		}
		for _, enabled := range []bool{false, true} {
			s := &Service{cfg: testConfig()}
			s.cfg.RequireAdminMFA = enabled
			if s.requiresPrincipalMFA(Principal{Role: role}) != enabled {
				t.Fatalf("unexpected procurement MFA when REQUIRE_ADMIN_MFA=%v", enabled)
			}
		}
	}
	for _, role := range []string{"finance_maker", "finance_reviewer", "finance_poster", "clinician", "viewer", "billing_cashier"} {
		for _, perm := range []string{"supply.procurement.read", "supply.procurement.write", "supply.procurement.review"} {
			if (Principal{Role: role}).HasPermission(perm) {
				t.Fatalf("unexpected %s for %s", perm, role)
			}
		}
	}
}

func TestEquipmentRoleSeparation(t *testing.T) {
	for role, action := range map[string]string{"ipsrs_technician": "write", "ipsrs_reviewer": "review"} {
		builtin := Role{Code: role, BaseRole: role, System: true, Active: true}
		if !roleValid(role) || !roleRequiresMFA(role) || !slices.Equal(rolePermissionList(builtin), []string{"supply.read", "supply.equipment.read", "supply.equipment." + action}) {
			t.Fatalf("incorrect IPSRS privileges %s: %v", role, rolePermissionList(builtin))
		}
	}
	for _, role := range []string{"supply_maker", "supply_reviewer", "finance_maker", "finance_viewer", "clinician"} {
		if (Principal{Role: role}).HasPermission("supply.equipment.write") || (Principal{Role: role}).HasPermission("supply.equipment.review") {
			t.Fatalf("%s gained IPSRS write", role)
		}
	}
}
