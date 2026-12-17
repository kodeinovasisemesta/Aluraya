package revenue

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	amount "aluraya/backend/internal/platform/decimal"
	"context"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type BillingRefundInput struct {
	BillingAction
	PaymentID string  `json:"payment_id"`
	InvoiceID *string `json:"invoice_id"`
	Amount    string  `json:"amount"`
	Method    string  `json:"method"`
}
type BillingRefundExecuteInput struct {
	BillingAction
	ShiftID      *string   `json:"shift_id"`
	RefundedAt   time.Time `json:"refunded_at"`
	RecipientRef string    `json:"recipient_ref"`
}

func (s *BillingService) refund(ctx context.Context, tx *gorm.DB, fac, id string) (BillingRefund, error) {
	var v BillingRefund
	if !revUUID.MatchString(id) {
		return v, bInvalid("ID refund wajib UUID.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", fac, id).Take(&v).Error
	return v, e
}
func (s *BillingService) refundBudget(ctx context.Context, tx *gorm.DB, p identityapi.Principal, payment BillingPayment, invoiceID *string, exclude string) (amount.Decimal, error) {
	if payment.Status != "confirmed" {
		return amount.Decimal{}, bConflict("Refund membutuhkan receipt confirmed.")
	}
	if exclude == "" {
		exclude = "00000000-0000-0000-0000-000000000000"
	}
	var reserved amount.Decimal
	if e := tx.Model(&BillingRefund{}).Select("COALESCE(sum(amount),0)::numeric(20,4)").Where("facility_id=? AND payment_id=? AND status IN('pending','approved','dispatching','unknown','confirmed') AND id<>?::uuid", p.FacilityID, payment.ID, exclude).Scan(&reserved).Error; e != nil {
		return reserved, e
	}
	remaining, e := bSub(payment.Amount, reserved)
	if e != nil {
		return remaining, e
	}
	if remaining.Sign() < 0 {
		return remaining, bConflict("Sumber refund perlu direkonsiliasi.")
	}
	if invoiceID == nil {
		if payment.Kind != "deposit" {
			return remaining, bConflict("Receipt invoice hanya dapat direfund setelah credit note invoice.")
		}
		var applied, depositRefunds amount.Decimal
		if e = tx.Model(&BillingAllocation{}).Select("COALESCE(sum(amount),0)::numeric(20,4)").Where("facility_id=? AND payment_id=? AND kind='deposit'", p.FacilityID, payment.ID).Scan(&applied).Error; e != nil {
			return remaining, e
		}
		if e = tx.Model(&BillingRefund{}).Select("COALESCE(sum(amount),0)::numeric(20,4)").Where("facility_id=? AND payment_id=? AND invoice_id IS NULL AND status IN('pending','approved','dispatching','unknown','confirmed') AND id<>?::uuid", p.FacilityID, payment.ID, exclude).Scan(&depositRefunds).Error; e != nil {
			return remaining, e
		}
		available, e := bSub(payment.Amount, applied)
		if e != nil {
			return remaining, e
		}
		available, e = bSub(available, depositRefunds)
		if e != nil {
			return remaining, e
		}
		return amount.Min(remaining, bFloor(available)), nil
	}
	invoice, e := s.invoice(ctx, tx, p.FacilityID, *invoiceID)
	if e != nil {
		return remaining, e
	}
	if invoice.Status != "issued" {
		return remaining, bConflict("Refund invoice memerlukan invoice issued.")
	}
	if payment.Kind == "invoice" && (payment.InvoiceID == nil || *payment.InvoiceID != invoice.ID) {
		return remaining, bConflict("Receipt bukan untuk invoice ini.")
	}
	balance, e := s.balance(ctx, tx, invoice)
	if e != nil {
		return remaining, e
	}
	credit := balance.PatientRefundable
	if payment.Party == "payer" {
		credit = balance.PayerRefundable
	}
	var pendingInvoice amount.Decimal
	if e = tx.Model(&BillingRefund{}).Select("COALESCE(sum(amount),0)::numeric(20,4)").Where("facility_id=? AND invoice_id=? AND party=? AND status IN('pending','approved','dispatching','unknown') AND id<>?::uuid", p.FacilityID, invoice.ID, payment.Party, exclude).Scan(&pendingInvoice).Error; e != nil {
		return remaining, e
	}
	credit, e = bSub(credit, pendingInvoice)
	if e != nil {
		return remaining, e
	}
	var allocated, sourceRefunds amount.Decimal
	if e = tx.Model(&BillingAllocation{}).Select("COALESCE(sum(amount),0)::numeric(20,4)").Where("facility_id=? AND invoice_id=? AND payment_id=?", p.FacilityID, invoice.ID, payment.ID).Scan(&allocated).Error; e != nil {
		return remaining, e
	}
	if e = tx.Model(&BillingRefund{}).Select("COALESCE(sum(amount),0)::numeric(20,4)").Where("facility_id=? AND invoice_id=? AND payment_id=? AND status IN('pending','approved','dispatching','unknown','confirmed') AND id<>?::uuid", p.FacilityID, invoice.ID, payment.ID, exclude).Scan(&sourceRefunds).Error; e != nil {
		return remaining, e
	}
	allocated, e = bSub(allocated, sourceRefunds)
	if e != nil {
		return remaining, e
	}
	return amount.Min(remaining, amount.Min(bFloor(credit), bFloor(allocated))), nil
}
func (s *BillingService) createRefund(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in BillingRefundInput, req string) (any, error) {
	snap, e := s.patient(ctx, tx, p, in.BillingContext, "")
	if e != nil {
		return nil, e
	}
	if e = bEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	value, e := bMoney(in.Amount, false)
	if e != nil {
		return nil, e
	}
	payment, e := s.payment(ctx, tx, p.FacilityID, in.PaymentID)
	if e != nil {
		return nil, e
	}
	if e = s.samePatient(ctx, tx, p.FacilityID, payment.OriginalPatientID, snap.Canonical.ID); e != nil {
		return nil, e
	}
	if in.InvoiceID != nil {
		if _, _, e = s.invoicePatient(ctx, tx, p, *in.InvoiceID, in.BillingContext); e != nil {
			return nil, e
		}
	}
	if payment.Method == "bank_transfer" {
		return nil, bConflict("Penerimaan transfer penjamin tidak dapat dikembalikan melalui kasir atau gateway.")
	}
	if in.Method != "cash" && in.Method != "digital" {
		return nil, bInvalid("Metode refund harus cash/digital.")
	}
	if in.Method == "digital" && (payment.Method != "digital" || payment.ExternalID == "" || s.ports.Gateway == nil || payment.Provider != s.ports.Provider) {
		return nil, bUnavailable("Refund digital memerlukan sumber digital terverifikasi dan adapter provider yang sama.")
	}
	budget, e := s.refundBudget(ctx, tx, p, payment, in.InvoiceID, "")
	if e != nil {
		return nil, e
	}
	if value.Cmp(budget) > 0 {
		return nil, bConflict("Refund melebihi kredit yang tersedia, aplikasi sumber atau sisa receipt setelah refund/reservasi lain.")
	}
	v := BillingRefund{ID: bID(), FacilityID: p.FacilityID, PaymentID: payment.ID, InvoiceID: in.InvoiceID, OriginalPatientID: payment.OriginalPatientID, CanonicalPatientID: snap.Canonical.ID, Party: payment.Party, Amount: value, Method: in.Method, Status: "pending", Version: 1, Provider: payment.Provider, FinanceSnapshot: bRaw(map[string]any{}), Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedBy: p.ID, CreatedAt: s.now(), UpdatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	if _, e = s.patient(ctx, tx, p, in.BillingContext, "refund:"+v.ID); e != nil {
		return nil, e
	}
	e = s.event(ctx, tx, p, "refund_requested", "refund", v.ID, v.Version, v, req)
	return map[string]any{"item": v}, e
}
func (s *BillingService) decideRefund(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id, action string, in BillingAction, req string) (any, error) {
	v, e := s.refund(ctx, tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	snap, e := s.patient(ctx, tx, p, in.BillingContext, "")
	if e != nil {
		return nil, e
	}
	if e = s.samePatient(ctx, tx, p.FacilityID, v.OriginalPatientID, snap.Canonical.ID); e != nil {
		return nil, e
	}
	if e = bVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	if e = bEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if v.Status != "pending" {
		return nil, bConflict("Refund sudah diputuskan.")
	}
	if v.CreatedBy == p.ID {
		return nil, bForbidden("Persetujuan refund membutuhkan petugas berbeda dari pembuat.")
	}
	if action == "approve" {
		source, e := s.payment(ctx, tx, p.FacilityID, v.PaymentID)
		if e != nil {
			return nil, e
		}
		budget, e := s.refundBudget(ctx, tx, p, source, v.InvoiceID, v.ID)
		if e != nil {
			return nil, e
		}
		if v.Amount.Cmp(budget) > 0 {
			return nil, bConflict("Anggaran refund sumber telah berubah.")
		}
		v.Status = "approved"
	} else {
		v.Status = "rejected"
	}
	v.Version++
	v.DecisionReason = in.Reason
	v.DecisionEvidence = in.EvidenceRef
	v.ReviewedBy = &p.ID
	v.ReviewedAt = ptrTime(s.now())
	v.UpdatedAt = s.now()
	if e = tx.Save(&v).Error; e != nil {
		return nil, e
	}
	e = s.event(ctx, tx, p, "refund_"+action, "refund", v.ID, v.Version, v, req)
	return map[string]any{"item": v}, e
}
func (s *BillingService) confirmRefund(ctx context.Context, tx *gorm.DB, p identityapi.Principal, v *BillingRefund, external, proof, recipient string, shift *string, at time.Time, req string) error {
	if v.Status == "confirmed" {
		return nil
	}
	if v.Status != "approved" && v.Status != "dispatching" && v.Status != "unknown" {
		return bConflict("Refund belum disetujui atau sudah terminal.")
	}
	if v.ReviewedAt == nil || at.IsZero() || at.Before(*v.ReviewedAt) || at.After(s.now().Add(5*time.Minute)) {
		return bInvalid("Waktu pengembalian aktual harus sesudah approval.")
	}
	source, e := s.payment(ctx, tx, p.FacilityID, v.PaymentID)
	if e != nil {
		return e
	}
	budget, e := s.refundBudget(ctx, tx, p, source, v.InvoiceID, v.ID)
	if e != nil {
		return e
	}
	if v.Amount.Cmp(budget) > 0 {
		return bConflict("Anggaran refund berubah; rekonsiliasi diperlukan.")
	}
	if v.Method == "cash" {
		if _, e = s.ownOpenShift(ctx, tx, p, shift, at); e != nil {
			return e
		}
		if !textOK(recipient, 3, 200) {
			return bInvalid("Referensi penerima pengembalian cash wajib dicatat.")
		}
		current, e := s.shift(ctx, tx, p.FacilityID, *shift)
		if e != nil {
			return e
		}
		totals, e := s.shiftTotals(ctx, tx, current)
		if e != nil {
			return e
		}
		if v.Amount.Cmp(totals["expected_cash"].(amount.Decimal)) > 0 {
			return bConflict("Saldo cash shift tidak cukup untuk pengeluaran ini.")
		}
		v.ShiftID = shift
		v.RecipientRef = recipient
	} else if !textOK(external, 3, 200) || !textOK(proof, 3, 500) {
		return bConflict("Refund digital memerlukan bukti provider yang diverifikasi server.")
	}
	patient, payer := v.Amount, amount.Decimal{}
	if v.Party == "payer" {
		patient = amount.Decimal{}
		payer = v.Amount
	}
	kind := "refund"
	invoice := ""
	if v.InvoiceID == nil {
		kind = "deposit_refund"
	} else {
		invoice = *v.InvoiceID
	}
	finance, e := s.finance(ctx, tx, p, kind, v.Method, v.Party, v.OriginalPatientID, invoice, v.PaymentID, v.ID, patient, payer, v.Reason, v.EvidenceRef, req, at)
	if e != nil {
		return e
	}
	v.Status = "confirmed"
	v.ExternalID = external
	v.ProviderEvidence = proof
	v.FinanceSnapshot = finance
	v.RefundedAt = &at
	v.ExecutedBy = &p.ID
	v.UpdatedAt = s.now()
	v.Version++
	if e = tx.Save(v).Error; e != nil {
		return e
	}
	if v.InvoiceID != nil {
		iv, e := s.invoice(ctx, tx, p.FacilityID, *v.InvoiceID)
		if e != nil {
			return e
		}
		if e = s.touchInvoice(ctx, tx, &iv); e != nil {
			return e
		}
	}
	return s.event(ctx, tx, p, "refund_confirmed", "refund", v.ID, v.Version, v, req)
}
func (s *BillingService) executeRefund(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in BillingRefundExecuteInput, req string) (any, error) {
	v, e := s.refund(ctx, tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	snap, e := s.patient(ctx, tx, p, in.BillingContext, "")
	if e != nil {
		return nil, e
	}
	if e = s.samePatient(ctx, tx, p.FacilityID, v.OriginalPatientID, snap.Canonical.ID); e != nil {
		return nil, e
	}
	if e = bVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	if e = bEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if v.Method != "cash" || v.Status != "approved" {
		return nil, bConflict("Eksekusi cash hanya pada refund cash yang telah approved; digital memakai adapter.")
	}
	if e = s.confirmRefund(ctx, tx, p, &v, "", in.EvidenceRef, in.RecipientRef, in.ShiftID, in.RefundedAt, req); e != nil {
		return nil, e
	}
	return map[string]any{"item": v}, nil
}
