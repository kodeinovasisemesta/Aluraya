package people

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/worklist"
	"gorm.io/gorm"
)

// Notifications contain no names, employee IDs, pay amounts or evidence.
func WorkforceTasks(tx *gorm.DB, p identityapi.Principal, list *worklist.List) error {
	if !p.MFAEnabled || !p.MFAAuthenticated {
		return nil
	}
	if p.HasPermission("people.attendance.read") && (p.HasPermission("people.attendance.write") || p.HasPermission("people.attendance.review")) {
		if err := list.Collect(tx, `SELECT CASE WHEN e.status='published' THEN 'attendance_enter' ELSE 'attendance_review' END AS key,
   e.created_at AS updated_at,e.shift_id::text AS target_id FROM people.current_shifts e
   JOIN people.staff s ON s.id=e.staff_id AND s.facility_id=e.facility_id
   WHERE e.facility_id=? AND NOT EXISTS (SELECT FROM people.payroll_locks l WHERE l.facility_id=e.facility_id
   AND l.period_start=date_trunc('month',e.work_date::timestamp)::date) AND
   ((? AND e.status='published' AND e.ends_at<=now()) OR
    (? AND e.status IN ('requested','pending') AND e.actor_id<>? AND s.user_id IS DISTINCT FROM ?))`,
			p.FacilityID, p.HasPermission("people.attendance.write"), p.HasPermission("people.attendance.review"), p.ID, p.ID); err != nil {
			return err
		}
	}
	if !p.HasPermission("people.payroll.read") {
		return nil
	}
	return list.Collect(tx, `SELECT CASE WHEN r.status='returned' THEN 'payroll_revise' ELSE 'payroll_review' END AS key,
   coalesce(r.reviewed_at,r.created_at) AS updated_at,r.id::text AS target_id FROM people.payroll_runs r
   WHERE r.facility_id=? AND ((? AND r.status='returned') OR
    (? AND r.status='draft' AND NOT EXISTS (SELECT FROM people.payroll_runs x WHERE x.facility_id=r.facility_id
    AND x.period_start=r.period_start AND x.created_by=?)))`, p.FacilityID, p.HasPermission("people.payroll.write"),
		p.HasPermission("people.payroll.review"), p.ID)
}
