package pharmacy

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/worklist"
	"gorm.io/gorm"
)

func PrescriptionTasks(tx *gorm.DB, p identityapi.Principal, list *worklist.List) error {
	write := p.HasPermission("pharmacy.dispensing.write")
	if !p.HasPermission("pharmacy.dispensing.read") || (!write && !p.HasPermission("pharmacy.dispensing.review")) {
		return nil
	}
	return list.Collect(tx, `SELECT 'prescription' AS key, o.submitted_at AS updated_at, '' AS target_id
        FROM emr.orders o
        JOIN emr.order_tasks t ON t.facility_id=o.facility_id AND t.order_id=o.id AND t.status='pending'
        JOIN frontdesk.encounters e ON e.facility_id=o.facility_id AND e.id=o.encounter_id
        WHERE o.facility_id=? AND o.kind='prescription' AND o.status='submitted' AND e.administrative_status<>'cancelled'
          AND ? AND NOT EXISTS(SELECT 1 FROM pharmacy.rx_cases c WHERE c.facility_id=o.facility_id AND c.order_id=o.id)
        UNION ALL
        SELECT 'dispensing_case',c.updated_at,c.id::text FROM pharmacy.rx_cases c
        WHERE c.facility_id=? AND c.status IN ('accepted','reviewed','preparing','partial')
          AND (? OR c.status='preparing')`, p.FacilityID, write, p.FacilityID, write)
}
