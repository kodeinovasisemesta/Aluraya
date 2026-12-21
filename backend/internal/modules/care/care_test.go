package care

import (
	careapi "aluraya/backend/internal/modules/care/api"
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	governanceapi "aluraya/backend/internal/modules/governance/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/modules/mpi"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	supplyapi "aluraya/backend/internal/modules/supply/api"
	"aluraya/backend/internal/platform/worklist"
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

type testEncounters struct {
	ref frontdeskapi.EncounterReference
}

func (v *testEncounters) LookupEncounter(_ context.Context, _ *gorm.DB, facility, id string) (frontdeskapi.EncounterReference, error) {
	if facility != v.ref.FacilityID || id != v.ref.ID {
		return frontdeskapi.EncounterReference{}, gorm.ErrRecordNotFound
	}
	return v.ref, nil
}

type failingReferences struct {
	mpi  *mpi.Service
	fail bool
}

func (v *failingReferences) RecordReferenceUse(ctx context.Context, tx *gorm.DB, f, p, d, k string) error {
	if v.fail {
		return errors.New("synthetic MPI failure")
	}
	return v.mpi.RecordReferenceUse(ctx, tx, f, p, d, k)
}
func TestCarePostgresIntegration(t *testing.T) {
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
	sqlDB, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Microsecond)
	fac, unit, otherUnit, enc, patient, adminID, nurseID, otherID, doctorID, nurseStaff, otherStaff, doctorStaff, templateID, criticalID := newID(), newID(), newID(), newID(), newID(), newID(), newID(), newID(), newID(), newID(), newID(), newID(), newID(), newID()
	for _, a := range []struct{ id, role string }{{adminID, "admin"}, {nurseID, "clinician"}, {otherID, "clinician"}, {doctorID, "clinician"}} {
		must(db.Exec("INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,'Synthetic Care Actor','unused',?,?,?)", a.id, a.id+"@example.test", a.role, fac, unit).Error)
	}
	must(db.Exec("INSERT INTO mpi.patients(id,facility_id,mrn,name,sex,identity_status,identity_kind,verification_source,created_by,updated_by) VALUES(?,?,?,'Synthetic Nursing Patient','unknown','temporary','unknown','unknown',?,?)", patient, fac, patient, adminID, adminID).Error)
	must(db.Exec("INSERT INTO frontdesk.encounters(id,facility_id,original_patient_id,canonical_patient_id,unit_id,doctor_staff_id,service_date,patient_snapshot,schedule_snapshot,coverage_snapshot,referral,verification,administrative_status,clinical_status,financial_status,version,registered_by,updated_by,registered_at,updated_at,encounter_kind) VALUES(?,?,?,?,?,?,'2026-12-01','{}','{}','{}','{}','{}','registered','not_documented','not_invoiced',1,?,?,?,?,'emergency')", enc, fac, patient, patient, unit, doctorStaff, adminID, adminID, now.Add(-2*time.Hour), now).Error)
	encounters := &testEncounters{frontdeskapi.EncounterReference{ID: enc, FacilityID: fac, EncounterKind: "emergency", OriginalPatientID: patient, CanonicalPatientID: patient, UnitID: unit, DoctorStaffID: doctorStaff, DoctorUserID: doctorID, ActionCode: "SYN_CARE", AdministrativeStatus: "registered", Version: 1, RegisteredAt: now.Add(-2 * time.Hour)}}
	mpiSvc := mpi.New(db)
	refs := &failingReferences{mpi: mpiSvc}
	nurseActive := true
	authorize := func(_ context.Context, tx *gorm.DB, f, actor, staff, un, action string, at time.Time) (json.RawMessage, error) {
		if tx == nil || !nurseActive || f != fac || un != unit && un != otherUnit || action != "SYN_CARE" || !((actor == nurseID && staff == nurseStaff) || (actor == otherID && staff == otherStaff)) {
			return nil, errors.New("synthetic nurse qualification denied")
		}
		return raw(map[string]any{"profession": "nurse", "id": staff, "user_id": actor, "unit_id": un}), nil
	}
	source := raw(map[string]any{"id": templateID, "content_hash": strings.Repeat("a", 64), "content_type": "application/json", "body": `{"purpose":"clinical_pathway","tasks":[{"code":"SYN_OBSERVE","title":"Synthetic observation","target":"RS protocol"}]}`})
	criticalVersion := int64(1)
	svc := New(db, Ports{Encounters: encounters, MPIIdentitySnapshots: mpiSvc, MPIReferences: refs, AuthorizeNurse: authorize, AuthorizeDoctor: func(_ context.Context, _ *gorm.DB, f, actor, staff, un, action string, _ time.Time) (json.RawMessage, error) {
		if f != fac || actor != doctorID || staff != doctorStaff {
			return nil, errors.New("doctor denied")
		}
		return raw(map[string]any{"profession": "doctor"}), nil
	}, ResolveTemplate: func(_ context.Context, _ *gorm.DB, f, id string) (json.RawMessage, error) {
		if f == fac && id == synthInstrumentID {
			body := strings.Replace(synthInstrumentBody, `"source":`, `"settings":["emergency"],"source":`, 1)
			return raw(map[string]any{"id": id, "title": "Instrumen sintetis", "content_hash": synthHash, "content_type": "application/json", "body": body}), nil
		}
		if f != fac || id != templateID {
			return nil, gorm.ErrRecordNotFound
		}
		return source, nil
	}, SnapshotOrders: func(context.Context, *gorm.DB, string, string) (json.RawMessage, error) {
		return raw(map[string]any{"items": []any{}, "count": 0, "complete": true, "source": "emr.orders"}), nil
	}, LookupCritical: func(_ context.Context, _ *gorm.DB, f, id string) (json.RawMessage, error) {
		if f != fac || id != criticalID {
			return nil, gorm.ErrRecordNotFound
		}
		return raw(map[string]any{"id": id, "encounter_id": enc, "version": criticalVersion, "occurred_at": now.Add(-time.Minute), "status": "received", "summary": "Synthetic critical source"}), nil
	}})
	svc.now = func() time.Time { return now }
	admin := identityapi.Principal{ID: adminID, FacilityID: fac, UnitID: unit, Role: "admin"}
	nurse := identityapi.Principal{ID: nurseID, FacilityID: fac, UnitID: unit, Role: "clinician"}
	other := identityapi.Principal{ID: otherID, FacilityID: fac, UnitID: unit, Role: "clinician"}
	doctor := identityapi.Principal{ID: doctorID, FacilityID: fac, UnitID: unit, Role: "clinician"}
	action := func(version int64) Action {
		return Action{IdempotencyKey: newID(), Version: version, Reason: "Synthetic Care verification; no real clinical instruction", EvidenceRef: "SYN_CARE_PRIVATE_EVIDENCE", PatientID: patient, PatientVersion: 1, EncounterVersion: encounters.ref.Version, IdentityConfirmed: true}
	}
	assign := func(actor identityapi.Principal) Assignment {
		staff := nurseStaff
		if actor.ID == otherID {
			staff = otherStaff
		}
		data, _, e := svc.CreateAssignment(ctx, admin, AssignmentInput{Action: action(0), UserID: actor.ID, StaffID: staff, UnitID: unit, ActionCode: "SYN_CARE", ShiftStart: now.Add(-time.Minute), ShiftEnd: now.Add(time.Hour)})
		must(e)
		var out struct{ Item Assignment }
		must(json.Unmarshal(data, &out))
		return out.Item
	}
	resolve := func(p identityapi.Principal) error {
		return db.Transaction(func(tx *gorm.DB) error { _, e := svc.ResolveContext(ctx, tx, p, enc); return e })
	}
	var assignment Assignment
	var final Note
	t.Run("actual_IAM_MPI_current_assignment_and_qualified_DPJP_are_required", func(t *testing.T) {
		if resolve(admin) == nil || resolve(nurse) == nil {
			t.Fatal("role alone opened clinical Care")
		}
		if units, e := DutyUnits(ctx, db, fac, nurse.ID, now); e != nil || len(units) != 0 {
			t.Fatalf("duty units before assignment: %v %v", units, e)
		}
		assignment = assign(nurse)
		if units, e := DutyUnits(ctx, db, fac, nurse.ID, now); e != nil || len(units) != 1 || units[0].ID != unit {
			t.Fatalf("nurse board duty units (A3): %v %v", units, e)
		}
		if units, e := DutyUnits(ctx, db, fac, nurse.ID, now.Add(2*time.Hour)); e != nil || len(units) != 0 {
			t.Fatalf("duty after shift end: %v %v", units, e)
		}
		must(resolve(nurse))
		must(resolve(doctor))
		bad := action(0)
		bad.PatientVersion = 2
		if _, _, e := svc.CreateNote(ctx, nurse, enc, NoteInput{Action: bad, Kind: "observation", Title: "Synthetic observation", Text: "Synthetic protected Care source", EventAt: now}); e == nil {
			t.Fatal("stale identity accepted")
		}
	})
	t.Run("parallel_note_retry_one_effect_final_hash_immutable_addendum_and_owner_rollback", func(t *testing.T) {
		in := NoteInput{Action: action(0), Kind: "observation", Title: "Synthetic observation", Text: "Synthetic protected Care source", EventAt: now}
		type outcome struct {
			data json.RawMessage
			e    error
		}
		out := make(chan outcome, 3)
		var wg sync.WaitGroup
		for n := 0; n < 3; n++ {
			wg.Add(1)
			go func() { defer wg.Done(); d, _, e := svc.CreateNote(ctx, nurse, enc, in); out <- outcome{d, e} }()
		}
		wg.Wait()
		close(out)
		noteID := ""
		for o := range out {
			must(o.e)
			var v struct{ Item Note }
			must(json.Unmarshal(o.data, &v))
			if noteID != "" && noteID != v.Item.ID {
				t.Fatal("parallel retry duplicated note")
			}
			noteID = v.Item.ID
		}
		changed := in
		changed.Text = "Different synthetic payload"
		if _, _, e := svc.CreateNote(ctx, nurse, enc, changed); e == nil {
			t.Fatal("key conflict accepted")
		}
		data, _, e := svc.FinalizeNote(ctx, nurse, noteID, action(1))
		must(e)
		var v struct{ Item Note }
		must(json.Unmarshal(data, &v))
		final = v.Item
		// Facility scope is intentionally omitted from public JSON; verify the persisted source.
		must(db.Where("id=? AND facility_id=?", final.ID, fac).Take(&final).Error)
		if final.SHA256 != noteHash(final) || final.Status != "final" {
			t.Fatal("final hash invalid")
		}
		data, _, e = svc.Addendum(ctx, nurse, final.ID, AddendumInput{Action: action(2), Text: "Synthetic addendum preserving original event", EventAt: now})
		must(e)
		var after Note
		must(db.Where("id=?", final.ID).Take(&after).Error)
		if after.SHA256 != final.SHA256 || after.Text != final.Text {
			t.Fatal("addendum changed final")
		}
		var before, afterCount int64
		must(db.Model(&Note{}).Where("facility_id=?", fac).Count(&before).Error)
		refs.fail = true
		_, _, e = svc.CreateNote(ctx, nurse, enc, NoteInput{Action: action(0), Kind: "care_note", Title: "Rollback source", Text: "Synthetic failure source", EventAt: now})
		refs.fail = false
		if e == nil {
			t.Fatal("owner failure swallowed")
		}
		must(db.Model(&Note{}).Where("facility_id=?", fac).Count(&afterCount).Error)
		if before != afterCount {
			t.Fatal("owner failure persisted note")
		}
	})
	pendingAssessments := func() worklist.List {
		var list worklist.List
		reader := nurse
		reader.Permissions = []string{"care.read", "care.write"}
		must(db.Transaction(func(tx *gorm.DB) error { return svc.AssessmentTasks(tx, reader, now, &list) }))
		return list
	}
	t.Run("open_emergency_episode_without_final_assessment_is_a_nurse_task", func(t *testing.T) {
		if got := pendingAssessments(); len(got) != 0 {
			t.Fatalf("task listed before the episode exists: %+v", got)
		}
		must(db.Exec(`INSERT INTO frontdesk.episodes(id,facility_id,kind,original_patient_id,canonical_patient_id,patient_snapshot,unit_id,doctor_staff_id,doctor_user_id,action_code,doctor_snapshot,status,administrative_status,location_effective_at,version,registered_at,created_by,updated_by,created_at,updated_at)
			VALUES(?,?,'emergency',?,?,'{}',?,?,?,'SYN_CARE','{}','active','registered',?,1,?,?,?,?,?)`, enc, fac, patient, patient, unit, doctorStaff, doctorID, now.Add(-2*time.Hour), now.Add(-2*time.Hour), adminID, adminID, now, now).Error)
		got := pendingAssessments()
		if len(got) != 1 || got[0].Key != "assessment" || got[0].TargetID != enc || got[0].Count != 1 {
			t.Fatalf("open emergency episode not listed: %+v", got)
		}
	})
	t.Run("emergency_structured_assessment_is_separate_from_triage", func(t *testing.T) {
		assessment := func() *NursingAssessment {
			return &NursingAssessment{ComplaintOptions: []string{"Nyeri dada"}, Vitals: []AssessmentVital{}, Allergy: AssessmentAllergy{Status: "unknown", Source: "Synthetic family"}}
		}
		d, _, e := svc.CreateNote(ctx, nurse, enc, NoteInput{Action: action(0), Kind: "assessment", Title: "Synthetic emergency assessment", Text: "Synthetic emergency assessment", EventAt: now, Assessment: assessment()})
		must(e)
		var v struct{ Item Note }
		must(json.Unmarshal(d, &v))
		if v.Item.Assessment == nil || v.Item.Assessment.Complaint != "Nyeri dada" || v.Item.Triage != nil {
			t.Fatalf("emergency assessment not stored as its own note: %+v", v.Item.Assessment)
		}
		combined := NoteInput{Action: action(0), Kind: "assessment", Title: "Synthetic combined", Text: "Synthetic combined", EventAt: now, Assessment: assessment(), Triage: &NurseTriage{}}
		if _, _, e := svc.CreateNote(ctx, nurse, enc, combined); e == nil {
			t.Fatal("triage and assessment accepted in one note")
		}
		if len(pendingAssessments()) != 1 {
			t.Fatal("a draft assessment must not clear the task")
		}
		_, _, e = svc.FinalizeNote(ctx, nurse, v.Item.ID, action(1))
		must(e)
		if got := pendingAssessments(); len(got) != 0 {
			t.Fatalf("task still listed after final assessment: %+v", got)
		}
	})
	t.Run("rescreening_is_an_observation_note_scored_by_server_and_locked_when_final", func(t *testing.T) {
		screening := func(q1, q2 string) *NoteScreening {
			return &NoteScreening{AssessmentScreening: AssessmentScreening{InstrumentDocumentID: synthInstrumentID, InstrumentHash: synthHash, Answers: []governanceapi.ScreeningAnswer{{ItemCode: "Q1", OptionCode: q1}, {ItemCode: "Q2", OptionCode: q2}}}}
		}
		in := func(kind string, sc *NoteScreening) NoteInput {
			return NoteInput{Action: action(0), Kind: kind, Title: "Skrining ulang sintetis", Text: "Skrining ulang sintetis", EventAt: now, Screening: sc}
		}
		d, _, e := svc.CreateNote(ctx, nurse, enc, in("observation", screening("B", "B")))
		must(e)
		var v struct{ Item Note }
		must(json.Unmarshal(d, &v))
		r := v.Item.Screening
		if r == nil || r.Result == nil || r.Result.Total != 5 || r.Result.BandCode != "HIGH" || r.InstrumentTitle != "Instrumen sintetis" || r.RecordedByName != "Synthetic Care Actor" {
			t.Fatalf("server did not score the re-screening: %+v", r)
		}
		forged := screening("A", "A")
		forged.Result = &governanceapi.ScreeningResult{Total: 0, BandCode: "LOW"}
		for name, bad := range map[string]NoteInput{
			"wrong kind":    in("care_note", screening("A", "A")),
			"client result": in("observation", forged),
			"with assessment": func() NoteInput {
				x := in("observation", screening("A", "A"))
				x.Assessment = &NursingAssessment{}
				return x
			}(),
			"incomplete answers": in("observation", &NoteScreening{AssessmentScreening: AssessmentScreening{InstrumentDocumentID: synthInstrumentID, InstrumentHash: synthHash, Answers: []governanceapi.ScreeningAnswer{{ItemCode: "Q1", OptionCode: "A"}}}}),
			"stale hash":         in("observation", &NoteScreening{AssessmentScreening: AssessmentScreening{InstrumentDocumentID: synthInstrumentID, InstrumentHash: strings.Repeat("b", 64), Answers: screening("A", "A").Answers}}),
		} {
			if _, _, e := svc.CreateNote(ctx, nurse, enc, bad); e == nil {
				t.Fatalf("%s accepted", name)
			}
		}
		if _, _, e := svc.CreateNote(ctx, doctor, enc, in("observation", screening("A", "A"))); e == nil {
			t.Fatal("doctor recorded a nursing re-screening")
		}
		err := db.Exec(`INSERT INTO care.notes SELECT (jsonb_populate_record(NULL::care.notes, to_jsonb(n) || jsonb_build_object('id', ?::text, 'kind', 'care_note'))).* FROM care.notes n WHERE n.id=?`, newID(), v.Item.ID).Error
		if err == nil || !strings.Contains(err.Error(), "care_note_screening_object") {
			t.Fatalf("database accepted a screening outside an observation note: %v", err)
		}
		d, _, e = svc.FinalizeNote(ctx, nurse, v.Item.ID, action(1))
		must(e)
		if e := db.Exec(`UPDATE care.notes SET screening=jsonb_set(screening,'{result,total}','0'), version=version+1 WHERE id=?`, v.Item.ID).Error; e == nil {
			t.Fatal("final re-screening score changed")
		}
	})
	t.Run("late_and_future_events_are_explicit_and_finalization_author_only", func(t *testing.T) {
		if _, _, e := svc.CreateNote(ctx, nurse, enc, NoteInput{Action: action(0), Kind: "care_note", Title: "Synthetic late", Text: "Synthetic late source", EventAt: now.Add(-90 * time.Minute)}); e == nil {
			t.Fatal("late event lost provenance")
		}
		if _, _, e := svc.CreateNote(ctx, nurse, enc, NoteInput{Action: action(0), Kind: "care_note", Title: "Synthetic future", Text: "Synthetic future source", EventAt: now.Add(time.Minute)}); e == nil {
			t.Fatal("future event accepted")
		}
		assign(other)
		if _, _, e := svc.Addendum(ctx, other, final.ID, AddendumInput{Action: action(2), Text: "Unauthorized other actor addendum", EventAt: now}); e == nil {
			t.Fatal("other author addendum accepted")
		}
	})
	t.Run("handover_source_and_independent_target_acknowledgement_are_distinct", func(t *testing.T) {
		in := HandoverInput{Action: action(0), TargetUserID: otherID, TargetStaffID: otherStaff, TargetUnitID: unit, TargetActionCode: "SYN_CARE", Summary: "Synthetic problem and shift summary", ActiveOrdersText: "Reviewed actual owner order snapshot", EventAt: now}
		data, _, e := svc.SendHandover(ctx, nurse, enc, in)
		must(e)
		var out struct{ Item Handover }
		must(json.Unmarshal(data, &out))
		if out.Item.Status != "sent" || out.Item.AcknowledgedAt != nil {
			t.Fatal("send fabricated receipt")
		}
		if _, _, e = svc.AcknowledgeHandover(ctx, nurse, out.Item.ID, EventInput{Action: action(1), EventAt: now}); e == nil {
			t.Fatal("sender acknowledged target")
		}
		data, _, e = svc.AcknowledgeHandover(ctx, other, out.Item.ID, EventInput{Action: action(1), EventAt: now})
		must(e)
		must(json.Unmarshal(data, &out))
		if out.Item.Status != "acknowledged" || out.Item.AcknowledgedBy == nil || *out.Item.AcknowledgedBy != otherID {
			t.Fatal("target ack missing")
		}
	})
	t.Run("published_pathway_actual_final_evidence_and_explicit_evaluation", func(t *testing.T) {
		data, _, e := svc.ApplyPlan(ctx, nurse, enc, PlanInput{Action: action(0), TemplateID: templateID, TemplateHash: strings.Repeat("a", 64), Title: "Synthetic nursing pathway"})
		must(e)
		var plan struct {
			Item  Plan
			Tasks []Task
		}
		must(json.Unmarshal(data, &plan))
		if len(plan.Tasks) != 1 || plan.Tasks[0].Status != "pending" {
			t.Fatal("pathway auto completed")
		}
		if _, _, e = svc.RecordTask(ctx, nurse, plan.Tasks[0].ID, TaskInput{Action: action(1), Status: "completed", Text: "Synthetic actual completion source", EventAt: now}); e == nil {
			t.Fatal("completion lacked actual evidence")
		}
		_, _, e = svc.RecordTask(ctx, nurse, plan.Tasks[0].ID, TaskInput{Action: action(1), Status: "completed", Text: "Synthetic actual completion source", EvidenceNoteID: &final.ID, EventAt: now})
		must(e)
		data, _, e = svc.CreateNote(ctx, nurse, enc, NoteInput{Action: action(0), Kind: "evaluation", Title: "Synthetic evaluation", Text: "Synthetic actual evaluated plan source", EventAt: now})
		must(e)
		var note struct{ Item Note }
		must(json.Unmarshal(data, &note))
		data, _, e = svc.FinalizeNote(ctx, nurse, note.Item.ID, action(1))
		must(e)
		must(json.Unmarshal(data, &note))
		data, _, e = svc.EvaluatePlan(ctx, nurse, plan.Item.ID, EvaluationInput{Action: action(1), Complete: true, Text: "Synthetic plan evaluation after actual task record", EvidenceNoteID: &note.Item.ID, EventAt: now})
		must(e)
		must(json.Unmarshal(data, &plan))
		if plan.Item.Status != "completed" {
			t.Fatal("explicit plan closure absent")
		}
	})
	t.Run("Care_critical_receipt_does_not_fabricate_doctor_ack_and_versions_guarded", func(t *testing.T) {
		base := CriticalInput{Action: action(0), SourceID: criticalID, SourceVersion: 1, ActionCode: "acknowledged", Text: "Synthetic nurse receipt review", EventAt: now}
		if _, _, e := svc.RecordCritical(ctx, nurse, enc, base); e == nil {
			t.Fatal("acknowledged before receipt")
		}
		base.ActionCode = "received"
		base.Action = action(0)
		_, _, e := svc.RecordCritical(ctx, nurse, enc, base)
		must(e)
		base.ActionCode = "acknowledged"
		base.Action = action(0)
		data, _, e := svc.RecordCritical(ctx, nurse, enc, base)
		must(e)
		if !strings.Contains(string(data), `"doctor_acknowledgement_unchanged":true`) {
			t.Fatal("scope distinction lost")
		}
		criticalVersion = 2
		base.Action = action(0)
		base.ActionCode = "escalated"
		if _, _, e = svc.RecordCritical(ctx, nurse, enc, base); e == nil {
			t.Fatal("stale critical source accepted")
		}
		criticalVersion = 1
	})
	t.Run("revocation_transfer_and_current_people_checks_revoke_access_including_replay", func(t *testing.T) {
		nurseActive = false
		if resolve(nurse) == nil {
			t.Fatal("revoked People authority accepted")
		}
		nurseActive = true
		encounters.ref.UnitID = otherUnit
		encounters.ref.Version++
		if resolve(nurse) == nil {
			t.Fatal("old unit retained care scope")
		}
		encounters.ref.UnitID = unit
		encounters.ref.Version--
		_, _, e := svc.RevokeAssignment(ctx, admin, assignment.ID, action(1))
		must(e)
		if resolve(nurse) == nil {
			t.Fatal("revoked shift retained scope")
		}
		assignment = assign(nurse)
		must(resolve(nurse))
		must(db.Transaction(func(tx *gorm.DB) error {
			if e := careapi.LockFacility(ctx, tx, fac); e != nil {
				return e
			}
			return nil
		}))
	})
	t.Run("SQL_final_sources_append_only_and_audit_outbox_exclude_clinical_body", func(t *testing.T) {
		if e := db.Exec("UPDATE care.notes SET text='tampered',version=version+1 WHERE id=?", final.ID).Error; e == nil {
			t.Fatal("SQL rewrote final Care source")
		}
		if e := db.Exec("UPDATE care.note_addenda SET text='tampered' WHERE facility_id=?", fac).Error; e == nil {
			t.Fatal("runtime rewrote append-only addenda")
		}
		var payloads string
		must(db.Raw("SELECT coalesce(string_agg(details::text,' '),'') FROM audit.events WHERE facility_id=?", fac).Scan(&payloads).Error)
		if strings.Contains(payloads, "Synthetic protected Care source") || strings.Contains(payloads, "Synthetic Nursing Patient") {
			t.Fatal("clinical content leaked into generic audit")
		}
	})
	t.Run("nurse_procedure_charges_once_cancels_by_reason_and_refuses_doctor_or_unprivileged_code", func(t *testing.T) {
		tariffID, chargeID := newID(), newID()
		var captured []revenueapi.ProcedureCharge
		var reversed []string
		tariffs := []json.RawMessage{raw(map[string]any{"id": tariffID, "code": "SYN_CARE", "name": "Synthetic nursing procedure", "price": "50000"})}
		svc.procedures = NursingProcedurePorts{
			ValidateEncounter: func(context.Context, *gorm.DB, string, string) error { return nil },
			Authorities: func(_ context.Context, _ *gorm.DB, f, staff, un string, _ time.Time) ([]string, error) {
				if f == fac && staff == nurseStaff && un == unit {
					return []string{"SYN_CARE"}, nil
				}
				return []string{}, nil
			},
			Catalog: func(_ context.Context, _ *gorm.DB, f, code string, _ time.Time) (json.RawMessage, error) {
				if f != fac || code != "SYN_CARE" {
					return nil, gorm.ErrRecordNotFound
				}
				return raw(map[string]any{"code": "SYN_CARE", "name": "Synthetic nursing procedure", "kind": "procedure", "consent_required": false}), nil
			},
			Coverage: func(context.Context, *gorm.DB, string, string, time.Time) (frontdeskapi.ProcedureCoverage, error) {
				return frontdeskapi.ProcedureCoverage{PricingStatus: "self_pay"}, nil
			},
			Tariffs: func(context.Context, *gorm.DB, string, string, time.Time, *string, *string) ([]json.RawMessage, error) {
				return tariffs, nil
			},
			Preview: func(_ context.Context, _ *gorm.DB, _ string, in revenueapi.ProcedureCharge) (*revenueapi.ProcedureTariffPreview, error) {
				return &revenueapi.ProcedureTariffPreview{TariffID: in.TariffID, UnitPrice: "50000.0000"}, nil
			},
			Capture: func(_ context.Context, _ *gorm.DB, _ string, in revenueapi.ProcedureCharge, _, _ string) (revenueapi.ChargeResult, error) {
				captured = append(captured, in)
				return revenueapi.ChargeResult{ChargeID: chargeID}, nil
			},
			Reverse: func(_ context.Context, _ *gorm.DB, _, id, _, _, _, _ string) error {
				reversed = append(reversed, id)
				return nil
			},
		}
		in := NursingProcedureInput{Action: action(0), Code: "SYN_CARE", Quantity: "2", OccurredAt: now.Add(-time.Minute), Note: "Synthetic procedure note"}
		if _, _, e := svc.RecordNursingProcedure(ctx, doctor, enc, in); e == nil {
			t.Fatal("doctor recorded a nurse procedure")
		}
		bad := in
		bad.Action, bad.Code = action(0), "SYN_OTHER"
		if _, _, e := svc.RecordNursingProcedure(ctx, nurse, enc, bad); e == nil {
			t.Fatal("code outside nurse privilege accepted")
		}
		bad.Action, bad.Code, bad.Quantity = action(0), "SYN_CARE", "0"
		if _, _, e := svc.RecordNursingProcedure(ctx, nurse, enc, bad); e == nil {
			t.Fatal("zero quantity accepted")
		}
		data, _, e := svc.RecordNursingProcedure(ctx, nurse, enc, in)
		must(e)
		if _, _, e = svc.RecordNursingProcedure(ctx, nurse, enc, in); e != nil {
			t.Fatal("idempotent retry failed", e)
		}
		var out struct{ Item NursingProcedure }
		must(json.Unmarshal(data, &out))
		if len(captured) != 1 || captured[0].SourceDomain != nursingProcedureDomain || captured[0].SourceID != out.Item.ID || captured[0].Quantity != "2" || captured[0].PatientID != patient || captured[0].TariffID != tariffID {
			t.Fatalf("charge not captured exactly once with source proof: %+v", captured)
		}
		if out.Item.ChargeID == nil || *out.Item.ChargeID != chargeID || out.Item.Status != "recorded" {
			t.Fatal("charge not linked to procedure")
		}
		source, e := svc.LookupNursingProcedureBillingSource(ctx, db, fac, out.Item.ID)
		must(e)
		if !strings.Contains(string(source), `"status":"performed"`) || !strings.Contains(string(source), `"code":"SYN_CARE"`) {
			t.Fatal("billing source proof incomplete", string(source))
		}
		if e = db.Exec("UPDATE care.nursing_procedures SET quantity=5,version=version+1 WHERE id=?", out.Item.ID).Error; e == nil {
			t.Fatal("SQL rewrote recorded procedure")
		}
		tariffs = append(tariffs, raw(map[string]any{"id": newID(), "code": "SYN_CARE", "name": "Second synthetic tariff", "price": "60000"}))
		second := in
		second.Action = action(0)
		if _, _, e = svc.RecordNursingProcedure(ctx, nurse, enc, second); e == nil {
			t.Fatal("several tariffs silently resolved")
		}
		tariffs = tariffs[:0]
		data, _, e = svc.RecordNursingProcedure(ctx, nurse, enc, second)
		must(e)
		var free struct{ Item NursingProcedure }
		must(json.Unmarshal(data, &free))
		if free.Item.ChargeID != nil || len(captured) != 1 {
			t.Fatal("procedure without tariff created a charge")
		}
		if _, _, e = svc.CancelNursingProcedure(ctx, doctor, out.Item.ID, action(1)); e == nil {
			t.Fatal("doctor cancelled nurse procedure")
		}
		data, _, e = svc.CancelNursingProcedure(ctx, nurse, out.Item.ID, action(1))
		must(e)
		must(json.Unmarshal(data, &out))
		if out.Item.Status != "cancelled" || out.Item.Version != 2 || len(reversed) != 1 || reversed[0] != chargeID {
			t.Fatal("cancellation did not withdraw the charge once")
		}
		if _, _, e = svc.CancelNursingProcedure(ctx, nurse, out.Item.ID, action(2)); e == nil {
			t.Fatal("procedure cancelled twice")
		}
		source, e = svc.LookupNursingProcedureBillingSource(ctx, db, fac, out.Item.ID)
		must(e)
		if !strings.Contains(string(source), `"status":"cancelled"`) {
			t.Fatal("cancelled procedure still proves a charge")
		}
	})
	t.Run("fluid_entries_balance_per_shift_cancel_by_reason_and_refuse_doctor_F2", func(t *testing.T) {
		in := FluidInput{Action: action(0), Direction: "intake", Route: "iv", VolumeML: "500", OccurredAt: now.Add(-10 * time.Minute)}
		if _, _, e := svc.RecordFluid(ctx, doctor, enc, in); e == nil {
			t.Fatal("doctor recorded fluid")
		}
		bad := in
		bad.Action, bad.Route = action(0), "urine"
		if _, _, e := svc.RecordFluid(ctx, nurse, enc, bad); e == nil {
			t.Fatal("intake with output route accepted")
		}
		bad.Action, bad.Route, bad.VolumeML = action(0), "iv", "0"
		if _, _, e := svc.RecordFluid(ctx, nurse, enc, bad); e == nil {
			t.Fatal("zero volume accepted")
		}
		data, _, e := svc.RecordFluid(ctx, nurse, enc, in)
		must(e)
		if _, _, e = svc.RecordFluid(ctx, nurse, enc, in); e != nil {
			t.Fatal("idempotent retry failed", e)
		}
		var first struct{ Item FluidEntry }
		must(json.Unmarshal(data, &first))
		out := FluidInput{Action: action(0), Direction: "output", Route: "urine", VolumeML: "150.5", OccurredAt: now.Add(-5 * time.Minute)}
		_, _, e = svc.RecordFluid(ctx, nurse, enc, out)
		must(e)
		var rows []FluidEntry
		must(db.Where("facility_id=? AND encounter_id=?", fac, enc).Order("occurred_at").Find(&rows).Error)
		sum := summarizeFluids(rows, fluidDayStart(now))
		if len(rows) != 2 || sum.Day.Intake != "500" || sum.Day.Output != "150.5" || sum.Day.Balance != "349.5" {
			t.Fatalf("fluid rows %d summary %+v", len(rows), sum.Day)
		}
		if e = db.Exec("UPDATE care.fluid_entries SET volume_ml=1,version=version+1 WHERE id=?", first.Item.ID).Error; e == nil {
			t.Fatal("SQL rewrote fluid entry")
		}
		if _, _, e = svc.CancelFluid(ctx, doctor, first.Item.ID, action(1)); e == nil {
			t.Fatal("doctor cancelled fluid entry")
		}
		data, _, e = svc.CancelFluid(ctx, nurse, first.Item.ID, action(1))
		must(e)
		must(json.Unmarshal(data, &first))
		if first.Item.Status != "cancelled" || first.Item.Version != 2 {
			t.Fatalf("cancel result %+v", first.Item)
		}
		if _, _, e = svc.CancelFluid(ctx, nurse, first.Item.ID, action(2)); e == nil {
			t.Fatal("fluid cancelled twice")
		}
		must(db.Where("facility_id=? AND encounter_id=?", fac, enc).Find(&rows).Error)
		if sum = summarizeFluids(rows, fluidDayStart(now)); sum.Day.Intake != "0" || sum.Day.Balance != "-150.5" {
			t.Fatalf("cancelled entry still counted: %+v", sum.Day)
		}
	})
	t.Run("consumable_use_issues_unit_stock_charges_or_waits_for_billing_and_returns_on_cancel", func(t *testing.T) {
		batch, location, tariffID := newID(), newID(), newID()
		stock := fakeInventory{}
		var captured []revenueapi.ProcedureCharge
		var reversed []string
		tariffs := []json.RawMessage{}
		ports := svc.procedures
		snapshot := func(parent string) json.RawMessage {
			return raw(map[string]any{"warehouse": map[string]any{"id": newID(), "parent_id": parent}})
		}
		unitStock := supplyapi.DispensingStock{ItemID: newID(), BatchID: batch, LocationID: location, ItemCode: "SYN_KASA", ItemName: "Kasa steril sintetis", BaseUnit: "LEMBAR", Status: "released", BalanceVersion: 3, SourceSnapshot: snapshot(unit)}
		ports.UnitStock = func(context.Context, *gorm.DB, string, string) ([]supplyapi.DispensingStock, error) {
			return []supplyapi.DispensingStock{unitStock}, nil
		}
		ports.LookupStock = func(_ context.Context, _ *gorm.DB, _, b, l string) (supplyapi.DispensingStock, error) {
			if b == batch && l == location {
				return unitStock, nil
			}
			other := unitStock
			other.BatchID, other.LocationID, other.SourceSnapshot = b, l, snapshot(newID())
			return other, nil
		}
		ports.Inventory = &stock
		ports.ConsumableTariffs = func(context.Context, *gorm.DB, string, string, time.Time, *string, *string) ([]json.RawMessage, error) {
			return tariffs, nil
		}
		ports.Capture = func(_ context.Context, _ *gorm.DB, _ string, in revenueapi.ProcedureCharge, _, _ string) (revenueapi.ChargeResult, error) {
			captured = append(captured, in)
			return revenueapi.ChargeResult{ChargeID: newID()}, nil
		}
		ports.Reverse = func(_ context.Context, _ *gorm.DB, _, id, _, _, _, _ string) error {
			reversed = append(reversed, id)
			return nil
		}
		svc.procedures = ports
		in := ConsumableInput{Action: action(0), BatchID: batch, LocationID: location, BalanceVersion: 3, Quantity: "2", OccurredAt: now.Add(-time.Minute)}
		if _, _, e := svc.RecordConsumable(ctx, doctor, enc, in); e == nil {
			t.Fatal("doctor recorded BHP use")
		}
		other := in
		other.Action, other.BatchID = action(0), newID()
		if _, _, e := svc.RecordConsumable(ctx, nurse, enc, other); e == nil {
			t.Fatal("stock outside the patient's unit accepted")
		}
		stale := in
		stale.Action, stale.BalanceVersion = action(0), 2
		if _, _, e := svc.RecordConsumable(ctx, nurse, enc, stale); e == nil {
			t.Fatal("stale stock balance accepted")
		}
		data, _, e := svc.RecordConsumable(ctx, nurse, enc, in)
		must(e)
		var free struct{ Item ConsumableUse }
		must(json.Unmarshal(data, &free))
		if free.Item.ChargeID != nil || len(captured) != 0 || len(stock.issued) != 1 || stock.issued[0].SourceDomain != "care.consumption" || stock.issued[0].BaseQuantity != "2.0000" {
			t.Fatalf("BHP without tariff must issue stock once and create no charge: %+v", stock.issued)
		}
		var pending worklist.List
		must(db.Transaction(func(tx *gorm.DB) error {
			return CareTariffTasks(tx, identityapi.Principal{ID: adminID, FacilityID: fac, Permissions: []string{"billing.read", "billing.procedure.charge"}}, &pending)
		}))
		if len(pending) != 1 || pending[0].Key != "care_missing_tariff" || pending[0].Count < 1 {
			t.Fatalf("billing task missing: %+v", pending)
		}
		tariffs = []json.RawMessage{raw(map[string]any{"id": tariffID, "code": "SYN_KASA", "name": "Kasa sintetis", "price": "5000"})}
		billing := identityapi.Principal{ID: adminID, FacilityID: fac, UnitID: unit, Role: "admin"}
		charge := careChargeInput{PatientID: patient, PatientVersion: 1, IdentityConfirmed: true, TariffID: tariffID}
		if _, e = svc.ChargeCareItem(ctx, billing, "consumable", free.Item.ID, careChargeInput{PatientID: patient, PatientVersion: 2, IdentityConfirmed: true, TariffID: tariffID}); e == nil {
			t.Fatal("stale patient identity accepted for late charge")
		}
		_, e = svc.ChargeCareItem(ctx, billing, "consumable", free.Item.ID, charge)
		must(e)
		if len(captured) != 1 || captured[0].SourceDomain != consumableDomain || captured[0].SourceID != free.Item.ID || captured[0].Quantity != "2.0000" {
			t.Fatalf("late charge not captured from the use: %+v", captured)
		}
		if _, e = svc.ChargeCareItem(ctx, billing, "consumable", free.Item.ID, charge); e != nil {
			t.Fatal("same officer replay refused", e)
		}
		if len(captured) != 1 {
			t.Fatal("replay charged twice")
		}
		if e = db.Exec("UPDATE care.consumable_uses SET charge_id=?,version=version+1 WHERE id=?", newID(), free.Item.ID).Error; e == nil {
			t.Fatal("SQL replaced an attached charge")
		}
		var row ConsumableUse
		must(db.Where("id=?", free.Item.ID).Take(&row).Error)
		data, _, e = svc.CancelConsumable(ctx, nurse, row.ID, action(row.Version))
		must(e)
		var cancelled struct{ Item ConsumableUse }
		must(json.Unmarshal(data, &cancelled))
		if cancelled.Item.Status != "cancelled" || cancelled.Item.ReturnMovementID == nil || len(stock.returned) != 1 || stock.returned[0].IssueMovementID != row.IssueMovementID || stock.returned[0].SourceKey == stock.issued[0].SourceKey || len(reversed) != 1 {
			t.Fatal("cancel must return stock to the unit and withdraw the charge")
		}
		source, e := svc.LookupConsumableBillingSource(ctx, db, fac, row.ID)
		must(e)
		if !strings.Contains(string(source), `"status":"cancelled"`) {
			t.Fatal("cancelled BHP still proves a charge")
		}
		var nurseFree NursingProcedure
		must(db.Where("facility_id=? AND status='recorded' AND charge_id IS NULL", fac).Take(&nurseFree).Error)
		ports.Tariffs = func(context.Context, *gorm.DB, string, string, time.Time, *string, *string) ([]json.RawMessage, error) {
			return []json.RawMessage{raw(map[string]any{"id": tariffID, "code": "SYN_CARE"})}, nil
		}
		svc.procedures = ports
		_, e = svc.ChargeCareItem(ctx, billing, "nursing_procedure", nurseFree.ID, charge)
		must(e)
		if len(captured) != 2 || captured[1].SourceDomain != nursingProcedureDomain {
			t.Fatal("late charge for nurse procedure not captured")
		}
	})
}
func TestPathwaySourceContract(t *testing.T) {
	id := newID()
	hash := strings.Repeat("a", 64)
	source := func(body string) json.RawMessage {
		return raw(map[string]any{"id": id, "content_hash": hash, "content_type": "application/json", "body": body})
	}
	if _, e := parsePathway(source(`{"purpose":"clinical_pathway","tasks":[{"code":"A","title":"Observed"}]}`), id, hash); e != nil {
		t.Fatal(e)
	}
	for _, body := range []string{`{"purpose":"wrong","tasks":[{"code":"A","title":"Observed"}]}`, `{"purpose":"clinical_pathway","tasks":[{"code":"A","title":"Observed"},{"code":"A","title":"Duplicate"}]}`, `{"purpose":"clinical_pathway","tasks":[]}`} {
		if _, e := parsePathway(source(body), id, hash); e == nil {
			t.Fatal("invalid pathway accepted")
		}
	}
}

type fakeInventory struct{ issued, returned []supplyapi.Command }

func (f *fakeInventory) Reserve(_ context.Context, _ *gorm.DB, _, _ string, in supplyapi.Command, _ string) (supplyapi.Result, error) {
	return supplyapi.Result{ReservationID: newID(), Version: in.ExpectedVersion + 1}, nil
}
func (f *fakeInventory) Release(context.Context, *gorm.DB, string, string, supplyapi.Command, string) (supplyapi.Result, error) {
	return supplyapi.Result{}, errors.New("release not expected")
}
func (f *fakeInventory) Issue(_ context.Context, _ *gorm.DB, _, _ string, in supplyapi.Command, _ string) (supplyapi.Result, error) {
	f.issued = append(f.issued, in)
	return supplyapi.Result{MovementID: newID()}, nil
}
func (f *fakeInventory) Return(_ context.Context, _ *gorm.DB, _, _ string, in supplyapi.Command, _ string) (supplyapi.Result, error) {
	f.returned = append(f.returned, in)
	return supplyapi.Result{MovementID: newID()}, nil
}
