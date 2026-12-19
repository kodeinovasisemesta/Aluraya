package care

import "testing"

func TestValidNursingQuantity(t *testing.T) {
	for _, v := range []string{"1", "2.5", "100", "0.0001", "100.0000"} {
		if !validNursingQuantity(v) {
			t.Fatalf("%s rejected", v)
		}
	}
	for _, v := range []string{"0", "0.0", "100.0001", "101", "-1", "1e2", "1,5", "", "2.12345", " 1"} {
		if validNursingQuantity(v) {
			t.Fatalf("%q accepted", v)
		}
	}
}

func TestConsumableQuantity(t *testing.T) {
	for v, want := range map[string]string{"1": "1.0000", "2.5": "2.5000", "1000": "1000.0000", "0.0001": "0.0001"} {
		if got, ok := consumableQuantity(v); !ok || got != want {
			t.Fatalf("%s → %q %v", v, got, ok)
		}
	}
	for _, v := range []string{"0", "1000.0001", "10000", "-1", "1e2", "1,5", "", "2.12345", " 1", ".5"} {
		if _, ok := consumableQuantity(v); ok {
			t.Fatalf("%q accepted", v)
		}
	}
}
