package revenue

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/httpserver"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"
)

type returnInvoiceCandidate struct {
	ID     string `json:"id"`
	Number string `json:"number"`
	Status string `json:"status"`
}

// returnCandidates reads owner source and only surfaces bindings belonging to
// the same facility, canonical patient and encounter. It is not a valuation.
func (s *BillingService) returnCandidates(ctx context.Context, tx *gorm.DB, facility, id string) ([]returnInvoiceCandidate, string, error) {
	if s.ports.LookupReturn == nil || s.ports.MPIResolver == nil {
		return nil, "", bUnavailable("Pencarian sumber retur belum tersedia.")
	}
	raw, err := s.ports.LookupReturn(ctx, tx, facility, id)
	if err != nil {
		return nil, "", err
	}
	var source struct {
		billingReturn
		EncounterID string `json:"encounter_id"`
	}
	if json.Unmarshal(raw, &source) != nil || source.ID != id || !revUUID.MatchString(source.ChargeID) || !revUUID.MatchString(source.OriginalPatientID) || !revUUID.MatchString(source.EncounterID) {
		return nil, "", bConflict("Bukti sumber retur belum lengkap.")
	}
	resolved, err := s.ports.MPIResolver.ResolveReference(ctx, tx, facility, source.OriginalPatientID)
	if err != nil {
		return nil, "", err
	}
	var bindings []BillingBinding
	if err = tx.Where("facility_id=? AND charge_id=? AND active AND invoice_id IS NOT NULL", facility, source.ChargeID).Order("created_at,id").Find(&bindings).Error; err != nil {
		return nil, "", err
	}
	items := []returnInvoiceCandidate{}
	for _, binding := range bindings {
		var invoice BillingInvoice
		if err = tx.Where("facility_id=? AND id=?", facility, *binding.InvoiceID).Take(&invoice).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			continue
		} else if err != nil {
			return nil, "", err
		}
		patient, e := s.ports.MPIResolver.ResolveReference(ctx, tx, facility, invoice.OriginalPatientID)
		if e != nil {
			return nil, "", e
		}
		if patient.CanonicalPatientID == resolved.CanonicalPatientID && invoice.EncounterID == source.EncounterID {
			items = append(items, returnInvoiceCandidate{invoice.ID, invoice.Number, invoice.Status})
		}
	}
	return items, resolved.MRN, nil
}

// returnInvoiceCandidates is a private navigation aid, not a valuation or approval.
func (s *BillingService) returnInvoiceCandidates(w http.ResponseWriter, r *http.Request) {
	p, ok := bPrincipal(w, r)
	if !ok {
		return
	}
	id := strings.ToLower(r.PathValue("id"))
	if !revUUID.MatchString(id) {
		bFailure(w, gorm.ErrRecordNotFound)
		return
	}
	var items []returnInvoiceCandidate
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		ctx := r.Context()
		if e := s.lock(ctx, tx, p); e != nil {
			return e
		}
		var e error
		items, _, e = s.returnCandidates(ctx, tx, p.FacilityID, id)
		if e != nil {
			return e
		}
		return s.event(ctx, tx, p, "return_invoice_candidates_read", "pharmacy_return", id, 0, nil, httpserver.RequestID(ctx))
	})
	if err != nil {
		bFailure(w, err)
		return
	}
	revRespond(w, http.StatusOK, map[string]any{"return_id": id, "items": items})
}

type financialReturnItem struct {
	ReturnID    string                   `json:"return_id"`
	ReturnedAt  time.Time                `json:"returned_at"`
	PatientMRN  string                   `json:"patient_mrn"`
	ReviewState string                   `json:"review_state"`
	Invoices    []returnInvoiceCandidate `json:"invoices"`
}

// listFinancialReturns reads a single snapshot; result is not authorization to
// create credit. The Pharmacy owner decides which returns are undecided.
func (s *BillingService) listFinancialReturns(w http.ResponseWriter, r *http.Request) {
	p, ok := bPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, err := chargePage(r)
	if err != nil {
		bFailure(w, err)
		return
	}
	items := []financialReturnItem{}
	hasMore := false
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		ctx := r.Context()
		if err := identityapi.ValidateUser(ctx, tx, p.FacilityID, p.ID); err != nil {
			return bForbidden("Akun petugas tidak aktif pada fasilitas ini.")
		}
		if s.ports.ListPendingFinancialReturns == nil {
			return bUnavailable("Antrean retur belum tersedia.")
		}
		refs, err := s.ports.ListPendingFinancialReturns(ctx, tx, p.FacilityID, limit+1, offset)
		if err != nil {
			return err
		}
		if len(refs) > limit {
			hasMore = true
			refs = refs[:limit]
		}
		ids := make([]string, 0, len(refs))
		for _, ref := range refs {
			if !revUUID.MatchString(ref.ID) {
				return bConflict("Referensi retur belum lengkap.")
			}
			ids = append(ids, ref.ID)
		}
		pending := map[string]bool{}
		if len(ids) > 0 {
			var rows []struct{ PharmacyReturnID *string }
			if err = tx.Model(&BillingAdjustment{}).Select("pharmacy_return_id").Where("facility_id=? AND status='pending' AND pharmacy_return_id IN ?", p.FacilityID, ids).Find(&rows).Error; err != nil {
				return err
			}
			for _, row := range rows {
				if row.PharmacyReturnID != nil {
					pending[*row.PharmacyReturnID] = true
				}
			}
		}
		for _, ref := range refs {
			invoices, mrn, e := s.returnCandidates(ctx, tx, p.FacilityID, ref.ID)
			if e != nil {
				return e
			}
			state := "unreviewed"
			if pending[ref.ID] {
				state = "credit_pending"
			}
			items = append(items, financialReturnItem{ref.ID, ref.ReturnedAt, mrn, state, invoices})
		}
		return s.event(ctx, tx, p, "pharmacy_returns_read", "pharmacy_return", "", 0, nil, httpserver.RequestID(ctx))
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		bFailure(w, err)
		return
	}
	revRespond(w, http.StatusOK, map[string]any{"items": items, "limit": limit, "offset": offset, "has_more": hasMore})
}
