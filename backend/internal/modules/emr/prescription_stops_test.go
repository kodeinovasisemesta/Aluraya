package emr

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestPrescriptionStopHashStorageRoundTrip(t *testing.T) {
	actual := time.Date(2026, time.December, 1, 13, 14, 15, 123456789, time.FixedZone("WIB", 7*60*60))
	original := PrescriptionStop{
		ID:                "11111111-1111-4111-8111-111111111111",
		OrderID:           "22222222-2222-4222-8222-222222222222",
		EncounterID:       "33333333-3333-4333-8333-333333333333",
		OriginalPatientID: "44444444-4444-4444-8444-444444444444",
		OrderVersion:      3, Version: 1, StoppedAt: actual, RecordedAt: actual.Add(111 * time.Nanosecond),
		StoppedBy:      "55555555-5555-4555-8555-555555555555",
		Reason:         "Synthetic current prescriber instruction stop",
		EvidenceRef:    "SYN_PRIVATE_STOP_SOURCE",
		SourceSnapshot: json.RawMessage(`{"z":{"version":9007199254740993,"dose":"1.0000"},"a":true}`),
	}
	want, e := prescriptionStopHash(original)
	if e != nil {
		t.Fatal(e)
	}
	stored := original
	stored.StoppedAt = original.StoppedAt.UTC().Truncate(time.Microsecond)
	stored.RecordedAt = original.RecordedAt.UTC().Truncate(time.Microsecond)
	stored.SourceSnapshot = json.RawMessage(`{ "a": true, "z": { "dose": "1.0000", "version": 9007199254740993 } }`)
	stored.SHA256 = want
	got, e := prescriptionStopHash(stored)
	if e != nil || got != want {
		t.Fatalf("stored source did not reproduce original digest: %v", e)
	}
	// A database/session timezone may change how the same instant is rendered.
	stored.StoppedAt = stored.StoppedAt.In(time.FixedZone("Synthetic west", -5*60*60))
	stored.RecordedAt = stored.RecordedAt.In(time.FixedZone("Synthetic west", -5*60*60))
	got, e = prescriptionStopHash(stored)
	if e != nil || got != want {
		t.Fatal("timezone presentation changed stop digest", e)
	}
	for name, change := range map[string]func(*PrescriptionStop){
		"source integer above float64 precision": func(v *PrescriptionStop) {
			v.SourceSnapshot = json.RawMessage(`{"a":true,"z":{"dose":"1.0000","version":9007199254740992}}`)
		},
		"actual stop instant": func(v *PrescriptionStop) { v.StoppedAt = v.StoppedAt.Add(time.Microsecond) },
		"prescriber reason":   func(v *PrescriptionStop) { v.Reason += " amended" },
	} {
		t.Run(name, func(t *testing.T) {
			changed := stored
			change(&changed)
			got, e := prescriptionStopHash(changed)
			if e != nil || got == want {
				t.Fatal("meaningful stored source change was not detected", e)
			}
		})
	}
	invalid := original
	invalid.SourceSnapshot = json.RawMessage(`{"broken":`)
	if _, e = prescriptionStopHash(invalid); e == nil {
		t.Fatal("malformed source snapshot accepted")
	}
	if len(want) != 64 || strings.ToLower(want) != want {
		t.Fatal("digest must be lowercase SHA-256")
	}
}
