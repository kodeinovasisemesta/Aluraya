package frontdesk

import (
	"encoding/json"
	"testing"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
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

func TestEpisodeBaseTariffOnlySelfPayEmergencyWithoutClass(t *testing.T) {
	self := frontdeskapi.ProcedureCoverage{PricingStatus: "self_pay"}
	igd := Episode{Kind: "emergency", Status: "active", AdministrativeStatus: "open"}
	if !allowEpisodeBaseTariff(igd, self) {
		t.Fatal("self-pay IGD patient should be eligible")
	}
	id := "11111111-1111-4111-8111-111111111111"
	withClass := igd
	withClass.ServiceClassID = &id
	inpatient := igd
	inpatient.Kind = "inpatient"
	cancelled := igd
	cancelled.Status = "cancelled"
	closed := igd
	closed.AdministrativeStatus = "cancelled"
	for name, v := range map[string]Episode{"class": withClass, "inpatient": inpatient, "cancelled": cancelled, "admin cancelled": closed} {
		if allowEpisodeBaseTariff(v, self) {
			t.Fatalf("unexpected default for %s", name)
		}
	}
	for name, ref := range map[string]frontdeskapi.ProcedureCoverage{
		"pending":  {PricingStatus: "pending_contract"},
		"contract": {PricingStatus: "contract_reference", GuarantorID: &id, ContractID: &id},
		"payer":    {PricingStatus: "self_pay", GuarantorID: &id},
		"class":    {PricingStatus: "self_pay", ServiceClassID: &id},
		"empty":    {},
	} {
		if allowEpisodeBaseTariff(igd, ref) {
			t.Fatalf("unexpected default for coverage %s", name)
		}
	}
}
