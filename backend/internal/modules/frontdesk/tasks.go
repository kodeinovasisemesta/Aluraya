package frontdesk

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/worklist"
	"gorm.io/gorm"
)

func DeskTasks(tx *gorm.DB, p identityapi.Principal, day string, list *worklist.List) error {
	if !p.HasPermission("frontdesk.read") || !p.HasPermission("scope.read") {
		return nil
	}
	if p.HasPermission("frontdesk.schedule.write") {
		if err := list.Collect(tx, `SELECT 'equipment_blocked' AS key, updated_at, id::text AS target_id
            FROM frontdesk.schedule_info WHERE facility_id=? AND status='published'
              AND equipment_id IS NOT NULL AND ends_at>now() AND equipment_blocked`, p.FacilityID); err != nil {
			return err
		}
	}
	return list.Collect(tx, `SELECT 'check_in' AS key, updated_at, id::text AS target_id
        FROM frontdesk.bookings WHERE facility_id=? AND unit_id=? AND service_date=?
          AND status IN ('booked','confirmed') AND encounter_id IS NULL AND ?
        UNION ALL
        SELECT 'queue', greatest(created_at,called_at,started_at,skipped_at), encounter_id::text
        FROM frontdesk.queue_tickets WHERE facility_id=? AND unit_id=? AND service_date=?
          AND status IN ('waiting','called','serving','skipped') AND ?`,
		p.FacilityID, p.UnitID, day, p.HasPermission("frontdesk.write"),
		p.FacilityID, p.UnitID, day, p.HasPermission("frontdesk.queue"))
}
