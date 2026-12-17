package revenue

import (
	finance "aluraya/backend/internal/modules/finance"
	financeapi "aluraya/backend/internal/modules/finance/api"
	mpi "aluraya/backend/internal/modules/mpi"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/testutil"
	"context"
	"encoding/json"
	"errors"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

type afterIntentFailure struct{ real financeapi.Recorder }

func (f afterIntentFailure) RecordIntent(ctx context.Context, tx *gorm.DB, in financeapi.Input) (financeapi.Result, error) {
	v, e := f.real.RecordIntent(ctx, tx, in)
	if e != nil {
		return v, e
	}
	return v, errors.New("synthetic failure after finance intent and audit")
}
func TestChargeLedgerIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set migrated disposable _test TEST_DATABASE_URL")
	}
	u, e := url.Parse(dsn)
	if e != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("requires disposable _test DB")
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
	ctx := context.Background()
	fac, maker, checker := id(), id(), id()
	now := time.Now().UTC()
	for _, actor := range []string{maker, checker} {
		if e = db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active) VALUES(?,?,?,'unusable-synthetic-hash','admin',?,?,true)`, actor, "charge-"+actor+"@example.test", "Synthetic Revenue Admin", fac, id()).Error; e != nil {
			t.Fatal(e)
		}
	}
	testutil.Chart{Patient: "AR_PATIENT", Payer: "AR_PAYER", Revenue: "UNBILLED"}.Activate(t, db, fac, maker, checker)
	mapID := id()
	if e = db.Exec(`INSERT INTO finance.mappings(id,facility_id,lineage_id,code,name,patient_ar_account,payer_ar_account,unbilled_revenue_account,effective_at,revision,version,status,created_by,last_edited_by,submitted_by,reviewed_by,reviewed_at,created_at,updated_at) VALUES(?,?,?,'SYN','Synthetic mapping','AR_PATIENT','AR_PAYER','UNBILLED',?,1,3,'active',?,?,?,?,?,?,?)`, mapID, fac, mapID, now, maker, maker, maker, checker, now, now, now).Error; e != nil {
		t.Fatal(e)
	}
	patient := mpi.Patient{ID: id(), FacilityID: fac, MRN: "SYN-" + id(), Name: "Synthetic Billing Identity", Sex: "unknown", IdentityKind: "known", IdentityStatus: "unverified", VerificationSource: "unknown", Status: "active", Version: 1, CreatedBy: maker, UpdatedBy: maker, Phone: "+62000099999", Email: "synthetic@example.test", CreatedAt: now, UpdatedAt: now}
	if e = db.Create(&patient).Error; e != nil {
		t.Fatal(e)
	}
	mpiSvc, financeSvc := mpi.New(db), finance.New(db)
	ports := Ports{Environment: "test", MPIResolver: mpiSvc, MPIReferences: mpiSvc, MPIIdentitySnapshots: mpiSvc, Finance: financeSvc}
	svc := New(db, ports)
	price := revenueapi.PriceSnapshot{Currency: "IDR", Scale: 4, Policy: "synthetic exact test", Quantity: "1.5000", UnitPrice: "100.1000", GrossAmount: "150.1500", DiscountAmount: "0.0000", UnroundedNetAmount: "150.1500", RoundingAdjustment: "-0.1500", NetAmount: "150.0000", UnroundedPayerAmount: "60.0600", PatientAmount: "90.0000", PayerAmount: "60.0000", ServiceKind: "procedure", ServiceCode: "SYN_PROC", EffectiveAt: now, TariffSnapshot: json.RawMessage(`{"version":1,"price":"100.1000"}`)}
	makeQuote := func(p revenueapi.PriceSnapshot) Quote {
		v := Quote{ID: id(), FacilityID: fac, Snapshot: p, CreatedBy: maker, CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
		if e := db.Create(&v).Error; e != nil {
			t.Fatal(e)
		}
		return v
	}
	q := makeQuote(price)
	in := revenueapi.CaptureInput{QuoteID: q.ID, PatientID: patient.ID, SourceDomain: "development.manual", SourceKey: id(), SourceRevision: 1, ComponentKey: "SYN_COMPONENT", EventKind: "performed_procedure", Synthetic: true}
	if _, e = svc.Capture(ctx, db, fac, in, maker, ""); e == nil {
		t.Fatal("capture accepted without actual caller transaction")
	}
	results := make(chan revenueapi.ChargeResult, 8)
	errs := make(chan error, 8)
	for n := 0; n < 8; n++ {
		go func() {
			var r revenueapi.ChargeResult
			e := db.Transaction(func(tx *gorm.DB) error { var e error; r, e = svc.Capture(ctx, tx, fac, in, maker, ""); return e })
			results <- r
			errs <- e
		}()
	}
	firstID := ""
	fresh := 0
	for n := 0; n < 8; n++ {
		r := <-results
		if e = <-errs; e != nil {
			t.Fatal(e)
		}
		if firstID == "" {
			firstID = r.ChargeID
		}
		if firstID != r.ChargeID {
			t.Fatal("duplicate capture created different charges")
		}
		if !r.Replayed {
			fresh++
		}
	}
	if fresh != 1 {
		t.Fatal("capture did not deduplicate exactly once")
	}
	originalClock := svc.now
	svc.now = func() time.Time { return now.Add(2 * time.Hour) }
	if e = db.Transaction(func(tx *gorm.DB) error {
		v, e := svc.Capture(ctx, tx, fac, in, maker, "")
		if e == nil && (!v.Replayed || v.ChargeID != firstID) {
			t.Error("expired existing capture did not replay original")
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
	expiredInput := in
	expiredInput.SourceKey = id()
	if e = db.Transaction(func(tx *gorm.DB) error { _, e := svc.Capture(ctx, tx, fac, expiredInput, maker, ""); return e }); e == nil {
		t.Fatal("new capture accepted expired quote")
	}
	svc.now = originalClock
	// Different patient locks must not conceal a source-slot race. UUID casing
	// has one logical facility and competing revisions still permit one charge.
	secondPatient := patient
	secondPatient.ID = id()
	secondPatient.MRN = "SYN-" + id()
	if e = db.Create(&secondPatient).Error; e != nil {
		t.Fatal(e)
	}
	caseInput := in
	caseInput.SourceKey = id()
	caseOther := caseInput
	caseOther.PatientID = secondPatient.ID
	caseOther.SourceRevision = 2
	type captureOutcome struct {
		value revenueapi.ChargeResult
		err   error
	}
	outcomes := make(chan captureOutcome, 2)
	for n, candidate := range []revenueapi.CaptureInput{caseInput, caseOther} {
		go func(n int, v revenueapi.CaptureInput) {
			scope := fac
			if n == 1 {
				scope = strings.ToUpper(fac)
			}
			var result revenueapi.ChargeResult
			err := db.Transaction(func(tx *gorm.DB) error {
				var err error
				result, err = svc.Capture(ctx, tx, scope, v, strings.ToUpper(maker), "")
				return err
			})
			outcomes <- captureOutcome{result, err}
		}(n, candidate)
	}
	winners := 0
	for n := 0; n < 2; n++ {
		if (<-outcomes).err == nil {
			winners++
		}
	}
	if winners != 1 {
		t.Fatal("case-varied facility allowed multiple active revisions")
	}
	var logicalCount int64
	if e = db.Model(&Charge{}).Where("facility_id=? AND source_key=? AND kind='charge'", fac, caseInput.SourceKey).Count(&logicalCount).Error; e != nil || logicalCount != 1 {
		t.Fatal("source slot lost DB serialization")
	}
	caseReplay := in
	caseReplay.SourceKey = id()
	for n := 0; n < 2; n++ {
		go func(n int) {
			scope := fac
			if n == 1 {
				scope = strings.ToUpper(fac)
			}
			var result revenueapi.ChargeResult
			err := db.Transaction(func(tx *gorm.DB) error {
				var err error
				result, err = svc.Capture(ctx, tx, scope, caseReplay, maker, "")
				return err
			})
			outcomes <- captureOutcome{result, err}
		}(n)
	}
	caseIDs := map[string]bool{}
	freshCase := 0
	for n := 0; n < 2; n++ {
		o := <-outcomes
		if o.err != nil {
			t.Fatal(o.err)
		}
		caseIDs[o.value.ChargeID] = true
		if !o.value.Replayed {
			freshCase++
		}
	}
	if len(caseIDs) != 1 || freshCase != 1 {
		t.Fatal("case-varied exact replay did not deduplicate")
	}
	var original Charge
	if e = db.Take(&original, "id=?", firstID).Error; e != nil {
		t.Fatal(e)
	}
	if strings.Contains(string(original.PatientSnapshot), "synthetic@example.test") || strings.Contains(string(original.PatientSnapshot), "+62000099999") {
		t.Fatal("billing snapshot leaked excluded contacts")
	}
	var intent finance.Intent
	if e = db.Take(&intent, "id=?", original.FinanceIntentID).Error; e != nil {
		t.Fatal(e)
	}
	if intent.Status != "native_pending" || intent.TotalDR != "150.0000" || intent.TotalCR != "150.0000" {
		t.Fatal("unbalanced or falsely posted intent")
	}
	another := in
	another.SourceRevision = 2
	if e = db.Transaction(func(tx *gorm.DB) error { _, e := svc.Capture(ctx, tx, fac, another, maker, ""); return e }); e == nil {
		t.Fatal("new revision bypassed active charge")
	}
	changed := in
	changed.QuoteID = makeQuote(price).ID
	if e = db.Transaction(func(tx *gorm.DB) error { _, e := svc.Capture(ctx, tx, fac, changed, maker, ""); return e }); e == nil {
		t.Fatal("changed input replay accepted")
	}
	var reversal Charge
	reverseKey := id()
	e = db.Transaction(func(tx *gorm.DB) error {
		var e error
		reversal, _, e = svc.reverseCharge(ctx, tx, fac, original.ID, reverseKey, "Synthetic full reversal reason", maker, "")
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	if reversal.NetAmount != "-150.0000" || reversal.PatientAmount != "-90.0000" || reversal.PayerAmount != "-60.0000" || reversal.Quantity != "-1.5000" {
		t.Fatal("reversal did not preserve exact negatives")
	}
	var reversedIntent finance.Intent
	if e = db.Take(&reversedIntent, "id=?", reversal.FinanceIntentID).Error; e != nil {
		t.Fatal(e)
	}
	if reversedIntent.MappingID != intent.MappingID || reversedIntent.TotalDR != intent.TotalDR || reversedIntent.TotalCR != intent.TotalCR {
		t.Fatal("reversal changed original mapping or failed balance")
	}
	var replayed bool
	e = db.Transaction(func(tx *gorm.DB) error {
		v, replay, e := svc.reverseCharge(ctx, tx, fac, original.ID, reverseKey, "Synthetic full reversal reason", maker, "")
		replayed = replay
		if v.ID != reversal.ID {
			t.Error("reversal replay changed ID")
		}
		return e
	})
	if e != nil || !replayed {
		t.Fatal("reversal replay failed", e)
	}
	if e = db.Transaction(func(tx *gorm.DB) error {
		_, _, e := svc.reverseCharge(ctx, tx, fac, original.ID, id(), "Another synthetic reversal attempt", maker, "")
		return e
	}); e == nil {
		t.Fatal("double reversal accepted")
	}
	var rebill revenueapi.ChargeResult
	e = db.Transaction(func(tx *gorm.DB) error {
		var e error
		rebill, e = svc.Capture(ctx, tx, fac, another, maker, "")
		return e
	})
	if e != nil || rebill.ChargeID == original.ID {
		t.Fatal("controlled higher revision rebill failed", e)
	}
	var historical Charge
	if e = db.Take(&historical, "id=?", original.ID).Error; e != nil {
		t.Fatal(e)
	}
	if string(historical.PriceSnapshot.TariffSnapshot) != string(original.PriceSnapshot.TariffSnapshot) || historical.NetAmount != original.NetAmount {
		t.Fatal("rebill rewrote historical tariff/money")
	}
	// Fail after MPI use, source projection, Finance intent and audit writes. The
	// consuming transaction must roll back everything, including its own writes.
	failedSvc := New(db, Ports{Environment: "test", MPIResolver: mpiSvc, MPIReferences: mpiSvc, MPIIdentitySnapshots: mpiSvc, Finance: afterIntentFailure{financeSvc}})
	failed := in
	failed.SourceKey = id()
	beforePhone := patient.Phone
	var intentsBefore, auditsBefore int64
	if e = db.Model(&finance.Intent{}).Where("facility_id=?", fac).Count(&intentsBefore).Error; e != nil {
		t.Fatal(e)
	}
	if e = db.Table("audit.events").Where("facility_id=?", fac).Count(&auditsBefore).Error; e != nil {
		t.Fatal(e)
	}
	e = db.Transaction(func(tx *gorm.DB) error {
		if e := tx.Model(&mpi.Patient{}).Where("id=?", patient.ID).Update("phone", "+62000055555").Error; e != nil {
			return e
		}
		_, e := failedSvc.Capture(ctx, tx, fac, failed, maker, "")
		return e
	})
	if e == nil {
		t.Fatal("injected intent failure was ignored")
	}
	var count int64
	if e = db.Model(&finance.Intent{}).Where("facility_id=?", fac).Count(&count).Error; e != nil || count != intentsBefore {
		t.Fatal("failed capture committed Finance intent")
	}
	if e = db.Table("audit.events").Where("facility_id=?", fac).Count(&count).Error; e != nil || count != auditsBefore {
		t.Fatal("failed capture committed Finance audit")
	}
	if e = db.Model(&Charge{}).Where("facility_id=? AND source_key=?", fac, failed.SourceKey).Count(&count).Error; e != nil || count != 0 {
		t.Fatal("failed capture committed ledger")
	}
	if e = db.Model(&chargeSlot{}).Where("facility_id=? AND source_key=?", fac, failed.SourceKey).Count(&count).Error; e != nil || count != 0 {
		t.Fatal("failed capture committed source slot")
	}
	hash, _ := chargeHash(failed)
	if e = db.Table("mpi.reference_uses").Where("facility_id=? AND object_key=?", fac, "capture:"+hash+":1").Count(&count).Error; e != nil || count != 0 {
		t.Fatal("failed capture committed MPI use")
	}
	var finalPatient mpi.Patient
	if e = db.Take(&finalPatient, "id=?", patient.ID).Error; e != nil || finalPatient.Phone != beforePhone {
		t.Fatal("failed capture committed consuming data")
	}
	if e = db.Model(&Charge{}).Where("id=?", original.ID).Update("net_amount", "1.0000").Error; e == nil {
		t.Fatal("runtime can mutate immutable charge")
	}
	if e = db.Model(&finance.Intent{}).Where("id=?", intent.ID).Update("status", "posted").Error; e == nil {
		t.Fatal("runtime can claim posted intent")
	}
	// Synthetic endpoint domain is also rejected by the public recorder in prod.
	prod := New(db, Ports{Environment: "production"})
	if e = db.Transaction(func(tx *gorm.DB) error { _, e := prod.Capture(ctx, tx, fac, in, maker, ""); return e }); e == nil {
		t.Fatal("production accepted development manual capture")
	}
	if e = db.Transaction(func(tx *gorm.DB) error { _, e := svc.Capture(ctx, tx, id(), in, maker, ""); return e }); e == nil {
		t.Fatal("foreign facility actor accepted")
	}
}
