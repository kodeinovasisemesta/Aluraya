package mar

import (
	careapi "aluraya/backend/internal/modules/care/api"
	emrapi "aluraya/backend/internal/modules/emr/api"
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/modules/mpi"
	supplyapi "aluraya/backend/internal/modules/supply/api"
	"aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/platform/outbox"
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
	"sync/atomic"
	"testing"
	"time"
)

func TestMARPolicySources(t *testing.T) {
	document := "11111111-1111-4111-8111-111111111111"
	digest := strings.Repeat("a", 64)
	template := func(body string) json.RawMessage {
		return raw(map[string]any{"id": document, "content_hash": digest, "content_type": "application/json", "body": body})
	}
	pol, e := parsePolicy(template(`{"purpose":"medication_administration","checks":["Synthetic identity source check"],"emergency_recording_enabled":true,"double_check_required":true}`), document, digest)
	if e != nil || !pol.DoubleCheckRequired || !pol.EmergencyRecordingEnabled {
		t.Fatal("published policy source rejected", e)
	}
	for _, body := range []string{`{"purpose":"emergency_triage","checks":["Synthetic check"]}`, `{"purpose":"medication_administration","checks":[]}`, `{"purpose":"medication_administration","checks":["same","same"]}`, `{"purpose":"medication_administration","checks":[""]}`} {
		if _, e = parsePolicy(template(body), document, digest); e == nil {
			t.Fatal("invalid policy accepted")
		}
	}
	if _, e = parsePolicy(template(`{"purpose":"medication_administration","checks":["Synthetic check"]}`), document, strings.Repeat("b", 64)); e == nil {
		t.Fatal("stale policy hash accepted")
	}
}

type fakeInventory struct {
	fail  atomic.Bool
	calls atomic.Int64
}

func (f *fakeInventory) Issue(ctx context.Context, tx *gorm.DB, facility, actor string, in supplyapi.Command, request string) (supplyapi.Result, error) {
	f.calls.Add(1)
	if !txValid(tx) || in.SourceDomain != "care.consumption" {
		return supplyapi.Result{}, errors.New("invalid source transaction")
	}
	movement, e := outbox.Enqueue(ctx, tx, outbox.Input{FacilityID: facility, Kind: "care.mar.synthetic_stock.v1", SourceKey: in.SourceKey, Payload: raw(map[string]any{"source_key": in.SourceKey, "quantity": in.BaseQuantity})})
	if e != nil {
		return supplyapi.Result{}, e
	}
	if f.fail.Load() {
		return supplyapi.Result{}, errors.New("synthetic Supply failure after source write")
	}
	return supplyapi.Result{MovementID: movement, BatchID: in.BatchID, LocationID: in.LocationID, Version: in.ExpectedVersion + 1}, nil
}
func (f *fakeInventory) Reserve(ctx context.Context, tx *gorm.DB, facility, actor string, in supplyapi.Command, request string) (supplyapi.Result, error) {
	if !txValid(tx) || in.SourceDomain != "care.consumption" || !uuid.MatchString(in.SourceKey) || in.SourceRevision != 1 {
		return supplyapi.Result{}, errors.New("actual transaction required")
	}
	return supplyapi.Result{ReservationID: in.SourceKey, BatchID: in.BatchID, LocationID: in.LocationID, Version: 1}, nil
}
func (f *fakeInventory) Release(context.Context, *gorm.DB, string, string, supplyapi.Command, string) (supplyapi.Result, error) {
	return supplyapi.Result{}, errors.New("not used")
}
func (f *fakeInventory) Return(context.Context, *gorm.DB, string, string, supplyapi.Command, string) (supplyapi.Result, error) {
	return supplyapi.Result{}, errors.New("not used")
}

func TestMARPostgresIntegration(t *testing.T) {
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
		t.Fatal(e)
	}
	pool, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = pool.Close() })
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	newID := func() string { v, e := id(); must(e); return v }
	ctx := context.Background()
	fac, unit, patient, encounter, doctor, nurseA, nurseB, pharmacist, admin := newID(), newID(), newID(), newID(), newID(), newID(), newID(), newID(), newID()
	orderID, prepID, policyID, batchID, locationID := newID(), newID(), newID(), newID(), newID()
	digest := strings.Repeat("a", 64)
	var clock atomic.Int64
	clock.Store(time.Now().UTC().Add(-time.Minute).Truncate(time.Microsecond).UnixNano())
	now := func() time.Time { return time.Unix(0, clock.Load()).UTC() }
	advance := func(d time.Duration) { clock.Add(int64(d)) }
	registered := now().Add(-2 * time.Hour)
	for _, v := range []struct{ ID, Role string }{{doctor, "clinician"}, {nurseA, "clinician"}, {nurseB, "clinician"}, {pharmacist, "clinician"}, {admin, "admin"}} {
		must(db.Exec("INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id)VALUES(?,?,'Synthetic eMAR Actor','unused',?,?,?)", v.ID, v.ID+"@example.test", v.Role, fac, unit).Error)
	}
	must(db.Exec("INSERT INTO mpi.patients(id,facility_id,mrn,name,sex,identity_status,identity_kind,verification_source,created_by,updated_by)VALUES(?,?,?,'Synthetic eMAR Patient','unknown','temporary','unknown','unknown',?,?)", patient, fac, patient, admin, admin).Error)
	must(db.Exec("INSERT INTO frontdesk.encounters(id,facility_id,original_patient_id,canonical_patient_id,unit_id,doctor_staff_id,service_date,patient_snapshot,schedule_snapshot,coverage_snapshot,referral,verification,administrative_status,clinical_status,financial_status,version,registered_by,updated_by,registered_at,updated_at,encounter_kind)VALUES(?,?,?,?,?,?,'2026-12-01','{}','{}','{}','{}','{}','registered','not_documented','not_invoiced',1,?,?,?,?,'emergency')", encounter, fac, patient, patient, unit, doctor, admin, admin, registered, registered).Error)
	mpiSvc := mpi.New(db)
	var nurseActive, routineActive, orderActive atomic.Bool
	nurseActive.Store(true)
	routineActive.Store(true)
	orderActive.Store(true)
	var instructionVersion atomic.Int64
	instructionVersion.Store(1)
	inventory := &fakeInventory{}
	actors := map[string]string{doctor: "doctor", nurseA: "nurse", nurseB: "nurse", pharmacist: "pharmacist"}
	principalFor := func(actor string) identityapi.Principal {
		return identityapi.Principal{ID: actor, FacilityID: fac, UnitID: unit, Role: "clinician"}
	}
	resolve := func(ctx context.Context, tx *gorm.DB, p identityapi.Principal, enc string) (careapi.Context, error) {
		var empty careapi.Context
		if !txValid(tx) || p.FacilityID != fac || enc != encounter || actors[p.ID] == "" || actors[p.ID] == "pharmacist" || p.ID == nurseA && !nurseActive.Load() {
			return empty, forbidden("Synthetic current nursing/DPJP scope denied.")
		}
		user, e := identityapi.LookupUser(ctx, tx, fac, p.ID)
		if e != nil || !user.Active || user.Role != p.Role {
			return empty, forbidden("Synthetic current actor denied.")
		}
		snap, e := mpiSvc.SnapshotReference(ctx, tx, fac, patient)
		if e != nil {
			return empty, e
		}
		return careapi.Context{Encounter: frontdeskapi.EncounterReference{ID: encounter, FacilityID: fac, EncounterKind: "emergency", OriginalPatientID: patient, CanonicalPatientID: patient, UnitID: unit, DoctorStaffID: doctor, DoctorUserID: doctor, Version: 1, AdministrativeStatus: "registered", RegisteredAt: registered}, Patient: snap, StaffID: p.ID, Profession: actors[p.ID], AssignmentID: p.ID, AssignmentVersion: 1, Snapshot: raw(map[string]any{"synthetic_current_authority": true})}, nil
	}
	prescription := func(_ context.Context, tx *gorm.DB, f, order string) (emrapi.PrescriptionOrder, error) {
		if !txValid(tx) || f != fac || order != orderID {
			return emrapi.PrescriptionOrder{}, gorm.ErrRecordNotFound
		}
		status := "active"
		if !orderActive.Load() {
			status = "stopped"
		}
		return emrapi.PrescriptionOrder{DiagnosticOrder: emrapi.DiagnosticOrder{ID: orderID, EncounterID: encounter, OriginalPatientID: patient, CanonicalPatientID: patient, Kind: "prescription", Code: "SYN_DRUG", Quantity: "3.0000", Status: "submitted", Version: 1, RequestedAt: registered.Add(time.Minute)}, Prescription: raw(map[string]any{"dose": "1", "dose_unit": "SYN_UNIT", "route": "SYN_ROUTE"}), InstructionStatus: status, InstructionVersion: instructionVersion.Load()}, nil
	}
	svc := New(db, Ports{ResolveContext: resolve, ValidateRoutineEncounter: func(_ context.Context, tx *gorm.DB, f, enc string) error {
		if !txValid(tx) || !routineActive.Load() {
			return conflict("Synthetic episode has no actual active location.")
		}
		return nil
	}, LookupPrescription: prescription, LookupDispense: func(_ context.Context, tx *gorm.DB, f, prep string) (DispenseSource, error) {
		if !txValid(tx) || f != fac || prep != prepID {
			return DispenseSource{}, gorm.ErrRecordNotFound
		}
		return DispenseSource{PreparationID: prepID, OrderID: orderID, EncounterID: encounter, PatientID: patient, DrugCode: "SYN_DRUG", Dose: "1", DoseUnit: "SYN_UNIT", Route: "SYN_ROUTE", QuantityUnit: "SYN_UNIT", UsableQuantity: "3.0000", Version: 1, HandedAt: registered.Add(2 * time.Minute), Snapshot: raw(map[string]any{"reviewed": true, "handed": true})}, nil
	}, ResolveTemplate: func(_ context.Context, tx *gorm.DB, f, doc string) (json.RawMessage, error) {
		if !txValid(tx) || f != fac || doc != policyID {
			return nil, gorm.ErrRecordNotFound
		}
		return raw(map[string]any{"id": policyID, "content_hash": digest, "content_type": "application/json", "body": `{"purpose":"medication_administration","checks":["Synthetic identity and instruction review"],"double_check_required":true,"emergency_recording_enabled":true}`}), nil
	}, ResolveDrug: func(_ context.Context, tx *gorm.DB, f, code string, at time.Time) (json.RawMessage, error) {
		if !txValid(tx) || f != fac || code != "SYN_DRUG" {
			return nil, gorm.ErrRecordNotFound
		}
		return raw(map[string]any{"code": "SYN_DRUG"}), nil
	}, LookupStock: func(_ context.Context, tx *gorm.DB, f, b, l string) (supplyapi.DispensingStock, error) {
		if !txValid(tx) || f != fac || b != batchID || l != locationID {
			return supplyapi.DispensingStock{}, gorm.ErrRecordNotFound
		}
		return supplyapi.DispensingStock{BatchID: b, LocationID: l, ItemCode: "SYN_WAREHOUSE_ITEM", Status: "released", BalanceVersion: 1, Available: decimal.MustParse("20"), SourceSnapshot: raw(map[string]any{"code": "SYN_DRUG"})}, nil
	}, Inventory: inventory, MPIReferences: mpiSvc, AuthorizePharmacist: func(_ context.Context, tx *gorm.DB, f, a, staff, u, action string, at time.Time) (json.RawMessage, error) {
		if !txValid(tx) || f != fac || a != pharmacist || staff != pharmacist || u != unit || action != "SYN_PHARM" {
			return nil, forbidden("Synthetic pharmacist denied.")
		}
		return raw(map[string]any{"staff_id": pharmacist}), nil
	}})
	svc.now = now
	svc.ports.ResolveReviewContext = func(ctx context.Context, tx *gorm.DB, p identityapi.Principal, enc, staff, action string) (careapi.Context, error) {
		if p.ID != pharmacist || staff != pharmacist || action != "SYN_PHARM" {
			return careapi.Context{}, forbidden("Synthetic scoped pharmacist denied.")
		}
		c, e := resolve(ctx, tx, principalFor(doctor), enc)
		c.StaffID = pharmacist
		c.Profession = "pharmacist"
		return c, e
	}
	action := func(version int64) Action {
		return Action{IdempotencyKey: newID(), EncounterID: encounter, EncounterVersion: 1, PatientID: patient, PatientVersion: 1, IdentityConfirmed: true, Version: version, Reason: "Synthetic actual eMAR documentation; no real treatment", EvidenceRef: "SYN_PRIVATE_MAR_EVIDENCE"}
	}
	scheduleInput := func(q string) ScheduleInput {
		return ScheduleInput{Action: action(0), OrderID: orderID, PrescriptionVersion: 1, InstructionVersion: instructionVersion.Load(), PreparationID: prepID, PreparationVersion: 1, DrugCode: "SYN_DRUG", Dose: "1", DoseUnit: "SYN_UNIT", Route: "SYN_ROUTE", Quantity: q, QuantityUnit: "SYN_UNIT", ScheduledAt: now().Add(time.Hour), PolicyDocumentID: policyID, PolicyHash: digest}
	}
	create := func(in ScheduleInput) Schedule {
		data, _, e := svc.CreateSchedule(ctx, principalFor(nurseA), in)
		must(e)
		var result struct{ Item Schedule }
		must(json.Unmarshal(data, &result))
		return result.Item
	}
	check := func(v Schedule) Verification {
		data, _, e := svc.Verify(ctx, principalFor(nurseB), v.ID, action(v.Version))
		must(e)
		var result struct{ Item Verification }
		must(json.Unmarshal(data, &result))
		return result.Item
	}
	eventInput := func(v Schedule, verification string, status string) EventInput {
		return EventInput{Action: action(v.Version), SourceKey: newID(), Status: status, ActualAt: now(), PatientVerified: true, DrugVerified: true, InstructionVerified: true, PolicyChecksConfirmed: true, VerificationID: verification, Notes: "Synthetic actual bedside event"}
	}
	var first Schedule
	var firstEvent Event
	t.Run("source_context_policy_and_concurrent_idempotency", func(t *testing.T) {
		in := scheduleInput("1")
		var wg sync.WaitGroup
		errs := make(chan error, 3)
		ids := make(chan string, 3)
		for i := 0; i < 3; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				data, _, e := svc.CreateSchedule(ctx, principalFor(nurseA), in)
				if e == nil {
					var result struct{ Item Schedule }
					e = json.Unmarshal(data, &result)
					ids <- result.Item.ID
				}
				errs <- e
			}()
		}
		wg.Wait()
		close(errs)
		for e := range errs {
			must(e)
		}
		close(ids)
		firstID := ""
		for got := range ids {
			if firstID == "" {
				firstID = got
			}
			if got != firstID {
				t.Fatal("replay produced different schedule")
			}
		}
		must(db.Where("id=?", firstID).Take(&first).Error)
		in.Quantity = "2"
		if _, _, e = svc.CreateSchedule(ctx, principalFor(nurseA), in); e == nil {
			t.Fatal("same key changed payload accepted")
		}
		routineActive.Store(false)
		if _, _, e = svc.CreateSchedule(ctx, principalFor(nurseA), scheduleInput("1")); e == nil {
			t.Fatal("waiting/exited episode accepted routine schedule")
		}
		routineActive.Store(true)
		bad := scheduleInput("1")
		bad.Dose = "2"
		if _, _, e = svc.CreateSchedule(ctx, principalFor(nurseA), bad); e == nil {
			t.Fatal("dose differs from actual source")
		}
		nurseActive.Store(false)
		if _, _, e = svc.CreateSchedule(ctx, principalFor(nurseA), in); e == nil {
			t.Fatal("revoked nurse replay accepted")
		}
		nurseActive.Store(true)
	})
	t.Run("independent_check_held_then_actual_administered_no_second_stock_issue", func(t *testing.T) {
		bad := eventInput(first, "", "administered")
		if _, _, e = svc.Record(ctx, principalFor(nurseA), first.ID, bad); e == nil {
			t.Fatal("required independent check missing")
		}
		held := eventInput(first, "", "held")
		data, _, e := svc.Record(ctx, principalFor(nurseA), first.ID, held)
		must(e)
		var result struct{ Schedule Schedule }
		must(json.Unmarshal(data, &result))
		first = result.Schedule
		verification := check(first)
		advance(time.Second)
		in := eventInput(first, verification.ID, "administered")
		data, _, e = svc.Record(ctx, principalFor(nurseA), first.ID, in)
		must(e)
		var resultEvent struct{ Item Event }
		must(json.Unmarshal(data, &resultEvent))
		firstEvent = resultEvent.Item
		if firstEvent.Status != "administered" || firstEvent.StockKind != "patient_dispensed" || inventory.calls.Load() != 0 {
			t.Fatal("dispensing confused with administration or issued twice")
		}
		data, replayed, e := svc.Record(ctx, principalFor(nurseA), first.ID, in)
		must(e)
		if !replayed || len(data) == 0 {
			t.Fatal("event retry not durable")
		}
		if _, _, e = svc.Record(ctx, principalFor(nurseA), first.ID, eventInput(first, verification.ID, "administered")); e == nil {
			t.Fatal("duplicate terminal event accepted")
		}
	})
	t.Run("parallel_dispensed_capacity_and_used_output_owner_guard", func(t *testing.T) {
		a, b := create(scheduleInput("2")), create(scheduleInput("2"))
		va, vb := check(a), check(b)
		advance(time.Second)
		inputs := []struct {
			Schedule Schedule
			Check    Verification
		}{{a, va}, {b, vb}}
		var wg sync.WaitGroup
		results := make(chan error, 2)
		for _, in := range inputs {
			wg.Add(1)
			go func(v Schedule, check Verification) {
				defer wg.Done()
				_, _, e := svc.Record(ctx, principalFor(nurseA), v.ID, eventInput(v, check.ID, "administered"))
				results <- e
			}(in.Schedule, in.Check)
		}
		wg.Wait()
		close(results)
		passed, failed := 0, 0
		for e := range results {
			if e == nil {
				passed++
			} else {
				failed++
			}
		}
		if passed != 1 || failed != 1 {
			t.Fatal("parallel capacity check failed", passed, failed)
		}
		must(db.Transaction(func(tx *gorm.DB) error {
			used, e := svc.UsedDispensedQuantity(ctx, tx, fac, prepID)
			if used != "3.0000" {
				t.Fatal("actual used output", used)
			}
			return e
		}))
	})
	t.Run("stopped_instruction_reconciles_future_tasks_without_rewriting_history", func(t *testing.T) {
		pending := create(scheduleInput("1"))
		before := firstEvent.SHA256
		orderActive.Store(false)
		instructionVersion.Add(1)
		if _, _, e = svc.Verify(ctx, principalFor(nurseB), pending.ID, action(pending.Version)); e == nil {
			t.Fatal("stopped instruction verified")
		}
		if _, _, e = svc.Record(ctx, principalFor(nurseA), pending.ID, eventInput(pending, "", "administered")); e == nil {
			t.Fatal("stopped instruction administered")
		}
		_, _, e = svc.ReconcileOrders(ctx, principalFor(nurseA), action(0))
		must(e)
		var current Schedule
		must(db.Where("id=?", pending.ID).Take(&current).Error)
		if current.Status != "stopped" {
			t.Fatal("pending task not stopped")
		}
		var historical Event
		must(db.Where("id=?", firstEvent.ID).Take(&historical).Error)
		if historical.SHA256 != before {
			t.Fatal("historical event rewritten")
		}
		orderActive.Store(true)
	})
	emergencyInput := func(kind string) EmergencyInput {
		return EmergencyInput{EventInput: EventInput{Action: action(0), SourceKey: newID(), ActualAt: now(), PatientVerified: true, DrugVerified: true, Notes: "Synthetic emergency actual event; retrospective review pending"}, DrugCode: "SYN_DRUG", Dose: "1", DoseUnit: "SYN_UNIT", Route: "SYN_ROUTE", Quantity: "1", QuantityUnit: "SYN_UNIT", AvailableInstructionRef: "SYN_ACTUAL_AVAILABLE_INSTRUCTION", PolicyDocumentID: policyID, PolicyHash: digest, StockKind: kind, BatchID: batchID, LocationID: locationID, BaseQuantity: "1", BalanceVersion: 1}
	}
	var emergency Event
	t.Run("emergency_source_stock_rollback_then_pending_review", func(t *testing.T) {
		in := emergencyInput("floor_stock")
		inventory.fail.Store(true)
		var before int64
		must(db.Model(&Event{}).Where("facility_id=?", fac).Count(&before).Error)
		if _, _, e = svc.Emergency(ctx, principalFor(nurseA), in); e == nil {
			t.Fatal("injected Supply failure accepted")
		}
		var after int64
		must(db.Model(&Event{}).Where("facility_id=?", fac).Count(&after).Error)
		if before != after {
			t.Fatal("failed stock issue left event")
		}
		var queued int64
		must(db.Table("platform.outbox_events").Where("facility_id=? AND kind='care.mar.synthetic_stock.v1'", fac).Count(&queued).Error)
		if queued != 0 {
			t.Fatal("source-side write not rolled back")
		}
		inventory.fail.Store(false)
		data, _, e := svc.Emergency(ctx, principalFor(nurseA), in)
		must(e)
		var result struct {
			Item         Event
			ReviewStatus string `json:"review_status"`
		}
		must(json.Unmarshal(data, &result))
		emergency = result.Item
		if emergency.MovementID == nil || result.ReviewStatus != "pending" || emergency.Status != "emergency_recorded" {
			t.Fatal("emergency fabricated prior review")
		}
		calls := inventory.calls.Load()
		_, replay, e := svc.Emergency(ctx, principalFor(nurseA), in)
		must(e)
		if !replay || inventory.calls.Load() != calls {
			t.Fatal("emergency retry issued twice")
		}
	})
	t.Run("retrospective_prescriber_pharmacist_review_different_actors_original_preserved", func(t *testing.T) {
		in := ReviewInput{Action: action(0), Role: "prescriber", Decision: "confirmed", OrderID: orderID}
		if _, _, e = svc.Review(ctx, principalFor(nurseA), emergency.ID, in); e == nil {
			t.Fatal("performer allowed to review own emergency")
		}
		_, _, e = svc.Review(ctx, principalFor(doctor), emergency.ID, in)
		must(e)
		in = ReviewInput{Action: action(0), Role: "pharmacist", Decision: "confirmed", OrderID: orderID, PharmacistStaffID: pharmacist, ActionCode: "SYN_PHARM"}
		data, _, e := svc.Review(ctx, principalFor(pharmacist), emergency.ID, in)
		must(e)
		var result struct {
			ReviewStatus string `json:"review_status"`
		}
		must(json.Unmarshal(data, &result))
		if result.ReviewStatus != "reviewed" {
			t.Fatal("both retrospective reviews not derived")
		}
		var original Event
		must(db.Where("id=?", emergency.ID).Take(&original).Error)
		if original.SHA256 != emergency.SHA256 || !original.RecordedAt.Equal(emergency.RecordedAt) || original.Status != "emergency_recorded" {
			t.Fatal("review overwrote original actual event")
		}
	})
	t.Run("late_emergency_unreconciled_stock_and_addendum_are_separate_sources", func(t *testing.T) {
		in := emergencyInput("unreconciled")
		in.BatchID = ""
		in.LocationID = ""
		in.BaseQuantity = ""
		in.ActualAt = now().Add(-30 * time.Minute)
		if _, _, e = svc.Emergency(ctx, principalFor(nurseA), in); e == nil {
			t.Fatal("late entry without reason accepted")
		}
		in.LateReason = "Synthetic controlled downtime transcription with original event time"
		data, _, e := svc.Emergency(ctx, principalFor(nurseA), in)
		must(e)
		var result struct{ Item Event }
		must(json.Unmarshal(data, &result))
		original := result.Item
		if original.ActualAt.Equal(original.RecordedAt) || original.MovementID != nil {
			t.Fatal("late/unreconciled actual source fabricated")
		}
		stockInput := StockInput{Action: action(0), BatchID: batchID, LocationID: locationID, BaseQuantity: "1", BalanceVersion: 1}
		_, _, e = svc.ReconcileStock(ctx, principalFor(nurseA), original.ID, stockInput)
		must(e)
		if _, _, e = svc.ReconcileStock(ctx, principalFor(nurseA), original.ID, StockInput{Action: action(0), BatchID: batchID, LocationID: locationID, BaseQuantity: "1", BalanceVersion: 1}); e == nil {
			t.Fatal("second stock reconciliation accepted")
		}
		_, _, e = svc.Addendum(ctx, principalFor(nurseA), original.ID, AddendumInput{Action: action(0), Text: "Synthetic correction supplements the record and preserves original actual event"})
		must(e)
		var retained Event
		must(db.Where("id=?", original.ID).Take(&retained).Error)
		if retained.SHA256 != original.SHA256 || retained.MovementID != nil {
			t.Fatal("reconciliation/addendum rewrote original")
		}
	})
	t.Run("SQL_guards_immutable_sources_and_cross_context_rejected", func(t *testing.T) {
		if e = db.Exec("UPDATE care.mar_events SET notes='tampered' WHERE id=?", emergency.ID).Error; e == nil {
			t.Fatal("runtime updated immutable event")
		}
		if e = db.Exec("UPDATE care.mar_schedules SET dose=2,version=version+1 WHERE id=?", first.ID).Error; e == nil {
			t.Fatal("runtime changed immutable schedule source")
		}
		bad := action(0)
		bad.PatientVersion = 2
		if _, _, e = svc.Addendum(ctx, principalFor(nurseA), firstEvent.ID, AddendumInput{Action: bad, Text: "Synthetic wrong patient version correction"}); e == nil {
			t.Fatal("stale patient accepted")
		}
		if _, e = svc.UsedDispensedQuantity(ctx, db, fac, prepID); e == nil {
			t.Fatal("usage lookup outside transaction accepted")
		}
	})
}
