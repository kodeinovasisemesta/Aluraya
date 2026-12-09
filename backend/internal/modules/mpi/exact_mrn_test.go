package mpi

import "testing"

func TestValidExactMRN(t *testing.T) {
	for _, input := range []string{"RM-01", "01", "ab_12", "Ō1"} {
		if !validExactMRN(input) {
			t.Errorf("expected valid MRN %q", input)
		}
	}
	for _, input := range []string{"", "1", "x\ny", "x\x00y", string([]byte{0xff, 'x'})} {
		if validExactMRN(input) {
			t.Errorf("expected invalid MRN %q", input)
		}
	}
}
