package supply

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	supplyapi "aluraya/backend/internal/modules/supply/api"
	"context"
	"errors"
	"gorm.io/gorm"
	"strings"
	"time"
)

type ReceiptInput struct {
	IdempotencyKey string     `json:"idempotency_key"`
	BatchID        string     `json:"batch_id"`
	LocationID     string     `json:"location_id"`
	BaseQuantity   string     `json:"base_quantity"`
	Kind           string     `json:"kind"`
	SourceKey      string     `json:"source_key"`
	EvidenceRef    string     `json:"evidence_ref"`
	OccurredAt     time.Time  `json:"occurred_at"`
	CutoffAt       *time.Time `json:"cutoff_at"`
	Reason         string     `json:"reason"`
}
type TransferInput struct {
	IdempotencyKey string `json:"idempotency_key"`
	BatchID        string `json:"batch_id"`
	FromLocationID string `json:"from_location_id"`
	ToLocationID   string `json:"to_location_id"`
	BaseQuantity   string `json:"base_quantity"`
	SourceKey      string `json:"source_key"`
	EvidenceRef    string `json:"evidence_ref"`
	Reason         string `json:"reason"`
}
type sourceReceipt struct {
	FacilityID     string
	SourceDomain   string
	SourceKey      string
	SourceRevision int64
	Operation      string
	PayloadHash    string
	Result         []byte `gorm:"type:jsonb"`
	CreatedAt      time.Time
}

func (sourceReceipt) TableName() string { return "supply.source_receipts" }

type sourceBinding struct {
	FacilityID      string
	SourceDomain    string
	SourceKey       string
	BatchID         string
	LocationID      string
	ReservationID   *string
	IssueMovementID *string
}

func (sourceBinding) TableName() string { return "supply.source_bindings" }
func (s *Service) source(ctx context.Context, tx *gorm.DB, facility, domain, key string, revision int64, op, batch, location string, reservation *string, input any, fn func() (any, error)) (any, bool, error) {
	if !text(key, 3, 128) || revision < 1 || !uuidRE.MatchString(batch) || !uuidRE.MatchString(location) {
		return nil, false, invalid("Identitas sumber, revisi, batch dan lokasi wajib valid.")
	}
	var binding sourceBinding
	var issueID *string
	if command, ok := input.(supplyapi.Command); ok && op == "return" {
		issueID = &command.IssueMovementID
	}
	e := tx.Where("facility_id=? AND source_domain=? AND source_key=?", facility, domain, key).Take(&binding).Error
	if e == nil {
		if binding.BatchID != batch || binding.LocationID != location || (reservation != nil && (binding.ReservationID == nil || *binding.ReservationID != *reservation)) || (issueID != nil && (binding.IssueMovementID == nil || *binding.IssueMovementID != *issueID)) {
			return nil, false, conflict("Key sumber tidak boleh dipakai untuk stok/reservasi berbeda lintas revisi.")
		}
	} else if !errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, false, e
	} else {
		if e = tx.Create(&sourceBinding{FacilityID: facility, SourceDomain: domain, SourceKey: key, BatchID: batch, LocationID: location, ReservationID: reservation, IssueMovementID: issueID}).Error; e != nil {
			return nil, false, e
		}
	}
	hash := payloadHash(input)
	var receipt sourceReceipt
	e = tx.Where("facility_id=? AND source_domain=? AND source_key=? AND source_revision=? AND operation=?", facility, domain, key, revision, op).Take(&receipt).Error
	if e == nil {
		if receipt.PayloadHash != hash {
			return nil, false, conflict("Sumber/revisi sudah dicatat dengan payload berbeda.")
		}
		return jsonRaw(receipt.Result), true, nil
	}
	if !errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, false, e
	}
	obj, e := fn()
	if e != nil {
		return nil, false, e
	}
	e = tx.Create(&sourceReceipt{FacilityID: facility, SourceDomain: domain, SourceKey: key, SourceRevision: revision, Operation: op, PayloadHash: hash, Result: jsonValue(obj), CreatedAt: s.now()}).Error
	return obj, false, e
}
func jsonRaw(b []byte) any { return rawJSON(b) }

type rawJSON []byte

func (r rawJSON) MarshalJSON() ([]byte, error) { return r, nil }
func (s *Service) receive(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in ReceiptInput, requestID string) (any, error) {
	in.BatchID = strings.ToLower(in.BatchID)
	in.LocationID = strings.ToLower(in.LocationID)
	qty, e := quantity(in.BaseQuantity, false)
	if e != nil {
		return nil, e
	}
	if (in.Kind != "opening" && in.Kind != "receipt") || !text(in.Reason, 10, 1000) || !text(in.EvidenceRef, 3, 500) || in.OccurredAt.IsZero() || in.OccurredAt.After(s.now()) {
		return nil, invalid("Jenis, sumber, bukti, alasan dan waktu penerimaan wajib valid.")
	}
	if in.Kind == "opening" {
		if in.CutoffAt == nil || in.CutoffAt.After(s.now()) || in.OccurredAt.After(*in.CutoffAt) {
			return nil, invalid("Saldo awal memerlukan cutoff eksplisit: waktu penerimaan <= cutoff <= sekarang.")
		}
	} else if in.CutoffAt != nil {
		return nil, invalid("Cutoff hanya berlaku pada saldo awal.")
	}
	normalized := in
	normalized.IdempotencyKey = ""
	obj, _, e := s.source(ctx, tx, p.FacilityID, "supply.receipt", in.SourceKey, 1, "receipt", in.BatchID, in.LocationID, nil, normalized, func() (any, error) {
		b, i, e := s.batch(ctx, tx, p.FacilityID, in.BatchID)
		if e != nil {
			return nil, e
		}
		if !i.Active || b.Status == "recalled" {
			return nil, conflict("Item tidak aktif atau batch recalled tidak boleh menerima stok baru.")
		}
		if i.SerialTracked {
			var prior int64
			if e = tx.Model(&Movement{}).Where("facility_id=? AND batch_id=? AND kind IN ('opening','receipt')", p.FacilityID, b.ID).Count(&prior).Error; e != nil {
				return nil, e
			}
			if prior > 0 {
				return nil, conflict("Serial sudah pernah diterima; pengembalian wajib melalui referensi keluar sumber.")
			}
		}
		if _, e = s.location(ctx, tx, p.FacilityID, in.LocationID, true); e != nil {
			return nil, e
		}
		bal, e := s.balance(ctx, tx, p.FacilityID, b, in.LocationID)
		if e != nil {
			return nil, e
		}
		var n int64
		if in.Kind == "opening" {
			if e = tx.Model(&Movement{}).Where("facility_id=? AND batch_id=? AND location_id=?", p.FacilityID, b.ID, in.LocationID).Count(&n).Error; e != nil {
				return nil, e
			}
			if n > 0 || !bal.OnHand.IsZero() || !bal.Reserved.IsZero() {
				return nil, conflict("Saldo awal hanya sekali sebelum seluruh mutasi lokasi/batch.")
			}
		}
		var cut struct{ Cutoff *time.Time }
		if e = tx.Raw(`SELECT max(cutoff_at) AS cutoff FROM supply.movements WHERE facility_id=? AND batch_id=? AND location_id=? AND kind='opening'`, p.FacilityID, b.ID, in.LocationID).Scan(&cut).Error; e != nil {
			return nil, e
		}
		if in.Kind == "receipt" && cut.Cutoff != nil && !in.OccurredAt.After(*cut.Cutoff) {
			return nil, conflict("Penerimaan setelah saldo awal harus sesudah cutoff agar tidak menghitung ulang.")
		}
		next, e := bal.OnHand.Add(qty)
		if e != nil {
			return nil, invalid("Kuantitas melampaui numeric(20,4).")
		}
		if e = s.saveBalance(ctx, tx, &bal, next, bal.Reserved); e != nil {
			return nil, e
		}
		m, e := s.movement(ctx, tx, p, b, in.LocationID, in.Kind, id(), "supply.receipt", in.SourceKey, 1, qty, in.EvidenceRef, in.Reason, in.OccurredAt, in.CutoffAt, nil, "in", requestID)
		return map[string]any{"movement": m, "balance": bal}, e
	})
	return obj, e
}
func (s *Service) transfer(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in TransferInput, requestID string) (any, error) {
	in.BatchID = strings.ToLower(in.BatchID)
	in.FromLocationID = strings.ToLower(in.FromLocationID)
	in.ToLocationID = strings.ToLower(in.ToLocationID)
	qty, e := quantity(in.BaseQuantity, false)
	if e != nil {
		return nil, e
	}
	if in.FromLocationID == in.ToLocationID || !uuidRE.MatchString(in.ToLocationID) || !text(in.EvidenceRef, 3, 500) || !text(in.Reason, 10, 1000) {
		return nil, invalid("Lokasi asal/tujuan berbeda, bukti dan alasan wajib diisi.")
	}
	normalized := in
	normalized.IdempotencyKey = ""
	obj, _, e := s.source(ctx, tx, p.FacilityID, "supply.transfer", in.SourceKey, 1, "transfer", in.BatchID, in.FromLocationID, nil, normalized, func() (any, error) {
		b, i, e := s.batch(ctx, tx, p.FacilityID, in.BatchID)
		if e != nil {
			return nil, e
		}
		if !s.eligible(b, i) {
			return nil, conflict("Batch tidak layak tersedia untuk transfer.")
		}
		if _, e = s.location(ctx, tx, p.FacilityID, in.FromLocationID, true); e != nil {
			return nil, e
		}
		if _, e = s.location(ctx, tx, p.FacilityID, in.ToLocationID, true); e != nil {
			return nil, e
		}
		from, e := s.balance(ctx, tx, p.FacilityID, b, in.FromLocationID)
		if e != nil {
			return nil, e
		}
		to, e := s.balance(ctx, tx, p.FacilityID, b, in.ToLocationID)
		if e != nil {
			return nil, e
		}
		available, _ := from.OnHand.Sub(from.Reserved)
		if available.Cmp(qty) < 0 {
			return nil, conflict("Stok tersedia tidak cukup; reservasi tidak dapat ditransfer.")
		}
		after, _ := from.OnHand.Sub(qty)
		if e = s.saveBalance(ctx, tx, &from, after, from.Reserved); e != nil {
			return nil, e
		}
		after, e = to.OnHand.Add(qty)
		if e != nil {
			return nil, invalid("Kuantitas melebihi batas.")
		}
		if e = s.saveBalance(ctx, tx, &to, after, to.Reserved); e != nil {
			return nil, e
		}
		group := id()
		neg, _ := qty.Neg()
		out, e := s.movement(ctx, tx, p, b, from.LocationID, "transfer_out", group, "supply.transfer", in.SourceKey, 1, neg, in.EvidenceRef, in.Reason, s.now(), nil, nil, "out", requestID)
		if e != nil {
			return nil, e
		}
		into, e := s.movement(ctx, tx, p, b, to.LocationID, "transfer_in", group, "supply.transfer", in.SourceKey, 1, qty, in.EvidenceRef, in.Reason, s.now(), nil, nil, "in", requestID)
		return map[string]any{"movements": []Movement{out, into}, "balances": []Balance{from, to}}, e
	})
	return obj, e
}
