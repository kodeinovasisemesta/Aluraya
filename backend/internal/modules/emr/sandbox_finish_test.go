package emr

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/satusehat"
	"gorm.io/gorm"
)

type finishTestPartner struct{ *conditionPartner }

type disabledConditionPartner struct{ *conditionPartner }

func (p disabledConditionPartner) ModeForFacility(string) string { return "disabled" }

type legacyDeparturePartner struct {
	finishTestPartner
	seen *satusehat.EncounterDepartureCorrectionInput
}

func (p legacyDeparturePartner) PreflightEncounterDepartureCorrection(context.Context, string, satusehat.EncounterDepartureCorrectionInput) (bool, satusehat.EncounterOutcome) {
	panic("a reconciliation must not preflight")
}
func (p legacyDeparturePartner) CanReconcileEncounterDepartureCorrection(string, satusehat.EncounterDepartureCorrectionInput) bool {
	return true
}
func (p legacyDeparturePartner) UpdateEncounterDepartureCorrection(context.Context, string, satusehat.EncounterDepartureCorrectionInput) satusehat.EncounterOutcome {
	panic("a reconciliation must not send")
}
func (p legacyDeparturePartner) ReconcileEncounterDepartureCorrection(_ context.Context, _ string, in satusehat.EncounterDepartureCorrectionInput) satusehat.EncounterOutcome {
	*p.seen = in
	return satusehat.EncounterOutcome{Status: "not_found"}
}

func (p finishTestPartner) CanReconcileEncounterFinish(string, satusehat.EncounterFinishInput) bool {
	return true
}
func (p finishTestPartner) UpdateEncounterFinish(context.Context, string, satusehat.EncounterFinishInput) satusehat.EncounterOutcome {
	return satusehat.EncounterOutcome{Status: "unknown"}
}
func (p finishTestPartner) ReconcileEncounterFinish(context.Context, string, satusehat.EncounterFinishInput) satusehat.EncounterOutcome {
	return satusehat.EncounterOutcome{Status: "not_found"}
}

func testDepartureRecording(t *testing.T, service *Service, p identityapi.Principal, conditions conditionPublication, registration frontdeskapi.SandboxConditionEncounter, encounter string) {
	t.Helper()
	// The encounter was completed at service.now(). A departure before this
	// completion models an assessment documented after the patient left.
	now := service.now()
	start := now.Add(-time.Hour)
	stub := finishTestPartner{conditions.partner.(*conditionPartner)}
	progress := func(_ context.Context, tx *gorm.DB, facility, id string) (frontdeskapi.SandboxFinishedEncounter, error) {
		if !emrTx(tx) || facility != p.FacilityID || id != encounter {
			return frontdeskapi.SandboxFinishedEncounter{}, errors.New("scope")
		}
		return frontdeskapi.SandboxFinishedEncounter{PartnerID: registration.PartnerID, DoctorStartedAt: start,
			Progress: satusehat.EncounterProgressInput{Registration: registration.Registration, ExternalID: registration.PartnerID, StartedAt: start},
			Blockers: []string{"progress_unconfirmed"}}, nil
	}
	publication := finishPublication{conditions, progress, stub}
	ctx := t.Context()
	initial, err := publication.read(ctx, p, encounter, "test")
	if err != nil {
		t.Fatal(err)
	}
	if !initial.CanRecordDeparture || initial.CanSend || initial.DepartedAt != nil {
		t.Fatal("departure should be recordable independently of the partner")
	}
	for _, timestamp := range []time.Time{start.Add(-time.Second), now.Add(time.Second)} {
		if _, err = publication.recordDeparture(ctx, p, encounter, "test", departureCommand{DepartedAt: timestamp, ReviewToken: initial.ReviewToken}); err == nil {
			t.Fatal("invalid departure time accepted")
		}
	}
	departure := now.Add(-time.Minute)
	saved, err := publication.recordDeparture(ctx, p, encounter, "test", departureCommand{DepartedAt: departure, ReviewToken: initial.ReviewToken})
	if err != nil {
		t.Fatal(err)
	}
	if saved.DepartedAt == nil || !saved.DepartedAt.Equal(departure) || saved.CanRecordDeparture || saved.CanSend {
		t.Fatal("departure evidence incorrect")
	}
	if _, err = publication.recordDeparture(ctx, p, encounter, "test", departureCommand{DepartedAt: departure, ReviewToken: initial.ReviewToken}); err == nil {
		t.Fatal("duplicate/stale departure accepted")
	}
	if !saved.CanCorrectDeparture || saved.DepartureRevision != 1 {
		t.Fatal("legacy departure should be revision one")
	}
	command := departureCorrectionCommand{DepartedAt: now.Add(-2 * time.Minute), Reason: "Correct synthetic observed departure", ReviewToken: saved.ReviewToken}
	if _, err = publication.correctDeparture(ctx, p, encounter, "test", departureCorrectionCommand{DepartedAt: now.Add(time.Minute), Reason: command.Reason, ReviewToken: command.ReviewToken}); err == nil {
		t.Fatal("future correction accepted")
	}
	corrected, err := publication.correctDeparture(ctx, p, encounter, "test", command)
	if err != nil {
		t.Fatal(err)
	}
	if corrected.DepartureRevision != 2 || corrected.DepartedAt == nil || !corrected.DepartedAt.Equal(command.DepartedAt) {
		t.Fatal("correction did not become the current departure")
	}
	if _, err = publication.correctDeparture(ctx, p, encounter, "test", command); err == nil {
		t.Fatal("stale correction was accepted twice")
	}
	var history []departureHistoryItem
	if err = service.db.Transaction(func(tx *gorm.DB) error {
		var err error
		history, err = publication.departureHistory(ctx, tx, p.FacilityID, encounter)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(history) != 2 || history[0].Revision != 1 || !history[0].DepartedAt.Equal(departure) || history[1].Revision != 2 || history[1].Reason != command.Reason || history[1].RecordedBy != p.ID {
		t.Fatal("departure history lost source or correction evidence")
	}
	var oldState finishState
	if err = service.db.Transaction(func(tx *gorm.DB) error {
		var err error
		oldState, err = publication.state(ctx, tx, p, encounter, false)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	oldSource := oldState.input
	oldSource.CompletedAt = departure
	rejected := finishAttempt{FacilityID: p.FacilityID, EncounterID: encounter, Revision: 1, Action: "send", Source: oldSource, SourceHash: strings.Repeat("0", 64), Status: "rejected", ResultCode: "rejected", ActorID: p.ID, StartedAt: now, FinishedAt: &now}
	if err = service.db.Create(&rejected).Error; err != nil {
		t.Fatal(err)
	}
	// A definite rejection did not write externally, so it can use the corrected source.
	afterRejected, err := publication.read(ctx, p, encounter, "test")
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(afterRejected.Blockers, "source_changed") || slices.Contains(afterRejected.Blockers, "partner_correction_required") {
		t.Fatal("definitive rejection incorrectly demands remote correction")
	}
	unknown := finishAttempt{FacilityID: p.FacilityID, EncounterID: encounter, Revision: 2, Action: "send", Source: oldSource, SourceHash: strings.Repeat("0", 64), Status: "unknown", ResultCode: "unknown", ActorID: p.ID, StartedAt: now, FinishedAt: &now}
	if err = service.db.Create(&unknown).Error; err != nil {
		t.Fatal(err)
	}
	afterUnknown, err := publication.read(ctx, p, encounter, "test")
	if err != nil {
		t.Fatal(err)
	}
	if !afterUnknown.CanReconcile || afterUnknown.CanSend || !slices.Contains(afterUnknown.Blockers, "partner_correction_required") {
		t.Fatal("uncertain original write must remain reconcilable without resend")
	}
	receipt := finishReceipt{FacilityID: p.FacilityID, EncounterID: encounter, Revision: 2, PartnerID: registration.PartnerID, PartnerVersion: "3", ConfirmedAt: now}
	if err = service.db.Create(&receipt).Error; err != nil {
		t.Fatal(err)
	}
	afterAccepted, err := publication.read(ctx, p, encounter, "test")
	if err != nil {
		t.Fatal(err)
	}
	if afterAccepted.Status != "accepted" || afterAccepted.CanSend || !slices.Contains(afterAccepted.Blockers, "partner_correction_required") {
		t.Fatal("original receipt hid the required partner correction")
	}
	publication.conditionPublication.partner = disabledConditionPartner{conditions.partner.(*conditionPartner)}
	afterDisabled, err := publication.read(ctx, p, encounter, "test")
	if err != nil {
		t.Fatal(err)
	}
	if afterDisabled.Mode != "disabled" || afterDisabled.Status != "accepted" || !slices.Contains(afterDisabled.Blockers, "partner_correction_required") {
		t.Fatal("disabling connector hid the pending partner correction")
	}
	// A confirmed remote correction is the baseline even after the connector
	// is disabled and does not overwrite the original finish receipt.
	attempt := departurePublicationAttempt{
		FacilityID: p.FacilityID, EncounterID: encounter, Revision: 1, DepartureRevision: 2,
		Action: "send", Source: satusehat.EncounterDepartureCorrectionInput{Original: oldSource, ExternalVersion: "3", CorrectedAt: command.DepartedAt},
		Status: "accepted", ResultCode: "updated", ActorID: p.ID, StartedAt: now, FinishedAt: &now,
	}
	if err = service.db.Create(&attempt).Error; err != nil {
		t.Fatal(err)
	}
	remote := departurePublicationReceipt{FacilityID: p.FacilityID, EncounterID: encounter, Revision: 1, PartnerID: registration.PartnerID, PartnerVersion: "4", ConfirmedAt: now}
	if err = service.db.Create(&remote).Error; err != nil {
		t.Fatal(err)
	}
	updated, err := publication.read(ctx, p, encounter, "test")
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(updated.Blockers, "partner_correction_required") {
		t.Fatal("confirmed correction did not clear the partner mismatch")
	}
	next, err := publication.correctDeparture(ctx, p, encounter, "test", departureCorrectionCommand{DepartedAt: now.Add(-3 * time.Minute), Reason: "Correct synthetic time again", ReviewToken: updated.ReviewToken})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(next.Blockers, "partner_correction_required") || next.DepartureRevision != 3 {
		t.Fatal("later local correction did not mark the confirmed partner time stale")
	}
	// An unfinished attempt created before length preflight has no marker.
	// Reconciliation must preserve that old source and never initiate a write.
	oldAttempt := departurePublicationAttempt{
		FacilityID: p.FacilityID, EncounterID: encounter, Revision: 2, DepartureRevision: 3,
		Action: "send", Source: satusehat.EncounterDepartureCorrectionInput{
			Original: oldSource, ExternalVersion: "4", CorrectedAt: now.Add(-3 * time.Minute),
		},
		Status: "unknown", ResultCode: "unknown", ActorID: p.ID, StartedAt: now, FinishedAt: &now,
	}
	if err = service.db.Create(&oldAttempt).Error; err != nil {
		t.Fatal(err)
	}
	var seen satusehat.EncounterDepartureCorrectionInput
	partner := legacyDeparturePartner{finishTestPartner: stub, seen: &seen}
	conditionState := conditions
	correctionPublication := departurePublication{finishPublication: finishPublication{conditionState, progress, partner}, partner: partner}
	waiting, err := correctionPublication.read(ctx, p, encounter, "test")
	if err != nil || !waiting.CanReconcile {
		t.Fatalf("legacy attempt not available for reconciliation: %v", err)
	}
	checked, err := correctionPublication.act(ctx, p, encounter, "test", finishCommand{Action: "reconcile", ReviewToken: waiting.ReviewToken})
	if err != nil || checked.Status != "unknown" || seen.LengthPresent != nil || !seen.CorrectedAt.Equal(oldAttempt.Source.CorrectedAt) {
		t.Fatal("legacy reconciliation changed its frozen input")
	}
	var persisted departurePublicationAttempt
	if err = service.db.Where("facility_id=? AND encounter_id=? AND revision=3", p.FacilityID, encounter).Take(&persisted).Error; err != nil || persisted.Source.LengthPresent != nil || persisted.Action != "reconcile" {
		t.Fatal("legacy marker was not preserved in durable reconciliation")
	}
}
