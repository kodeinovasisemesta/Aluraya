package revenue

import (
	"aluraya/backend/internal/modules/finance"
	financeapi "aluraya/backend/internal/modules/finance/api"
	"aluraya/backend/internal/modules/frontdesk"
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/modules/mpi"
	peopleapi "aluraya/backend/internal/modules/people/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"aluraya/backend/internal/platform/audit"
	amount "aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/platform/outbox"
	"aluraya/backend/internal/platform/printing"
	"aluraya/backend/internal/testutil"
	"context"
	"encoding/json"
	"errors"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestBillingMoneyAndCumulativeReturnValuation(t *testing.T) {
	for _, v := range []string{"0.1", "1e2", "NaN", "Infinity", "-1", "99999999999999999"} {
		if _, e := bMoney(v, true); e == nil {
			t.Fatalf("unsafe money accepted %s", v)
		}
	}
	for _, v := range []struct{ cash, qty, total, want string }{{"1", "1", "3", "0.0000"}, {"1", "2", "3", "1.0000"}, {"2", "1", "3", "1.0000"}, {"9007199254740993", "1", "1", "9007199254740993.0000"}} {
		got, e := bProportion(amount.MustParse(v.cash), amount.MustParse(v.qty), amount.MustParse(v.total))
		if e != nil || got.String() != v.want {
			t.Fatalf("exact proportion %+v: %s %v", v, got.String(), e)
		}
	}
}

type billingGatewayFixture struct {
	db      *gorm.DB
	calls   atomic.Int64
	refunds atomic.Int64
	lookup  atomic.Int64
	timeout atomic.Bool
}

func (g *billingGatewayFixture) Create(ctx context.Context, in BillingGatewayRequest) (BillingGatewayResult, error) {
	g.calls.Add(1)
	var status string
	if e := g.db.Table("revenue.billing_payments").Select("status").Where("id=?", in.PaymentID).Scan(&status).Error; e != nil || status != "dispatching" {
		return BillingGatewayResult{}, errors.New("dispatch claim was not durably committed before external call")
	}
	if g.timeout.Load() {
		return BillingGatewayResult{}, errors.New("synthetic timeout after remote acceptance")
	}
	return BillingGatewayResult{Status: "pending", ExternalID: "SYN_GATEWAY_" + in.PaymentID, EvidenceRef: "SYN_SIGNED_PROVIDER_RESPONSE", OccurredAt: time.Now().UTC()}, nil
}
func (g *billingGatewayFixture) Refund(ctx context.Context, in BillingGatewayRequest, external string) (BillingGatewayResult, error) {
	g.refunds.Add(1)
	if g.timeout.Load() {
		return BillingGatewayResult{}, errors.New("synthetic remote refund timeout")
	}
	return BillingGatewayResult{Status: "pending", ExternalID: "SYN_REFUND_" + in.RefundID, EvidenceRef: "SYN_SIGNED_PROVIDER_RESPONSE", OccurredAt: time.Now().UTC()}, nil
}
func (g *billingGatewayFixture) Lookup(ctx context.Context, in BillingGatewayRequest, external string) (BillingGatewayResult, error) {
	g.lookup.Add(1)
	if in.Operation == "refund" {
		external = "SYN_REFUND_" + in.RefundID
	} else {
		external = "SYN_GATEWAY_" + in.PaymentID
	}
	return BillingGatewayResult{Status: "confirmed", ExternalID: external, EvidenceRef: "SYN_SIGNED_PROVIDER_LOOKUP", OccurredAt: time.Now().UTC()}, nil
}

func TestBillingPostgresIntegration(t *testing.T) {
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
		t.Fatal("connect test database")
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
	id := func() string { v, e := audit.NewID(); must(e); return v }
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	facility, unit, maker, checker, foreign, staff, patientID, encounterID := id(), id(), id(), id(), id(), id(), id(), id()
	for _, a := range []string{maker, checker} {
		must(db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active)VALUES(?,?,'Synthetic Billing Staff','unusable-synthetic-hash','admin',?,?,true)`, a, a+"@example.test", facility, unit).Error)
	}
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by)VALUES(?,?,'facility','SYN_BILL_FAC','Synthetic Billing Facility',?)`, facility, facility, maker).Error)
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by)VALUES(?,?,'unit',?,'SYN_BILL_UNIT','Synthetic Billing Unit',?)`, unit, facility, facility, maker).Error)
	must(db.Exec(`INSERT INTO people.staff(id,facility_id,employee_code,name,profession,user_id,created_by,updated_by)VALUES(?,?,'SYN_BILL_DOC','Synthetic Billing Doctor','doctor',?,?,?)`, staff, facility, maker, maker, maker).Error)
	patient := mpi.Patient{ID: patientID, FacilityID: facility, MRN: "SYN-" + id(), Name: "SYN_PRIVATE_BILLING_PATIENT", Sex: "unknown", IdentityStatus: "unverified", IdentityKind: "known", VerificationSource: "unknown", Status: "active", Version: 1, CreatedBy: maker, UpdatedBy: maker, CreatedAt: now, UpdatedAt: now}
	must(db.Create(&patient).Error)
	otherPatient := patient
	otherPatient.ID = id()
	otherPatient.MRN = "SYN-" + id()
	otherPatient.Name = "Synthetic Wrong Patient"
	must(db.Create(&otherPatient).Error)
	schedule := frontdesk.Schedule{ID: id(), FacilityID: facility, Code: "SYN_BILL_SESSION", Name: "Synthetic Billing Session", UnitID: unit, DoctorStaffID: staff, ActionCode: "SYN_BILL_VISIT", StartsAt: now, EndsAt: now.Add(time.Hour), Quota: 10, Status: "published", Version: 1, UnitSnapshot: bRaw(map[string]any{}), DoctorSnapshot: bRaw(map[string]any{}), PublishedAt: &now, CreatedBy: maker, UpdatedBy: maker, CreatedAt: now, UpdatedAt: now}
	must(db.Create(&schedule).Error)
	booking := frontdesk.Booking{ID: id(), FacilityID: facility, ScheduleID: schedule.ID, OriginalPatientID: patientID, CanonicalPatientID: patientID, UnitID: unit, DoctorStaffID: staff, ServiceDate: today(now), PatientSnapshot: bRaw(map[string]any{}), ScheduleSnapshot: bRaw(map[string]any{}), CoverageSnapshot: bRaw(map[string]any{}), Referral: frontdesk.Referral{Kind: "self"}, Priority: "normal", Status: "booked", Version: 1, CreatedBy: maker, UpdatedBy: maker, CreatedAt: now, UpdatedAt: now}
	must(db.Create(&booking).Error)
	encounter := frontdesk.Encounter{ID: encounterID, FacilityID: facility, BookingID: booking.ID, ScheduleID: schedule.ID, OriginalPatientID: patientID, CanonicalPatientID: patientID, UnitID: unit, DoctorStaffID: staff, ServiceDate: today(now), PatientSnapshot: bRaw(map[string]any{}), ScheduleSnapshot: bRaw(map[string]any{}), CoverageSnapshot: bRaw(map[string]any{}), Referral: frontdesk.Referral{Kind: "self"}, AdministrativeStatus: "registered", ClinicalStatus: "not_documented", FinancialStatus: "not_invoiced", Version: 1, RegisteredBy: maker, UpdatedBy: maker, RegisteredAt: now, UpdatedAt: now}
	must(db.Create(&encounter).Error)
	testutil.Chart{Patient: "SYN_PAT_AR", Payer: "SYN_PAYER_AR", Revenue: "SYN_UNBILLED", Cash: "SYN_CASH", Bank: "SYN_BANK", Deposit: "SYN_DEPOSIT", Discount: "SYN_DISCOUNT"}.Activate(t, db, facility, maker, checker)
	mapping := id()
	must(db.Exec(`INSERT INTO finance.mappings(id,facility_id,lineage_id,code,name,patient_ar_account,payer_ar_account,unbilled_revenue_account,effective_at,revision,version,status,created_by,last_edited_by,submitted_by,reviewed_by,reviewed_at,created_at,updated_at)VALUES(?,?,?,'SYN_BILL_AR','Synthetic Billing AR','SYN_PAT_AR','SYN_PAYER_AR','SYN_UNBILLED',?,1,3,'active',?,?,?,?,?,?,?)`, mapping, facility, mapping, now.Add(-time.Hour), maker, maker, maker, checker, now, now, now).Error)
	cashMapping := id()
	must(db.Exec(`INSERT INTO finance.cash_mappings(id,facility_id,lineage_id,code,name,cash_account,bank_account,deposit_liability_account,discount_account,effective_at,revision,version,status,created_by,last_edited_by,submitted_by,reviewed_by,reviewed_at,created_at,updated_at)VALUES(?,?,?,'SYN_BILL_CASH','Synthetic Cash Mapping','SYN_CASH','SYN_BANK','SYN_DEPOSIT','SYN_DISCOUNT',?,1,3,'active',?,?,?,?,?,?,?)`, cashMapping, facility, cashMapping, now.Add(-time.Hour), maker, maker, maker, checker, now, now, now).Error)
	mpiSvc, financeSvc := mpi.New(db), finance.New(db)
	revenueSvc := New(db, Ports{Environment: "test", MPIResolver: mpiSvc, MPIReferences: mpiSvc, MPIIdentitySnapshots: mpiSvc, Finance: financeSvc})
	var origins sync.Map
	var returnSources sync.Map
	var failFinance atomic.Bool
	var returnDecisions atomic.Int64
	gateway := &billingGatewayFixture{db: db}
	svc := NewBilling(db, revenueSvc, BillingPorts{MPIResolver: mpiSvc, MPIReferences: mpiSvc, MPIIdentitySnapshots: mpiSvc, MPIReferenceGroups: mpiSvc, Provider: "synthetic_gateway", Gateway: gateway, ResolveChargeSource: func(ctx context.Context, tx *gorm.DB, f, domain, key string) (json.RawMessage, error) {
		if requireChargeTx(tx) != nil || f != facility {
			return nil, errors.New("source requires same-facility caller transaction")
		}
		v, ok := origins.Load(key)
		if !ok {
			return nil, gorm.ErrRecordNotFound
		}
		return v.(json.RawMessage), nil
	}, ResolveEncounter: func(ctx context.Context, tx *gorm.DB, f, id string) (json.RawMessage, error) {
		if requireChargeTx(tx) != nil || f != facility || id != encounterID {
			return nil, gorm.ErrRecordNotFound
		}
		return bRaw(map[string]any{"id": encounterID, "encounter_kind": "outpatient", "original_patient_id": patientID, "version": 1}), nil
	}, LookupChargeFinance: financeSvc.LookupChargeFinance, RecordFinance: func(ctx context.Context, tx *gorm.DB, f, a string, in revenueapi.BillingFinanceInput, request string) (json.RawMessage, error) {
		if requireChargeTx(tx) != nil || f != facility {
			return nil, errors.New("Finance requires caller transaction")
		}
		v, e := financeSvc.RecordSettlement(ctx, tx, financeapi.SettlementInput{FacilityID: f, SourceKey: in.SourceKey, SourceID: in.SourceID, Kind: in.Kind, Method: in.Method, Party: in.Party, PatientID: in.PatientID, InvoiceID: in.InvoiceID, PaymentID: in.PaymentID, ARMappingID: in.ARMappingID, Amount: in.Amount, PatientAmount: in.PatientAmount, PayerAmount: in.PayerAmount, OccurredAt: in.OccurredAt, ActorID: a, RequestID: request, VerifiedProvider: in.VerifiedProvider, ProviderEventID: in.ProviderEventID, ReversePackageLineID: in.ReversePackageLineID})
		if e == nil && failFinance.Load() {
			return nil, errors.New("synthetic failure after actual Finance settlement")
		}
		return v, e
	}, LookupReturn: func(ctx context.Context, tx *gorm.DB, f, rid string) (json.RawMessage, error) {
		if requireChargeTx(tx) != nil || f != facility {
			return nil, errors.New("return owner transaction required")
		}
		v, ok := returnSources.Load(rid)
		if !ok {
			return nil, gorm.ErrRecordNotFound
		}
		return v.(json.RawMessage), nil
	}, RecordReturnDecision: func(ctx context.Context, tx *gorm.DB, f, rid, decision, actor, request string) (json.RawMessage, error) {
		if requireChargeTx(tx) != nil || f != facility {
			return nil, errors.New("return owner transaction required")
		}
		returnDecisions.Add(1)
		_, e := outbox.Enqueue(ctx, tx, outbox.Input{FacilityID: f, Kind: "synthetic.billing.return_review", SourceKey: decision, Payload: bRaw(map[string]any{"return_id": rid, "decision_id": decision})})
		return bRaw(map[string]any{"decision_id": decision}), e
	}})
	p := identityapi.Principal{ID: maker, FacilityID: facility, UnitID: unit, Role: "admin"}
	reviewer := p
	reviewer.ID = checker
	contextIn := BillingContext{PatientID: patientID, PatientVersion: 1, IdentityConfirmed: true}
	reason, evidence := "Synthetic financial verification; no real transaction", "SYN_PRIVATE_BILLING_EVIDENCE"
	action := func() BillingAction {
		return BillingAction{BillingContext: contextIn, IdempotencyKey: id(), Reason: reason, EvidenceRef: evidence}
	}
	run := func(pr identityapi.Principal, operation string, input any, key string, fn func(*gorm.DB) (any, error)) (map[string]any, bool, error) {
		var context BillingContext
		_ = json.Unmarshal(bRaw(input), &context)
		var guard func(*gorm.DB) error
		if context.PatientID != "" {
			guard = func(tx *gorm.DB) error { return svc.guardContext(ctx, tx, pr, context) }
		}
		raw, replay, e := svc.operation(ctx, pr, operation, key, input, guard, fn)
		var result map[string]any
		if e == nil {
			e = json.Unmarshal(raw, &result)
		}
		return result, replay, e
	}
	object := func(v map[string]any) map[string]any { return v["item"].(map[string]any) }
	view := func(i string) map[string]any {
		t.Helper()
		var v map[string]any
		must(db.Transaction(func(tx *gorm.DB) error {
			if e := svc.lock(ctx, tx, p); e != nil {
				return e
			}
			var e error
			v, e = svc.invoiceRead(ctx, tx, facility, i)
			return e
		}))
		return v
	}
	statusError := func(e error, want int) {
		t.Helper()
		var problem *billingProblem
		if !errors.As(e, &problem) || problem.Status != want {
			t.Fatalf("expected billing HTTP%d, got %v", want, e)
		}
	}
	newCharge := func(patientValue, payerValue, code, quantity string, existingPayer ...string) Charge {
		t.Helper()
		net, e := bSum(amount.MustParse(patientValue), amount.MustParse(payerValue))
		must(e)
		price := revenueapi.PriceSnapshot{Currency: "IDR", Scale: 4, Policy: "SYNTHETIC_TEST_ONLY", Quantity: amount.MustParse(quantity).String(), UnitPrice: net.String(), GrossAmount: net.String(), DiscountAmount: "0.0000", UnroundedNetAmount: net.String(), RoundingAdjustment: "0.0000", NetAmount: net.String(), UnroundedPayerAmount: amount.MustParse(payerValue).String(), PatientAmount: amount.MustParse(patientValue).String(), PayerAmount: amount.MustParse(payerValue).String(), ServiceKind: "examination", ServiceCode: code, EffectiveAt: now}
		domain, event, sourceStatus := "diagnostics.lab", "performed_examination", "released"
		if strings.HasPrefix(code, "SYN_DRUG") {
			price.ServiceKind = "drug"
			domain = "pharmacy.dispensing"
			event = "dispensed_drug"
			sourceStatus = "committed"
		}
		if amount.MustParse(payerValue).Sign() > 0 {
			payerID := id()
			g := Guarantor{ID: payerID, FacilityID: facility, Code: "SYN_" + payerID, Name: "Synthetic Payer", Kind: "insurance", Active: true, Version: 1, CreatedBy: maker, UpdatedBy: maker, CreatedAt: now, UpdatedAt: now}
			if len(existingPayer) > 0 {
				payerID = existingPayer[0]
			} else {
				must(db.Create(&g).Error)
			}
			price.GuarantorID = &payerID
		}
		q := Quote{ID: id(), FacilityID: facility, Snapshot: price, CreatedBy: maker, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
		must(db.Create(&q).Error)
		source := id()
		var result revenueapi.ChargeResult
		must(db.Transaction(func(tx *gorm.DB) error {
			var e error
			result, e = revenueSvc.Capture(ctx, tx, facility, revenueapi.CaptureInput{QuoteID: q.ID, PatientID: patientID, SourceDomain: domain, SourceKey: source, SourceRevision: 1, ComponentKey: "actual-component", EventKind: event}, maker, "test")
			return e
		}))
		var c Charge
		must(db.Where("id=?", result.ChargeID).Take(&c).Error)
		origins.Store(source, bRaw(billingChargeSource{ChargeID: c.ID, EncounterID: encounterID, OriginalPatientID: patientID, Status: sourceStatus, Version: 1, Code: code, Quantity: quantity, OccurredAt: now}))
		return c
	}
	newInvoice := func(charges ...Charge) string {
		t.Helper()
		ids := []string{}
		for _, c := range charges {
			ids = append(ids, c.ID)
		}
		in := BillingInvoiceInput{BillingAction: action(), EncounterID: encounterID, ChargeIDs: ids, DueDate: today(now)}
		v, _, e := run(p, "invoice.create", in, in.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createInvoice(ctx, tx, p, in, "test") })
		must(e)
		return object(v)["id"].(string)
	}
	issue := func(i string) {
		t.Helper()
		v := view(i)["item"].(BillingInvoice)
		in := action()
		in.Version = v.Version
		_, _, e := run(p, "invoice."+i+".issue", in, in.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.issueInvoice(ctx, tx, p, i, in, "test") })
		must(e)
	}
	createShift := func(pr identityapi.Principal) string {
		t.Helper()
		in := BillingShiftInput{IdempotencyKey: id(), OpeningCash: "1000", Reason: reason, EvidenceRef: evidence}
		v, _, e := run(pr, "shift.create", in, in.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createShift(ctx, tx, pr, in, "test") })
		must(e)
		return object(v)["id"].(string)
	}
	shiftID := createShift(p)
	pay := func(i string, value string) BillingPaymentInput {
		return BillingPaymentInput{BillingAction: action(), InvoiceID: &i, Kind: "invoice", Party: "patient", Method: "cash", Amount: value, ShiftID: &shiftID, ReceivedAt: time.Now().UTC()}
	}
	newPayment := func(in BillingPaymentInput) (map[string]any, error) {
		v, _, e := run(p, "payment.create", in, in.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createPayment(ctx, tx, p, in, "test") })
		return v, e
	}
	adjustment := func(i, kind, patientAmount, payerAmount string, ret *string) map[string]any {
		t.Helper()
		in := BillingAdjustmentInput{BillingAction: action(), InvoiceID: i, Kind: kind, PatientAmount: patientAmount, PayerAmount: payerAmount, PharmacyReturnID: ret}
		v, _, e := run(p, "adjustment.create", in, in.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createAdjustment(ctx, tx, p, in, "test") })
		must(e)
		return object(v)
	}
	approveAdjustment := func(v map[string]any) {
		t.Helper()
		in := action()
		in.Version = int64(v["version"].(float64))
		_, _, e := run(reviewer, "adjustment."+v["id"].(string)+".approve", in, in.IdempotencyKey, func(tx *gorm.DB) (any, error) {
			return svc.decideAdjustment(ctx, tx, reviewer, v["id"].(string), "approve", in, "test")
		})
		must(e)
	}
	state := func() map[string]int64 {
		out := map[string]int64{}
		for _, table := range []string{"revenue.billing_invoices", "revenue.billing_invoice_lines", "revenue.billing_charge_bindings", "revenue.billing_payments", "revenue.billing_receipts", "revenue.billing_allocations", "revenue.billing_adjustments", "revenue.billing_refunds", "revenue.billing_history", "revenue.billing_requests", "finance.settlement_intents", "mpi.reference_uses", "audit.events", "platform.outbox_events"} {
			var n int64
			must(db.Table(table).Where("facility_id=?", facility).Count(&n).Error)
			out[table] = n
		}
		return out
	}

	t.Run("source identity invoice binding issued immutable and exact payment retry", func(t *testing.T) {
		c := newCharge("100", "0", "SYN_BILL_A", "1")
		in := BillingInvoiceInput{BillingAction: action(), EncounterID: encounterID, ChargeIDs: []string{c.ID}, DueDate: today(now)}
		wrong := in
		wrong.PatientID = otherPatient.ID
		before := state()
		_, _, e := run(p, "invoice.create", wrong, wrong.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createInvoice(ctx, tx, p, wrong, "test") })
		statusError(e, 409)
		if !reflect.DeepEqual(before, state()) {
			t.Fatal("wrong-patient invoice left effects")
		}
		visitRefs := []revenueapi.VisitChargeRef{{SourceDomain: c.SourceDomain, SourceKey: c.SourceKey, ChargeID: c.ID}}
		unbilled, intents, err := svc.VisitBilling(ctx, db, facility, encounterID, visitRefs)
		must(err)
		if unbilled.ChargeCount != 1 || unbilled.UnbilledCount != 1 || len(intents) != 1 || intents[0] != c.FinanceIntentID {
			t.Fatal("unbilled charge missing from patient journey")
		}
		i := newInvoice(c)
		drafts, err := receivableAging(db, facility, today(now))
		must(err)
		if drafts.Total.Invoices != 0 || drafts.Total.TotalDue != "0" {
			t.Fatal("draft counted as a receivable")
		}
		_, _, e = run(p, "invoice.create", in, in.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createInvoice(ctx, tx, p, in, "test") })
		statusError(e, 409)
		if e = db.Transaction(func(tx *gorm.DB) error {
			_, _, e := revenueSvc.reverseCharge(ctx, tx, facility, c.ID, id(), reason, maker, "test")
			return e
		}); e == nil {
			t.Fatal("bound charge reversed outside invoice correction")
		}
		issue(i)
		input := pay(i, "30")
		var wg sync.WaitGroup
		var fresh atomic.Int64
		var failure atomic.Int64
		for range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, replay, e := run(p, "payment.create", input, input.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createPayment(ctx, tx, p, input, "test") })
				if e != nil {
					failure.Add(1)
				}
				if !replay && e == nil {
					fresh.Add(1)
				}
			}()
		}
		wg.Wait()
		if fresh.Load() != 1 || failure.Load() != 0 {
			t.Fatal("payment retry did not create exactly one money receipt")
		}
		balance := view(i)["balance"].(BillingBalance)
		if balance.PatientPaid.String() != "30.0000" || balance.PatientDue.String() != "70.0000" {
			t.Fatal("partial payment/AR mismatch")
		}
		before = state()
		visit, intents, err := svc.VisitBilling(ctx, db, facility, encounterID, visitRefs)
		must(err)
		if visit.ChargeCount != 1 || visit.UnbilledCount != 0 || len(visit.Invoices) != 1 || visit.Invoices[0].PaymentStatus != "partial" ||
			visit.Invoices[0].PatientDue != "70.0000" || len(visit.Invoices[0].Receipts) != 1 || visit.Invoices[0].Receipts[0].Amount != "30.0000" {
			t.Fatalf("unexpected visit after retries: %+v", visit)
		}
		journeyFinance, err := financeSvc.VisitFinance(ctx, db, facility, intents, []string{i})
		must(err)
		if len(journeyFinance.Sources) != 2 || journeyFinance.CashTotal != 1 || journeyFinance.CashLinked != 0 {
			t.Fatalf("unexpected visit cash or journal projection: %+v", journeyFinance)
		}
		for _, source := range journeyFinance.Sources {
			if source.Status != "none" || source.EntryID != "" {
				t.Fatal("payment is not a ledger posting")
			}
		}
		foreignFinance, err := financeSvc.VisitFinance(ctx, db, foreign, intents, []string{i})
		must(err)
		if len(foreignFinance.Sources) != 0 || !reflect.DeepEqual(before, state()) {
			t.Fatal("journey leaked foreign data or wrote a transaction")
		}
		for _, example := range []struct{ days, bucket int }{{-1, 0}, {0, 0}, {1, 1}, {30, 1}, {31, 2}, {60, 2}, {61, 3}, {90, 3}, {91, 4}} {
			report, err := receivableAging(db, facility, today(now.AddDate(0, 0, example.days)))
			must(err)
			if len(report.Buckets) != 5 || report.Total.Invoices != 1 || report.Total.TotalDue != "70.0000" ||
				report.Buckets[example.bucket].PatientDue != "70.0000" || report.Buckets[example.bucket].Invoices != 1 {
				t.Fatalf("unexpected age for %+v: %+v", example, report)
			}
		}
		outside, err := receivableAging(db, foreign, today(now))
		must(err)
		if outside.Total.Invoices != 0 || outside.Total.TotalDue != "0" {
			t.Fatal("aging disclosed another facility's receivables")
		}
		overspend := pay(i, "80")
		_, e = newPayment(overspend)
		statusError(e, 409)
		mutated := input
		mutated.Amount = "31"
		_, _, e = run(p, "payment.create", mutated, mutated.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createPayment(ctx, tx, p, mutated, "test") })
		statusError(e, 409)
		if e = db.Exec("UPDATE revenue.billing_invoice_lines SET net_amount=0 WHERE invoice_id=?", i).Error; e == nil {
			t.Fatal("runtime changed invoice line")
		}
		if e = db.Exec("DELETE FROM revenue.billing_receipts WHERE facility_id=?", facility).Error; e == nil {
			t.Fatal("runtime deleted money receipt")
		}
		var count int64
		must(db.Table("revenue.billing_receipts").Where("facility_id=?", foreign).Count(&count).Error)
		if count != 0 {
			t.Fatal("foreign scope fixture leaked")
		}
	})

	t.Run("manual noncash and split payments from master methods (C1)", func(t *testing.T) {
		methods, e := svc.paymentMethods(ctx, db, facility)
		must(e)
		if len(methods) < 5 || methods[0].Code != "TUNAI" || methods[0].Settlement != "cash" {
			t.Fatalf("default payment methods %+v", methods)
		}
		c := newCharge("300", "0", "SYN_BILL_C1", "1")
		i := newInvoice(c)
		issue(i)
		debit := pay(i, "50")
		debit.Method, debit.Channel = "digital", "DEBIT"
		before := state()
		_, e = newPayment(debit)
		statusError(e, 422) // reference required
		unknown := pay(i, "50")
		unknown.Method, unknown.Channel, unknown.ExternalReference = "digital", "NOPE", "REF-1"
		_, e = newPayment(unknown)
		statusError(e, 422)
		cashChannel := pay(i, "50")
		cashChannel.Channel = "DEBIT"
		_, e = newPayment(cashChannel)
		statusError(e, 422)
		if !reflect.DeepEqual(before, state()) {
			t.Fatal("rejected noncash payment left effects")
		}
		debit.ExternalReference = "EDC-778812"
		v, e := newPayment(debit)
		must(e)
		if item := v["item"].(map[string]any); item["status"] != "confirmed" || item["channel"] != "DEBIT" || item["method"] != "digital" || item["provider"] != "" {
			t.Fatalf("manual debit %+v", v)
		}
		split := BillingSplitPaymentInput{BillingAction: action(), InvoiceID: i, ShiftID: &shiftID, ReceivedAt: time.Now().UTC(), Tenders: []BillingTender{{Channel: "TUNAI", Amount: "100"}, {Channel: "QRIS", Amount: "200", ExternalReference: "QR-1"}}}
		runSplit := func(in BillingSplitPaymentInput) (map[string]any, error) {
			out, _, e := run(p, "payment.split", in, in.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createSplitPayment(ctx, tx, p, in, "test") })
			return out, e
		}
		before = state()
		_, e = runSplit(split) // 100 + 200 exceeds the 250 still due: all-or-nothing
		statusError(e, 409)
		if !reflect.DeepEqual(before, state()) {
			t.Fatal("rejected split left a partial payment")
		}
		dup := split
		dup.BillingAction = action()
		dup.Tenders = []BillingTender{{Channel: "TUNAI", Amount: "10"}, {Channel: "TUNAI", Amount: "10"}}
		_, e = runSplit(dup)
		statusError(e, 422)
		split.BillingAction = action()
		split.Tenders[1].Amount = "150"
		out, e := runSplit(split)
		must(e)
		if n := len(out["payments"].([]any)); n != 2 {
			t.Fatalf("split payments %d", n)
		}
		if view(i)["item"].(BillingInvoice).Status != "issued" {
			t.Fatal("invoice changed status")
		}
		var due struct{ Paid string }
		must(db.Raw("SELECT sum(amount)::text AS paid FROM revenue.billing_allocations WHERE invoice_id=? AND kind='payment'", i).Scan(&due).Error)
		if due.Paid != "300.0000" {
			t.Fatalf("allocated %s", due.Paid)
		}
		var sh BillingShift
		must(db.Where("id=?", shiftID).Take(&sh).Error)
		totals, e := svc.shiftTotals(ctx, db, sh)
		must(e)
		if nc := totals["noncash_receipts"].(amount.Decimal); nc.String() == "0" || nc.String() == "0.0000" {
			t.Fatalf("shift noncash %v", totals)
		}
		// C5: invoices carry their service; the shift recap splits by it.
		var unservice int64
		must(db.Model(&BillingInvoice{}).Where("facility_id=? AND service_kind<>'outpatient'", facility).Count(&unservice).Error)
		if unservice != 0 {
			t.Fatalf("%d invoices without outpatient service kind", unservice)
		}
		raw, _ := json.Marshal(totals["by_service"])
		var rows []struct{ Service, Cash, Noncash string }
		must(json.Unmarshal(raw, &rows))
		found := false
		for _, r := range rows {
			if r.Service == "outpatient" && r.Cash != "0.0000" && r.Noncash != "0.0000" {
				found = true
			}
		}
		if !found {
			t.Fatalf("by service recap %s", raw)
		}
	})
	t.Run("ready to bill lists completed visits without an invoice (C2)", func(t *testing.T) {
		unbilled := id()
		snap := json.RawMessage(`{"canonical":{"name":"SYN READY","mrn":"RM-READY"}}`)
		svc.ports.CompletedVisits = func(_ context.Context, _ *gorm.DB, fac string, since time.Time, limit int) ([]frontdeskapi.CompletedVisit, error) {
			if fac != facility || time.Since(since) < 29*24*time.Hour || limit < 50 {
				t.Fatalf("completed visits query %s %v %d", fac, since, limit)
			}
			return []frontdeskapi.CompletedVisit{
				{EncounterID: encounterID, OriginalPatientID: patient.ID, CompletedAt: time.Now()},
				{EncounterID: unbilled, EncounterKind: "emergency", OriginalPatientID: patient.ID, PatientSnapshot: snap, ServiceDate: "2026-12-20", CompletedAt: time.Now()},
			}, nil
		}
		defer func() { svc.ports.CompletedVisits = nil }()
		items, e := svc.readyToBill(ctx, facility)
		must(e)
		if len(items) != 1 || items[0]["encounter_id"] != unbilled || items[0]["patient_name"] != "SYN READY" || items[0]["mrn"] != "RM-READY" || items[0]["encounter_kind"] != "emergency" {
			t.Fatalf("ready to bill %+v", items)
		}
	})
	t.Run("prints number issued invoices and receipts only (B3)", func(t *testing.T) {
		post := func(kind, id string) (int, printing.Receipt) {
			t.Helper()
			r, e := svc.recordPrint(ctx, p, kind, id, "print-test")
			var problem *billingProblem
			switch {
			case e == nil:
				return 201, r
			case errors.As(e, &problem):
				return problem.Status, r
			case errors.Is(e, gorm.ErrRecordNotFound):
				return 404, r
			}
			t.Fatal(e)
			return 0, r
		}
		var invoice BillingInvoice
		must(db.Where("facility_id=? AND status='issued'", facility).Order("created_at").Take(&invoice).Error)
		var receipt BillingReceipt
		must(db.Where("facility_id=?", facility).Order("created_at").Take(&receipt).Error)
		if code, r := post("invoice", invoice.ID); code != 201 || r.Sequence != 1 || r.Reprint {
			t.Fatalf("invoice print %d %+v", code, r)
		}
		if code, r := post("invoice", invoice.ID); code != 201 || r.Sequence != 2 || !r.Reprint {
			t.Fatalf("invoice reprint %d %+v", code, r)
		}
		if code, r := post("receipt", receipt.ID); code != 201 || r.Sequence != 1 {
			t.Fatalf("receipt print %d %+v", code, r)
		}
		var draft BillingInvoice
		if db.Where("facility_id=? AND status<>'issued'", facility).Take(&draft).Error == nil {
			if code, _ := post("invoice", draft.ID); code != 409 {
				t.Fatalf("non-issued invoice printed: %d", code)
			}
		}
		if code, _ := post("receipt", id()); code != 404 {
			t.Fatalf("unknown receipt: %d", code)
		}
		if code, _ := post("invoice", "not-a-uuid"); code != 422 {
			t.Fatalf("invalid id: %d", code)
		}
	})

	t.Run("actual Finance and late persistence failures roll back all financial effects", func(t *testing.T) {
		i := newInvoice(newCharge("100", "0", "SYN_BILL_ROLLBACK", "1"))
		issue(i)
		in := pay(i, "25")
		before := state()
		failFinance.Store(true)
		_, e := newPayment(in)
		failFinance.Store(false)
		if e == nil {
			t.Fatal("injected Finance failure ignored")
		}
		if !reflect.DeepEqual(before, state()) {
			t.Fatal("failed Finance recording left billing/MPI/audit/outbox effects")
		}
		if view(i)["balance"].(BillingBalance).PatientPaid.Sign() != 0 {
			t.Fatal("failed payment changed AR")
		}
		callback := "synthetic_billing_late_failure"
		must(db.Callback().Create().Before("gorm:create").Register(callback, func(tx *gorm.DB) {
			if v, ok := tx.Statement.Dest.(*BillingReceipt); ok && v.FacilityID == facility {
				tx.AddError(errors.New("synthetic receipt failure after actual Finance"))
			}
		}))
		before = state()
		_, e = newPayment(in)
		must(db.Callback().Create().Remove(callback))
		if e == nil || !reflect.DeepEqual(before, state()) {
			t.Fatal("late receipt failure did not roll back Finance and money")
		}
	})

	t.Run("deposit credit direct applied-deposit refund budgets and maker checker", func(t *testing.T) {
		depositInput := BillingPaymentInput{BillingAction: action(), Kind: "deposit", Party: "patient", Method: "cash", Amount: "100", ShiftID: &shiftID, ReceivedAt: time.Now().UTC()}
		deposit, e := newPayment(depositInput)
		must(e)
		sourceID := object(deposit)["id"].(string)
		i := newInvoice(newCharge("80", "0", "SYN_BILL_DEPOSIT", "1"))
		issue(i)
		app := BillingDepositInput{BillingAction: action(), InvoiceID: i, DepositPaymentID: sourceID, Amount: "80"}
		_, _, e = run(p, "deposit.apply", app, app.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.applyDeposit(ctx, tx, p, app, "test") })
		must(e)
		approveAdjustment(adjustment(i, "credit", "80", "0", nil))
		request := BillingRefundInput{BillingAction: action(), PaymentID: sourceID, InvoiceID: &i, Amount: "80", Method: "cash"}
		refund, _, e := run(p, "refund.create", request, request.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createRefund(ctx, tx, p, request, "test") })
		must(e)
		r := object(refund)
		approve := action()
		approve.Version = int64(r["version"].(float64))
		_, _, e = run(p, "refund.self.approve", approve, approve.IdempotencyKey, func(tx *gorm.DB) (any, error) {
			return svc.decideRefund(ctx, tx, p, r["id"].(string), "approve", approve, "test")
		})
		statusError(e, 403)
		approved, _, e := run(reviewer, "refund.approve", approve, approve.IdempotencyKey, func(tx *gorm.DB) (any, error) {
			return svc.decideRefund(ctx, tx, reviewer, r["id"].(string), "approve", approve, "test")
		})
		must(e)
		r = object(approved)
		execute := BillingRefundExecuteInput{BillingAction: action(), ShiftID: &shiftID, RefundedAt: time.Now().UTC(), RecipientRef: "Synthetic recipient evidence"}
		execute.Version = int64(r["version"].(float64))
		_, _, e = run(p, "refund.execute", execute, execute.IdempotencyKey, func(tx *gorm.DB) (any, error) {
			return svc.executeRefund(ctx, tx, p, r["id"].(string), execute, "test")
		})
		must(e)
		balance := view(i)["balance"].(BillingBalance)
		if !balance.PatientDue.IsZero() || !balance.PatientPaid.IsZero() || balance.PatientCredit.String() != "80.0000" {
			t.Fatal("credited applied deposit refund changed AR incorrectly")
		}
		visit, _, err := svc.VisitBilling(ctx, db, facility, encounterID, nil)
		must(err)
		found := false
		for _, inv := range visit.Invoices {
			if inv.ID == i {
				found = true
				if inv.PatientDue != "0.0000" || inv.PaymentStatus != "settled" || len(inv.Receipts) != 0 {
					t.Fatal("deposit/credit/refund counted as new cash or changed the visit balance")
				}
			}
		}
		if !found || len(visit.Invoices) < 2 {
			t.Fatal("visit must include all invoices")
		}
		var available amount.Decimal
		must(db.Transaction(func(tx *gorm.DB) error {
			d, e := svc.payment(ctx, tx, facility, sourceID)
			if e != nil {
				return e
			}
			b, e := svc.depositBalance(ctx, tx, d)
			if e == nil {
				available = b["available_amount"].(amount.Decimal)
			}
			return e
		}))
		if available.String() != "20.0000" {
			t.Fatal("invoice refund reopened already applied deposit")
		}
		remaining := request
		remaining.BillingAction = action()
		remaining.InvoiceID = nil
		remaining.Amount = "21"
		_, _, e = run(p, "refund.create", remaining, remaining.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createRefund(ctx, tx, p, remaining, "test") })
		statusError(e, 409)
	})

	t.Run("durable digital dispatch unknown signed callback inactive initiator and replay", func(t *testing.T) {
		i := newInvoice(newCharge("100", "0", "SYN_BILL_DIGITAL", "1"))
		issue(i)
		in := pay(i, "100")
		in.Method = "digital"
		in.ShiftID = nil
		created, e := newPayment(in)
		must(e)
		paymentID := object(created)["id"].(string)
		beforeCalls := gateway.calls.Load()
		gateway.timeout.Store(true)
		dispatch := action()
		dispatch.Version = 1
		raw, replay, e := svc.dispatch(ctx, p, paymentID, "payment", "dispatch", dispatch, "test")
		must(e)
		if replay {
			t.Fatal("first dispatch marked replay")
		}
		var dispatched map[string]any
		must(json.Unmarshal(raw, &dispatched))
		if object(dispatched)["status"] != "unknown" || gateway.calls.Load() != beforeCalls+1 {
			t.Fatal("timeout did not preserve unknown outcome/reservation")
		}
		cancel := action()
		cancel.Version = int64(object(dispatched)["version"].(float64))
		_, _, e = run(p, "payment.cancel", cancel, cancel.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.cancelPayment(ctx, tx, p, paymentID, cancel, "test") })
		statusError(e, 409)
		extra := pay(i, "1")
		_, e = newPayment(extra)
		statusError(e, 409)
		event := BillingProviderEvent{Kind: "payment", FacilityID: facility, EventID: "SYN_EVT_" + id(), PaymentID: paymentID, ExternalID: "SYN_GATEWAY_" + paymentID, Status: "confirmed", Amount: "100", Currency: "IDR", EvidenceRef: "SYN_SIGNED_CALLBACK_PROOF", OccurredAt: time.Now().UTC()}
		futureFailure := event
		futureFailure.EventID = "SYN_FUTURE_FAIL_" + id()
		futureFailure.Status = "failed"
		futureFailure.OccurredAt = time.Now().UTC().Add(24 * time.Hour)
		_, _, e = svc.providerEvent(ctx, "synthetic_gateway", futureFailure, "test")
		statusError(e, 409)
		before := state()
		failFinance.Store(true)
		_, _, e = svc.providerEvent(ctx, "synthetic_gateway", event, "test")
		failFinance.Store(false)
		if e == nil || !reflect.DeepEqual(before, state()) {
			t.Fatal("callback Finance failure did not roll back every local effect")
		}
		must(db.Exec("UPDATE iam.users SET active=false WHERE id=?", maker).Error)
		var wg sync.WaitGroup
		var fresh, failures atomic.Int64
		for range 6 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, replay, e := svc.providerEvent(ctx, "synthetic_gateway", event, "test")
				if e != nil {
					failures.Add(1)
				} else if !replay {
					fresh.Add(1)
				}
			}()
		}
		wg.Wait()
		must(db.Exec("UPDATE iam.users SET active=true WHERE id=?", maker).Error)
		if fresh.Load() != 1 || failures.Load() != 0 {
			t.Fatal("verified callback lost money or duplicated effects after initiator deactivation")
		}
		if view(i)["balance"].(BillingBalance).PatientPaid.String() != "100.0000" {
			t.Fatal("authoritative digital money not allocated")
		}
		var providerAudit int64
		must(db.Table("audit.events").Where("facility_id=? AND object_id=? AND action='billing.payment_confirmed' AND actor_id IS NULL AND details->>'actor_kind'='provider'", facility, paymentID).Count(&providerAudit).Error)
		if providerAudit != 1 {
			t.Fatal("provider callback attributed to deactivated cashier")
		}
		changed := event
		changed.Amount = "99"
		_, _, e = svc.providerEvent(ctx, "synthetic_gateway", changed, "test")
		statusError(e, 409)
		_, replay, e = svc.dispatch(ctx, p, paymentID, "payment", "dispatch", dispatch, "test")
		must(e)
		if !replay || gateway.calls.Load() != beforeCalls+1 {
			t.Fatal("durable dispatch replay called external Create again")
		}
		gateway.timeout.Store(false)
		disabledInvoice := newInvoice(newCharge("5", "0", "SYN_BILL_DISABLED", "1"))
		issue(disabledInvoice)
		disabled := pay(disabledInvoice, "5")
		disabled.Method = "digital"
		disabled.ShiftID = nil
		pending, e := newPayment(disabled)
		must(e)
		pid := object(pending)["id"].(string)
		svc.ports.Gateway = nil
		d := action()
		d.Version = 1
		_, _, e = svc.dispatch(ctx, p, pid, "payment", "dispatch", d, "test")
		statusError(e, 503)
		svc.ports.Gateway = gateway
		var stored BillingPayment
		must(db.Where("id=?", pid).Take(&stored).Error)
		if stored.Status != "pending" || stored.Version != 1 {
			t.Fatal("disabled adapter stranded undelivered intent")
		}
	})

	t.Run("digital refund outcome remains unknown until trusted provider proof", func(t *testing.T) {
		i := newInvoice(newCharge("100", "0", "SYN_BILL_DIG_REF", "1"))
		issue(i)
		in := pay(i, "100")
		in.Method = "digital"
		in.ShiftID = nil
		created, e := newPayment(in)
		must(e)
		pid := object(created)["id"].(string)
		d := action()
		d.Version = 1
		_, _, e = svc.dispatch(ctx, p, pid, "payment", "dispatch", d, "test")
		must(e)
		var payment BillingPayment
		must(db.Where("id=?", pid).Take(&payment).Error)
		lookup := action()
		lookup.Version = payment.Version
		_, _, e = svc.dispatch(ctx, reviewer, pid, "payment", "reconcile", lookup, "test")
		must(e)
		approveAdjustment(adjustment(i, "credit", "40", "0", nil))
		request := BillingRefundInput{BillingAction: action(), PaymentID: pid, InvoiceID: &i, Amount: "25", Method: "digital"}
		createdRefund, _, e := run(p, "refund.create", request, request.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createRefund(ctx, tx, p, request, "test") })
		must(e)
		refund := object(createdRefund)
		approve := action()
		approve.Version = 1
		approved, _, e := run(reviewer, "refund.approve", approve, approve.IdempotencyKey, func(tx *gorm.DB) (any, error) {
			return svc.decideRefund(ctx, tx, reviewer, refund["id"].(string), "approve", approve, "test")
		})
		must(e)
		refund = object(approved)
		gateway.timeout.Store(true)
		dispatch := action()
		dispatch.Version = int64(refund["version"].(float64))
		raw, _, e := svc.dispatch(ctx, p, refund["id"].(string), "refund", "dispatch", dispatch, "test")
		must(e)
		var result map[string]any
		must(json.Unmarshal(raw, &result))
		if object(result)["status"] != "unknown" {
			t.Fatal("unconfirmed digital refund recorded as paid")
		}
		other := request
		other.BillingAction = action()
		other.Amount = "20"
		_, _, e = run(p, "refund.create", other, other.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createRefund(ctx, tx, p, other, "test") })
		statusError(e, 409)
		event := BillingProviderEvent{Kind: "refund", FacilityID: facility, EventID: "SYN_REFUND_EVT_" + id(), PaymentID: pid, RefundID: refund["id"].(string), ExternalID: "SYN_REFUND_" + refund["id"].(string), Status: "confirmed", Amount: "25", Currency: "IDR", EvidenceRef: "SYN_SIGNED_REFUND_PROOF", OccurredAt: time.Now().UTC()}
		_, _, e = svc.providerEvent(ctx, "synthetic_gateway", event, "test")
		must(e)
		_, replay, e := svc.providerEvent(ctx, "synthetic_gateway", event, "test")
		must(e)
		if !replay {
			t.Fatal("refund callback duplicate not deduplicated")
		}
		balance := view(i)["balance"].(BillingBalance)
		if balance.PatientPaid.String() != "75.0000" || balance.PatientRefundable.String() != "15.0000" {
			t.Fatal("refund invoice AR/source budget mismatch")
		}
		gateway.timeout.Store(false)
	})

	t.Run("partial pharmacy return valuation conserves rounding including zero value review", func(t *testing.T) {
		charge := newCharge("1", "0", "SYN_DRUG_RETURN", "3")
		i := newInvoice(charge)
		issue(i)
		_, e := newPayment(pay(i, "1"))
		must(e)
		for index, value := range []string{"0", "1", "0"} {
			rid := id()
			returnSources.Store(rid, bRaw(billingReturn{ID: rid, OriginalPatientID: patientID, ChargeID: charge.ID, Quantity: "1", IssuedQuantity: "3", FinancialStatus: "pending_review"}))
			if index == 1 {
				wrong := BillingAdjustmentInput{BillingAction: action(), InvoiceID: i, Kind: "credit", PatientAmount: "0", PayerAmount: "0", PharmacyReturnID: &rid}
				_, _, e := run(p, "adjustment.return", wrong, wrong.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createAdjustment(ctx, tx, p, wrong, "test") })
				statusError(e, 409)
			}
			a := adjustment(i, "credit", value, "0", &rid)
			approveAdjustment(a)
		}
		balance := view(i)["balance"].(BillingBalance)
		if balance.PatientCredit.String() != "1.0000" || balance.PatientRefundable.String() != "1.0000" {
			t.Fatal("independent rounding overcredited or undercredited returned source")
		}
		if returnDecisions.Load() != 3 {
			t.Fatal("zero-value physical returns not financially reviewed")
		}
	})

	t.Run("package actual components fixed price suppression manual return and void release", func(t *testing.T) {
		a, b, extra := newCharge("40", "0", "SYN_DRUG_PACK_A", "1"), newCharge("60", "0", "SYN_DRUG_PACK_B", "1"), newCharge("10", "0", "SYN_BILL_EXCLUDED", "1")
		packID := id()
		pack := Package{MasterVersion: MasterVersion{ID: packID, FacilityID: facility, LineageID: packID, Revision: 1, Version: 3, Code: "SYN_PACK_" + packID, Name: "Synthetic Actual Package", Currency: "IDR", EffectiveFrom: today(now), Status: "active", CreatedBy: maker, UpdatedBy: maker, SubmittedBy: &maker, ReviewedBy: &checker, CreatedAt: now, UpdatedAt: now, SubmittedAt: &now, ReviewedAt: &now}, Price: amount.MustParse("80"), Components: []Component{{ServiceKind: "drug", ServiceCode: a.PriceSnapshot.ServiceCode, Quantity: amount.MustParse("1"), Included: true, SourceRef: &revenueapi.ResourceRef{ID: id(), Kind: "drug", Code: a.PriceSnapshot.ServiceCode, Version: 1}}, {ServiceKind: "drug", ServiceCode: b.PriceSnapshot.ServiceCode, Quantity: amount.MustParse("1"), Included: true, SourceRef: &revenueapi.ResourceRef{ID: id(), Kind: "drug", Code: b.PriceSnapshot.ServiceCode, Version: 1}}, {ServiceKind: "examination", ServiceCode: extra.PriceSnapshot.ServiceCode, Quantity: amount.MustParse("1"), Included: false, SourceRef: &revenueapi.ResourceRef{ID: id(), Kind: "examination", Code: extra.PriceSnapshot.ServiceCode, Version: 1}}}}
		pack.EffectiveFrom = today(now.Add(-72 * time.Hour))
		must(db.Create(&pack).Error)
		in := BillingPackageInput{BillingAction: action(), EncounterID: encounterID, PackageID: packID, Quantity: "1", ChargeIDs: []string{a.ID, b.ID, extra.ID}, OccurredAt: now}
		_, _, e := run(p, "package.create", in, in.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createPackage(ctx, tx, p, in, "test") })
		statusError(e, 409)
		in.BillingAction = action()
		in.ChargeIDs = []string{a.ID, b.ID}
		backdated := in
		backdated.BillingAction = action()
		backdated.OccurredAt = now.Add(-24 * time.Hour)
		_, _, e = run(p, "package.backdated", backdated, backdated.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createPackage(ctx, tx, p, backdated, "test") })
		statusError(e, 409)
		created, _, e := run(p, "package.create", in, in.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createPackage(ctx, tx, p, in, "test") })
		must(e)
		group := object(created)
		decision := action()
		decision.Version = 1
		_, _, e = run(p, "package.self.approve", decision, decision.IdempotencyKey, func(tx *gorm.DB) (any, error) {
			return svc.decidePackage(ctx, tx, p, group["id"].(string), "approve", decision, "test")
		})
		statusError(e, 403)
		_, _, e = run(reviewer, "package.approve", decision, decision.IdempotencyKey, func(tx *gorm.DB) (any, error) {
			return svc.decidePackage(ctx, tx, reviewer, group["id"].(string), "approve", decision, "test")
		})
		must(e)
		invoiceInput := BillingInvoiceInput{BillingAction: action(), EncounterID: encounterID, ChargeIDs: []string{a.ID}, PackageGroupIDs: []string{group["id"].(string)}, DueDate: today(now)}
		_, _, e = run(p, "invoice.create", invoiceInput, invoiceInput.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createInvoice(ctx, tx, p, invoiceInput, "test") })
		statusError(e, 409)
		invoiceInput.BillingAction = action()
		invoiceInput.ChargeIDs = []string{extra.ID}
		createdInvoice, _, e := run(p, "invoice.create", invoiceInput, invoiceInput.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createInvoice(ctx, tx, p, invoiceInput, "test") })
		must(e)
		i := object(createdInvoice)["id"].(string)
		var beforeCharges, afterCharges int64
		must(db.Model(&Charge{}).Where("facility_id=?", facility).Count(&beforeCharges).Error)
		issue(i)
		must(db.Model(&Charge{}).Where("facility_id=?", facility).Count(&afterCharges).Error)
		if beforeCharges != afterCharges || view(i)["item"].(BillingInvoice).NetAmount.String() != "90.0000" {
			t.Fatal("package created duplicate clinical charge or billed included components twice")
		}
		var delta amount.Decimal
		must(db.Table("finance.settlement_intents").Select("COALESCE(sum(amount),0)::numeric(20,4)").Where("facility_id=? AND invoice_id=? AND kind='package_adjustment'", facility, i).Scan(&delta).Error)
		if delta.String() != "-20.0000" {
			t.Fatal("package did not explicitly reconcile source AR difference")
		}
		rid := id()
		returnSources.Store(rid, bRaw(billingReturn{ID: rid, OriginalPatientID: patientID, ChargeID: a.ID, Quantity: "1", IssuedQuantity: "1", FinancialStatus: "pending_review"}))
		manual := BillingAdjustmentInput{BillingAction: action(), InvoiceID: i, Kind: "credit", PatientAmount: "10", PayerAmount: "0", PharmacyReturnID: &rid}
		_, _, e = run(p, "adjustment.create", manual, manual.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createAdjustment(ctx, tx, p, manual, "test") })
		statusError(e, 409)
		manual.BillingAction = action()
		manual.ValuationPolicy = "manual_package"
		credit, _, e := run(p, "adjustment.create", manual, manual.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createAdjustment(ctx, tx, p, manual, "test") })
		must(e)
		approveAdjustment(object(credit))
		if view(i)["balance"].(BillingBalance).PatientDue.String() != "80.0000" {
			t.Fatal("manual package return credit not reconciled")
		}
		unpaid := newInvoice(newCharge("10", "0", "SYN_BILL_VOID", "1"))
		issue(unpaid)
		v := adjustment(unpaid, "void", "0", "0", nil)
		approveAdjustment(v)
		if view(unpaid)["item"].(BillingInvoice).Status != "void" {
			t.Fatal("two-person unpaid void not applied")
		}
		var active int64
		must(db.Model(&BillingBinding{}).Where("facility_id=? AND invoice_id=? AND active", facility, unpaid).Count(&active).Error)
		if active != 0 {
			t.Fatal("void did not release source for a replacement invoice")
		}
		approvedSingle := func(c Charge, price string) string {
			pid := id()
			single := pack
			single.MasterVersion.ID = pid
			single.MasterVersion.LineageID = pid
			single.MasterVersion.Code = "SYN_SINGLE_" + pid
			single.Price = amount.MustParse(price)
			single.Components = []Component{{ServiceKind: "drug", ServiceCode: c.PriceSnapshot.ServiceCode, Quantity: amount.MustParse("1"), Included: true, SourceRef: &revenueapi.ResourceRef{ID: id(), Kind: "drug", Code: c.PriceSnapshot.ServiceCode, Version: 1}}}
			must(db.Create(&single).Error)
			proposal := BillingPackageInput{BillingAction: action(), EncounterID: encounterID, PackageID: pid, Quantity: "1", ChargeIDs: []string{c.ID}, OccurredAt: now}
			created, _, e := run(p, "package.create", proposal, proposal.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createPackage(ctx, tx, p, proposal, "test") })
			must(e)
			gid := object(created)["id"].(string)
			decision := action()
			decision.Version = 1
			_, _, e = run(reviewer, "package.approve", decision, decision.IdempotencyKey, func(tx *gorm.DB) (any, error) {
				return svc.decidePackage(ctx, tx, reviewer, gid, "approve", decision, "test")
			})
			must(e)
			return gid
		}
		ga, gb := approvedSingle(newCharge("10", "0", "SYN_DRUG_VOID_A", "1"), "8"), approvedSingle(newCharge("20", "0", "SYN_DRUG_VOID_B", "1"), "15")
		grouped := BillingInvoiceInput{BillingAction: action(), EncounterID: encounterID, PackageGroupIDs: []string{ga, gb}, DueDate: today(now)}
		createdGrouped, _, e := run(p, "invoice.create", grouped, grouped.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createInvoice(ctx, tx, p, grouped, "test") })
		must(e)
		gi := object(createdGrouped)["id"].(string)
		issue(gi)
		void := adjustment(gi, "void", "0", "0", nil)
		approveAdjustment(void)
		var intents []finance.SettlementIntent
		must(db.Where("facility_id=? AND invoice_id=? AND kind='package_adjustment'", facility, gi).Find(&intents).Error)
		if len(intents) != 4 {
			t.Fatal("two package groups did not create exactly two original and two reversal intents")
		}
		byID := map[string]finance.SettlementIntent{}
		for _, intent := range intents {
			byID[intent.ID] = intent
		}
		reversals := 0
		for _, intent := range intents {
			if intent.ReversalOfIntentID == nil {
				continue
			}
			reversals++
			original := byID[*intent.ReversalOfIntentID]
			if original.ID == "" || intent.SourceID != void["id"].(string) || intent.ARMappingID != original.ARMappingID || intent.CashMappingID != original.CashMappingID || intent.DepositMappingID != original.DepositMappingID {
				t.Fatal("package void did not reference authorizing document and historical mappings")
			}
			var expected, actual []finance.Line
			must(json.Unmarshal(original.Lines, &expected))
			must(json.Unmarshal(intent.Lines, &actual))
			for n := range expected {
				expected[n].DR, expected[n].CR = expected[n].CR, expected[n].DR
			}
			if !reflect.DeepEqual(expected, actual) {
				t.Fatal("package void re-derived sign policy instead of reversing exact original accounts")
			}
		}
		if reversals != 2 {
			t.Fatal("package void reversal count mismatch")
		}
	})

	t.Run("concurrent refund requests cannot reserve beyond credited receipt", func(t *testing.T) {
		i := newInvoice(newCharge("50", "0", "SYN_BILL_REFUND_RACE", "1"))
		issue(i)
		paid, e := newPayment(pay(i, "50"))
		must(e)
		pid := object(paid)["id"].(string)
		approveAdjustment(adjustment(i, "credit", "30", "0", nil))
		var wg sync.WaitGroup
		var fresh, conflicts atomic.Int64
		for range 4 {
			in := BillingRefundInput{BillingAction: action(), PaymentID: pid, InvoiceID: &i, Amount: "30", Method: "cash"}
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, _, e := run(p, "refund.create", in, in.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createRefund(ctx, tx, p, in, "test") })
				if e == nil {
					fresh.Add(1)
				} else {
					var problem *billingProblem
					if errors.As(e, &problem) && problem.Status == 409 {
						conflicts.Add(1)
					}
				}
			}()
		}
		wg.Wait()
		if fresh.Load() != 1 || conflicts.Load() != 3 {
			t.Fatal("concurrent requests overreserved the same credited money")
		}
	})

	t.Run("encounter worklist filters before pagination beyond one hundred unrelated sources", func(t *testing.T) {
		otherEncounter, targetEncounter := id(), id()
		for range 100 {
			c := newCharge("1", "0", "SYN_BILL_OTHER_ENC", "1")
			v, _ := origins.Load(c.SourceKey)
			var source billingChargeSource
			must(json.Unmarshal(v.(json.RawMessage), &source))
			source.EncounterID = otherEncounter
			origins.Store(c.SourceKey, bRaw(source))
		}
		targets := []Charge{newCharge("1", "0", "SYN_BILL_TAIL_ONE", "1"), newCharge("1", "0", "SYN_BILL_TAIL_TWO", "1")}
		for _, c := range targets {
			v, _ := origins.Load(c.SourceKey)
			var source billingChargeSource
			must(json.Unmarshal(v.(json.RawMessage), &source))
			source.EncounterID = targetEncounter
			origins.Store(c.SourceKey, bRaw(source))
		}
		for offset := 0; offset < 2; offset++ {
			var result any
			must(db.Transaction(func(tx *gorm.DB) error {
				if e := svc.lock(ctx, tx, p); e != nil {
					return e
				}
				var e error
				request := httptest.NewRequest("GET", "http://synthetic.test/?encounter_id="+targetEncounter, nil)
				result, e = svc.filteredWorklist(ctx, tx, p, tx.Where("facility_id=?", facility), request, 1, offset)
				return e
			}))
			page := result.(map[string]any)
			items := page["items"].([]map[string]any)
			if len(items) != 1 || items[0]["id"] != targets[offset].ID || page["has_more"] != (offset == 0) {
				t.Fatal("matching encounter source hidden by unrelated first page")
			}
		}
	})
	t.Run("episode_scoped_references_exclude_contract_terms_and_room_prices", func(t *testing.T) {
		payer, contract, class := id(), id(), id()
		must(db.Exec(`INSERT INTO revenue.guarantors(id,facility_id,code,name,kind,created_by,updated_by) VALUES(?,?,'SYN_EPI','Synthetic payer','insurance',?,?)`, payer, facility, maker, maker).Error)
		must(db.Exec(`INSERT INTO revenue.contracts(id,facility_id,lineage_id,revision,code,name,currency,guarantor_id,coverage_percent,discount_percent,effective_from,status,created_by,updated_by,submitted_by,reviewed_by,reviewed_at)
			VALUES(?,?,?,1,'SYN_EPI','Synthetic contract','IDR',?,80,0,'2024-01-01','active',?,?,?,?,now())`, contract, facility, contract, payer, maker, maker, maker, checker).Error)
		must(db.Exec(`INSERT INTO revenue.tariffs(id,facility_id,lineage_id,revision,code,name,currency,service_kind,service_code,service_class_id,contract_id,price,service_snapshot,effective_from,status,created_by,updated_by,submitted_by,reviewed_by,reviewed_at)
			VALUES(?,?,?,1,'SYN_EPI','Synthetic room','IDR','room','SYN_ROOM',?,?,100,'{}','2024-01-01','active',?,?,?,?,now())`, id(), facility, id(), class, contract, maker, maker, maker, checker).Error)
		must(db.Transaction(func(tx *gorm.DB) error {
			doctors, err := peopleapi.ListEpisodeDoctors(ctx, tx, facility, 100, 0)
			if err != nil {
				return err
			}
			if len(doctors) != 1 || !strings.Contains(string(doctors[0]), staff) || strings.Contains(string(doctors[0]), "user_id") {
				t.Fatal("wrong doctor selection")
			}
			rows, err := revenueSvc.ListEpisodePayers(ctx, tx, facility, "contract", 100, 0)
			if err != nil {
				return err
			}
			if len(rows) != 1 || !strings.Contains(string(rows[0]), contract) || strings.Contains(string(rows[0]), "coverage_percent") {
				t.Fatal("wrong contract selection")
			}
			rows, err = revenueSvc.ListEpisodePayers(ctx, tx, facility, "guarantor", 100, 0)
			if err != nil {
				return err
			}
			if len(rows) < 1 {
				t.Fatal("missing payer choices")
			}
			if _, err = revenueSvc.ResolveCoverageReference(ctx, tx, facility, payer, contract, "", now); err != nil {
				return err
			}
			rows, err = revenueSvc.ListRoomTariffs(ctx, tx, facility, "SYN_ROOM", now, &contract, class)
			if err != nil {
				return err
			}
			if len(rows) != 1 || strings.Contains(string(rows[0]), "price") {
				t.Fatal("room tariff scope")
			}
			rows, err = revenueSvc.ListRoomTariffs(ctx, tx, facility, "SYN_ROOM", now, nil, class)
			if len(rows) != 0 {
				t.Fatal("contracted room listed for self-pay")
			}
			return err
		}))
	})
	t.Run("payer_remittance_preview", func(t *testing.T) {
		firstID := newInvoice(newCharge("20", "80", "SYN_BILL_PREVIEW_A", "1"))
		issue(firstID)
		first := view(firstID)["item"].(BillingInvoice)
		secondID := newInvoice(newCharge("0", "60", "SYN_BILL_PREVIEW_B", "1", *first.GuarantorID))
		issue(secondID)
		second := view(secondID)["item"].(BillingInvoice)
		pending := pay(firstID, "10")
		pending.Party, pending.Method, pending.ShiftID = "payer", "digital", nil
		_, err := newPayment(pending)
		must(err)
		testPayerRemittance(t, db, svc, financeSvc, maker, checker, first, second, view(secondID)["content_hash"].(string), func() {
			approveAdjustment(adjustment(secondID, "credit", "0", "5", nil))
		})
	})
	t.Run("payer AR and stable claim content separate money versions from credit content", func(t *testing.T) {
		i := newInvoice(newCharge("60", "40", "SYN_BILL_PAYER", "1"))
		issue(i)
		beforeHash := view(i)["content_hash"].(string)
		patientPayment := pay(i, "30")
		_, e := newPayment(patientPayment)
		must(e)
		payerPayment := pay(i, "20")
		payerPayment.Party = "payer"
		_, e = newPayment(payerPayment)
		must(e)
		v := view(i)
		balance := v["balance"].(BillingBalance)
		if balance.PatientDue.String() != "30.0000" || balance.PayerDue.String() != "20.0000" || balance.PayerPaid.String() != "20.0000" || v["content_hash"] != beforeHash {
			t.Fatal("payment changed claim content or payer/patient allocation")
		}
		receipts := v["payer_receipts"].([]map[string]any)
		if len(receipts) != 1 || receipts[0]["net_amount"].(amount.Decimal).String() != "20.0000" {
			t.Fatal("claim settlement did not reflect real payer receipt")
		}
		approveAdjustment(adjustment(i, "credit", "0", "10", nil))
		v = view(i)
		if v["content_hash"] == beforeHash || v["balance"].(BillingBalance).PayerDue.String() != "10.0000" {
			t.Fatal("approved payer credit did not invalidate claim content")
		}
	})
	t.Run("historical invoice AR mapping survives current mapping replacement", func(t *testing.T) {
		oldSource := newCharge("10", "0", "SYN_BILL_OLD_MAP", "1")
		invoice := newInvoice(newCharge("30", "0", "SYN_BILL_FIXED_MAP", "1"))
		issue(invoice)
		must(db.Exec("UPDATE finance.mappings SET status='retired',version=version+1 WHERE id=?", mapping).Error)
		testutil.Chart{Patient: "SYN_NEW_PAT_AR", Payer: "SYN_NEW_PAYER_AR", Revenue: "SYN_NEW_UNBILLED"}.Activate(t, db, facility, maker, checker)
		newMap := id()
		clock := time.Now().UTC()
		must(db.Exec(`INSERT INTO finance.mappings(id,facility_id,lineage_id,code,name,patient_ar_account,payer_ar_account,unbilled_revenue_account,effective_at,revision,version,status,created_by,last_edited_by,submitted_by,reviewed_by,reviewed_at,created_at,updated_at)VALUES(?,?,?,'SYN_BILL_NEW_AR','Synthetic Replaced AR','SYN_NEW_PAT_AR','SYN_NEW_PAYER_AR','SYN_NEW_UNBILLED',?,1,3,'active',?,?,?,?,?,?,?)`, newMap, facility, newMap, now.Add(-time.Hour), maker, maker, maker, checker, clock, clock, clock).Error)
		_, e := newPayment(pay(invoice, "30"))
		must(e)
		var actualMapping string
		must(db.Table("finance.settlement_intents").Select("ar_mapping_id::text").Where("facility_id=? AND invoice_id=? AND kind='cash_receipt'", facility, invoice).Scan(&actualMapping).Error)
		if actualMapping != mapping {
			t.Fatal("receipt used current AR mapping instead of invoice source mapping")
		}
		newSource := newCharge("10", "0", "SYN_BILL_NEW_MAP", "1")
		mixed := BillingInvoiceInput{BillingAction: action(), EncounterID: encounterID, ChargeIDs: []string{oldSource.ID, newSource.ID}, DueDate: today(now)}
		before := state()
		_, _, e = run(p, "invoice.create", mixed, mixed.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.createInvoice(ctx, tx, p, mixed, "test") })
		statusError(e, 409)
		if !reflect.DeepEqual(before, state()) {
			t.Fatal("mixed mapping invoice left partial binding")
		}
	})
	t.Run("shift closes only after independent counted cash review", func(t *testing.T) {
		var shift BillingShift
		must(db.Where("id=?", shiftID).Take(&shift).Error)
		var totals map[string]any
		must(db.Transaction(func(tx *gorm.DB) error { var e error; totals, e = svc.shiftTotals(ctx, tx, shift); return e }))
		// Includes the 100 cash part of the C1 split payment; its QRIS and debit
		// parts are noncash and stay out of the drawer.
		if totals["cash_receipts"].(amount.Decimal).String() != "361.0000" || totals["cash_refunds"].(amount.Decimal).String() != "80.0000" || totals["expected_cash"].(amount.Decimal).String() != "1281.0000" {
			t.Fatal("cash drawer did not conserve known confirmed inflows/outflows")
		}
		in := BillingShiftInput{IdempotencyKey: id(), Version: shift.Version, CountedCash: totals["expected_cash"].(amount.Decimal).String(), Reason: reason, EvidenceRef: evidence}
		closed, _, e := run(p, "shift.close", in, in.IdempotencyKey, func(tx *gorm.DB) (any, error) { return svc.shiftAction(ctx, tx, p, shiftID, "close", in, "test") })
		must(e)
		if object(closed)["status"] != "closing" {
			t.Fatal("shift prematurely closed")
		}
		in.IdempotencyKey = id()
		in.Version = int64(object(closed)["version"].(float64))
		_, _, e = run(p, "shift.self.approve", in, in.IdempotencyKey, func(tx *gorm.DB) (any, error) {
			return svc.shiftAction(ctx, tx, p, shiftID, "approve-close", in, "test")
		})
		statusError(e, 403)
		_, _, e = run(reviewer, "shift.approve", in, in.IdempotencyKey, func(tx *gorm.DB) (any, error) {
			return svc.shiftAction(ctx, tx, reviewer, shiftID, "approve-close", in, "test")
		})
		must(e)
		if e = db.Exec("UPDATE revenue.billing_shifts SET counted_cash=0,version=version+1 WHERE id=?", shiftID).Error; e == nil {
			t.Fatal("runtime rewrote a closed shift")
		}
		var closeEvents int64
		must(db.Table("platform.outbox_events").Where("facility_id=? AND kind='billing.shift_approve_close.v1' AND payload->>'object_id'=?", facility, shiftID).Count(&closeEvents).Error)
		if closeEvents != 1 {
			t.Fatal("independent shift close did not commit one valid outbox event")
		}
		t.Run("aging agrees with invoice balances after allocations, credits and refunds", func(t *testing.T) {
			var invoices []BillingInvoice
			must(db.Where("facility_id=? AND status='issued'", facility).Find(&invoices).Error)
			var patient, payer amount.Decimal
			var open int64
			for _, invoice := range invoices {
				b, err := svc.balance(ctx, db, invoice)
				must(err)
				if b.PatientDue.IsZero() && b.PayerDue.IsZero() {
					continue
				}
				open++
				patient, err = patient.Add(b.PatientDue)
				must(err)
				payer, err = payer.Add(b.PayerDue)
				must(err)
			}
			report, err := receivableAging(db, facility, today(now))
			must(err)
			total, err := patient.Add(payer)
			must(err)
			if report.Total.Invoices != open || report.Total.TotalDue != total.String() || report.Total.PatientDue != patient.String() || report.Total.PayerDue != payer.String() {
				t.Fatalf("aging mismatch: %v patient=%s payer=%s open=%d", report.Total, patient, payer, open)
			}
		})
		for _, marker := range []string{patient.Name, evidence} {
			var n int64
			must(db.Table("audit.events").Where("facility_id=? AND details::text LIKE ?", facility, "%"+marker+"%").Count(&n).Error)
			if n != 0 {
				t.Fatal("financial evidence leaked into generic audit metadata")
			}
			must(db.Table("platform.outbox_events").Where("facility_id=? AND kind LIKE 'billing.%' AND payload::text LIKE ?", facility, "%"+marker+"%").Count(&n).Error)
			if n != 0 {
				t.Fatal("financial evidence leaked into generic outbox")
			}
		}
	})

	t.Run("inpatient_bill_review_lapses_on_new_charge_and_feeds_ready_to_bill_F5", func(t *testing.T) {
		// Move earlier sources away so this encounter holds only the charges below.
		moved := id()
		origins.Range(func(key, value any) bool {
			var source billingChargeSource
			if json.Unmarshal(value.(json.RawMessage), &source) == nil && source.EncounterID == encounterID {
				source.EncounterID = moved
				origins.Store(key, bRaw(source))
			}
			return true
		})
		resolve := svc.ports.ResolveEncounter
		defer func() { svc.ports.ResolveEncounter = resolve }()
		svc.ports.ResolveEncounter = func(ctx context.Context, tx *gorm.DB, f, enc string) (json.RawMessage, error) {
			if f != facility || enc != encounterID {
				return nil, gorm.ErrRecordNotFound
			}
			return bRaw(map[string]any{"id": encounterID, "encounter_kind": "inpatient", "original_patient_id": patientID, "version": 1}), nil
		}
		first, second := newCharge("10", "0", "SYN_BILL_REVIEW_A", "1"), newCharge("5", "0", "SYN_BILL_REVIEW_B", "1")
		review := func(ids ...string) (EpisodeBillReview, error) {
			v, _, e := svc.RecordEpisodeReview(ctx, p, episodeReviewInput{EncounterID: encounterID, ChargeIDs: ids, IdempotencyKey: id()}, "test")
			return v, e
		}
		if _, e := review(first.ID); e == nil {
			t.Fatal("partial review accepted")
		}
		if _, e := review(first.ID, second.ID, id()); e == nil {
			t.Fatal("review with an unknown charge accepted")
		}
		svc.ports.ResolveEncounter = resolve
		if _, e := review(first.ID, second.ID); e == nil {
			t.Fatal("outpatient encounter reviewed as inpatient bill")
		}
		svc.ports.ResolveEncounter = func(ctx context.Context, tx *gorm.DB, f, enc string) (json.RawMessage, error) {
			return bRaw(map[string]any{"id": encounterID, "encounter_kind": "inpatient", "original_patient_id": patientID, "version": 1}), nil
		}
		svc.now = func() time.Time { return time.Now().UTC().Add(time.Second) }
		defer func() { svc.now = func() time.Time { return now } }()
		v, e := review(second.ID, first.ID)
		must(e)
		if v.ChargeCount != 2 || v.NetTotal != "15.0000" {
			t.Fatalf("review %+v", v)
		}
		// Earlier subtests already invoiced this encounter, so ready-to-bill
		// hides it; the reviewed list itself must still carry it.
		reviewed, e := svc.reviewedEpisodes(ctx, facility, now.Add(-time.Hour))
		must(e)
		found := false
		for _, row := range reviewed {
			found = found || row.EncounterID == encounterID && row.ChargeCount == 2
		}
		if !found {
			t.Fatal("current review missing from the reviewed episode list")
		}
		if e := db.Exec("UPDATE revenue.episode_bill_reviews SET note='x' WHERE id=?", v.ID).Error; e == nil {
			t.Fatal("review row updated")
		}
		// A charge created after the review time makes the mark lapse.
		older := v
		older.ReviewedAt = second.CreatedAt.Add(-time.Second)
		if current, e := svc.reviewCurrent(ctx, db, &older); e != nil || current {
			t.Fatalf("review before the last charge still current: %v", e)
		}
		if current, e := svc.reviewCurrent(ctx, db, &v); e != nil || !current {
			t.Fatalf("fresh review not current: %v", e)
		}
	})
}
