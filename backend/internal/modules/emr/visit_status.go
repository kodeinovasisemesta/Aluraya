package emr

import (
	"context"
	"errors"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

func (s *Service) LatestVisitDocument(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string) (*frontdeskapi.VisitStatus, error) {
	if _, err := s.authorize(ctx, tx, p, id, nil, ""); err != nil {
		var denied *problem
		if errors.As(err, &denied) && denied.Status == 403 {
			return nil, nil
		}
		return nil, err
	}
	result := frontdeskapi.VisitStatus{Status: "empty"}
	err := tx.WithContext(ctx).Model(&Document{}).Select("status, updated_at").
		Where("facility_id = ? AND encounter_id = ?", p.FacilityID, id).
		Order("updated_at DESC, id").Limit(1).Scan(&result).Error
	return &result, err
}
