package finance

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm/schema"
)

func TestNativeLedgerMovementEmbeddedFieldsMapped(t *testing.T) {
	for _, value := range []any{&movementAccount{}, &struct {
		MovementCounts
		MovementAmounts
	}{}} {
		parsed, err := schema.Parse(value, &sync.Map{}, schema.NamingStrategy{})
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"original_dr", "original_cr", "reversal_dr", "reversal_cr", "total_dr", "total_cr"} {
			if parsed.LookUpField(name) == nil {
				t.Errorf("%T missing SQL field %s", value, name)
			}
		}
	}
	payload, err := json.Marshal(movementAccount{MovementAmounts: MovementAmounts{OriginalDR: "0.0001", TotalCR: "9007199254740999.9999"}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(payload), `"original_dr":"0.0001"`) || !strings.Contains(string(payload), `"total_cr":"9007199254740999.9999"`) {
		t.Fatalf("decimal fields not retained: %s", payload)
	}
}

func TestLedgerMovementCTEUsesOnlyScopeBindMarkers(t *testing.T) {
	if got := strings.Count(ledgerMovementCTE, "?"); got != 2 {
		t.Fatalf("unexpected bind marker in movement CTE: got %d, want 2", got)
	}
}
