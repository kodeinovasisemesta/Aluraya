package finance

import (
	financeapi "aluraya/backend/internal/modules/finance/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/testutil"
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestFinanceIntentIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set migrated disposable _test TEST_DATABASE_URL")
	}
	u, e := url.Parse(dsn)
	if e != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("requires disposable _test database")
	}
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal("connect test DB")
	}
	raw, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = raw.Close() })
	id := func() string {
		v, e := audit.NewID()
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	fac, maker, checker := id(), id(), id()
	ctx := context.Background()
	now := time.Now().UTC()
	for _, actor := range []string{maker, checker} {
		if e = db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) VALUES(?,?,?,'unusable-synthetic-hash','admin',?,?,true)`, actor, "finance-"+actor+"@example.test", "Synthetic Finance Admin", fac, id()).Error; e != nil {
			t.Fatal(e)
		}
	}
	testutil.Chart{Patient: "AR_PATIENT", Payer: "AR_PAYER", Revenue: "UNBILLED"}.Activate(t, db, fac, maker, checker)
	mapping := Mapping{ID: id(), FacilityID: fac, Code: "SYN", Name: "Synthetic Account Mapping", PatientARAccount: "AR_PATIENT", PayerARAccount: "AR_PAYER", UnbilledRevenueAccount: "UNBILLED", EffectiveAt: now, Revision: 1, Version: 3, Status: "active", CreatedBy: maker, LastEditedBy: maker, SubmittedBy: &maker, ReviewedBy: &checker, ReviewedAt: &now, CreatedAt: now, UpdatedAt: now}
	mapping.LineageID = mapping.ID
	for _, code := range []string{"MISSING", "ar_patient", "UNBILLED"} {
		bad := mapping
		bad.PatientARAccount = code
		var pg *pgconn.PgError
		if err := db.Create(&bad).Error; !errors.As(err, &pg) || pg.ConstraintName != "finance_mapping_coa" {
			t.Fatalf("unexpected activation result with %q: %v", code, err)
		}
	}
	if e = db.Create(&mapping).Error; e != nil {
		t.Fatal(e)
	}
	svc := New(db)
	input := financeapi.Input{FacilityID: fac, SourceKey: "synthetic:" + id(), SourceType: "charge", SourceID: id(), Currency: "IDR", PatientAmount: "7.0000", PayerAmount: "3.0000", NetAmount: "10.0000", MoneySnapshot: json.RawMessage(`{"synthetic":true,"net_amount":"10.0000"}`), ActorID: maker}
	if _, e = svc.RecordIntent(ctx, db, input); e == nil {
		t.Fatal("intent accepted without transaction")
	}
	var result financeapi.Result
	e = db.Transaction(func(tx *gorm.DB) error { var e error; result, e = svc.RecordIntent(ctx, tx, input); return e })
	if e != nil {
		t.Fatal(e)
	}
	var stored Intent
	if e = db.Take(&stored, "id=?", result.ID).Error; e != nil {
		t.Fatal(e)
	}
	var lines []Line
	if e = json.Unmarshal(stored.Lines, &lines); e != nil || len(lines) != 3 {
		t.Fatal("missing balanced native lines")
	}
	if lines[0].DR != "7.0000" || lines[1].DR != "3.0000" || lines[2].CR != "10.0000" || stored.Status != "native_pending" {
		t.Fatal("wrong pending account allocations")
	}
	t.Run("legacy mapping with incompatible account categories", func(t *testing.T) {
		legacy := stored
		legacy.ID, legacy.SourceID = id(), id()
		legacy.SourceKey = "legacy:" + legacy.ID
		legacyMapping := mapping
		legacyMapping.PatientARAccount, legacyMapping.UnbilledRevenueAccount = mapping.UnbilledRevenueAccount, mapping.PatientARAccount
		legacy.MappingSnapshot, _ = json.Marshal(legacyMapping)
		legacyLines := append([]Line(nil), lines...)
		legacyLines[0].AccountCode, legacyLines[2].AccountCode = legacyMapping.PatientARAccount, legacyMapping.UnbilledRevenueAccount
		legacy.Lines, _ = json.Marshal(legacyLines)
		var pg *pgconn.PgError
		if err := db.Create(&legacy).Error; !errors.As(err, &pg) || pg.ConstraintName != "finance_mapping_coa" {
			t.Fatalf("legacy charge should fail the database account policy: %v", err)
		}
		if _, err := journalSnapshotLines(db, fac, journalSource{Lines: legacy.Lines, TotalDR: "10", TotalCR: "10"}); err == nil {
			t.Fatal("legacy source produced a journal with incompatible accounts")
		}
		var valid bool
		if err := db.Raw("SELECT finance.coa_matches_dimension('cash','asset','credit')").Scan(&valid).Error; err != nil || valid {
			t.Fatalf("wrong normal balance: valid=%v err=%v", valid, err)
		}
	})
	t.Run("retirement checks active mapping and pending historical allocations", func(t *testing.T) {
		for _, scenario := range []struct{ code, constraint string }{
			{"AR_PATIENT", "finance_coa_active_reference"},
			{"AR_PATIENT", "finance_coa_historical_ar"},
			{"AR_PAYER", "finance_coa_historical_ar"},
			{"UNBILLED", "finance_coa_unposted_reference"},
		} {
			err := db.Transaction(func(tx *gorm.DB) error {
				if scenario.constraint != "finance_coa_active_reference" {
					if err := tx.Exec("UPDATE finance.mappings SET status='retired',version=version+1 WHERE id=?", mapping.ID).Error; err != nil {
						return err
					}
				}
				return tx.Exec(`UPDATE finance.accounts SET status='retired', version=version+1, retired_by=?, retired_at=now(), retire_reason='Synthetic retirement request' WHERE facility_id=? AND code=?`, checker, fac, scenario.code).Error
			})
			var pg *pgconn.PgError
			if !errors.As(err, &pg) || pg.ConstraintName != scenario.constraint {
				t.Fatalf("expected %s: %v", scenario.constraint, err)
			}
		}
	})
	// Casing is semantically identical for UUIDs and must replay one intent.
	replay := input
	replay.FacilityID = strings.ToUpper(fac)
	replay.SourceID = strings.ToUpper(input.SourceID)
	replay.ActorID = strings.ToUpper(maker)
	e = db.Transaction(func(tx *gorm.DB) error {
		v, e := svc.RecordIntent(ctx, tx, replay)
		if e == nil && (!v.Replayed || v.ID != result.ID) {
			t.Error("case-varied Finance replay changed intent")
		}
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	changed := input
	changed.PatientAmount = "8"
	changed.PayerAmount = "2"
	if e = db.Transaction(func(tx *gorm.DB) error { _, e := svc.RecordIntent(ctx, tx, changed); return e }); e == nil {
		t.Fatal("changed intent replay accepted")
	}
	for _, bad := range []string{"NaN", "Infinity", "1e2", "1.00001"} {
		v := input
		v.SourceKey = "bad:" + id()
		v.NetAmount = bad
		if e = db.Transaction(func(tx *gorm.DB) error { _, e := svc.RecordIntent(ctx, tx, v); return e }); e == nil {
			t.Fatal("non-finite/exponent/overprecision accepted")
		}
	}
	// Even direct SQL cannot insert NaN or an intent whose JSON DR/CR lines
	// disagree with totals. This tests the persistence gate, not only parser.
	for _, tamper := range []string{"nan", "lines"} {
		v := stored
		v.ID = id()
		v.SourceKey = "direct:" + id()
		v.SourceID = id()
		if tamper == "nan" {
			v.NetAmount = "NaN"
		} else {
			v.Lines = json.RawMessage(`[{"account_code":"AR_PATIENT","dr":"7.0000","cr":"0.0000"},{"account_code":"AR_PAYER","dr":"3.0000","cr":"0.0000"},{"account_code":"UNBILLED","dr":"0.0000","cr":"9.0000"}]`)
		}
		if e = db.Create(&v).Error; e == nil {
			t.Fatal("persistence accepted nonfinite/unbalanced intent")
		}
	}
	// Migration15 rejects SQL NULL/JSON-null loopholes explicitly. Merely
	// balancing totals is insufficient: account, dimension and DR/CR allocation
	// must match the frozen mapping and the charge/reversal policy.
	invalidLines := []json.RawMessage{json.RawMessage(`null`), json.RawMessage(`{}`), json.RawMessage(`[null,null,null]`)}
	for _, field := range []string{"dr", "cr", "account_code", "dimension"} {
		for _, missing := range []bool{true, false} {
			var rows []map[string]any
			if e = json.Unmarshal(stored.Lines, &rows); e != nil {
				t.Fatal(e)
			}
			if missing {
				delete(rows[0], field)
			} else {
				rows[0][field] = nil
			}
			payload, e := json.Marshal(rows)
			if e != nil {
				t.Fatal(e)
			}
			invalidLines = append(invalidLines, payload)
		}
	}
	for _, variant := range []string{"numeric", "wrong_account", "duplicate_dimension", "wrong_allocation", "wrong_side", "nonfinite"} {
		var rows []map[string]any
		if e = json.Unmarshal(stored.Lines, &rows); e != nil {
			t.Fatal(e)
		}
		switch variant {
		case "numeric":
			rows[0]["dr"] = json.Number("7.0000")
		case "wrong_account":
			rows[0]["account_code"] = "UNRELATED"
		case "duplicate_dimension":
			rows[1]["dimension"] = "patient_ar"
		case "wrong_allocation":
			rows[0]["dr"] = "6.0000"
			rows[1]["dr"] = "4.0000"
		case "wrong_side":
			for _, row := range rows {
				row["dr"], row["cr"] = row["cr"], row["dr"]
			}
		case "nonfinite":
			rows[0]["dr"] = "NaN"
		}
		payload, e := json.Marshal(rows)
		if e != nil {
			t.Fatal(e)
		}
		invalidLines = append(invalidLines, payload)
	}
	for _, payload := range invalidLines {
		v := stored
		v.ID = id()
		v.SourceKey = "invalid-lines:" + id()
		v.SourceID = id()
		v.Lines = payload
		if e = db.Create(&v).Error; e == nil {
			t.Fatal("persistence accepted incomplete or semantically invalid lines")
		}
	}
	if e = db.Model(&Intent{}).Where("id=?", stored.ID).Update("status", "posted").Error; e == nil {
		t.Fatal("runtime changed intent to posted")
	}
}
