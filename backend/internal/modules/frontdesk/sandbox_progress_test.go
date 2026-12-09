package frontdesk

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/satusehat"
	"gorm.io/gorm"
)

type progressPartnerStub struct {
	*sandboxVisitPartner
	update, check func(satusehat.EncounterProgressInput) satusehat.EncounterOutcome
}

func (m progressPartnerStub) CanReconcileEncounterProgress(f string, in satusehat.EncounterProgressInput) bool {
	return m.CanReconcileEncounter(f, in.Registration)
}
func (m progressPartnerStub) UpdateEncounterProgress(_ context.Context, _ string, in satusehat.EncounterProgressInput) satusehat.EncounterOutcome {
	return m.update(in)
}
func (m progressPartnerStub) ReconcileEncounterProgress(_ context.Context, _ string, in satusehat.EncounterProgressInput) satusehat.EncounterOutcome {
	return m.check(in)
}

func testSandboxProgress(t *testing.T, svc *Service, p identityapi.Principal, enc Encounter) {
	t.Helper()
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	partner := &progressPartnerStub{sandboxVisitPartner: &sandboxVisitPartner{facility: p.FacilityID, mapping: satusehat.EncounterMapping{
		OrganizationID: "10000004", PractitionerID: "10009880728", LocationID: wfID(),
	}}}
	var sourceVersion int64 = 1
	reg := sandboxRegistration{svc, partner, func(context.Context, *gorm.DB, string, string) (string, int64, error) {
		return "P02478375538", sourceVersion, nil
	}}
	progress := sandboxProgress{reg, partner}
	read := func() registrationView {
		v, err := progress.read(ctx, p, enc.ID, "test")
		must(err)
		return v
	}
	act := func(action string, v registrationView) registrationView {
		out, err := progress.act(ctx, p, enc.ID, "test", registrationCommand{action, v.ReviewToken})
		must(err)
		return out
	}
	conflict := func(action string, v registrationView) {
		t.Helper()
		_, err := progress.act(ctx, p, enc.ID, "test", registrationCommand{action, v.ReviewToken})
		var problem *frontdeskProblem
		if !errors.As(err, &problem) || problem.Status != 409 {
			t.Fatalf("expected progress conflict: %v", err)
		}
	}
	foreign := p
	foreign.FacilityID = wfID()
	if _, err := progress.read(ctx, foreign, enc.ID, "test"); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatal("cross-facility progress status disclosed")
	}
	initial := read()
	if initial.CanSend || !slices.Contains(initial.Blockers, "registration_unconfirmed") || !slices.Contains(initial.Blockers, "doctor_not_started") {
		t.Fatal("progress missing prerequisites")
	}
	partnerID := wfID()
	partner.send = func(satusehat.EncounterInput) satusehat.EncounterOutcome {
		return satusehat.EncounterOutcome{Status: "accepted", ExternalID: partnerID, ExternalVersion: "9"}
	}
	r, err := reg.read(ctx, p, enc.ID, "test")
	must(err)
	_, err = reg.act(ctx, p, enc.ID, "test", registrationCommand{"send", r.ReviewToken})
	must(err)
	arrived := read()
	if arrived.PartnerID != partnerID || arrived.PartnerVersion != "9" || arrived.DoctorStartedAt != nil || arrived.CanSend {
		t.Fatal("arrival alone allowed progress")
	}

	realClock := svc.now
	clock := enc.RegisteredAt.Add(time.Minute)
	svc.now = func() time.Time { return clock }
	defer func() { svc.now = realClock }()
	transition := func(stage, action string) {
		t.Helper()
		must(svc.db.Transaction(func(tx *gorm.DB) error {
			if err := fdLockFacility(ctx, tx, p.FacilityID); err != nil {
				return err
			}
			var ticket QueueTicket
			if err := tx.Where("facility_id=? AND encounter_id=? AND stage=?", p.FacilityID, enc.ID, stage).Take(&ticket).Error; err != nil {
				return err
			}
			_, err := svc.transitionQueue(ctx, tx, p, ticket.ID, MutationInput{Version: ticket.Version, Reason: "Synthetic workflow reason"}, action, "test")
			return err
		}))
	}
	for _, stage := range []string{"registration", "clinic"} {
		for _, action := range []string{"call", "start", "finish"} {
			transition(stage, action)
		}
	}
	transition("doctor", "call")
	if read().CanSend {
		t.Fatal("doctor call used as actual start")
	}
	transition("doctor", "start")
	first := clock
	clock = clock.Add(time.Minute)
	for _, action := range []string{"skip", "call", "start", "finish"} {
		transition("doctor", action)
	}
	ready := read()
	if !ready.CanSend || ready.DoctorStartedAt == nil || !ready.DoctorStartedAt.Equal(first) {
		t.Fatal("resumed ticket replaced first doctor start")
	}
	conflict("send", arrived)
	sourceVersion++
	if v := read(); v.CanSend || !v.SourceChanged || !slices.Contains(v.Blockers, "registration_source_changed") {
		t.Fatal("stale registration binding allowed progress")
	}
	conflict("send", ready)
	sourceVersion--

	// The durable reservation prevents two operators from updating the same
	// remote visit, including after a worker stops before saving the result.
	var calls atomic.Int32
	var captured satusehat.EncounterProgressInput
	partner.update = func(in satusehat.EncounterProgressInput) satusehat.EncounterOutcome {
		calls.Add(1)
		captured = in
		return satusehat.EncounterOutcome{Status: "rejected"}
	}
	v := act("send", read())
	if v.Status != "rejected" || !v.CanSend || captured.ExternalID != partnerID || captured.ExternalVersion != "9" || !captured.StartedAt.Equal(first) {
		t.Fatal("progress did not use reviewed binding or rejected action could not retry")
	}
	_, reserved, err := progress.start(ctx, p, enc.ID, "test", registrationCommand{"send", v.ReviewToken})
	must(err)
	if read().Status != "sending" || read().CanReconcile {
		t.Fatal("ongoing reservation could be replaced")
	}
	conflict("send", v)
	clock = clock.Add(registrationLease + time.Second)
	v = read()
	if v.Status != "unknown" || v.CanSend || !v.CanReconcile {
		t.Fatal("lost sender did not require read-only reconciliation")
	}
	sourceVersion++ // after dispatch, even a changed patient must reconcile the original source
	var checks int
	partner.check = func(in satusehat.EncounterProgressInput) satusehat.EncounterOutcome {
		checks++
		if in != reserved.Source {
			t.Fatal("read-only reconciliation lost frozen source")
		}
		switch checks {
		case 1:
			return satusehat.EncounterOutcome{Status: "not_found"}
		case 2:
			return satusehat.EncounterOutcome{Status: "accepted", ExternalID: wfID(), ExternalVersion: "10"}
		default:
			return satusehat.EncounterOutcome{Status: "accepted", ExternalID: partnerID, ExternalVersion: "10"}
		}
	}
	v = act("reconcile", read())
	if v.Status != "unknown" || v.ResultCode != "not_found" || v.CanSend || !v.CanReconcile {
		t.Fatal("absent evidence enabled another write")
	}
	v = act("reconcile", v)
	if v.Status != "needs_review" || v.PartnerID != partnerID || v.CanSend || !v.CanReconcile {
		t.Fatal("unrelated remote resource accepted")
	}
	v = act("reconcile", v)
	if v.Status != "accepted" || v.PartnerVersion != "10" || v.CanReconcile || v.CanSend || !v.SourceChanged {
		t.Fatal("missing recovered progress receipt")
	}
	v = act("send", ready)
	if v.Status != "accepted" || calls.Load() != 1 || checks != 3 {
		t.Fatal("command replay duplicated a partner operation")
	}
	// A late response to the original send may report that preflight found
	// the milestone remotely. Its audit must not claim that Aluraya patched it.
	must(progress.finish(ctx, p, reserved, satusehat.EncounterOutcome{Status: "found", ExternalID: partnerID, ExternalVersion: "10"}, "test"))
	var late progressAttempt
	must(svc.db.Where("facility_id=? AND encounter_id=? AND revision=?", p.FacilityID, enc.ID, reserved.Revision).Take(&late).Error)
	if late.ResultCode != "found" || late.Status != "accepted" {
		t.Fatal("an existing remote milestone was audited as a new update")
	}
	r, err = reg.read(ctx, p, enc.ID, "test")
	must(err)
	if r.PartnerVersion != "9" {
		t.Fatal("progress replaced the registration receipt")
	}
}
