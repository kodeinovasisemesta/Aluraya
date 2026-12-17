package pharmacy

import (
	"context"

	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"gorm.io/gorm"
)

// A prescription can be issued from several batches or in separate handovers.
// Each charge belongs to one line of a committed preparation.
func VisitChargeRefs(ctx context.Context, tx *gorm.DB, facility, encounter string) ([]revenueapi.VisitChargeRef, error) {
	var refs []revenueapi.VisitChargeRef
	err := tx.WithContext(ctx).Raw(`SELECT 'pharmacy.dispensing' AS source_domain, l.id::text AS source_key,
		l.charge_snapshot->>'charge_id' AS charge_id
		FROM pharmacy.rx_cases c
		JOIN pharmacy.rx_preparations p ON p.facility_id=c.facility_id AND p.case_id=c.id
		JOIN pharmacy.rx_lines l ON l.facility_id=p.facility_id AND l.case_id=p.case_id AND l.preparation_id=p.id
		WHERE c.facility_id=? AND c.encounter_id=? AND p.status='committed'
		  AND p.handed_at IS NOT NULL AND l.issue_movement_id IS NOT NULL`, facility, encounter).Scan(&refs).Error
	return refs, err
}
