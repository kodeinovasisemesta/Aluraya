package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"aluraya/backend/internal/modules/finance"
	financeapi "aluraya/backend/internal/modules/finance/api"
	"aluraya/backend/internal/modules/identity"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"aluraya/backend/internal/testutil"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Exercise the normal API and database role, without any test-only writer.
func TestLedgerCommands(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires migrated disposable _test TEST_DATABASE_URL")
	}
	u, err := url.Parse(dsn)
	if err != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("requires disposable _test database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal("open test database")
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	id := func() string { v, e := audit.NewID(); check(e); return v }
	facility := id()
	const origin = "https://example.test"
	access, err := identity.New(db, identity.Config{Environment: "test", SessionTTL: time.Hour, TrustedOrigins: []string{origin}, EncryptionKey: make([]byte, 32), RequireAdminMFA: true})
	check(err)
	router := httpserver.New(httpserver.Options{})
	access.RegisterRoutes(router.Mux)
	svc := finance.New(db)
	svc.RegisterRoutes(router.Mux, access)
	type object = map[string]any
	type staff struct{ uid, token, csrf string }
	request := func(actor staff, path string, body object, want int) object {
		t.Helper()
		method := "GET"
		if body != nil {
			method = "POST"
		}
		data, e := json.Marshal(body)
		check(e)
		req := httptest.NewRequest(method, "/api/v1/"+path, bytes.NewReader(data))
		req.AddCookie(&http.Cookie{Name: "aluraya_session", Value: actor.token})
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", actor.csrf)
		w := httptest.NewRecorder()
		router.Handler.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s: want %d, got %d %s", method, path, want, w.Code, w.Body.String())
		}
		var out object
		check(json.Unmarshal(w.Body.Bytes(), &out))
		return out
	}
	user := func(role string, mfa bool) staff {
		actor := staff{uid: id()}
		token := sha256.Sum256([]byte(id()))
		actor.token = base64.RawURLEncoding.EncodeToString(token[:])
		check(db.Exec("INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active,mfa_secret) VALUES(?,?,'Synthetic Finance','unusable-synthetic-hash',?,?,?,true,'synthetic')", actor.uid, actor.uid+"@example.test", role, facility, id()).Error)
		check(db.Exec("INSERT INTO iam.sessions(token_hash,user_id,mfa_authenticated,expires_at,created_at) VALUES(?,?,?,now()+interval '1 hour',now())", fmt.Sprintf("%x", sha256.Sum256([]byte(actor.token))), actor.uid, mfa).Error)
		actor.csrf = request(actor, "auth/me", nil, 200)["csrf_token"].(string)
		return actor
	}
	maker, reviewer, poster := user("finance_maker", true), user("finance_reviewer", true), user("finance_poster", true)
	testutil.Chart{Patient: "AR_PATIENT", Payer: "AR_PAYER", Revenue: "UNBILLED", Cash: "SYN_CASH"}.Activate(t, db, facility, maker.uid, reviewer.uid)
	now := time.Now().UTC()
	mapping := finance.Mapping{ID: id(), FacilityID: facility, Code: "SYN", Name: "Synthetic Account Mapping", PatientARAccount: "AR_PATIENT", PayerARAccount: "AR_PAYER", UnbilledRevenueAccount: "UNBILLED", EffectiveAt: now, Revision: 1, Version: 3, Status: "active", CreatedBy: maker.uid, LastEditedBy: maker.uid, SubmittedBy: &maker.uid, ReviewedBy: &reviewer.uid, ReviewedAt: &now, CreatedAt: now, UpdatedAt: now}
	mapping.LineageID = mapping.ID
	check(db.Create(&mapping).Error)
	input := financeapi.Input{FacilityID: facility, SourceKey: "synthetic:" + id(), SourceType: "charge", SourceID: id(), Currency: "IDR", PatientAmount: "7.0000", PayerAmount: "3.0000", NetAmount: "10.0000", MoneySnapshot: json.RawMessage(`{"synthetic":true,"net_amount":"10.0000"}`), ActorID: maker.uid}
	var source financeapi.Result
	check(db.Transaction(func(tx *gorm.DB) error {
		var e error
		source, e = svc.RecordIntent(context.Background(), tx, input)
		return e
	}))
	const reason = "Synthetic independent review"
	approve := func(path string, body object) object {
		t.Helper()
		doc := request(maker, "finance/"+path, body, 201)["item"].(object)
		if path != "gl-owner" && !strings.HasSuffix(path, "/cutoff") {
			path += "/" + doc["id"].(string)
		}
		doc = request(maker, "finance/"+path+"/submit", object{"version": doc["version"]}, 200)["item"].(object)
		return request(reviewer, "finance/"+path+"/approve", object{"version": doc["version"]}, 200)["item"].(object)
	}
	var cashCOA string
	check(db.Raw("SELECT id FROM finance.accounts WHERE facility_id=? AND code='SYN_CASH'", facility).Scan(&cashCOA).Error)
	cash := approve("cash-bank-accounts", object{"code": "CASH", "name": "Synthetic cash", "kind": "cash", "coa_account_id": cashCOA, "opening_amount": "27.5000", "opening_date": "2025-01-01", "opening_evidence": reason, "request_key": id()})
	base := "cash-bank-accounts/" + cash["id"].(string)
	if report := request(poster, "finance/"+base+"/coverage", nil, 200); report["position"] != nil {
		t.Fatal(report)
	}
	approve(base+"/cutoff", object{"cutoff_at": "2025-01-01T00:00:00+07:00", "evidence_ref": reason, "request_key": id()})
	position := request(poster, "finance/"+base+"/coverage", nil, 200)["position"].(object)
	if position["linked_balance"] != "27.5000" || position["posted"] != float64(0) {
		t.Fatal(position)
	}
	request(poster, "finance/"+base+"/activity", nil, 200)

	approve("gl-owner", object{"mode": "native", "reason": reason, "evidence_ref": "SYN-OWNER"})
	period := approve("periods", object{"code": "SYN_PERIOD", "name": "Synthetic period", "start_date": "2025-01-01", "end_date": "2025-01-31"})["id"].(string)
	jr := approve("journals", object{"source_kind": "intent", "source_id": source.ID, "period_id": period, "accounting_date": "2025-01-15", "reason": reason, "evidence_ref": "SYN-CHARGE", "idempotency_key": id()})
	path := "finance/journals/" + jr["id"].(string)
	body := object{"version": jr["version"], "request_key": id()}
	trial := func(period string) object {
		return request(poster, "finance/trial-balance?period_id="+period+"&limit=1", nil, 200)["item"].(object)
	}
	if report := trial(period); report["unposted_journals"] != float64(1) || report["document_count"] != float64(0) {
		t.Fatal(report)
	}
	request(reviewer, path+"/post", body, 403)
	request(user("finance_poster", false), path+"/post", body, 403)
	request(poster, path+"/post", object{"version": 1, "request_key": id()}, 409)
	request(poster, path+"/post", object{"version": jr["version"], "request_key": id(), "total_dr": "1.00"}, 422)
	first := request(poster, path+"/post", body, 200)
	replay := request(poster, path+"/post", body, 200)
	entry := first["entry_id"].(string)
	if first["replayed"] != false || replay["replayed"] != true || replay["entry_id"] != entry {
		t.Fatal(first, replay)
	}
	request(poster, path+"/post", object{"version": jr["version"], "request_key": id()}, 409)
	request(maker, path+"/withdraw-request", object{"version": jr["version"], "reason": reason}, 409)
	if doc := request(poster, path, nil, 200)["item"].(object); doc["ledger_entry_id"] != entry {
		t.Fatal(doc)
	}
	queueCheck := func(status string) {
		t.Helper()
		queue := request(poster, "finance/source-journal-queue?status="+status, nil, 200)["item"].(object)
		if queue["counts"].(object)[status] != float64(1) || queue["counts"].(object)["approved"] != float64(0) || len(queue["items"].([]any)) != 1 {
			t.Fatal(queue)
		}
		ref := request(poster, "finance/sources/intent/"+source.ID+"/journal", nil, 200)["item"].(object)
		if ref["active_journal"].(object)["status"] != status {
			t.Fatal(ref)
		}
		journey, err := svc.VisitFinance(context.Background(), db, facility, []string{source.ID}, nil)
		check(err)
		if len(journey.Sources) != 1 {
			t.Fatalf("expected one visit source: %+v", journey)
		}
		item := journey.Sources[0]
		if item.Status != status || item.EntryID != entry || item.JournalID != jr["id"] || (item.ReversalID != "") != (status == "reversed") ||
			item.TotalDR != "10.0000" || item.TotalCR != item.TotalDR {
			t.Fatalf("patient journey disagrees with ledger: %+v", item)
		}
	}
	queueCheck("posted")
	report := trial(period)
	totals := report["totals"].(object)
	if report["unposted_journals"] != float64(0) || report["document_count"] != float64(1) || report["account_count"] != float64(3) || len(report["accounts"].([]any)) != 1 || totals["assets"] != "10.0000" || totals["net_income"] != "10.0000" {
		t.Fatal(report)
	}
	next := approve("periods", object{"code": "SYN_NEXT", "name": "Synthetic next period", "start_date": "2025-02-01", "end_date": "2025-02-28"})["id"].(string)
	proposal := approve("reversal-proposals", object{"entry_id": entry, "period_id": next, "accounting_date": "2025-02-01", "reason": reason, "evidence_ref": "SYN-CORRECTION", "idempotency_key": id()})
	action := "finance/reversal-proposals/" + proposal["id"].(string) + "/execute"
	args := object{"version": proposal["version"], "request_key": id()}
	request(maker, action, args, 403)
	undo := request(poster, action, args, 200)
	retry := request(poster, action, args, 200)
	if undo["reversal_id"] == nil || undo["replayed"] != false || retry["replayed"] != true || undo["reversal_id"] != retry["reversal_id"] {
		t.Fatal(undo, retry)
	}
	if doc := request(poster, path, nil, 200)["item"].(object); doc["reversal_id"] != undo["reversal_id"] || doc["ledger_entry_id"] != entry {
		t.Fatal(doc)
	}
	if prev := trial(period); prev["document_count"] != float64(1) {
		t.Fatal(prev)
	}
	queueCheck("reversed")
	after := trial(next)
	totals = after["totals"].(object)
	if after["document_count"] != float64(2) || totals["opening_dr"] != "10.0000" || totals["closing_dr"] != "0.0000" || totals["net_income"] != "-10.0000" {
		t.Fatal(after)
	}
	var events int
	check(db.Raw("SELECT count(*) FROM audit.events WHERE facility_id=? AND actor_id=? AND action IN ('finance.native_ledger.post','finance.native_ledger.reversal','finance.reversal_proposal.execution')", facility, poster.uid).Scan(&events).Error)
	if events != 3 {
		t.Fatal("missing or duplicate audit events", events)
	}
	for _, table := range []string{"native_ledger_entries", "native_ledger_reversals", "native_post_requests", "native_reversal_requests", "reversal_proposal_executions"} {
		var writable bool
		check(db.Raw("SELECT has_table_privilege('aluraya_runtime',?,'INSERT,UPDATE,DELETE')", "finance."+table).Scan(&writable).Error)
		if writable {
			t.Fatal("runtime has direct ledger writes", table)
		}
	}

	// A corrective source can be issued by Billing independently of Finance. It
	// must never negate an original that has already been reversed manually.
	record := func(original string) string {
		t.Helper()
		v := input
		v.SourceKey, v.SourceID = "synthetic:"+id(), id()
		if original != "" {
			v.ReversalOfIntentID = &original
			v.SourceType = "reversal"
			v.NetAmount, v.PatientAmount, v.PayerAmount = "-10.0000", "-7.0000", "-3.0000"
			v.MoneySnapshot = json.RawMessage(`{"synthetic":true,"net_amount":"-10.0000"}`)
		}
		var out financeapi.Result
		check(db.Transaction(func(tx *gorm.DB) error { var e error; out, e = svc.RecordIntent(context.Background(), tx, v); return e }))
		return out.ID
	}
	prepare := func(intent string) object {
		return approve("journals", object{"source_kind": "intent", "source_id": intent, "period_id": next, "accounting_date": "2025-02-01", "reason": reason, "evidence_ref": "SYN-CHECK", "idempotency_key": id()})
	}
	post := func(doc object, want int) object {
		return request(poster, "finance/journals/"+doc["id"].(string)+"/post", object{"version": doc["version"], "request_key": id()}, want)
	}
	late := prepare(record(source.ID))
	post(late, 409)
	if r := trial(next); r["document_count"] != float64(2) {
		t.Fatal(r)
	}
	// Conversely, a new Billing correction arriving after proposal review blocks execution.
	original := record("")
	nextEntry := post(prepare(original), 200)
	proposed := approve("reversal-proposals", object{"entry_id": nextEntry["entry_id"], "period_id": next, "accounting_date": "2025-02-02", "reason": reason, "evidence_ref": "SYN-OVERLAP", "idempotency_key": id()})
	correcting := record(original)
	request(poster, "finance/reversal-proposals/"+proposed["id"].(string)+"/execute", object{"version": proposed["version"], "request_key": id()}, 409)
	post(prepare(correcting), 200)
	if r := trial(next); r["document_count"] != float64(4) || r["totals"].(object)["closing_dr"] != "0.0000" {
		t.Fatal(r)
	}
}
