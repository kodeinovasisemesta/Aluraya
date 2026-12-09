// Package api exposes only published, owner-validated clinical template references.
package api

import (
	"aluraya/backend/internal/modules/governance"
	"context"
	"encoding/json"
	"gorm.io/gorm"
)

func LookupClinicalTemplate(ctx context.Context, tx *gorm.DB, facility, id string) (json.RawMessage, error) {
	return governance.LookupClinicalTemplate(ctx, tx, facility, id)
}
func ListClinicalTemplates(ctx context.Context, tx *gorm.DB, facility string, limit, offset int) ([]json.RawMessage, error) {
	return governance.ListClinicalTemplates(ctx, tx, facility, limit, offset)
}
