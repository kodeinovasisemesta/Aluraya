package revenue

import (
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

// ResolveCoverageReference supplies administrative references, never external
// membership/benefit verification, a price quote or an authorization to charge.
// An uncontracted payer is retained as pending/unpriced for follow-up.
func (s *Service) ResolveCoverageReference(ctx context.Context, tx *gorm.DB, facility, guarantorID, contractID, classID string, at time.Time) (json.RawMessage, error) {
	if tx == nil || tx.Statement == nil {
		return nil, revInvalid("Transaksi wajib digunakan.")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return nil, revInvalid("Transaksi wajib digunakan.")
	}
	if at.IsZero() {
		return nil, revInvalid("Waktu referensi wajib diisi.")
	}
	if !revUUID.MatchString(facility) {
		return nil, revInvalid("Fasilitas wajib valid.")
	}
	for _, id := range []string{facility, guarantorID, contractID, classID} {
		if id != "" && !revUUID.MatchString(id) {
			return nil, revInvalid("ID referensi tidak valid.")
		}
	}
	facility = strings.ToLower(facility)
	guarantorID = strings.ToLower(guarantorID)
	contractID = strings.ToLower(contractID)
	classID = strings.ToLower(classID)
	result := map[string]any{"as_of": at, "currency": "IDR", "external_verification": "not_configured", "contract_validated": false, "pricing_status": "self_pay", "guarantor_id": nil, "contract_id": nil, "service_class_id": nil}
	if contractID != "" {
		var c Contract
		if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=?", facility, contractID).Take(&c).Error; err != nil {
			return nil, err
		}
		c.dates()
		if !eligible(c.MasterVersion, today(at)) {
			return nil, revConflict("Kontrak tidak berlaku pada tanggal kunjungan.")
		}
		if guarantorID != "" && guarantorID != c.GuarantorID {
			return nil, revInvalid("Kontrak tidak sesuai penjamin.")
		}
		guarantorID = c.GuarantorID
		result["contract"] = c
		result["contract_id"] = c.ID
		result["contract_validated"] = true
		result["pricing_status"] = "contract_reference"
	}
	if guarantorID != "" {
		var g Guarantor
		if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=? AND active=true", facility, guarantorID).Take(&g).Error; err != nil {
			return nil, err
		}
		result["guarantor"] = g
		result["guarantor_id"] = g.ID
		if contractID == "" && g.Kind != "self_pay" {
			result["pricing_status"] = "pending_contract"
		}
	}
	if classID != "" {
		class, err := s.classRef(ctx, tx, facility, &classID)
		if err != nil {
			return nil, err
		}
		result["class"] = class
		result["service_class_id"] = classID
	}
	return json.Marshal(result)
}
