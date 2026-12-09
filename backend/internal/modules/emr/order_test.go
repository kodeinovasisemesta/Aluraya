package emr

import (
	emrapi "aluraya/backend/internal/modules/emr/api"
	"aluraya/backend/internal/modules/frontdesk"
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/modules/mpi"
	"context"
	"encoding/json"
	"errors"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type orderEncounterFixture struct {
	Ref frontdeskapi.EncounterReference
}

func (f orderEncounterFixture) LookupEncounter(ctx context.Context, tx *gorm.DB, facility, id string) (frontdeskapi.EncounterReference, error) {
	if !emrTx(tx) || facility != f.Ref.FacilityID || id != f.Ref.ID {
		return frontdeskapi.EncounterReference{}, gorm.ErrRecordNotFound
	}
	return f.Ref, nil
}

func TestOrderIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires migrated dedicated _test PostgreSQL")
	}
	u, e := url.Parse(dsn)
	if e != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("dedicated _test DB required")
	}
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal("connect test database")
	}
	raw, _ := db.DB()
	t.Cleanup(func() { _ = raw.Close() })
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	id := emrID
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	facility, unit, actor, other, staff, patient, scheduleID, bookingID, encID := id(), id(), id(), id(), id(), id(), id(), id(), id()
	for _, user := range []string{actor, other} {
		must(db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,'Synthetic Order Doctor','unused-test-password','clinician',?,?)`, user, user+"@example.test", facility, unit).Error)
	}
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','SYN_ORDER_FAC','Synthetic Order Facility',?)`, facility, facility, actor).Error)
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'unit',?,'SYN_ORDER_UNIT','Synthetic Order Unit',?)`, unit, facility, facility, actor).Error)
	must(db.Exec(`INSERT INTO people.staff(id,facility_id,employee_code,name,profession,user_id,created_by,updated_by) VALUES(?,?,'SYN_ORDER_DOC','Synthetic Order Doctor','doctor',?,?,?)`, staff, facility, actor, actor, actor).Error)
	must(db.Exec(`INSERT INTO mpi.patients(id,facility_id,mrn,name,sex,identity_status,identity_kind,verification_source,created_by,updated_by) VALUES(?,?,'SYN_ORDER_MRN','Synthetic Order Patient','unknown','temporary','unknown','unknown',?,?)`, patient, facility, actor, actor).Error)
	must(db.Create(&frontdesk.Schedule{ID: scheduleID, FacilityID: facility, Code: "SYN_ORDER_SESSION", Name: "Synthetic Order Session", UnitID: unit, DoctorStaffID: staff, ActionCode: "SYN_SESSION", StartsAt: now.Add(time.Hour), EndsAt: now.Add(2 * time.Hour), Quota: 5, Status: "published", Version: 1, UnitSnapshot: json.RawMessage(`{}`), DoctorSnapshot: json.RawMessage(`{}`), PublishedAt: &now, CreatedBy: actor, UpdatedBy: actor, CreatedAt: now, UpdatedAt: now}).Error)
	must(db.Create(&frontdesk.Booking{ID: bookingID, FacilityID: facility, ScheduleID: scheduleID, OriginalPatientID: patient, CanonicalPatientID: patient, UnitID: unit, DoctorStaffID: staff, ServiceDate: now.Format("2006-01-02"), PatientSnapshot: json.RawMessage(`{}`), ScheduleSnapshot: json.RawMessage(`{}`), CoverageSnapshot: json.RawMessage(`{}`), Referral: frontdesk.Referral{Kind: "self"}, Priority: "normal", Status: "booked", Version: 1, CreatedBy: actor, UpdatedBy: actor, CreatedAt: now, UpdatedAt: now}).Error)
	must(db.Create(&frontdesk.Encounter{ID: encID, FacilityID: facility, BookingID: bookingID, ScheduleID: scheduleID, OriginalPatientID: patient, CanonicalPatientID: patient, UnitID: unit, DoctorStaffID: staff, ServiceDate: now.Format("2006-01-02"), PatientSnapshot: json.RawMessage(`{}`), ScheduleSnapshot: json.RawMessage(`{}`), CoverageSnapshot: json.RawMessage(`{}`), Referral: frontdesk.Referral{Kind: "self"}, AdministrativeStatus: "registered", ClinicalStatus: "not_documented", FinancialStatus: "not_invoiced", Version: 1, RegisteredBy: actor, UpdatedBy: actor, RegisteredAt: now, UpdatedAt: now}).Error)
	ref := frontdeskapi.EncounterReference{ID: encID, FacilityID: facility, BookingID: bookingID, OriginalPatientID: patient, CanonicalPatientID: patient, UnitID: unit, DoctorStaffID: staff, DoctorUserID: actor, ActionCode: "SYN_SESSION", AdministrativeStatus: "registered", Version: 1, RegisteredAt: now}
	mpiService := mpi.New(db)
	qualificationRevoked := false
	ports := Ports{Encounters: orderEncounterFixture{ref}, MPIResolver: mpiService, MPIReferences: mpiService, MPIIdentitySnapshots: mpiService, MPIReferenceGroups: mpiService,
		AuthorizeDoctor: func(ctx context.Context, tx *gorm.DB, f, a, s, u, action string, at time.Time) (json.RawMessage, error) {
			if !emrTx(tx) || qualificationRevoked || f != facility || a != actor || s != staff || u != unit || action == "SYN_NOT_PRIVILEGED" {
				return nil, errors.New("unqualified doctor/action")
			}
			return json.RawMessage(`{"profession":"doctor","source":"synthetic-qualified-port"}`), nil
		},
		ResolveCatalog: func(ctx context.Context, tx *gorm.DB, f, kind, code string, at time.Time) (json.RawMessage, error) {
			if !emrTx(tx) || f != facility {
				return nil, errors.New("foreign")
			}
			return json.Marshal(map[string]any{"id": id(), "kind": kind, "code": code, "name": "Synthetic Source", "version": 1})
		},
		ResolveDrug: func(ctx context.Context, tx *gorm.DB, f, code string, at time.Time) (json.RawMessage, error) {
			if !emrTx(tx) || f != facility {
				return nil, errors.New("foreign")
			}
			return json.Marshal(map[string]any{"id": id(), "code": code, "name": "Synthetic Non-drug", "revision": 1, "dosage_form": "SYNTHETIC", "strength": "SIMULATION", "base_unit": "UNIT", "dispense_unit": "UNIT", "conversion_factor": "12.000000"})
		},
	}
	s := New(db, ports)
	s.now = func() time.Time { return now }
	p := identityapi.Principal{ID: actor, FacilityID: facility, UnitID: unit, Role: "clinician"}
	contextInput := ContextInput{EncounterID: encID, PatientID: patient, PatientVersion: 1, EncounterVersion: 1, IdentityConfirmed: true}
	decode := func(data json.RawMessage) Order { t.Helper(); var v Order; must(json.Unmarshal(data, &v)); return v }
	base := OrderInput{ContextInput: contextInput, IdempotencyKey: id(), Kind: "lab", Code: "SYN_LAB", Priority: "routine", Instructions: "SYNTHETIC_SECRET_ORDER_INSTRUCTIONS", Quantity: "1", RequestedAt: now}
	var wg sync.WaitGroup
	results := make(chan Order, 8)
	failures := make(chan error, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			data, _, _, e := s.operation(ctx, p, "order.create", base.IdempotencyKey, base, 201, func(tx *gorm.DB) (any, error) { return s.saveOrder(ctx, tx, p, "", base, "test") })
			if e != nil {
				failures <- e
				return
			}
			var item Order
			if e = json.Unmarshal(data, &item); e != nil {
				failures <- e
				return
			}
			results <- item
		}()
	}
	wg.Wait()
	close(results)
	close(failures)
	for e := range failures {
		must(e)
	}
	var lab Order
	for v := range results {
		if lab.ID != "" && lab.ID != v.ID {
			t.Fatal("duplicate order created")
		}
		lab = v
	}
	if lab.ID == "" {
		t.Fatal("no order")
	}
	var count int64
	must(db.Model(&Order{}).Where("facility_id=?", facility).Count(&count).Error)
	if count != 1 {
		t.Fatal("eight retries did not create one order")
	}
	changed := base
	changed.Quantity = "2"
	if _, _, _, e = s.operation(ctx, p, "order.create", base.IdempotencyKey, changed, 201, func(tx *gorm.DB) (any, error) { return nil, errors.New("must not execute") }); e == nil {
		t.Fatal("key payload conflict accepted")
	}
	wrong := base
	wrong.PatientID = id()
	var beforeWrongBinding int64
	must(db.Model(&mpi.ReferenceUse{}).Where("facility_id=?", facility).Count(&beforeWrongBinding).Error)
	if e = db.Transaction(func(tx *gorm.DB) error {
		_, e := s.saveOrder(ctx, tx, p, "", wrong, "test")
		return e
	}); e == nil {
		t.Fatal("wrong patient accepted")
	}
	var afterWrongBinding int64
	must(db.Model(&mpi.ReferenceUse{}).Where("facility_id=?", facility).Count(&afterWrongBinding).Error)
	if afterWrongBinding != beforeWrongBinding {
		t.Fatal("failed wrong-context order committed MPI reference use")
	}
	unprivileged := base
	unprivileged.Kind = "procedure"
	unprivileged.Code = "SYN_NOT_PRIVILEGED"
	if e = db.Transaction(func(tx *gorm.DB) error { _, e := s.saveOrder(ctx, tx, p, "", unprivileged, "test"); return e }); e == nil {
		t.Fatal("session privilege granted unrelated procedure")
	}
	otherP := p
	otherP.ID = other
	if e = db.Transaction(func(tx *gorm.DB) error { _, e := s.authorize(ctx, tx, otherP, encID, nil, ""); return e }); e == nil {
		t.Fatal("unrelated clinician accessed order context")
	}
	qualificationRevoked = true
	if e = db.Transaction(func(tx *gorm.DB) error { _, e := s.authorize(ctx, tx, p, encID, nil, ""); return e }); e == nil {
		t.Fatal("revoked qualification retained clinical access")
	}
	qualificationRevoked = false
	mutation := OrderMutation{ContextInput: contextInput, IdempotencyKey: id(), Version: lab.Version}
	data, _, _, e := s.operation(ctx, p, "order."+lab.ID+".submit", mutation.IdempotencyKey, mutation, 200, func(tx *gorm.DB) (any, error) {
		return s.transitionOrder(ctx, tx, p, lab.ID, "submit", mutation, "test")
	})
	must(e)
	lab = decode(data)
	if lab.Status != "submitted" || lab.Version != 2 {
		t.Fatal("lab submit version/status")
	}
	_, _, replayed, e := s.operation(ctx, p, "order."+lab.ID+".submit", mutation.IdempotencyKey, mutation, 200, func(tx *gorm.DB) (any, error) { return nil, errors.New("must replay") })
	must(e)
	if !replayed {
		t.Fatal("submission retry not replayed")
	}
	must(db.Model(&Task{}).Where("facility_id=?", facility).Count(&count).Error)
	if count != 1 {
		t.Fatal("submit retry duplicated task")
	}
	if e = db.Exec(`UPDATE emr.orders SET instructions='tampered',version=version+1 WHERE id=?`, lab.ID).Error; e == nil {
		t.Fatal("SQL submitted content mutable")
	}
	// A real source transition is internal, same-Tx and actor/facility bound.
	var task Task
	must(db.Where("order_id=?", lab.ID).Take(&task).Error)
	accept := emrapi.TaskTransition{TaskID: task.ID, ExpectedVersion: task.Version, Status: "accepted", SourceDomain: "diagnostics.lab", SourceKey: "SYN_LAB_WORK", SourceRevision: 1}
	if _, e = s.RecordTaskTransition(ctx, db, facility, accept, actor, "test"); e == nil {
		t.Fatal("nontransaction task recorder accepted")
	}
	var accepted emrapi.TaskResult
	must(db.Transaction(func(tx *gorm.DB) error {
		var e error
		accepted, e = s.RecordTaskTransition(ctx, tx, facility, accept, actor, "test")
		return e
	}))
	if accepted.Status != "accepted" {
		t.Fatal("task accept")
	}
	must(db.Transaction(func(tx *gorm.DB) error {
		v, e := s.RecordTaskTransition(ctx, tx, facility, accept, actor, "test")
		if e == nil && !v.Replayed {
			t.Fatal("source replay absent")
		}
		return e
	}))
	cancel := OrderMutation{ContextInput: contextInput, Version: lab.Version, Reason: "Synthetic cancellation after accepted task"}
	if e = db.Transaction(func(tx *gorm.DB) error {
		_, e := s.transitionOrder(ctx, tx, p, lab.ID, "cancel", cancel, "test")
		return e
	}); e == nil {
		t.Fatal("accepted order silently cancelled")
	}
	must(db.Transaction(func(tx *gorm.DB) error {
		v, e := s.transitionOrder(ctx, tx, p, lab.ID, "corrections", cancel, "test")
		if e == nil && v.(OrderCorrection).Status != "pending" {
			t.Fatal("correction not pending")
		}
		return e
	}))
	critical := emrapi.CriticalInput{EncounterID: encID, OrderID: lab.ID, SourceDomain: "diagnostics.lab", SourceKey: "SYN_CRITICAL_RESULT", SourceRevision: 1, Summary: "SYNTHETIC_SECRET_CRITICAL_SUMMARY", OccurredAt: now.Add(-time.Minute)}
	if _, e = s.RecordCritical(ctx, db, facility, critical, actor, "test"); e == nil {
		t.Fatal("critical accepted without transaction")
	}
	var receipt emrapi.CriticalReceipt
	must(db.Transaction(func(tx *gorm.DB) error {
		var e error
		receipt, e = s.RecordCritical(ctx, tx, facility, critical, actor, "test")
		return e
	}))
	if receipt.CriticalID == "" {
		t.Fatal("critical receipt missing")
	}
	must(db.Transaction(func(tx *gorm.DB) error {
		v, e := s.RecordCritical(ctx, tx, facility, critical, actor, "test")
		if e == nil && (!v.Replayed || v.CriticalID != receipt.CriticalID) {
			t.Fatal("critical source replay")
		}
		return e
	}))
	escalate := OrderMutation{ContextInput: contextInput, Version: 1, Reason: "Synthetic explicit escalation request; no delivery claim"}
	must(db.Transaction(func(tx *gorm.DB) error {
		v, e := s.transitionCritical(ctx, tx, p, receipt.CriticalID, "escalate", escalate, "test")
		if e == nil && (v.Status != "escalated" || v.EscalatedAt == nil || v.AcknowledgedAt != nil) {
			t.Fatal("escalation falsely acknowledged result")
		}
		return e
	}))
	ack := OrderMutation{ContextInput: contextInput, Version: 2, Reason: "Synthetic assigned physician acknowledgement"}
	must(db.Transaction(func(tx *gorm.DB) error {
		v, e := s.transitionCritical(ctx, tx, p, receipt.CriticalID, "acknowledge", ack, "test")
		if e == nil && (v.Status != "acknowledged" || v.AcknowledgedAt == nil || v.OccurredAt.Equal(*v.AcknowledgedAt)) {
			t.Fatal("critical receipt/ack times not separated")
		}
		return e
	}))
	if e = db.Exec(`UPDATE emr.critical_results SET summary='tampered',version=version+1 WHERE id=?`, receipt.CriticalID).Error; e == nil {
		t.Fatal("critical source mutable")
	}
	var secondLab Order
	must(db.Transaction(func(tx *gorm.DB) error {
		var e error
		secondLab, e = s.saveOrder(ctx, tx, p, "", base, "test")
		if e != nil {
			return e
		}
		v, e := s.transitionOrder(ctx, tx, p, secondLab.ID, "submit", OrderMutation{ContextInput: contextInput, Version: secondLab.Version}, "test")
		if e == nil {
			secondLab = v.(Order)
		}
		return e
	}))
	var secondTask Task
	must(db.Where("order_id=?", secondLab.ID).Take(&secondTask).Error)
	rebound := accept
	rebound.TaskID = secondTask.ID
	rebound.ExpectedVersion = secondTask.Version
	rebound.SourceRevision = 2
	if e = db.Transaction(func(tx *gorm.DB) error {
		_, e := s.RecordTaskTransition(ctx, tx, facility, rebound, actor, "test")
		return e
	}); e == nil {
		t.Fatal("source work-item rebound to another task at higher revision")
	}
	reboundCritical := critical
	reboundCritical.OrderID = secondLab.ID
	reboundCritical.SourceRevision = 2
	if e = db.Transaction(func(tx *gorm.DB) error {
		_, e := s.RecordCritical(ctx, tx, facility, reboundCritical, actor, "test")
		return e
	}); e == nil {
		t.Fatal("critical source key rebound to another order at higher revision")
	}
	must(db.Transaction(func(tx *gorm.DB) error {
		v, e := s.transitionOrder(ctx, tx, p, secondLab.ID, "cancel", OrderMutation{ContextInput: contextInput, Version: secondLab.Version, Reason: "Synthetic cancellation before downstream acceptance"}, "test")
		if e == nil && v.(Order).Status != "cancelled" {
			t.Fatal("pending order did not cancel")
		}
		return e
	}))
	must(db.Where("id=?", secondTask.ID).Take(&secondTask).Error)
	if secondTask.Status != "cancelled" {
		t.Fatal("pending task remained after order cancellation")
	}
	// Prescription fields are exact, coded and explicitly reviewed by the doctor.
	review := SafetyReview{ID: id(), FacilityID: facility, EncounterID: encID, OriginalPatientID: patient, CanonicalPatientID: patient, AllergyStatus: "reviewed_none", Allergies: []Allergy{}, Problems: []ProblemEntry{}, Source: "Synthetic reviewed patient statement", ReviewedAt: now, Version: 1, AuthorID: actor, UpdatedAt: now}
	must(db.Create(&review).Error)
	rx := base
	rx.Kind = "prescription"
	rx.Code = "SYN_DRUG"
	rx.Quantity = "2.5"
	rx.Prescription = &Prescription{Dose: "0.125", DoseUnit: "UNIT", Route: "SYNTHETIC_ROUTE", Frequency: "Explicit synthetic frequency", Duration: "Explicit synthetic duration", QuantityUnit: "UNIT", AllergyReviewVersion: 1, AllergyReviewConfirmed: true}
	var prescription Order
	must(db.Transaction(func(tx *gorm.DB) error {
		var e error
		prescription, e = s.saveOrder(ctx, tx, p, "", rx, "test")
		return e
	}))
	if prescription.Quantity != "2.5000" || prescription.Prescription.Dose != "0.1250" || !strings.Contains(string(prescription.SourceSnapshot), "12.000000") {
		t.Fatal("exact Rx or formulary metadata lost")
	}
	must(db.Model(&SafetyReview{}).Where("id=?", review.ID).Updates(map[string]any{"version": 2, "reviewed_at": now, "updated_at": now}).Error)
	if e = db.Transaction(func(tx *gorm.DB) error {
		_, e := s.transitionOrder(ctx, tx, p, prescription.ID, "submit", OrderMutation{ContextInput: contextInput, Version: prescription.Version}, "test")
		return e
	}); e == nil {
		t.Fatal("stale allergy review submitted")
	}
	rx.Version = prescription.Version
	rx.Prescription.AllergyReviewVersion = 2
	must(db.Transaction(func(tx *gorm.DB) error {
		var e error
		prescription, e = s.saveOrder(ctx, tx, p, prescription.ID, rx, "test")
		return e
	}))
	must(db.Transaction(func(tx *gorm.DB) error {
		v, e := s.transitionOrder(ctx, tx, p, prescription.ID, "submit", OrderMutation{ContextInput: contextInput, Version: prescription.Version}, "test")
		if e == nil {
			prescription = v.(Order)
		}
		return e
	}))
	// Procedure submission needs a matching granted, nonrevoked clinical consent.
	procedure := base
	procedure.Kind = "procedure"
	procedure.Code = "SYN_PROCEDURE"
	var procedureOrder Order
	must(db.Transaction(func(tx *gorm.DB) error {
		var e error
		procedureOrder, e = s.saveOrder(ctx, tx, p, "", procedure, "test")
		return e
	}))
	if e = db.Transaction(func(tx *gorm.DB) error {
		_, e := s.transitionOrder(ctx, tx, p, procedureOrder.ID, "submit", OrderMutation{ContextInput: contextInput, Version: procedureOrder.Version}, "test")
		return e
	}); e == nil {
		t.Fatal("procedure without consent submitted")
	}
	consent := Consent{ID: id(), FacilityID: facility, EncounterID: encID, OriginalPatientID: patient, CanonicalPatientID: patient, ActionCode: procedure.Code, TemplateID: id(), TemplateSnapshot: json.RawMessage(`{"synthetic":true}`), PatientSnapshot: json.RawMessage(`{}`), Status: "granted", SignatoryType: "patient", SignatoryName: "Synthetic Patient", EvidenceReference: "SYN_LOCAL_PAPER", DecisionAt: now, RecordedBy: actor, Version: 1, CreatedAt: now}
	must(db.Create(&consent).Error)
	procedure.Version = procedureOrder.Version
	procedure.ConsentID = &consent.ID
	must(db.Transaction(func(tx *gorm.DB) error {
		var e error
		procedureOrder, e = s.saveOrder(ctx, tx, p, procedureOrder.ID, procedure, "test")
		return e
	}))
	must(db.Model(&Consent{}).Where("id=?", consent.ID).Updates(map[string]any{"status": "revoked", "version": 2, "revoked_at": now, "revoked_by": actor, "revoke_reason": "Synthetic withdrawal before procedure order"}).Error)
	if e = db.Transaction(func(tx *gorm.DB) error {
		_, e := s.transitionOrder(ctx, tx, p, procedureOrder.ID, "submit", OrderMutation{ContextInput: contextInput, Version: procedureOrder.Version}, "test")
		return e
	}); e == nil {
		t.Fatal("revoked consent used for procedure")
	}
	// A failure after order, MPI reference, audit and outbox writes rolls all back.
	before := func(table string) int64 {
		t.Helper()
		var n int64
		must(db.Table(table).Where("facility_id=?", facility).Count(&n).Error)
		return n
	}
	beforeOrders, beforeOutbox, beforeAudit := before("emr.orders"), before("platform.outbox_events"), before("audit.events")
	beforeMPI, beforeTasks, beforeHistory := before("mpi.reference_uses"), before("emr.order_tasks"), before("emr.order_history")
	injected := errors.New("injected after clinical event")
	e = db.Transaction(func(tx *gorm.DB) error {
		v, e := s.saveOrder(ctx, tx, p, "", base, "test")
		if e != nil {
			return e
		}
		if _, e = s.transitionOrder(ctx, tx, p, v.ID, "submit", OrderMutation{ContextInput: contextInput, Version: v.Version}, "test"); e != nil {
			return e
		}
		return injected
	})
	if !errors.Is(e, injected) {
		t.Fatal(e)
	}
	if before("emr.orders") != beforeOrders || before("platform.outbox_events") != beforeOutbox || before("audit.events") != beforeAudit {
		t.Fatal("clinical transaction did not fully rollback")
	}
	if before("mpi.reference_uses") != beforeMPI || before("emr.order_tasks") != beforeTasks || before("emr.order_history") != beforeHistory {
		t.Fatal("failed clinical transaction committed reference/task/history")
	}
	var payloads []string
	must(db.Table("platform.outbox_events").Select("payload::text").Where("facility_id=?", facility).Scan(&payloads).Error)
	for _, payload := range payloads {
		if strings.Contains(payload, "SYNTHETIC_SECRET") || strings.Contains(payload, patient) {
			t.Fatal("clinical payload leaked to outbox metadata")
		}
	}
	if e = db.Exec(`UPDATE emr.order_history SET action='tampered' WHERE facility_id=?`, facility).Error; e == nil {
		t.Fatal("runtime altered immutable order history")
	}

	t.Run("prescription safety retains old and overwritten evidence across MPI group", func(t *testing.T) {
		read := func() emrapi.PrescriptionOrder {
			t.Helper()
			var out emrapi.PrescriptionOrder
			must(db.Transaction(func(tx *gorm.DB) error {
				var err error
				out, err = s.LookupPrescriptionOrder(ctx, tx, facility, prescription.ID)
				return err
			}))
			return out
		}
		if _, err := s.LookupPrescriptionOrder(ctx, db, facility, prescription.ID); err == nil {
			t.Fatal("nontransactional prescription reader accepted")
		}
		baseline := read()
		if baseline.RetainedSafety.PositiveHistory || baseline.RetainedSafety.HistoryCount != 0 || len(baseline.RetainedSafety.EvidenceHash) != 64 {
			t.Fatal("initial retained evidence proof invalid")
		}
		if read().RetainedSafety != baseline.RetainedSafety {
			t.Fatal("unchanged owner evidence proof is unstable")
		}
		addReview := func(owner string, at time.Time, status string) SafetyReview {
			t.Helper()
			bid, eid := id(), id()
			serviceDate := at.Format("2006-01-02")
			must(db.Exec(`INSERT INTO frontdesk.bookings(id,facility_id,schedule_id,original_patient_id,canonical_patient_id,unit_id,doctor_staff_id,service_date,patient_snapshot,schedule_snapshot,coverage_snapshot,referral,verification,priority,status,version,created_by,updated_by,created_at,updated_at)
				SELECT ?,facility_id,schedule_id,?,?,unit_id,doctor_staff_id,?,patient_snapshot,schedule_snapshot,coverage_snapshot,referral,verification,priority,'no_show',1,created_by,updated_by,created_at,updated_at FROM frontdesk.bookings WHERE id=?`, bid, owner, owner, serviceDate, bookingID).Error)
			must(db.Exec(`INSERT INTO frontdesk.encounters(id,facility_id,booking_id,schedule_id,original_patient_id,canonical_patient_id,unit_id,doctor_staff_id,service_date,patient_snapshot,schedule_snapshot,coverage_snapshot,referral,verification,administrative_status,clinical_status,financial_status,version,registered_by,updated_by,registered_at,updated_at)
				SELECT ?,facility_id,?,schedule_id,?,?,unit_id,doctor_staff_id,?,patient_snapshot,schedule_snapshot,coverage_snapshot,referral,verification,'completed',clinical_status,financial_status,1,registered_by,updated_by,?,? FROM frontdesk.encounters WHERE id=?`, eid, bid, owner, owner, serviceDate, at, at, encID).Error)
			allergies := []Allergy{}
			if status == "present" {
				allergies = []Allergy{{Substance: "SYN_RETAINED_PRIVATE_ALLERGEN", Severity: "unknown"}}
			}
			value := SafetyReview{ID: id(), FacilityID: facility, EncounterID: eid, OriginalPatientID: owner, CanonicalPatientID: owner, AllergyStatus: status, Allergies: allergies, Problems: []ProblemEntry{}, Source: "Synthetic retained evidence fixture", ReviewedAt: at, Version: 1, AuthorID: actor, UpdatedAt: at}
			must(db.Create(&value).Error)
			return value
		}
		// More than ten newer reviewed-none encounters must never hide an
		// older positive review from dispensing's owner safety decision.
		old := addReview(patient, now.AddDate(0, 0, -30), "present")
		for i := range 11 {
			addReview(patient, now.AddDate(0, 0, -i-1), "reviewed_none")
		}
		windowed := read()
		if len(windowed.PreviousSafety) != 10 {
			t.Fatal("presentation history window was changed")
		}
		for _, raw := range windowed.PreviousSafety {
			var prior SafetyReview
			must(json.Unmarshal(raw, &prior))
			if prior.ID == old.ID || prior.AllergyStatus == "present" {
				t.Fatal("fixture did not place positive outside presentation window")
			}
		}
		if !windowed.RetainedSafety.PositiveHistory || windowed.RetainedSafety.EvidenceHash == baseline.RetainedSafety.EvidenceHash {
			t.Fatal("older positive safety evidence was truncated")
		}
		must(db.Transaction(func(tx *gorm.DB) error {
			clinical, err := s.authorize(ctx, tx, p, encID, nil, "")
			if err != nil {
				return err
			}
			prescribed := *prescription.Prescription
			prescribed.AllergyReviewReason = ""
			if _, err = s.orderAllergyReview(ctx, tx, clinical, prescription.Code, &prescribed); err == nil {
				t.Fatal("prescribing omitted reason despite retained positive outside presentation window")
			}
			prescribed.AllergyReviewReason = "Synthetic clinician reason after reviewing retained evidence"
			raw, err := s.orderAllergyReview(ctx, tx, clinical, prescription.Code, &prescribed)
			if err != nil {
				return err
			}
			var snapshot struct {
				Retained      emrapi.RetainedSafetyEvidence `json:"retained_safety"`
				PriorPositive bool                          `json:"prior_positive_review"`
			}
			if err = json.Unmarshal(raw, &snapshot); err != nil {
				return err
			}
			if !snapshot.PriorPositive || !snapshot.Retained.PositiveHistory || snapshot.Retained.EvidenceHash != windowed.RetainedSafety.EvidenceHash {
				t.Fatal("prescribing snapshot lost retained safety evidence after reason")
			}
			return nil
		}))
		// A review can later say reviewed_none while immutable prior
		// versions retain the positive. Prove this independently on an alias.
		alias := id()
		must(db.Exec(`INSERT INTO mpi.patients(id,facility_id,mrn,name,sex,identity_status,identity_kind,verification_source,created_by,updated_by) VALUES(?,?,?,'Synthetic Retained Alias','unknown','temporary','unknown','unknown',?,?)`, alias, facility, "SYN_ALIAS_"+alias, actor, actor).Error)
		aliasReview := addReview(alias, now.AddDate(0, 0, -60), "present")
		snapshot, err := json.Marshal(aliasReview)
		must(err)
		must(db.Create(&SafetyHistory{ID: id(), FacilityID: facility, ReviewID: aliasReview.ID, Version: 1, Snapshot: snapshot, ActorID: actor, OccurredAt: aliasReview.ReviewedAt}).Error)
		must(db.Model(&SafetyReview{}).Where("id=?", aliasReview.ID).Updates(map[string]any{"allergy_status": "reviewed_none", "allergies": gorm.Expr("'[]'::jsonb"), "version": 2, "updated_at": now}).Error)
		var isolated emrapi.RetainedSafetyEvidence
		must(db.Transaction(func(tx *gorm.DB) error {
			var err error
			isolated, err = s.retainedPrescriptionSafety(ctx, tx, facility, alias)
			return err
		}))
		if !isolated.PositiveHistory || isolated.HistoryCount != 1 {
			t.Fatal("overwritten same-encounter positive history was lost")
		}
		if read().RetainedSafety != windowed.RetainedSafety {
			t.Fatal("unrelated identity's retained clinical evidence leaked into proof")
		}
		// This synthetic fixture models the persisted MPI alias edge; the
		// resolver is the real MPI service, not a mocked list of UUIDs.
		must(db.Exec(`UPDATE mpi.patients SET status='merged',merged_into=?,version=version+1,updated_by=?,updated_at=? WHERE id=? AND facility_id=?`, patient, actor, now, alias, facility).Error)
		merged := read()
		if !merged.RetainedSafety.PositiveHistory || merged.RetainedSafety.HistoryCount != 1 || merged.RetainedSafety.EvidenceHash == windowed.RetainedSafety.EvidenceHash {
			t.Fatal("MPI group's immutable safety evidence was not included")
		}
		// Add an immutable positive version for the prescription encounter
		// itself while leaving its current reviewed-none/version2 untouched.
		currentPast := review
		currentPast.AllergyStatus = "present"
		currentPast.Allergies = []Allergy{{Substance: "SYN_CURRENT_PAST_PRIVATE_ALLERGEN", Severity: "unknown"}}
		snapshot, err = json.Marshal(currentPast)
		must(err)
		must(db.Create(&SafetyHistory{ID: id(), FacilityID: facility, ReviewID: review.ID, Version: 1, Snapshot: snapshot, ActorID: actor, OccurredAt: now.Add(-time.Hour)}).Error)
		retained := read()
		if retained.RetainedSafety.HistoryCount != 2 || retained.RetainedSafety.EvidenceHash == merged.RetainedSafety.EvidenceHash || string(retained.CurrentSafety) != string(merged.CurrentSafety) {
			t.Fatal("unchanged current review hid newly retained historical evidence")
		}
		proof, err := json.Marshal(retained.RetainedSafety)
		must(err)
		if strings.Contains(string(proof), "ALLERGEN") || strings.Contains(string(proof), alias) || strings.Contains(string(proof), review.ID) {
			t.Fatal("bounded retained proof exposed historical patient body")
		}
	})
}
