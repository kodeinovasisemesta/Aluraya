package supply

import (
	"testing"

	"aluraya/backend/internal/platform/decimal"
)

func TestPurchaseAmountRequiresExactLineAndDeliveryTotals(t *testing.T) {
	for _, tc := range []struct{ qty, price, want string }{
		{"2.5", "12.5", "31.2500"},
		{"1.2", "12.5", "15.0000"},
		{"1.3", "12.5", "16.2500"},
		{"0.0001", "9999999999999999", "999999999999.9999"},
		{"0.0001", "1.5", ""}, // rounded receipt components would overstate the PO total
		{"9999999999999999.9999", "1.0001", ""},
		{"-1", "-1", ""},
		{"0", "5", ""},
		{"1", "0", ""},
	} {
		got, err := purchaseAmount(decimal.MustParse(tc.qty), decimal.MustParse(tc.price))
		if tc.want == "" {
			if err == nil {
				t.Errorf("invalid purchase %s x %s accepted as %s", tc.qty, tc.price, got)
			}
		} else if err != nil || got.String() != tc.want {
			t.Errorf("%s x %s got %s (%v), want %s", tc.qty, tc.price, got, err, tc.want)
		}
	}
}
