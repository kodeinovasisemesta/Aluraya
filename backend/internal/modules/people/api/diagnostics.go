package api

import (
	"context"
	"encoding/json"
	"errors"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/modules/people"
	"gorm.io/gorm"
)

// Selection data only; a listed doctor is not thereby qualified to release a
// result. ValidateClinicalDoctor verifies the current exact profile privilege.
func ListDiagnosticDoctors(ctx context.Context, tx *gorm.DB, facility string, limit, offset int) ([]json.RawMessage, error) {
	if tx == nil || tx.Statement == nil {
		return nil, errors.New("doctor references require transaction")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return nil, errors.New("doctor references require transaction")
	}
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, gorm.ErrInvalidData
	}
	var rows []people.Staff
	if err := tx.WithContext(ctx).Where("facility_id=? AND profession='doctor' AND active=true AND user_id IS NOT NULL", facility).Order("name,id").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, err
	}
	items := []json.RawMessage{}
	for _, row := range rows {
		user, err := identityapi.LookupUser(ctx, tx, facility, *row.UserID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !user.Active {
			continue
		}
		raw, err := json.Marshal(map[string]any{"id": row.ID, "name": row.Name, "user_id": user.ID, "version": row.Version})
		if err != nil {
			return nil, err
		}
		items = append(items, raw)
	}
	return items, nil
}
