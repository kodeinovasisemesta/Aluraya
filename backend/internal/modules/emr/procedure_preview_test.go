package emr

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"gorm.io/gorm"
)

func TestProcedurePreviewOnlyOneConfirmedCandidate(t *testing.T) {
	ctx := context.Background()
	p := identityapi.Principal{FacilityID: emrID()}
	row := OutpatientProcedure{OrderID: emrID(), OriginalPatientID: emrID(), Code: "SYN_CONSULT", Quantity: "2.0000", OccurredAt: time.Now().UTC()}
	payer, contract, classID := emrID(), emrID(), emrID()
	covered := frontdeskapi.ProcedureCoverage{PricingStatus: "contract_reference", GuarantorID: &payer, ContractID: &contract, ServiceClassID: &classID}
	self := frontdeskapi.ProcedureCoverage{PricingStatus: "self_pay"}
	tariff := emrID()
	one := json.RawMessage(`{"id":"` + tariff + `"}`)
	unique := []json.RawMessage{one}
	for _, tc := range []struct {
		name, kind string
		coverage   frontdeskapi.ProcedureCoverage
		items      []json.RawMessage
		expect     bool
	}{
		{"self", "outpatient", self, unique, true},
		{"contract", "outpatient", covered, unique, true},
		{"no rate", "outpatient", self, nil, false},
		{"ambiguous", "outpatient", covered, []json.RawMessage{one, one}, false},
		{"pending coverage", "outpatient", frontdeskapi.ProcedureCoverage{PricingStatus: "pending_contract"}, unique, false},
		{"missing payer", "outpatient", frontdeskapi.ProcedureCoverage{PricingStatus: "contract_reference", ContractID: &contract}, unique, false},
		{"emergency", "emergency", self, unique, true},
		{"inpatient", "inpatient", covered, unique, true},
		{"inpatient ambiguous", "inpatient", covered, []json.RawMessage{one, one}, false},
		{"unknown kind", "daycare", self, unique, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			ports := ProcedurePorts{Preview: func(_ context.Context, _ *gorm.DB, facility string, in revenueapi.ProcedureCharge) (*revenueapi.ProcedureTariffPreview, error) {
				calls++
				if facility != p.FacilityID || in.OrderID != row.OrderID || in.PatientID != row.OriginalPatientID || in.ServiceCode != row.Code || in.Quantity != row.Quantity || !in.OccurredAt.Equal(row.OccurredAt) || in.TariffID != tariff ||
					in.GuarantorID != tc.coverage.GuarantorID || in.ContractID != tc.coverage.ContractID || in.ServiceClassID != tc.coverage.ServiceClassID {
					t.Fatal("unexpected pricing context")
				}
				return &revenueapi.ProcedureTariffPreview{TariffID: tariff}, nil
			}}
			preview, err := previewOutpatientTariff(ctx, nil, p, ports, tc.kind, row, tc.coverage, tc.items)
			if err != nil || (preview != nil) != tc.expect || (calls == 1) != tc.expect {
				t.Fatalf("unexpected preview: calls=%d, error=%v", calls, err)
			}
		})
	}
}
