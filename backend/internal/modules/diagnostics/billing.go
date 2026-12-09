package diagnostics

import (
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// LookupBillingSource proves an existing performed/released case without
// granting access to draft reports or accepting a fabricated service event.
func (s *Service) LookupBillingSource(ctx context.Context, tx *gorm.DB, facility, id, kind string) (json.RawMessage, error) {
	if !actualTx(tx) || !uuidRE.MatchString(id) || (kind != "lab" && kind != "radiology") {
		return nil, invalid("Sumber billing penunjang memerlukan transaksi owner dan ID sah.")
	}
	var c Case
	if e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=? AND kind=?", facility, id, kind).Take(&c).Error; e != nil {
		return nil, e
	}
	var charge struct {
		ChargeID string `json:"charge_id"`
	}
	if e := json.Unmarshal(c.ChargeSnapshot, &charge); e != nil {
		return nil, e
	}
	if c.PerformedAt == nil || c.ReleasedAt == nil || charge.ChargeID == "" {
		return nil, conflict("Pemeriksaan belum mempunyai pelaksanaan/rilis dan charge yang sah.")
	}
	var order struct {
		Code     string `json:"code"`
		Quantity string `json:"quantity"`
	}
	if e := json.Unmarshal(c.OrderSnapshot, &order); e != nil {
		return nil, e
	}
	return json.Marshal(map[string]any{"id": c.ID, "encounter_id": c.EncounterID, "original_patient_id": c.OriginalPatientID, "status": "released", "version": c.Version, "charge_id": charge.ChargeID, "code": order.Code, "quantity": order.Quantity, "occurred_at": c.PerformedAt})
}
