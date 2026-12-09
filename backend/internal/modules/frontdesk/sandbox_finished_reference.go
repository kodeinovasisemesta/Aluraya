package frontdesk

import (
	"context"
	"errors"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	"gorm.io/gorm"
)

// SandboxFinishedEncounter reads only already confirmed evidence. Its caller
// must authorize the treating clinician in the same transaction.
func (s *Service) SandboxFinishedEncounter(provider SandboxEncounterProgressProvider, patient SandboxPatientLookup) func(context.Context, *gorm.DB, string, string) (frontdeskapi.SandboxFinishedEncounter, error) {
	registration := sandboxRegistration{s, provider, patient}
	return func(ctx context.Context, tx *gorm.DB, facility, id string) (frontdeskapi.SandboxFinishedEncounter, error) {
		result := frontdeskapi.SandboxFinishedEncounter{Blockers: []string{}}
		if tx == nil || tx.Statement == nil {
			return result, gorm.ErrInvalidTransaction
		}
		if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
			return result, gorm.ErrInvalidTransaction
		}
		arrival, err := registration.registrationState(ctx, tx, facility, id, false, false)
		if err != nil {
			return result, err
		}
		result.Blockers = append(result.Blockers, arrival.view.Blockers...)
		if arrival.view.Status != "accepted" {
			result.Blockers = append(result.Blockers, "registration_unconfirmed")
		}
		var first struct {
			ID         string
			OccurredAt time.Time
		}
		err = tx.WithContext(ctx).Table("frontdesk.queue_history h").Select("h.id, h.occurred_at").
			Joins("JOIN frontdesk.queue_tickets t ON t.facility_id=h.facility_id AND t.id=h.ticket_id").
			Where("t.facility_id=? AND t.encounter_id=? AND t.stage='doctor' AND h.action='start' AND h.from_status='called' AND h.to_status='serving'", facility, id).
			Order("h.occurred_at, h.id").Limit(1).Find(&first).Error
		if err != nil {
			return result, err
		}
		if first.ID != "" {
			result.DoctorStartedAt = first.OccurredAt.UTC()
		}
		var receipt progressReceipt
		err = tx.WithContext(ctx).Where("facility_id=? AND encounter_id=?", facility, id).Take(&receipt).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			result.Blockers = append(result.Blockers, "progress_unconfirmed")
			return result, nil
		}
		if err != nil {
			return result, err
		}
		var attempt progressAttempt
		if err = tx.WithContext(ctx).Where("facility_id=? AND encounter_id=? AND revision=?", facility, id, receipt.Revision).Take(&attempt).Error; err != nil {
			return result, err
		}
		result.Progress, result.ProgressVersion, result.PartnerID = attempt.Source, receipt.PartnerVersion, arrival.view.PartnerID
		current := attempt.Source
		current.Registration = arrival.attempt.Source
		current.ExternalID, current.ExternalVersion = arrival.view.PartnerID, arrival.view.PartnerVersion
		current.StartedAt = first.OccurredAt.UTC()
		hash, err := registrationHash(arrival.hash, current, first.ID)
		if err != nil {
			return result, err
		}
		if first.ID == "" || attempt.DoctorStartEventID != first.ID || hash != attempt.SourceHash ||
			arrival.view.SourceChanged || result.Progress.ExternalID != result.PartnerID {
			result.Blockers = append(result.Blockers, "progress_source_changed")
		}
		return result, nil
	}
}
