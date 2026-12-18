package emr

import (
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/worklist"
	"gorm.io/gorm"
)

// The same DPJP, unit, action and staff binding as LookupEncounter/authorize.
// Check each distinct authorization tuple once, even with a busy clinic.
// IGD and inpatient episodes stay open until the doctor records an outcome.
const openVisits = `SELECT e.id,e.facility_id,e.registered_at,
    lower(e.schedule_snapshot->>'unit_id') AS unit_id,
    lower(e.schedule_snapshot->>'doctor_staff_id') AS staff_id,
    e.schedule_snapshot->>'action_code' AS action_code, 'consultation' AS task
    FROM frontdesk.encounters e
    WHERE e.facility_id=? AND e.encounter_kind='outpatient'
    AND e.administrative_status<>'cancelled'
    AND lower(e.schedule_snapshot #>> '{doctor_snapshot,user_id}')=?
    AND NOT EXISTS(SELECT 1 FROM emr.outpatient_completions c
        WHERE c.facility_id=e.facility_id AND c.encounter_id=e.id)
    UNION ALL
    SELECT ep.id,ep.facility_id,ep.registered_at,lower(ep.unit_id::text),lower(ep.doctor_staff_id::text),
    ep.action_code, ep.kind||'_patient'
    FROM frontdesk.episodes ep
    WHERE ep.facility_id=? AND ep.kind IN ('emergency','inpatient')
    AND ep.status IN ('waiting','active') AND ep.clinical_outcome='pending'
    AND ep.doctor_user_id::text=?`

func (s *Service) DoctorTasks(tx *gorm.DB, p identityapi.Principal, now time.Time, list *worklist.List) error {
	if !p.HasPermission("emr.read") || !p.HasPermission("emr.write") {
		return nil
	}
	var bindings []struct{ UnitID, StaffID, ActionCode string }
	if err := tx.Raw(`SELECT DISTINCT unit_id,staff_id,action_code FROM (`+openVisits+`) v`, p.FacilityID, p.ID, p.FacilityID, p.ID).Scan(&bindings).Error; err != nil {
		return err
	}
	var allowed [][]any
	for _, v := range bindings {
		if _, err := s.ports.AuthorizeDoctor(tx.Statement.Context, tx, p.FacilityID, p.ID, v.StaffID, v.UnitID, v.ActionCode, now); err == nil {
			allowed = append(allowed, []any{v.UnitID, v.StaffID, v.ActionCode})
		}
	}
	if len(allowed) == 0 {
		return nil
	}
	// Amendments replace their earlier notification. Count orders, not revisions.
	return list.Collect(tx, `WITH visits AS (SELECT * FROM (`+openVisits+`) e
        WHERE (unit_id,staff_id,action_code) IN ?)
        SELECT v.task AS key, v.registered_at AS updated_at,v.id::text AS target_id FROM visits v
        UNION ALL
        SELECT o.kind||'_result',max(r.received_at),v.id::text
        FROM visits v
        JOIN emr.diagnostic_results r ON r.facility_id=v.facility_id AND r.encounter_id=v.id
        JOIN emr.orders o ON o.facility_id=r.facility_id AND o.encounter_id=v.id AND o.id=r.order_id
        WHERE o.kind IN ('lab','radiology') AND o.status='submitted'
        GROUP BY o.kind,v.id,o.id`, p.FacilityID, p.ID, p.FacilityID, p.ID, allowed)
}

func PendingTariffTasks(tx *gorm.DB, p identityapi.Principal, list *worklist.List) error {
	if !p.HasPermission("billing.read") || !p.HasPermission("billing.procedure.charge") {
		return nil
	}
	return list.Collect(tx, `SELECT 'missing_tariff' AS key, p.created_at AS updated_at, '' AS target_id
        FROM emr.outpatient_procedures p WHERE p.facility_id=?
        AND NOT EXISTS(SELECT 1 FROM emr.outpatient_procedure_charges c
        WHERE c.facility_id=p.facility_id AND c.procedure_id=p.id)`, p.FacilityID)
}
