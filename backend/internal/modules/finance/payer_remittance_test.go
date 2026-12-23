package finance

import (
	"testing"

	financeapi "aluraya/backend/internal/modules/finance/api"
	"aluraya/backend/internal/platform/decimal"
)

func TestPayerRemittanceRules(t *testing.T) {
	input := func() remittanceInput {
		return remittanceInput{Version: 1, GuarantorCode: "TEST", Items: []remittanceItem{{"INV-1", "9007199254740993"}, {"inv-2", "3"}}}
	}
	for _, bad := range []remittanceItem{{"INV-2", "1"}, {"INV-1", "0"}, {"INV-1", "1.50"}, {"INV-1", "-10"}, {"INV-1", "1e9"}, {"INV-1", "9999999999999999"}} {
		in := input()
		in.Items[0] = bad
		if _, _, err := in.validate(); err == nil {
			t.Errorf("accepted invalid input %+v", bad)
		}
	}
	in := input()
	result, numbers, err := in.validate()
	if err != nil || result.Total.String() != "9007199254740996.0000" {
		t.Fatalf("exact sum lost: %v %v", result.Total, err)
	}
	amt := decimal.MustParse
	result.StatementAmount = amt("9007199254740995")
	rows := map[string]financeapi.PayerInvoice{"INV-1": {Available: amt("9007199254740993"), ClaimStatus: "none"}}
	if err = result.compare(numbers, rows, false); err != nil || result.Matches || result.Difference.String() != "-1.0000" || result.Items[1].Status != "ineligible" {
		t.Fatal("wrong difference or eligibility")
	}
	result.StatementAmount = result.Total
	for _, c := range []struct{ status, due, remaining, want string }{
		{"none", "2", "0", "exceeds_due"},
		{"stale", "5", "0", "check_claim"},
		{"paid", "5", "0", "check_claim"},
		{"unconfirmed", "5", "0", "check_claim"},
		{"accepted", "5", "2", "exceeds_claim"},
		{"accepted", "5", "3", "within_limit"},
	} {
		cap := amt(c.remaining)
		rows["INV-2"] = financeapi.PayerInvoice{Available: amt(c.due), ClaimStatus: c.status, ClaimRemaining: &cap}
		if err = result.compare(numbers, rows, false); err != nil || result.Items[1].Status != c.want || result.Matches != (c.want == "within_limit") {
			t.Fatalf("unexpected verdict for %+v: %+v", c, result)
		}
	}
}

// Money is held only when every chosen invoice already takes all it can.
func TestPayerOverpaymentRulesH3b(t *testing.T) {
	amt := decimal.MustParse
	claimed := amt("40")
	for _, c := range []struct {
		name, statement, amount string
		invoice                 financeapi.PayerInvoice
		hold, matches           bool
		status, held            string
	}{
		{"excess held", "100", "70", financeapi.PayerInvoice{Available: amt("70"), ClaimStatus: "none"}, true, true, "within_limit", "30.0000"},
		{"excess after the accepted claim", "100", "40", financeapi.PayerInvoice{Available: amt("60"), ClaimStatus: "accepted", ClaimRemaining: &claimed}, true, true, "within_limit", "60.0000"},
		{"invoice not settled first", "100", "50", financeapi.PayerInvoice{Available: amt("70"), ClaimStatus: "none"}, true, false, "allocate_first", "50.0000"},
		{"no excess to hold", "70", "70", financeapi.PayerInvoice{Available: amt("70"), ClaimStatus: "none"}, true, false, "within_limit", "0.0000"},
		{"short payment never held", "60", "70", financeapi.PayerInvoice{Available: amt("70"), ClaimStatus: "none"}, true, false, "within_limit", "0.0000"},
		{"excess without an account", "100", "70", financeapi.PayerInvoice{Available: amt("70"), ClaimStatus: "none"}, false, false, "within_limit", "0.0000"},
	} {
		result := remittancePreview{StatementAmount: amt(c.statement), Total: amt(c.amount), Items: []previewItem{{Line: 1, Amount: amt(c.amount)}}}
		if err := result.compare([]string{"INV-1"}, map[string]financeapi.PayerInvoice{"INV-1": c.invoice}, c.hold); err != nil {
			t.Fatal(err)
		}
		if result.Matches != c.matches || result.Items[0].Status != c.status || result.Overpayment.String() != c.held {
			t.Errorf("%s: %+v", c.name, result)
		}
	}
	single := remittanceInput{Version: 1, GuarantorCode: "TEST", Items: []remittanceItem{{"INV-1", "10"}}}
	if _, _, err := single.validate(); err == nil {
		t.Error("one invoice accepted without held money")
	}
	single.OverpaymentAccountID = "1A123456-789a-4abc-8123-456789abcdef"
	if _, _, err := single.validate(); err != nil {
		t.Error(err)
	}
}

func TestTransferRequiresPayerSourceAndHistoricalAR(t *testing.T) {
	cash := CashMapping{BankAccount: "Bank"}
	ar := Mapping{PayerARAccount: "Historical AR"}
	base := financeapi.SettlementInput{Kind: "bank_receipt", Method: "bank_transfer", Party: "payer", InvoiceID: "invoice", SourceID: "payment", PaymentID: "payment", ARMappingID: "historical", Amount: "100", PatientAmount: "0", PayerAmount: "100"}
	lines, total, err := settlementLines(base, cash, ar, cash)
	if err != nil || len(lines) != 2 || lines[0].Dimension != "bank" || lines[1].Dimension != "payer_ar" || total.String() != "100.0000" {
		t.Fatalf("invalid receipt %v %v", lines, err)
	}
	for _, mutate := range []func(*financeapi.SettlementInput){
		func(v *financeapi.SettlementInput) { v.Party = "patient" },
		func(v *financeapi.SettlementInput) { v.PatientAmount = "1"; v.PayerAmount = "99" },
		func(v *financeapi.SettlementInput) { v.PaymentID = "second" },
		func(v *financeapi.SettlementInput) { v.InvoiceID = "" },
		func(v *financeapi.SettlementInput) { v.ARMappingID = "" },
		func(v *financeapi.SettlementInput) { v.Method = "digital" },
	} {
		invalid := base
		mutate(&invalid)
		if _, _, e := settlementLines(invalid, cash, ar, cash); e == nil {
			t.Fatal("invalid receipt accepted")
		}
	}
}
