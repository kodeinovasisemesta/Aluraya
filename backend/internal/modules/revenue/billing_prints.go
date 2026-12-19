package revenue

import (
	"context"
	"net/http"
	"strings"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/httpserver"
	"aluraya/backend/internal/platform/printing"
	"gorm.io/gorm"
)

// printHTTP records one print of an issued invoice or a payment receipt (B3).
// The web renders the document from detail reads the caller already has with
// billing.read; this endpoint only numbers and audits the print.
func (s *BillingService) printHTTP(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := bPrincipal(w, r)
		if !ok {
			return
		}
		receipt, e := s.recordPrint(r.Context(), p, kind, r.PathValue("id"), httpserver.RequestID(r.Context()))
		if e != nil {
			bFailure(w, e)
			return
		}
		revRespond(w, http.StatusCreated, receipt)
	}
}

func (s *BillingService) recordPrint(ctx context.Context, p identityapi.Principal, kind, id, requestID string) (printing.Receipt, error) {
	id = strings.ToLower(id)
	if !revUUID.MatchString(id) {
		return printing.Receipt{}, bInvalid("ID dokumen wajib UUID.")
	}
	var receipt printing.Receipt
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		switch kind {
		case "invoice":
			var invoice BillingInvoice
			if e := tx.Select("id", "status").Where("facility_id=? AND id=?", p.FacilityID, id).Take(&invoice).Error; e != nil {
				return e
			}
			// Drafts may still change and voided invoices are no longer owed.
			if invoice.Status != "issued" {
				return bConflict("Hanya invoice terbit yang dapat dicetak.")
			}
		case "receipt":
			var found int64
			if e := tx.Model(&BillingReceipt{}).Where("facility_id=? AND id=?", p.FacilityID, id).Count(&found).Error; e != nil {
				return e
			}
			if found == 0 {
				return gorm.ErrRecordNotFound
			}
		default:
			return printing.ErrKind
		}
		var e error
		receipt, e = printing.Record(ctx, tx, p.FacilityID, p.ID, kind, id, requestID, 1, s.now())
		return e
	})
	return receipt, e
}
