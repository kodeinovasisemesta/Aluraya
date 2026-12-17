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
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSettlementExactLines(t *testing.T) {
	cash := CashMapping{CashAccount: "SYN_CASH", BankAccount: "SYN_BANK", DepositLiabilityAccount: "SYN_DEPOSIT", DiscountAccount: "SYN_DISCOUNT"}
	ar := Mapping{PatientARAccount: "SYN_PATIENT_AR", PayerARAccount: "SYN_PAYER_AR", UnbilledRevenueAccount: "SYN_UNBILLED"}
	base := financeapi.SettlementInput{Method: "cash", Party: "patient", InvoiceID: "invoice", PaymentID: "payment", Amount: "100", PatientAmount: "100", PayerAmount: "0"}
	for _, kind := range []string{"cash_receipt", "digital_receipt", "deposit_receipt", "deposit_apply", "credit", "refund", "deposit_refund", "package_adjustment"} {
		v := base
		v.Kind = kind
		switch kind {
		case "digital_receipt":
			v.Method = "digital"
		case "deposit_receipt", "deposit_refund":
			v.InvoiceID = ""
		case "deposit_apply":
			v.Method = "deposit"
		case "credit", "package_adjustment":
			v.Method = "internal"
		}
		lines, total, e := settlementLines(v, cash, ar, cash)
		if e != nil || len(lines) < 2 || total.String() != "100.0000" {
			t.Fatalf("%s: invalid conserved lines %v %s %v", kind, lines, total.String(), e)
		}
	}
	for _, v := range []financeapi.SettlementInput{{Kind: "package_adjustment", Method: "internal", InvoiceID: "invoice", Amount: "-10", PatientAmount: "-6", PayerAmount: "-4"}, {Kind: "package_adjustment", Method: "internal", InvoiceID: "invoice", Amount: "0", PatientAmount: "10", PayerAmount: "-10"}} {
		if _, total, e := settlementLines(v, cash, ar, cash); e != nil || total.Sign() <= 0 {
			t.Fatal("signed package allocation not balanced", e)
		}
	}
	for _, shares := range [][2]string{{"10", "-10"}, {"-10", "10"}} {
		v := financeapi.SettlementInput{Kind: "package_adjustment", Method: "internal", InvoiceID: "invoice", Amount: "0", PatientAmount: shares[0], PayerAmount: shares[1]}
		lines, total, e := settlementLines(v, cash, ar, cash)
		if e != nil || total.String() != "10.0000" || len(lines) != 2 {
			t.Fatal("AR share transfer must not inflate gross revenue", e)
		}
		for _, l := range lines {
			if l.Dimension != "patient_ar" && l.Dimension != "payer_ar" {
				t.Fatal("zero-net share change created discount/revenue", l)
			}
		}
		if lines[0].DR != "10.0000" || lines[1].CR != "10.0000" || shares[0] == "10" && lines[0].Dimension != "patient_ar" || shares[0] == "-10" && lines[0].Dimension != "payer_ar" {
			t.Fatal("wrong AR transfer direction", lines)
		}
	}
	for _, amount := range []string{"1.0001", "NaN", "Infinity", "1e2", "99999999999999999", "-1"} {
		v := base
		v.Kind = "cash_receipt"
		v.Amount = amount
		v.PatientAmount = amount
		if _, _, e := settlementLines(v, cash, ar, cash); e == nil {
			t.Fatalf("invalid whole-IDR receipt accepted %s", amount)
		}
	}
	v := base
	v.Kind = "cash_receipt"
	v.PatientAmount = "99"
	if _, _, e := settlementLines(v, cash, ar, cash); e == nil {
		t.Fatal("unbalanced allocation accepted")
	}
}

func TestSettlementPostgresIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires migrated dedicated _test database")
	}
	u, e := url.Parse(dsn)
	if e != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("dedicated _test database required")
	}
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal("connect dedicated PostgreSQL")
	}
	sqlDB, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	id := func() string { v, e := audit.NewID(); must(e); return v }
	fac, actor, reviewer := id(), id(), id()
	now := time.Now().UTC()
	ctx := context.Background()
	for _, a := range []string{actor, reviewer} {
		must(db.Exec("INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,'Synthetic Finance Actor','unused','admin',?,?)", a, a+"@example.test", fac, id()).Error)
	}
	testutil.Chart{Patient: "SYN_PATIENT_AR", Payer: "SYN_PAYER_AR", Revenue: "SYN_UNBILLED", Cash: "SYN_CASH", Bank: "SYN_BANK", Deposit: "SYN_DEPOSIT", Discount: "SYN_DISCOUNT"}.Activate(t, db, fac, actor, reviewer)
	ar := Mapping{ID: id(), FacilityID: fac, Code: "SYN_AR", Name: "Synthetic AR Mapping", PatientARAccount: "SYN_PATIENT_AR", PayerARAccount: "SYN_PAYER_AR", UnbilledRevenueAccount: "SYN_UNBILLED", EffectiveAt: now.Add(-time.Hour), Revision: 1, Version: 1, Status: "active", CreatedBy: actor, LastEditedBy: actor, SubmittedBy: &actor, ReviewedBy: &reviewer, ReviewedAt: &now, CreatedAt: now, UpdatedAt: now}
	ar.LineageID = ar.ID
	must(db.Create(&ar).Error)
	cash := CashMapping{ID: id(), FacilityID: fac, Code: "SYN_CASH_MAP", Name: "Synthetic Settlement Mapping", CashAccount: "SYN_CASH", BankAccount: "SYN_BANK", DepositLiabilityAccount: "SYN_DEPOSIT", DiscountAccount: "SYN_DISCOUNT", EffectiveAt: now.Add(-time.Hour), Revision: 1, Version: 1, Status: "active", CreatedBy: actor, LastEditedBy: actor, SubmittedBy: &actor, ReviewedBy: &reviewer, ReviewedAt: &now, CreatedAt: now, UpdatedAt: now}
	cash.LineageID = cash.ID
	must(db.Create(&cash).Error)
	s := New(db)
	in := financeapi.SettlementInput{FacilityID: fac, SourceKey: "t11:receipt:" + id(), SourceID: id(), Kind: "cash_receipt", Method: "cash", Party: "patient", PatientID: id(), InvoiceID: id(), PaymentID: id(), ARMappingID: ar.ID, Amount: "9007199254740993", PatientAmount: "9007199254740993", PayerAmount: "0", OccurredAt: now, ActorID: actor}
	if _, e = s.RecordSettlement(ctx, db, in); e == nil {
		t.Fatal("nontransactional recorder accepted")
	}
	var first json.RawMessage
	must(db.Transaction(func(tx *gorm.DB) error { var e error; first, e = s.RecordSettlement(ctx, tx, in); return e }))
	must(db.Transaction(func(tx *gorm.DB) error {
		again, e := s.RecordSettlement(ctx, tx, in)
		var original, replay any
		if e == nil {
			must(json.Unmarshal(first, &original))
			must(json.Unmarshal(again, &replay))
			if !reflect.DeepEqual(original, replay) {
				t.Fatal("exact replay changed receipt")
			}
		}
		return e
	}))
	var n int64
	must(db.Model(&SettlementIntent{}).Where("facility_id=?", fac).Count(&n).Error)
	if n != 1 {
		t.Fatal("replay duplicated intent")
	}
	changed := in
	changed.Amount = "1"
	changed.PatientAmount = "1"
	if e = db.Transaction(func(tx *gorm.DB) error { _, e := s.RecordSettlement(ctx, tx, changed); return e }); e == nil {
		t.Fatal("source key accepted different money")
	}
	var stored SettlementIntent
	must(json.Unmarshal(first, &stored))
	if stored.Amount != "9007199254740993.0000" || stored.TotalDR != stored.TotalCR || stored.Status != "native_pending" {
		t.Fatal("precision/status lost")
	}
	if e = db.Exec("UPDATE finance.settlement_intents SET status='posted' WHERE id=?", stored.ID).Error; e == nil {
		t.Fatal("runtime marked settlement posted")
	}
	if e = db.Exec("DELETE FROM finance.settlement_intents WHERE id=?", stored.ID).Error; e == nil {
		t.Fatal("runtime deleted settlement evidence")
	}
	bad := stored
	bad.ID = id()
	bad.SourceKey = "t11:tampered:" + id()
	bad.Lines = json.RawMessage(`[{"account_code":"WRONG","dimension":"cash","dr":"9007199254740993.0000","cr":"0.0000"},{"account_code":"SYN_PATIENT_AR","dimension":"patient_ar","dr":"0.0000","cr":"9007199254740993.0000"}]`)
	if e = db.Create(&bad).Error; e == nil {
		t.Fatal("SQL accepted account outside approved snapshot")
	}
	rollback := in
	rollback.SourceKey = "t11:rollback:" + id()
	rollback.SourceID = id()
	sentinel := "synthetic caller rollback"
	e = db.Transaction(func(tx *gorm.DB) error {
		if _, e := s.RecordSettlement(ctx, tx, rollback); e != nil {
			return e
		}
		return invalid(sentinel)
	})
	if e == nil {
		t.Fatal("caller did not roll back")
	}
	must(db.Model(&SettlementIntent{}).Where("facility_id=?", fac).Count(&n).Error)
	if n != 1 {
		t.Fatal("caller rollback left settlement intent")
	}
	t.Run("historical receivable and deposit mappings survive revisions", func(t *testing.T) {
		must := func(e error) {
			t.Helper()
			if e != nil {
				t.Fatal(e)
			}
		}
		depositID := id()
		packageIn := financeapi.SettlementInput{FacilityID: fac, SourceID: id(), Kind: "package_adjustment", Method: "internal", Party: "both", PatientID: in.PatientID, InvoiceID: in.InvoiceID, ARMappingID: ar.ID, Amount: "-10", PatientAmount: "-6", PayerAmount: "-4", OccurredAt: now, ActorID: actor}
		packageIn.SourceKey = "billing:package_adjustment:" + packageIn.SourceID
		var packageRaw json.RawMessage
		must(db.Transaction(func(tx *gorm.DB) error { var e error; packageRaw, e = s.RecordSettlement(ctx, tx, packageIn); return e }))
		var packageOriginal SettlementIntent
		must(json.Unmarshal(packageRaw, &packageOriginal))
		depositIn := financeapi.SettlementInput{FacilityID: fac, SourceKey: "t11:deposit:" + depositID, SourceID: depositID, Kind: "deposit_receipt", Method: "cash", Party: "patient", PatientID: in.PatientID, PaymentID: depositID, Amount: "100", PatientAmount: "100", PayerAmount: "0", OccurredAt: now, ActorID: actor}
		must(db.Transaction(func(tx *gorm.DB) error { _, e := s.RecordSettlement(ctx, tx, depositIn); return e }))
		must(db.Model(&cash).Updates(map[string]any{"status": "retired", "version": 2, "updated_at": time.Now().UTC()}).Error)
		testutil.Chart{Patient: "SYN_NEW_PATIENT_AR", Payer: "SYN_NEW_PAYER_AR", Revenue: "SYN_NEW_UNBILLED", Cash: "SYN_NEW_CASH", Bank: "SYN_NEW_BANK", Deposit: "SYN_NEW_DEPOSIT", Discount: "SYN_NEW_DISCOUNT"}.Activate(t, db, fac, actor, reviewer)
		cashNext := cash
		cashNext.ID = id()
		cashNext.Revision = 2
		cashNext.Version = 1
		cashNext.Status = "active"
		cashNext.CashAccount = "SYN_NEW_CASH"
		cashNext.BankAccount = "SYN_NEW_BANK"
		cashNext.DepositLiabilityAccount = "SYN_NEW_DEPOSIT"
		cashNext.DiscountAccount = "SYN_NEW_DISCOUNT"
		must(db.Create(&cashNext).Error)
		must(db.Model(&ar).Updates(map[string]any{"status": "retired", "version": 2, "updated_at": time.Now().UTC()}).Error)
		arNext := ar
		arNext.ID = id()
		arNext.Revision = 2
		arNext.Version = 1
		arNext.Status = "active"
		arNext.PatientARAccount = "SYN_NEW_PATIENT_AR"
		arNext.PayerARAccount = "SYN_NEW_PAYER_AR"
		arNext.UnbilledRevenueAccount = "SYN_NEW_UNBILLED"
		must(db.Create(&arNext).Error)
		payment := in
		payment.SourceID = id()
		payment.SourceKey = "t11:historical-invoice:" + payment.SourceID
		payment.PaymentID = payment.SourceID
		payment.Amount = "20"
		payment.PatientAmount = "20"
		payment.ARMappingID = ar.ID
		var raw json.RawMessage
		must(db.Transaction(func(tx *gorm.DB) error { var e error; raw, e = s.RecordSettlement(ctx, tx, payment); return e }))
		var result SettlementIntent
		must(json.Unmarshal(raw, &result))
		if result.ARMappingID != ar.ID || result.CashMappingID != cashNext.ID || !strings.Contains(string(result.Lines), ar.PatientARAccount) || strings.Contains(string(result.Lines), arNext.PatientARAccount) {
			t.Fatal("old invoice AR silently moved to current mapping")
		}
		apply := payment
		apply.SourceID = id()
		apply.SourceKey = "t11:historical-deposit:" + apply.SourceID
		apply.Kind = "deposit_apply"
		apply.Method = "deposit"
		apply.PaymentID = depositID
		must(db.Transaction(func(tx *gorm.DB) error { var e error; raw, e = s.RecordSettlement(ctx, tx, apply); return e }))
		must(json.Unmarshal(raw, &result))
		if result.DepositMappingID != cash.ID || !strings.Contains(string(result.Lines), cash.DepositLiabilityAccount) || strings.Contains(string(result.Lines), cashNext.DepositLiabilityAccount) {
			t.Fatal("old deposit liability silently moved to current mapping")
		}
		checkRetire := func(expected string) {
			t.Helper()
			err := db.Exec(`UPDATE finance.accounts SET status='retired', version=version+1, retired_by=?, retired_at=now(), retire_reason='Synthetic historical deposit' WHERE facility_id=? AND code=?`, reviewer, fac, cash.DepositLiabilityAccount).Error
			var pg *pgconn.PgError
			if !errors.As(err, &pg) || pg.ConstraintName != expected {
				t.Fatalf("expected %s: %v", expected, err)
			}
		}
		// After applying 20 of the original 100, the old liability is needed
		// even if all original journal lines were already posted.
		checkRetire("finance_coa_historical_deposit")
		refund := depositIn
		refund.Kind = "deposit_refund"
		refund.SourceID = id()
		refund.SourceKey = "t11:historical-refund:" + refund.SourceID
		refund.Amount, refund.PatientAmount = "80", "80"
		must(db.Transaction(func(tx *gorm.DB) error { _, e := s.RecordSettlement(ctx, tx, refund); return e }))
		// The obligation is closed, but the resulting entries still await posting.
		checkRetire("finance_coa_unposted_reference")
		reverse := packageIn
		reverse.SourceID = id()
		reverse.SourceKey = "billing:package_adjustment:" + reverse.SourceID + ":" + packageIn.SourceID
		reverse.ReversePackageLineID = packageIn.SourceID
		reverse.Amount = "10"
		reverse.PatientAmount = "6"
		reverse.PayerAmount = "4"
		// A failed caller must leave the original reversible.
		if e := db.Transaction(func(tx *gorm.DB) error {
			if _, e := s.RecordSettlement(ctx, tx, reverse); e != nil {
				return e
			}
			return invalid("caller rollback")
		}); e == nil {
			t.Fatal("missing rollback")
		}
		must(db.Transaction(func(tx *gorm.DB) error { var e error; raw, e = s.RecordSettlement(ctx, tx, reverse); return e }))
		var reversal SettlementIntent
		must(json.Unmarshal(raw, &reversal))
		if reversal.ReversalOfIntentID == nil || *reversal.ReversalOfIntentID != packageOriginal.ID || reversal.CashMappingID != cash.ID || reversal.ARMappingID != ar.ID {
			t.Fatal("package reversal moved historical mappings")
		}
		var originalLines, reversedLines []Line
		must(json.Unmarshal(packageOriginal.Lines, &originalLines))
		must(json.Unmarshal(reversal.Lines, &reversedLines))
		for i := range originalLines {
			originalLines[i].DR, originalLines[i].CR = originalLines[i].CR, originalLines[i].DR
		}
		if !reflect.DeepEqual(originalLines, reversedLines) {
			t.Fatal("package reversal did not exactly swap DR/CR")
		}
		must(db.Transaction(func(tx *gorm.DB) error { _, e := s.RecordSettlement(ctx, tx, reverse); return e }))
		duplicate := reverse
		duplicate.SourceID = id()
		duplicate.SourceKey = "billing:package_adjustment:" + duplicate.SourceID + ":" + packageIn.SourceID
		if e := db.Transaction(func(tx *gorm.DB) error { _, e := s.RecordSettlement(ctx, tx, duplicate); return e }); e == nil {
			t.Fatal("second package reversal accepted")
		}
		// SQL rejects a forged reversal even when its lines still balance.
		forged := reversal
		forged.ID = id()
		forged.SourceKey = "t11:forged-reversal:" + forged.ID
		forged.Amount = "11"
		forged.PatientAmount = "7"
		if e := db.Create(&forged).Error; e == nil {
			t.Fatal("database accepted forged package reversal")
		}
	})
	t.Run("verified provider is not an inactive cashier session", func(t *testing.T) {
		must := func(e error) {
			t.Helper()
			if e != nil {
				t.Fatal(e)
			}
		}
		must(db.Exec("UPDATE iam.users SET active=false WHERE id=?", actor).Error)
		cashAttempt := in
		cashAttempt.SourceID = id()
		cashAttempt.SourceKey = "t11:inactive-cash:" + cashAttempt.SourceID
		if e := db.Transaction(func(tx *gorm.DB) error { _, e := s.RecordSettlement(ctx, tx, cashAttempt); return e }); e == nil {
			t.Fatal("inactive cashier recorded money")
		}
		provider := cashAttempt
		provider.SourceID = id()
		provider.SourceKey = "t11:provider:" + provider.SourceID
		provider.Kind = "digital_receipt"
		provider.Method = "digital"
		provider.ActorID = ""
		provider.VerifiedProvider = "synthetic-v1"
		provider.ProviderEventID = "SYNTHETIC_CALLBACK_EVENT_1"
		provider.Amount = "3"
		provider.PatientAmount = "3"
		var raw json.RawMessage
		must(db.Transaction(func(tx *gorm.DB) error { var e error; raw, e = s.RecordSettlement(ctx, tx, provider); return e }))
		var result SettlementIntent
		must(json.Unmarshal(raw, &result))
		if result.VerifiedProvider != provider.VerifiedProvider || result.ProviderEventID != provider.ProviderEventID {
			t.Fatal("provider identity was not retained")
		}
		var rows int64
		must(db.Table("audit.events").Where("facility_id=? AND object_id=? AND actor_id IS NULL AND details->>'actor_kind'='provider'", fac, result.ID).Count(&rows).Error)
		if rows != 1 {
			t.Fatal("automatic provider confirmation impersonated a cashier")
		}
		bad := provider
		bad.SourceKey = "t11:bad-provider:" + id()
		bad.Method = "cash"
		if e := db.Transaction(func(tx *gorm.DB) error { _, e := s.RecordSettlement(ctx, tx, bad); return e }); e == nil {
			t.Fatal("provider authority used for cash receipt")
		}
	})
}
