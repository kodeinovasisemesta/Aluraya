package frontdesk

import (
	"context"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	"gorm.io/gorm"
)

// CompletedVisits lists recently completed visits of every kind, newest first
// (C2). The completion time is the encounter's last update, which for a
// terminal encounter is the administrative completion itself.
func (s *Service) CompletedVisits(ctx context.Context, tx *gorm.DB, facility string, since time.Time, limit int) ([]frontdeskapi.CompletedVisit, error) {
	if limit < 1 || limit > 500 {
		limit = 200
	}
	rows := []Encounter{}
	if e := tx.WithContext(ctx).Select("id,encounter_kind,original_patient_id,patient_snapshot,service_date,updated_at").
		Where("facility_id=? AND administrative_status='completed' AND updated_at>=?", facility, since).
		Order("updated_at DESC,id").Limit(limit).Find(&rows).Error; e != nil {
		return nil, e
	}
	out := make([]frontdeskapi.CompletedVisit, 0, len(rows))
	for _, r := range rows {
		out = append(out, frontdeskapi.CompletedVisit{EncounterID: r.ID, EncounterKind: r.EncounterKind, OriginalPatientID: r.OriginalPatientID, PatientSnapshot: r.PatientSnapshot, ServiceDate: r.ServiceDate, CompletedAt: r.UpdatedAt})
	}
	return out, nil
}
