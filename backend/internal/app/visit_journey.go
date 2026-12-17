package app

import (
	"context"

	"aluraya/backend/internal/modules/diagnostics"
	"aluraya/backend/internal/modules/emr"
	"aluraya/backend/internal/modules/finance"
	"aluraya/backend/internal/modules/frontdesk"
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/modules/pharmacy"
	"aluraya/backend/internal/modules/revenue"
	"gorm.io/gorm"
)

// The encounter and doctor relationship have already been checked by the
// summary endpoint in this transaction. No patient-wide or last-invoice lookup.
func visitJourney(records *emr.Service, billing *revenue.BillingService, ledger *finance.Service) frontdesk.VisitJourneyReader {
	return func(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, doctor bool) (*frontdeskapi.VisitJourney, error) {
		orders, err := records.VisitOrderProgress(ctx, tx, p, id, doctor, diagnostics.VisitOrderKinds(p))
		if err != nil {
			return nil, err
		}
		journey := &frontdeskapi.VisitJourney{Orders: orders}
		if !p.HasPermission("billing.read") {
			if len(orders) == 0 {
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
		bill, intentIDs, err := billing.VisitBilling(ctx, tx, p.FacilityID, id, refs)
		if err != nil {
			return nil, err
		}
		bill.PendingProceduresCount = pending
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
