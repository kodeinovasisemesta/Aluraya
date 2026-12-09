package revenue

import (
	"aluraya/backend/internal/platform/decimal"
	"testing"
)

func TestPricingConservationRoundingDiscountAndCaps(t *testing.T) {
	for _, row := range []struct{ unit, qty, discount, discountCap, coverage, coverageCap, net, payer string }{
		{"100.5000", "1", "0", "", "50", "", "101.0000", "50.0000"},
		{"0.5000", "1", "0", "", "100", "", "1.0000", "1.0000"},
		{"0.4999", "1", "0", "", "100", "", "0.0000", "0.0000"},
		{"100.0000", "2.5000", "100", "", "100", "", "0.0000", "0.0000"},
		{"100.0000", "2.5000", "10", "20", "80", "100", "230.0000", "100.0000"},
		{"100.5000", "1", "0", "", "100", "0", "101.0000", "0.0000"},
		{"1.0000", "1", "33.3333", "", "33.3333", "", "1.0000", "0.0000"},
	} {
		var discountCap, coverageCap *decimal.Decimal
		if row.discountCap != "" {
			v := decimal.MustParse(row.discountCap)
			discountCap = &v
		}
		if row.coverageCap != "" {
			v := decimal.MustParse(row.coverageCap)
			coverageCap = &v
		}
		a, e := Calculate(decimal.MustParse(row.unit), decimal.MustParse(row.qty), decimal.MustParse(row.discount), discountCap, decimal.MustParse(row.coverage), coverageCap)
		if e != nil {
			t.Fatal(e)
		}
		if a.Net.String() != row.net || a.Payer.String() != row.payer {
			t.Fatalf("unexpected exact split %s/%s", a.Net.String(), a.Payer.String())
		}
		sum, e := a.Patient.Add(a.Payer)
		if e != nil || sum.Cmp(a.Net) != 0 {
			t.Fatal("patient+payer !=finalnet")
		}
		grossNet, e := a.Gross.Sub(a.Discount)
		if e != nil {
			t.Fatal(e)
		}
		grossNet, e = grossNet.Add(a.Rounding)
		if e != nil || grossNet.Cmp(a.Net) != 0 {
			t.Fatal("gross-discount+rounding !=net")
		}
		if coverageCap != nil && a.Payer.Cmp(*coverageCap) > 0 {
			t.Fatal("rounding exceeded whole-IDR cap")
		}
	}
	for _, input := range []struct{ unit, qty, discount, coverage string }{{"-1", "1", "0", "0"}, {"1", "0", "0", "0"}, {"1", "1", "101", "0"}, {"9999999999999999.9999", "2", "0", "0"}} {
		if _, e := Calculate(decimal.MustParse(input.unit), decimal.MustParse(input.qty), decimal.MustParse(input.discount), nil, decimal.MustParse(input.coverage), nil); e == nil {
			t.Fatal("invalid or overflowing pricing accepted")
		}
	}
	cap := "0.9000"
	if _, e := optionalAmount(&cap); e == nil {
		t.Fatal("fractional cap accepted")
	}
}
