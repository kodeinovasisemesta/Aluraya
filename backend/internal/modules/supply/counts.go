package supply

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"context"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type CountInput struct {
	IdempotencyKey  string    `json:"idempotency_key"`
	BatchID         string    `json:"batch_id"`
	LocationID      string    `json:"location_id"`
	BalanceVersion  int64     `json:"balance_version"`
	CountedQuantity string    `json:"counted_quantity"`
	Reason          string    `json:"reason"`
	EvidenceRef     string    `json:"evidence_ref"`
	CountedAt       time.Time `json:"counted_at"`
}
type ApproveInput struct {
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
	Reason         string `json:"reason"`
	EvidenceRef    string `json:"evidence_ref"`
}

func (s *Service) createCount(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in CountInput, requestID string) (any, error) {
	qty, e := quantity(in.CountedQuantity, true)
	if e != nil {
		return nil, e
	}
	if !text(in.Reason, 10, 1000) || !text(in.EvidenceRef, 3, 500) || in.CountedAt.IsZero() || in.CountedAt.After(s.now()) {
		return nil, invalid("Waktu hitung, alasan dan bukti stok opname wajib valid.")
	}
	b, i, e := s.batch(ctx, tx, p.FacilityID, in.BatchID)
	if e != nil {
		return nil, e
	}
	if i.SerialTracked && (!qty.IsInteger() || qty.String() != "0.0000" && qty.String() != "1.0000") {
		return nil, invalid("Hitungan item serial harus nol atau satu.")
	}
	if _, e = s.location(ctx, tx, p.FacilityID, in.LocationID, true); e != nil {
		return nil, e
	}
	bal, e := s.balance(ctx, tx, p.FacilityID, b, in.LocationID)
	if e != nil {
		return nil, e
	}
	if e = version(bal.Version, in.BalanceVersion); e != nil {
		return nil, e
	}
	if in.CountedAt.Before(bal.UpdatedAt) {
		return nil, conflict("Ada perubahan saldo sesudah waktu hitung; hitung ulang.")
	}
	v := Count{ID: id(), FacilityID: p.FacilityID, BatchID: b.ID, LocationID: in.LocationID, BalanceVersion: bal.Version, ExpectedQuantity: bal.OnHand, CountedQuantity: qty, Status: "pending", Version: 1, CreatedBy: p.ID, CreatedAt: s.now(), CountedAt: in.CountedAt, Reason: in.Reason, EvidenceRef: in.EvidenceRef}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, "count", v.ID, 1, "count_created", v, in.Reason, in.EvidenceRef, requestID)
	return map[string]any{"item": v}, e
}
func (s *Service) approveCount(ctx context.Context, tx *gorm.DB, p identityapi.Principal, obj string, in ApproveInput, requestID string) (any, error) {
	var v Count
	if !uuidRE.MatchString(obj) {
		return nil, invalid("ID stok opname tidak valid.")
	}
	if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, obj).Take(&v).Error; e != nil {
		return nil, e
	}
	if e := version(v.Version, in.Version); e != nil {
		return nil, e
	}
	if v.CreatedBy == p.ID {
		return nil, forbidden("Approval adjustment memerlukan reviewer berbeda.")
	}
	if v.Status != "pending" {
		return nil, conflict("Stok opname sudah diproses.")
	}
	if !text(in.Reason, 10, 1000) || !text(in.EvidenceRef, 3, 500) {
		return nil, invalid("Alasan dan bukti approval wajib diisi.")
	}
	b, _, e := s.batch(ctx, tx, p.FacilityID, v.BatchID)
	if e != nil {
		return nil, e
	}
	if _, e = s.location(ctx, tx, p.FacilityID, v.LocationID, true); e != nil {
		return nil, e
	}
	bal, e := s.balance(ctx, tx, p.FacilityID, b, v.LocationID)
	if e != nil {
		return nil, e
	}
	if e = version(bal.Version, v.BalanceVersion); e != nil {
		return nil, conflict("Saldo/reservasi berubah sejak hitung; buat hitungan baru.")
	}
	delta, e := v.CountedQuantity.Sub(v.ExpectedQuantity)
	if e != nil {
		return nil, e
	}
	if e = s.saveBalance(ctx, tx, &bal, v.CountedQuantity, bal.Reserved); e != nil {
		return nil, e
	}
	if _, e = s.movement(ctx, tx, p, b, v.LocationID, "adjustment", id(), "supply.count", v.ID, 1, delta, in.EvidenceRef, in.Reason, s.now(), nil, nil, "adjust", requestID); e != nil {
		return nil, e
	}
	now := s.now()
	v.Status = "approved"
	v.Version++
	v.ApprovedBy = &p.ID
	v.ApprovedAt = &now
	if e = tx.Model(&Count{}).Where("facility_id=? AND id=?", p.FacilityID, v.ID).Updates(map[string]any{"status": v.Status, "version": v.Version, "approved_by": v.ApprovedBy, "approved_at": v.ApprovedAt}).Error; e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, "count", v.ID, v.Version, "count_approved", v, in.Reason, in.EvidenceRef, requestID)
	return map[string]any{"item": v}, e
}
