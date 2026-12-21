package frontdesk

import (
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/modules/mpi"
	"aluraya/backend/internal/platform/audit"
	"context"
	"encoding/json"
	"errors"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestEpisodesPostgresIntegration(t *testing.T) {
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
	fac, unit, ward, class, clerk, doctorUser, secondDoctorUser, doctorStaff, secondDoctorStaff := id(), id(), id(), id(), id(), id(), id(), id(), id()
	foreignFac, foreignActor := id(), id()
	for _, user := range []struct{ id, role, facility string }{{clerk, "admin", fac}, {doctorUser, "clinician", fac}, {secondDoctorUser, "clinician", fac}, {foreignActor, "admin", foreignFac}} {
		must(db.Exec("INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,'Synthetic Episode Actor','unused',?,?,?)", user.id, user.id+"@example.test", user.role, user.facility, unit).Error)
	}
	patients := []string{id(), id(), id(), id(), id(), id(), id(), id(), id()}
	for _, patient := range patients {
		must(db.Exec("INSERT INTO mpi.patients(id,facility_id,mrn,name,sex,identity_status,identity_kind,verification_source,created_by,updated_by) VALUES(?,?,?,'Synthetic Unknown Episode Patient','unknown','temporary','unknown','unknown',?,?)", patient, fac, patient, clerk, clerk).Error)
	}
	activeDoctors := map[string]bool{doctorStaff: true, secondDoctorStaff: true}
	mpiSvc := mpi.New(db)
	base := New(db, Ports{MPIResolver: mpiSvc, MPIReferences: mpiSvc, MPIIdentitySnapshots: mpiSvc, MPIReferenceGroups: mpiSvc, ResolveUnit: func(ctx context.Context, tx *gorm.DB, f, u string) (UnitRef, error) {
		if !epTx(tx) || f != fac || (u != unit && u != ward) {
			return UnitRef{}, errors.New("invalid unit")
		}
		return UnitRef{ID: u, Code: "SYN_UNIT", Version: 1}, nil
	}, ResolveDoctor: func(ctx context.Context, tx *gorm.DB, f, d, u, a string, start, end time.Time) (DoctorRef, error) {
		if !epTx(tx) || f != fac || !activeDoctors[d] || (u != unit && u != ward) || a != "SYN_ACUTE" {
			return DoctorRef{}, errors.New("inactive doctor or unit")
		}
		actor := doctorUser
		if d == secondDoctorStaff {
			actor = secondDoctorUser
		}
		return DoctorRef{ID: d, UserID: actor, Name: "Synthetic Episode Doctor", UnitID: u, ActionCode: a, Version: 1}, nil
	}})
	s := NewEpisodes(db, EpisodePorts{Frontdesk: base, ResolveClass: func(ctx context.Context, tx *gorm.DB, f, c string) (json.RawMessage, error) {
		if f != fac || c != class && c != ward {
			return nil, errors.New("class mismatch")
		}
		return epJSON(map[string]any{"code": "SYN_CLASS", "name": "class-" + c}), nil
	}, HasActivePlacement: func(context.Context, *gorm.DB, string, string) (bool, error) { return false, nil }})
	s.now = func() time.Time { return now }
	proofFailure := false
	s.ports.LookupClinicalProof = func(ctx context.Context, tx *gorm.DB, f, actor string, in frontdeskapi.EpisodeClinicalProofInput) (frontdeskapi.EpisodeClinicalReference, error) {
		if !epTx(tx) {
			return frontdeskapi.EpisodeClinicalReference{}, errors.New("proof caller must actualTx")
		}
		if proofFailure {
			return frontdeskapi.EpisodeClinicalReference{}, errors.New("injected clinical owner failure")
		}
		var doc struct {
			ID, EncounterID, AuthorID, Kind, Status, SHA256 string
			OccurredAt                                      time.Time
			Content                                         json.RawMessage
		}
		e := tx.Table("emr.documents").Where("facility_id=? AND id=?", f, in.DocumentID).Take(&doc).Error
		if e != nil || doc.EncounterID != in.EncounterID || doc.AuthorID != actor || doc.Status != "final" {
			return frontdeskapi.EpisodeClinicalReference{}, errors.New("clinical source mismatch")
		}
		var content struct {
			Outcome struct {
				Code        string `json:"code"`
				Destination string `json:"destination_ref"`
			} `json:"outcome"`
		}
		_ = json.Unmarshal(doc.Content, &content)
		if in.Purpose != "triage" && content.Outcome.Code != in.Purpose {
			return frontdeskapi.EpisodeClinicalReference{}, errors.New("outcome source mismatch")
		}
		return frontdeskapi.EpisodeClinicalReference{DocumentID: doc.ID, SHA256: doc.SHA256, Kind: doc.Kind, Status: doc.Status, OccurredAt: doc.OccurredAt, ProtocolDocumentID: fac, ProtocolHash: strings.Repeat("b", 64), LevelCode: "SYN_LEVEL", DestinationRef: content.Outcome.Destination}, nil
	}
	admin := identityapi.Principal{ID: clerk, FacilityID: fac, UnitID: unit, Role: "admin"}
	doctor := identityapi.Principal{ID: doctorUser, FacilityID: fac, UnitID: unit, Role: "clinician"}
	secondDoctor := identityapi.Principal{ID: secondDoctorUser, FacilityID: fac, UnitID: ward, Role: "clinician"}
	foreign := identityapi.Principal{ID: foreignActor, FacilityID: foreignFac, UnitID: unit, Role: "admin"}
	action := func(patient string, version int64) EpisodeAction {
		return EpisodeAction{EpisodePatientContext: frontdeskapi.EpisodePatientContext{PatientID: patient, PatientVersion: 1, IdentityConfirmed: true}, IdempotencyKey: id(), Version: version, Reason: "Synthetic episode workflow evidence; no real medical care", EvidenceRef: "SYN_PRIVATE_EPISODE_EVIDENCE"}
	}
	input := func(patient, kind string) EpisodeInput {
		return EpisodeInput{EpisodeAction: action(patient, 0), Kind: kind, UnitID: unit, DoctorStaffID: doctorStaff, ActionCode: "SYN_ACUTE", RegisteredAt: now.Add(-time.Hour)}
	}
	create := func(p identityapi.Principal, in EpisodeInput) (Episode, bool, error) {
		data, replay, e := s.operation(ctx, p, "episode.create", in.EpisodeAction, in, false, func(tx *gorm.DB) error {
			_, e := s.patient(ctx, tx, p.FacilityID, in.PatientID, in.EpisodePatientContext)
			return e
		}, func(tx *gorm.DB) (any, error) {
			v, e := s.create(ctx, tx, p, in, "synthetic")
			return map[string]any{"item": v}, e
		})
		var result struct {
			Item Episode `json:"item"`
		}
		if e == nil {
			e = json.Unmarshal(data, &result)
		}
		return result.Item, replay, e
	}
	get := func(episode string) Episode {
		var v Episode
		must(db.Where("facility_id=? AND id=?", fac, episode).Take(&v).Error)
		return v
	}
	doc := func(v Episode, author, kind, outcome, destination string) string {
		docID := id()
		content := epJSON(map[string]any{"assessment": "Synthetic assessment", "summary": "Synthetic summary", "text": "Synthetic medical letter", "outcome": map[string]string{"code": outcome, "destination_ref": destination}})
		must(db.Exec("INSERT INTO emr.documents(id,facility_id,encounter_id,original_patient_id,canonical_patient_id,kind,title,content,occurred_at,status,version,author_id,author_snapshot,patient_snapshot,context_snapshot,finalized_at,finalized_by,sha256,attestation,created_at,updated_at) VALUES(?,?,?,?,?,?,'Synthetic final episode evidence',?,?,'final',1,?,'{}','{}','{}',?,?,?,'{\"method\":\"authenticated_local_attestation\"}',?,?)", docID, fac, v.ID, v.OriginalPatientID, v.CanonicalPatientID, kind, content, now.Add(-time.Minute), author, now, author, strings.Repeat("a", 64), now, now).Error)
		return docID
	}
	var emergency Episode
	t.Run("temporary_MPI_fast_registration_has_real_encounter_without_fabricated_booking_and_one_retry_effect", func(t *testing.T) {
		in := input(patients[0], "emergency")
		var e error
		emergency, _, e = create(admin, in)
		must(e)
		replay, again, e := create(admin, in)
		must(e)
		if !again || replay.ID != emergency.ID || emergency.Status != "active" {
			t.Fatal("lost response duplicated episode")
		}
		var n int64
		must(db.Table("frontdesk.encounters").Where("id=? AND booking_id IS NULL AND schedule_id IS NULL AND encounter_kind='emergency'", emergency.ID).Count(&n).Error)
		if n != 1 {
			t.Fatal("fast registration invented scheduled source")
		}
		must(db.Transaction(func(tx *gorm.DB) error {
			ref, e := base.LookupEncounter(ctx, tx, fac, emergency.ID)
			if e != nil {
				return e
			}
			if ref.DoctorUserID != doctorUser || ref.ID != emergency.ID {
				t.Fatal("current clinical reference wrong")
			}
			list, e := base.ListDoctorEncounters(ctx, tx, fac, doctorUser, 100, 0)
			if e != nil {
				return e
			}
			if len(list) != 1 || list[0].ID != emergency.ID {
				t.Fatal("doctor worklist omitted acute episode")
			}
			return nil
		}))
		if _, _, e = create(foreign, in); e == nil {
			t.Fatal("foreign actor created local episode")
		}
		changed := in
		changed.Kind = "inpatient"
		if _, _, e = create(admin, changed); e == nil {
			t.Fatal("same key changed source accepted")
		}
	})
	t.Run("admission_parent_identity_and_MPI_alias_duplicate_last_request_are_conserved", func(t *testing.T) {
		bad := input(patients[1], "inpatient")
		bad.ParentEncounterID = &emergency.ID
		if _, _, e := create(admin, bad); e == nil {
			t.Fatal("wrong patient parent accepted")
		}
		baseInput := input(patients[0], "inpatient")
		baseInput.ParentEncounterID = &emergency.ID
		var wg sync.WaitGroup
		success := make(chan Episode, 2)
		failure := make(chan error, 2)
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				in := baseInput
				in.IdempotencyKey = id()
				v, _, e := create(admin, in)
				if e != nil {
					failure <- e
				} else {
					success <- v
				}
			}()
		}
		wg.Wait()
		if len(success) != 1 || len(failure) != 1 {
			t.Fatal("duplicate current inpatient admitted concurrently")
		}
		must(db.Exec("UPDATE mpi.patients SET status='merged',merged_into=?,version=version+1 WHERE id=?", patients[0], patients[2]).Error)
		alias := input(patients[2], "inpatient")
		if _, _, e := create(admin, alias); e == nil {
			t.Fatal("alias bypassed current inpatient check")
		}
	})
	t.Run("triage_attaches_only_owner_final_proof_current_assigned_doctor_and_rolls_back_failure", func(t *testing.T) {
		document := doc(emergency, doctorUser, "assessment", "", "")
		in := action(emergency.OriginalPatientID, emergency.Version)
		if _, _, e := s.operation(ctx, admin, "triage.admin", in, in, true, nil, func(tx *gorm.DB) (any, error) {
			return s.clinical(ctx, tx, admin, emergency.ID, in, document, "triage", "", time.Time{}, "test")
		}); e == nil {
			t.Fatal("technical admin wrote clinical triage")
		}
		proofFailure = true
		if e := db.Transaction(func(tx *gorm.DB) error {
			_, e := s.clinical(ctx, tx, doctor, emergency.ID, in, document, "triage", "", time.Time{}, "test")
			return e
		}); e == nil {
			t.Fatal("clinical owner failure ignored")
		}
		if get(emergency.ID).Version != 1 {
			t.Fatal("failed proof changed episode")
		}
		proofFailure = false
		must(db.Transaction(func(tx *gorm.DB) error {
			var e error
			emergency, e = s.clinical(ctx, tx, doctor, emergency.ID, in, document, "triage", "", time.Time{}, "test")
			return e
		}))
		var refs int64
		must(db.Model(&EpisodeClinicalReceipt{}).Where("episode_id=?", emergency.ID).Count(&refs).Error)
		if refs != 1 {
			t.Fatal("missing triage source receipt")
		}
		var details string
		must(db.Raw("SELECT coalesce(jsonb_agg(details)::text,'[]') FROM audit.events WHERE facility_id=?", fac).Scan(&details).Error)
		if strings.Contains(details, "SYN_PRIVATE_EPISODE_EVIDENCE") || strings.Contains(details, "Synthetic assessment") {
			t.Fatal("general audit leaked evidence/narrative")
		}
	})
	t.Run("placement_and_transfer_change_current_doctor_scope_without_rewriting_registration", func(t *testing.T) {
		v, _, e := create(admin, input(patients[3], "inpatient"))
		must(e)
		var initial Encounter
		must(db.Where("id=?", v.ID).Take(&initial).Error)
		place := frontdeskapi.EpisodeLocationInput{EpisodePatientContext: action(patients[3], v.Version).EpisodePatientContext, ExpectedVersion: v.Version, UnitID: unit, ServiceClassID: class, DoctorStaffID: doctorStaff, ActionCode: "SYN_ACUTE", EffectiveAt: now.Add(-40 * time.Minute), Reason: "Synthetic actual bed placement", EvidenceRef: "SYN_PLACEMENT"}
		must(db.Transaction(func(tx *gorm.DB) error {
			if e := EpisodeLockFacility(ctx, tx, fac); e != nil {
				return e
			}
			_, e := s.PlaceEpisode(ctx, tx, fac, clerk, v.ID, place, "test")
			return e
		}))
		v = get(v.ID)
		transfer := place
		transfer.ExpectedVersion = v.Version
		transfer.UnitID = ward
		transfer.ServiceClassID = ward
		transfer.DoctorStaffID = secondDoctorStaff
		transfer.EffectiveAt = now.Add(-20 * time.Minute)
		must(db.Transaction(func(tx *gorm.DB) error {
			if e := EpisodeLockFacility(ctx, tx, fac); e != nil {
				return e
			}
			_, e := s.TransferEpisode(ctx, tx, fac, clerk, v.ID, transfer, "test")
			return e
		}))
		v = get(v.ID)
		must(db.Transaction(func(tx *gorm.DB) error {
			ref, e := base.LookupEncounter(ctx, tx, fac, v.ID)
			if e != nil {
				return e
			}
			for _, test := range []struct {
				at   time.Time
				want string
			}{
				{place.EffectiveAt.Add(-time.Microsecond), ""},
				{place.EffectiveAt, class},
				{transfer.EffectiveAt.Add(-time.Microsecond), class},
				{transfer.EffectiveAt, ward},
			} {
				coverage, err := base.LookupProcedureCoverage(ctx, tx, fac, v.ID, test.at)
				if err != nil {
					return err
				}
				if valueOrEmpty(coverage.ServiceClassID) != test.want || (test.want != "" && coverage.ServiceClassName != "class-"+test.want) || coverage.Priced() {
					t.Fatalf("wrong unconfirmed coverage at %s: %+v", test.at, coverage)
				}
			}
			if ref.UnitID != ward || ref.DoctorUserID != secondDoctorUser || ref.Version != 3 {
				t.Fatal("clinical context did not follow location/doctor")
			}
			if s.doctor(ctx, tx, doctor, v) == nil {
				t.Fatal("previous doctor retained current authority")
			}
			if e = s.doctor(ctx, tx, secondDoctor, v); e != nil {
				return e
			}
			old, e := base.ListDoctorEncounters(ctx, tx, fac, doctorUser, 100, 0)
			if e != nil {
				return e
			}
			for _, row := range old {
				if row.ID == v.ID {
					t.Fatal("old doctor worklist retained transferred episode")
				}
			}
			return nil
		}))
		var after Encounter
		must(db.Where("id=?", v.ID).Take(&after).Error)
		if string(after.ScheduleSnapshot) != string(initial.ScheduleSnapshot) || after.UnitID != initial.UnitID {
			t.Fatal("transfer rewrote immutable registered source")
		}
		bad := transfer
		bad.ExpectedVersion = v.Version
		bad.EffectiveAt = now.Add(-30 * time.Minute)
		if e := db.Transaction(func(tx *gorm.DB) error { _, e := s.TransferEpisode(ctx, tx, fac, clerk, v.ID, bad, "test"); return e }); e == nil {
			t.Fatal("backdated transfer reordered existing location")
		}
	})
	t.Run("outcome_physical_exit_and_administration_are_separate_without_financial_clearance", func(t *testing.T) {
		v, _, e := create(admin, input(patients[4], "emergency"))
		must(e)
		a := action(patients[4], v.Version)
		exit := frontdeskapi.EpisodeExitInput{EpisodePatientContext: a.EpisodePatientContext, ExpectedVersion: v.Version, EffectiveAt: now, Reason: a.Reason, EvidenceRef: a.EvidenceRef}
		if e := db.Transaction(func(tx *gorm.DB) error { _, e := s.ExitEpisode(ctx, tx, fac, clerk, v.ID, exit, "test"); return e }); e == nil {
			t.Fatal("physical exit allowed before clinical outcome")
		}
		document := doc(v, doctorUser, "medical_letter", "referred", "SYN_DESTINATION")
		if e := db.Transaction(func(tx *gorm.DB) error {
			_, e := s.clinical(ctx, tx, doctor, v.ID, a, document, "referred", "WRONG_DESTINATION", now.Add(-time.Minute), "test")
			return e
		}); e == nil {
			t.Fatal("referral destination differs from clinical proof")
		}
		must(db.Transaction(func(tx *gorm.DB) error {
			var e error
			v, e = s.clinical(ctx, tx, doctor, v.ID, a, document, "referred", "SYN_DESTINATION", now.Add(-time.Minute), "test")
			return e
		}))
		if v.Status != "active" || v.AdministrativeStatus != "registered" || v.PhysicalExitedAt != nil {
			t.Fatal("clinical outcome implied physical/admin exit")
		}
		exit.ExpectedVersion = v.Version
		must(db.Transaction(func(tx *gorm.DB) error { _, e := s.ExitEpisode(ctx, tx, fac, clerk, v.ID, exit, "test"); return e }))
		v = get(v.ID)
		if v.Status != "exited" || v.AdministrativeStatus != "registered" {
			t.Fatal("physical exit implied completed admin")
		}
		must(db.Transaction(func(tx *gorm.DB) error {
			return s.save(ctx, tx, admin, &v, map[string]any{"administrative_status": "completed"}, "administrative_completed", a.Reason, a.EvidenceRef, "test")
		}))
		if v.AdministrativeStatus != "completed" {
			t.Fatal("admin completion failed")
		}
		if e := db.Model(&Episode{}).Where("id=?", v.ID).Updates(map[string]any{"status": "active", "version": v.Version + 1}).Error; e == nil {
			t.Fatal("terminal episode reopened by SQL")
		}
	})
	t.Run("ER_admitted_disposition_requires_linked_actual_placement_and_preserves_child_admission", func(t *testing.T) {
		var child Episode
		must(db.Where("facility_id=? AND parent_encounter_id=? AND kind='inpatient'", fac, emergency.ID).Take(&child).Error)
		document := doc(emergency, doctorUser, "medical_letter", "admitted", child.ID)
		a := action(emergency.OriginalPatientID, emergency.Version)
		occurred := now.Add(-30 * time.Minute)
		if e := db.Transaction(func(tx *gorm.DB) error {
			_, e := s.clinical(ctx, tx, doctor, emergency.ID, a, document, "admitted", child.ID, occurred, "test")
			return e
		}); e == nil {
			t.Fatal("admitted accepted a waiting child")
		}
		placement := frontdeskapi.EpisodeLocationInput{EpisodePatientContext: a.EpisodePatientContext, ExpectedVersion: child.Version, UnitID: ward, ServiceClassID: class, DoctorStaffID: secondDoctorStaff, ActionCode: "SYN_ACUTE", EffectiveAt: now.Add(-20 * time.Minute), Reason: a.Reason, EvidenceRef: a.EvidenceRef}
		must(db.Transaction(func(tx *gorm.DB) error {
			_, e := s.PlaceEpisode(ctx, tx, fac, clerk, child.ID, placement, "test")
			return e
		}))
		if e := db.Transaction(func(tx *gorm.DB) error {
			_, e := s.clinical(ctx, tx, doctor, emergency.ID, a, document, "admitted", child.ID, occurred, "test")
			return e
		}); e == nil {
			t.Fatal("active child accepted without placement owner proof")
		}
		oldGuard := s.ports.HasActivePlacement
		s.ports.HasActivePlacement = func(ctx context.Context, tx *gorm.DB, f, episode string) (bool, error) {
			return f == fac && episode == child.ID, nil
		}
		defer func() { s.ports.HasActivePlacement = oldGuard }()
		wrongDocument := doc(emergency, doctorUser, "medical_letter", "admitted", id())
		if e := db.Transaction(func(tx *gorm.DB) error {
			_, e := s.clinical(ctx, tx, doctor, emergency.ID, a, wrongDocument, "admitted", child.ID, occurred, "test")
			return e
		}); e == nil {
			t.Fatal("admitted destination differed from final RME")
		}
		must(db.Transaction(func(tx *gorm.DB) error {
			var e error
			emergency, e = s.clinical(ctx, tx, doctor, emergency.ID, a, document, "admitted", child.ID, occurred, "test")
			return e
		}))
		if emergency.ClinicalOutcome != "admitted" || emergency.Status != "active" || get(child.ID).Status != "active" {
			t.Fatal("admitted clinical decision changed physical locations")
		}
		if !emergency.OutcomeAt.Before(get(child.ID).LocationEffectiveAt) {
			t.Fatal("test must preserve decision before physical placement")
		}
		must(db.Transaction(func(tx *gorm.DB) error {
			_, e := s.ExitEpisode(ctx, tx, fac, clerk, emergency.ID, frontdeskapi.EpisodeExitInput{EpisodePatientContext: a.EpisodePatientContext, ExpectedVersion: emergency.Version, EffectiveAt: now, Reason: a.Reason, EvidenceRef: a.EvidenceRef}, "test")
			return e
		}))
		if get(child.ID).Status != "active" {
			t.Fatal("ER exit closed child inpatient admission")
		}
	})
	t.Run("pending_payer_completed_once_and_revalidated_at_admission", func(t *testing.T) {
		payer, contract, patient := id(), id(), patients[7]
		prior := base.ports.ResolveCoverage
		defer func() { base.ports.ResolveCoverage = prior }()
		er := input(patient, "emergency")
		er.Coverage = &CoverageSelection{Mode: "payer", GuarantorID: payer, ServiceClassID: class}
		admission := input(patient, "inpatient")
		admission.RegisteredAt = now.Add(-30 * time.Minute)
		base.ports.ResolveCoverage = func(ctx context.Context, tx *gorm.DB, f, g, c, k string, at time.Time) (json.RawMessage, error) {
			if !epTx(tx) || f != fac || g != payer || (c != "" && c != contract) || (c != "" && k != "") {
				return nil, gorm.ErrRecordNotFound
			}
			ref := map[string]any{"guarantor_id": g, "pricing_status": "pending_contract", "guarantor": map[string]string{"name": "SYN payer"}}
			if c != "" {
				ref["contract_id"] = c
				ref["pricing_status"] = "contract_reference"
			}
			if k != "" {
				ref["service_class_id"] = k
			}
			if !at.Equal(er.RegisteredAt) && !at.Equal(admission.RegisteredAt) {
				return nil, errors.New("wrong coverage date")
			}
			return epJSON(ref), nil
		}
		origin, _, err := create(admin, er)
		must(err)
		if valueOrEmpty(origin.ServiceClassID) != class {
			t.Fatal("registration class missing")
		}
		confirm := episodeCoverageInput{EpisodeAction: action(patient, origin.Version), Coverage: CoverageSelection{Mode: "payer", GuarantorID: payer, ContractID: contract}}
		apply := func(in episodeCoverageInput) (bool, error) {
			_, replay, err := s.operation(ctx, admin, "episode."+origin.ID+".coverage", in.EpisodeAction, in, false, nil, func(tx *gorm.DB) (any, error) {
				return s.completeCoverage(ctx, tx, admin, origin.ID, in, "test")
			})
			return replay, err
		}
		tampered := confirm
		tampered.Coverage.GuarantorID = id()
		if _, err = apply(tampered); err == nil {
			t.Fatal("changed payer accepted")
		}
		_, err = apply(confirm)
		must(err)
		if replay, err := apply(confirm); err != nil || !replay {
			t.Fatalf("confirmation replay lost: %v", err)
		}
		origin = get(origin.ID)
		confirm.EpisodeAction = action(patient, origin.Version)
		if _, err = apply(confirm); err == nil {
			t.Fatal("confirmation overwritten")
		}
		var encounter Encounter
		must(db.Where("id=?", origin.ID).Take(&encounter).Error)
		initial, err := coverageReference(encounter.CoverageSnapshot)
		must(err)
		if initial.Priced() || initial.PricingStatus != "pending_contract" {
			t.Fatal("original coverage rewritten")
		}
		admission.ParentEncounterID = &origin.ID
		admission.ParentVersion = &origin.Version
		child, _, err := create(admin, admission)
		must(err)
		must(db.Transaction(func(tx *gorm.DB) error {
			for _, ep := range []Episode{origin, child} {
				ref, err := base.LookupProcedureCoverage(ctx, tx, fac, ep.ID, now)
				if err != nil {
					return err
				}
				if !ref.Priced() || valueOrEmpty(ref.GuarantorID) != payer || valueOrEmpty(ref.ContractID) != contract || ref.GuarantorName != "SYN payer" || valueOrEmpty(ref.ServiceClassID) != valueOrEmpty(ep.ServiceClassID) {
					t.Fatalf("wrong coverage: %+v", ref)
				}
			}
			if _, err := base.LookupProcedureCoverage(ctx, tx, foreignFac, origin.ID, now); !errors.Is(err, gorm.ErrRecordNotFound) {
				t.Fatalf("wrong facility scope: %v", err)
			}
			return nil
		}))
		if child.ServiceClassID != nil {
			t.Fatal("admission must not inherit IGD location")
		}
		if err := db.Exec("DELETE FROM frontdesk.episode_coverage_confirmations WHERE episode_id=?", origin.ID).Error; err == nil {
			t.Fatal("runtime removed payer confirmation")
		}
	})
	t.Run("doctor_on_duty_takes_over_and_responsible_doctor_delegates_IGD_patient", func(t *testing.T) {
		staffOf := map[string]string{doctorUser: doctorStaff, secondDoctorUser: secondDoctorStaff}
		s.ports.DoctorStaffForUser = func(_ context.Context, tx *gorm.DB, f, user string) (string, error) {
			if !epTx(tx) || f != fac || staffOf[user] == "" {
				return "", errors.New("no doctor staff")
			}
			return staffOf[user], nil
		}
		s.ports.ListReferences = func(context.Context, *gorm.DB, string, string, int, int) ([]json.RawMessage, error) {
			return []json.RawMessage{epJSON(map[string]string{"id": doctorStaff, "name": "Synthetic A"}), epJSON(map[string]string{"id": secondDoctorStaff, "name": "Synthetic B"}), epJSON(map[string]string{"id": id(), "name": "Synthetic inactive"})}, nil
		}
		grants := []string{"episodes.read", "episodes.clinical"}
		first := identityapi.Principal{ID: doctorUser, FacilityID: fac, UnitID: unit, Role: "clinician", Permissions: grants}
		onDuty := identityapi.Principal{ID: secondDoctorUser, FacilityID: fac, UnitID: unit, Role: "clinician", Permissions: grants}
		otherUnit := identityapi.Principal{ID: secondDoctorUser, FacilityID: fac, UnitID: ward, Role: "clinician", Permissions: grants}
		v, _, e := create(admin, input(patients[6], "emergency"))
		must(e)
		if !s.unitDoctor(onDuty, v) || s.unitDoctor(otherUnit, v) {
			t.Fatal("board visibility must follow the doctor's own IGD unit")
		}
		if _, _, e := s.takeOver(ctx, otherUnit, v.ID, action(patients[6], v.Version), "test"); e == nil {
			t.Fatal("doctor of another unit took over")
		}
		if _, _, e := s.takeOver(ctx, first, v.ID, action(patients[6], v.Version), "test"); e == nil {
			t.Fatal("responsible doctor took over own patient")
		}
		if _, _, e := s.takeOver(ctx, onDuty, v.ID, action(patients[6], v.Version+1), "test"); e == nil {
			t.Fatal("stale version accepted")
		}
		in := action(patients[6], v.Version)
		if _, _, e := s.takeOver(ctx, onDuty, v.ID, in, "test"); e != nil {
			t.Fatal(e)
		}
		if _, replay, e := s.takeOver(ctx, onDuty, v.ID, in, "test"); e != nil || !replay {
			t.Fatalf("take-over retry not idempotent: %v", e)
		}
		v = get(v.ID)
		if v.DoctorUserID != secondDoctorUser || v.DoctorStaffID != secondDoctorStaff || v.Version != 2 {
			t.Fatalf("take-over result %+v", v)
		}
		var history EpisodeHistory
		must(db.Where("episode_id=? AND version=2", v.ID).Take(&history).Error)
		if history.Action != "doctor_taken_over" || history.ActorID != secondDoctorUser {
			t.Fatalf("history %+v", history)
		}
		var enc Encounter
		must(db.Where("facility_id=? AND id=?", fac, v.ID).Take(&enc).Error)
		if enc.DoctorStaffID != doctorStaff || enc.Version != 2 {
			t.Fatal("registration doctor on the encounter must stay unchanged")
		}

		// The previous doctor no longer delegates; the new one sees the
		// eligible candidates (not itself, not an unqualified doctor).
		if _, _, e := s.delegate(ctx, first, v.ID, action(patients[6], v.Version), doctorStaff, "test"); e == nil {
			t.Fatal("former doctor delegated")
		}
		candidates, e := s.doctorCandidates(ctx, onDuty, v.ID)
		must(e)
		if len(candidates) != 1 || candidates[0].ID != doctorStaff {
			t.Fatalf("candidates %+v", candidates)
		}
		if _, e := s.doctorCandidates(ctx, first, v.ID); e == nil {
			t.Fatal("non-responsible doctor listed candidates")
		}
		if _, _, e := s.delegate(ctx, onDuty, v.ID, action(patients[6], v.Version), id(), "test"); e == nil {
			t.Fatal("unqualified doctor received the patient")
		}
		if _, _, e := s.delegate(ctx, onDuty, v.ID, action(patients[6], v.Version), doctorStaff, "test"); e != nil {
			t.Fatal(e)
		}
		v = get(v.ID)
		if v.DoctorUserID != doctorUser || v.Version != 3 {
			t.Fatalf("delegation result %+v", v)
		}
		var delegated EpisodeHistory
		must(db.Where("episode_id=? AND version=3", v.ID).Take(&delegated).Error)
		if delegated.Action != "doctor_delegated" {
			t.Fatalf("history %+v", delegated)
		}

		// A recorded outcome freezes the responsible doctor.
		must(db.Exec("UPDATE frontdesk.episodes SET status='exited',clinical_outcome='discharged',outcome_at=?,outcome_document_id=?,physical_exited_at=?,version=version+1 WHERE id=?", now, doc(v, doctorUser, "discharge_summary", "discharged", ""), now, v.ID).Error)
		v = get(v.ID)
		if _, _, e := s.delegate(ctx, first, v.ID, action(patients[6], v.Version), secondDoctorStaff, "test"); e == nil {
			t.Fatal("doctor changed after the outcome")
		}
	})
	t.Run("consultation_co_care_and_inpatient_DPJP_transfer_F3", func(t *testing.T) {
		staffOf := map[string]string{doctorUser: doctorStaff, secondDoctorUser: secondDoctorStaff}
		s.ports.DoctorStaffForUser = func(_ context.Context, tx *gorm.DB, f, user string) (string, error) {
			if f != fac || staffOf[user] == "" {
				return "", errors.New("no doctor staff")
			}
			return staffOf[user], nil
		}
		s.ports.LookupDoctorAccount = func(_ context.Context, _ *gorm.DB, f, staff string) (DoctorRef, error) {
			for user, st := range staffOf {
				if f == fac && st == staff {
					return DoctorRef{ID: staff, UserID: user, Name: "Synthetic Consultant", Snapshot: epJSON(map[string]string{"id": staff, "name": "Synthetic Consultant"})}, nil
				}
			}
			return DoctorRef{}, errors.New("no account")
		}
		patient := id()
		must(db.Exec("INSERT INTO mpi.patients(id,facility_id,mrn,name,sex,identity_status,identity_kind,verification_source,created_by,updated_by) VALUES(?,?,?,'Synthetic Consult Patient','unknown','temporary','unknown','unknown',?,?)", patient, fac, patient, clerk, clerk).Error)
		v, _, e := create(admin, input(patient, "inpatient"))
		must(e)
		ask := func(p identityapi.Principal, kind, staff, question string) (EpisodeConsultation, error) {
			cur := get(v.ID)
			data, _, e := s.RequestConsultation(ctx, p, v.ID, consultRequest{EpisodeAction: action(patient, cur.Version), Kind: kind, DoctorStaffID: staff, Question: question}, "test")
			var out struct{ Item EpisodeConsultation }
			if e == nil {
				must(json.Unmarshal(data, &out))
			}
			return out.Item, e
		}
		respond := func(p identityapi.Principal, c EpisodeConsultation, decision, answer string) (EpisodeConsultation, error) {
			data, _, e := s.RespondConsultation(ctx, p, c.ID, consultResponse{EpisodeAction: action(patient, c.Version), Decision: decision, Answer: answer}, "test")
			var out struct{ Item EpisodeConsultation }
			if e == nil {
				must(json.Unmarshal(data, &out))
			}
			return out.Item, e
		}
		question := "Mohon pendapat tatalaksana sintetis pasien ini"
		if _, e := ask(secondDoctor, "consult", doctorStaff, question); e == nil {
			t.Fatal("non-DPJP requested a consultation")
		}
		if _, e := ask(doctor, "consult", secondDoctorStaff, "pendek"); e == nil {
			t.Fatal("short question accepted")
		}
		if _, e := ask(doctor, "consult", doctorStaff, question); e == nil {
			t.Fatal("consultation to the DPJP accepted")
		}
		if _, e := ask(doctor, "consult", id(), question); e == nil {
			t.Fatal("consultation to a doctor without account accepted")
		}
		consult, e := ask(doctor, "consult", secondDoctorStaff, question)
		must(e)
		if _, e := ask(doctor, "consult", secondDoctorStaff, question); e == nil {
			t.Fatal("second open consultation to the same doctor accepted")
		}
		member, e := s.CareTeamMember(ctx, db, fac, v.ID, secondDoctorUser)
		if e != nil || member.Role != "consultant" || member.StaffID != secondDoctorStaff {
			t.Fatalf("consultant access %+v %v", member, e)
		}
		if _, e := s.readableCtx(ctx, db, secondDoctor, v.ID); e != nil {
			t.Fatal("consultant could not read the episode", e)
		}
		if _, e := respond(doctor, consult, "answer", "Jawaban sintetis dari DPJP sendiri"); e == nil {
			t.Fatal("requester answered own consultation")
		}
		if _, e := respond(secondDoctor, consult, "accept", ""); e == nil {
			t.Fatal("consultation accepted instead of answered")
		}
		answered, e := respond(secondDoctor, consult, "answer", "Lanjutkan terapi sintetis, evaluasi 24 jam")
		must(e)
		if answered.Status != "answered" || answered.Version != 2 || answered.RespondedBy == nil {
			t.Fatalf("answer %+v", answered)
		}
		if _, e := s.CareTeamMember(ctx, db, fac, v.ID, secondDoctorUser); e == nil {
			t.Fatal("consultant kept access after answering")
		}
		if _, e := s.readableCtx(ctx, db, secondDoctor, v.ID); e == nil {
			t.Fatal("answered consultant still reads the episode")
		}
		if _, e := respond(secondDoctor, answered, "answer", "Jawaban kedua yang tidak boleh masuk"); e == nil {
			t.Fatal("consultation answered twice")
		}
		if e := db.Exec("UPDATE frontdesk.episode_consultations SET question='Pertanyaan diubah lewat SQL',version=version+1 WHERE id=?", consult.ID).Error; e == nil {
			t.Fatal("SQL rewrote the consultation question")
		}
		if e := db.Exec("DELETE FROM frontdesk.episode_consultations WHERE id=?", consult.ID).Error; e == nil {
			t.Fatal("consultation deleted")
		}

		coCare, e := ask(doctor, "co_care", secondDoctorStaff, question)
		must(e)
		coCare, e = respond(secondDoctor, coCare, "accept", "")
		must(e)
		if member, e = s.CareTeamMember(ctx, db, fac, v.ID, secondDoctorUser); e != nil || member.Role != "co_care" {
			t.Fatalf("co-care access %+v %v", member, e)
		}
		closeIn := action(patient, coCare.Version)
		closeIn.Reason = "Rawat bersama sintetis selesai, pasien stabil"
		data, _, e := s.CloseConsultation(ctx, secondDoctor, coCare.ID, closeIn, "test")
		must(e)
		var closed struct{ Item EpisodeConsultation }
		must(json.Unmarshal(data, &closed))
		if closed.Item.Status != "ended" || closed.Item.ClosedBy == nil {
			t.Fatalf("end co-care %+v", closed.Item)
		}
		if _, e := s.CareTeamMember(ctx, db, fac, v.ID, secondDoctorUser); e == nil {
			t.Fatal("co-care access survived the end")
		}

		transfer, e := ask(doctor, "transfer", secondDoctorStaff, "Alih DPJP sintetis ke dokter spesialis terkait")
		must(e)
		if _, e := ask(doctor, "transfer", secondDoctorStaff, question); e == nil {
			t.Fatal("second open transfer accepted")
		}
		before := get(v.ID)
		moved, e := respond(secondDoctor, transfer, "accept", "")
		must(e)
		after := get(v.ID)
		if moved.Status != "accepted" || after.DoctorUserID != secondDoctorUser || after.DoctorStaffID != secondDoctorStaff || after.Version != before.Version+1 {
			t.Fatalf("transfer result %+v %+v", moved, after)
		}
		var history EpisodeHistory
		must(db.Where("episode_id=? AND version=?", v.ID, after.Version).Take(&history).Error)
		if history.Action != "doctor_transferred" || history.EvidenceRef != "consultation:"+transfer.ID {
			t.Fatalf("transfer history %+v", history)
		}
		periods, e := s.DPJPPeriods(ctx, db, fac, v.ID)
		must(e)
		if len(periods) != 2 || periods[0].StaffID != doctorStaff || periods[0].To == nil || periods[1].StaffID != secondDoctorStaff || periods[1].To != nil {
			t.Fatalf("DPJP periods %+v", periods)
		}
		if _, e := ask(doctor, "consult", secondDoctorStaff, question); e == nil {
			t.Fatal("former DPJP still requests consultations")
		}
		active, e := base.ActiveInpatients(ctx, db, fac, 200)
		must(e)
		listed := false
		for _, row := range active {
			listed = listed || row.EncounterID == v.ID && row.EncounterKind == "inpatient"
		}
		if !listed {
			t.Fatal("waiting inpatient missing from billing inpatient list (F5)")
		}
	})
	t.Run("supporting_documents_link_clean_own_files_and_follow_episode_access", func(t *testing.T) {
		file := func(owner, status string) string {
			fid := id()
			must(db.Exec("INSERT INTO private_files.files(id,facility_id,unit_id,owner_id,storage_key,original_name,mime_type,byte_size,sha256,status) VALUES(?,?,?,?,?,'rujukan.pdf','application/pdf',10,?,?)", fid, fac, unit, owner, fid, strings.Repeat("a", 64), status).Error)
			return fid
		}
		served := ""
		s.ports.ServeFile = func(_ http.ResponseWriter, _ *http.Request, actor, f, fileID string) { served = actor + ":" + fileID }
		grants := []string{"episodes.read", "episodes.clinical", "files.write"}
		dpjp := identityapi.Principal{ID: doctorUser, FacilityID: fac, UnitID: unit, Role: "clinician", Permissions: grants}
		other := identityapi.Principal{ID: secondDoctorUser, FacilityID: fac, UnitID: unit, Role: "clinician", Permissions: grants}
		v, _, e := create(admin, input(patients[8], "emergency"))
		must(e)
		clean, quarantined, doctorsFile := file(clerk, "clean"), file(clerk, "quarantined"), file(doctorUser, "clean")
		in := episodeDocumentInput{FileID: clean, Kind: "referral", Title: "Surat rujukan puskesmas"}
		for name, bad := range map[string]episodeDocumentInput{
			"kind":        {FileID: clean, Kind: "x", Title: in.Title},
			"title":       {FileID: clean, Kind: "referral", Title: "ab"},
			"quarantined": {FileID: quarantined, Kind: "referral", Title: in.Title},
			"not owner":   {FileID: doctorsFile, Kind: "referral", Title: in.Title},
			"missing":     {FileID: id(), Kind: "referral", Title: in.Title},
		} {
			if _, e := s.attachDocument(ctx, admin, v.ID, bad, "test"); e == nil {
				t.Fatalf("%s accepted", name)
			}
		}
		d, e := s.attachDocument(ctx, admin, v.ID, in, "test")
		must(e)
		again, e := s.attachDocument(ctx, admin, v.ID, in, "test")
		if e != nil || again.ID != d.ID {
			t.Fatalf("retry not idempotent: %v", e)
		}
		if _, e := s.attachDocument(ctx, admin, v.ID, episodeDocumentInput{FileID: clean, Kind: "other", Title: "Judul lain"}, "test"); e == nil {
			t.Fatal("one file linked twice")
		}
		if _, e := s.attachDocument(ctx, other, v.ID, episodeDocumentInput{FileID: file(secondDoctorUser, "clean"), Kind: "other", Title: "Bukan DPJP"}, "test"); e == nil {
			t.Fatal("doctor who cannot read the episode attached a document")
		}
		mine, e := s.attachDocument(ctx, dpjp, v.ID, episodeDocumentInput{FileID: doctorsFile, Kind: "external_result", Title: "Hasil lab luar", Note: "Dari klinik"}, "test")
		must(e)

		items, e := s.documents(ctx, dpjp, v.ID)
		must(e)
		if len(items) != 2 || items[0].FileName != "rujukan.pdf" || items[0].AttachedByName == "" {
			t.Fatalf("documents %+v", items)
		}
		for _, item := range items {
			if item.CanWithdraw != (item.ID == mine.ID) {
				t.Fatalf("doctor may withdraw only own upload: %+v", item)
			}
		}
		if _, e := s.documents(ctx, other, v.ID); e == nil {
			t.Fatal("doctor who cannot read the episode listed documents")
		}
		if _, e := s.withdrawDocument(ctx, dpjp, v.ID, d.ID, "Salah unggah berkas", "test"); e == nil {
			t.Fatal("doctor withdrew another user's document")
		}
		if _, e := s.withdrawDocument(ctx, admin, v.ID, d.ID, "pendek", "test"); e == nil {
			t.Fatal("short reason accepted")
		}
		if f, e := s.documentFile(ctx, dpjp, v.ID, d.ID); e != nil || f != clean {
			t.Fatalf("download of active document: %v", e)
		}
		if _, e := s.withdrawDocument(ctx, admin, v.ID, d.ID, "Salah unggah berkas pasien", "test"); e != nil {
			t.Fatal(e)
		}
		if _, e := s.withdrawDocument(ctx, admin, v.ID, d.ID, "Salah unggah berkas pasien", "test"); e == nil {
			t.Fatal("document withdrawn twice")
		}
		if _, e := s.documentFile(ctx, dpjp, v.ID, d.ID); e == nil {
			t.Fatal("withdrawn document downloadable")
		}
		if _, e := s.documentFile(ctx, other, v.ID, mine.ID); e == nil {
			t.Fatal("doctor who cannot read the episode downloaded a document")
		}
		_ = served
		if e := db.Exec("UPDATE frontdesk.episode_documents SET title='Diubah' WHERE id=?", mine.ID).Error; e == nil {
			t.Fatal("runtime edited document link")
		}
		if e := db.Exec("DELETE FROM frontdesk.episode_documents WHERE id=?", mine.ID).Error; e == nil {
			t.Fatal("runtime deleted document link")
		}
		if documentsOpen(Episode{Status: "active", AdministrativeStatus: "completed"}) == nil || documentsOpen(Episode{Status: "cancelled", AdministrativeStatus: "registered"}) == nil || documentsOpen(Episode{Status: "exited", AdministrativeStatus: "registered"}) != nil {
			t.Fatal("documents open rule")
		}
	})
	t.Run("caller_rollback_and_current_actor_replay_do_not_leave_partial_history_or_events", func(t *testing.T) {
		in := input(patients[5], "emergency")
		sentinel := errors.New("synthetic caller rollback")
		_, _, e := s.operation(ctx, admin, "episode.rollback", in.EpisodeAction, in, false, nil, func(tx *gorm.DB) (any, error) {
			if _, e := s.create(ctx, tx, admin, in, "test"); e != nil {
				return nil, e
			}
			return nil, sentinel
		})
		if !errors.Is(e, sentinel) {
			t.Fatal("caller failure not propagated")
		}
		var n int64
		must(db.Model(&Episode{}).Where("original_patient_id=?", patients[5]).Count(&n).Error)
		if n != 0 {
			t.Fatal("caller rollback left episode")
		}
		must(db.Model(&episodeRequest{}).Where("facility_id=? AND operation='episode.rollback'", fac).Count(&n).Error)
		if n != 0 {
			t.Fatal("caller rollback left durable request")
		}
		v, _, e := create(admin, in)
		must(e)
		if e := db.Exec("UPDATE frontdesk.episode_history SET action='forged' WHERE episode_id=?", v.ID).Error; e == nil {
			t.Fatal("runtime edited history")
		}
		must(db.Exec("UPDATE iam.users SET active=false WHERE id=?", clerk).Error)
		if _, _, e := create(admin, in); e == nil {
			t.Fatal("inactive actor replay accepted")
		}
	})
}
