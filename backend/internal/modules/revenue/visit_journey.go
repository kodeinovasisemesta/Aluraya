package revenue

import (
	"context"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"gorm.io/gorm"
)

// Charge references come from the service owners, so two visits of the same
// patient on the same day cannot share charges through a patient/date match.
func (s *BillingService) VisitBilling(ctx context.Context, tx *gorm.DB, facility, encounter string, refs []revenueapi.VisitChargeRef) (*frontdeskapi.VisitBilling, []string, error) {
	tx = tx.WithContext(ctx)
	result := &frontdeskapi.VisitBilling{Invoices: []frontdeskapi.VisitInvoice{}}
	intents, err := visitCharges(tx, facility, refs, result)
	if err != nil {
		return nil, nil, err
	}

	var invoices []BillingInvoice
	if err = tx.Select("id", "number", "status", "net_amount", "patient_amount", "payer_amount").
		Where("facility_id=? AND encounter_id=?", facility, encounter).Order("updated_at DESC,id").Find(&invoices).Error; err != nil {
		return nil, nil, err
	}
	if len(invoices) == 0 {
		return result, intents, nil
	}
	ids := make([]string, 0, len(invoices))
	for _, inv := range invoices {
		ids = append(ids, inv.ID)
	}
	// Aggregate first. Joining receipts or charges to individual allocations
	// would multiply credits, deposits, partial payments and refunds.
	var movements []struct {
		InvoiceID string
		Totals    billingMovements `gorm:"embedded"`
	}
	err = tx.Raw(`SELECT invoice_id, sum(patient_credit)::numeric(20,4) AS patient_credit,
		sum(payer_credit)::numeric(20,4) AS payer_credit, sum(patient_paid)::numeric(20,4) AS patient_paid,
		sum(payer_paid)::numeric(20,4) AS payer_paid FROM (`+billingBalanceMovements+`) m
		WHERE m.facility_id=? AND m.invoice_id IN ? GROUP BY invoice_id`, facility, ids).Scan(&movements).Error
	if err != nil {
		return nil, nil, err
	}
	totals := make(map[string]billingMovements, len(movements))
	for _, v := range movements {
		totals[v.InvoiceID] = v.Totals
	}
	index := make(map[string]int, len(invoices))
	for _, inv := range invoices {
		bal, err := balanceFromMovements(inv, totals[inv.ID])
		if err != nil {
			return nil, nil, err
		}
		index[inv.ID] = len(result.Invoices)
		result.Invoices = append(result.Invoices, frontdeskapi.VisitInvoice{ID: inv.ID, Number: inv.Number, Status: inv.Status,
			NetAmount: inv.NetAmount.String(), PatientDue: bal.PatientDue.String(), PayerDue: bal.PayerDue.String(),
			PaymentStatus: bal.PaymentStatus, Receipts: []frontdeskapi.VisitReceipt{}})
	}
	// Include only confirmed receipts issued directly for these invoices.
	// A deposit may cover several visits. Its allocation affects the balance
	// above but its full receipt must not be counted as new cash here.
	var receipts []struct {
		InvoiceID                 string
		frontdeskapi.VisitReceipt `gorm:"embedded"`
	}
	err = tx.Raw(`SELECT p.invoice_id,r.id,r.payment_id,r.number,r.amount::text AS amount,r.method,r.party
		FROM revenue.billing_payments p
		JOIN revenue.billing_receipts r ON r.facility_id=p.facility_id AND r.payment_id=p.id
		WHERE p.facility_id=? AND p.invoice_id IN ? AND p.kind='invoice' AND p.status='confirmed'
		ORDER BY r.created_at,r.id`, facility, ids).Scan(&receipts).Error
	if err != nil {
		return nil, nil, err
	}
	for _, r := range receipts {
		invoice := &result.Invoices[index[r.InvoiceID]]
		invoice.Receipts = append(invoice.Receipts, r.VisitReceipt)
	}
	return result, intents, nil
}

func visitCharges(tx *gorm.DB, facility string, refs []revenueapi.VisitChargeRef, result *frontdeskapi.VisitBilling) ([]string, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	ids := make([]string, 0, len(refs))
	owners := make(map[string]revenueapi.VisitChargeRef, len(refs))
	for _, ref := range refs {
		if !revUUID.MatchString(ref.ChargeID) {
			return nil, bUnavailable("Referensi biaya layanan tidak lengkap.")
		}
		ids = append(ids, ref.ChargeID)
		owners[ref.ChargeID] = ref
	}
	var rows []struct {
		ID, SourceKey, SourceDomain, FinanceIntentID, ReversalIntentID string
		Active, Billed                                                 bool
	}
	err := tx.Raw(`SELECT c.id,c.source_domain,c.source_key,c.finance_intent_id,r.finance_intent_id AS reversal_intent_id,
		EXISTS(SELECT 1 FROM revenue.source_claims s WHERE s.facility_id=c.facility_id AND s.active_charge_id=c.id) AS active,
		EXISTS(SELECT 1 FROM revenue.billing_charge_bindings b WHERE b.facility_id=c.facility_id AND b.charge_id=c.id
			AND b.active AND b.invoice_id IS NOT NULL) AS billed
		FROM revenue.charges c
		LEFT JOIN revenue.charges r ON r.facility_id=c.facility_id AND r.reversal_of_id=c.id AND r.kind='reversal'
		WHERE c.facility_id=? AND c.id IN ? AND c.kind='charge' AND NOT c.synthetic`, facility, ids).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) != len(refs) {
		return nil, bUnavailable("Referensi biaya layanan tidak cocok.")
	}
	intents := make([]string, 0, len(rows))
	for _, row := range rows {
		ref := owners[row.ID]
		if row.SourceDomain != ref.SourceDomain || row.SourceKey != ref.SourceKey {
			return nil, bUnavailable("Asal biaya layanan tidak cocok.")
		}
		if row.Active {
			result.ChargeCount++
			if !row.Billed {
				result.UnbilledCount++
			}
		}
		intents = append(intents, row.FinanceIntentID)
		if row.ReversalIntentID != "" {
			intents = append(intents, row.ReversalIntentID)
		}
	}
	return intents, nil
}
