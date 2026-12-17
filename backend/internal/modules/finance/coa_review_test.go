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
	for _, row := range got {
		if row.Issue == "" {
			t.Errorf("mismatched spelling, draft and missing accounts require correction: %+v", row)
		}
	}
}

func TestMappingCOAPolicy(t *testing.T) {
	if distinctAccountCodes("CASH", "cash") || distinctAccountCodes("BANK", "invalid code") {
		t.Fatal("invalid or case-equivalent codes allowed")
	}
	for _, role := range []struct{ field, category, side string }{
		{"patient_ar_account", "asset", "debit"}, {"payer_ar_account", "asset", "debit"},
		{"unbilled_revenue_account", "revenue", "credit"},
		{"cash_account", "asset", "debit"}, {"bank_account", "asset", "debit"},
		{"deposit_liability_account", "liability", "credit"}, {"discount_account", "expense", "debit"},
	} {
		t.Run(role.field, func(t *testing.T) {
			a := coaReviewAccount{Code: "SYN", Status: "active", Category: role.category, NormalBalance: role.side}
			entry := coaReviewEntry{Field: role.field, Code: a.Code, Account: &a}
			if issue := mappingCOAIssue(entry); issue != "" {
				t.Fatal(issue)
			}
			a.Category = "equity"
			if mappingCOAIssue(entry) == "" {
				t.Fatal("incompatible category accepted")
			}
			a.Category = role.category
			a.NormalBalance = map[string]string{"debit": "credit", "credit": "debit"}[role.side]
			if mappingCOAIssue(entry) == "" {
				t.Fatal("incompatible normal balance accepted")
			}
			a.NormalBalance = role.side
			a.Status = "retired"
			if mappingCOAIssue(entry) == "" {
				t.Fatal("retired account accepted")
			}
		})
	}
}

func TestInventoryJournalCOAPolicy(t *testing.T) {
	for _, want := range []struct{ dimension, category, side string }{
		{"inventory", "asset", "debit"},
		{"inventory_opening", "equity", "credit"},
		{"purchase_clearing", "liability", "credit"},
		{"supplier_payable", "liability", "credit"},
		{"cogs", "expense", "debit"},
		{"unit_expense", "expense", "debit"},
		{"stock_variance", "expense", "debit"},
		{"stock_loss", "expense", "debit"},
	} {
		for _, category := range []string{"asset", "equity", "liability", "revenue", "expense"} {
			for _, side := range []string{"debit", "credit"} {
				valid := accountDimensionIssue(want.dimension, category, side) == ""
				if valid != (want.category == category && want.side == side) {
					t.Errorf("%s %s/%s: valid=%t", want.dimension, category, side, valid)
				}
			}
		}
	}
}
