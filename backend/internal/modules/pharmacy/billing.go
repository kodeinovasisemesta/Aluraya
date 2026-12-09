package pharmacy

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	pharmacyapi "aluraya/backend/internal/modules/pharmacy/api"
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type returnFinancialDecision struct {
	FacilityID string    `json:"facility_id"`
	ReturnID   string    `json:"return_id"`
	DecisionID string    `json:"decision_id"`
	CreatedBy  string    `json:"created_by"`
	CreatedAt  time.Time `json:"created_at"`
}

func (returnFinancialDecision) TableName() string { return "pharmacy.return_financial_decisions" }

func (s *DispensingService) LookupBillingSource(ctx context.Context, tx *gorm.DB, facility, lineID string) (json.RawMessage, error) {
	if !dTx(tx) || !uuid.MatchString(lineID) {
		return nil, dInvalid("Sumber billing farmasi memerlukan transaksi owner dan ID sah.")
	}
	var line RxLine
	if e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=? AND issue_movement_id IS NOT NULL", facility, lineID).Take(&line).Error; e != nil {
		return nil, e
	}
	var prep RxPreparation
	if e := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=? AND status='committed'", facility, line.PreparationID).Take(&prep).Error; e != nil {
		return nil, e
	}
	var c RxCase
	if e := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=?", facility, line.CaseID).Take(&c).Error; e != nil {
		return nil, e
	}
	var charge struct {
		ChargeID string `json:"charge_id"`
	}
	if e := json.Unmarshal(line.ChargeSnapshot, &charge); e != nil {
		return nil, e
	}
	if prep.HandedAt == nil || charge.ChargeID == "" {
		return nil, dConflict("Baris farmasi belum mempunyai bukti penyerahan dan charge.")
	}
	return json.Marshal(map[string]any{"id": line.ID, "case_id": c.ID, "encounter_id": c.EncounterID, "original_patient_id": c.OriginalPatientID, "status": "committed", "version": prep.Version, "charge_id": charge.ChargeID, "code": line.Code, "quantity": line.Quantity.String(), "occurred_at": prep.HandedAt})
}
func (s *DispensingService) LookupFinancialReturn(ctx context.Context, tx *gorm.DB, facility, id string) (json.RawMessage, error) {
	if !dTx(tx) || !uuid.MatchString(id) {
		return nil, dInvalid("Referensi retur memerlukan transaksi owner dan ID sah.")
	}
	var r RxReturn
	if e := tx.WithContext(ctx).Where("facility_id=? AND id=?", facility, id).Take(&r).Error; e != nil {
		return nil, e
	}
	var line RxLine
	if e := tx.Where("facility_id=? AND id=? AND issue_movement_id IS NOT NULL", facility, r.LineID).Take(&line).Error; e != nil {
		return nil, e
	}
	var c RxCase
	if e := tx.Where("facility_id=? AND id=?", facility, r.CaseID).Take(&c).Error; e != nil {
		return nil, e
	}
	var charge struct {
		ChargeID string `json:"charge_id"`
	}
	if e := json.Unmarshal(r.ChargeSnapshot, &charge); e != nil {
		return nil, e
	}
	var decision returnFinancialDecision
	e := tx.Where("facility_id=? AND return_id=?", facility, r.ID).Take(&decision).Error
	if e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, e
	}
	status := "pending_review"
	if e == nil {
		status = "reviewed"
	}
	return json.Marshal(map[string]any{"id": r.ID, "case_id": c.ID, "original_patient_id": c.OriginalPatientID, "encounter_id": c.EncounterID, "charge_id": charge.ChargeID, "quantity": r.Quantity.String(), "issued_quantity": line.Quantity.String(), "financial_status": status, "decision_id": decision.DecisionID})
}
func (s *DispensingService) RecordReturnFinancialDecision(ctx context.Context, tx *gorm.DB, facility, returnID, decisionID, actor, request string) (json.RawMessage, error) {
	if !dTx(tx) || !uuid.MatchString(returnID) || !uuid.MatchString(decisionID) {
		return nil, dInvalid("Keputusan retur memerlukan transaksi dan ID sumber sah.")
	}
	if e := identityapi.ValidateUser(ctx, tx, facility, actor); e != nil {
		return nil, e
	}
	raw, e := s.LookupFinancialReturn(ctx, tx, facility, returnID)
	if e != nil {
		return nil, e
	}
	var source struct {
		CaseID     string `json:"case_id"`
		DecisionID string `json:"decision_id"`
	}
	if e = json.Unmarshal(raw, &source); e != nil {
		return nil, e
	}
	if source.DecisionID != "" {
		if source.DecisionID != decisionID {
			return nil, dConflict("Retur sudah mempunyai keputusan finansial lain.")
		}
		return raw, nil
	}
	v := returnFinancialDecision{FacilityID: facility, ReturnID: returnID, DecisionID: decisionID, CreatedBy: actor, CreatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	p := identityapi.Principal{ID: actor, FacilityID: facility}
	if e = s.history(ctx, tx, p, &source.CaseID, "return_financial_decision", decisionID, 1, "return_financial_reviewed", v, "", "", request); e != nil {
		return nil, e
	}
	return s.LookupFinancialReturn(ctx, tx, facility, returnID)
}

// ListPendingFinancialReturns enumerates source-owned returns without a final
// financial decision. Pending proposals belong to Billing and are enriched there.
func (s *DispensingService) ListPendingFinancialReturns(ctx context.Context, tx *gorm.DB, facility string, limit, offset int) ([]pharmacyapi.FinancialReturnRef, error) {
	if !dTx(tx) || !uuid.MatchString(facility) || limit < 1 || limit > 101 || offset < 0 || offset > 100000 {
		return nil, dInvalid("Halaman retur finansial wajib sah.")
	}
	rows := []pharmacyapi.FinancialReturnRef{}
	err := tx.WithContext(ctx).Table("pharmacy.rx_returns r").Select("r.id,r.returned_at").Where("r.facility_id=? AND NOT EXISTS (SELECT 1 FROM pharmacy.return_financial_decisions d WHERE d.facility_id=r.facility_id AND d.return_id=r.id)", facility).Order("r.returned_at DESC,r.id DESC").Limit(limit).Offset(offset).Scan(&rows).Error
	return rows, err
}
