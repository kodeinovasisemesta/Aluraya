package revenue

import "testing"

func TestProcedureSourceMapsOwnersToTariffKind(t *testing.T) {
	cases := map[string][3]string{
		"":                       {"procedure", "performed_procedure", "outpatient-procedure"},
		"care.procedure":         {"procedure", "performed_procedure", "outpatient-procedure"},
		"care.nursing_procedure": {"procedure", "performed_procedure", "nursing-procedure"},
		"care.consumable_use":    {"consumable", "used_consumable", "nursing-consumable"},
	}
	for domain, want := range cases {
		kind, event, component, ok := procedureSource(domain)
		if !ok || kind != want[0] || event != want[1] || component != want[2] || chargeKinds[event] != kind {
			t.Fatalf("%q → %s %s %s %v", domain, kind, event, component, ok)
		}
	}
	if _, _, _, ok := procedureSource("pharmacy.dispensing"); ok {
		t.Fatal("unknown source accepted")
	}
	if !kindValid("consumable") || kindValid("bhp") {
		t.Fatal("consumable tariff kind not recognised")
	}
}
