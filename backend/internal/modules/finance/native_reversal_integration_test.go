//go:build aluraya_testfixture

package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"sync"
	"testing"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type reversalFixture struct {
	Facility, Maker, Checker, Clinician string
	Journals                            map[string]string
	Periods                             map[string]struct{ ID, Date string }
}

func TestNativeReversalIntegration(t *testing.T) {
	if os.Getenv("ALURAYA_NATIVE_REVERSAL_TEST") != "1" {
		t.Skip("requires disposable synthetic reversal fixture")
	}
	dsn := os.Getenv("TEST_DATABASE_URL")
	u, err := url.Parse(dsn)
	if err != nil || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1") || !regexp.MustCompile(`^/aluraya_t19_journal_[0-9]+_[a-f0-9]+_test$`).MatchString(u.Path) {
		t.Fatal("requires disposable synthetic T19 database")
	}
	var f reversalFixture
	if json.Unmarshal([]byte(os.Getenv("ALURAYA_SYNTHETIC_REVERSAL_FIXTURE")), &f) != nil {
		t.Fatal("invalid fixture")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("connect synthetic DB")
	}
	raw, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	svc := fixtureService(db)
	id := func() string {
		x, e := audit.NewID()
		if e != nil {
			t.Fatal(e)
		}
		return x
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if e := db.Exec(q, args...).Error; e != nil {
			t.Fatalf("synthetic SQL: %v", e)
		}
	}
	count := func(table, where string, args ...any) int64 {
		t.Helper()
		var n int64
		q := db.Table(table)
		if where != "" {
			q = q.Where(where, args...)
		}
		if e := q.Count(&n).Error; e != nil {
			t.Fatal(e)
		}
		return n
	}
	status := func(err error, want int) {
		t.Helper()
		var p *problem
		if !errors.As(err, &p) || p.Status != want {
			t.Fatalf("wanted status %d, got %v", want, err)
		}
	}
	requireError := func(err error) {
		t.Helper()
		if err == nil {
			t.Fatal("expected failure")
		}
	}
	principal := identityapi.Principal{ID: f.Maker, FacilityID: f.Facility, Role: "admin", MFAEnabled: true, MFAAuthenticated: true}
	ctx := func(p identityapi.Principal) context.Context {
		return identityapi.SyntheticPrincipalContext(context.Background(), p)
	}
	ownerID := id()
	exec(`INSERT INTO finance.gl_owner_decisions(id,facility_id,mode,reason,evidence_ref,status,version,created_by,last_edited_by,created_at,updated_at) VALUES(?,?,'native','Synthetic native ledger selection','SYN-NATIVE','draft',1,?,?,now(),now())`, ownerID, f.Facility, f.Maker, f.Maker)
	exec(`UPDATE finance.gl_owner_decisions SET status='submitted',submitted_by=?,version=version+1,updated_at=now() WHERE id=?`, f.Maker, ownerID)
	exec(`UPDATE finance.gl_owner_decisions SET status='approved',reviewed_by=?,reviewed_at=now(),version=version+1,updated_at=now() WHERE id=?`, f.Checker, ownerID)
	entries := map[string]nativePostingResult{}
	for _, label := range []string{"charge", "settlement", "audit", "race_cancel", "race_reversal", "retire", "snapshot"} {
		var j Journal
		if e := db.Where("id=? AND facility_id=?", f.Journals[label], f.Facility).Take(&j).Error; e != nil {
			t.Fatal("journal missing", label)
		}
		out, e := svc.postNativeJournal(ctx(principal), nativePostingInput{JournalID: j.ID, ExpectedVersion: j.Version, RequestKey: id(), RequestID: "synthetic-reversal-post"})
		if e != nil {
			t.Fatalf("post %s: %v", label, e)
		}
		entries[label] = out
	}
	revIn := func(label, period string) nativeReversalInput {
		return nativeReversalInput{OriginalEntryID: entries[label].EntryID, PeriodID: f.Periods[period].ID, AccountingDate: f.Periods[period].Date, Reason: "Synthetic reversal correction reason", EvidenceRef: "SYN-REV-EVIDENCE", RequestKey: id(), RequestID: "synthetic-reversal-test"}
	}
	call := func(in nativeReversalInput) (nativeReversalResult, error) {
		return svc.reverseNativeEntry(ctx(principal), in)
	}
	waitForLock := func(table string) {
		t.Helper()
		for i := 0; i < 150; i++ {
			var n int64
			if e := db.Raw(`SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query ILIKE ? AND query ILIKE '%FOR UPDATE%'`, "%"+table+"%").Scan(&n).Error; e != nil {
				t.Fatal(e)
			}
			if n > 0 {
				return
			}
			time.Sleep(30 * time.Millisecond)
		}
		t.Fatalf("writer did not wait on %s lock", table)
	}
	t.Run("identity validation and input boundaries", func(t *testing.T) {
		in := revIn("charge", "normal")
		_, e := svc.reverseNativeEntry(context.Background(), in)
		status(e, 403)
		for _, p := range []identityapi.Principal{{ID: f.Maker, FacilityID: f.Facility, Role: "admin", MFAEnabled: true}, {ID: f.Maker, FacilityID: f.Facility, Role: "admin", MFAAuthenticated: true}, {ID: f.Clinician, FacilityID: f.Facility, Role: "clinician", MFAEnabled: true, MFAAuthenticated: true}, {ID: f.Maker, FacilityID: id(), Role: "admin", MFAEnabled: true, MFAAuthenticated: true}, {ID: f.Clinician, FacilityID: f.Facility, Role: "admin", MFAEnabled: true, MFAAuthenticated: true}} {
			_, e = svc.reverseNativeEntry(ctx(p), in)
			status(e, 403)
		}
		invalid := in
		invalid.Reason = "short"
		_, e = call(invalid)
		status(e, 422)
		invalid = in
		invalid.AccountingDate = "not-a-date"
		_, e = call(invalid)
		status(e, 422)
		invalid = in
		invalid.RequestKey = "bad-key"
		_, e = call(invalid)
		status(e, 422)
		invalid = in
		invalid.AccountingDate = "2000-01-01"
		_, e = call(invalid)
		status(e, 422)
		invalid = in
		invalid.AccountingDate = f.Periods["cancel"].Date
		_, e = call(invalid)
		status(e, 422)
		exec("UPDATE iam.users SET active=false WHERE id=?", f.Maker)
		_, e = call(in)
		status(e, 403)
		exec("UPDATE iam.users SET active=true WHERE id=?", f.Maker)
		exec("UPDATE iam.users SET role='clinician' WHERE id=?", f.Maker)
		_, e = call(in)
		status(e, 403)
		exec("UPDATE iam.users SET role='admin' WHERE id=?", f.Maker)
	})
	t.Run("audit failure rolls back reversal and request", func(t *testing.T) {
		exec(`CREATE FUNCTION audit.synthetic_block_native_reversal() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.native_ledger.reversal' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$`)
		exec(`CREATE TRIGGER synthetic_block_native_reversal BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_native_reversal()`)
		in := revIn("audit", "normal")
		_, e := call(in)
		requireError(e)
		exec(`DROP TRIGGER synthetic_block_native_reversal ON audit.events`)
		exec(`DROP FUNCTION audit.synthetic_block_native_reversal()`)
		if count("finance.native_ledger_reversals", "original_entry_id=?", in.OriginalEntryID) != 0 || count("finance.native_reversal_requests", "request_key=?", in.RequestKey) != 0 {
			t.Fatal("audit failure left partial reversal")
		}
	})
	t.Run("period cancellation before reversal", func(t *testing.T) {
		period := f.Periods["race_cancel"]
		tx := db.Begin()
		if tx.Error != nil {
			t.Fatal(tx.Error)
		}
		defer tx.Rollback()
		if e := tx.Exec(`UPDATE finance.periods SET status='cancelled',cancelled_by=?,cancelled_at=now(),cancel_reason='Synthetic concurrent reversal cancellation',version=version+1,updated_at=now() WHERE id=?`, f.Checker, period.ID).Error; e != nil {
			t.Fatal(e)
		}
		in := revIn("race_cancel", "race_cancel")
		done := make(chan error, 1)
		go func() { _, e := call(in); done <- e }()
		waitForLock("periods")
		if e := tx.Commit().Error; e != nil {
			t.Fatal(e)
		}
		status(<-done, 409)
		if count("finance.native_ledger_reversals", "original_entry_id=?", in.OriginalEntryID) != 0 {
			t.Fatal("cancelled period produced reversal")
		}
	})
	t.Run("reversal before period cancellation", func(t *testing.T) {
		exec(`CREATE FUNCTION audit.synthetic_pause_native_reversal() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.native_ledger.reversal' THEN PERFORM pg_sleep(2); END IF; RETURN NEW; END $$`)
		exec(`CREATE TRIGGER synthetic_pause_native_reversal BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_pause_native_reversal()`)
		defer func() {
			exec(`DROP TRIGGER synthetic_pause_native_reversal ON audit.events`)
			exec(`DROP FUNCTION audit.synthetic_pause_native_reversal()`)
		}()
		in := revIn("race_reversal", "race_reversal")
		done := make(chan error, 1)
		go func() { _, e := call(in); done <- e }()
		waiting := false
		for i := 0; i < 150; i++ {
			var n int64
			if e := db.Raw(`SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event='PgSleep'`).Scan(&n).Error; e != nil {
				t.Fatal(e)
			}
			if n > 0 {
				waiting = true
				break
			}
			time.Sleep(30 * time.Millisecond)
		}
		if !waiting {
			t.Fatal("writer not in locked audit")
		}
		e := db.Exec(`UPDATE finance.periods SET status='cancelled',cancelled_by=?,cancelled_at=now(),cancel_reason='Synthetic cancellation racing reversal',version=version+1,updated_at=now() WHERE id=?`, f.Checker, in.PeriodID).Error
		requireError(e)
		if e = <-done; e != nil {
			t.Fatal(e)
		}
	})
	t.Run("repeatable read period cancellation fails closed", func(t *testing.T) {
		tx := db.Begin(&sql.TxOptions{Isolation: sql.LevelRepeatableRead})
		if tx.Error != nil {
			t.Fatal(tx.Error)
		}
		defer tx.Rollback()
		var n int64
		if e := tx.Table("finance.periods").Count(&n).Error; e != nil {
			t.Fatal(e)
		}
		// The transaction snapshot predates a successful reversal on this period.
		// A stale snapshot must not bypass the period guard.
		if _, e := call(revIn("snapshot", "snapshot")); e != nil {
			t.Fatal(e)
		}
		e := tx.Exec(`UPDATE finance.periods SET status='cancelled',cancelled_by=?,cancelled_at=now(),cancel_reason='Synthetic repeatable read cancellation',version=version+1,updated_at=now() WHERE id=?`, f.Checker, f.Periods["snapshot"].ID).Error
		requireError(e)
	})
	var chargeInput nativeReversalInput
	var chargeResult nativeReversalResult
	t.Run("atomic exact inversion and idempotency", func(t *testing.T) {
		in := revIn("charge", "normal")
		chargeInput = in
		var wg sync.WaitGroup
		var mu sync.Mutex
		outs := []nativeReversalResult{}
		errs := []error{}
		for i := 0; i < 5; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				r, e := call(in)
				mu.Lock()
				defer mu.Unlock()
				outs = append(outs, r)
				errs = append(errs, e)
			}()
		}
		wg.Wait()
		created := 0
		for i, e := range errs {
			if e != nil {
				t.Fatalf("reversal retry failed %v", e)
			}
			if !outs[i].Replayed {
				created++
			}
			if outs[i].ReversalID != outs[0].ReversalID {
				t.Fatal("duplicate reversal IDs")
			}
		}
		if created != 1 {
			t.Fatalf("expected one creation, got %d", created)
		}
		chargeResult = outs[0]
		var original nativePostingEntry
		var reversal nativeReversal
		if e := db.Where("id=?", in.OriginalEntryID).Take(&original).Error; e != nil {
			t.Fatal(e)
		}
		if e := db.Where("id=?", chargeResult.ReversalID).Take(&reversal).Error; e != nil {
			t.Fatal(e)
		}
		var sourceLines, inverseLines []map[string]any
		if json.Unmarshal(original.Lines, &sourceLines) != nil || json.Unmarshal(reversal.Lines, &inverseLines) != nil || len(sourceLines) == 0 || len(sourceLines) != len(inverseLines) {
			t.Fatal("line snapshot malformed")
		}
		for i, x := range sourceLines {
			y := inverseLines[i]
			if x["dr"] != y["cr"] || x["cr"] != y["dr"] {
				t.Fatal("amount not exactly swapped")
			}
			x["dr"], x["cr"] = x["cr"], x["dr"]
			if !reflect.DeepEqual(x, y) {
				t.Fatal("non-monetary original snapshot changed")
			}
		}
		if reversal.TotalDR != original.TotalCR || reversal.TotalCR != original.TotalDR || reversal.BindingID != original.BindingID || reversal.OwnerID != original.OwnerID {
			t.Fatal("reversal metadata mismatch")
		}
		if count("finance.native_ledger_entries", "id=?", in.OriginalEntryID) != 1 || count("finance.gl_owner_bindings", "id=?", original.BindingID) != 1 || count("finance.native_ledger_reversals", "original_entry_id=?", in.OriginalEntryID) != 1 || count("finance.native_reversal_requests", "request_key=?", in.RequestKey) != 1 {
			t.Fatal("wrong event counts")
		}
		mismatch := in
		mismatch.Reason = "Synthetic different reversal reason"
		_, e := call(mismatch)
		status(e, 409)
		duplicate := in
		duplicate.RequestKey = id()
		_, e = call(duplicate)
		status(e, 409)
		replay, e := call(in)
		if e != nil || !replay.Replayed || replay.ReversalID != chargeResult.ReversalID {
			t.Fatal("invalid replay")
		}
		p := principal
		p.MFAAuthenticated = false
		_, e = svc.reverseNativeEntry(ctx(p), in)
		status(e, 403)
		exec("UPDATE iam.users SET active=false WHERE id=?", f.Maker)
		_, e = call(in)
		status(e, 403)
		exec("UPDATE iam.users SET active=true WHERE id=?", f.Maker)
		var state interface{ SQLState() string }
		e = db.Transaction(func(tx *gorm.DB) error {
			if e := tx.Exec("SET LOCAL ROLE aluraya_runtime").Error; e != nil {
				return e
			}
			return tx.Exec("INSERT INTO finance.native_ledger_reversals DEFAULT VALUES").Error
		})
		if e == nil || !errors.As(e, &state) || state.SQLState() != "42501" {
			t.Fatal("runtime cannot insert reversal")
		}
		e = db.Transaction(func(tx *gorm.DB) error {
			if e := tx.Exec("SET LOCAL ROLE aluraya_runtime").Error; e != nil {
				return e
			}
			return tx.Exec("INSERT INTO finance.native_reversal_requests DEFAULT VALUES").Error
		})
		if e == nil || !errors.As(e, &state) || state.SQLState() != "42501" {
			t.Fatal("runtime cannot insert request")
		}
		requireError(db.Exec("UPDATE finance.native_ledger_reversals SET reason='Modified synthetic reason' WHERE id=?", chargeResult.ReversalID).Error)
		requireError(db.Exec("DELETE FROM finance.native_ledger_reversals WHERE id=?", chargeResult.ReversalID).Error)
		requireError(db.Exec(`UPDATE finance.journals SET status='withdraw_pending',withdrawal_requested_by=?,withdrawal_requested_at=now(),withdrawal_reason='Synthetic withdrawal after reversal',version=version+1,updated_at=now() WHERE id=?`, f.Maker, f.Journals["charge"]).Error)
		requireError(db.Exec(`UPDATE finance.gl_owner_decisions SET status='draft',submitted_by=NULL,reviewed_by=NULL,reviewed_at=NULL,last_edited_by=?,version=version+1,updated_at=now() WHERE id=?`, f.Maker, ownerID).Error)
	})
	t.Run("database rejects tampered inverted snapshot despite equal totals", func(t *testing.T) {
		fakeID := id()
		e := db.Exec(`INSERT INTO finance.native_ledger_reversals(id,facility_id,original_entry_id,owner_id,owner_version,binding_id,period_id,accounting_date,currency,total_dr,total_cr,lines,reason,evidence_ref,actor_id,created_at)
          SELECT ?,r.facility_id,o.id,r.owner_id,r.owner_version,o.binding_id,r.period_id,r.accounting_date,r.currency,r.total_dr,r.total_cr,
          jsonb_set(r.lines,'{0,account_code}',to_jsonb('TAMPERED'::text)),r.reason,r.evidence_ref,r.actor_id,now()
          FROM finance.native_ledger_reversals r JOIN finance.native_ledger_entries o ON o.id=? WHERE r.id=?`, fakeID, entries["audit"].EntryID, chargeResult.ReversalID).Error
		var state interface{ SQLState() string }
		if e == nil || !errors.As(e, &state) || state.SQLState() != "23514" {
			t.Fatalf("tampered equal-total snapshot should fail trigger: %v", e)
		}
		if count("finance.native_ledger_reversals", "id=?", fakeID) != 0 {
			t.Fatal("tampered reversal was stored")
		}
	})

	// The staged upgrade deliberately runs this legacy scenario at schema 68,
	// before retirement of actively mapped accounts was disallowed in 89.
	t.Run("legacy retired account prevents reversal; replay remains stable", func(t *testing.T) {
		var entry nativePostingEntry
		if e := db.Where("id=?", entries["retire"].EntryID).Take(&entry).Error; e != nil {
			t.Fatal(e)
		}
		var lines []journalLine
		if json.Unmarshal(entry.Lines, &lines) != nil || len(lines) == 0 {
			t.Fatal("missing lines")
		}
		tx := db.Begin()
		if tx.Error != nil {
			t.Fatal(tx.Error)
		}
		defer tx.Rollback()
		if e := tx.Exec(`UPDATE finance.accounts SET status='retired',retired_by=?,retired_at=now(),retire_reason='Synthetic reversal account retirement',version=version+1,updated_at=now() WHERE id=?`, f.Maker, lines[0].AccountID).Error; e != nil {
			t.Fatal(e)
		}
		in := revIn("retire", "normal")
		done := make(chan error, 1)
		go func() { _, e := call(in); done <- e }()
		waitForLock("accounts")
		if e := tx.Commit().Error; e != nil {
			t.Fatal(e)
		}
		status(<-done, 409)
		if count("finance.native_ledger_reversals", "original_entry_id=?", in.OriginalEntryID) != 0 {
			t.Fatal("retired account reversed")
		}
		r, e := call(chargeInput)
		if e != nil || !r.Replayed || r.ReversalID != chargeResult.ReversalID {
			t.Fatal("replay changed after account retirement")
		}
	})
}
