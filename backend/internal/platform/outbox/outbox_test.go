package outbox

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCanonicalPayloadProducesStableHash(t *testing.T) {
	a := Input{FacilityID: "11111111-1111-4111-8111-111111111111", Kind: NoopKind, SourceKey: "one", Payload: json.RawMessage(`{"b":2,"a":1}`)}
	_, ha, err := validateInput(a)
	if err != nil {
		t.Fatal(err)
	}
	a.Payload = json.RawMessage(`{"a":1,"b":2}`)
	_, hb, err := validateInput(a)
	if err != nil || ha != hb {
		t.Fatal("equivalent payloads must deduplicate")
	}
}
func TestRejectInvalidEvent(t *testing.T) {
	for _, in := range []Input{
		{FacilityID: "not-uuid", Kind: NoopKind, SourceKey: "one", Payload: json.RawMessage(`{}`)},
		{FacilityID: "11111111-1111-4111-8111-111111111111", Kind: NoopKind, SourceKey: "one", Payload: json.RawMessage(`[]`)},
		{FacilityID: "11111111-1111-4111-8111-111111111111", Kind: NoopKind, SourceKey: "one", Payload: json.RawMessage(strings.Repeat(" ", 65537))},
	} {
		if _, _, err := validateInput(in); err == nil {
			t.Fatal("invalid event accepted")
		}
	}
}
func TestNewIDIsUUID(t *testing.T) {
	id, err := NewID()
	if err != nil || !uuidPattern.MatchString(id) {
		t.Fatalf("bad generated ID: %q %v", id, err)
	}
}

func TestCanonicalPayloadPreservesLargeIntegers(t *testing.T) {
	data, _, err := validateInput(Input{FacilityID: "11111111-1111-4111-8111-111111111111", Kind: NoopKind, SourceKey: "integer", Payload: json.RawMessage(`{"value":9007199254740993}`)})
	if err != nil || !strings.Contains(string(data), "9007199254740993") {
		t.Fatal("payload canonicalization lost numeric precision")
	}
}
