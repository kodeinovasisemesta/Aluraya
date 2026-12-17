//go:build aluraya_testfixture

package finance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestReversalProposalExecutionIntegration(t *testing.T) {
	if os.Getenv("ALURAYA_EXECUTION_TEST") != "1" {
		t.Skip("requires synthetic T19 fixture")
	}
	dsn := os.Getenv("TEST_DATABASE_URL")
	u, err := url.Parse(dsn)
	if err != nil || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1") || !regexp.MustCompile(`^/aluraya_t19_journal_[0-9]+_[a-f0-9]+_test$`).MatchString(u.Path) {
		t.Fatal("requires disposable synthetic T19 database")
	}
	var f struct {
		Facility, Actor, Reviewer, Clinician, ForeignFacility string
		Proposal, Pending, Cancelled, ReopenRace, PeriodRace  struct {
			ID       string
			Version  int64
			EntryID  string `json:"entry_id"`
			PeriodID string `json:"period_id"`
		}
	}
	if json.Unmarshal([]byte(os.Getenv("ALURAYA_EXECUTION_FIXTURE")), &f) != nil || f.Proposal.ID == "" {
		t.Fatal("invalid fixture")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := db.DB()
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
			t.Fatal(e)
		}
	}
	count := func(table, where string, args ...any) int64 {
		t.Helper()
		var n int64
		if e := db.Table(table).Where(where, args...).Count(&n).Error; e != nil {
			t.Fatal(e)
		}
		return n
	}
	status := func(e error, n int) {
		t.Helper()
		var p *problem
		if !errors.As(e, &p) || p.Status != n {
			t.Fatalf("expected status %d, got %v", n, e)
		}
	}
	ctx := func(p identityapi.Principal) context.Context {
		return identityapi.SyntheticPrincipalContext(context.Background(), p)
	}
	principal := identityapi.Principal{ID: f.Actor, FacilityID: f.Facility, Role: "admin", MFAEnabled: true, MFAAuthenticated: true}
	in := reversalProposalExecutionInput{ProposalID: f.Proposal.ID, ExpectedVersion: f.Proposal.Version, RequestKey: id(), RequestID: "synthetic-execution"}
	if f.Cancelled.ID != "" {
		cancelled := reversalProposalExecutionInput{ProposalID: f.Cancelled.ID, ExpectedVersion: f.Cancelled.Version, RequestKey: id(), RequestID: "synthetic-cancelled-period"}
		_, e := svc.executeReversalProposal(ctx(principal), cancelled)
		status(e, 409)
		if count("finance.native_ledger_reversals", "original_entry_id=?", f.Cancelled.EntryID) != 0 {
			t.Fatal("cancelled target period produced a reversal")
		}
	}
	_, err = svc.executeReversalProposal(context.Background(), in)
	status(err, 403)
	noMFA := principal
	noMFA.MFAAuthenticated = false
	_, err = svc.executeReversalProposal(ctx(noMFA), in)
	status(err, 403)
	foreign := principal
	foreign.FacilityID = f.ForeignFacility
	_, err = svc.executeReversalProposal(ctx(foreign), in)
	status(err, 403)
	clinician := identityapi.Principal{ID: f.Clinician, FacilityID: f.Facility, Role: "doctor", MFAEnabled: true, MFAAuthenticated: true}
	_, err = svc.executeReversalProposal(ctx(clinician), in)
	status(err, 403)
	stale := in
	stale.ExpectedVersion++
	_, err = svc.executeReversalProposal(ctx(principal), stale)
	status(err, 409)
	before := count("finance.native_ledger_reversals", "original_entry_id=?", f.Proposal.EntryID)
	for _, action := range []string{"finance.native_ledger.reversal", "finance.reversal_proposal.execution"} {
		exec(`CREATE FUNCTION audit.synthetic_block_execution_write() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.action='` + action + `' THEN RAISE EXCEPTION 'synthetic audit unavailable'; END IF; RETURN NEW; END $$`)
		exec(`CREATE TRIGGER synthetic_block_execution_write BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.synthetic_block_execution_write()`)
		_, err = svc.executeReversalProposal(ctx(principal), in)
		exec(`DROP TRIGGER synthetic_block_execution_write ON audit.events`)
		exec(`DROP FUNCTION audit.synthetic_block_execution_write()`)
		if err == nil {
			t.Fatalf("audit failure for %s must abort", action)
		}
		if count("finance.native_ledger_reversals", "original_entry_id=?", f.Proposal.EntryID) != before || count("finance.native_reversal_requests", "original_entry_id=?", f.Proposal.EntryID) != 0 || count("finance.reversal_proposal_executions", "proposal_id=?", f.Proposal.ID) != 0 {
			t.Fatalf("audit failure for %s left partial data", action)
		}
	}
	t.Log("identity, stale version and audit rollback verified")
	var wg sync.WaitGroup
	results := make([]reversalProposalExecutionResult, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) { defer wg.Done(); results[i], errs[i] = svc.executeReversalProposal(ctx(principal), in) }(i)
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || results[0].ReversalID != results[1].ReversalID || results[0].Replayed == results[1].Replayed {
		t.Fatalf("concurrent identical requests: %+v %+v %v %v", results[0], results[1], errs[0], errs[1])
	}
	changed := in
	changed.ExpectedVersion++
	_, err = svc.executeReversalProposal(ctx(principal), changed)
	status(err, 409)
	// Concurrent reuse of the same key with different payloads must never
	// create a second reversal, while the exact payload can still replay.
	wg.Add(2)
	go func() { defer wg.Done(); results[0], errs[0] = svc.executeReversalProposal(ctx(principal), in) }()
	go func() { defer wg.Done(); results[1], errs[1] = svc.executeReversalProposal(ctx(principal), changed) }()
	wg.Wait()
	if errs[0] != nil || !results[0].Replayed {
		t.Fatalf("exact replay failed: %v", errs[0])
	}
	status(errs[1], 409)
	changed = in
	changed.RequestKey = id()
	_, err = svc.executeReversalProposal(ctx(principal), changed)
	status(err, 409)
	var p ReversalProposal
	var rev nativeReversal
	var receipt reversalProposalExecution
	var req nativeReversalRequest
	if err = db.Where("id=?", f.Proposal.ID).Take(&p).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Where("id=?", results[0].ReversalID).Take(&rev).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Where("proposal_id=?", p.ID).Take(&receipt).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Where("reversal_id=?", rev.ID).Take(&req).Error; err != nil {
		t.Fatal(err)
	}
	if rev.OriginalEntryID != p.EntryID || rev.PeriodID != p.PeriodID || rev.Reason != p.Reason || rev.EvidenceRef != p.EvidenceRef || rev.ActorID != f.Actor || receipt.ReversalID != rev.ID || receipt.ActorID != f.Actor || req.ActorID != f.Actor || req.OriginalEntryID != p.EntryID {
		t.Fatal("reversal, request and receipt mismatch")
	}
	var original nativePostingEntry
	if err = db.Where("id=?", p.EntryID).Take(&original).Error; err != nil {
		t.Fatal(err)
	}
	swapped, err := swapNativeLines(original.Lines)
	if err != nil || !ledgerJSONEqual(swapped, rev.Lines) {
		t.Fatal("reversal lines do not exactly invert original", err)
	}
	t.Log("coordinator reverses source, records matching request and receipt, and idempotently handles concurrency")
	// Before unique constraints are checked, database trigger must reject altered links.
	fields := []struct{ name, want string }{
		{"missing native request", "request missing or mismatched"},
		{"different actor", "execution reversal does not match proposal"},
		{"different reversal", "execution reversal does not match proposal"},
		{"different proposal original", "execution reversal does not match proposal"},
	}
	for _, x := range fields {
		t.Run(x.name, func(t *testing.T) {
			// Construct the mutation from known column names and parameter values, without interpolating fixture input.
			var col string
			var value string
			switch x.name {
			case "missing native request":
				col = "native_request_key"
				value = id()
			case "different actor":
				col = "actor_id"
				value = f.Clinician
			case "different reversal":
				col = "reversal_id"
				value = id()
			default:
				col = "proposal_id"
				value = f.Pending.ID
			}
			e := db.Exec(`INSERT INTO finance.reversal_proposal_executions SELECT (jsonb_populate_record(NULL::finance.reversal_proposal_executions,to_jsonb(x)||jsonb_build_object('id',?::uuid,'`+col+`',?::uuid))).* FROM finance.reversal_proposal_executions x WHERE proposal_id=?`, id(), value, p.ID).Error
			if e == nil || !strings.Contains(e.Error(), x.want) {
				t.Fatalf("expected trigger rejection %q, got %v", x.want, e)
			}
		})
	}
	runtime, err := gorm.Open(postgres.Open(os.Getenv("ALURAYA_SYNTHETIC_RUNTIME_DSN")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	rt, _ := runtime.DB()
	defer rt.Close()
	if err = runtime.Exec(`INSERT INTO finance.reversal_proposal_executions SELECT * FROM finance.reversal_proposal_executions LIMIT 1`).Error; err == nil {
		t.Fatal("runtime unexpectedly can insert execution receipt")
	}
	if err = runtime.Exec(`UPDATE finance.reversal_proposal_executions SET payload_hash=payload_hash WHERE proposal_id=?`, p.ID).Error; err == nil {
		t.Fatal("runtime unexpectedly can update execution receipt")
	}
	if f.ReopenRace.ID != "" {
		t.Run("reopen races execution", func(t *testing.T) {
			contextRace, cancel := context.WithTimeout(ctx(principal), 10*time.Second)
			defer cancel()
			body := fmt.Sprintf(`{"version":%d,"reason":"Synthetic concurrent reopen"}`, f.ReopenRace.Version)
			req := httptest.NewRequest("POST", "/", strings.NewReader(body)).WithContext(contextRace)
			req.Header.Set("Content-Type", "application/json")
			req.SetPathValue("id", f.ReopenRace.ID)
			w := httptest.NewRecorder()
			start := make(chan struct{})
			var e error
			var out reversalProposalExecutionResult
			wg.Add(2)
			go func() {
				defer wg.Done()
				<-start
				out, e = svc.executeReversalProposal(contextRace, reversalProposalExecutionInput{ProposalID: f.ReopenRace.ID, ExpectedVersion: f.ReopenRace.Version, RequestKey: id(), RequestID: "synthetic-reopen-race"})
			}()
			go func() { defer wg.Done(); <-start; svc.reversalProposalAction("reopen")(w, req) }()
			close(start)
			wg.Wait()
			var current ReversalProposal
			if err := db.Where("id=?", f.ReopenRace.ID).Take(&current).Error; err != nil {
				t.Fatal(err)
			}
			if e == nil {
				if out.ReversalID == "" || w.Code != 409 || current.Status != "approved" {
					t.Fatalf("execution won but reopen state inconsistent: %d %s %v", w.Code, current.Status, e)
				}
			} else {
				status(e, 409)
				if w.Code != 200 || current.Status != "draft" {
					t.Fatalf("reopen won but execution inconsistent: %d %s %v", w.Code, current.Status, e)
				}
			}
		})
	}
	if f.PeriodRace.ID != "" {
		t.Run("period cancellation races execution", func(t *testing.T) {
			var period Period
			if err := db.Where("id=?", f.PeriodRace.PeriodID).Take(&period).Error; err != nil {
				t.Fatal(err)
			}
			contextRace, cancel := context.WithTimeout(ctx(principal), 10*time.Second)
			defer cancel()
			body := fmt.Sprintf(`{"version":%d,"reason":"Synthetic concurrent period cancellation"}`, period.Version)
			reviewer := identityapi.Principal{ID: f.Reviewer, FacilityID: f.Facility, Role: "finance_reviewer", MFAEnabled: true, MFAAuthenticated: true}
			req := httptest.NewRequest("POST", "/", strings.NewReader(body)).WithContext(identityapi.SyntheticPrincipalContext(contextRace, reviewer))
			req.Header.Set("Content-Type", "application/json")
			req.SetPathValue("id", period.ID)
			w := httptest.NewRecorder()
			start := make(chan struct{})
			var e error
			var out reversalProposalExecutionResult
			wg.Add(2)
			go func() {
				defer wg.Done()
				<-start
				out, e = svc.executeReversalProposal(contextRace, reversalProposalExecutionInput{ProposalID: f.PeriodRace.ID, ExpectedVersion: f.PeriodRace.Version, RequestKey: id(), RequestID: "synthetic-period-race"})
			}()
			go func() { defer wg.Done(); <-start; svc.periodAction("cancel")(w, req) }()
			close(start)
			wg.Wait()
			if err := db.Where("id=?", period.ID).Take(&period).Error; err != nil {
				t.Fatal(err)
			}
			if e == nil {
				if out.ReversalID == "" || w.Code != 409 || period.Status != "open" {
					t.Fatalf("execution won but period inconsistent: %d %s %v", w.Code, period.Status, e)
				}
			} else {
				status(e, 409)
				if w.Code != 200 || period.Status != "cancelled" {
					t.Fatalf("cancel won but execution inconsistent: %d %s %v", w.Code, period.Status, e)
				}
			}
		})
	}
}

func TestReversalProposalExecutionRetiredAccount(t *testing.T) {
	if os.Getenv("ALURAYA_EXECUTION_TEST") != "1" {
		t.Skip("requires synthetic T19 fixture")
	}
	dsn := os.Getenv("TEST_DATABASE_URL")
	u, err := url.Parse(dsn)
	if err != nil || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1") || !regexp.MustCompile(`^/aluraya_t19_journal_[0-9]+_[a-f0-9]+_test$`).MatchString(u.Path) {
		t.Fatal("requires disposable synthetic T19 database")
	}
	var f struct {
		Facility, Actor string
		Pending         struct {
			ID      string
			Version int64
			EntryID string `json:"entry_id"`
		}
	}
	if json.Unmarshal([]byte(os.Getenv("ALURAYA_EXECUTION_FIXTURE")), &f) != nil || f.Pending.ID == "" {
		t.Fatal("invalid fixture")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := db.DB()
	defer raw.Close()
	key, err := audit.NewID()
	if err != nil {
		t.Fatal(err)
	}
	p := identityapi.Principal{ID: f.Actor, FacilityID: f.Facility, Role: "admin", MFAEnabled: true, MFAAuthenticated: true}
	_, err = fixtureService(db).executeReversalProposal(identityapi.SyntheticPrincipalContext(context.Background(), p), reversalProposalExecutionInput{ProposalID: f.Pending.ID, ExpectedVersion: f.Pending.Version, RequestKey: key, RequestID: "synthetic-retired-account"})
	var issue *problem
	if !errors.As(err, &issue) || issue.Status != 409 {
		t.Fatalf("retired account must fail closed: %v", err)
	}
	var n int64
	if err = db.Table("finance.native_ledger_reversals").Where("original_entry_id=?", f.Pending.EntryID).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("retired account produced reversal: %d %v", n, err)
	}
}

func TestReversalProposalExecutionAccountRace(t *testing.T) {
	if os.Getenv("ALURAYA_EXECUTION_TEST") != "1" {
		t.Skip("requires synthetic T19 fixture")
	}
	dsn := os.Getenv("TEST_DATABASE_URL")
	u, err := url.Parse(dsn)
	if err != nil || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1") || !regexp.MustCompile(`^/aluraya_t19_journal_[0-9]+_[a-f0-9]+_test$`).MatchString(u.Path) {
		t.Fatal("requires disposable synthetic T19 database")
	}
	var f struct {
		Facility, Actor string
		RetireRace      struct {
			ID      string
			Version int64
			EntryID string `json:"entry_id"`
		}
	}
	if json.Unmarshal([]byte(os.Getenv("ALURAYA_EXECUTION_FIXTURE")), &f) != nil || f.RetireRace.ID == "" {
		t.Fatal("invalid fixture")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := db.DB()
	defer raw.Close()
	var account Account
	if err = db.Where("id=?", os.Getenv("ALURAYA_RETIRE_ACCOUNT_ID")).Take(&account).Error; err != nil {
		t.Fatal(err)
	}
	var included bool
	if err = db.Raw(`SELECT EXISTS(SELECT 1 FROM finance.native_ledger_entries e, jsonb_array_elements(e.lines) x WHERE e.id=? AND x->>'account_id'=?)`, f.RetireRace.EntryID, account.ID).Scan(&included).Error; err != nil || !included {
		t.Fatalf("account must belong to race entry: %v", err)
	}
	principal := identityapi.Principal{ID: f.Actor, FacilityID: f.Facility, Role: "admin", MFAEnabled: true, MFAAuthenticated: true}
	raceCtx, cancel := context.WithTimeout(identityapi.SyntheticPrincipalContext(context.Background(), principal), 10*time.Second)
	defer cancel()
	body := fmt.Sprintf(`{"version":%d,"reason":"Synthetic concurrent account retirement"}`, account.Version)
	req := httptest.NewRequest("POST", "/", strings.NewReader(body)).WithContext(raceCtx)
	req.Header.Set("Content-Type", "application/json")
	req.SetPathValue("id", account.ID)
	w := httptest.NewRecorder()
	key, err := audit.NewID()
	if err != nil {
		t.Fatal(err)
	}
	svc := fixtureService(db)
	start := make(chan struct{})
	var wg sync.WaitGroup
	var executionErr error
	var result reversalProposalExecutionResult
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		result, executionErr = svc.executeReversalProposal(raceCtx, reversalProposalExecutionInput{ProposalID: f.RetireRace.ID, ExpectedVersion: f.RetireRace.Version, RequestKey: key, RequestID: "synthetic-account-race"})
	}()
	go func() { defer wg.Done(); <-start; svc.accountAction("retire")(w, req) }()
	close(start)
	wg.Wait()
	if w.Code != 200 {
		t.Fatalf("retirement failed: %d %s", w.Code, w.Body.String())
	}
	if err = db.Where("id=?", account.ID).Take(&account).Error; err != nil || account.Status != "retired" {
		t.Fatalf("account not retired: %s %v", account.Status, err)
	}
	var n int64
	if err = db.Table("finance.native_ledger_reversals").Where("original_entry_id=?", f.RetireRace.EntryID).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if executionErr == nil {
		if result.ReversalID == "" || n != 1 {
			t.Fatalf("execution success lacks reversal: %d", n)
		}
	} else {
		var issue *problem
		if !errors.As(executionErr, &issue) || issue.Status != 409 || n != 0 {
			t.Fatalf("retirement won but reversal or unexpected error: %d %v", n, executionErr)
		}
	}
}
