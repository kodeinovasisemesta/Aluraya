package finance

import (
	"testing"
	"time"
)

func TestParseCashCutoff(t *testing.T) {
	cb := CashBankAccount{OpeningDate: "2026-12-08"}
	for _, tc := range []struct {
		in string
		ok bool
	}{
		{"2026-12-08T00:00:00+07:00", true}, {"2026-12-07T17:00:00Z", true}, {"2026-12-08T23:59:59.999999+07:00", true},
		{"2026-12-07T16:59:59.999999Z", false}, {"2026-12-08T17:00:00Z", false}, {"2026-12-08T00:00:00", false}, {"2026-12-08T00:00:00.0000001+07:00", false}, {"invalid", false},
	} {
		t.Run(tc.in, func(t *testing.T) {
			at, e := parseCashCutoff(tc.in, cb)
			if (e == nil) != tc.ok {
				t.Fatalf("got %v, expected ok %v", e, tc.ok)
			}
			if e == nil && at.Location() != time.UTC {
				t.Fatal("expected UTC")
			}
		})
	}
}
