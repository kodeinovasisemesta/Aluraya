package supply

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/worklist"
	"gorm.io/gorm"
)

// Show only work this actor can perform. A technician involved in a work
// order cannot clear it, even if they also have the review permission.
func EquipmentTasks(tx *gorm.DB, p identityapi.Principal, list *worklist.List) error {
	if !p.HasPermission("supply.read") || !p.HasPermission("supply.equipment.read") {
		return nil
	}
	return list.Collect(tx, `SELECT CASE status WHEN 'review' THEN 'equipment_review'
            WHEN 'damaged' THEN 'equipment_damaged' ELSE 'equipment_due' END AS key,
            updated_at,id::text AS target_id
        FROM supply.equipment_register WHERE facility_id=? AND (
            (? AND status='review' AND supply.equipment_independent(id,work_number,updated_by,?))
            OR (? AND (status='damaged' OR (due_soon AND status IN ('available','overdue')))))`,
		p.FacilityID, p.HasPermission("supply.equipment.review"), p.ID, p.HasPermission("supply.equipment.write"))
}

// A work item follows the document, never duplicating stock or budget events.
func WarehouseTasks(tx *gorm.DB, p identityapi.Principal, list *worklist.List) error {
	if !p.HasPermission("supply.read") {
		return nil
	}
	if p.HasPermission("supply.review") {
		if err := list.Collect(tx, `SELECT 'transfer_dispatch' AS key,updated_at,id::text AS target_id
        FROM supply.transfer_register WHERE facility_id=? AND status='requested' AND requested_by<>?
        UNION ALL SELECT 'stock_count_review',counted_at,id::text FROM supply.counts
         WHERE facility_id=? AND status='pending' AND created_by<>?
        UNION ALL SELECT 'stock_disposal_review',created_at,id::text FROM supply.disposals
         WHERE facility_id=? AND status='pending' AND created_by<>?`, p.FacilityID, p.ID, p.FacilityID, p.ID, p.FacilityID, p.ID); err != nil {
			return err
		}
	}
	if !p.HasPermission("supply.write") {
		return nil
	}
	return list.Collect(tx, `SELECT 'transfer_receive' AS key,updated_at,id::text AS target_id
       FROM supply.transfer_register WHERE facility_id=? AND status='in_transit' AND dispatched_by<>?
       UNION ALL SELECT 'stock_count_enter',created_at,id::text FROM supply.counts
         WHERE facility_id=? AND status='cutoff' AND created_by=?
       UNION ALL SELECT 'stock_reorder',updated_at,id::text FROM supply.reorder_queue
         WHERE facility_id=? AND suggested>0`, p.FacilityID, p.ID, p.FacilityID, p.ID, p.FacilityID)
}
