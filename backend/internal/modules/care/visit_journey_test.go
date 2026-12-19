package care

import "testing"

func TestTrimQuantity(t *testing.T) {
	for in, want := range map[string]string{"2.0000": "2", "1.5000": "1.5", "0.2500": "0.25", "10": "10", "100.0000": "100"} {
		if got := trimQuantity(in); got != want {
			t.Fatalf("trimQuantity(%q) = %q, want %q", in, got, want)
		}
	}
}
