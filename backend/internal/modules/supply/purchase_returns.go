package supply

import (
	"context"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/decimal"
	"gorm.io/gorm"
)

type purchaseReturnInput struct {
	IdempotencyKey string    `json:"idempotency_key"`
	ReceiptID      string    `json:"receipt_id"`
	Reference      string    `json:"reference"`
	Quantity       string    `json:"quantity"`
	OccurredAt     time.Time `json:"occurred_at"`
	Reason         string    `json:"reason"`
	EvidenceRef    string    `json:"evidence_ref"`
}

type purchaseReturn struct {
	ID           string          `json:"id"`
	Version      int64           `json:"version"`
	Status       string          `json:"status"`
	ReceiptID    string          `json:"receipt_id"`
	InvoiceID    string          `json:"invoice_id"`
	Reference    string          `json:"reference"`
	Quantity     decimal.Decimal `json:"quantity"`
	Amount       decimal.Decimal `json:"amount"`
	OccurredAt   time.Time       `json:"occurred_at"`
	Reason       string          `json:"reason"`
	EvidenceRef  string          `json:"evidence_ref"`
	Mine         bool            `json:"mine"`
	CreatedAt    time.Time       `json:"created_at"`
	ReviewReason string          `json:"review_reason,omitempty"`
	ReviewedAt   *time.Time      `json:"reviewed_at,omitempty"`
	MovementID   string          `json:"movement_id,omitempty"`
	BatchID      string          `json:"-"`
	LocationID   string          `json:"-"`
}

func purchaseReturnQuery(tx *gorm.DB, p identityapi.Principal) *gorm.DB {
	return tx.Table("supply.purchase_returns AS r").
		Select("r.*,r.created_by=? AS mine,q.batch_id,q.location_id", p.ID).
		Joins("JOIN supply.purchase_receipts q ON (q.id,q.facility_id)=(r.receipt_id,r.facility_id)").
		Where("r.facility_id=?", p.FacilityID)
}

func purchaseReturnList(tx *gorm.DB, p identityapi.Principal, poID string, limit, offset int) ([]purchaseReturn, error) {
	if !uuidRE.MatchString(poID) {
		return nil, invalid("Pilih PO untuk melihat retur.")
	}
	rows := []purchaseReturn{}
	err := purchaseReturnQuery(tx, p).
		Joins("JOIN supply.purchase_order_lines l ON (l.id,l.facility_id)=(q.line_id,q.facility_id)").
		Where("l.po_id=?", poID).
		Order("(r.status='submitted') DESC,r.created_at DESC,r.id").Limit(limit).Offset(offset).Find(&rows).Error
	return rows, err
}

func (in *purchaseReturnInput) validate(now time.Time) (decimal.Decimal, error) {
	in.Reference = strings.ToUpper(strings.TrimSpace(in.Reference))
	in.Reason = strings.TrimSpace(in.Reason)
	in.EvidenceRef = strings.TrimSpace(in.EvidenceRef)
	if !uuidRE.MatchString(in.ReceiptID) || !codeRE.MatchString(in.Reference) ||
		!purchaseText(in.Reason, 10, 200) || !purchaseText(in.EvidenceRef, 10, 200) ||
		in.OccurredAt.IsZero() || in.OccurredAt.After(now) {
		return decimal.Decimal{}, invalid("Lengkapi penerimaan, nomor retur, waktu hingga saat ini, alasan dan bukti masing-masing 10–200 karakter.")
	}
	return quantity(in.Quantity, false)
}

func (s *Service) submitPurchaseReturn(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in purchaseReturnInput, req string) (any, error) {
	qty, err := in.validate(s.now())
	if err != nil {
		return nil, err
	}
	obj := id()
	// The database derives the matched invoice and price under the same
	// facility lock as payments, valuations and stock operations.
	if err := tx.Exec(`INSERT INTO supply.purchase_returns(id,facility_id,receipt_id,reference,quantity,
        occurred_at,reason,evidence_ref,created_by) VALUES(?,?,?,?,?,?,?,?,?)`,
		obj, p.FacilityID, in.ReceiptID, in.Reference, qty, in.OccurredAt, in.Reason, in.EvidenceRef, p.ID).Error; err != nil {
		return nil, err
	}
	return s.recordPurchaseReturn(ctx, tx, p, obj, "purchase_return_submitted", in.Reason, req)
}

func (s *Service) decidePurchaseReturn(ctx context.Context, tx *gorm.DB, p identityapi.Principal, obj string, in purchaseDecision, approve bool, req string) (any, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	if !uuidRE.MatchString(obj) || !purchaseText(in.Reason, 10, 200) {
		return nil, invalid("Pilih retur dan isi alasan keputusan 10–200 karakter.")
	}
	var row purchaseReturn
	if err := purchaseReturnQuery(tx, p).Where("r.id=?", obj).Take(&row).Error; err != nil {
		return nil, err
	}
	if row.Mine {
		return nil, forbidden("Pemeriksa retur harus berbeda dari pembuat.")
	}
	if err := version(row.Version, in.Version); err != nil {
		return nil, err
	}
	if row.Status != "submitted" {
		return nil, conflict("Retur ini sudah diperiksa.")
	}
	status := "returned"
	var movementID *string
	if approve {
		// A physical return can remove recalled or quarantined goods, but it
		// cannot consume reserved units or silently switch to another location.
		batch, _, err := s.batch(ctx, tx, p.FacilityID, row.BatchID)
		if err != nil {
			return nil, err
		}
		if _, err = s.location(ctx, tx, p.FacilityID, row.LocationID, true); err != nil {
			return nil, err
		}
		bal, err := s.balance(ctx, tx, p.FacilityID, batch, row.LocationID)
		if err != nil {
			return nil, err
		}
		after, err := bal.OnHand.Sub(row.Quantity)
		if err != nil {
			return nil, err
		}
		if err = s.saveBalance(ctx, tx, &bal, after, bal.Reserved); err != nil {
			return nil, err
		}
		delta, err := row.Quantity.Neg()
		if err != nil {
			return nil, err
		}
		movement, err := s.movement(ctx, tx, p, batch, row.LocationID, "adjustment", id(), "supply.purchase_return", obj, 1,
			delta, row.EvidenceRef, row.Reason, row.OccurredAt, nil, nil, "out", req)
		if err != nil {
			return nil, err
		}
		movementID = &movement.ID
		status = "approved"
	}
	result := tx.Exec(`UPDATE supply.purchase_returns SET status=?,reviewed_by=?,review_reason=?,movement_id=?
        WHERE facility_id=? AND id=? AND version=? AND status='submitted'`, status, p.ID, in.Reason, movementID, p.FacilityID, obj, in.Version)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, conflict("Status retur berubah. Muat ulang rincian PO.")
	}
	return s.recordPurchaseReturn(ctx, tx, p, obj, "purchase_return_"+status, in.Reason, req)
}

func (s *Service) recordPurchaseReturn(ctx context.Context, tx *gorm.DB, p identityapi.Principal, obj, action, reason, req string) (any, error) {
	var row purchaseReturn
	if err := purchaseReturnQuery(tx, p).Where("r.id=?", obj).Take(&row).Error; err != nil {
		return nil, err
	}
	err := s.history(ctx, tx, p, "purchase_return", obj, row.Version, action, row, reason, row.EvidenceRef, req)
	return map[string]any{"item": row}, err
}
