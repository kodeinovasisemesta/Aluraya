package care

import (
	"context"
	"errors"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

func (s *Service) LatestVisitNote(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string) (*frontdeskapi.VisitStatus, error) {
	bound, err := s.ResolveContext(ctx, tx, p, id)
	if err != nil {
		var denied *problem
		if errors.As(err, &denied) && denied.status == 403 {
			return nil, nil
		}
		return nil, err
	}
	result := frontdeskapi.VisitStatus{Status: "empty"}
	query := tx.WithContext(ctx).Model(&Note{}).Select("status, COALESCE(finalized_at, created_at) AS updated_at").
		Where("facility_id = ? AND encounter_id = ?", p.FacilityID, id)
	if bound.Profession == "doctor" {
		query = query.Where("(assessment IS NULL OR status = 'final')")
	}
	err = query.Order("COALESCE(finalized_at, created_at) DESC, id").Limit(1).Scan(&result).Error
	return &result, err
}
