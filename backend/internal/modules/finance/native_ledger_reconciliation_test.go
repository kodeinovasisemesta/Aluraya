package finance

import (
	"encoding/json"
	"testing"
	"time"
)

func TestLedgerReconciliationPreservesExactAmounts(t *testing.T) {
	lines := json.RawMessage(`[{"account_id":"11111111-1111-1111-1111-111111111111","account_code":"1100","dr":"9999999999999999.9999","cr":"0.0000"},{"account_id":"22222222-2222-2222-2222-222222222222","account_code":"4000","dr":"0.0000","cr":"9999999999999999.9999"}]`)
	if !ledgerLinesBalanced(lines, "IDR", "9999999999999999.9999", "9999999999999999.9999") {
		t.Fatal("exact high-value balanced lines rejected")
	}
	if ledgerLinesBalanced(lines, "IDR", "9999999999999999.9998", "9999999999999999.9999") {
		t.Fatal("difference of 0.0001 must not be rounded away")
	}
	if ledgerJSONEqual(json.RawMessage(`[{"account_version":9007199254740993}]`), json.RawMessage(`[{"account_version":9007199254740992}]`)) {
		t.Fatal("large JSON integers must not be rounded through float64")
	}
}

func TestLedgerSourceReconciliationIgnoresWorkflowStatus(t *testing.T) {
	occurred := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	source := journalSource{Kind: "intent", ID: "11111111-1111-1111-1111-111111111111", SourceKey: "source", SourceType: "charge", SourceID: "22222222-2222-2222-2222-222222222222", PayloadHash: "hash", Status: "native_pending", Currency: "IDR", TotalDR: "0.0001", TotalCR: "0.0001", RecordedAt: occurred, Lines: json.RawMessage(`[{"account_code":"1100","dimension":"x","dr":"0.0001","cr":"0.0000"},{"account_code":"4000","dimension":"x","dr":"0.0000","cr":"0.0001"}]`)}
	snapshot, err := json.Marshal(source)
	if err != nil {
		t.Fatal(err)
	}
	journal := Journal{SourceKind: source.Kind, SourceID: source.ID, SourceSnapshot: snapshot, Currency: "IDR", TotalDR: "0.0001", TotalCR: "0.0001", Lines: json.RawMessage(`[{"account_code":"1100","dimension":"x","dr":"0.0001","cr":"0.0000"},{"account_code":"4000","dimension":"x","dr":"0.0000","cr":"0.0001"}]`)}
	source.Status = "future_workflow_status"
	if !ledgerSourceMatches(journal, source) {
		t.Fatal("mutable workflow status must not determine historical source consistency")
	}
	source.PayloadHash = "different"
	if ledgerSourceMatches(journal, source) {
		t.Fatal("different source payload must be flagged")
	}
}
