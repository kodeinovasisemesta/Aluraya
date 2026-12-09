package revenue

import (
	"fmt"
	"math/rand"
	"testing"

	"aluraya/backend/internal/platform/decimal"
)

func TestFinancialTotalsConserveAndRespectWholeIDRCaps(t *testing.T) {
	rng := rand.New(rand.NewSource(5052026))
	for range 600 {
		unit := decimal.MustParse(fmt.Sprintf("%d.%04d", rng.Intn(1000000), rng.Intn(10000)))
		q := rng.Intn(50000) + 1
		quantity := decimal.MustParse(fmt.Sprintf("%d.%04d", q/10000, q%10000))
		d := rng.Intn(1000001)
		discount := decimal.MustParse(fmt.Sprintf("%d.%04d", d/10000, d%10000))
		c := rng.Intn(1000001)
		coverage := decimal.MustParse(fmt.Sprintf("%d.%04d", c/10000, c%10000))
		discountCap := decimal.MustParse(fmt.Sprint(rng.Intn(5000)))
		coverageCap := decimal.MustParse(fmt.Sprint(rng.Intn(5000)))
		a, e := Calculate(unit, quantity, discount, &discountCap, coverage, &coverageCap)
		if e != nil {
			t.Fatal(e)
		}
		if a.Net.Sign() < 0 || a.Patient.Sign() < 0 || a.Payer.Sign() < 0 || !a.Net.IsInteger() || !a.Patient.IsInteger() || !a.Payer.IsInteger() {
			t.Fatal("final IDR amounts must be nonnegative whole units")
		}
		sum, e := a.Patient.Add(a.Payer)
		if e != nil || sum.Cmp(a.Net) != 0 {
			t.Fatal("patient and payer no longer conserve total")
		}
		if a.Discount.Cmp(discountCap) > 0 || a.Discount.Cmp(a.Gross) > 0 || a.Payer.Cmp(coverageCap) > 0 || a.Payer.Cmp(a.Net) > 0 {
			t.Fatal("cap or total exceeded")
		}
		rounding := a.Rounding
		if rounding.Sign() < 0 {
			rounding, e = rounding.Neg()
			if e != nil {
				t.Fatal(e)
			}
		}
		if rounding.Cmp(decimal.MustParse("0.5")) > 0 {
			t.Fatal("half-up adjustment exceeded half an IDR")
		}
	}
}

func TestDiscountCapAndCoverageCapHaveIndependentEffects(t *testing.T) {
	discountCap, coverageCap := decimal.MustParse("10"), decimal.MustParse("100")
	a, e := Calculate(decimal.MustParse("100.05"), decimal.MustParse("3"), decimal.MustParse("10"), &discountCap, decimal.MustParse("80"), &coverageCap)
	if e != nil {
		t.Fatal(e)
	}
	for name, pair := range map[string][2]string{"gross": {a.Gross.String(), "300.1500"}, "discount": {a.Discount.String(), "10.0000"}, "net": {a.Net.String(), "290.0000"}, "payer": {a.Payer.String(), "100.0000"}, "patient": {a.Patient.String(), "190.0000"}, "adjustment": {a.Rounding.String(), "-0.1500"}} {
		if pair[0] != pair[1] {
			t.Fatalf("%s: got %s, want %s", name, pair[0], pair[1])
		}
	}
	for _, caps := range [][2]*decimal.Decimal{{ptrDecimal("0.9"), nil}, {nil, ptrDecimal("0.9")}} {
		if _, e = Calculate(decimal.MustParse("1"), decimal.MustParse("1"), decimal.MustParse("0"), caps[0], decimal.MustParse("100"), caps[1]); e == nil {
			t.Fatal("fractional cap bypasses whole-IDR policy")
		}
	}
}
func ptrDecimal(value string) *decimal.Decimal { v := decimal.MustParse(value); return &v }
