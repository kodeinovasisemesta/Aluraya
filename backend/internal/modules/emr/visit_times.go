package emr

import (
	"context"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	"gorm.io/gorm"
)

// VisitTimes adds when the first prescription of each visit was submitted (I2).
func VisitTimes(ctx context.Context, tx *gorm.DB, facility string, encounters []string, times map[string]*frontdeskapi.VisitTimes) error {
	if len(encounters) == 0 {
		return nil
	}
	var rows []struct {
		EncounterID string
		At          time.Time
		N           int
	}
	if err := tx.WithContext(ctx).Raw(`SELECT encounter_id, min(submitted_at) AS at, count(*) AS n FROM emr.orders
		WHERE facility_id=? AND encounter_id IN ? AND kind='prescription' AND status='submitted' GROUP BY encounter_id`, facility, encounters).Scan(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		if t := times[r.EncounterID]; t != nil {
			at := r.At
			t.PrescribedAt, t.Prescriptions = &at, r.N
		}
	}
	return nil
}
