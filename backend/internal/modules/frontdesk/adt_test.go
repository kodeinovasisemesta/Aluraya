package frontdesk

import (
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/modules/mpi"
	"aluraya/backend/internal/platform/audit"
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

func TestADTRoomQuantity(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		mode    string
		elapsed time.Duration
		want    string
	}{{"per_hour_ceiling", time.Nanosecond, "1.0000"}, {"per_hour_ceiling", time.Hour, "1.0000"}, {"per_hour_ceiling", time.Hour + time.Nanosecond, "2.0000"}, {"elapsed_24h_ceiling", 24 * time.Hour, "1.0000"}, {"elapsed_24h_ceiling", 24*time.Hour + time.Nanosecond, "2.0000"}, {"per_hour_ceiling", 90 * time.Minute, "2.0000"}} {
		got, e := adtBillableQuantity(test.mode, start, start.Add(test.elapsed))
		if e != nil || got != test.want {
			t.Fatalf("exact elapsed quantity %s %s %v", test.mode, got, e)
		}
	}
	for _, mode := range []string{"per_calendar_day", "manual", "per_hour_ceiling"} {
		end := start
		if mode != "per_hour_ceiling" {
			end = start.Add(time.Hour)
		}
		if _, e := adtBillableQuantity(mode, start, end); e == nil {
			t.Fatal("unsupported or empty interval accepted")
		}
	}
}

func TestADTPostgresIntegration(t *testing.T) {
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
	id := func() string { v, e := audit.NewID(); must(e); return v }
	ctx := context.Background()
	fac, unit, ward, class, actor, reviewer, doctorUser, doctorUser2, doctorStaff, doctorStaff2 := id(), id(), id(), id(), id(), id(), id(), id(), id(), id()
	var clock atomic.Int64
	clock.Store(time.Now().UTC().Add(-4 * time.Hour).Truncate(time.Microsecond).UnixNano())
	now := func() time.Time { return time.Unix(0, clock.Load()).UTC() }
	advance := func(d time.Duration) { clock.Add(int64(d)) }
	for _, v := range []struct{ id, role string }{{actor, "admin"}, {reviewer, "admin"}, {doctorUser, "clinician"}, {doctorUser2, "clinician"}} {
		must(db.Exec("INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,'Synthetic ADT Actor','unused',?,?,?)", v.id, v.id+"@example.test", v.role, fac, unit).Error)
	}
	node := func(kind, parent, code string) string {
		n := id()
		if kind == "facility" {
			n = fac
		}
		var parentID *string
		if parent != "" {
			parentID = &parent
		}
		must(db.Exec("INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,?,?,?,'Synthetic ADT Master',?)", n, fac, kind, parentID, code, actor).Error)
		return n
	}
	node("facility", "", "SYN_ADT_FAC")
	must(db.Exec("INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'unit',?,'SYN_UNIT','Synthetic ADT Unit',?),(?,?,'unit',?,'SYN_WARD','Synthetic ADT Ward',?),(?,?,'service_class',?,'SYN_CLASS','Synthetic ADT Class',?)", unit, fac, fac, actor, ward, fac, fac, actor, class, fac, fac, actor).Error)
	room1, room2 := node("room", unit, "SYN_ROOM_A"), node("room", ward, "SYN_ROOM_B")
	master1, master2, master3 := node("bed", room1, "SYN_BED_A"), node("bed", room2, "SYN_BED_B"), node("bed", room1, "SYN_BED_C")
	refs := map[string]frontdeskapi.ADTBedReference{master1: {BedID: master1, RoomID: room1, UnitID: unit, BedCode: "SYN_BED_A", RoomCode: "SYN_ROOM_A", UnitCode: "SYN_UNIT", BedVersion: 1, RoomVersion: 1, UnitVersion: 1, Snapshot: aJSON(map[string]any{"bed_id": master1})}, master2: {BedID: master2, RoomID: room2, UnitID: ward, BedCode: "SYN_BED_B", RoomCode: "SYN_ROOM_B", UnitCode: "SYN_WARD", BedVersion: 1, RoomVersion: 1, UnitVersion: 1, Snapshot: aJSON(map[string]any{"bed_id": master2})}, master3: {BedID: master3, RoomID: room1, UnitID: unit, BedCode: "SYN_BED_C", RoomCode: "SYN_ROOM_A", UnitCode: "SYN_UNIT", BedVersion: 1, RoomVersion: 1, UnitVersion: 1, Snapshot: aJSON(map[string]any{"bed_id": master3})}}
	var masterActive, doctor2Active atomic.Bool
	masterActive.Store(true)
	doctor2Active.Store(true)
	patients := []string{id(), id(), id(), id(), id()}
	for _, p := range patients {
		must(db.Exec("INSERT INTO mpi.patients(id,facility_id,mrn,name,sex,identity_status,identity_kind,verification_source,created_by,updated_by)VALUES(?,?,?,'Synthetic Temporary ADT Patient','unknown','temporary','unknown','unknown',?,?)", p, fac, p, actor, actor).Error)
	}
	mpiSvc := mpi.New(db)
	payer, contract := id(), id()
	core := New(db, Ports{ResolveCoverage: func(ctx context.Context, tx *gorm.DB, f, g, c, classID string, at time.Time) (json.RawMessage, error) {
		if f != fac || g != payer || c != contract {
			return nil, errors.New("wrong coverage")
		}
		return aJSON(map[string]any{"pricing_status": "contract_reference", "guarantor_id": payer, "contract_id": contract}), nil
	}, MPIResolver: mpiSvc, MPIReferences: mpiSvc, MPIIdentitySnapshots: mpiSvc, MPIReferenceGroups: mpiSvc, ResolveUnit: func(_ context.Context, tx *gorm.DB, f, u string) (UnitRef, error) {
		if !aTx(tx) || f != fac || u != unit && u != ward {
			return UnitRef{}, errors.New("invalid unit")
		}
		return UnitRef{ID: u, Code: "SYN_UNIT", Version: 1}, nil
	}, ResolveDoctor: func(_ context.Context, tx *gorm.DB, f, d, u, a string, start, end time.Time) (DoctorRef, error) {
		if !aTx(tx) || f != fac || a != "SYN_ADT" || d == doctorStaff && u != unit || d == doctorStaff2 && (u != ward || !doctor2Active.Load()) || d != doctorStaff && d != doctorStaff2 {
			return DoctorRef{}, errors.New("invalid current doctor")
		}
		user := doctorUser
		if d == doctorStaff2 {
			user = doctorUser2
		}
		return DoctorRef{ID: d, UserID: user, UnitID: u, ActionCode: a, Name: "Synthetic Doctor", Version: 1}, nil
	}})
	episodes := NewEpisodes(db, EpisodePorts{Frontdesk: core, ResolveClass: func(_ context.Context, tx *gorm.DB, f, c string) (json.RawMessage, error) {
		if !aTx(tx) || f != fac || c != class {
			return nil, errors.New("invalid class")
		}
		return aJSON(map[string]any{"id": class}), nil
	}})
	episodes.now = now
	var captureFailure atomic.Bool
	var captures atomic.Int64
	svc := NewADT(db, ADTPorts{Episodes: episodes, MPIResolver: mpiSvc, MPIReferences: mpiSvc, MPIReferenceGroups: mpiSvc, ResolveBed: func(_ context.Context, tx *gorm.DB, f, b string) (frontdeskapi.ADTBedReference, error) {
		v, ok := refs[b]
		if !aTx(tx) || f != fac || !ok || !masterActive.Load() {
			return v, errors.New("invalid bed lineage")
		}
		return v, nil
	}, ResolveClass: func(_ context.Context, tx *gorm.DB, f, c string) (frontdeskapi.ADTClassReference, error) {
		if !aTx(tx) || f != fac || c != class {
			return frontdeskapi.ADTClassReference{}, errors.New("class mismatch")
		}
		return frontdeskapi.ADTClassReference{ID: class, Code: "SYN_CLASS", Version: 1, Snapshot: aJSON(map[string]any{"id": class})}, nil
	}, CaptureRoom: func(ctx context.Context, tx *gorm.DB, f, a string, in frontdeskapi.ADTRoomChargeInput, req string) (json.RawMessage, error) {
		if !aTx(tx) || f != fac || a != actor || in.Quantity == "" || !in.ExitedAt.After(in.OccupiedAt) || !in.OccurredAt.Equal(in.OccupiedAt) {
			return nil, errors.New("invalid room proof")
		}
		if valueOrEmpty(in.ContractID) != contract || valueOrEmpty(in.GuarantorID) != payer || in.ServiceClassID != class {
			return nil, errors.New("room coverage missing")
		}
		captures.Add(1)
		if _, e := outbox.Enqueue(ctx, tx, outbox.Input{FacilityID: fac, Kind: "frontdesk.adt.synthetic_capture.v1", SourceKey: in.StayID, Payload: aJSON(map[string]any{"quantity": in.Quantity})}); e != nil {
			return nil, e
		}
		if captureFailure.Load() {
			return nil, errors.New("injected Revenue/Finance failure")
		}
		return aJSON(map[string]any{"charge_id": id(), "status": "native_pending"}), nil
	}})
	svc.now = now
	episodes.SetPlacementGuard(svc.HasActivePlacement)
	admin := identityapi.Principal{ID: actor, FacilityID: fac, UnitID: unit, Role: "admin"}
	checker := identityapi.Principal{ID: reviewer, FacilityID: fac, UnitID: unit, Role: "admin"}
	action := func(version int64) ADTAction {
		return ADTAction{IdempotencyKey: id(), Version: version, Reason: "Synthetic ADT workflow; no real patient or room service", EvidenceRef: "SYN_PRIVATE_ADT_SOURCE"}
	}
	run := func(p identityapi.Principal, op string, a ADTAction, input any, guard func(*gorm.DB) error, fn func(*gorm.DB) (any, error)) (json.RawMessage, bool, error) {
		return svc.operation(ctx, p, op, a, input, guard, fn)
	}
	episodeGet := func(episode string) Episode {
		var v Episode
		must(db.Where("facility_id=? AND id=?", fac, episode).Take(&v).Error)
		return v
	}
	contextFor := func(ep string) ADTContext {
		v := episodeGet(ep)
		return ADTContext{EpisodePatientContext: frontdeskapi.EpisodePatientContext{PatientID: v.OriginalPatientID, PatientVersion: 1, IdentityConfirmed: true}, EpisodeID: v.ID, EpisodeVersion: v.Version}
	}
	createEpisode := func(patient string) Episode {
		in := EpisodeInput{EpisodeAction: EpisodeAction{EpisodePatientContext: frontdeskapi.EpisodePatientContext{PatientID: patient, PatientVersion: 1, IdentityConfirmed: true}, IdempotencyKey: id(), Reason: "Synthetic waiting inpatient before actual bed placement", EvidenceRef: "SYN_EPISODE"}, Kind: "inpatient", UnitID: unit, DoctorStaffID: doctorStaff, ActionCode: "SYN_ADT", RegisteredAt: now().Add(-time.Hour)}
		raw, _, e := episodes.operation(ctx, admin, "adt-test-episode", in.EpisodeAction, in, false, nil, func(tx *gorm.DB) (any, error) {
			v, e := episodes.create(ctx, tx, admin, in, "test")
			return map[string]any{"item": v}, e
		})
		must(e)
		var result struct {
			Item Episode `json:"item"`
		}
		must(json.Unmarshal(raw, &result))
		return result.Item
	}
	getBed := func(b string) ADTBed {
		var v ADTBed
		must(db.Where("facility_id=? AND id=?", fac, b).Take(&v).Error)
		return v
	}
	getAdmission := func(a string) ADTAdmission {
		var v ADTAdmission
		must(db.Where("facility_id=? AND id=?", fac, a).Take(&v).Error)
		return v
	}
	getAllocation := func(a string) ADTAllocation {
		var v ADTAllocation
		must(db.Where("facility_id=? AND id=?", fac, a).Take(&v).Error)
		return v
	}
	createAdmission := func(ep Episode) ADTAdmission {
		in := ADTAdmissionInput{ADTAction: action(0), ADTContext: contextFor(ep.ID), UnitID: unit, ServiceClassID: class}
		raw, _, e := run(admin, "adt-test-admission", in.ADTAction, in, svc.guard(ctx, admin, in.ADTContext), func(tx *gorm.DB) (any, error) { return svc.createAdmission(ctx, tx, admin, in, "test") })
		must(e)
		var result struct {
			Item ADTAdmission `json:"item"`
		}
		must(json.Unmarshal(raw, &result))
		return result.Item
	}
	register := func(master string) ADTBed {
		in := ADTBedInput{ADTAction: action(0), BedID: master, ServiceClassID: class}
		raw, _, e := run(admin, "adt-test-register", in.ADTAction, in, nil, func(tx *gorm.DB) (any, error) { return svc.registerBed(ctx, tx, admin, in, "test") })
		must(e)
		var result struct {
			Item ADTBed `json:"item"`
		}
		must(json.Unmarshal(raw, &result))
		return result.Item
	}
	changeBed := func(p identityapi.Principal, bed ADTBed, status string) error {
		in := ADTBedStatusInput{ADTAction: action(bed.Version), Status: status, EffectiveAt: now()}
		_, _, e := run(p, "adt-test-status:"+bed.ID, in.ADTAction, in, nil, func(tx *gorm.DB) (any, error) { return svc.changeBed(ctx, tx, p, bed.ID, in, "test") })
		return e
	}
	var bed1, bed2, bed3 ADTBed
	var epA, epB Episode
	var admA, admB ADTAdmission
	var source, target ADTAllocation
	var policy ADTRoomPolicy
	t.Run("configured_beds_require_current_owner_lineage_and_independent_ready_inspection", func(t *testing.T) {
		bed1, bed2, bed3 = register(master1), register(master2), register(master3)
		if bed1.State != "blocked" {
			t.Fatal("new bed silently ready")
		}
		advance(time.Minute)
		if e := changeBed(admin, bed1, "ready"); e == nil {
			t.Fatal("self inspection accepted")
		}
		if e := db.Model(&ADTBed{}).Where("id=?", bed1.ID).Updates(map[string]any{"state": "ready", "ready_at": now(), "last_state_at": now(), "last_state_actor": actor, "version": bed1.Version + 1}).Error; e == nil {
			t.Fatal("database accepted self ready inspection")
		}
		for _, bed := range []ADTBed{bed1, bed2, bed3} {
			must(changeBed(checker, bed, "ready"))
		}
		bed1, bed2, bed3 = getBed(bed1.ID), getBed(bed2.ID), getBed(bed3.ID)
		masterActive.Store(false)
		in := ADTBedStatusInput{ADTAction: action(bed1.Version), Status: "blocked", EffectiveAt: now()}
		if _, _, e := run(admin, "inactive-master", in.ADTAction, in, nil, func(tx *gorm.DB) (any, error) { return svc.changeBed(ctx, tx, admin, bed1.ID, in, "test") }); e == nil {
			t.Fatal("inactive owner accepted")
		}
		masterActive.Store(true)
	})
	t.Run("parallel_last_bed_reservation_and_current_patient_replay_produce_one_claim", func(t *testing.T) {
		epA, epB = createEpisode(patients[0]), createEpisode(patients[1])
		admA, admB = createAdmission(epA), createAdmission(epB)
		var wg sync.WaitGroup
		success := make(chan struct {
			admission  ADTAdmission
			allocation ADTAllocation
			input      ADTPlacementInput
		}, 2)
		failures := make(chan error, 2)
		for _, adm := range []ADTAdmission{admA, admB} {
			a := adm
			wg.Add(1)
			go func() {
				defer wg.Done()
				in := ADTPlacementInput{ADTAction: action(a.Version), ADTContext: contextFor(a.EpisodeID), BedID: bed1.ID, ExpiresAt: now().Add(10 * time.Minute)}
				raw, _, e := run(admin, "race-reserve:"+a.ID, in.ADTAction, in, svc.guard(ctx, admin, in.ADTContext), func(tx *gorm.DB) (any, error) { return svc.reserve(ctx, tx, admin, a.ID, in, "test") })
				if e != nil {
					failures <- e
					return
				}
				var result struct {
					Item ADTAllocation `json:"item"`
				}
				must(json.Unmarshal(raw, &result))
				success <- struct {
					admission  ADTAdmission
					allocation ADTAllocation
					input      ADTPlacementInput
				}{a, result.Item, in}
			}()
		}
		wg.Wait()
		if len(success) != 1 || len(failures) != 1 {
			t.Fatal("last bed has multiple winners")
		}
		winner := <-success
		source = winner.allocation
		if winner.admission.ID != admA.ID {
			admA, admB = admB, admA
			epA, epB = epB, epA
		}
		raw, replayed, e := run(admin, "race-reserve:"+admA.ID, winner.input.ADTAction, winner.input, svc.guard(ctx, admin, winner.input.ADTContext), func(tx *gorm.DB) (any, error) { return svc.reserve(ctx, tx, admin, admA.ID, winner.input, "test") })
		must(e)
		if !replayed || !strings.Contains(string(raw), source.ID) {
			t.Fatal("lost response changed source")
		}
		var n int64
		must(db.Model(&ADTAllocation{}).Where("facility_id=? AND bed_id=?", fac, bed1.ID).Count(&n).Error)
		if n != 1 {
			t.Fatal("duplicate hold")
		}
		advance(time.Second)
		admA = getAdmission(admA.ID)
		in := ADTPlacementInput{ADTAction: action(admA.Version), ADTContext: contextFor(epA.ID), BedID: bed1.ID, EffectiveAt: now()}
		raw, _, e = run(admin, "place-winner", in.ADTAction, in, svc.guard(ctx, admin, in.ADTContext), func(tx *gorm.DB) (any, error) { return svc.place(ctx, tx, admin, admA.ID, in, "test") })
		must(e)
		var placed struct {
			Item ADTAllocation `json:"item"`
		}
		must(json.Unmarshal(raw, &placed))
		source = placed.Item
		if source.ID != winner.allocation.ID || source.OccupiedAt == nil || !source.OccupiedAt.After(source.ClaimStartAt) {
			t.Fatal("hold duration became physical stay")
		}
		epA = episodeGet(epA.ID)
		if epA.Status != "active" {
			t.Fatal("episode not activated")
		}
	})
	plan := func() (ADTTransfer, error) {
		in := ADTTransferInput{ADTAction: action(getAllocation(source.ID).Version), ADTContext: contextFor(epA.ID), SourceAllocationID: source.ID, TargetBedID: bed2.ID, ExpiresAt: now().Add(time.Minute), TargetDoctorStaffID: doctorStaff2, TargetActionCode: "SYN_ADT"}
		raw, _, e := run(admin, "transfer-plan", in.ADTAction, in, svc.guard(ctx, admin, in.ADTContext), func(tx *gorm.DB) (any, error) { return svc.createTransfer(ctx, tx, admin, in, "test") })
		var result struct {
			Item ADTTransfer `json:"item"`
		}
		if e == nil {
			e = json.Unmarshal(raw, &result)
		}
		return result.Item, e
	}
	receive := func(p identityapi.Principal, v ADTTransfer) error {
		in := ADTPatientAction{ADTAction: action(v.Version), ADTContext: contextFor(epA.ID), EffectiveAt: now()}
		raw, _, e := run(p, "transfer-receive:"+v.ID, in.ADTAction, in, svc.guard(ctx, p, in.ADTContext), func(tx *gorm.DB) (any, error) { return svc.receiveTransfer(ctx, tx, p, v.ID, in, "test") })
		if e == nil {
			var result struct {
				Source ADTAllocation `json:"source"`
				Target ADTAllocation `json:"target"`
			}
			e = json.Unmarshal(raw, &result)
			source, target = result.Source, result.Target
		}
		return e
	}
	cancel := func(v ADTTransfer) ADTTransfer {
		in := ADTPatientAction{ADTAction: action(v.Version), ADTContext: contextFor(epA.ID)}
		raw, _, e := run(admin, "transfer-cancel:"+v.ID, in.ADTAction, in, svc.guard(ctx, admin, in.ADTContext), func(tx *gorm.DB) (any, error) { return svc.cancelTransfer(ctx, tx, admin, v.ID, in, "test") })
		must(e)
		var result struct {
			Item ADTTransfer `json:"item"`
		}
		must(json.Unmarshal(raw, &result))
		return result.Item
	}
	t.Run("cancelled_and_expired_transfer_preserve_source_until_independent_receive", func(t *testing.T) {
		advance(time.Second)
		v, e := plan()
		must(e)
		holdSource := getAllocation(v.TargetAllocationID)
		for _, bad := range []map[string]any{
			{"claim_end_at": holdSource.ClaimEndAt.Add(time.Hour), "version": holdSource.Version + 1},
			{"status": "cancelled", "claim_end_at": holdSource.ClaimEndAt.Add(time.Hour), "version": holdSource.Version + 1},
			{"status": "expired", "claim_end_at": holdSource.ClaimEndAt.Add(-time.Second), "version": holdSource.Version + 1},
			{"status": "occupied", "occupied_at": holdSource.ClaimEndAt.Add(time.Minute), "claim_end_at": nil, "version": holdSource.Version + 1},
		} {
			e := db.Model(&ADTAllocation{}).Where("id=?", holdSource.ID).Updates(bad).Error
			var state interface{ SQLState() string }
			if e == nil || !errors.As(e, &state) || state.SQLState() != "23514" {
				t.Fatalf("database accepted hold deadline/lifecycle rewrite: %v", e)
			}
		}
		if e = receive(admin, v); e == nil {
			t.Fatal("sender accepted own transfer")
		}
		cancel(v)
		old := getAllocation(source.ID)
		if old.Status != "occupied" || old.ExitedAt != nil || episodeGet(epA.ID).UnitID != unit {
			t.Fatal("cancel closed source")
		}
		advance(time.Second)
		v, e = plan()
		must(e)
		advance(2 * time.Minute)
		if e = receive(checker, v); e == nil {
			t.Fatal("expired target hold resurrected")
		}
		hold := getAllocation(v.TargetAllocationID)
		expiry := ADTPatientAction{ADTAction: action(hold.Version), ADTContext: contextFor(epA.ID)}
		_, _, e = run(admin, "expire-transfer-hold", expiry.ADTAction, expiry, svc.guard(ctx, admin, expiry.ADTContext), func(tx *gorm.DB) (any, error) { return svc.expire(ctx, tx, admin, hold.ID, expiry, "test") })
		must(e)
		cancelled := cancel(v)
		if cancelled.Status != "expired" || getAllocation(source.ID).Status != "occupied" {
			t.Fatal("expired transfer lost original bed")
		}
		advance(time.Second)
		v, e = plan()
		must(e)
		advance(time.Second)
		doctor2Active.Store(false)
		if e = receive(checker, v); e == nil {
			t.Fatal("inactive target qualification accepted")
		}
		if getAllocation(source.ID).Status != "occupied" || episodeGet(epA.ID).UnitID != unit {
			t.Fatal("owner failure left partial transfer")
		}
		doctor2Active.Store(true)
		must(receive(checker, v))
		epA = episodeGet(epA.ID)
		if epA.UnitID != ward || epA.DoctorUserID != doctorUser2 || getBed(bed1.ID).State != "cleaning" || target.Status != "occupied" {
			t.Fatal("transfer did not commit location relation and cleaning atomically")
		}
		must(db.Transaction(func(tx *gorm.DB) error {
			ref, e := core.LookupEncounter(ctx, tx, fac, epA.ID)
			if e != nil {
				return e
			}
			if ref.DoctorUserID != doctorUser2 || ref.UnitID != ward {
				t.Fatal("clinical lookup kept old relation")
			}
			return nil
		}))
	})
	t.Run("all_historical_ranges_reject_backdated_overlap_even_after_release_and_current_cleaning", func(t *testing.T) {
		closed := getAllocation(source.ID)
		for _, variant := range []string{"historical_bed", "physical_patient", "physical_episode"} {
			forged := closed
			forged.ID = id()
			forged.Version = 1
			forged.CreatedAt = now()
			forged.UpdatedAt = now()
			if variant == "historical_bed" {
				forged.EpisodeID = epB.ID
				forged.OriginalPatientID = epB.OriginalPatientID
				forged.CanonicalPatientID = epB.CanonicalPatientID
			} else {
				forged.BedID = bed3.ID
				if variant == "physical_patient" {
					forged.EpisodeID = epB.ID
				}
			}
			if e := db.Create(&forged).Error; e == nil {
				t.Fatal("database accepted range collision", variant)
			}
		}
		advance(time.Minute)
		must(changeBed(admin, getBed(bed1.ID), "ready"))
		in := ADTPlacementInput{ADTAction: action(getAdmission(admB.ID).Version), ADTContext: contextFor(epB.ID), BedID: bed1.ID, EffectiveAt: closed.ClaimStartAt}
		if _, _, e := run(admin, "historical-before-ready", in.ADTAction, in, svc.guard(ctx, admin, in.ADTContext), func(tx *gorm.DB) (any, error) { return svc.place(ctx, tx, admin, admB.ID, in, "test") }); e == nil {
			t.Fatal("retroactive stay bypassed last readiness inspection")
		}
	})
	t.Run("clinical_outcome_and_physical_exit_remain_separate_from_unpaid_billing", func(t *testing.T) {
		advance(90 * time.Minute)
		in := ADTPatientAction{ADTAction: action(target.Version), ADTContext: contextFor(epA.ID), EffectiveAt: now()}
		if _, _, e := run(admin, "exit-no-outcome", in.ADTAction, in, svc.guard(ctx, admin, in.ADTContext), func(tx *gorm.DB) (any, error) { return svc.exit(ctx, tx, admin, target.ID, in, "test") }); e == nil {
			t.Fatal("physical exit without clinical outcome")
		}
		documentID := id()
		must(db.Exec("INSERT INTO emr.documents(id,facility_id,encounter_id,original_patient_id,canonical_patient_id,kind,title,content,occurred_at,status,version,author_id,author_snapshot,patient_snapshot,context_snapshot,finalized_at,finalized_by,sha256,attestation,created_at,updated_at)VALUES(?,?,?,?,?,'discharge_summary','Synthetic discharge','{\"summary\":\"Synthetic discharge\"}',?,'final',1,?,'{}','{}','{}',?,?,?,'{\"method\":\"authenticated_local_attestation\"}',?,?)", documentID, fac, epA.ID, epA.OriginalPatientID, epA.CanonicalPatientID, now(), doctorUser2, now(), doctorUser2, strings.Repeat("a", 64), now(), now()).Error)
		episodes.ports.LookupClinicalProof = func(_ context.Context, tx *gorm.DB, f, a string, input frontdeskapi.EpisodeClinicalProofInput) (frontdeskapi.EpisodeClinicalReference, error) {
			if !aTx(tx) || f != fac || a != doctorUser2 || input.DocumentID != documentID {
				return frontdeskapi.EpisodeClinicalReference{}, errors.New("clinical proof mismatch")
			}
			return frontdeskapi.EpisodeClinicalReference{DocumentID: documentID, SHA256: strings.Repeat("a", 64), Kind: "discharge_summary", Status: "final", OccurredAt: now()}, nil
		}
		doctor := identityapi.Principal{ID: doctorUser2, FacilityID: fac, UnitID: ward, Role: "clinician"}
		ep := episodeGet(epA.ID)
		clinical := EpisodeAction{EpisodePatientContext: in.EpisodePatientContext, IdempotencyKey: id(), Version: ep.Version, Reason: in.Reason, EvidenceRef: in.EvidenceRef}
		must(db.Transaction(func(tx *gorm.DB) error {
			_, e := episodes.clinical(ctx, tx, doctor, ep.ID, clinical, documentID, "discharged", "", now(), "test")
			return e
		}))
		advance(time.Second)
		in.ADTContext = contextFor(epA.ID)
		in.EffectiveAt = now()
		raw, _, e := run(admin, "exit-with-outcome", in.ADTAction, in, svc.guard(ctx, admin, in.ADTContext), func(tx *gorm.DB) (any, error) { return svc.exit(ctx, tx, admin, target.ID, in, "test") })
		must(e)
		var result struct {
			Item ADTAllocation `json:"item"`
		}
		must(json.Unmarshal(raw, &result))
		target = result.Item
		epA = episodeGet(epA.ID)
		if epA.Status != "exited" || target.Status != "closed" || getBed(bed2.ID).State != "cleaning" {
			t.Fatal("clinical exit failed location/cleaning separation")
		}
		var financial string
		must(db.Table("frontdesk.encounters").Select("financial_status").Where("id=?", epA.ID).Scan(&financial).Error)
		if financial != "not_invoiced" {
			t.Fatal("test source unexpectedly financially cleared")
		}
	})
	t.Run("room_policy_two_party_exact_closed_occupied_quantity_and_owner_rollback", func(t *testing.T) {
		in := ADTPolicyInput{ADTAction: action(0), Code: "SYN_HOURLY", Name: "Synthetic approved hourly charge units", Mode: "per_hour_ceiling"}
		raw, _, e := run(admin, "policy-create", in.ADTAction, in, nil, func(tx *gorm.DB) (any, error) { return svc.createPolicy(ctx, tx, admin, in, "test") })
		must(e)
		var result struct {
			Item ADTRoomPolicy `json:"item"`
		}
		must(json.Unmarshal(raw, &result))
		policy = result.Item
		a := action(policy.Version)
		raw, _, e = run(admin, "policy-submit", a, a, nil, func(tx *gorm.DB) (any, error) {
			return svc.decidePolicy(ctx, tx, admin, policy.ID, "submit", a, "test")
		})
		must(e)
		must(json.Unmarshal(raw, &result))
		policy = result.Item
		a = action(policy.Version)
		if _, _, e = run(admin, "policy-self", a, a, nil, func(tx *gorm.DB) (any, error) {
			return svc.decidePolicy(ctx, tx, admin, policy.ID, "approve", a, "test")
		}); e == nil {
			t.Fatal("self policy review accepted")
		}
		a = action(policy.Version)
		raw, _, e = run(checker, "policy-approve", a, a, nil, func(tx *gorm.DB) (any, error) {
			return svc.decidePolicy(ctx, tx, checker, policy.ID, "approve", a, "test")
		})
		must(e)
		must(json.Unmarshal(raw, &result))
		policy = result.Item
		charge := ADTChargeInput{ADTAction: action(target.Version), ADTContext: contextFor(epA.ID), PolicyID: policy.ID, TariffID: id()}
		if e = db.Transaction(func(tx *gorm.DB) error { _, e := svc.chargeRoom(ctx, tx, admin, target.ID, charge, "test"); return e }); e == nil || captures.Load() != 0 {
			t.Fatal("room billed before payer confirmation")
		}
		must(db.Transaction(func(tx *gorm.DB) error {
			_, err := episodes.completeCoverage(ctx, tx, admin, epA.ID, episodeCoverageInput{EpisodeAction: EpisodeAction{Version: charge.EpisodeVersion, Reason: "Synthetic payer confirmation", EvidenceRef: "SYN_PROOF"}, Coverage: CoverageSelection{Mode: "payer", GuarantorID: payer, ContractID: contract}}, "test")
			return err
		}))
		charge.ADTContext = contextFor(epA.ID)
		wrongID := id()
		charge.ContractID = &wrongID
		if e = db.Transaction(func(tx *gorm.DB) error { _, e := svc.chargeRoom(ctx, tx, admin, target.ID, charge, "test"); return e }); e == nil || captures.Load() != 0 {
			t.Fatal("room billed against a different contract")
		}
		charge.ContractID = nil
		captureFailure.Store(true)
		if _, _, e = run(admin, "room-charge", charge.ADTAction, charge, svc.guard(ctx, admin, charge.ADTContext), func(tx *gorm.DB) (any, error) { return svc.chargeRoom(ctx, tx, admin, target.ID, charge, "test") }); e == nil {
			t.Fatal("Revenue failure ignored")
		}
		if getAllocation(target.ID).ChargeID != nil {
			t.Fatal("failed owner left room charge")
		}
		var count int64
		must(db.Table("platform.outbox_events").Where("facility_id=? AND kind='frontdesk.adt.synthetic_capture.v1'", fac).Count(&count).Error)
		if count != 0 {
			t.Fatal("owner transaction did not roll back")
		}
		captureFailure.Store(false)
		raw, _, e = run(admin, "room-charge", charge.ADTAction, charge, svc.guard(ctx, admin, charge.ADTContext), func(tx *gorm.DB) (any, error) { return svc.chargeRoom(ctx, tx, admin, target.ID, charge, "test") })
		must(e)
		var charged struct {
			Item ADTAllocation `json:"item"`
		}
		must(json.Unmarshal(raw, &charged))
		target = charged.Item
		expected, e := adtBillableQuantity(policy.Mode, *target.OccupiedAt, *target.ExitedAt)
		must(e)
		if target.ChargeQuantity == nil || *target.ChargeQuantity != expected || expected != "2.0000" {
			t.Fatal("hold or rounding corrupted quantity")
		}
		_, replay, e := run(admin, "room-charge", charge.ADTAction, charge, svc.guard(ctx, admin, charge.ADTContext), func(tx *gorm.DB) (any, error) { return svc.chargeRoom(ctx, tx, admin, target.ID, charge, "test") })
		must(e)
		if !replay {
			t.Fatal("room replay duplicated capture")
		}
		if captures.Load() != 2 {
			t.Fatal("unexpected capture attempts")
		}
		charge.ADTAction = action(target.Version)
		if _, _, e = run(admin, "room-charge-again", charge.ADTAction, charge, svc.guard(ctx, admin, charge.ADTContext), func(tx *gorm.DB) (any, error) { return svc.chargeRoom(ctx, tx, admin, target.ID, charge, "test") }); e == nil {
			t.Fatal("different key charged same stay again")
		}
		must(db.Transaction(func(tx *gorm.DB) error {
			proof, e := svc.LookupRoomBillingSource(ctx, tx, fac, target.ID)
			if e == nil && !strings.Contains(string(proof), expected) {
				t.Fatal("billing source quantity lost")
			}
			return e
		}))
	})
	t.Run("expired_hold_is_read_derived_until_explicit_review_and_history_remains", func(t *testing.T) {
		admB = getAdmission(admB.ID)
		in := ADTPlacementInput{ADTAction: action(admB.Version), ADTContext: contextFor(epB.ID), BedID: bed3.ID, ExpiresAt: now().Add(time.Minute)}
		raw, _, e := run(admin, "expiry-reserve", in.ADTAction, in, svc.guard(ctx, admin, in.ADTContext), func(tx *gorm.DB) (any, error) { return svc.reserve(ctx, tx, admin, admB.ID, in, "test") })
		must(e)
		var result struct {
			Item ADTAllocation `json:"item"`
		}
		must(json.Unmarshal(raw, &result))
		hold := result.Item
		advance(2 * time.Minute)
		if svc.readAllocation(hold).EffectiveStatus != "expired" || getAllocation(hold.ID).Status != "reserved" {
			t.Fatal("expiry read wrote state or ignored clock")
		}
		a := ADTPatientAction{ADTAction: action(hold.Version), ADTContext: contextFor(epB.ID)}
		raw, _, e = run(admin, "expiry-ack", a.ADTAction, a, svc.guard(ctx, admin, a.ADTContext), func(tx *gorm.DB) (any, error) { return svc.expire(ctx, tx, admin, hold.ID, a, "test") })
		must(e)
		must(json.Unmarshal(raw, &result))
		if result.Item.Status != "expired" || !result.Item.ClaimEndAt.Equal(*hold.ClaimEndAt) {
			t.Fatal("expiry destroyed historic reservation interval")
		}
	})
	t.Run("source_immutability_current_actor_and_late_caller_rollback", func(t *testing.T) {
		if e := db.Model(&ADTAllocation{}).Where("id=?", target.ID).Updates(map[string]any{"claim_start_at": now().Add(-24 * time.Hour), "version": target.Version + 1}).Error; e == nil {
			t.Fatal("runtime rewrote allocation source")
		}
		if e := db.Model(&ADTHistory{}).Where("facility_id=?", fac).Update("action", "tampered").Error; e == nil {
			t.Fatal("runtime rewrote history")
		}
		if e := db.Where("facility_id=?", fac).Delete(&ADTHistory{}).Error; e == nil {
			t.Fatal("runtime deleted history")
		}
		in := ADTBedInput{ADTAction: action(0), BedID: id(), ServiceClassID: class}
		var before int64
		must(db.Model(&adtRequest{}).Where("facility_id=?", fac).Count(&before).Error)
		_, _, e := run(admin, "late-rollback", in.ADTAction, in, nil, func(tx *gorm.DB) (any, error) {
			if e := svc.record(ctx, tx, admin, "probe", in.BedID, 1, "caller_rollback", map[string]any{"id": in.BedID}, in.ADTAction, "test"); e != nil {
				return nil, e
			}
			return nil, errors.New("injected late persistence failure")
		})
		if e == nil {
			t.Fatal("rollback sentinel lost")
		}
		var after int64
		must(db.Model(&adtRequest{}).Where("facility_id=?", fac).Count(&after).Error)
		if before != after {
			t.Fatal("failed caller saved request")
		}
		must(db.Model(&ADTHistory{}).Where("facility_id=? AND object_id=?", fac, in.BedID).Count(&after).Error)
		if after != 0 {
			t.Fatal("failed caller kept history")
		}
		must(db.Exec("UPDATE iam.users SET active=false WHERE id=?", actor).Error)
		if _, _, e = run(admin, "inactive-replay", in.ADTAction, in, nil, func(tx *gorm.DB) (any, error) { return map[string]any{}, nil }); e == nil {
			t.Fatal("inactive actor mutated ADT")
		}
		var details string
		must(db.Raw("SELECT COALESCE(jsonb_agg(details)::text,'[]') FROM audit.events WHERE facility_id=?", fac).Scan(&details).Error)
		if strings.Contains(details, "SYN_PRIVATE_ADT_SOURCE") {
			t.Fatal("generic audit leaked private evidence")
		}
	})
}
