package revenue

import (
	"context"
	"encoding/json"
	"gorm.io/gorm"
)

func (s *BillingService) chargeFinance(ctx context.Context, tx *gorm.DB, facility string, c Charge) (string, error) {
	if s.ports.LookupChargeFinance == nil {
		return "", bUnavailable("Referensi mapping AR charge belum tersedia.")
	}
	raw, e := s.ports.LookupChargeFinance(ctx, tx, facility, c.FinanceIntentID)
	if e != nil {
		return "", e
	}
	var v struct {
		MappingID string `json:"mapping_id"`
		Status    string `json:"status"`
	}
	if json.Unmarshal(raw, &v) != nil || !revUUID.MatchString(v.MappingID) || v.Status == "" {
		return "", bConflict("Mapping AR historis charge tidak tersedia.")
	}
	return v.MappingID, nil
}
