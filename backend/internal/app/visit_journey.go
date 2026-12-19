package app

import (
	"context"

	"aluraya/backend/internal/modules/care"
	"aluraya/backend/internal/modules/diagnostics"
	"aluraya/backend/internal/modules/emr"
	"aluraya/backend/internal/modules/finance"
	"aluraya/backend/internal/modules/frontdesk"
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/modules/pharmacy"
	"aluraya/backend/internal/modules/revenue"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"gorm.io/gorm"
)

// The encounter and doctor relationship have already been checked by the
// summary endpoint in this transaction. No patient-wide or last-invoice lookup.
// Nurse-recorded procedures and consumables are shown to the nurse Care admitted
// for this encounter and to billing readers; their charges join the billing count.
func visitJourney(records *emr.Service, billing *revenue.BillingService, ledger *finance.Service) frontdesk.VisitJourneyReader {
	return func(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, doctor, careAccess bool) (*frontdeskapi.VisitJourney, error) {
		orders, err := records.VisitOrderProgress(ctx, tx, p, id, doctor, diagnostics.VisitOrderKinds(p))
		if err != nil {
			return nil, err
		}
		journey := &frontdeskapi.VisitJourney{Orders: orders}
		billed := p.HasPermission("billing.read")
		var careRefs []revenueapi.VisitChargeRef
		if careAccess || billed {
			if journey.Care, careRefs, err = care.VisitCareItems(ctx, tx, p.FacilityID, id); err != nil {
				return nil, err
			}
		}
		if !billed {
			if len(orders) == 0 && journey.Care == nil {
				return nil, nil
			}
			return journey, nil
		}
		refs, pending, err := records.VisitProcedureCharges(ctx, tx, p.FacilityID, id)
		if err != nil {
			return nil, err
		}
		exams, err := diagnostics.VisitChargeRefs(ctx, tx, p.FacilityID, id)
		if err != nil {
			return nil, err
		}
		medicines, err := pharmacy.VisitChargeRefs(ctx, tx, p.FacilityID, id)
		if err != nil {
			return nil, err
		}
		refs = append(refs, exams...)
		refs = append(refs, medicines...)
		refs = append(refs, careRefs...)
		bill, intentIDs, err := billing.VisitBilling(ctx, tx, p.FacilityID, id, refs)
		if err != nil {
			return nil, err
		}
		bill.PendingProceduresCount = pending
		if journey.Care != nil {
			bill.PendingCareCount = journey.Care.Unpriced
		}
		journey.Billing = bill
		if p.HasPermission("finance.read") {
			ids := make([]string, 0, len(bill.Invoices))
			for _, inv := range bill.Invoices {
				ids = append(ids, inv.ID)
			}
			journey.Finance, err = ledger.VisitFinance(ctx, tx, p.FacilityID, intentIDs, ids)
			if err != nil {
				return nil, err
			}
		}
		return journey, nil
	}
}
