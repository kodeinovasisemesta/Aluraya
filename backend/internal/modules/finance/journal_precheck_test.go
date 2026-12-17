package finance

import (
	"encoding/json"
	"testing"
)

func TestJournalBalanceMatchesSource(t *testing.T) {
	src := journalSource{Currency: "IDR", TotalDR: "10.0000", TotalCR: "10.0000", Lines: json.RawMessage(`[{"account_code":"100","dimension":"A","dr":"10.0000","cr":"0"},{"account_code":"200","dimension":"B","dr":"0","cr":"10.0000"}]`)}
	original := `[{"account_code":"100","dimension":"A","dr":"10","cr":"0"},{"account_code":"200","dimension":"B","dr":"0","cr":"10"}]`
	j := Journal{Currency: "IDR", TotalDR: "10", TotalCR: "10", Lines: json.RawMessage(original)}
	if !journalBalanceMatchesSource(j, src) {
		t.Fatal("balanced lines should pass")
	}
	cases := []struct {
		name string
		edit func(*Journal, *journalSource)
	}{
		{"wrong total", func(j *Journal, _ *journalSource) { j.TotalDR = "9.9999" }},
		{"mismatched dimension", func(j *Journal, _ *journalSource) {
			j.Lines = json.RawMessage(`[{"account_code":"100","dimension":"X","dr":"10","cr":"0"},{"account_code":"200","dimension":"B","dr":"0","cr":"10"}]`)
		}},
		{"mismatched code", func(j *Journal, _ *journalSource) {
			j.Lines = json.RawMessage(`[{"account_code":"101","dimension":"A","dr":"10","cr":"0"},{"account_code":"200","dimension":"B","dr":"0","cr":"10"}]`)
		}},
		{"invalid decimal", func(j *Journal, _ *journalSource) { j.TotalCR = "10.00001" }},
		{"malformed source", func(_ *Journal, s *journalSource) { s.Lines = json.RawMessage(`[]`) }},
		{"bad currency", func(j *Journal, _ *journalSource) { j.Currency = "USD" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			jj, ss := j, src
			tc.edit(&jj, &ss)
			if journalBalanceMatchesSource(jj, ss) {
				t.Fatal("invalid journal incorrectly passed")
			}
		})
	}
}
func TestJournalAccountsMatch(t *testing.T) {
	line := journalLine{Dimension: "cash", AccountID: "account", AccountCode: "100", AccountName: "Kas", AccountCategory: "asset", NormalBalance: "debit", AccountVersion: 2}
	account := Account{ID: "account", Code: "100", Name: "Kas", Category: "asset", NormalBalance: "debit", Version: 2, Status: "active"}
	if !journalAccountsMatch([]journalLine{line}, []Account{account}) {
		t.Fatal("matching account should pass")
	}
	legacy := line
	legacy.Dimension = "deposit_liability"
	if journalAccountsMatch([]journalLine{legacy}, []Account{account}) {
		t.Fatal("incompatible legacy account accepted")
	}
	for _, change := range []func(*Account){func(a *Account) { a.Status = "retired" }, func(a *Account) { a.Version++ }, func(a *Account) { a.Name = "Bank" }, func(a *Account) { a.NormalBalance = "credit" }} {
		a := account
		change(&a)
		if journalAccountsMatch([]journalLine{line}, []Account{a}) {
			t.Fatal("changed account incorrectly passed")
		}
	}
	if journalAccountsMatch(nil, []Account{account}) || journalAccountsMatch([]journalLine{line}, nil) {
		t.Fatal("missing account incorrectly passed")
	}
}
