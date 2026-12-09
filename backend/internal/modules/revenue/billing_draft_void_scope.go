package revenue

import (
	"context"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

// draftVoidReviewScope holds the adjustment and invoice locks and verifies the
// narrow authorization boundary. A void status is permitted here only to allow
// an exact replay of a previously completed request; the mutation requires a
// draft again after the operation's replay lookup.
func (s *BillingService) draftVoidReviewScope(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, patient BillingContext) (BillingInvoice, error) {
	adjustment, err := s.adjustment(ctx, tx, p.FacilityID, id)
	if err != nil {
		return BillingInvoice{}, err
	}
	if adjustment.Kind != "void" || adjustment.PharmacyReturnID != nil {
		return BillingInvoice{}, bForbidden("Keputusan terbatas pada pembatalan draft invoice.")
	}
	invoice, _, err := s.invoicePatient(ctx, tx, p, adjustment.InvoiceID, patient)
	if err != nil {
		return BillingInvoice{}, err
	}
	if invoice.IssuedAt != nil || (invoice.Status != "draft" && invoice.Status != "void") {
		return BillingInvoice{}, bForbidden("Keputusan terbatas pada invoice yang belum pernah diterbitkan.")
	}
	if adjustment.CreatedBy == p.ID || invoice.CreatedBy == p.ID {
		return BillingInvoice{}, bForbidden("Reviewer harus berbeda dari pembuat invoice dan pengaju pembatalan.")
	}
	var totalLines, nonChargeLines int64
	if err = tx.Model(&BillingInvoiceLine{}).Where("facility_id=? AND invoice_id=?", p.FacilityID, invoice.ID).Count(&totalLines).Error; err != nil {
		return BillingInvoice{}, err
	}
	if err = tx.Model(&BillingInvoiceLine{}).Where("facility_id=? AND invoice_id=? AND (kind<>'charge' OR charge_id IS NULL OR package_group_id IS NOT NULL)", p.FacilityID, invoice.ID).Count(&nonChargeLines).Error; err != nil {
		return BillingInvoice{}, err
	}
	if totalLines == 0 || nonChargeLines != 0 {
		return BillingInvoice{}, bForbidden("Keputusan terbatas pada invoice charge langsung.")
	}
	return invoice, nil
}
