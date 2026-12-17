package frontdesk

import (
	"encoding/json"
	"testing"
)

func TestBaseTariffEligibleOnlySelfPayOutpatient(t *testing.T) {
	visit := Encounter{EncounterKind: "outpatient", AdministrativeStatus: "registered"}
	visit.CoverageSnapshot = json.RawMessage(`{"pricing_status":"self_pay","guarantor_id":null,"contract_id":null,"service_class_id":null}`)
	if !allowBaseTariff(visit) {
		t.Fatal("uninsured outpatient should be eligible")
	}
	for _, kind := range []string{"emergency", "inpatient"} {
		episode := visit
		episode.EncounterKind = kind
		if allowBaseTariff(episode) {
			t.Fatalf("unexpected default for %s", kind)
		}
	}
	visit.AdministrativeStatus = "cancelled"
	if allowBaseTariff(visit) {
		t.Fatal("cancelled visit")
	}
	visit.AdministrativeStatus = "registered"
	for _, raw := range []string{"", `{}`, `{"pricing_status":"pending_contract"}`, `{"pricing_status":"contract_reference"}`,
		`{"pricing_status":"self_pay","guarantor_id":"payer"}`, `{"pricing_status":"self_pay","service_class_id":"class"}`, `{"pricing_status":"self_pay","contract_id":"contract"}`} {
		visit.CoverageSnapshot = json.RawMessage(raw)
		if allowBaseTariff(visit) {
			t.Fatalf("unexpected default for %v", raw)
		}
	}
}
