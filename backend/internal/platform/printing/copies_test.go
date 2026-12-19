package printing

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDecodeCopies(t *testing.T) {
	for body, want := range map[string]int{"": 1, "{}": 1, `{"copies":3}`: 3, `{"copies":20}`: 20} {
		got, err := DecodeCopies(httptest.NewRequest("POST", "/", strings.NewReader(body)))
		if err != nil || got != want {
			t.Errorf("%q: got %d %v", body, got, err)
		}
	}
	for _, body := range []string{`{"copies":0}`, `{"copies":21}`, `{"copies":"2"}`, `{"other":1}`, `[`} {
		if _, err := DecodeCopies(httptest.NewRequest("POST", "/", strings.NewReader(body))); err != ErrCopies {
			t.Errorf("%q accepted", body)
		}
	}
}
