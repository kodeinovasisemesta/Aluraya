package finance

import "testing"

func TestNormalizeCashBankOpeningEvidence(t *testing.T) {
	base := CashBankAccount{Code: "BANK-1", Name: "Bank Operasional", Kind: "bank", COAAccountID: "00000000-0000-0000-0000-000000000001", BankName: "Bank Contoh", AccountLast4: "1234", OpeningAmount: "123.4", OpeningDate: "2026-02-28", OpeningEvidence: "Bukti rekening koran"}
	if err := normalizeCashBank(&base); err != nil || base.OpeningAmount != "123.4000" {
		t.Fatalf("valid amount: %q, %v", base.OpeningAmount, err)
	}
	cases := []struct {
		name   string
		change func(*CashBankAccount)
	}{
		{"year zero", func(a *CashBankAccount) { a.OpeningDate = "0000-01-01" }},
		{"invalid day", func(a *CashBankAccount) { a.OpeningDate = "2026-02-30" }},
		{"too many decimals", func(a *CashBankAccount) { a.OpeningAmount = "1.00001" }},
		{"numeric overflow", func(a *CashBankAccount) { a.OpeningAmount = "100000000000000.0000" }},
		{"negative", func(a *CashBankAccount) { a.OpeningAmount = "-1" }},
		{"full account number", func(a *CashBankAccount) { a.AccountLast4 = "123456789" }},
		{"cash with bank data", func(a *CashBankAccount) { a.Kind = "cash" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := base
			tc.change(&a)
			if err := normalizeCashBank(&a); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}
