package emr

import (
	"context"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	"gorm.io/gorm"
)

// BoardStages fills the doctor exam, support (lab/radiology) and pharmacy
// stages of outpatient visits. Exam is done once the outpatient visit is
// completed and pending while the doctor has a document or order. Support and
// pharmacy are done when every submitted order of that kind has its task
// completed. Only states are returned, never order content.
func BoardStages(ctx context.Context, tx *gorm.DB, facility string, encounters []string, stages map[string]*frontdeskapi.VisitStages) error {
	if len(encounters) == 0 {
		return nil
	}
	tx = tx.WithContext(ctx)
	var started []string
	err := tx.Raw(`SELECT encounter_id FROM emr.documents WHERE facility_id=? AND encounter_id IN ?
		UNION SELECT encounter_id FROM emr.orders WHERE facility_id=? AND encounter_id IN ? AND status<>'cancelled'`, facility, encounters, facility, encounters).Scan(&started).Error
	if err != nil {
		return err
	}
	for _, id := range started {
		if s := stages[id]; s != nil {
			s.Exam = frontdeskapi.StagePending
		}
	}
	var completed []string
	if err = tx.Raw(`SELECT encounter_id FROM emr.outpatient_completions WHERE facility_id=? AND encounter_id IN ?`, facility, encounters).Scan(&completed).Error; err != nil {
		return err
	}
	for _, id := range completed {
		if s := stages[id]; s != nil {
			s.Exam = frontdeskapi.StageDone
		}
	}
	var orders []struct {
		EncounterID string
		Pharmacy    bool
		Open        int
	}
	err = tx.Raw(`SELECT o.encounter_id, o.kind='prescription' AS pharmacy,
		count(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM emr.order_tasks t WHERE t.facility_id=o.facility_id AND t.order_id=o.id AND t.status='completed')) AS open
		FROM emr.orders o WHERE o.facility_id=? AND o.encounter_id IN ? AND o.status='submitted' AND o.kind IN ('lab','radiology','prescription')
		GROUP BY o.encounter_id, o.kind='prescription'`, facility, encounters).Scan(&orders).Error
	if err != nil {
		return err
	}
	for _, row := range orders {
		s := stages[row.EncounterID]
		if s == nil {
			continue
		}
		state := frontdeskapi.StageDone
		if row.Open > 0 {
			state = frontdeskapi.StagePending
		}
		if row.Pharmacy {
			s.Pharmacy = state
		} else {
			s.Support = state
		}
	}
	return nil
}
