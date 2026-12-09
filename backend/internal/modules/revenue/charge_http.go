package revenue

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"aluraya/backend/internal/platform/httpserver"
	"errors"
	"gorm.io/gorm"
	"net/http"
	"strconv"
)

func (s *Service) RegisterChargeRoutes(mux *http.ServeMux, a identityapi.Access) {
	mux.Handle("GET /api/v1/revenue/charges", a.Require("revenue.read")(http.HandlerFunc(s.listCharges)))
	mux.Handle("GET /api/v1/revenue/charges/{id}", a.Require("revenue.read")(http.HandlerFunc(s.getCharge)))
	mux.Handle("POST /api/v1/revenue/charges/test", a.Require("revenue.charge.test")(http.HandlerFunc(s.testCharge)))
	mux.Handle("POST /api/v1/revenue/charges/{id}/reverse", a.Require("revenue.charge.reverse")(http.HandlerFunc(s.reverseChargeHTTP)))
}
func chargeFailure(w http.ResponseWriter, e error) {
	var p interface{ HTTPStatus() int }
	if errors.As(e, &p) {
		revRespond(w, p.HTTPStatus(), map[string]any{"error": map[string]string{"message": e.Error()}})
		return
	}
	revFailure(w, e)
}
func chargePage(r *http.Request) (int, int, error) {
	limit, offset := 50, 0
	for k, out := range map[string]*int{"limit": &limit, "offset": &offset} {
		if v := r.URL.Query().Get(k); v != "" {
			n, e := strconv.Atoi(v)
			if e != nil {
				return 0, 0, chargeInvalid("Pagination tidak valid.")
			}
			*out = n
		}
	}
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return 0, 0, chargeInvalid("Pagination tidak valid.")
	}
	return limit, offset, nil
}
func (s *Service) listCharges(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	limit, offset, e := chargePage(r)
	if e != nil {
		chargeFailure(w, e)
		return
	}
	q := s.db.WithContext(r.Context()).Where("facility_id=?", p.FacilityID)
	if id := r.URL.Query().Get("patient_id"); id != "" {
		if !chargeUUID.MatchString(id) {
			chargeFailure(w, chargeInvalid("ID pasien tidak valid."))
			return
		}
		q = q.Where("(original_patient_id=? OR canonical_patient_id=?)", id, id)
	}
	if kind := r.URL.Query().Get("kind"); kind != "" {
		if kind != "charge" && kind != "reversal" {
			chargeFailure(w, chargeInvalid("Jenis ledger tidak valid."))
			return
		}
		q = q.Where("kind=?", kind)
	}
	rows := []Charge{}
	if e = q.Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		chargeFailure(w, e)
		return
	}
	if e = chargeAudit(r.Context(), s.db, p.ID, p.FacilityID, "revenue.charges.read", "", httpserver.RequestID(r.Context())); e != nil {
		chargeFailure(w, e)
		return
	}
	revRespond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
func (s *Service) getCharge(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	if !chargeUUID.MatchString(id) {
		chargeFailure(w, gorm.ErrRecordNotFound)
		return
	}
	var v Charge
	if e := s.db.WithContext(r.Context()).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&v).Error; e != nil {
		chargeFailure(w, e)
		return
	}
	var reversal Charge
	e := s.db.Where("reversal_of_id=? AND facility_id=?", v.ID, p.FacilityID).Take(&reversal).Error
	if e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
		chargeFailure(w, e)
		return
	}
	if e = chargeAudit(r.Context(), s.db, p.ID, p.FacilityID, "revenue.charge.read", v.ID, httpserver.RequestID(r.Context())); e != nil {
		chargeFailure(w, e)
		return
	}
	var reversed any
	if reversal.ID != "" {
		reversed = reversal
	}
	revRespond(w, 200, map[string]any{"item": v, "reversal": reversed, "active": v.Kind == "charge" && reversal.ID == ""})
}
func (s *Service) testCharge(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	if s.ports.Environment != "development" && s.ports.Environment != "test" {
		chargeFailure(w, &chargeProblem{403, "Capture sintetis hanya untuk development/test."})
		return
	}
	var in revenueapi.CaptureInput
	if !revDecode(w, r, &in) {
		return
	}
	if !in.Synthetic || in.SourceDomain != "development.manual" {
		chargeFailure(w, chargeInvalid("Endpoint ini memerlukan synthetic=true dan source_domain=development.manual."))
		return
	}
	var result revenueapi.ChargeResult
	var v Charge
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var e error
		result, e = s.Capture(r.Context(), tx, p.FacilityID, in, p.ID, httpserver.RequestID(r.Context()))
		if e != nil {
			return e
		}
		return tx.Where("id=? AND facility_id=?", result.ChargeID, p.FacilityID).Take(&v).Error
	})
	if e != nil {
		chargeFailure(w, e)
		return
	}
	status := 201
	if result.Replayed {
		status = 200
	}
	revRespond(w, status, map[string]any{"item": v, "replayed": result.Replayed})
}
func (s *Service) reverseChargeHTTP(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in struct {
		IdempotencyKey string `json:"idempotency_key"`
		Reason         string `json:"reason"`
	}
	if !revDecode(w, r, &in) {
		return
	}
	var v Charge
	var replay bool
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var e error
		v, replay, e = s.reverseCharge(r.Context(), tx, p.FacilityID, r.PathValue("id"), in.IdempotencyKey, in.Reason, p.ID, httpserver.RequestID(r.Context()))
		return e
	})
	if e != nil {
		chargeFailure(w, e)
		return
	}
	status := 201
	if replay {
		status = 200
	}
	revRespond(w, status, map[string]any{"item": v, "replayed": replay})
}
