package revenue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"aluraya/backend/internal/modules/frontdesk"
	"aluraya/backend/internal/modules/identity"
	"aluraya/backend/internal/modules/mpi"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"aluraya/backend/internal/platform/audit"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestClaimsMoneyAndCanonicalHash(t *testing.T) {
	for _, input := range []string{"0", "1.0000", "9007199254740993", "9999999999999999.0000"} {
		if _, e := clMoney(input, false); e != nil {
			t.Fatalf("whole amount rejected %s", input)
		}
	}
	for _, input := range []string{"-1", "1.0001", "NaN", "1e4", "10000000000000000.0000", ""} {
		if _, e := clMoney(input, false); e == nil {
			t.Fatalf("invalid amount accepted %s", input)
		}
	}
	if _, e := clMoney("0", true); e == nil {
		t.Fatal("zero positive amount accepted")
	}
	a := json.RawMessage(`{"b":"9007199254740993.0000","a":{"version":2}}`)
	b := json.RawMessage(`{"a":{"version":2},"b":"9007199254740993.0000"}`)
	if clHash(a) != clHash(b) {
		t.Fatal("canonical hash changed with object key ordering")
	}
}

// Real Identity/MPI and PostgreSQL are used. Invoice, clinical and settlement
// ports are controlled same-transaction owner boundaries; the root HTTP suite
// proves the actual Billing/EMR/Finance composition independently.
func TestClaimsIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires migrated dedicated _test PostgreSQL")
	}
	u, e := url.Parse(dsn)
	if e != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("dedicated _test database required")
	}
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal("connect test PostgreSQL")
	}
	raw, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = raw.Close() })
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	id := clID
	ctx := context.Background()
	facility, unit, maker, checker, foreign, doctor, patientID, encID := id(), id(), id(), id(), id(), id(), id(), id()
	third := id()
	now := time.Now().UTC().Truncate(time.Microsecond)
	password := "Synthetic Claims Test Password"
	hash, e := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	must(e)
	for _, v := range []struct{ id, fac, role string }{{maker, facility, "admin"}, {checker, facility, "admin"}, {third, facility, "admin"}, {foreign, id(), "admin"}} {
		must(db.Exec("INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id)VALUES(?,?,?, ?,?,?,?)", v.id, v.id+"@example.test", "Synthetic Claims Staff", string(hash), v.role, v.fac, unit).Error)
	}
	must(db.Exec("INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by)VALUES(?,?,'facility','SYN_CLAIMS_FAC','Synthetic Claims Facility',?)", facility, facility, maker).Error)
	must(db.Exec("INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by)VALUES(?,?,'unit',?,'SYN_CLAIMS_UNIT','Synthetic Claims Unit',?)", unit, facility, facility, maker).Error)
	must(db.Exec("INSERT INTO people.staff(id,facility_id,employee_code,name,profession,created_by,updated_by)VALUES(?,?,'SYN_CLAIMS_DOC','Synthetic Claims Doctor','doctor',?,?)", doctor, facility, maker, maker).Error)
	patient := mpi.Patient{ID: patientID, FacilityID: facility, MRN: "SYN_CLAIMS_MRN", Name: "SYN_PRIVATE_CLAIM_PATIENT", Sex: "unknown", IdentityStatus: "temporary", IdentityKind: "unknown", VerificationSource: "unknown", Status: "active", Version: 1, CreatedBy: maker, UpdatedBy: maker, CreatedAt: now, UpdatedAt: now}
	must(db.Create(&patient).Error)
	schedule := frontdesk.Schedule{ID: id(), FacilityID: facility, Code: "SYN_CLAIM_SESSION", Name: "Synthetic Claims Session", UnitID: unit, DoctorStaffID: doctor, ActionCode: "SYN_CLAIMS", StartsAt: now, EndsAt: now.Add(time.Hour), Quota: 10, Status: "published", PublishedAt: &now, Version: 1, UnitSnapshot: json.RawMessage(`{}`), DoctorSnapshot: json.RawMessage(`{}`), CreatedBy: maker, UpdatedBy: maker, CreatedAt: now, UpdatedAt: now}
	must(db.Create(&schedule).Error)
	booking := frontdesk.Booking{ID: id(), FacilityID: facility, ScheduleID: schedule.ID, OriginalPatientID: patientID, CanonicalPatientID: patientID, UnitID: unit, DoctorStaffID: doctor, ServiceDate: now.Format("2006-01-02"), PatientSnapshot: json.RawMessage(`{}`), ScheduleSnapshot: json.RawMessage(`{}`), CoverageSnapshot: json.RawMessage(`{}`), Priority: "normal", Status: "booked", Version: 1, CreatedBy: maker, UpdatedBy: maker, CreatedAt: now, UpdatedAt: now}
	must(db.Create(&booking).Error)
	enc := frontdesk.Encounter{ID: encID, FacilityID: facility, BookingID: booking.ID, ScheduleID: schedule.ID, OriginalPatientID: patientID, CanonicalPatientID: patientID, UnitID: unit, DoctorStaffID: doctor, ServiceDate: booking.ServiceDate, PatientSnapshot: json.RawMessage(`{}`), ScheduleSnapshot: json.RawMessage(`{}`), CoverageSnapshot: json.RawMessage(`{}`), AdministrativeStatus: "registered", ClinicalStatus: "not_documented", FinancialStatus: "not_invoiced", Version: 1, RegisteredBy: maker, UpdatedBy: maker, RegisteredAt: now, UpdatedAt: now}
	must(db.Create(&enc).Error)
	mpiSvc := mpi.New(db)
	var ownerMu sync.RWMutex
	invoices := map[string]revenueapi.ClaimInvoiceReference{}
	settlements := map[string]revenueapi.ClaimSettlementReference{}
	docID := id()
	clinical := clRaw(map[string]any{"encounter_id": encID, "original_patient_id": patientID, "encounter_version": 1, "final_documents": []map[string]any{{"id": docID, "kind": "soap", "version": 2, "sha256": clHash("Synthetic clinical document")}}, "diagnoses": []any{}, "procedures": []any{}})
	actual := func(tx *gorm.DB, fac string) error {
		if !clTx(tx) || fac != facility {
			return errors.New("owner requires same-facility caller transaction")
		}
		return nil
	}
	svc := NewClaims(db, ClaimsPorts{MPIResolver: mpiSvc, MPIReferences: mpiSvc, MPIIdentitySnapshots: mpiSvc, LookupInvoice: func(_ context.Context, tx *gorm.DB, fac, invoiceID string) (revenueapi.ClaimInvoiceReference, error) {
		if e := actual(tx, fac); e != nil {
			return revenueapi.ClaimInvoiceReference{}, e
		}
		ownerMu.RLock()
		defer ownerMu.RUnlock()
		v, ok := invoices[invoiceID]
		if !ok {
			return v, gorm.ErrRecordNotFound
		}
		return v, nil
	}, ClinicalFacts: func(_ context.Context, tx *gorm.DB, fac, encounter string) (json.RawMessage, error) {
		if e := actual(tx, fac); e != nil {
			return nil, e
		}
		if encounter != encID {
			return nil, gorm.ErrRecordNotFound
		}
		ownerMu.RLock()
		defer ownerMu.RUnlock()
		return append(json.RawMessage(nil), clinical...), nil
	}, ResolveCatalog: func(_ context.Context, tx *gorm.DB, fac, kind, code string, _ time.Time) (json.RawMessage, error) {
		if e := actual(tx, fac); e != nil {
			return nil, e
		}
		if kind != "diagnosis" && kind != "procedure" || !strings.HasPrefix(code, "SYN_") {
			return nil, errors.New("inactive catalog code")
		}
		return clRaw(map[string]any{"kind": kind, "code": code, "name": "Synthetic coded reference", "code_system": "SYNTHETIC", "code_version": "1", "version": 1}), nil
	}, LookupSettlement: func(_ context.Context, tx *gorm.DB, fac, invoiceID string) (revenueapi.ClaimSettlementReference, error) {
		if e := actual(tx, fac); e != nil {
			return revenueapi.ClaimSettlementReference{}, e
		}
		ownerMu.RLock()
		defer ownerMu.RUnlock()
		v, ok := settlements[invoiceID]
		if !ok {
			return revenueapi.ClaimSettlementReference{Amount: "0.0000", ReceiptIDs: []string{}, Snapshot: clRaw(map[string]any{})}, nil
		}
		return v, nil
	}})
	access, e := identity.New(db, identity.Config{Environment: "development", SessionTTL: time.Hour, TrustedOrigins: []string{"http://localhost:3000"}, EncryptionKey: bytes.Repeat([]byte{27}, 32), RequireAdminMFA: false})
	must(e)
	mux := http.NewServeMux()
	access.RegisterRoutes(mux)
	svc.RegisterRoutes(mux, access)
	type session struct{ cookie, csrf string }
	call := func(method, path string, body any, s *session) *httptest.ResponseRecorder {
		encoded := []byte{}
		if body != nil {
			encoded = clRaw(body)
		}
		r := httptest.NewRequest(method, "/api/v1/"+path, bytes.NewReader(encoded))
		r.Header.Set("Origin", "http://localhost:3000")
		if body != nil {
			r.Header.Set("Content-Type", "application/json")
		}
		if s != nil {
			r.Header.Set("Cookie", s.cookie)
			r.Header.Set("X-CSRF-Token", s.csrf)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	object := func(w *httptest.ResponseRecorder, status int) map[string]any {
		t.Helper()
		if w.Code != status {
			t.Fatalf("expected%d got%d %s", status, w.Code, w.Body.String())
		}
		var v map[string]any
		must(json.Unmarshal(w.Body.Bytes(), &v))
		return v
	}
	item := func(w *httptest.ResponseRecorder, status int) map[string]any {
		t.Helper()
		return object(w, status)["item"].(map[string]any)
	}
	login := func(actor string) *session {
		w := call("POST", "auth/login", map[string]any{"email": actor + "@example.test", "password": password}, nil)
		v := object(w, 200)
		cookies := w.Result().Cookies()
		if len(cookies) == 0 {
			t.Fatal("missing login cookie")
		}
		return &session{cookie: cookies[0].Name + "=" + cookies[0].Value, csrf: v["csrf_token"].(string)}
	}
	a, b, f := login(maker), login(checker), login(foreign)
	thirdSession := login(third)
	prefix := "revenue/claims/"
	reason, evidence := "Synthetic claims verification; no real patient or claim", "SYN_PRIVATE_CLAIMS_EVIDENCE"
	body := func(extra map[string]any) map[string]any {
		v := map[string]any{"idempotency_key": id(), "patient_id": patientID, "patient_version": 1, "encounter_version": 1, "identity_confirmed": true, "reason": reason, "evidence_ref": evidence}
		for k, x := range extra {
			v[k] = x
		}
		return v
	}
	detail := func(cid string) map[string]any { return object(call("GET", prefix+"cases/"+cid, nil, a), 200) }
	contextBody := func(cid string, extra map[string]any) map[string]any {
		d := detail(cid)
		v := body(map[string]any{"version": d["item"].(map[string]any)["version"]})
		for k, x := range extra {
			v[k] = x
		}
		return v
	}
	profileInput := map[string]any{"idempotency_key": id(), "code": "SYN_CLAIMS", "name": "Synthetic Claims Profile", "payer_kind": "bpjs", "schema_version": "SYN_SCHEMA_1", "grouper_version": "SYN_GROUPER_1", "required_documents": []string{"clinical_summary", "service_detail"}, "vclaim_adapter": "disabled", "eklaim_adapter": "manual_handoff", "manual_transport": "manual_handoff", "instructions": "Synthetic local pilot instructions; external adapters disabled"}
	profile := item(call("POST", prefix+"profiles", profileInput, a), 201)
	profile = item(call("POST", prefix+"profiles/"+profile["id"].(string)+"/submit", map[string]any{"idempotency_key": id(), "version": profile["version"]}, a), 201)
	object(call("POST", prefix+"profiles/"+profile["id"].(string)+"/approve", map[string]any{"idempotency_key": id(), "version": profile["version"]}, a), 403)
	profile = item(call("POST", prefix+"profiles/"+profile["id"].(string)+"/approve", map[string]any{"idempotency_key": id(), "version": profile["version"]}, b), 201)
	newInvoice := func() string {
		invoiceID := id()
		snapshot := clRaw(map[string]any{"invoice_id": invoiceID, "encounter_id": encID, "patient_id": patientID, "payer_amount": "100.0000", "immutable_lines": []string{"SYN_PERFORMED_LINE"}})
		ownerMu.Lock()
		invoices[invoiceID] = revenueapi.ClaimInvoiceReference{ID: invoiceID, EncounterID: encID, OriginalPatientID: patientID, CanonicalPatientID: patientID, GuarantorID: id(), PayerKind: "bpjs", Version: 1, Status: "issued", Currency: "IDR", PayerAmount: "100.0000", ContentHash: clHash(snapshot), Snapshot: snapshot}
		ownerMu.Unlock()
		return invoiceID
	}
	newCase := func() string {
		v := item(call("POST", prefix+"cases", body(map[string]any{"invoice_id": newInvoice(), "profile_id": profile["id"]}), a), 201)
		return v["id"].(string)
	}
	complete := func(cid string) {
		d := object(call("GET", prefix+"cases/"+cid+"/context", nil, a), 200)
		invoice := d["invoice"].(map[string]any)
		clin := d["clinical"].(map[string]any)
		doc := clin["final_documents"].([]any)[0].(map[string]any)
		item(call("POST", prefix+"cases/"+cid+"/codings", contextBody(cid, map[string]any{"kind": "diagnosis", "code": "SYN_CLAIM_DX", "position": "primary", "source_ref": doc["id"]}), a), 201)
		for _, v := range []map[string]any{{"kind": "clinical_summary", "reference": doc["id"], "content_sha256": doc["sha256"]}, {"kind": "service_detail", "reference": invoice["id"], "content_sha256": invoice["content_hash"]}} {
			v["notes"] = "SYN_PRIVATE_CLAIM_DOCUMENT_NOTE"
			item(call("POST", prefix+"cases/"+cid+"/documents", contextBody(cid, v), a), 201)
		}
	}
	packet := func(cid string, correction string) map[string]any {
		return item(call("POST", prefix+"cases/"+cid+"/packets", contextBody(cid, map[string]any{"correction_reason": correction}), a), 201)
	}
	packetAction := func(cid, pid, action string, extra map[string]any, s *session, status int) map[string]any {
		d := detail(cid)
		var p map[string]any
		for _, v := range d["packets"].([]any) {
			x := v.(map[string]any)
			if x["id"] == pid {
				p = x
			}
		}
		v := body(map[string]any{"version": p["version"]})
		for k, x := range extra {
			v[k] = x
		}
		return object(call("POST", prefix+"packets/"+pid+"/"+action, v, s), status)
	}
	approve := func(cid string, p map[string]any) {
		packetAction(cid, p["id"].(string), "submit", nil, a, 201)
		packetAction(cid, p["id"].(string), "approve", nil, b, 201)
	}
	handoff := func(cid string, p map[string]any) map[string]any {
		return packetAction(cid, p["id"].(string), "handoffs", map[string]any{"external_reference": "SYN_EXTERNAL_" + cid, "channel": "manual_file", "sent_at": time.Now().UTC()}, a, 201)["item"].(map[string]any)
	}
	outcome := func(cid string, h map[string]any, status, amount string) map[string]any {
		var current ClaimHandoff
		must(db.Where("id=?", h["id"]).Take(&current).Error)
		return item(call("POST", prefix+"handoffs/"+h["id"].(string)+"/outcomes", body(map[string]any{"version": current.Version, "outcome": status, "external_reference": current.ExternalReference, "response_ref": "SYN_RESPONSE_" + id(), "response_sha256": clHash("Synthetic response " + id()), "amount": amount, "occurred_at": time.Now().UTC()}), a), 201)
	}
	approveOutcome := func(v map[string]any) map[string]any {
		return object(call("POST", prefix+"outcomes/"+v["id"].(string)+"/approve", body(map[string]any{"version": v["version"]}), b), 201)
	}
	state := func() map[string]int64 {
		v := map[string]int64{}
		for _, table := range []string{"revenue.claim_cases", "revenue.claim_codings", "revenue.claim_documents", "revenue.claim_packets", "revenue.claim_handoffs", "revenue.claim_outcomes", "revenue.claim_requests", "revenue.claim_history", "mpi.reference_uses", "audit.events", "platform.outbox_events"} {
			var n int64
			q := db.Table(table).Where("facility_id=?", facility)
			if table == "audit.events" {
				q = q.Where("action LIKE 'revenue.claims.%'")
			}
			if table == "platform.outbox_events" {
				q = q.Where("kind LIKE 'revenue.claims.%'")
			}
			must(q.Count(&n).Error)
			v[table] = n
		}
		return v
	}
	t.Run("scope concurrentacceptance deficiencies codingreview and packet immutability", func(t *testing.T) {
		object(call("GET", prefix+"cases", nil, nil), 401)
		invoiceID := newInvoice()
		input := body(map[string]any{"invoice_id": invoiceID, "profile_id": profile["id"]})
		ownerMu.Lock()
		inv := invoices[invoiceID]
		inv.PayerKind = "insurance"
		invoices[invoiceID] = inv
		ownerMu.Unlock()
		object(call("POST", prefix+"cases", input, a), 409)
		ownerMu.Lock()
		inv.PayerKind = ""
		invoices[invoiceID] = inv
		ownerMu.Unlock()
		object(call("POST", prefix+"cases", input, a), 409)
		ownerMu.Lock()
		inv.PayerKind = "bpjs"
		invoices[invoiceID] = inv
		ownerMu.Unlock()
		wrong := body(map[string]any{"invoice_id": invoiceID, "profile_id": profile["id"], "patient_id": id()})
		object(call("POST", prefix+"cases", wrong, a), 409)
		var wg sync.WaitGroup
		results := make(chan *httptest.ResponseRecorder, 6)
		for range 6 {
			wg.Add(1)
			go func() { defer wg.Done(); results <- call("POST", prefix+"cases", input, a) }()
		}
		wg.Wait()
		close(results)
		cid := ""
		created := 0
		for r := range results {
			if r.Code == 201 {
				created++
			}
			if r.Code != 201 && r.Code != 200 {
				t.Fatalf("concurrentcreate%d%s", r.Code, r.Body.String())
			}
			v := item(r, r.Code)
			if cid != "" && cid != v["id"] {
				t.Fatal("concurrentcasecreatedduplicates")
			}
			cid = v["id"].(string)
		}
		if created != 1 {
			t.Fatal("acceptance notonefresh")
		}
		object(call("GET", prefix+"cases/"+cid, nil, f), 404)
		object(call("POST", prefix+"cases/"+cid+"/packets", contextBody(cid, nil), a), 409)
		complete(cid)
		p := packet(cid, "")
		packetAction(cid, p["id"].(string), "submit", nil, a, 201)
		packetAction(cid, p["id"].(string), "approve", nil, a, 403)
		packetAction(cid, p["id"].(string), "approve", nil, b, 201)
		exported := object(call("GET", prefix+"packets/"+p["id"].(string)+"/export", nil, a), 200)
		if exported["delivery"].(map[string]any)["external_delivery_verified"] != false {
			t.Fatal("exportfakedremoteack")
		}
		if e := db.Exec("UPDATE revenue.claim_packets SET content='{}',version=version+1 WHERE id=?", p["id"]).Error; e == nil {
			t.Fatal("runtimechangedreviewedpacket")
		}
		if e := db.Exec("DELETE FROM revenue.claim_history WHERE facility_id=?", facility).Error; e == nil {
			t.Fatal("runtime deletedclaimhistory")
		}
	})
	t.Run("unknown cannotreset correction resubmit preserves packet and settlement derivesactualreceipts", func(t *testing.T) {
		cid := newCase()
		complete(cid)
		p1 := packet(cid, "")
		approve(cid, p1)
		h1 := handoff(cid, p1)
		unknown := outcome(cid, h1, "unknown", "0")
		object(call("POST", prefix+"outcomes/"+unknown["id"].(string)+"/approve", body(map[string]any{"version": unknown["version"]}), a), 403)
		approveOutcome(unknown)
		object(call("POST", prefix+"cases/"+cid+"/corrections", contextBody(cid, nil), a), 409)
		rejected := outcome(cid, h1, "rejected", "0")
		approveOutcome(rejected)
		item(call("POST", prefix+"cases/"+cid+"/corrections", contextBody(cid, nil), a), 201)
		p2 := packet(cid, "Synthetic response correction retains previous claim packet")
		if p2["previous_packet_id"] != p1["id"] {
			t.Fatal("correctionlostpacketancestor")
		}
		approve(cid, p2)
		h2 := handoff(cid, p2)
		if h2["attempt"] != float64(2) {
			t.Fatal("resubmitnotnewattempt")
		}
		accepted := outcome(cid, h2, "accepted", "80")
		approveOutcome(accepted)
		d := detail(cid)
		c := d["item"].(map[string]any)
		if c["status"] != "accepted" || c["accepted_variance"] != "20.0000" {
			t.Fatal("acceptedresponsepretendedpaid")
		}
		object(call("POST", prefix+"cases/"+cid+"/reconcile", contextBody(cid, nil), a), 409)
		invoiceID := c["invoice_id"].(string)
		ownerMu.Lock()
		settlements[invoiceID] = revenueapi.ClaimSettlementReference{Amount: "80.0000", ReceiptIDs: []string{id()}, Snapshot: clRaw(map[string]any{"actual_payer_receipt": true})}
		ownerMu.Unlock()
		reconcileBody := contextBody(cid, nil)
		paid := item(call("POST", prefix+"cases/"+cid+"/reconcile", reconcileBody, a), 201)
		if paid["status"] != "paid" {
			t.Fatal("actualpayerreceipt notreconciled")
		}
		view := detail(cid)["item"].(map[string]any)
		if view["settlement_status"] != "reconciled" || view["payer_ar_remaining"] != "20.0000" {
			t.Fatal("acceptedpartial hidremaininginvoiceAR")
		}
		item(call("POST", prefix+"cases/"+cid+"/reconcile", reconcileBody, a), 200)
		ownerMu.Lock()
		s := settlements[invoiceID]
		s.Amount = "40.0000"
		settlements[invoiceID] = s
		ownerMu.Unlock()
		view = detail(cid)["item"].(map[string]any)
		if view["status"] != "accepted" || view["stored_status"] != "paid" || view["settlement_status"] != "reconciliation_required" {
			t.Fatal("refundleftstale paidclaim")
		}
		object(call("POST", prefix+"cases/"+cid+"/reconcile", reconcileBody, a), 409)
		item(call("POST", prefix+"cases/"+cid+"/corrections", contextBody(cid, nil), a), 201)
		p3 := packet(cid, "Synthetic refunded settlement correction with fresh review required")
		if p3["revision"] != float64(3) {
			t.Fatal("paidcorrectiondidnotversionpacket")
		}
		if detail(cid)["item"].(map[string]any)["status"] != "draft" {
			t.Fatal("correctedpacketincorrectstatus")
		}
	})
	t.Run("paymentbalancechanges do notstale packet clinicalcredit changes do", func(t *testing.T) {
		cid := newCase()
		complete(cid)
		p := packet(cid, "")
		invoiceID := detail(cid)["item"].(map[string]any)["invoice_id"].(string)
		ownerMu.Lock()
		inv := invoices[invoiceID]
		inv.Version++
		invoices[invoiceID] = inv
		ownerMu.Unlock()
		approve(cid, p)
		item(call("POST", prefix+"cases/"+cid+"/corrections", contextBody(cid, nil), a), 201)
		p2 := packet(cid, "Synthetic source change test before approval")
		packetAction(cid, p2["id"].(string), "submit", nil, a, 201)
		ownerMu.Lock()
		inv = invoices[invoiceID]
		inv.ContentHash = clHash("Synthetic approved credit")
		inv.PayerAmount = "90.0000"
		inv.Snapshot = clRaw(map[string]any{"invoice_id": invoiceID, "payer_amount": "90.0000", "approved_credit": "SYN"})
		invoices[invoiceID] = inv
		ownerMu.Unlock()
		packetAction(cid, p2["id"].(string), "approve", nil, b, 409)
	})
	t.Run("rollback source history audit outbox and requestreceipt", func(t *testing.T) {
		for _, failure := range []string{"audit", "outbox", "request"} {
			cid := newCase()
			d := object(call("GET", prefix+"cases/"+cid+"/context", nil, a), 200)
			doc := d["clinical"].(map[string]any)["final_documents"].([]any)[0].(map[string]any)
			input := contextBody(cid, map[string]any{"kind": "diagnosis", "code": "SYN_ROLLBACK_DX", "position": "primary", "source_ref": doc["id"]})
			before := state()
			callback := "claims_failure_" + failure
			switch failure {
			case "audit", "request":
				must(db.Callback().Create().Before("gorm:create").Register(callback, func(tx *gorm.DB) {
					match := tx.Statement.Table == "revenue.claim_requests" || tx.Statement.Schema != nil && tx.Statement.Schema.Table == "revenue.claim_requests"
					if failure == "audit" {
						v, ok := tx.Statement.Dest.(*audit.Event)
						match = ok && strings.HasPrefix(v.Action, "revenue.claims.")
					}
					if match {
						tx.AddError(errors.New("synthetic claims persistence failure"))
					}
				}))
			case "outbox":
				must(db.Callback().Raw().Before("gorm:raw").Register(callback, func(tx *gorm.DB) {
					if strings.Contains(tx.Statement.SQL.String(), "INSERT INTO platform.outbox_events") {
						tx.AddError(errors.New("synthetic claims outbox failure"))
					}
				}))
			}
			w := call("POST", prefix+"cases/"+cid+"/codings", input, a)
			if failure == "outbox" {
				must(db.Callback().Raw().Remove(callback))
			} else {
				must(db.Callback().Create().Remove(callback))
			}
			object(w, 503)
			if !reflect.DeepEqual(before, state()) {
				t.Fatalf("%s failureleftpartialclaims/MPI/audit/outboxeffects", failure)
			}
		}
	})
	t.Run("historical invoice alias and current clinical identity resolve through actual MPI", func(t *testing.T) {
		alias := patient
		alias.ID = id()
		alias.MRN = "SYN_CLAIM_ALIAS_" + alias.ID
		alias.Name = "Synthetic Claims Historical Alias"
		must(db.Create(&alias).Error)
		must(db.Exec("UPDATE mpi.patients SET status='merged',merged_into=?,version=version+1,updated_by=?,updated_at=? WHERE facility_id=? AND id=?", patientID, maker, svc.now(), facility, alias.ID).Error)
		invoiceID := newInvoice()
		ownerMu.Lock()
		inv := invoices[invoiceID]
		inv.OriginalPatientID = alias.ID
		invoices[invoiceID] = inv
		ownerMu.Unlock()
		c := item(call("POST", prefix+"cases", body(map[string]any{"invoice_id": invoiceID, "profile_id": profile["id"]}), a), 201)
		if c["original_patient_id"] != alias.ID || c["canonical_patient_id"] != patientID {
			t.Fatal("claimrewrotehistoricalinvoiceidentity")
		}
		complete(c["id"].(string))
		packet(c["id"].(string), "")
	})
	t.Run("profile revisions editable but source snapshots and separate editor review remain", func(t *testing.T) {
		cid := newCase()
		complete(cid)
		original := packet(cid, "")
		approve(cid, original)
		next := item(call("POST", prefix+"profiles/"+profile["id"].(string)+"/revise", map[string]any{"idempotency_key": id(), "version": profile["version"]}, a), 201)
		edit := map[string]any{}
		for k, v := range profileInput {
			edit[k] = v
		}
		edit["idempotency_key"] = id()
		edit["version"] = next["version"]
		edit["schema_version"] = "SYN_SCHEMA_2"
		edit["grouper_version"] = "SYN_GROUPER_2"
		next = item(call("PATCH", prefix+"profiles/"+next["id"].(string), edit, b), 201)
		next = item(call("POST", prefix+"profiles/"+next["id"].(string)+"/submit", map[string]any{"idempotency_key": id(), "version": next["version"]}, a), 201)
		object(call("POST", prefix+"profiles/"+next["id"].(string)+"/approve", map[string]any{"idempotency_key": id(), "version": next["version"]}, b), 403)
		next = item(call("POST", prefix+"profiles/"+next["id"].(string)+"/approve", map[string]any{"idempotency_key": id(), "version": next["version"]}, thirdSession), 201)
		if next["schema_version"] != "SYN_SCHEMA_2" {
			t.Fatal("revisedprofilecontentnotchanged")
		}
		old := detail(cid)["item"].(map[string]any)["profile_snapshot"].(map[string]any)
		if old["schema_version"] != "SYN_SCHEMA_1" || old["status"] != "active" {
			t.Fatal("existingcaseprofileoverwrittenbynewrevision")
		}
		handoff(cid, original)
	})
	for _, marker := range []string{patient.Name, evidence, "SYN_PRIVATE_CLAIM_DOCUMENT_NOTE"} {
		for _, v := range []struct{ table, field string }{{"audit.events", "details"}, {"platform.outbox_events", "payload"}} {
			var n int64
			must(db.Table(v.table).Where("facility_id=? AND "+v.field+"::text LIKE ?", facility, "%"+marker+"%").Count(&n).Error)
			if n != 0 {
				t.Fatal("privateclaimdataingenericeventmetadata")
			}
		}
	}
	must(db.Exec("UPDATE iam.users SET active=false WHERE id=?", maker).Error)
	object(call("GET", prefix+"cases", nil, a), 401)
	_ = ctx
}
