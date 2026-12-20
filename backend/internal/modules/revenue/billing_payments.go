package revenue

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	amount "aluraya/backend/internal/platform/decimal"
	"context"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

type BillingShiftInput struct {
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
	OpeningCash    string `json:"opening_cash"`
	CountedCash    string `json:"counted_cash"`
	Reason         string `json:"reason"`
	EvidenceRef    string `json:"evidence_ref"`
}
type BillingPaymentInput struct {
	BillingAction
	InvoiceID         *string   `json:"invoice_id"`
	Kind              string    `json:"kind"`
	Party             string    `json:"party"`
	Method            string    `json:"method"`
	Amount            string    `json:"amount"`
	ShiftID           *string   `json:"shift_id"`
	ReceivedAt        time.Time `json:"received_at"`
	ExternalReference string    `json:"external_reference"`
	// Channel is a non-cash payment method code from master data (C1). With
	// method "digital" it records a manual non-cash receipt instead of a gateway
	// request.
	Channel string `json:"channel"`
}
type BillingDepositInput struct {
	BillingAction
	InvoiceID        string `json:"invoice_id"`
	DepositPaymentID string `json:"deposit_payment_id"`
	Amount           string `json:"amount"`
}

func (s *BillingService) shift(ctx context.Context, tx *gorm.DB, fac, id string) (BillingShift, error) {
	var v BillingShift
	if !revUUID.MatchString(id) {
		return v, bInvalid("ID shift wajib UUID.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", fac, id).Take(&v).Error
	return v, e
}
func (s *BillingService) ownOpenShift(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id *string, at time.Time) (BillingShift, error) {
	var v BillingShift
	if id == nil {
		return v, bInvalid("Penerimaan/pengeluaran cash memerlukan shift sendiri yang terbuka.")
	}
	v, e := s.shift(ctx, tx, p.FacilityID, *id)
	if e != nil {
		return v, e
	}
	if v.Status != "open" || v.OpenedBy != p.ID {
		return v, bForbidden("Cash hanya dicatat pada shift petugas sendiri yang masih open.")
	}
	if at.IsZero() || at.Before(v.OpenedAt) || at.After(s.now()) {
		return v, bInvalid("Waktu uang berpindah harus aktual dalam shift aktif.")
	}
	return v, nil
}
func (s *BillingService) shiftTotals(ctx context.Context, tx *gorm.DB, v BillingShift) (map[string]any, error) {
	var totals struct{ Receipts, Refunds, Noncash amount.Decimal }
	if e := tx.WithContext(ctx).Raw(`SELECT COALESCE((SELECT sum(amount) FROM revenue.billing_payments WHERE facility_id=? AND shift_id=? AND method='cash' AND status='confirmed'),0)::numeric(20,4) AS receipts,COALESCE((SELECT sum(amount) FROM revenue.billing_refunds WHERE facility_id=? AND shift_id=? AND method='cash' AND status='confirmed'),0)::numeric(20,4) AS refunds,COALESCE((SELECT sum(amount) FROM revenue.billing_payments WHERE facility_id=? AND shift_id=? AND method='digital' AND channel<>'' AND status='confirmed'),0)::numeric(20,4) AS noncash`, v.FacilityID, v.ID, v.FacilityID, v.ID, v.FacilityID, v.ID).Scan(&totals).Error; e != nil {
		return nil, e
	}
	expected, e := bSum(v.OpeningCash, totals.Receipts)
	if e != nil {
		return nil, e
	}
	expected, e = bSub(expected, totals.Refunds)
	if e != nil {
		return nil, e
	}
	// Per-service recap (C5): receipts by the invoice's service, deposits apart.
	byService := []struct {
		Service string         `json:"service"`
		Cash    amount.Decimal `json:"cash"`
		Noncash amount.Decimal `json:"noncash"`
	}{}
	if e := tx.WithContext(ctx).Raw(`SELECT COALESCE(i.service_kind,'deposit') AS service,
  COALESCE(sum(p.amount) FILTER (WHERE p.method='cash'),0)::numeric(20,4) AS cash,
  COALESCE(sum(p.amount) FILTER (WHERE p.method='digital' AND p.channel<>''),0)::numeric(20,4) AS noncash
 FROM revenue.billing_payments p LEFT JOIN revenue.billing_invoices i ON i.id=p.invoice_id AND i.facility_id=p.facility_id
 WHERE p.facility_id=? AND p.shift_id=? AND p.status='confirmed'
 GROUP BY 1 ORDER BY 1`, v.FacilityID, v.ID).Scan(&byService).Error; e != nil {
		return nil, e
	}
	return map[string]any{"opening_cash": v.OpeningCash, "cash_receipts": totals.Receipts, "cash_refunds": totals.Refunds, "expected_cash": expected, "noncash_receipts": totals.Noncash, "by_service": byService}, nil
}
func (s *BillingService) createShift(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in BillingShiftInput, req string) (any, error) {
	if e := bEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	opening, e := bMoney(in.OpeningCash, true)
	if e != nil {
		return nil, e
	}
	var n int64
	if e = tx.Model(&BillingShift{}).Where("facility_id=? AND opened_by=? AND status IN('open','closing','recount_pending')", p.FacilityID, p.ID).Count(&n).Error; e != nil {
		return nil, e
	}
	if n > 0 {
		return nil, bConflict("Petugas masih mempunyai shift open/closing.")
	}
	v := BillingShift{ID: bID(), FacilityID: p.FacilityID, Status: "open", OpeningCash: opening, Version: 1, OpenedBy: p.ID, OpenedAt: s.now(), Reason: in.Reason, EvidenceRef: in.EvidenceRef}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	e = s.event(ctx, tx, p, "shift_opened", "shift", v.ID, v.Version, v, req)
	return map[string]any{"item": v}, e
}
func (s *BillingService) shiftAction(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id, action string, in BillingShiftInput, req string) (any, error) {
	v, e := s.shift(ctx, tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	if e = bVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	if e = bEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	switch action {
	case "close", "recount":
		if v.OpenedBy != p.ID {
			return nil, bForbidden("Hanya pemilik shift dapat mengajukan hitungan kas.")
		}
		if action == "close" && v.Status != "open" || action == "recount" && v.Status != "recount_pending" {
			return nil, bConflict("Status shift tidak sesuai untuk pengajuan hitungan.")
		}
		counted, e := bMoney(in.CountedCash, true)
		if e != nil {
			return nil, e
		}
		totals, e := s.shiftTotals(ctx, tx, v)
		if e != nil {
			return nil, e
		}
		expected := totals["expected_cash"].(amount.Decimal)
		if action == "recount" && (v.ExpectedCash == nil || expected.Cmp(*v.ExpectedCash) != 0) {
			return nil, bConflict("Mutasi cash berubah setelah pengajuan closing; lakukan rekonsiliasi terlebih dahulu.")
		}
		difference, e := bSub(counted, expected)
		if e != nil {
			return nil, e
		}
		v.CountedCash = &counted
		v.ExpectedCash = &expected
		v.Difference = &difference
		v.Status = "closing"
		v.SubmittedAt = ptrTime(s.now())
	case "return-close":
		if v.Status != "closing" {
			return nil, bConflict("Shift belum diajukan closing.")
		}
		if v.OpenedBy == p.ID {
			return nil, bForbidden("Pengembalian closing memerlukan reviewer berbeda.")
		}
		v.Status = "recount_pending"
	case "approve-close":
		if v.Status != "closing" {
			return nil, bConflict("Shift belum diajukan closing.")
		}
		if v.OpenedBy == p.ID {
			return nil, bForbidden("Closing memerlukan reviewer berbeda.")
		}
		totals, e := s.shiftTotals(ctx, tx, v)
		if e != nil {
			return nil, e
		}
		if v.ExpectedCash == nil || totals["expected_cash"].(amount.Decimal).Cmp(*v.ExpectedCash) != 0 {
			return nil, bConflict("Mutasi cash berubah setelah pengajuan closing.")
		}
		v.Status = "closed"
		v.ClosedBy = &p.ID
		v.ClosedAt = ptrTime(s.now())
	default:
		return nil, bInvalid("Aksi shift tidak tersedia.")
	}
	v.Version++
	v.Reason = in.Reason
	v.EvidenceRef = in.EvidenceRef
	if e = tx.Save(&v).Error; e != nil {
		return nil, e
	}
	e = s.event(ctx, tx, p, "shift_"+action, "shift", v.ID, v.Version, v, req)
	return map[string]any{"item": v}, e
}
func (s *BillingService) payment(ctx context.Context, tx *gorm.DB, fac, id string) (BillingPayment, error) {
	var v BillingPayment
	if !revUUID.MatchString(id) {
		return v, bInvalid("ID pembayaran wajib UUID.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", fac, id).Take(&v).Error
	return v, e
}
func (s *BillingService) pendingAmount(ctx context.Context, tx *gorm.DB, fac, invoice, party, exclude string) (amount.Decimal, error) {
	var v amount.Decimal
	e := tx.WithContext(ctx).Model(&BillingPayment{}).Select("COALESCE(sum(amount),0)::numeric(20,4)").Where("facility_id=? AND invoice_id=? AND party=? AND status IN('pending','dispatching','unknown') AND id<>?::uuid", fac, invoice, party, exclude).Scan(&v).Error
	return v, e
}
func (s *BillingService) availableDue(ctx context.Context, tx *gorm.DB, v BillingInvoice, party, exclude string) (amount.Decimal, error) {
	bal, e := s.balance(ctx, tx, v)
	if e != nil {
		return amount.Decimal{}, e
	}
	due := bal.PatientDue
	if party == "payer" {
		due = bal.PayerDue
	}
	if exclude == "" {
		exclude = "00000000-0000-0000-0000-000000000000"
	}
	reserved, e := s.pendingAmount(ctx, tx, v.FacilityID, v.ID, party, exclude)
	if e != nil {
		return due, e
	}
	due, e = bSub(due, reserved)
	return bFloor(due), e
}
func (s *BillingService) createPayment(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in BillingPaymentInput, req string) (any, error) {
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
	if (in.Kind != "invoice" && in.Kind != "deposit") || (in.Party != "patient" && in.Party != "payer") || (in.Method != "cash" && in.Method != "digital") || len(in.ExternalReference) > 200 || (in.Channel != "" && in.Method != "digital") {
		return nil, bInvalid("Jenis, pihak, metode atau referensi pembayaran tidak sah.")
	}
	manual := in.Method == "digital" && in.Channel != ""
	if manual {
		method, e := s.noncashChannel(ctx, tx, p.FacilityID, in.Channel)
		if e != nil {
			return nil, e
		}
		in.ExternalReference = strings.TrimSpace(in.ExternalReference)
		if method.RequiresReference && !textOK(in.ExternalReference, 3, 200) {
			return nil, bInvalid("Nomor referensi " + method.Name + " wajib diisi (3-200 karakter).")
		}
	}
	if in.ReceivedAt.IsZero() || in.ReceivedAt.After(s.now()) {
		return nil, bInvalid("Waktu penerimaan/request harus aktual.")
	}
	var invoice *BillingInvoice
	if in.Kind == "invoice" {
		if in.InvoiceID == nil {
			return nil, bInvalid("Pembayaran invoice memerlukan invoice.")
		}
		v, _, e := s.invoicePatient(ctx, tx, p, *in.InvoiceID, in.BillingContext)
		if e != nil {
			return nil, e
		}
		if v.Status != "issued" {
			return nil, bConflict("Pembayaran memerlukan invoice issued.")
		}
		if in.Party == "payer" && v.GuarantorID == nil {
			return nil, bConflict("Invoice tidak mempunyai alokasi penjamin.")
		}
		due, e := s.availableDue(ctx, tx, v, in.Party, "")
		if e != nil {
			return nil, e
		}
		if value.Cmp(due) > 0 {
			return nil, bConflict("Pembayaran melebihi sisa tagihan setelah reservasi pembayaran digital pending/unknown.")
		}
		invoice = &v
	} else if in.InvoiceID != nil || in.Party != "patient" {
		return nil, bInvalid("Deposit hanya untuk pasien tanpa invoice.")
	}
	if in.Method == "cash" || (manual && in.ShiftID != nil) {
		// Manual non-cash may name the cashier shift for the shift recap; it
		// never counts as cash in the drawer.
		if _, e = s.ownOpenShift(ctx, tx, p, in.ShiftID, in.ReceivedAt); e != nil {
			return nil, e
		}
	} else if !manual {
		if s.ports.Gateway == nil || !revCode.MatchString(s.ports.Provider) {
			return nil, bUnavailable("Adapter pembayaran digital belum dikonfigurasi; gunakan alur yang tersedia.")
		}
		if in.ShiftID != nil {
			return nil, bInvalid("Pembayaran digital tidak memakai shift cash.")
		}
	}
	now := s.now()
	provider := s.ports.Provider
	if manual {
		provider = ""
	}
	v := BillingPayment{ID: bID(), FacilityID: p.FacilityID, OriginalPatientID: in.PatientID, CanonicalPatientID: snap.Canonical.ID, PatientSnapshot: bRaw(snap), InvoiceID: in.InvoiceID, Kind: in.Kind, Party: in.Party, Method: in.Method, Amount: value, Currency: "IDR", ShiftID: in.ShiftID, Status: "pending", Version: 1, Provider: provider, ExternalReference: in.ExternalReference, Channel: in.Channel, FinanceSnapshot: bRaw(map[string]any{}), Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedBy: p.ID, ReceivedAt: in.ReceivedAt, CreatedAt: now, UpdatedAt: now}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	if _, e = s.patient(ctx, tx, p, in.BillingContext, "payment:"+v.ID); e != nil {
		return nil, e
	}
	if in.Method == "cash" {
		if e = s.confirmPayment(ctx, tx, p, &v, "", in.EvidenceRef, in.ReceivedAt, req); e != nil {
			return nil, e
		}
	} else if manual {
		// The cashier saw the card slip, transfer proof or QRIS receipt; the
		// unique external ID keeps manual receipts apart from gateway events.
		if e = s.confirmPayment(ctx, tx, p, &v, "manual:"+v.ID, in.EvidenceRef, in.ReceivedAt, req); e != nil {
			return nil, e
		}
	} else {
		if invoice != nil {
			if e = s.touchInvoice(ctx, tx, invoice); e != nil {
				return nil, e
			}
		}
		if e = s.event(ctx, tx, p, "payment_requested", "payment", v.ID, v.Version, v, req); e != nil {
			return nil, e
		}
	}
	return s.paymentRead(ctx, tx, p.FacilityID, v.ID)
}
func (s *BillingService) confirmPayment(ctx context.Context, tx *gorm.DB, p identityapi.Principal, v *BillingPayment, external, evidence string, at time.Time, req string) error {
	if v.Status == "confirmed" {
		return nil
	}
	if v.Status == "failed" {
		return bConflict("Pembayaran terminal gagal tidak dapat diubah menjadi lunas.")
	}
	confirmedAt := at
	if v.Method == "bank_transfer" {
		// A reviewed statement may predate entry. Keep its actual value date
		// for Finance while recording the time of approval in Billing.
		confirmedAt = s.now()
		if v.BankTransferID == nil || v.Kind != "invoice" || v.Party != "payer" || v.InvoiceID == nil || at.IsZero() || !v.ReceivedAt.Equal(at) || at.After(confirmedAt) {
			return bInvalid("Referensi atau waktu transfer penjamin tidak sah.")
		}
	} else if at.IsZero() || at.After(s.now().Add(5*time.Minute)) || at.Before(v.CreatedAt.Add(-5*time.Minute)) {
		return bInvalid("Waktu bukti provider/penerimaan tidak sah.")
	}
	if v.Method == "digital" && (!textOK(external, 3, 200) || !textOK(evidence, 3, 500)) {
		return bConflict("Konfirmasi digital memerlukan ID dan bukti provider yang diverifikasi server.")
	}
	var invoice *BillingInvoice
	if v.InvoiceID != nil {
		iv, e := s.invoice(ctx, tx, p.FacilityID, *v.InvoiceID)
		if e != nil {
			return e
		}
		if iv.Status != "issued" {
			return bConflict("Invoice tidak lagi issued; rekonsiliasi diperlukan.")
		}
		due, e := s.availableDue(ctx, tx, iv, v.Party, v.ID)
		if e != nil {
			return e
		}
		if v.Amount.Cmp(due) > 0 {
			return bConflict("Nominal konfirmasi melebihi alokasi yang masih tersedia.")
		}
		invoice = &iv
	}
	patient, payer := v.Amount, amount.Decimal{}
	if v.Party == "payer" {
		patient = amount.Decimal{}
		payer = v.Amount
	}
	kind := "cash_receipt"
	switch v.Method {
	case "digital":
		kind = "digital_receipt"
	case "bank_transfer":
		kind = "bank_receipt"
	}
	if v.Kind == "deposit" {
		kind = "deposit_receipt"
	}
	invoiceID := ""
	if v.InvoiceID != nil {
		invoiceID = *v.InvoiceID
	}
	finance, e := s.finance(ctx, tx, p, kind, v.Method, v.Party, v.OriginalPatientID, invoiceID, v.ID, v.ID, patient, payer, v.Reason, v.EvidenceRef, req, at)
	if e != nil {
		return e
	}
	v.Status = "confirmed"
	v.ExternalID = external
	v.ProviderEvidence = evidence
	v.FinanceSnapshot = finance
	v.ConfirmedAt = &confirmedAt
	v.Version++
	v.UpdatedAt = s.now()
	if e = tx.Save(v).Error; e != nil {
		return e
	}
	number, e := s.number(ctx, tx, p.FacilityID, "rcpt")
	if e != nil {
		return e
	}
	receipt := BillingReceipt{ID: bID(), FacilityID: p.FacilityID, PaymentID: v.ID, Number: number, Amount: v.Amount, Party: v.Party, Method: v.Method, Snapshot: bRaw(v), CreatedBy: p.ID, CreatedAt: s.now()}
	if e = tx.Create(&receipt).Error; e != nil {
		return e
	}
	if invoice != nil {
		a := BillingAllocation{ID: bID(), FacilityID: p.FacilityID, InvoiceID: invoice.ID, PaymentID: v.ID, Kind: "payment", Party: v.Party, Amount: v.Amount, FinanceSnapshot: finance, Reason: v.Reason, EvidenceRef: v.EvidenceRef, CreatedBy: p.ID, CreatedAt: s.now()}
		if e = tx.Create(&a).Error; e != nil {
			return e
		}
		if e = s.touchInvoice(ctx, tx, invoice); e != nil {
			return e
		}
	}
	return s.event(ctx, tx, p, "payment_confirmed", "payment", v.ID, v.Version, map[string]any{"payment": v, "receipt": receipt}, req)
}
func (s *BillingService) paymentRead(ctx context.Context, tx *gorm.DB, fac, id string) (map[string]any, error) {
	v, e := s.payment(ctx, tx, fac, id)
	if e != nil {
		return nil, e
	}
	var receipt BillingReceipt
	er := tx.Where("facility_id=? AND payment_id=?", fac, id).Take(&receipt).Error
	if er != nil && er != gorm.ErrRecordNotFound {
		return nil, er
	}
	history := []BillingHistory{}
	if e = tx.Where("facility_id=? AND object_type='payment' AND object_id=?", fac, id).Order("occurred_at,id").Limit(200).Find(&history).Error; e != nil {
		return nil, e
	}
	result := map[string]any{"item": v, "receipt": nil, "history": history, "events": history}
	if receipt.ID != "" {
		result["receipt"] = receipt
	}
	if v.InvoiceID != nil {
		invoice, e := s.invoice(ctx, tx, fac, *v.InvoiceID)
		if e != nil {
			return nil, e
		}
		bal, e := s.balance(ctx, tx, invoice)
		if e != nil {
			return nil, e
		}
		result["balance"] = bal
	}
	return result, nil
}
func (s *BillingService) depositBalance(ctx context.Context, tx *gorm.DB, v BillingPayment) (map[string]any, error) {
	if v.Kind != "deposit" || v.Status != "confirmed" {
		return nil, bConflict("Sumber bukan deposit confirmed.")
	}
	var sums struct{ Applied, Refunded, Reserved amount.Decimal }
	if e := tx.WithContext(ctx).Raw(`SELECT COALESCE((SELECT sum(amount) FROM revenue.billing_allocations WHERE facility_id=? AND payment_id=? AND kind='deposit'),0)::numeric(20,4) AS applied,COALESCE((SELECT sum(amount) FROM revenue.billing_refunds WHERE facility_id=? AND payment_id=? AND invoice_id IS NULL AND status='confirmed'),0)::numeric(20,4) AS refunded,COALESCE((SELECT sum(amount) FROM revenue.billing_refunds WHERE facility_id=? AND payment_id=? AND invoice_id IS NULL AND status IN('pending','approved','dispatching','unknown')),0)::numeric(20,4) AS reserved`, v.FacilityID, v.ID, v.FacilityID, v.ID, v.FacilityID, v.ID).Scan(&sums).Error; e != nil {
		return nil, e
	}
	available, e := bSub(v.Amount, sums.Applied)
	if e != nil {
		return nil, e
	}
	available, e = bSub(available, sums.Refunded)
	if e != nil {
		return nil, e
	}
	available, e = bSub(available, sums.Reserved)
	if e != nil {
		return nil, e
	}
	if available.Sign() < 0 {
		return nil, bConflict("Subledger deposit perlu direkonsiliasi.")
	}
	return map[string]any{"payment_id": v.ID, "original_amount": v.Amount, "available_amount": available, "applied_amount": sums.Applied, "refunded_amount": sums.Refunded, "reserved_refund_amount": sums.Reserved, "patient_snapshot": v.PatientSnapshot}, nil
}
func (s *BillingService) applyDeposit(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in BillingDepositInput, req string) (any, error) {
	invoice, snap, e := s.invoicePatient(ctx, tx, p, in.InvoiceID, in.BillingContext)
	if e != nil {
		return nil, e
	}
	if invoice.Status != "issued" {
		return nil, bConflict("Aplikasi deposit hanya pada invoice issued.")
	}
	if e = bEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	value, e := bMoney(in.Amount, false)
	if e != nil {
		return nil, e
	}
	payment, e := s.payment(ctx, tx, p.FacilityID, in.DepositPaymentID)
	if e != nil {
		return nil, e
	}
	if e = s.samePatient(ctx, tx, p.FacilityID, payment.OriginalPatientID, snap.Canonical.ID); e != nil {
		return nil, e
	}
	deposit, e := s.depositBalance(ctx, tx, payment)
	if e != nil {
		return nil, e
	}
	due, e := s.availableDue(ctx, tx, invoice, "patient", "")
	if e != nil {
		return nil, e
	}
	if value.Cmp(due) > 0 || value.Cmp(deposit["available_amount"].(amount.Decimal)) > 0 {
		return nil, bConflict("Aplikasi melebihi deposit tersedia atau sisa pasien setelah reservasi pembayaran.")
	}
	v := BillingAllocation{ID: bID(), FacilityID: p.FacilityID, InvoiceID: invoice.ID, PaymentID: payment.ID, Kind: "deposit", Party: "patient", Amount: value, Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedBy: p.ID, CreatedAt: s.now()}
	v.FinanceSnapshot, e = s.finance(ctx, tx, p, "deposit_apply", "deposit", "patient", invoice.OriginalPatientID, invoice.ID, payment.ID, v.ID, value, amount.Decimal{}, in.Reason, in.EvidenceRef, req, s.now())
	if e != nil {
		return nil, e
	}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	if e = s.touchInvoice(ctx, tx, &invoice); e != nil {
		return nil, e
	}
	if _, e = s.patient(ctx, tx, p, in.BillingContext, "deposit_application:"+v.ID); e != nil {
		return nil, e
	}
	if e = s.event(ctx, tx, p, "deposit_applied", "allocation", v.ID, 1, v, req); e != nil {
		return nil, e
	}
	bal, e := s.balance(ctx, tx, invoice)
	return map[string]any{"item": v, "balance": bal}, e
}
func (s *BillingService) cancelPayment(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in BillingAction, req string) (any, error) {
	v, e := s.payment(ctx, tx, p.FacilityID, id)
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
	if v.Method != "digital" || v.Status != "pending" || v.ExternalID != "" {
		return nil, bConflict("Hanya intent digital yang belum dikirim dapat dibatalkan; unknown memerlukan rekonsiliasi provider.")
	}
	var dispatched int64
	if e = tx.Model(&BillingHistory{}).Where("facility_id=? AND object_type='payment' AND object_id=? AND action='payment_dispatching'", p.FacilityID, v.ID).Count(&dispatched).Error; e != nil {
		return nil, e
	}
	if dispatched > 0 {
		return nil, bConflict("Request sudah pernah dikirim; periksa hasil provider terlebih dahulu.")
	}
	v.Status = "failed"
	v.Version++
	v.UpdatedAt = s.now()
	if e = tx.Save(&v).Error; e != nil {
		return nil, e
	}
	if v.InvoiceID != nil {
		invoice, e := s.invoice(ctx, tx, p.FacilityID, *v.InvoiceID)
		if e != nil {
			return nil, e
		}
		if e = s.touchInvoice(ctx, tx, &invoice); e != nil {
			return nil, e
		}
	}
	e = s.event(ctx, tx, p, "payment_cancelled", "payment", v.ID, v.Version, map[string]any{"payment": v, "reason": in.Reason, "evidence_ref": in.EvidenceRef}, req)
	return map[string]any{"item": v}, e
}

var _ = strings.TrimSpace

// BillingSplitPaymentInput pays one invoice with several methods at once (C1),
// for example part cash and part debit card. All parts are written in one
// transaction: either every part is received or none.
type BillingSplitPaymentInput struct {
	BillingAction
	InvoiceID  string          `json:"invoice_id"`
	ShiftID    *string         `json:"shift_id"`
	ReceivedAt time.Time       `json:"received_at"`
	Tenders    []BillingTender `json:"tenders"`
}

type BillingTender struct {
	// Channel is "TUNAI" for cash or a non-cash method code.
	Channel           string `json:"channel"`
	Amount            string `json:"amount"`
	ExternalReference string `json:"external_reference"`
}

const maxTenders = 5

func (s *BillingService) createSplitPayment(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in BillingSplitPaymentInput, req string) (any, error) {
	if len(in.Tenders) < 1 || len(in.Tenders) > maxTenders {
		return nil, bInvalid("Pembayaran gabungan berisi 1 sampai 5 cara bayar.")
	}
	methods, e := s.paymentMethods(ctx, tx, p.FacilityID)
	if e != nil {
		return nil, e
	}
	settlement := map[string]string{}
	for _, m := range methods {
		if m.Active {
			settlement[m.Code] = m.Settlement
		}
	}
	seen := map[string]bool{}
	payments := []any{}
	for i, t := range in.Tenders {
		kind, ok := settlement[t.Channel]
		if !ok || seen[t.Channel] {
			return nil, bInvalid("Setiap cara bayar harus aktif di master dan hanya muncul sekali.")
		}
		seen[t.Channel] = true
		one := BillingPaymentInput{BillingAction: in.BillingAction, InvoiceID: &in.InvoiceID, Kind: "invoice", Party: "patient", Amount: t.Amount, ShiftID: in.ShiftID, ReceivedAt: in.ReceivedAt, ExternalReference: t.ExternalReference}
		if kind == "cash" {
			one.Method = "cash"
		} else {
			one.Method, one.Channel = "digital", t.Channel
		}
		result, e := s.createPayment(ctx, tx, p, one, fmt.Sprintf("%s:%d", req, i))
		if e != nil {
			return nil, e
		}
		payments = append(payments, result)
	}
	return map[string]any{"payments": payments}, nil
}
