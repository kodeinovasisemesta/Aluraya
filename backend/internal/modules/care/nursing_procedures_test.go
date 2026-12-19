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
