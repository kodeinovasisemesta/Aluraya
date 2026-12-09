package finance

import "testing"

func TestReviewMappingEntries(t *testing.T) {
	entries := []coaReviewEntry{{Field: "patient_ar_account", Code: "CASH"}, {Field: "payer_ar_account", Code: "PAYER"}, {Field: "unbilled_revenue_account", Code: "MISSING"}}
	accounts := []Account{
		{ID: "a", Code: "cash", Name: "Synthetic cash", Category: "asset", NormalBalance: "debit", Status: "active", Version: 2},
		{ID: "b", Code: "payer", Name: "Synthetic payer", Category: "liability", NormalBalance: "credit", Status: "draft", Version: 1},
	}
	got := reviewMappingEntries(entries, accounts)
	if got[0].MatchStatus != "active" || got[0].Code != "CASH" || got[0].Account == nil || got[0].Account.Code != "cash" || got[0].Account.Version != 2 {
		t.Fatalf("case-insensitive active match not preserved: %+v", got[0])
	}
	if got[1].MatchStatus != "draft" || got[1].Account == nil || got[1].Account.Category != "liability" {
		t.Fatalf("draft must report actual metadata, without inferring policy: %+v", got[1])
	}
	if got[2].MatchStatus != "missing" || got[2].Account != nil {
		t.Fatalf("missing code must have no account: %+v", got[2])
	}
}
