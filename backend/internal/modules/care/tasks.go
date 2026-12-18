package care

import (
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/worklist"
	"gorm.io/gorm"
)

// Use today's actual assignments, including cross-unit shifts. The authority
// lookup is per assignment, never inferred from a user's menu or home unit.
// Outpatient visits and still-open emergency or inpatient episodes without a
// final initial assessment are listed.
func (s *Service) AssessmentTasks(tx *gorm.DB, p identityapi.Principal, now time.Time, list *worklist.List) error {
	if !p.HasPermission("care.read") || !p.HasPermission("care.write") {
		return nil
	}
	var assignments []Assignment
	if err := tx.Select("unit_id, staff_id, action_code").Where("facility_id=? AND user_id=? AND status='active' AND shift_start<=? AND shift_end>?", p.FacilityID, p.ID, now, now).Find(&assignments).Error; err != nil {
		return err
	}
	var units []string
	for _, a := range assignments {
		if _, err := s.ports.AuthorizeNurse(tx.Statement.Context, tx, p.FacilityID, p.ID, a.StaffID, a.UnitID, a.ActionCode, now); err == nil {
			units = append(units, a.UnitID)
		}
	}
	if len(units) == 0 {
		return nil
	}
	return list.Collect(tx, `SELECT 'assessment' AS key, e.registered_at AS updated_at,e.id::text AS target_id
        FROM frontdesk.encounters e WHERE e.facility_id=? AND e.encounter_kind='outpatient'
        AND e.administrative_status='registered' AND lower(e.schedule_snapshot->>'unit_id') IN ?
        AND lower(e.schedule_snapshot #>> '{doctor_snapshot,user_id}') <> ?
        AND NOT EXISTS(SELECT 1 FROM care.notes n WHERE n.facility_id=e.facility_id AND n.encounter_id=e.id
            AND n.kind='assessment' AND n.status='final')
        AND NOT EXISTS(SELECT 1 FROM emr.outpatient_completions c WHERE c.facility_id=e.facility_id AND c.encounter_id=e.id)
        UNION ALL
        SELECT 'assessment' AS key, ep.registered_at AS updated_at, ep.id::text AS target_id
        FROM frontdesk.episodes ep WHERE ep.facility_id=? AND ep.status IN ('waiting','active')
        AND ep.clinical_outcome='pending' AND ep.unit_id::text IN ? AND ep.doctor_user_id::text <> ?
        AND NOT EXISTS(SELECT 1 FROM care.notes n WHERE n.facility_id=ep.facility_id AND n.encounter_id=ep.id
            AND n.kind='assessment' AND n.status='final')`,
		p.FacilityID, units, p.ID, p.FacilityID, units, p.ID)
}
