package diagnostics

import (
	"context"
	"net/http"
	"strings"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/httpserver"
	"aluraya/backend/internal/platform/printing"
	"gorm.io/gorm"
)

// printResultHTTP records one print of a released lab or radiology result (B4).
// The web renders the report from the case detail the caller can already read.
func (s *Service) printResultHTTP() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		receipt, e := s.recordResultPrint(r.Context(), p, r.PathValue("id"), httpserver.RequestID(r.Context()))
		if e != nil {
			failure(w, e)
			return
		}
		respond(w, http.StatusCreated, receipt)
	}
}

func (s *Service) recordResultPrint(ctx context.Context, p identityapi.Principal, id, requestID string) (printing.Receipt, error) {
	id = strings.ToLower(id)
	if !uuidRE.MatchString(id) {
		return printing.Receipt{}, invalid("ID hasil wajib UUID.")
	}
	var receipt printing.Receipt
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := s.lock(ctx, tx, p); e != nil {
			return e
		}
		var res Result
		if e := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&res).Error; e != nil {
			return e
		}
		// Drafts and validated-but-unreleased results are not yet clinical reports.
		if res.Status != "released" {
			return conflict("Hanya hasil yang sudah dirilis yang dapat dicetak.")
		}
		var newer int64
		if e := tx.Model(&Result{}).Where("facility_id=? AND case_id=? AND status='released' AND revision>?", p.FacilityID, res.CaseID, res.Revision).Count(&newer).Error; e != nil {
			return e
		}
		if newer > 0 {
			return conflict("Hasil ini sudah diamandemen. Cetak versi rilis terbaru.")
		}
		c, _, e := s.authorizeCase(ctx, tx, p.FacilityID, res.CaseID, nil)
		if e != nil {
			return e
		}
		if !canKind(p, "read", c.Kind) {
			return forbidden("Akun ini tidak berwenang membuka kasus penunjang tersebut.")
		}
		kind := "lab_result"
		if c.Kind == "radiology" {
			kind = "radiology_result"
		}
		receipt, e = printing.Record(ctx, tx, p.FacilityID, p.ID, kind, res.ID, requestID, 1, s.now())
		return e
	})
	return receipt, e
}
