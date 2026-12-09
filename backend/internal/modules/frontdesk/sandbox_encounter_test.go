package frontdesk

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/satusehat"
	"gorm.io/gorm"
)

type sandboxVisitPartner struct {
	facility        string
	mapping         satusehat.EncounterMapping
	send, reconcile func(satusehat.EncounterInput) satusehat.EncounterOutcome
}

func (m *sandboxVisitPartner) ModeForFacility(id string) string {
	if id == m.facility {
		return "sandbox"
	}
	return "disabled"
}
func (m *sandboxVisitPartner) EncounterMapping(facility, unit, doctor string) (satusehat.EncounterMapping, bool) {
	return m.mapping, m.mapping.OrganizationID != "" && facility == m.facility
}
func (m *sandboxVisitPartner) CanReconcileEncounter(facility string, in satusehat.EncounterInput) bool {
	return m.ModeForFacility(facility) == "sandbox" && in.Mapping.OrganizationID == m.mapping.OrganizationID
}
func (m *sandboxVisitPartner) CreateEncounter(_ context.Context, _ string, in satusehat.EncounterInput) satusehat.EncounterOutcome {
	return m.send(in)
}
func (m *sandboxVisitPartner) ReconcileEncounter(_ context.Context, _ string, in satusehat.EncounterInput) satusehat.EncounterOutcome {
	return m.reconcile(in)
}

func testSandboxPublication(t *testing.T, svc *Service, p identityapi.Principal, enc, second Encounter) {
	t.Helper()
	ctx := context.Background()
	var patientVersion atomic.Int64
	patientVersion.Store(1)
	var ihs atomic.Value
	ihs.Store("")
	partner := &sandboxVisitPartner{facility: p.FacilityID}
	reg := sandboxRegistration{svc, partner, func(ctx context.Context, tx *gorm.DB, facility, patient string) (string, int64, error) {
		if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
			return "", 0, errors.New("expected real transaction")
		}
		if facility != p.FacilityID || (patient != enc.CanonicalPatientID && patient != second.CanonicalPatientID) {
			return "", 0, errors.New("incorrect patient")
		}
		return ihs.Load().(string), patientVersion.Load(), nil
	}}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	read := func(e Encounter) registrationView {
		t.Helper()
		v, err := reg.read(ctx, p, e.ID, "test")
		must(err)
		return v
	}
	act := func(e Encounter, action string, v registrationView) registrationView {
		t.Helper()
		next, err := reg.act(ctx, p, e.ID, "test", registrationCommand{action, v.ReviewToken})
		must(err)
		return next
	}
	reject := func(e Encounter, action string, v registrationView) {
		t.Helper()
		_, err := reg.act(ctx, p, e.ID, "test", registrationCommand{action, v.ReviewToken})
		var issue *frontdeskProblem
		if !errors.As(err, &issue) || issue.Status != 409 {
			t.Fatalf("expected conflict for %s, got %v", action, err)
		}
	}
	reader := p
	reader.Role = "viewer"
	if _, err := reg.read(ctx, reader, enc.ID, "test"); err == nil {
		t.Fatal("unauthorized reader")
	}
	foreign := p
	foreign.FacilityID = wfID()
	if _, err := reg.read(ctx, foreign, enc.ID, "test"); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatal("cross-facility visit disclosed")
	}
	initial := read(enc)
	if initial.CanSend || !slices.Contains(initial.Blockers, "mapping_missing") || !slices.Contains(initial.Blockers, "ihs_missing") {
		t.Fatal("missing mapping and IHS did not block send")
	}
	reject(enc, "send", initial)
	initialMode := partner.facility
	partner.facility = ""
	if v := read(enc); v.Mode != "disabled" || v.CanSend {
		t.Fatal("disabled provider offered publication")
	}
	partner.facility = initialMode
	ihs.Store("P02478375538")
	partner.mapping = satusehat.EncounterMapping{OrganizationID: wfID(), LocationID: wfID(), PractitionerID: "10009880728"}
	reject(enc, "send", initial)
	ready := read(enc)
	if ready.Status != "not_sent" || !ready.CanSend || ready.CanReconcile {
		t.Fatal("eligible visit not ready")
	}
	var sends, searches atomic.Int32
	entered, release := make(chan struct{}), make(chan struct{})
	var sent satusehat.EncounterInput
	partner.send = func(in satusehat.EncounterInput) satusehat.EncounterOutcome {
		sends.Add(1)
		sent = in
		close(entered)
		select {
		case <-release:
		case <-time.After(12 * time.Second):
		}
		return satusehat.EncounterOutcome{Status: "unknown"}
	}
	type result struct {
		v   registrationView
		err error
	}
	pending := make(chan result, 1)
	go func() {
		v, err := reg.act(ctx, p, enc.ID, "test", registrationCommand{"send", ready.ReviewToken})
		pending <- result{v, err}
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("create did not reach partner")
	}
	if v := read(enc); v.Status != "sending" || v.CanSend || v.CanReconcile {
		t.Fatal("concurrent send/reconcile became possible")
	}
	reject(enc, "send", ready)
	close(release)
	resp := <-pending
	must(resp.err)
	if resp.v.Status != "unknown" || resp.v.CanSend || !resp.v.CanReconcile || resp.v.SourceChanged || sends.Load() != 1 {
		t.Fatal("lost response enabled another create")
	}
	// The source may change after an ambiguous write. A search must still
	// use the originally dispatched identifier and Patient/Location/DPJP.
	patientVersion.Store(2)
	ihs.Store("")
	partner.mapping.LocationID = wfID()
	if !read(enc).SourceChanged {
		t.Fatal("changed source not shown")
	}
	oldIHS := sent.PatientIHS
	partner.reconcile = func(in satusehat.EncounterInput) satusehat.EncounterOutcome {
		if in != sent || in.PatientIHS != oldIHS {
			t.Fatal("reconciliation used today's source instead of original")
		}
		switch searches.Add(1) {
		case 1:
			return satusehat.EncounterOutcome{Status: "not_found"}
		case 2:
			return satusehat.EncounterOutcome{Status: "needs_review"}
		default:
			return satusehat.EncounterOutcome{Status: "accepted", ExternalID: enc.ID, ExternalVersion: "1"}
		}
	}
	v := act(enc, "reconcile", read(enc))
	if v.Status != "unknown" || v.ResultCode != "not_found" || v.CanSend {
		t.Fatal("empty search enabled another create")
	}
	reject(enc, "send", v)
	v = act(enc, "reconcile", v)
	if v.Status != "needs_review" || v.CanSend || v.PartnerID != "" {
		t.Fatal("ambiguous match presented as accepted")
	}
	v = act(enc, "reconcile", v)
	if v.Status != "accepted" || v.PartnerID != enc.ID || v.PartnerVersion != "1" || !v.SourceChanged || v.CanSend || v.CanReconcile {
		t.Fatal("validated historical receipt lost")
	}
	v = act(enc, "send", ready)
	if v.Status != "accepted" || sends.Load() != 1 || searches.Load() != 3 {
		t.Fatal("replay duplicated remote operation")
	}

	// A definite rejection can be retried after review. Simulate the process
	// stopping immediately after reserving a second write. After lease expiry
	// only reconciliation is allowed, including when the encounter is cancelled.
	ihs.Store(oldIHS)
	partner.send = func(satusehat.EncounterInput) satusehat.EncounterOutcome {
		return satusehat.EncounterOutcome{Status: "rejected"}
	}
	rejected := act(second, "send", read(second))
	if rejected.Status != "rejected" || !rejected.CanSend {
		t.Fatal("definite rejection cannot be retried")
	}
	_, abandoned, err := reg.start(ctx, p, second.ID, "test", registrationCommand{"send", rejected.ReviewToken})
	must(err)
	if abandoned.Revision != 2 {
		t.Fatal("missing durable second attempt")
	}
	oldClock := svc.now
	now := oldClock()
	svc.now = func() time.Time { return now.Add(registrationLease + time.Second) }
	defer func() { svc.now = oldClock }()
	unknown := read(second)
	if unknown.Status != "unknown" || !unknown.CanReconcile || unknown.CanSend {
		t.Fatal("crashed sender enabled another create")
	}
	must(svc.db.Exec("UPDATE frontdesk.encounters SET administrative_status='cancelled',version=version+1 WHERE facility_id=? AND id=?", p.FacilityID, second.ID).Error)
	v = read(second)
	if !v.SourceChanged || !v.CanReconcile || v.CanSend {
		t.Fatal("cancelled visit cannot reconcile previous attempt")
	}
	// Both visits cannot adopt the same external receipt.
	partner.reconcile = func(satusehat.EncounterInput) satusehat.EncounterOutcome {
		return satusehat.EncounterOutcome{Status: "accepted", ExternalID: enc.ID, ExternalVersion: "2"}
	}
	v = act(second, "reconcile", v)
	if v.Status != "needs_review" || v.PartnerID != "" || v.CanSend {
		t.Fatal("duplicate remote identity attached to second visit")
	}
	var count int64
	must(svc.db.Model(&registrationReceipt{}).Where("facility_id=?", p.FacilityID).Count(&count).Error)
	if count != 1 {
		t.Fatal("unexpected receipt count")
	}
	var source string
	must(svc.db.Raw("SELECT source::text FROM frontdesk.sandbox_encounter_attempts WHERE facility_id=? AND encounter_id=? AND revision=1", p.FacilityID, enc.ID).Scan(&source).Error)
	if strings.Contains(source, "Synthetic Workflow") || strings.Contains(source, "received_at") || strings.Contains(source, "nik") {
		t.Fatal("source included unneeded identity/clinical data")
	}
}
