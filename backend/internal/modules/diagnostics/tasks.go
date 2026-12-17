package diagnostics

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/worklist"
	"gorm.io/gorm"
)

func DiagnosticTasks(tx *gorm.DB, p identityapi.Principal, list *worklist.List) error {
	var write, work []string
	for _, kind := range allowedKinds(p, "read") {
		if canKind(p, "write", kind) {
			write = append(write, kind)
		}
		if canKind(p, "write", kind) || canKind(p, "review", kind) {
			work = append(work, kind)
		}
	}
	if len(work) == 0 {
		return nil
	}
	return list.Collect(tx, `SELECT o.kind||'_order' AS key, o.submitted_at AS updated_at, '' AS target_id
        FROM emr.orders o
        JOIN emr.order_tasks t ON t.facility_id=o.facility_id AND t.order_id=o.id AND t.status='pending'
        JOIN frontdesk.encounters e ON e.facility_id=o.facility_id AND e.id=o.encounter_id
        WHERE o.facility_id=? AND o.kind IN ? AND o.status='submitted' AND e.administrative_status<>'cancelled'
          AND NOT EXISTS(SELECT 1 FROM diagnostics.cases c WHERE c.facility_id=o.facility_id AND c.order_id=o.id)
        UNION ALL
        SELECT c.kind||'_case',c.updated_at,c.id::text FROM diagnostics.cases c
        WHERE c.facility_id=? AND c.kind IN ? AND c.status IN ('accepted','started','performed')`,
		p.FacilityID, write, p.FacilityID, work)
}
