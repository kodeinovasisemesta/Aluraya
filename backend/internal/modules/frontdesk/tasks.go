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
