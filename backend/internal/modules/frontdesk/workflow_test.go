package frontdesk

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/modules/mpi"
	"aluraya/backend/internal/platform/audit"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestWorkflowIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set migrated dedicated _test TEST_DATABASE_URL")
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
	id := func() string {
		v, e := audit.NewID()
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	fac, unit, doctor, actor := id(), id(), id(), id()
	ctx := context.Background()
	current := time.Now().In(workflowZone)
	clock := time.Date(current.Year(), current.Month(), current.Day(), 9, 0, 0, 0, workflowZone).UTC()
	must(db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,'Synthetic Workflow Clerk','unused-test-password','admin',?,?)`, actor, actor+"@example.test", fac, unit).Error)
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','SYN_WF_FAC','Synthetic Workflow Facility',?)`, fac, fac, actor).Error)
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'unit',?,'SYN_WF_UNIT','Synthetic Workflow Unit',?)`, unit, fac, fac, actor).Error)
	must(db.Exec(`INSERT INTO people.staff(id,facility_id,employee_code,name,profession,created_by,updated_by) VALUES(?,?,'SYN_WF_DOCTOR','Synthetic Workflow Doctor','doctor',?,?)`, doctor, fac, actor, actor).Error)
	patients := []string{id(), id(), id(), id(), id(), id(), id(), id()}
	for i, patient := range patients {
		must(db.Exec(`INSERT INTO mpi.patients(id,facility_id,mrn,name,sex,identity_status,identity_kind,verification_source,created_by,updated_by) VALUES(?,?,?,'Synthetic Workflow Patient','unknown','temporary','unknown','unknown',?,?)`, patient, fac, patient, actor, actor).Error)
		_ = i
	}
	mpiService := mpi.New(db)
	ports := Ports{MPIResolver: mpiService, MPIReferences: mpiService, MPIIdentitySnapshots: mpiService, MPIReferenceGroups: mpiService, ResolveUnit: func(ctx context.Context, tx *gorm.DB, f, u string) (UnitRef, error) {
		if f != fac || u != unit {
			return UnitRef{}, errors.New("foreign unit")
		}
		return UnitRef{ID: unit, Name: "Synthetic clinic", Version: 1}, nil
	}, ResolveDoctor: func(ctx context.Context, tx *gorm.DB, f, d, u, action string, from, until time.Time) (DoctorRef, error) {
		if !strings.EqualFold(f, fac) || d != doctor || u != unit {
			return DoctorRef{}, errors.New("foreign doctor")
		}
		return DoctorRef{ID: doctor, UnitID: unit, Name: "Synthetic doctor", UserID: actor, Version: 1, ActionCode: action}, nil
	}, ResolveCoverage: func(ctx context.Context, tx *gorm.DB, f, g, c, cl string, at time.Time) (json.RawMessage, error) {
		if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
			return nil, errors.New("actual tx required")
		}
		return json.RawMessage(`{"pricing_status":"self_pay","external_verification":"not_configured"}`), nil
	}}
	s := New(db, ports)
	s.now = func() time.Time { return clock }
	p := identityapi.Principal{ID: actor, FacilityID: fac, UnitID: unit, Role: "admin"}
	makeSchedule := func(code string, start, end time.Time, quota int) Schedule {
		t.Helper()
		v, e := s.CreateSchedule(ctx, p, ScheduleInput{Code: code, Name: "Synthetic workflow session", UnitID: unit, DoctorStaffID: doctor, ActionCode: "SYN_WF_CONSULT", StartsAt: start, EndsAt: end, Quota: quota}, "test")
		must(e)
		v, e = s.TransitionSchedule(ctx, p, v.ID, "publish", ScheduleAction{Version: v.Version}, "test")
		must(e)
		return v
	}
	session := makeSchedule("SYN_WF_ONE", clock.Add(time.Minute), clock.Add(20*time.Minute), 1)
	input := func(patient string, schedule Schedule) BookingInput {
		return BookingInput{IdempotencyKey: id(), ScheduleID: schedule.ID, PatientID: patient, ExpectedPatientVersion: 1, IdentityConfirmed: true, Referral: Referral{Kind: "self"}, Verification: VerificationInput{Status: "pending"}, Priority: "normal"}
	}
	create := func(in BookingInput) (Booking, bool, error) {
		data, _, replay, e := s.workflowOperation(ctx, p, "booking.create", in.IdempotencyKey, in, 201, func(tx *gorm.DB) (any, error) { return s.createBooking(ctx, tx, p, in, "test") })
		var out Booking
		if e == nil {
			e = json.Unmarshal(data, &out)
		}
		return out, replay, e
	}
	first, second := input(patients[0], session), input(patients[1], session)
	var wg sync.WaitGroup
	results := make(chan Booking, 2)
	errs := make(chan error, 2)
	for _, in := range []BookingInput{first, second} {
		wg.Add(1)
		go func(in BookingInput) {
			defer wg.Done()
			row, _, e := create(in)
			if e != nil {
				errs <- e
			} else {
				results <- row
			}
		}(in)
	}
	wg.Wait()
	close(results)
	close(errs)
	if len(results) != 1 || len(errs) != 1 {
		t.Fatalf("last slot: successes=%d errors=%d", len(results), len(errs))
	}
	booking := <-results
	winningInput := first
	if booking.OriginalPatientID == second.PatientID {
		winningInput = second
	}
	replay, replayed, e := create(winningInput)
	must(e)
	if !replayed || replay.ID != booking.ID {
		t.Fatal("exact booking replay changed identity")
	}
	changed := winningInput
	changed.Priority = "priority"
	changed.PriorityReason = "Changed original request payload"
	if _, _, e = create(changed); e == nil {
		t.Fatal("changed idempotency payload accepted")
	}
	var usesBefore int64
	must(db.Table("mpi.reference_uses").Where("facility_id=?", fac).Count(&usesBefore).Error)
	// Caller-side failure after all writes must undo MPI, booking, revisions,
	// requests and audit. Capacity is increased on a different session first.
	extra := makeSchedule("SYN_WF_EXTRA", clock.Add(30*time.Minute), clock.Add(50*time.Minute), 5)
	rollbackInput := input(patients[2], extra)
	injected := errors.New("injected domain commit failure")
	_, _, _, e = s.workflowOperation(ctx, p, "booking.create", rollbackInput.IdempotencyKey, rollbackInput, 201, func(tx *gorm.DB) (any, error) {
		_, e := s.createBooking(ctx, tx, p, rollbackInput, "test")
		if e != nil {
			return nil, e
		}
		return nil, injected
	})
	if !errors.Is(e, injected) {
		t.Fatal("injected rollback did not propagate")
	}
	var after int64
	must(db.Table("mpi.reference_uses").Where("facility_id=?", fac).Count(&after).Error)
	if after != usesBefore {
		t.Fatal("MPI reference-use committed on failure")
	}
	must(db.Model(&Booking{}).Where("facility_id=? AND original_patient_id=?", fac, patients[2]).Count(&after).Error)
	if after != 0 {
		t.Fatal("booking committed after injected failure")
	}
	must(db.Model(&workflowRequest{}).Where("facility_id=? AND request_key=?", fac, rollbackInput.IdempotencyKey).Count(&after).Error)
	if after != 0 {
		t.Fatal("request committed after injected failure")
	}
	// A merged alias of an existing active patient cannot bypass duplicate checks.
	alias := patients[3]
	must(db.Exec(`UPDATE mpi.patients SET status='merged',merged_into=?,version=version+1 WHERE id=?`, booking.OriginalPatientID, alias).Error)
	if _, _, e = create(input(alias, extra)); e == nil {
		t.Fatal("merged alias bypassed same-day doctor/clinic duplicate guard")
	}
	if _, _, e = create(BookingInput{IdempotencyKey: id(), ScheduleID: extra.ID, PatientID: patients[4], ExpectedPatientVersion: 2, IdentityConfirmed: true, Referral: Referral{Kind: "self"}, Priority: "normal"}); e == nil {
		t.Fatal("stale patient version accepted")
	}
	// Arrival is recorded once, by the server clock, before check-in (I2).
	arrive := func(v int64) (Booking, error) {
		var out Booking
		e := db.Transaction(func(tx *gorm.DB) error {
			var e error
			out, e = s.arriveBooking(ctx, tx, p, booking.ID, MutationInput{Version: v}, "test")
			return e
		})
		return out, e
	}
	if _, e = arrive(booking.Version + 1); e == nil {
		t.Fatal("stale booking version recorded an arrival")
	}
	arrived, e := arrive(booking.Version)
	must(e)
	if arrived.ArrivedAt == nil || !arrived.ArrivedAt.Equal(clock) || arrived.ArrivedBy == nil || *arrived.ArrivedBy != actor || arrived.Status != booking.Status {
		t.Fatalf("arrival wrong: %+v", arrived)
	}
	if _, e = arrive(arrived.Version); e == nil {
		t.Fatal("arrival recorded twice")
	}
	if e = db.Exec(`UPDATE frontdesk.bookings SET arrived_at=arrived_at - interval '1 hour' WHERE id=?`, booking.ID).Error; e == nil {
		t.Fatal("recorded arrival was editable")
	}
	booking = arrived
	arrivedAt := clock
	clock = clock.Add(5 * time.Minute)
	// Wrong-patient and unconfirmed identity must rollback even after MPI binding.
	bad := CheckinInput{Version: booking.Version, IdempotencyKey: id(), PatientID: patients[5], ExpectedPatientVersion: 1, IdentityConfirmed: true}
	_, _, _, e = s.workflowOperation(ctx, p, "booking."+booking.ID+".check-in", bad.IdempotencyKey, bad, 201, func(tx *gorm.DB) (any, error) { return s.checkin(ctx, tx, p, booking.ID, bad, "test") })
	if e == nil {
		t.Fatal("wrong patient check-in accepted")
	}
	check := bad
	check.PatientID = booking.OriginalPatientID
	check.IdempotencyKey = id()
	var enc Encounter
	for attempt := 0; attempt < 4; attempt++ {
		body, _, replay, e := s.workflowOperation(ctx, p, "booking."+booking.ID+".check-in", check.IdempotencyKey, check, 201, func(tx *gorm.DB) (any, error) { return s.checkin(ctx, tx, p, booking.ID, check, "test") })
		must(e)
		var row Encounter
		must(json.Unmarshal(body, &row))
		if attempt == 0 {
			enc = row
			if replay {
				t.Fatal("first check-in replayed")
			}
		} else if !replay || row.ID != enc.ID {
			t.Fatal("check-in replay produced another encounter")
		}
	}
	var count int64
	must(db.Model(&Encounter{}).Where("facility_id=? AND booking_id=?", fac, booking.ID).Count(&count).Error)
	if count != 1 {
		t.Fatal("encounter duplicated")
	}
	if enc.ClinicalStatus != "not_documented" || enc.FinancialStatus != "not_invoiced" {
		t.Fatal("registration claimed clinical or financial completion")
	}
	t.Run("chief_complaint_revisions_from_active_master_A4", func(t *testing.T) {
		reviewer, entry := id(), id()
		must(db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,'Synthetic Complaint Reviewer','unused-test-password','admin',?,?)`, reviewer, reviewer+"@example.test", fac, unit).Error)
		must(db.Exec(`INSERT INTO master.catalog_entries(id,lineage_id,facility_id,kind,code,name,code_system,code_version,effective_from,mapping,status,created_by,reviewed_by)
			VALUES(?,?,?,'complaint','SYN_DEMAM','Demam sintetis','aluraya-keluhan','1',current_date-3,'{"snomed":{"system":"http://snomed.info/sct","code":"386661006","display":"Fever"}}'::jsonb,'active',?,?)`, entry, entry, fac, actor, reviewer).Error)
		record := func(in ComplaintInput) (ChiefComplaint, error) {
			var out ChiefComplaint
			e := db.Transaction(func(tx *gorm.DB) error {
				var e error
				out, e = s.recordComplaint(ctx, tx, p, enc.ID, in, "test")
				return e
			})
			return out, e
		}
		for _, bad := range []ComplaintInput{{}, {Codes: []string{"TIDAK_ADA"}}, {Note: strings.Repeat("x", 501)}} {
			if _, e := record(bad); e == nil {
				t.Fatalf("invalid complaint accepted: %+v", bad)
			}
		}
		first, e := record(ComplaintInput{Codes: []string{"syn_demam", "SYN_DEMAM"}, Note: "  sejak 2 hari  "})
		must(e)
		if first.Revision != 1 || len(first.Items) != 1 || first.Items[0].Name != "Demam sintetis" || first.Items[0].SNOMEDCode != "386661006" || first.Note != "sejak 2 hari" {
			t.Fatalf("complaint snapshot wrong: %+v", first)
		}
		second, e := record(ComplaintInput{Note: "Batuk"})
		must(e)
		latest, e := LatestComplaints(ctx, db, fac, []string{enc.ID})
		must(e)
		if second.Revision != 2 || latest[enc.ID].Revision != 2 || latest[enc.ID].Note != "Batuk" {
			t.Fatalf("latest revision wrong: %+v", latest)
		}
		if e := db.Exec("UPDATE frontdesk.chief_complaints SET note='diubah' WHERE id=?", first.ID).Error; e == nil {
			t.Fatal("runtime role could rewrite a complaint revision")
		}
		var audits int64
		must(db.Raw("SELECT count(*) FROM audit.events WHERE object_id=? AND action='frontdesk.chief_complaint.recorded'", enc.ID).Scan(&audits).Error)
		if audits != 2 {
			t.Fatalf("complaint audit events: %d", audits)
		}
	})
	if _, e = s.LookupEncounter(ctx, db, fac, enc.ID); e == nil {
		t.Fatal("encounter read reference accepted nontransaction DB")
	}
	must(db.Transaction(func(tx *gorm.DB) error {
		ref, e := s.LookupEncounter(ctx, tx, fac, enc.ID)
		if e != nil {
			return e
		}
		if ref.CanonicalPatientID != enc.CanonicalPatientID || ref.DoctorStaffID != doctor || ref.DoctorUserID != actor {
			return errors.New("incorrect encounter reference")
		}
		body, e := json.Marshal(ref)
		if e != nil {
			return e
		}
		if strings.Contains(string(body), "Synthetic Workflow Patient") || strings.Contains(string(body), "patient_snapshot") || strings.Contains(string(body), "referral") {
			return errors.New("encounter boundary leaked private snapshots")
		}
		return nil
	}))
	if e = db.Transaction(func(tx *gorm.DB) error { _, e := s.LookupEncounter(ctx, tx, id(), enc.ID); return e }); e == nil {
		t.Fatal("foreign encounter reference accepted")
	}
	var ticket QueueTicket
	must(db.Where("facility_id=? AND encounter_id=? AND stage='registration'", fac, enc.ID).Take(&ticket).Error)
	if e = db.Transaction(func(tx *gorm.DB) error {
		_, e := s.transitionQueue(ctx, tx, p, ticket.ID, MutationInput{Version: ticket.Version}, "finish", "test")
		return e
	}); e == nil {
		t.Fatal("queue finish before serving accepted")
	}
	for _, stage := range []string{"registration", "clinic", "doctor"} {
		ticket = QueueTicket{}
		must(db.Where("facility_id=? AND encounter_id=? AND stage=?", fac, enc.ID, stage).Take(&ticket).Error)
		actions := []string{"call", "start", "finish"}
		if stage == "clinic" {
			actions = []string{"call", "skip", "call", "start", "finish"}
		}
		for _, action := range actions {
			clock = clock.Add(time.Minute)
			must(db.Transaction(func(tx *gorm.DB) error {
				if e := fdLockFacility(ctx, tx, fac); e != nil {
					return e
				}
				next, e := s.transitionQueue(ctx, tx, p, ticket.ID, MutationInput{Version: ticket.Version, Reason: "Synthetic patient did not answer the call"}, action, "test")
				ticket = next
				return e
			}))
		}
	}
	must(db.Model(&QueueTicket{}).Where("facility_id=? AND encounter_id=?", fac, enc.ID).Count(&count).Error)
	if count != 3 {
		t.Fatal("queue stage duplicated or missing")
	}
	times, e := s.readVisitTimes(ctx, db, fac, []string{enc.ID})
	must(e)
	at := func(minutes int) time.Time { return arrivedAt.Add(time.Duration(minutes) * time.Minute) }
	got := times[enc.ID]
	for name, pair := range map[string][2]time.Time{
		"arrived": {*got.ArrivedAt, at(0)}, "registered": {*got.RegisteredAt, at(5)}, "desk called": {*got.DeskCalledAt, at(6)},
		// Called at 9, skipped at 10, called again at 11: the first call counts.
		"nurse first call": {*got.NurseCalledAt, at(9)}, "nurse start": {*got.NurseStartedAt, at(12)}, "doctor finished": {*got.DoctorFinishedAt, at(16)},
	} {
		if !pair[0].Equal(pair[1]) {
			t.Fatalf("%s: got %s want %s", name, pair[0], pair[1])
		}
	}
	today := wfDate(clock)
	board, e := s.OutpatientBoard(ctx, fac, actor, boardFilter{Date: today, Payer: "all", Scope: "all"})
	must(e)
	seen := false
	for _, d := range board["doctors"].([]BoardDoctor) {
		for _, b := range d.Bookings {
			if b.ID == booking.ID {
				seen = b.ArrivedAt != nil && b.Version == booking.Version+1 && b.Wait == nil
			}
		}
	}
	if !seen {
		t.Fatal("board arrival, version or wait of a finished visit is wrong")
	}
	report, e := s.OutpatientReport(ctx, db, fac, today, today)
	must(e)
	if c := report.Totals; c.Visits != 1 || c.Finished != 1 || c.Incomplete != 0 || len(report.Units) != 1 || len(report.Doctors) != 1 || report.Payers[0].Name != "Umum / pribadi" {
		t.Fatalf("report counts: %+v", report)
	}
	if w := report.Waits[1]; w.Key != "nurse" || w.Count != 1 || *w.Average != 1 {
		t.Fatalf("nurse wait uses the first call: %+v", w)
	}
	if raw, _ := json.Marshal(report); strings.Contains(string(raw), "Synthetic Workflow Patient") || strings.Contains(string(raw), booking.OriginalPatientID) {
		t.Fatal("report exposed a patient")
	}
	if other, e := s.OutpatientReport(ctx, db, id(), today, today); e != nil || other.Totals.Bookings != 0 {
		t.Fatalf("foreign facility report: %+v %v", other.Totals, e)
	}
	must(db.Exec(`UPDATE frontdesk.encounters SET administrative_status='completed',version=version+1 WHERE id=?`, enc.ID).Error)
	if e = db.Transaction(func(tx *gorm.DB) error {
		_, e := s.transitionQueue(ctx, tx, p, ticket.ID, MutationInput{Version: ticket.Version}, "call", "test")
		return e
	}); e == nil {
		t.Fatal("queue changed after encounter completion")
	}
	// Runtime persistence must keep encounter origin and immutable evidence intact.
	if e = db.Exec(`UPDATE frontdesk.encounters SET original_patient_id=? WHERE id=?`, patients[5], enc.ID).Error; e == nil {
		t.Fatal("encounter source guard allowed identity replacement")
	}
	if e = db.Exec(`UPDATE frontdesk.booking_revisions SET action='tampered' WHERE booking_id=?`, booking.ID).Error; e == nil {
		t.Fatal("booking history was mutable")
	}
	if _, e = s.verificationValue(VerificationInput{Status: "verified", Source: "invented_api"}); e == nil {
		t.Fatal("unconfigured adapter claimed verified")
	}
	value, e := s.verificationValue(VerificationInput{Status: "manual", Source: "Local document", Reference: "Synthetic record"})
	must(e)
	if value.AdapterStatus != "unconfigured" {
		t.Fatal("manual verification implied adapter success")
	}
	absent, _, e := create(input(patients[6], extra))
	must(e)
	noShow := MutationInput{Version: absent.Version, IdempotencyKey: id(), Reason: "Synthetic patient absent after published session ended"}
	markNoShow := func(tx *gorm.DB) (any, error) {
		return s.transitionBooking(ctx, tx, p, absent.ID, noShow, "no-show", "test")
	}
	if _, _, _, e = s.workflowOperation(ctx, p, "booking."+absent.ID+".no-show", noShow.IdempotencyKey, noShow, 200, markNoShow); e == nil {
		t.Fatal("no-show before session end accepted")
	}
	clock = extra.EndsAt.Add(time.Second)
	data, _, replayed, e := s.workflowOperation(ctx, p, "booking."+absent.ID+".no-show", noShow.IdempotencyKey, noShow, 200, markNoShow)
	must(e)
	if replayed {
		t.Fatal("failed earlier no-show persisted an idempotency result")
	}
	var noShowBooking Booking
	must(json.Unmarshal(data, &noShowBooking))
	if noShowBooking.Status != "no_show" || noShowBooking.Version != absent.Version+1 {
		t.Fatal("no-show after end did not transition exactly once")
	}
	must(db.Transaction(func(tx *gorm.DB) error {
		reserved, e := s.workflowReservedCount(ctx, tx, fac, extra.ID)
		if e != nil {
			return e
		}
		if reserved != 0 {
			return errors.New("no-show did not release reserved quota")
		}
		return nil
	}))
	data, _, replayed, e = s.workflowOperation(ctx, p, "booking."+absent.ID+".no-show", noShow.IdempotencyKey, noShow, 200, markNoShow)
	must(e)
	if !replayed {
		t.Fatal("no-show exact retry did not replay")
	}
	// Later MPI merges must keep old visit ownership/snapshots unchanged while
	// the patient workspace can still find those records from the new canonical.
	newCanonical := patients[7]
	must(db.Exec(`UPDATE mpi.patients SET status='merged',merged_into=?,version=version+1 WHERE id=?`, newCanonical, booking.OriginalPatientID).Error)
	for _, lookup := range []string{newCanonical, alias, booking.OriginalPatientID} {
		visits := []Encounter{}
		req := httptest.NewRequest("GET", "/api/v1/frontdesk/encounters", nil)
		must(s.workflowList(ctx, fac, lookup, req, "encounter", 100, 0, &visits))
		if len(visits) != 1 || visits[0].ID != enc.ID || visits[0].CanonicalPatientID != booking.OriginalPatientID {
			t.Fatal("post-merge encounter workspace lost immutable original reference")
		}
		bookings := []Booking{}
		must(s.workflowList(ctx, fac, lookup, req, "booking", 100, 0, &bookings))
		if len(bookings) != 1 || bookings[0].ID != booking.ID {
			t.Fatal("post-merge booking workspace missed historical alias")
		}
	}
	visits := []Encounter{}
	if e = s.workflowList(ctx, id(), newCanonical, httptest.NewRequest("GET", "/", nil), "encounter", 100, 0, &visits); e == nil {
		t.Fatal("foreign patient group search accepted")
	}
	// Independent synthetic registrations from an earlier service day. Both
	// publish through the same Frontdesk reads used by the staffed visit page.
	clock = clock.AddDate(0, 0, -1)
	integrationSession := makeSchedule("SYN_WF_I01", clock.Add(time.Minute), clock.Add(20*time.Minute), 5)
	newVisit := func(patientID string) Encounter {
		t.Helper()
		b, _, err := create(input(patientID, integrationSession))
		must(err)
		var visit Encounter
		must(db.Transaction(func(tx *gorm.DB) error {
			if err := fdLockFacility(ctx, tx, fac); err != nil {
				return err
			}
			var err error
			visit, err = s.checkin(ctx, tx, p, b.ID, CheckinInput{Version: b.Version, PatientID: patientID, ExpectedPatientVersion: 1, IdentityConfirmed: true}, "test")
			return err
		}))
		return visit
	}
	testSandboxPublication(t, s, p, newVisit(patients[2]), newVisit(patients[4]))
	testEncounterRoundTrip(t, s, p, newVisit(patients[5]))
	testSandboxProgress(t, s, p, newVisit(patients[6]))
}
