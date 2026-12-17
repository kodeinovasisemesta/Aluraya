package revenue

import (
	"context"

	financeapi "aluraya/backend/internal/modules/finance/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/decimal"
	"gorm.io/gorm"
)

var _ financeapi.PayerBankReceiver = (*BillingService)(nil)

// ReceivePayerTransfer runs inside Finance's approval transaction. Finance
// owns the statement, review and idempotency. Billing must re-read all payer
// balances and claim limits under the same locks as cashier and claim writes.
func (s *BillingService) ReceivePayerTransfer(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in financeapi.PayerTransfer) ([]financeapi.TransferReceipt, error) {
	if err := requireChargeTx(tx); err != nil {
		return nil, err
	}
	if _, provider := bProviderProof(ctx); provider || !p.MFAEnabled || !p.MFAAuthenticated || !p.HasPermission("finance.read") || !p.HasPermission("finance.review") {
		return nil, financeapi.ErrTransferIneligible
	}
	if !revUUID.MatchString(in.TransferID) || !revCode.MatchString(in.GuarantorCode) || !textOK(in.EvidenceRef, 10, 200) ||
		in.ReceivedAt.IsZero() || in.ReceivedAt.After(s.now()) || len(in.Items) < 2 || len(in.Items) > 50 {
		return nil, financeapi.ErrTransferIneligible
	}
	if s.ports.MPIReferences == nil || s.ports.MPIIdentitySnapshots == nil {
		return nil, bUnavailable("Referensi identitas pembayaran belum tersedia.")
	}
	numbers := make([]string, len(in.Items))
	values := make(map[string]decimal.Decimal, len(in.Items))
	for i, item := range in.Items {
		value, err := bMoney(item.Amount, false)
		if _, duplicate := values[item.Number]; err != nil || !revCode.MatchString(item.Number) || duplicate {
			return nil, financeapi.ErrTransferIneligible
		}
		numbers[i], values[item.Number] = item.Number, value
	}
	if err := s.lock(ctx, tx, p); err != nil {
		return nil, err
	}
	rows, payerKind, err := s.remittanceInvoices(ctx, tx, p.FacilityID, in.GuarantorCode, numbers, true)
	if err != nil {
		return nil, err
	}
	if len(rows) != len(numbers) {
		return nil, financeapi.ErrTransferIneligible
	}
	invoices := make(map[string]BillingInvoice, len(rows))
	for _, v := range rows {
		row, err := s.remittanceEligibility(ctx, tx, v, payerKind)
		if err != nil {
			return nil, err
		}
		value := values[v.Number]
		if value.Cmp(row.Available) > 0 || (row.ClaimStatus != "none" &&
			(row.ClaimStatus != "accepted" || row.ClaimRemaining == nil || value.Cmp(*row.ClaimRemaining) > 0)) {
			return nil, financeapi.ErrTransferIneligible
		}
		invoices[v.Number] = v
	}
	receipts := make([]financeapi.TransferReceipt, len(numbers))
	for i, number := range numbers {
		receipts[i], err = s.receiveBankPayment(ctx, tx, p, in, invoices[number], values[number])
		if err != nil {
			return nil, err
		}
	}
	return receipts, nil
}

func (s *BillingService) receiveBankPayment(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in financeapi.PayerTransfer, invoice BillingInvoice, value decimal.Decimal) (financeapi.TransferReceipt, error) {
	var result financeapi.TransferReceipt
	paymentID := bID()
	// Keep the patient snapshot out of the transfer response. Lock the
	// original identity and preserve its current MPI resolution in Billing.
	if err := s.ports.MPIReferences.RecordReferenceUse(ctx, tx, p.FacilityID, invoice.OriginalPatientID, "revenue.billing", "payment:"+paymentID); err != nil {
		return result, err
	}
	snap, err := s.ports.MPIIdentitySnapshots.SnapshotReference(ctx, tx, p.FacilityID, invoice.OriginalPatientID)
	if err != nil {
		return result, err
	}
	now := s.now()
	payment := BillingPayment{
		ID: paymentID, FacilityID: p.FacilityID, BankTransferID: &in.TransferID, InvoiceID: &invoice.ID,
		OriginalPatientID: invoice.OriginalPatientID, CanonicalPatientID: snap.Canonical.ID, PatientSnapshot: bRaw(snap),
		Kind: "invoice", Party: "payer", Method: "bank_transfer", Amount: value, Currency: "IDR",
		Status: "pending", Version: 1, FinanceSnapshot: bRaw(map[string]any{}),
		Reason: "Penerimaan transfer penjamin sesuai mutasi bank", EvidenceRef: in.EvidenceRef,
		CreatedBy: p.ID, ReceivedAt: in.ReceivedAt, CreatedAt: now, UpdatedAt: now,
	}
	if err := tx.WithContext(ctx).Create(&payment).Error; err != nil {
		return result, err
	}
	if err := s.confirmPayment(ctx, tx, p, &payment, "", "", in.ReceivedAt, in.RequestID); err != nil {
		return result, err
	}
	var receipt BillingReceipt
	if err := tx.WithContext(ctx).Select("number").Where("facility_id=? AND payment_id=?", p.FacilityID, payment.ID).Take(&receipt).Error; err != nil {
		return result, err
	}
	return financeapi.TransferReceipt{Number: invoice.Number, PaymentID: payment.ID, ReceiptNumber: receipt.Number}, nil
}
