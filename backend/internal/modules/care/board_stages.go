package care

import (
	"context"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	"gorm.io/gorm"
)

// AssessmentStages reports, per encounter, whether a nursing assessment is
// final (done) or still a draft (pending). Encounters without one are absent.
func AssessmentStages(ctx context.Context, tx *gorm.DB, facility string, encounters []string) (map[string]string, error) {
	result := map[string]string{}
	if len(encounters) == 0 {
		return result, nil
	}
	var rows []struct {
		EncounterID string
		Final       bool
	}
	err := tx.WithContext(ctx).Raw(`SELECT encounter_id, bool_or(status='final') AS final FROM care.notes
		WHERE facility_id=? AND encounter_id IN ? AND kind='assessment' GROUP BY encounter_id`, facility, encounters).Scan(&rows).Error
	for _, row := range rows {
		result[row.EncounterID] = frontdeskapi.StagePending
		if row.Final {
			result[row.EncounterID] = frontdeskapi.StageDone
		}
	}
	return result, err
}
