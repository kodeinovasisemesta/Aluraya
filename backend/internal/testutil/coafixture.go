// Package testutil provides synthetic fixtures for database integration tests.
package testutil

import (
	"testing"

	"gorm.io/gorm"
)

// Chart lists the COA codes required by one or both test mappings.
type Chart struct {
	Patient, Payer, Revenue, Cash, Bank, Deposit, Discount string
}

func (c Chart) Activate(t testing.TB, db *gorm.DB, facility, maker, checker string) {
	t.Helper()
	for _, a := range []struct{ code, category, side string }{
		{c.Patient, "asset", "debit"}, {c.Payer, "asset", "debit"}, {c.Revenue, "revenue", "credit"},
		{c.Cash, "asset", "debit"}, {c.Bank, "asset", "debit"}, {c.Deposit, "liability", "credit"}, {c.Discount, "expense", "debit"},
	} {
		if a.code == "" {
			continue
		}
		if err := db.Exec(`INSERT INTO finance.accounts(id, facility_id, code, name, category, normal_balance, status, version, created_by, last_edited_by, created_at, updated_at)
   VALUES(gen_random_uuid(), ?, ?, 'Synthetic account', ?, ?, 'draft', 1, ?, ?, now(), now())`, facility, a.code, a.category, a.side, maker, maker).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec(`UPDATE finance.accounts SET status='submitted', version=2, submitted_by=? WHERE facility_id=? AND code=?`, maker, facility, a.code).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec(`UPDATE finance.accounts SET status='active', version=3, reviewed_by=?, reviewed_at=now() WHERE facility_id=? AND code=?`, checker, facility, a.code).Error; err != nil {
			t.Fatal(err)
		}
	}
}
