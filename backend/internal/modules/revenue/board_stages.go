package revenue

import (
	"context"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	"gorm.io/gorm"
)

// PaymentStages fills the payment stage of outpatient visits from issued
// invoices: done when every issued invoice is settled, pending otherwise.
// Visits without an issued invoice keep "none". Amounts are not returned.
func (s *BillingService) PaymentStages(ctx context.Context, tx *gorm.DB, facility string, encounters []string, stages map[string]*frontdeskapi.VisitStages) error {
	if len(encounters) == 0 {
		return nil
	}
	tx = tx.WithContext(ctx)
	var invoices []BillingInvoice
	if err := tx.Select("id", "encounter_id", "status", "net_amount", "patient_amount", "payer_amount").
		Where("facility_id=? AND encounter_id IN ? AND status='issued'", facility, encounters).Find(&invoices).Error; err != nil {
		return err
	}
	if len(invoices) == 0 {
		return nil
	}
	ids := make([]string, 0, len(invoices))
	for _, inv := range invoices {
		ids = append(ids, inv.ID)
	}
	var movements []struct {
		InvoiceID string
		Totals    billingMovements `gorm:"embedded"`
	}
	err := tx.Raw(`SELECT invoice_id, sum(patient_credit)::numeric(20,4) AS patient_credit,
		sum(payer_credit)::numeric(20,4) AS payer_credit, sum(patient_paid)::numeric(20,4) AS patient_paid,
		sum(payer_paid)::numeric(20,4) AS payer_paid FROM (`+billingBalanceMovements+`) m
		WHERE m.facility_id=? AND m.invoice_id IN ? GROUP BY invoice_id`, facility, ids).Scan(&movements).Error
	if err != nil {
		return err
	}
	totals := make(map[string]billingMovements, len(movements))
	for _, v := range movements {
		totals[v.InvoiceID] = v.Totals
	}
	for _, inv := range invoices {
		st := stages[inv.EncounterID]
		if st == nil {
			continue
		}
		bal, err := balanceFromMovements(inv, totals[inv.ID])
		if err != nil {
			return err
		}
		if bal.PaymentStatus == "settled" || bal.PaymentStatus == "refund_due" {
			if st.Payment == frontdeskapi.StageNone {
				st.Payment = frontdeskapi.StageDone
			}
		} else {
			st.Payment = frontdeskapi.StagePending
		}
	}
	return nil
}

// Payment flags for the pharmacy queue (D1). Only encounters with an issued
// invoice are present: "awaiting_payment" while the patient still owes,
// "payer" when the patient owes nothing and a payer carries the bill, "paid"
// otherwise. It is a marker only; it never blocks dispensing.
func (s *BillingService) PatientPaymentFlags(ctx context.Context, tx *gorm.DB, facility string, encounters []string) (map[string]string, error) {
	flags := map[string]string{}
	if len(encounters) == 0 {
		return flags, nil
	}
	tx = tx.WithContext(ctx)
	var invoices []BillingInvoice
	if err := tx.Select("id", "encounter_id", "status", "net_amount", "patient_amount", "payer_amount").
		Where("facility_id=? AND encounter_id IN ? AND status='issued'", facility, encounters).Find(&invoices).Error; err != nil || len(invoices) == 0 {
		return flags, err
	}
	ids := make([]string, 0, len(invoices))
	for _, inv := range invoices {
		ids = append(ids, inv.ID)
	}
	var movements []struct {
		InvoiceID string
		Totals    billingMovements `gorm:"embedded"`
	}
	if err := tx.Raw(`SELECT invoice_id, sum(patient_credit)::numeric(20,4) AS patient_credit,
		sum(payer_credit)::numeric(20,4) AS payer_credit, sum(patient_paid)::numeric(20,4) AS patient_paid,
		sum(payer_paid)::numeric(20,4) AS payer_paid FROM (`+billingBalanceMovements+`) m
		WHERE m.facility_id=? AND m.invoice_id IN ? GROUP BY invoice_id`, facility, ids).Scan(&movements).Error; err != nil {
		return nil, err
	}
	totals := make(map[string]billingMovements, len(movements))
	for _, v := range movements {
		totals[v.InvoiceID] = v.Totals
	}
	type agg struct{ owes, patientShare, payerShare bool }
	per := map[string]*agg{}
	for _, inv := range invoices {
		bal, err := balanceFromMovements(inv, totals[inv.ID])
		if err != nil {
			return nil, err
		}
		a := per[inv.EncounterID]
		if a == nil {
			a = &agg{}
			per[inv.EncounterID] = a
		}
		a.owes = a.owes || bal.PatientDue.Sign() > 0
		a.patientShare = a.patientShare || inv.PatientAmount.Sign() > 0
		a.payerShare = a.payerShare || inv.PayerAmount.Sign() > 0
	}
	for id, a := range per {
		switch {
		case a.owes:
			flags[id] = "awaiting_payment"
		case !a.patientShare && a.payerShare:
			flags[id] = "payer"
		default:
			flags[id] = "paid"
		}
	}
	return flags, nil
}
