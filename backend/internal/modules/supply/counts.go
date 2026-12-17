package supply

import (
	"context"
	"strings"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CountInput struct {
	IdempotencyKey string `json:"idempotency_key"`
	BatchID        string `json:"batch_id"`
	LocationID     string `json:"location_id"`
	BalanceVersion int64  `json:"balance_version"`
	Reason         string `json:"reason"`
	EvidenceRef    string `json:"evidence_ref"`
}

type DisposalInput struct {
	CountInput
	BatchVersion   int64  `json:"batch_version"`
	BaseQuantity   string `json:"base_quantity"`
	WitnessRef     string `json:"witness_ref"`
	DocumentNumber string `json:"document_number"`
}

type ApproveInput struct {
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
	Reason         string `json:"reason"`
	EvidenceRef    string `json:"evidence_ref"`
}

type SubmitCountInput struct {
	ApproveInput
	CountedQuantity string `json:"counted_quantity"`
}

// Freeze the book quantity and the reservation/batch versions. Real clinical
// movements may continue, but any intervening change requires a fresh cutoff.
func (s *Service) stockSnapshot(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in CountInput, disposal bool) (StockDocument, Batch, Item, error) {
	var doc StockDocument
	if !text(in.Reason, 10, 1000) || !text(in.EvidenceRef, 3, 500) {
		return doc, Batch{}, Item{}, invalid("Alasan dan referensi bukti wajib diisi.")
	}
	b, i, e := s.batch(ctx, tx, p.FacilityID, in.BatchID)
	if e != nil {
		return doc, b, i, e
	}
	if _, e = s.location(ctx, tx, p.FacilityID, in.LocationID, !disposal); e != nil {
		return doc, b, i, e
	}
	var bal Balance
	if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND batch_id=? AND location_id=?", p.FacilityID, b.ID, in.LocationID).Take(&bal).Error; e != nil {
		return doc, b, i, e
	}
	if e = version(bal.Version, in.BalanceVersion); e != nil {
		return doc, b, i, e
	}
	var asset bool
	if e = tx.Raw("SELECT EXISTS(SELECT FROM supply.purchase_receipts WHERE facility_id=? AND batch_id=? AND movement_id IS NULL)", p.FacilityID, b.ID).Scan(&asset).Error; e != nil {
		return doc, b, i, e
	}
	if asset {
		return doc, b, i, conflict("Gunakan pengelolaan aset tetap untuk barang ini.")
	}
	doc = StockDocument{ID: id(), FacilityID: p.FacilityID, BatchID: b.ID, LocationID: bal.LocationID, BatchVersion: b.Version, BalanceVersion: bal.Version,
		ExpectedQuantity: bal.OnHand, ReservedQuantity: &bal.Reserved, Version: 1, CreatedBy: p.ID, CreatedAt: s.now(), Reason: in.Reason, EvidenceRef: in.EvidenceRef}
	return doc, b, i, nil
}

func (s *Service) createCount(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in CountInput, requestID string) (any, error) {
	doc, _, _, err := s.stockSnapshot(ctx, tx, p, in, false)
	if err != nil {
		return nil, err
	}
	doc.Status = "cutoff"
	row := Count{StockDocument: doc}
	if err := tx.Create(&row).Error; err != nil {
		return nil, err
	}
	err = s.history(ctx, tx, p, "count", row.ID, row.Version, "count_cutoff", row, row.Reason, row.EvidenceRef, requestID)
	return map[string]any{"item": row}, err
}

func (s *Service) checkDisposal(b Batch, i Item, v Disposal) error {
	if i.Kind != "consumable" {
		return conflict("Gunakan alur pemusnahan Farmasi untuk obat.")
	}
	if b.Status != "recalled" && b.Status != "quarantine" && (b.ExpiresOn == nil || *b.ExpiresOn >= day(s.now())) {
		return conflict("Pemusnahan memerlukan batch ditarik, dikarantina atau kedaluwarsa.")
	}
	if i.SerialTracked && v.BaseQuantity.Cmp(decimal.MustParse("1")) != 0 {
		return invalid("Pemusnahan nomor seri harus satu unit.")
	}
	if v.ReservedQuantity == nil {
		return conflict("Saldo reservasi belum tercatat.")
	}
	free, e := v.ExpectedQuantity.Sub(*v.ReservedQuantity)
	if e != nil || free.Cmp(v.BaseQuantity) < 0 {
		return conflict("Stok di luar reservasi tidak mencukupi.")
	}
	return nil
}

func (s *Service) createDisposal(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in DisposalInput, requestID string) (any, error) {
	qty, e := quantity(in.BaseQuantity, false)
	if e != nil {
		return nil, e
	}
	in.DocumentNumber = strings.ToUpper(strings.TrimSpace(in.DocumentNumber))
	if !codeRE.MatchString(in.DocumentNumber) || !text(in.WitnessRef, 3, 500) {
		return nil, invalid("Nomor berita acara dan referensi saksi wajib valid.")
	}
	doc, b, i, e := s.stockSnapshot(ctx, tx, p, in.CountInput, true)
	if e != nil {
		return nil, e
	}
	if e = version(b.Version, in.BatchVersion); e != nil {
		return nil, e
	}
	doc.Status = "pending"
	row := Disposal{StockDocument: doc, DocumentNumber: in.DocumentNumber, WitnessRef: in.WitnessRef, BaseQuantity: qty}
	if e = s.checkDisposal(b, i, row); e != nil {
		return nil, e
	}
	if e = tx.Create(&row).Error; e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, "disposal", row.ID, row.Version, "disposal_requested", row, row.Reason, row.EvidenceRef, requestID)
	return map[string]any{"item": row}, e
}

func (s *Service) verifySnapshot(ctx context.Context, tx *gorm.DB, doc StockDocument, disposal bool) (Batch, Item, Balance, error) {
	var bal Balance
	b, i, e := s.batch(ctx, tx, doc.FacilityID, doc.BatchID)
	if e != nil {
		return b, i, bal, e
	}
	if _, e = s.location(ctx, tx, doc.FacilityID, doc.LocationID, !disposal); e != nil {
		return b, i, bal, e
	}
	bal, e = s.balance(ctx, tx, doc.FacilityID, b, doc.LocationID)
	if e != nil {
		return b, i, bal, e
	}
	if doc.BatchVersion != b.Version || doc.BalanceVersion != bal.Version || doc.ExpectedQuantity.Cmp(bal.OnHand) != 0 || doc.ReservedQuantity == nil || doc.ReservedQuantity.Cmp(bal.Reserved) != 0 {
		return b, i, bal, conflict("Saldo, reservasi atau batch berubah. Batalkan atau tolak dokumen lalu periksa ulang.")
	}
	return b, i, bal, nil
}

func (s *Service) submitCount(ctx context.Context, tx *gorm.DB, p identityapi.Principal, obj string, in SubmitCountInput, requestID string) (any, error) {
	var row Count
	if !uuidRE.MatchString(obj) || !text(in.Reason, 10, 1000) || !text(in.EvidenceRef, 3, 500) {
		return nil, invalid("Periksa nomor opname, alasan, dan bukti hitung fisik.")
	}
	if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, obj).Take(&row).Error; e != nil {
		return nil, e
	}
	if e := version(row.Version, in.Version); e != nil {
		return nil, e
	}
	if row.CreatedBy != p.ID {
		return nil, forbidden("Hanya pembuat titik potong yang dapat memasukkan hasil hitung.")
	}
	if row.Status != "cutoff" {
		return nil, conflict("Dokumen ini tidak lagi menunggu hitung fisik.")
	}
	qty, e := quantity(in.CountedQuantity, true)
	if e != nil {
		return nil, e
	}
	_, i, _, e := s.verifySnapshot(ctx, tx, row.StockDocument, false)
	if e != nil {
		return nil, e
	}
	if i.SerialTracked && (!qty.IsInteger() || qty.Cmp(decimal.MustParse("1")) > 0) {
		return nil, invalid("Hitungan item serial harus nol atau satu.")
	}
	now := s.now()
	row.CountedQuantity = &qty
	row.CountedAt = &now
	row.Status = "pending"
	row.Reason = in.Reason
	row.EvidenceRef = in.EvidenceRef
	row.Version++
	if e = tx.Model(&row).Select("counted_quantity", "counted_at", "status", "reason", "evidence_ref", "version").Updates(&row).Error; e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, "count", row.ID, row.Version, "count_submitted", row, row.Reason, row.EvidenceRef, requestID)
	return map[string]any{"item": row}, e
}

func (s *Service) decideStock(ctx context.Context, tx *gorm.DB, p identityapi.Principal, kind, action, obj string, in ApproveInput, requestID string) (any, error) {
	if !uuidRE.MatchString(obj) || !text(in.Reason, 10, 1000) || !text(in.EvidenceRef, 3, 500) {
		return nil, invalid("Periksa nomor dokumen, alasan dan bukti keputusan.")
	}
	var count Count
	var disposal Disposal
	var row any = &count
	doc := &count.StockDocument
	destroy := kind == "disposal"
	if destroy {
		row = &disposal
		doc = &disposal.StockDocument
	}
	if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, obj).Take(row).Error; e != nil {
		return nil, e
	}
	if e := version(doc.Version, in.Version); e != nil {
		return nil, e
	}
	if doc.Status != "pending" && (doc.Status != "cutoff" || action == "approve") {
		return nil, conflict("Status dokumen tidak sesuai untuk keputusan ini.")
	}
	if (doc.CreatedBy == p.ID) != (action == "cancel") {
		return nil, forbidden("Pembatalan hanya oleh pembuat. Persetujuan dan penolakan memerlukan pemeriksa berbeda.")
	}
	now := s.now()
	switch action {
	case "cancel":
		doc.Status = "cancelled"
	case "reject":
		doc.Status = "rejected"
	case "approve":
		b, i, bal, e := s.verifySnapshot(ctx, tx, *doc, destroy)
		if e != nil {
			return nil, e
		}
		movement, leg := "adjustment", "adjust"
		next := count.CountedQuantity
		if destroy {
			if e = s.checkDisposal(b, i, disposal); e != nil {
				return nil, e
			}
			after, err := bal.OnHand.Sub(disposal.BaseQuantity)
			if err != nil {
				return nil, err
			}
			next = &after
			movement, leg = "destruction", "destroy"
		}
		if next == nil {
			return nil, conflict("Hasil hitung fisik belum tersedia.")
		}
		delta, e := next.Sub(bal.OnHand)
		if e != nil {
			return nil, e
		}
		if !delta.IsZero() {
			if e = s.saveBalance(ctx, tx, &bal, *next, bal.Reserved); e != nil {
				return nil, e
			}
			m, e := s.movement(ctx, tx, p, b, doc.LocationID, movement, id(), "supply."+kind, doc.ID, 1, delta, in.EvidenceRef, in.Reason, now, nil, nil, leg, requestID)
			if e != nil {
				return nil, e
			}
			doc.MovementID = &m.ID
		}
		doc.Status = "approved"
		doc.ApprovedBy = &p.ID
		doc.ApprovedAt = &now
	default:
		return nil, invalid("Tindakan tidak dikenal.")
	}
	doc.Version++
	doc.DecidedBy = &p.ID
	doc.DecidedAt = &now
	doc.DecisionReason = &in.Reason
	doc.DecisionEvidenceRef = &in.EvidenceRef
	if e := tx.Model(row).Select("status", "version", "approved_by", "approved_at", "movement_id", "decided_by", "decided_at", "decision_reason", "decision_evidence_ref").Updates(row).Error; e != nil {
		return nil, e
	}
	e := s.history(ctx, tx, p, kind, doc.ID, doc.Version, kind+"_"+doc.Status, row, in.Reason, in.EvidenceRef, requestID)
	return map[string]any{"item": row}, e
}
