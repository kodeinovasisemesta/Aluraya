//go:build aluraya_testfixture

package finance

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"regexp"
	"sync"
	"testing"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type postingFixture struct {
	Facility, Maker, Checker, Clinician string
	Journals                            map[string]string
	CancelledPeriod                     string
}

// Uses real owner-composed synthetic charge/receipt journals prepared by the
// isolated T11 runner. The testing principal helper is never built normally.
func TestNativePostingIntegration(t *testing.T) {
	if os.Getenv("ALURAYA_NATIVE_POST_TEST") != "1" {
		t.Skip("requires explicitly enabled isolated synthetic fixture")
	}
	dsn := os.Getenv("TEST_DATABASE_URL")
	u, e := url.Parse(dsn)
	if e != nil || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1") || !regexp.MustCompile(`^/aluraya_t19_journal_[0-9]+_[a-f0-9]+_test$`).MatchString(u.Path) {
		t.Fatal("requires disposable T19 synthetic database")
	}
	var f postingFixture
	if e = json.Unmarshal([]byte(os.Getenv("ALURAYA_SYNTHETIC_POST_FIXTURE")), &f); e != nil {
		t.Fatal("invalid synthetic fixture")
	}
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal("connect synthetic database")
	}
	raw, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = raw.Close() })
	svc := fixtureService(db)
	id := func() string {
		v, err := audit.NewID()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if err := db.Exec(q, args...).Error; err != nil {
			t.Fatalf("synthetic DB operation failed: %v", err)
		}
	}
	principal := identityapi.Principal{ID: f.Maker, FacilityID: f.Facility, Role: "admin", MFAEnabled: true, MFAAuthenticated: true}
	ctx := func(p identityapi.Principal) context.Context {
		return identityapi.SyntheticPrincipalContext(context.Background(), p)
	}
	version := func(label string) int64 {
		t.Helper()
		var j Journal
		if err := db.Select("id", "version").Where("id=?", f.Journals[label]).Take(&j).Error; err != nil {
			t.Fatal("fixture journal missing")
		}
		return j.Version
	}
	input := func(label string) nativePostingInput {
		return nativePostingInput{JournalID: f.Journals[label], RequestKey: id(), RequestID: "synthetic-native-post-test", ExpectedVersion: version(label)}
	}
	expectStatus := func(err error, want int) {
		t.Helper()
		var p *problem
		if !errors.As(err, &p) || p.Status != want {
			t.Fatalf("expected problem %d, got %v", want, err)
		}
	}
	requireError := func(err error) {
		t.Helper()
		if err == nil {
			t.Fatal("expected operation to fail")
		}
	}
	count := func(table, where string, args ...any) int64 {
		t.Helper()
		var n int64
		q := db.Table(table)
		if where != "" {
			q = q.Where(where, args...)
		}
		if err := q.Count(&n).Error; err != nil {
			t.Fatalf("count %s failed: %v", table, err)
		}
		return n
	}
	call := func(in nativePostingInput) (nativePostingResult, error) {
		return svc.postNativeJournal(ctx(principal), in)
	}
	waitForLock := func(table string) {
		t.Helper()
		for i := 0; i < 100; i++ {
			var n int64
			if err := db.Raw(`SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query ILIKE ? AND query ILIKE '%FOR UPDATE%'`, "%"+table+"%").Scan(&n).Error; err != nil {
				t.Fatal(err)
			}
			if n > 0 {
				return
			}
			time.Sleep(30 * time.Millisecond)
		}
		t.Fatalf("writer did not wait on %s lock", table)
	}
	base := input("charge")
	t.Run("principal and input boundaries", func(t *testing.T) {
		_, err := svc.postNativeJournal(context.Background(), base)
		expectStatus(err, 403)
		for _, p := range []identityapi.Principal{{ID: f.Maker, FacilityID: f.Facility, Role: "admin", MFAEnabled: true}, {ID: f.Maker, FacilityID: f.Facility, Role: "admin", MFAAuthenticated: true}, {ID: f.Clinician, FacilityID: f.Facility, Role: "clinician", MFAEnabled: true, MFAAuthenticated: true}, {ID: f.Maker, FacilityID: id(), Role: "admin", MFAEnabled: true, MFAAuthenticated: true}, {ID: f.Clinician, FacilityID: f.Facility, Role: "admin", MFAEnabled: true, MFAAuthenticated: true}} {
			_, err = svc.postNativeJournal(ctx(p), base)
			expectStatus(err, 403)
		}
		invalid := base
		invalid.RequestKey = "not-a-uuid"
		_, err = call(invalid)
		expectStatus(err, 422)
		invalid = base
		invalid.RequestID = ""
		_, err = call(invalid)
		expectStatus(err, 422)
		exec("UPDATE iam.users SET active=false WHERE id=?", f.Maker)
		_, err = call(base)
		expectStatus(err, 403)
		exec("UPDATE iam.users SET active=true WHERE id=?", f.Maker)
		exec("UPDATE iam.users SET role='clinician' WHERE id=?", f.Maker)
		_, err = call(base)
		expectStatus(err, 403)
		exec("UPDATE iam.users SET role='admin' WHERE id=?", f.Maker)
		var enrolledSecret string
		if err = db.Table("iam.users").Select("mfa_secret").Where("id=?", f.Maker).Scan(&enrolledSecret).Error; err != nil || enrolledSecret == "" {
			t.Fatal("synthetic MFA enrollment missing")
		}
		exec("UPDATE iam.users SET mfa_secret='' WHERE id=?", f.Maker)
		_, err = call(base)
		expectStatus(err, 403)
		exec("UPDATE iam.users SET mfa_secret=? WHERE id=?", enrolledSecret, f.Maker)
		_, err = call(base)
		expectStatus(err, 409) // owner not yet configured
	})
	ownerID := id()
	t.Run("owner must be approved native", func(t *testing.T) {
		exec(`INSERT INTO finance.gl_owner_decisions(id,facility_id,mode,reason,evidence_ref,status,version,created_by,last_edited_by,created_at,updated_at) VALUES(?,?,'erp','Synthetic ledger owner selection','SYN-ERP','draft',1,?,?,now(),now())`, ownerID, f.Facility, f.Maker, f.Maker)
		_, err := call(base)
		expectStatus(err, 409)
		exec(`UPDATE finance.gl_owner_decisions SET status='submitted',submitted_by=?,version=version+1,updated_at=now() WHERE id=?`, f.Maker, ownerID)
		exec(`UPDATE finance.gl_owner_decisions SET status='approved',reviewed_by=?,reviewed_at=now(),version=version+1,updated_at=now() WHERE id=?`, f.Checker, ownerID)
		_, err = call(base)
		expectStatus(err, 409) // ERP is not a native owner.
		exec(`UPDATE finance.gl_owner_decisions SET status='draft',submitted_by=NULL,reviewed_by=NULL,reviewed_at=NULL,last_edited_by=?,version=version+1,updated_at=now() WHERE id=?`, f.Maker, ownerID)
		exec(`UPDATE finance.gl_owner_decisions SET mode='native',reason='Synthetic native ledger selection',evidence_ref='SYN-NATIVE',version=version+1,updated_at=now() WHERE id=?`, ownerID)
		exec(`UPDATE finance.gl_owner_decisions SET status='submitted',submitted_by=?,version=version+1,updated_at=now() WHERE id=?`, f.Maker, ownerID)
		exec(`UPDATE finance.gl_owner_decisions SET status='approved',reviewed_by=?,reviewed_at=now(),version=version+1,updated_at=now() WHERE id=?`, f.Checker, ownerID)
		draft := input("draft")
		_, err = call(draft)
		expectStatus(err, 409)
		stale := base
		stale.ExpectedVersion++
		_, err = call(stale)
		expectStatus(err, 409)
		missing := base
		missing.JournalID = id()
		_, err = call(missing)
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("missing journal should be scoped not found: %v", err)
		}
	})
	t.Run("audit failure rolls back all records", func(t *testing.T) {
		exec(`CREATE FUNCTION audit.synthetic_block_native_post() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.native_ledger.post' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$`)
		exec(`CREATE TRIGGER synthetic_block_native_post BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_native_post()`)
		in := input("audit")
		_, err := call(in)
		requireError(err)
		exec(`DROP TRIGGER synthetic_block_native_post ON audit.events`)
		exec(`DROP FUNCTION audit.synthetic_block_native_post()`)
		if count("finance.native_ledger_entries", "journal_id=?", in.JournalID) != 0 || count("finance.native_post_requests", "request_key=?", in.RequestKey) != 0 {
			t.Fatal("failed audit left ledger entry or request")
		}
		var j Journal
		if err = db.Where("id=?", in.JournalID).Take(&j).Error; err != nil {
			t.Fatal(err)
		}
		if count("finance.gl_owner_bindings", "facility_id=? AND source_kind=? AND source_id=?", f.Facility, j.SourceKind, j.SourceID) != 0 {
			t.Fatal("failed audit left binding")
		}
	})
	t.Run("owner reopen racing post", func(t *testing.T) {
		tx := db.Begin()
		if tx.Error != nil {
			t.Fatal(tx.Error)
		}
		defer tx.Rollback()
		if err := tx.Exec(`UPDATE finance.gl_owner_decisions SET status='draft',submitted_by=NULL,reviewed_by=NULL,reviewed_at=NULL,last_edited_by=?,version=version+1,updated_at=now() WHERE id=?`, f.Maker, ownerID).Error; err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		done := make(chan error, 1)
		in := input("owner_race")
		go func() { _, err := call(in); done <- err }()
		waitForLock("gl_owner_decisions")
		if err := tx.Commit().Error; err != nil {
			t.Fatal(err)
		}
		expectStatus(<-done, 409)
		if count("finance.native_ledger_entries", "journal_id=?", in.JournalID) != 0 {
			t.Fatal("post survived owner reopening")
		}
		exec(`UPDATE finance.gl_owner_decisions SET status='submitted',submitted_by=?,version=version+1,updated_at=now() WHERE id=?`, f.Maker, ownerID)
		exec(`UPDATE finance.gl_owner_decisions SET status='approved',reviewed_by=?,reviewed_at=now(),version=version+1,updated_at=now() WHERE id=?`, f.Checker, ownerID)
	})
	t.Run("withdrawal racing post", func(t *testing.T) {
		tx := db.Begin()
		if tx.Error != nil {
			t.Fatal(tx.Error)
		}
		defer tx.Rollback()
		in := input("withdraw_race")
		if err := tx.Exec(`UPDATE finance.journals SET status='withdraw_pending',withdrawal_requested_by=?,withdrawal_requested_at=now(),withdrawal_reason='Synthetic competing journal withdrawal',version=version+1,updated_at=now() WHERE id=?`, f.Maker, in.JournalID).Error; err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { _, err := call(in); done <- err }()
		waitForLock("journals")
		if err := tx.Commit().Error; err != nil {
			t.Fatal(err)
		}
		expectStatus(<-done, 409)
		if count("finance.native_ledger_entries", "journal_id=?", in.JournalID) != 0 {
			t.Fatal("post survived journal withdrawal")
		}
	})
	t.Run("posting first blocks concurrent withdrawal and owner reopen", func(t *testing.T) {
		exec(`CREATE FUNCTION audit.synthetic_pause_native_post() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='finance.native_ledger.post' THEN PERFORM pg_sleep(2); END IF; RETURN NEW; END $$`)
		exec(`CREATE TRIGGER synthetic_pause_native_post BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_pause_native_post()`)
		defer func() {
			exec(`DROP TRIGGER synthetic_pause_native_post ON audit.events`)
			exec(`DROP FUNCTION audit.synthetic_pause_native_post()`)
		}()
		in := input("posting_race")
		type outcome struct {
			result nativePostingResult
			err    error
		}
		done := make(chan outcome, 1)
		go func() { r, err := call(in); done <- outcome{r, err} }()
		waiting := false
		for i := 0; i < 100; i++ {
			var n int64
			if err := db.Raw(`SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND wait_event='PgSleep'`).Scan(&n).Error; err != nil {
				t.Fatal(err)
			}
			if n > 0 {
				waiting = true
				break
			}
			time.Sleep(30 * time.Millisecond)
		}
		if !waiting {
			t.Fatal("posting did not reach audited locked transaction")
		}
		err := db.Exec(`UPDATE finance.journals SET status='withdraw_pending',withdrawal_requested_by=?,withdrawal_requested_at=now(),withdrawal_reason='Synthetic competing withdrawal after post',version=version+1,updated_at=now() WHERE id=?`, f.Maker, in.JournalID).Error
		if err == nil {
			t.Fatal("withdrawal begun before posting commit succeeded")
		}
		posted := <-done
		if posted.err != nil || posted.result.EntryID == "" {
			t.Fatalf("posting failed during race: %v", posted.err)
		}
		err = db.Exec(`UPDATE finance.gl_owner_decisions SET status='draft',submitted_by=NULL,reviewed_by=NULL,reviewed_at=NULL,last_edited_by=?,version=version+1,updated_at=now() WHERE id=?`, f.Maker, ownerID).Error
		if err == nil {
			t.Fatal("bound owner reopened after posting")
		}
	})
	var chargeReplay nativePostingInput
	var chargeEntry string
	var chargePeriod string
	t.Run("idempotent concurrent posting and conflicts", func(t *testing.T) {
		in := input("charge")
		chargeReplay = in
		var wg sync.WaitGroup
		var mu sync.Mutex
		results := make([]nativePostingResult, 0, 5)
		errs := make([]error, 0, 5)
		for i := 0; i < 5; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				r, err := call(in)
				mu.Lock()
				defer mu.Unlock()
				results = append(results, r)
				errs = append(errs, err)
			}()
		}
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				t.Fatalf("concurrent idempotent request failed: %v", err)
			}
		}
		created := 0
		entry := results[0].EntryID
		binding := results[0].BindingID
		chargeEntry = entry
		for _, r := range results {
			if !r.Replayed {
				created++
			}
			if r.EntryID != entry || r.BindingID != binding {
				t.Fatal("retry created different record")
			}
		}
		if created != 1 {
			t.Fatalf("want one new entry, got %d", created)
		}
		if count("finance.native_ledger_entries", "journal_id=?", in.JournalID) != 1 || count("finance.native_post_requests", "request_key=?", in.RequestKey) != 1 {
			t.Fatal("duplicate entry or request")
		}
		other := in
		other.JournalID = f.Journals["other"]
		other.ExpectedVersion = version("other")
		_, err := call(other)
		expectStatus(err, 409)
		stale := in
		stale.ExpectedVersion++
		_, err = call(stale)
		expectStatus(err, 409)
		newKey := in
		newKey.RequestKey = id()
		_, err = call(newKey)
		expectStatus(err, 409)
		var entryRow nativePostingEntry
		var journal Journal
		if err = db.Where("id=?", entry).Take(&entryRow).Error; err != nil {
			t.Fatal(err)
		}
		if err = db.Where("id=?", in.JournalID).Take(&journal).Error; err != nil {
			t.Fatal(err)
		}
		chargePeriod = journal.PeriodID
		if entryRow.TotalDR != journal.TotalDR || entryRow.TotalCR != journal.TotalCR || !jsonEqual(entryRow.Lines, journal.Lines) {
			t.Fatal("exact journal snapshot was not retained")
		}
		replay, err := call(in)
		if err != nil || !replay.Replayed || replay.EntryID != entry {
			t.Fatal("idempotent replay did not return original")
		}
		p := principal
		p.MFAAuthenticated = false
		_, err = svc.postNativeJournal(ctx(p), in)
		expectStatus(err, 403)
		exec("UPDATE iam.users SET active=false WHERE id=?", f.Maker)
		_, err = call(in)
		expectStatus(err, 403)
		exec("UPDATE iam.users SET active=true WHERE id=?", f.Maker)
		exec("UPDATE iam.users SET role='clinician' WHERE id=?", f.Maker)
		_, err = call(in)
		expectStatus(err, 403)
		exec("UPDATE iam.users SET role='admin' WHERE id=?", f.Maker)
		var replaySecret string
		if err = db.Table("iam.users").Select("mfa_secret").Where("id=?", f.Maker).Scan(&replaySecret).Error; err != nil || replaySecret == "" {
			t.Fatal("synthetic MFA missing")
		}
		exec("UPDATE iam.users SET mfa_secret='' WHERE id=?", f.Maker)
		_, err = call(in)
		expectStatus(err, 403)
		exec("UPDATE iam.users SET mfa_secret=? WHERE id=?", replaySecret, f.Maker)
		p = principal
		p.Role = "clinician"
		_, err = svc.postNativeJournal(ctx(p), in)
		expectStatus(err, 403)
		settlement := input("settlement")
		settled, settlementErr := call(settlement)
		if settlementErr != nil || settled.Replayed {
			t.Fatalf("synthetic settlement posting failed: %v", settlementErr)
		}
		var settlementEntry nativePostingEntry
		var settlementJournal Journal
		if err = db.Where("id=?", settled.EntryID).Take(&settlementEntry).Error; err != nil {
			t.Fatal(err)
		}
		if err = db.Where("id=?", settlement.JournalID).Take(&settlementJournal).Error; err != nil {
			t.Fatal(err)
		}
		if settlementEntry.SourceKind != "settlement" || settlementEntry.TotalDR != settlementJournal.TotalDR || settlementEntry.TotalCR != settlementJournal.TotalCR || !jsonEqual(settlementEntry.Lines, settlementJournal.Lines) {
			t.Fatal("settlement exact amounts or lines changed")
		}
		// An active mapping protects the account while a new posting waits.
		// Existing receipts still replay without writing a second posting.
		var line []journalLine
		if err = json.Unmarshal(journal.Lines, &line); err != nil || len(line) == 0 {
			t.Fatal("journal lacks account lines")
		}
		retired := input("retire")
		retireTx := db.Begin()
		if retireTx.Error != nil {
			t.Fatal(retireTx.Error)
		}
		defer retireTx.Rollback()
		if err = retireTx.Exec("SELECT id FROM finance.accounts WHERE id=? FOR UPDATE", line[0].AccountID).Error; err != nil {
			t.Fatal(err)
		}
		retireDone := make(chan error, 1)
		go func() { _, e := call(retired); retireDone <- e }()
		waitForLock("accounts")
		err = retireTx.Exec(`UPDATE finance.accounts SET status='retired',retired_by=?,retired_at=now(),retire_reason='Synthetic account retirement',version=version+1,updated_at=now() WHERE id=?`, f.Maker, line[0].AccountID).Error
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.ConstraintName != "finance_coa_active_reference" {
			t.Fatalf("expected retirement guard: %v", err)
		}
		retireTx.Rollback()
		if err = <-retireDone; err != nil {
			t.Fatalf("rejected retirement blocked a valid posting: %v", err)
		}
		replay, err = call(in)
		if err != nil || !replay.Replayed || replay.EntryID != entry {
			t.Fatal("replay changed after rejected retirement")
		}
		if count("finance.native_ledger_entries", "journal_id=?", retired.JournalID) != 1 {
			t.Fatal("posting did not produce one entry after rejected retirement")
		}
		// A booked charge may still be settled or corrected under its own
		// mapping. The historical guard must apply once the mapping is replaced.
		err = db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Exec(`UPDATE finance.mappings SET status='retired',version=version+1 WHERE facility_id=? AND status='active'`, f.Facility).Error; err != nil {
				return err
			}
			return tx.Exec(`UPDATE finance.accounts SET status='retired',retired_by=?,retired_at=now(),retire_reason='Synthetic historical retirement',version=version+1 WHERE id=?`, f.Maker, line[0].AccountID).Error
		})
		if !errors.As(err, &pg) || pg.ConstraintName != "finance_coa_historical_ar" {
			t.Fatalf("expected historical AR guard: %v", err)
		}
	})
	t.Run("runtime has no posting privileges", func(t *testing.T) {
		for _, table := range []string{"finance.gl_owner_bindings", "finance.native_ledger_entries", "finance.native_post_requests"} {
			err := db.Transaction(func(tx *gorm.DB) error {
				if e := tx.Exec("SET LOCAL ROLE aluraya_runtime").Error; e != nil {
					return e
				}
				return tx.Exec("INSERT INTO " + table + " DEFAULT VALUES").Error
			})
			var state interface{ SQLState() string }
			if err == nil || !errors.As(err, &state) || state.SQLState() != "42501" {
				t.Fatalf("runtime insert into %s must fail for lack of privilege, got %v", table, err)
			}
		}
		runtimeURL := os.Getenv("ALURAYA_SYNTHETIC_RUNTIME_DSN")
		v, err := url.Parse(runtimeURL)
		if err != nil || v.Path != u.Path || (v.Hostname() != "localhost" && v.Hostname() != "127.0.0.1") {
			t.Fatal("runtime connection must target same disposable test database")
		}
		runtimeDB, err := gorm.Open(postgres.Open(runtimeURL), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
		if err != nil {
			t.Fatal("runtime connection unavailable")
		}
		rawRuntime, err := runtimeDB.DB()
		if err != nil {
			t.Fatal(err)
		}
		defer rawRuntime.Close()
		runtimeWriter := fixtureService(runtimeDB)
		in := input("other")
		_, err = runtimeWriter.postNativeJournal(ctx(principal), in)
		if err == nil {
			t.Fatal("runtime writer must fail without privileges")
		}
		if count("finance.native_ledger_entries", "journal_id=?", in.JournalID) != 0 {
			t.Fatal("runtime writer created entry")
		}
	})
	t.Run("cancelled period prevents posting", func(t *testing.T) {
		// Corrupt only the disposable fixture to emulate a stale cancelled period;
		// normal period guard already rejects cancel while an active journal exists.
		exec(`ALTER TABLE finance.periods DISABLE TRIGGER guard_journal_period_cancel`)
		exec(`UPDATE finance.periods SET status='cancelled',cancelled_by=?,cancelled_at=now(),cancel_reason='Synthetic cancelled period validation',version=version+1,updated_at=now() WHERE id=?`, f.Checker, f.CancelledPeriod)
		exec(`ALTER TABLE finance.periods ENABLE TRIGGER guard_journal_period_cancel`)
		in := input("cancelled")
		_, err := call(in)
		expectStatus(err, 409)
		if count("finance.native_ledger_entries", "journal_id=?", in.JournalID) != 0 {
			t.Fatal("cancelled period produced entry")
		}
	})
	t.Run("replay remains stable after period changes", func(t *testing.T) {
		if chargeReplay.JournalID == "" || chargeEntry == "" || chargePeriod == "" {
			t.Fatal("posting fixture not established")
		}
		// Only the disposable DB bypasses cancellation guard to reproduce old
		// data imported after posting; live systems cannot do this.
		exec(`ALTER TABLE finance.periods DISABLE TRIGGER guard_journal_period_cancel`)
		exec(`UPDATE finance.periods SET status='cancelled',cancelled_by=?,cancelled_at=now(),cancel_reason='Synthetic historical period correction',version=version+1,updated_at=now() WHERE id=?`, f.Checker, chargePeriod)
		exec(`ALTER TABLE finance.periods ENABLE TRIGGER guard_journal_period_cancel`)
		r, err := call(chargeReplay)
		if err != nil || !r.Replayed || r.EntryID != chargeEntry {
			t.Fatal("period change altered idempotent replay")
		}
	})
}

func jsonEqual(a, b []byte) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	xx, _ := json.Marshal(x)
	yy, _ := json.Marshal(y)
	return string(xx) == string(yy)
}
