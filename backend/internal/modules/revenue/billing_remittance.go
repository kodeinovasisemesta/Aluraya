package revenue

import (
	"context"

	financeapi "aluraya/backend/internal/modules/finance/api"
	"aluraya/backend/internal/platform/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// LookupPayerInvoices is strictly read-only. Do not use invoiceRead here: it
// locks rows and loads the patient record and clinical context.
func (s *BillingService) LookupPayerInvoices(ctx context.Context, tx *gorm.DB, facility, payerCode string, numbers []string) (map[string]financeapi.PayerInvoice, error) {
	if err := requireChargeTx(tx); err != nil {
		return nil, err
	}
	if !revUUID.MatchString(facility) || !revCode.MatchString(payerCode) || len(numbers) < 1 || len(numbers) > 50 {
		return nil, gorm.ErrInvalidData
	}
	rows, payerKind, err := s.remittanceInvoices(ctx, tx, facility, payerCode, numbers, false)
	if err != nil {
		return nil, err
	}
	result := make(map[string]financeapi.PayerInvoice, len(rows))
	for _, v := range rows {
		row, err := s.remittanceEligibility(ctx, tx, v, payerKind)
		if err != nil {
			return nil, err
		}
		result[v.Number] = row
	}
	return result, nil
}

// A batch has one unambiguous guarantor in one facility. Only the approval
// path may lock rows. Acquire all invoice locks in a stable order before
// computing balances or creating any payments.
func (s *BillingService) remittanceInvoices(ctx context.Context, tx *gorm.DB, facility, code string, numbers []string, lock bool) ([]BillingInvoice, string, error) {
	var payers []Guarantor
	payerQuery := tx.WithContext(ctx).Select("id", "kind").
		Where("facility_id=? AND lower(code)=lower(?) AND kind IN ('bpjs','insurance','corporate')", facility, code)
	invoiceQuery := tx.WithContext(ctx).Omit("patient_snapshot", "reason", "evidence_ref").
		Where("facility_id=? AND number IN ? AND status='issued' AND currency='IDR' AND payer_amount>0", facility, numbers)
	if lock {
		payerQuery = payerQuery.Clauses(clause.Locking{Strength: "SHARE"})
		invoiceQuery = invoiceQuery.Clauses(clause.Locking{Strength: "UPDATE"}).Order("id")
	}
	if err := payerQuery.Limit(2).Find(&payers).Error; err != nil || len(payers) != 1 {
		return nil, "", err
	}
	var rows []BillingInvoice
	err := invoiceQuery.Where("guarantor_id=?", payers[0].ID).Find(&rows).Error
	return rows, payers[0].Kind, err
}

func (s *BillingService) remittanceEligibility(ctx context.Context, tx *gorm.DB, v BillingInvoice, payerKind string) (financeapi.PayerInvoice, error) {
	row := financeapi.PayerInvoice{ClaimStatus: "none"}
	if payerKind == "bpjs" {
		row.ClaimStatus = "unconfirmed"
	}
	bal, err := s.balance(ctx, tx, v)
	if err != nil {
		return row, err
	}
	row.Reserved, err = s.pendingAmount(ctx, tx, v.FacilityID, v.ID, "payer", "00000000-0000-0000-0000-000000000000")
	if err != nil {
		return row, err
	}
	available, err := bal.PayerDue.Sub(row.Reserved)
	if err != nil {
		return row, err
	}
	row.Available = bFloor(available)
	err = s.remittanceClaim(ctx, tx, v, bal, &row)
	return row, err
}

// A reviewed claim cannot be used after a change to its underlying invoice
// content. Compare exactly the same snapshot as the claims reconciliation.
func (s *BillingService) remittanceClaim(ctx context.Context, tx *gorm.DB, v BillingInvoice, bal BillingBalance, row *financeapi.PayerInvoice) error {
	var claim ClaimCase
	q := tx.WithContext(ctx).Select("id", "guarantor_id", "status", "latest_packet_id", "accepted_amount").
		Where("facility_id=? AND invoice_id=?", v.FacilityID, v.ID).Limit(1).Find(&claim)
	if q.Error != nil || q.RowsAffected == 0 {
		return q.Error
	}
	row.ClaimStatus = "unconfirmed"
	if claim.GuarantorID != *v.GuarantorID || claim.LatestPacketID == nil {
		if claim.Status == "accepted" || claim.Status == "paid" || claim.GuarantorID != *v.GuarantorID {
			row.ClaimStatus = "stale"
		}
		return nil
	}
	var packet ClaimPacket
	q = tx.WithContext(ctx).Select("invoice_content_hash", "status").Where("facility_id=? AND case_id=? AND id=?", v.FacilityID, claim.ID, *claim.LatestPacketID).Limit(1).Find(&packet)
	if q.Error != nil {
		return q.Error
	}
	if q.RowsAffected == 0 || (packet.Status != "reviewed" && (claim.Status == "accepted" || claim.Status == "paid")) {
		row.ClaimStatus = "stale"
		return nil
	}
	if packet.Status != "reviewed" {
		return nil
	}
	lines, credits := []BillingInvoiceLine{}, []BillingAdjustment{}
	for _, dst := range []any{&lines, &credits} {
		if err := tx.WithContext(ctx).Where("facility_id=? AND invoice_id=?", v.FacilityID, v.ID).Order("created_at,id").Find(dst).Error; err != nil {
			return err
		}
	}
	if bHash(billingContentSnapshot(v, lines, credits)) != packet.InvoiceContentHash {
		row.ClaimStatus = "stale"
		return nil
	}
	if claim.Status == "paid" {
		row.ClaimStatus = "paid"
		return nil
	}
	if claim.Status != "accepted" {
		return nil
	}
	accepted, err := decimal.Parse(claim.AcceptedAmount)
	if err != nil {
		return err
	}
	net, err := accepted.Sub(bal.PayerPaid)
	if err != nil {
		return err
	}
	free, err := bFloor(net).Sub(row.Reserved)
	if err != nil {
		return err
	}
	free = bFloor(free)
	row.ClaimStatus = "accepted"
	row.ClaimRemaining = &free
	return nil
}
