package revenue

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"aluraya/backend/internal/modules/finance"
	"aluraya/backend/internal/modules/identity"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/testutil"
	"gorm.io/gorm"
)

// Runs against issued invoices from the Billing integration fixture, with a
// real session and the ordinary runtime database role.
func testPayerRemittance(t *testing.T, db *gorm.DB, billing *BillingService, fin *finance.Service, maker, reviewer string, first, second BillingInvoice, contentHash string, credit func()) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	id := func() string { v, err := audit.NewID(); must(err); return v }
	facility, account := first.FacilityID, id()
	exec := func(q string, args ...any) { t.Helper(); must(db.Exec(q, args...).Error) }
	exec(`INSERT INTO finance.cash_bank_accounts(id,facility_id,code,name,kind,coa_account_id,bank_name,account_last4,opening_amount,opening_date,opening_evidence,status,version,created_by,last_edited_by,created_at,updated_at)
		SELECT ?,?,'PREVIEW','Synthetic bank','bank',id,'Synthetic','0101',0,'2025-01-01','Synthetic evidence','draft',1,?,?,now(),now() FROM finance.accounts WHERE facility_id=? AND code='SYN_BANK'`, account, facility, maker, maker, facility)
	exec("UPDATE finance.cash_bank_accounts SET status='submitted',submitted_by=?,version=2 WHERE id=?", maker, account)
	exec("UPDATE finance.cash_bank_accounts SET status='active',reviewed_by=?,reviewed_at=now(),version=3 WHERE id=?", reviewer, account)
	receivedAt := time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Second)
	newStatement := func(reference string) string {
		line := id()
		exec(`INSERT INTO finance.bank_statement_lines(id,facility_id,account_id,reference,booked_date,direction,amount,evidence_ref,binding_kind,status,version,created_by,last_edited_by,created_at,updated_at)
            VALUES(?,?,?,?,?,'in',100,'Synthetic evidence','none','draft',1,?,?,now(),now())`, line, facility, account, reference, today(receivedAt), maker, maker)
		exec("UPDATE finance.bank_statement_lines SET status='submitted',submitted_by=?,version=2 WHERE id=?", maker, line)
		exec("UPDATE finance.bank_statement_lines SET status='approved',reviewed_by=?,reviewed_at=now(),version=3 WHERE id=?", reviewer, line)
		return line
	}
	line := newStatement("SYN-REMIT")
	profile, claim, packet := id(), id(), id()
	exec(`INSERT INTO revenue.claim_profiles(id,facility_id,lineage_id,revision,code,name,payer_kind,schema_version,grouper_version,required_documents,v_claim_adapter,e_klaim_adapter,manual_transport,instructions,status,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,1,'SYN','Synthetic profile','insurance','1','1','[]','disabled','disabled','manual_handoff','SYN','draft',1,?,?,now(),now())`, profile, facility, profile, maker, maker)
	exec(`INSERT INTO revenue.claim_cases(id,facility_id,invoice_id,profile_id,encounter_id,original_patient_id,canonical_patient_id,guarantor_id,patient_snapshot,profile_snapshot,invoice_snapshot,status,version,accepted_amount,settlement_snapshot,created_by,reason,evidence_ref,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,'{}','{}','{}','accepted',1,40,'{}',?,'SYN','SYN',now(),now())`, claim, facility, second.ID, profile, second.EncounterID, second.OriginalPatientID, second.CanonicalPatientID, *second.GuarantorID, maker)
	exec(`INSERT INTO revenue.claim_packets(id,facility_id,case_id,revision,source_hash,content,sha256,claimed_amount,invoice_content_hash,status,version,created_by,reviewed_by,correction_reason,reason,evidence_ref,created_at,updated_at)
		VALUES(?,?,?,1,?,'{}',?,40,?,'reviewed',2,?,?,'','SYN','SYN',now(),now())`, packet, facility, claim, contentHash, contentHash, contentHash, maker, reviewer)
	exec("UPDATE revenue.claim_cases SET latest_packet_id=?,version=version+1 WHERE id=?", packet, claim)
	const origin = "https://example.test"
	access, err := identity.New(db, identity.Config{Environment: "test", SessionTTL: time.Hour, TrustedOrigins: []string{origin}, EncryptionKey: make([]byte, 32), RequireAdminMFA: true})
	must(err)
	mux := http.NewServeMux()
	access.RegisterRoutes(mux)
	billing.RegisterRoutes(mux, access)
	fin.RegisterRoutes(mux, access)
	fin.RegisterPayerRemittances(mux, access, billing)
	type object = map[string]any
	type session struct{ token, csrf string }
	base := "/api/v1/finance/cash-bank-accounts/" + account
	transfers := base + "/payer-remittances"
	request := func(who session, path string, body object) *httptest.ResponseRecorder {
		method := "POST"
		if body == nil {
			method = "GET"
		}
		raw := bRaw(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		req.Header.Set("X-CSRF-Token", who.csrf)
		req.AddCookie(&http.Cookie{Name: "aluraya_session", Value: who.token})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}
	call := func(who session, path string, body object, want int) object {
		t.Helper()
		w := request(who, path, body)
		if w.Code != want {
			t.Fatalf("%s: want %d, got %d %s", path, want, w.Code, w.Body.String())
		}
		if path != "/api/v1/auth/me" && (strings.Contains(w.Body.String(), "patient") || strings.Contains(w.Body.String(), "SYN_PRIVATE")) {
			t.Fatal("patient data returned")
		}
		var out object
		must(json.Unmarshal(w.Body.Bytes(), &out))
		return out
	}
	api := func(who session, body object, want int) object {
		t.Helper()
		return call(who, base+"/statement-lines/"+line+"/payer-remittance-preview", body, want)
	}
	user := func(role, fac string) session {
		uid := id()
		hash := sha256.Sum256([]byte(id()))
		who := session{token: base64.RawURLEncoding.EncodeToString(hash[:])}
		exec("INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active,mfa_secret) VALUES(?,?,'Synthetic Finance','unused',?,?,?,true,'synthetic')", uid, uid+"@example.test", role, fac, id())
		exec("INSERT INTO iam.sessions(token_hash,user_id,mfa_authenticated,expires_at,created_at) VALUES(?,?,true,now()+interval '1 hour',now())", fmt.Sprintf("%x", sha256.Sum256([]byte(who.token))), uid)
		who.csrf = call(who, "/api/v1/auth/me", nil, 200)["csrf_token"].(string)
		return who
	}
	viewer := user("finance_viewer", facility)
	a, b := object{"invoice_number": first.Number, "amount": "60"}, object{"invoice_number": second.Number, "amount": "40"}
	input := object{"version": 3, "guarantor_code": "SYN_" + *first.GuarantorID, "items": []object{a, b}}
	api(user("billing_viewer", facility), input, 403)
	api(user("finance_viewer", id()), input, 404)
	input["version"] = 2
	api(viewer, input, 409)
	input["version"] = 3
	counts := func() string {
		var v string
		must(db.Raw(`SELECT concat_ws('/',
			(SELECT count(*) FROM revenue.billing_payments WHERE facility_id=scope.id),
			(SELECT count(*) FROM revenue.billing_receipts WHERE facility_id=scope.id),
			(SELECT count(*) FROM revenue.billing_allocations WHERE facility_id=scope.id),
			(SELECT count(*) FROM finance.settlement_intents WHERE facility_id=scope.id),
			(SELECT count(*) FROM mpi.reference_uses WHERE facility_id=scope.id AND domain='revenue.billing'),
			(SELECT count(*) FROM audit.events WHERE facility_id=scope.id AND action='billing.payment_confirmed'),
			(SELECT count(*) FROM platform.outbox_events WHERE facility_id=scope.id AND kind='billing.payment_confirmed.v1'),
			(SELECT status FROM revenue.claim_cases WHERE id=?),
			(SELECT version FROM finance.bank_statement_lines WHERE id=?))
			FROM (SELECT ?::uuid AS id) scope`, claim, line, facility).Scan(&v).Error)
		return v
	}
	before := counts()
	out := api(viewer, input, 200)
	rows := out["items"].([]any)
	if out["matches"] != true || rows[0].(object)["reserved"] != "10.0000" || rows[0].(object)["available"] != "70.0000" || rows[1].(object)["claim_remaining"] != "40.0000" {
		t.Fatalf("wrong eligibility: %+v", out)
	}
	// The same limits, chosen from a list instead of typed by hand.
	open := func(who session, code string, want int) map[string]object {
		t.Helper()
		found := map[string]object{}
		out := call(who, "/api/v1/finance/payer-receivables?guarantor_code="+code, nil, want)
		if want == 200 {
			for _, raw := range out["items"].([]any) {
				found[raw.(object)["invoice_number"].(string)] = raw.(object)
			}
		}
		return found
	}
	code := input["guarantor_code"].(string)
	choices := open(viewer, code, 200)
	if x, y := choices[first.Number], choices[second.Number]; x == nil || y == nil || x["suggested"] != "70.0000" || x["reserved"] != "10.0000" ||
		x["due"] != "80.0000" || y["suggested"] != "40.0000" || y["claim_status"] != "accepted" {
		t.Fatalf("wrong receivable choices: %v", choices)
	}
	if len(open(viewer, "NO_MATCH", 200)) != 0 || len(open(user("finance_viewer", id()), code, 200)) != 0 {
		t.Fatal("receivables disclosed for another payer or facility")
	}
	open(viewer, "", 422)
	open(user("billing_viewer", facility), code, 403)
	// The aging totals name a patient share, never a patient.
	aged := object{}
	must(json.Unmarshal(request(viewer, "/api/v1/finance/receivable-aging", nil).Body.Bytes(), &aged))
	sum := decimal.Decimal{}
	for _, raw := range aged["guarantors"].([]any) {
		sum, err = sum.Add(decimal.MustParse(raw.(object)["total"].(string)))
		must(err)
	}
	if total := aged["total"].(object)["payer_due"]; sum.IsZero() || sum.String() != total {
		t.Fatalf("guarantor aging %s differs from payer total %v", sum, total)
	}
	input["guarantor_code"] = "NO_MATCH"
	if api(viewer, input, 200)["matches"] != false {
		t.Fatal("wrong payer matched")
	}
	input["guarantor_code"] = "SYN_" + *first.GuarantorID
	a["amount"], b["amount"] = "59", "41"
	if api(viewer, input, 200)["items"].([]any)[1].(object)["status"] != "exceeds_claim" {
		t.Fatal("accepted amount exceeded")
	}
	a["amount"], b["amount"] = "71", "29"
	if api(viewer, input, 200)["items"].([]any)[0].(object)["status"] != "exceeds_due" {
		t.Fatal("pending reservation ignored")
	}
	if before != counts() {
		t.Fatal("preview created a financial effect")
	}
	a["amount"], b["amount"] = "60", "40"
	submit := func(line string) object {
		return object{"version": 3, "statement_id": line, "request_key": id(), "guarantor_code": input["guarantor_code"],
			"items": input["items"], "received_at": receivedAt, "evidence_ref": "Synthetic bank evidence"}
	}
	review := func() object {
		return object{"version": 1, "request_key": id(), "review_ref": "Synthetic bank review"}
	}
	operator, supervisor := user("finance_maker", facility), user("finance_reviewer", facility)
	primary, other := newStatement("SYN-TRANSFER-A"), newStatement("SYN-TRANSFER-B")
	call(viewer, transfers, submit(primary), 403)
	call(user("finance_maker", id()), transfers, submit(primary), 404)
	badDate := submit(primary)
	badDate["received_at"] = receivedAt.Add(-24 * time.Hour)
	call(operator, transfers, badDate, 422)
	duplicate := submit(primary)
	duplicate["items"] = []object{a, a}
	call(operator, transfers, duplicate, 422)
	a["amount"], b["amount"] = "59", "41"
	call(operator, transfers, submit(primary), 409)
	a["amount"], b["amount"] = "71", "29"
	call(operator, transfers, submit(primary), 409)
	a["amount"], b["amount"] = "60", "40"
	if err := db.Transaction(func(tx *gorm.DB) error {
		row, err := billing.remittanceEligibility(context.Background(), tx, first, "bpjs")
		if err == nil && row.ClaimStatus != "unconfirmed" {
			return errors.New("BPJS receipt allowed without a claim")
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// An admin with both grants still cannot approve their own batch.
	admin := user("admin", facility)
	rejected := call(admin, transfers, submit(primary), 201)["item"].(object)
	rejectedPath := transfers + "/" + rejected["id"].(string)
	call(admin, rejectedPath+"/approve", review(), 403)
	rejection := review()
	call(supervisor, rejectedPath+"/reject", rejection, 200)
	if call(supervisor, rejectedPath+"/reject", rejection, 200)["replayed"] != true {
		t.Fatal("rejection replay was not recognized")
	}
	call(supervisor, rejectedPath+"/approve", review(), 409)

	// Rejection frees the statement. A live submission must reserve it.
	in := submit(primary)
	submitted := call(operator, transfers, in, 201)["item"].(object)
	if submitted["status"] != "submitted" || call(operator, transfers, in, 200)["replayed"] != true {
		t.Fatal("missing submitted batch or submit replay")
	}
	call(operator, transfers, submit(primary), 409)
	// A statement has one owner across digital reconciliation and direct collections.
	insertGroup := func(statement string) error {
		return db.Exec(`INSERT INTO finance.bank_statement_groups(id,facility_id,account_id,statement_id,binding_kind,status,version,created_by,last_edited_by,created_at,updated_at)
  VALUES(?,?,?,?,'receipt','draft',1,?,?,now(),now())`, id(), facility, account, statement, maker, maker).Error
	}
	var state interface{ SQLState() string }
	if err := insertGroup(primary); !errors.As(err, &state) || state.SQLState() != "23505" {
		t.Fatalf("expected unique statement claim, got %v", err)
	}
	// Changing an unconfirmed transfer requires a verified review session.
	if err := db.Exec(`UPDATE finance.payer_remittances SET status='rejected',version=2,reviewed_by=?,reviewed_at=now(),review_ref='No staff session' WHERE id=?`, reviewer, submitted["id"]).Error; !errors.As(err, &state) || state.SQLState() != "42501" {
		t.Fatalf("missing session check: %v", err)
	}
	in["evidence_ref"] = "Changed evidence with old key"
	call(operator, transfers, in, 409)
	path := transfers + "/" + submitted["id"].(string) + "/approve"
	call(operator, path, review(), 403)
	stale := review()
	stale["version"] = 2
	call(supervisor, path, stale, 409)
	if before != counts() {
		t.Fatal("submission or rejection created a financial effect")
	}

	// Fail after the second settlement has written to the real database.
	// No receipt, allocation, MPI use, audit or outbox from the first may leak.
	firstReview := review()
	func() {
		original := billing.ports.RecordFinance
		defer func() { billing.ports.RecordFinance = original }()
		attempts := 0
		billing.ports.RecordFinance = func(ctx context.Context, tx *gorm.DB, f, actor string, input revenueapi.BillingFinanceInput, req string) (json.RawMessage, error) {
			raw, err := original(ctx, tx, f, actor, input, req)
			attempts++
			if attempts == 2 && err == nil {
				return nil, errors.New("synthetic failure after second settlement")
			}
			return raw, err
		}
		call(supervisor, path, firstReview, 503)
		if attempts != 2 || before != counts() {
			t.Fatal("failed multi-invoice approval was not rolled back")
		}
	}()

	// Distinct statements and independent reviewers race for the same invoices.
	// The loser must re-read the lowered outstanding balance after acquiring locks.
	secondBatch := call(operator, transfers, submit(other), 201)["item"].(object)
	type attempt struct {
		who    session
		path   string
		body   object
		result *httptest.ResponseRecorder
	}
	firstTry := attempt{who: supervisor, path: path, body: firstReview}
	secondTry := attempt{who: user("finance_reviewer", facility), path: transfers + "/" + secondBatch["id"].(string) + "/approve", body: review()}
	results := make(chan attempt, 2)
	start := make(chan struct{})
	for _, a := range []attempt{firstTry, secondTry} {
		go func(a attempt) {
			<-start
			a.result = request(a.who, a.path, a.body)
			results <- a
		}(a)
	}
	close(start)
	winner, loser := <-results, <-results
	if winner.result.Code != 200 {
		winner, loser = loser, winner
	}
	if winner.result.Code != 200 || loser.result.Code != 409 {
		t.Fatalf("competing transfers returned %d and %d: %s / %s", winner.result.Code, loser.result.Code, winner.result.Body, loser.result.Body)
	}
	after := counts()
	replay := call(winner.who, winner.path, winner.body, 200)
	confirmed := replay["item"].(object)
	if replay["replayed"] != true || confirmed["status"] != "confirmed" || after != counts() {
		t.Fatal("approval replay not idempotent")
	}
	call(winner.who, winner.path, review(), 409)
	if got := call(viewer, transfers+"?limit=20&offset=0", nil, 200); len(got["items"].([]any)) != 3 {
		t.Fatalf("unexpected transfer list %v", got)
	}
	for _, raw := range confirmed["items"].([]any) {
		row := raw.(object)
		if row["settlement_id"] == nil || row["receipt_id"] != nil || row["invoice_id"] != nil {
			t.Fatal("reviewer should see only the journal link")
		}
	}
	var detailed int
	for _, raw := range call(admin, transfers, nil, 200)["items"].([]any) {
		batch := raw.(object)
		if batch["status"] != "confirmed" {
			continue
		}
		for _, rawItem := range batch["items"].([]any) {
			line := rawItem.(object)
			if line["settlement_id"] == nil || line["invoice_id"] == nil || line["receipt_id"] == nil {
				t.Fatal("missing authorized detail links")
			}
			detailed++
		}
	}
	if detailed != 2 {
		t.Fatal("expected both receipt links")
	}
	verifyPayerReceipts(t, db, billing, first, second, claim, confirmed, receivedAt)
	// These account views must agree with the monetary batch. The pending
	// statement remains separate and cannot contribute to bank activity.
	settlements := make(map[string]string)
	for _, raw := range call(viewer, base+"/coverage?limit=100&offset=0", nil, 200)["items"].([]any) {
		row := raw.(object)
		if row["kind"] == "bank_receipt" {
			if row["status"] != "linked_this" || row["binding_account_id"] != account {
				t.Fatalf("incorrect bank coverage: %v", row)
			}
			settlements[row["settlement_id"].(string)] = row["amount"].(string)
		}
	}
	if len(settlements) != 2 {
		t.Fatalf("expected two covered transfer payments, got %v", settlements)
	}
	activity := call(viewer, base+"/activity?limit=100&offset=0", nil, 200)["items"].([]any)
	if len(activity) != 2 {
		t.Fatalf("unexpected account activity: %v", activity)
	}
	for _, raw := range activity {
		row := raw.(object)
		sid := row["settlement_id"].(string)
		if row["kind"] != "bank_receipt" || settlements[sid] != row["amount"] {
			t.Fatalf("coverage/activity mismatch: %v", row)
		}
		delete(settlements, sid)
	}
	for _, view := range []struct{ path, idField, statusField, prefix string }{
		{"/statement-lines", "id", "transfer_status", ""},
		{"/reconciliation-worklist", "statement_id", "status", "transfer_"},
	} {
		rows := call(viewer, base+view.path+"?limit=100&offset=0", nil, 200)["items"].([]any)
		found := 0
		for _, raw := range rows {
			row := raw.(object)
			if row[view.idField] != primary && row[view.idField] != other {
				continue
			}
			want := view.prefix + "submitted"
			if row[view.idField] == confirmed["statement_id"] {
				want = view.prefix + "confirmed"
			}
			if row[view.statusField] != want {
				t.Fatalf("%s: expected %s, got %v", view.path, want, row)
			}
			found++
		}
		if found != 2 {
			t.Fatalf("%s: expected both statement statuses, got %v", view.path, rows)
		}
	}
	if err := insertGroup(confirmed["statement_id"].(string)); !errors.As(err, &state) || state.SQLState() != "23505" {
		t.Fatalf("confirmed statement reused: %v", err)
	}
	testutil.Chart{Deposit: "SYN_HELD"}.Activate(t, db, facility, maker, reviewer)
	testPayerOverpayment(t, db, facility, account, first.Number, input["guarantor_code"].(string), newStatement("SYN-OVERPAID"), newStatement("SYN-OVERPAID-REJECT"), receivedAt,
		func(who string, path string, body object, want int) object {
			t.Helper()
			return call(map[string]session{"maker": operator, "reviewer": supervisor, "viewer": viewer}[who], base+path, body, want)
		})
	credit()
	if api(viewer, input, 200)["items"].([]any)[1].(object)["claim_status"] != "stale" {
		t.Fatal("invoice changes ignored")
	}
	call(loser.who, loser.path, review(), 409)
	call(loser.who, strings.TrimSuffix(loser.path, "approve")+"reject", review(), 200)
	independent := id()
	exec("INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) VALUES(?,?,'Synthetic Reviewer','unused','finance_reviewer',?,?,true)", independent, independent+"@example.test", facility, id())
	exec("UPDATE finance.bank_statement_lines SET status='voided',voided_by=?,voided_at=now(),decision_reason='Synthetic statement void',version=4 WHERE id=?", independent, line)
	input["version"] = 4
	api(viewer, input, 409)
}

// H3b: the guarantor sent 100 for an invoice that can still take 10.
func testPayerOverpayment(t *testing.T, db *gorm.DB, facility, account, invoice, payer, statement, refused string, receivedAt time.Time, call func(string, string, map[string]any, int) map[string]any) {
	t.Helper()
	type object = map[string]any
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	id := func() string { v, err := audit.NewID(); must(err); return v }
	coa := func(code string) string {
		var v string
		must(db.Raw("SELECT id FROM finance.accounts WHERE facility_id=? AND code=?", facility, code).Scan(&v).Error)
		if v == "" {
			t.Fatalf("missing account %s", code)
		}
		return v
	}
	held := coa("SYN_HELD")
	submit := func(line, amount, target string) object {
		return object{"version": 3, "statement_id": line, "request_key": id(), "guarantor_code": payer, "items": []object{{"invoice_number": invoice, "amount": amount}},
			"received_at": receivedAt, "evidence_ref": "Synthetic bank evidence", "overpayment_account_id": target}
	}
	const transfers = "/payer-remittances"
	preview := call("viewer", "/statement-lines/"+statement+"/payer-remittance-preview",
		object{"version": 3, "guarantor_code": payer, "items": []object{{"invoice_number": invoice, "amount": "10"}}, "overpayment_account_id": held}, 200)
	if preview["matches"] != true || preview["overpayment"] != "90.0000" {
		t.Fatalf("overpayment preview: %v", preview)
	}
	call("maker", transfers, submit(statement, "9", held), 409)
	for _, wrong := range []string{coa("SYN_BANK"), coa("SYN_DEPOSIT"), id()} {
		call("maker", transfers, submit(statement, "10", wrong), 409)
	}
	call("maker", transfers, submit(statement, "10", ""), 422)
	intents := func() int64 {
		var n int64
		must(db.Table("finance.settlement_intents").Where("facility_id=? AND kind='payer_overpayment'", facility).Count(&n).Error)
		return n
	}
	review := func(row object, action string, want int) object {
		t.Helper()
		return call("reviewer", transfers+"/"+row["id"].(string)+"/"+action, object{"version": 1, "request_key": id(), "review_ref": "Synthetic bank review"}, want)
	}
	first := call("maker", transfers, submit(refused, "10", held), 201)["item"].(object)
	review(first, "reject", 200)
	row := call("maker", transfers, submit(statement, "10", held), 201)["item"].(object)
	if row["overpayment"] != "90.0000" || row["overpayment_account_code"] != "SYN_HELD" || intents() != 0 {
		t.Fatalf("held before review: %v", row)
	}
	done := review(row, "approve", 200)["item"].(object)
	sid, _ := done["overpayment_settlement_id"].(string)
	if done["status"] != "confirmed" || sid == "" || intents() != 1 {
		t.Fatalf("missing overpayment source: %v", done)
	}
	var lines string
	must(db.Raw(`SELECT string_agg((l->>'account_code')||':'||(l->>'dr')||':'||(l->>'cr'),' ' ORDER BY l->>'account_code')
 FROM finance.settlement_intents s, jsonb_array_elements(s.lines) l WHERE s.id=? AND s.source_id=? AND s.occurred_at=?`, sid, row["id"], receivedAt).Scan(&lines).Error)
	if lines != "SYN_BANK:90.0000:0.0000 SYN_HELD:0.0000:90.0000" {
		t.Fatalf("overpayment journal source: %s", lines)
	}
	var paid string
	must(db.Raw("SELECT sum(amount)::text FROM revenue.billing_payments WHERE bank_transfer_id=?", row["id"]).Scan(&paid).Error)
	if paid != "10.0000" {
		t.Fatalf("invoice receipt %s includes the held money", paid)
	}
	// Bank coverage, activity and the reconciliation worklist see the whole transfer.
	for path, key := range map[string]string{"/coverage?limit=100": "settlement_id", "/activity?limit=100": "settlement_id", "/reconciliation-worklist?limit=100": "statement_id"} {
		want, found := sid, false
		if key == "statement_id" {
			want = statement
		}
		for _, raw := range call("viewer", path, nil, 200)["items"].([]any) {
			item := raw.(object)
			if item[key] != want {
				continue
			}
			found = true
			if status, ok := item["status"]; ok && status != "linked_this" && status != "transfer_confirmed" {
				t.Fatalf("%s: %v", path, item)
			}
			if valid, ok := item["source_valid"]; ok && valid != true {
				t.Fatalf("%s: %v", path, item)
			}
		}
		if !found {
			t.Fatalf("%s misses the overpaid transfer", path)
		}
	}
	// The source exists only through an approved transfer.
	if err := db.Exec(`INSERT INTO finance.settlement_intents SELECT (jsonb_populate_record(s,jsonb_build_object('id',gen_random_uuid(),'source_id',?::uuid,'source_key','bank:payer_overpayment:'||?))).*
 FROM finance.settlement_intents s WHERE s.id=?`, first["id"], first["id"], sid).Error; err == nil || !strings.Contains(err.Error(), "supplier source requires approval") {
		t.Fatalf("runtime wrote an overpayment source: %v", err)
	}
}

func verifyPayerReceipts(t *testing.T, db *gorm.DB, billing *BillingService, first, second BillingInvoice, claim string, confirmed map[string]any, receivedAt time.Time) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	receipts := map[string]string{}
	for _, raw := range confirmed["items"].([]any) {
		item := raw.(map[string]any)
		receipts[item["invoice_number"].(string)] = item["receipt_number"].(string)
	}
	if len(receipts) != 2 || receipts[first.Number] == receipts[second.Number] {
		t.Fatal("missing or duplicate receipts")
	}
	var state string
	must(db.Raw("SELECT status FROM revenue.claim_cases WHERE id=?", claim).Scan(&state).Error)
	if state != "accepted" {
		t.Fatal("remittance automatically changed claim outcome")
	}
	for _, check := range []struct {
		invoice               BillingInvoice
		payerPaid, patientDue string
	}{{first, "60.0000", "20.0000"}, {second, "40.0000", "0.0000"}} {
		v := check.invoice
		bal, err := billing.balance(context.Background(), db, v)
		must(err)
		if bal.PatientDue.String() != check.patientDue || !bal.PatientPaid.IsZero() || bal.PayerPaid.String() != check.payerPaid || bal.PayerDue.String() != "20.0000" {
			t.Fatalf("incorrect payer balance or patient affected: %+v", bal)
		}
		var payment string
		must(db.Raw(`SELECT p.id FROM revenue.billing_payments p
            JOIN revenue.billing_receipts r ON r.payment_id=p.id AND r.method=p.method AND r.amount=p.amount AND r.party=p.party
            JOIN revenue.billing_allocations a ON a.payment_id=p.id AND a.invoice_id=p.invoice_id AND a.amount=p.amount AND a.party=p.party
            JOIN finance.settlement_intents si ON si.payment_id=p.id AND si.source_id=p.id AND si.invoice_id=p.invoice_id
            JOIN audit.events ev ON ev.object_id=p.id::text AND ev.action='billing.payment_confirmed'
            JOIN platform.outbox_events o ON o.payload->>'object_id'=p.id::text AND o.kind='billing.payment_confirmed.v1'
            JOIN mpi.reference_uses ref ON ref.object_key='payment:'||p.id::text AND ref.original_patient_id=p.original_patient_id
            WHERE p.facility_id=? AND p.bank_transfer_id=? AND p.invoice_id=? AND r.number=?
              AND p.method='bank_transfer' AND p.party='payer' AND p.status='confirmed' AND p.shift_id IS NULL
              AND p.provider='' AND p.external_id='' AND p.amount=? AND p.received_at=? AND p.confirmed_at>p.received_at
              AND si.kind='bank_receipt' AND si.method=p.method AND si.occurred_at=p.received_at
              AND si.total_dr=p.amount AND si.total_cr=p.amount AND si.payer_amount=p.amount AND si.patient_amount=0
              AND EXISTS (SELECT 1 FROM jsonb_array_elements(si.lines) l WHERE l->>'account_code'='SYN_BANK' AND (l->>'dr')::numeric=p.amount)
              AND EXISTS (SELECT 1 FROM jsonb_array_elements(si.lines) l WHERE l->>'account_code'='SYN_PAYER_AR' AND (l->>'cr')::numeric=p.amount)`,
			v.FacilityID, confirmed["id"], v.ID, receipts[v.Number], check.payerPaid, receivedAt).Scan(&payment).Error)
		if payment == "" {
			t.Fatal("missing bank payment, allocation, receipt, balanced finance intent, MPI, audit or outbox")
		}
		deny := func(err error) {
			t.Helper()
			var pg interface{ SQLState() string }
			if !errors.As(err, &pg) || pg.SQLState() != "23514" {
				t.Fatalf("expected bank payment database guard, got %v", err)
			}
		}
		deny(db.Exec(`INSERT INTO revenue.billing_refunds(id,facility_id,payment_id,invoice_id,original_patient_id,canonical_patient_id,party,amount,method,status,version,finance_snapshot,reason,evidence_ref,created_by,created_at,updated_at)
            SELECT ?,facility_id,id,invoice_id,original_patient_id,canonical_patient_id,party,amount,'cash','pending',1,'{}',reason,evidence_ref,created_by,now(),now()
            FROM revenue.billing_payments WHERE id=?`, bID(), payment).Error)
		deny(db.Exec(`INSERT INTO revenue.billing_allocations(id,facility_id,invoice_id,payment_id,kind,party,amount,finance_snapshot,reason,evidence_ref,created_by,created_at)
            SELECT ?,facility_id,invoice_id,payment_id,kind,party,amount,finance_snapshot,reason,evidence_ref,created_by,now()
            FROM revenue.billing_allocations WHERE payment_id=?`, bID(), payment).Error)
	}
}
