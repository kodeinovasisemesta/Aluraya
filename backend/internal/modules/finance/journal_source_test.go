package finance

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSourceJournalRejectsInvalidIdentifiers(t *testing.T) {
	tests := []struct{ kind, id string }{
		{"intent", "not-a-uuid"},
		{"settlement", ""},
		{"other", "a841be20-3dc8-4ab5-8bd9-9688ae7c0e2a"},
		{"INTENT", "a841be20-3dc8-4ab5-8bd9-9688ae7c0e2a"},
	}
	for _, tc := range tests {
		t.Run(tc.kind+"/"+tc.id, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.SetPathValue("kind", tc.kind)
			r.SetPathValue("id", tc.id)
			w := httptest.NewRecorder()
			new(Service).sourceJournal(w, r)
			if w.Code != http.StatusNotFound {
				t.Fatalf("got HTTP %d, want 404", w.Code)
			}
			if got := w.Header().Get("Cache-Control"); got != "private, no-store" {
				t.Fatalf("cache control %q", got)
			}
		})
	}
}

func TestSourceJournalResultRepresentsNoActiveJournal(t *testing.T) {
	result := sourceJournalResult{SourceKind: "intent", SourceID: "a841be20-3dc8-4ab5-8bd9-9688ae7c0e2a", CheckedAt: time.Date(2026, 12, 3, 1, 2, 3, 0, time.UTC)}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if len(fields) != 4 || string(fields["active_journal"]) != "null" {
		t.Fatalf("unexpected result: %s", data)
	}
}
