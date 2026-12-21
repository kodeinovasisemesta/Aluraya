package care

import (
	"context"
	"time"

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

// DutyUnits lists the units where the user has an active care assignment at
// now (A3). Units are de-duplicated and ordered by name.
func DutyUnits(ctx context.Context, tx *gorm.DB, facility, user string, now time.Time) ([]frontdeskapi.DutyUnit, error) {
	units := []frontdeskapi.DutyUnit{}
	err := tx.WithContext(ctx).Raw(`SELECT DISTINCT a.unit_id AS id, COALESCE(n.name, '') AS name FROM care.assignments a
		LEFT JOIN master.organization_nodes n ON n.id=a.unit_id AND n.facility_id=a.facility_id
		WHERE a.facility_id=? AND a.user_id=? AND a.status='active' AND a.shift_start<=? AND a.shift_end>?
		ORDER BY name, id`, facility, user, now, now).Scan(&units).Error
	return units, err
}
