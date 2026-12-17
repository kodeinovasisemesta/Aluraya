package diagnostics

import (
	"context"

	identityapi "aluraya/backend/internal/modules/identity/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"gorm.io/gorm"
)

func VisitOrderKinds(p identityapi.Principal) []string {
	return allowedKinds(p, "read")
}

// Only the reference to the charge leaves Diagnostics, never the result.
func VisitChargeRefs(ctx context.Context, tx *gorm.DB, facility, encounter string) ([]revenueapi.VisitChargeRef, error) {
	var refs []revenueapi.VisitChargeRef
	err := tx.WithContext(ctx).Raw(`SELECT 'diagnostics.'||kind AS source_domain, id::text AS source_key,
		charge_snapshot->>'charge_id' AS charge_id FROM diagnostics.cases
		WHERE facility_id=? AND encounter_id=? AND performed_at IS NOT NULL
		  AND released_at IS NOT NULL`, facility, encounter).Scan(&refs).Error
	return refs, err
}
