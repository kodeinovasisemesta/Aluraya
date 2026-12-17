package emr

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

func TestProcedureTariffsUsePerformedClassAndConfirmedContract(t *testing.T) {
	ctx := context.Background()
	p := identityapi.Principal{FacilityID: "facility"}
	at := time.Date(2026, 1, 10, 11, 0, 0, 0, time.UTC)
	row := OutpatientProcedure{EncounterID: "episode", Code: "procedure", OccurredAt: at}
	payer, contract, original, moved := "payer", "contract", "original", "after-transfer"
	ref := frontdeskapi.ProcedureCoverage{PricingStatus: "pending_contract", GuarantorID: &payer, ServiceClassID: &original}
	lookups, prices := 0, 0
	ports := ProcedurePorts{
		Coverage: func(_ context.Context, _ *gorm.DB, facility, episode string, when time.Time) (frontdeskapi.ProcedureCoverage, error) {
			lookups++
			if facility != p.FacilityID || episode != row.EncounterID || !when.Equal(at) {
				t.Fatal("wrong lookup context")
			}
			return ref, nil
		},
		Tariffs: func(_ context.Context, _ *gorm.DB, facility, code string, when time.Time, c, k *string) ([]json.RawMessage, error) {
			prices++
			if !at.Equal(when) || facility != p.FacilityID || code != row.Code || c == nil || *c != contract || k == nil || *k != original {
				t.Fatal("wrong tariff context")
			}
			return []json.RawMessage{json.RawMessage(`{"id":"tariff"}`)}, nil
		},
	}
	items, pending, err := listProcedureTariffs(ctx, nil, p, ports, row)
	if err != nil || len(items) != 0 || pending.Priced() || prices != 0 {
		t.Fatalf("pending contract priced: %v", err)
	}
	row.CoverageSnapshot, err = json.Marshal(pending)
	if err != nil {
		t.Fatal(err)
	}
	ref.PricingStatus, ref.ContractID, ref.ServiceClassID = "contract_reference", &contract, &moved
	items, confirmed, err := listProcedureTariffs(ctx, nil, p, ports, row)
	if err != nil || len(items) != 1 || !confirmed.Priced() || prices != 1 {
		t.Fatalf("confirmed contract unavailable: %v", err)
	}
	wrong := "another"
	ref.GuarantorID = &wrong
	if _, _, err = listProcedureTariffs(ctx, nil, p, ports, row); err == nil || prices != 1 {
		t.Fatal("payer mismatch accepted")
	}
	row.CoverageSnapshot, err = json.Marshal(confirmed)
	if err != nil {
		t.Fatal(err)
	}
	items, _, err = listProcedureTariffs(ctx, nil, p, ports, row)
	if err != nil || len(items) != 1 || prices != 2 || lookups != 3 {
		t.Fatalf("frozen references lost: %v", err)
	}
}
