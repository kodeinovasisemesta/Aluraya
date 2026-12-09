package revenue

import (
	"context"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

func (s *BillingService) LatestVisitInvoice(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string) (*frontdeskapi.VisitStatus, error) {
	result := frontdeskapi.VisitStatus{Status: "empty"}
	err := tx.WithContext(ctx).Model(&BillingInvoice{}).Select("id, status, updated_at").
		Where("facility_id = ? AND encounter_id = ?", p.FacilityID, id).
		Order("updated_at DESC, id").Limit(1).Scan(&result).Error
	return &result, err
}
