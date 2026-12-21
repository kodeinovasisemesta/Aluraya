package emr

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/httpserver"
	"context"
	"gorm.io/gorm"
	"net/http"
	"strings"
)

func (s *Service) RegisterOrderRoutes(mux *http.ServeMux, access identityapi.Access) {
	add := func(method, path, permission string, h http.HandlerFunc) {
		mux.Handle(method+" /api/v1/emr/"+path, access.Require(permission)(h))
	}
	add("GET", "encounters/{id}/orders", "emr.read", s.listOrdersHTTP)
	add("POST", "encounters/{id}/orders", "emr.order", s.saveOrderHTTP(false))
	add("GET", "orders/{id}", "emr.read", s.getOrderHTTP)
	add("PATCH", "orders/{id}", "emr.order", s.saveOrderHTTP(true))
	add("POST", "orders/{id}/stop", "emr.order", s.stopPrescriptionHTTP)
	for _, action := range []string{"submit", "cancel", "corrections"} {
		add("POST", "orders/{id}/"+action, "emr.order", s.orderTransitionHTTP(action))
	}
	add("GET", "encounters/{id}/tasks", "emr.read", s.listTasksHTTP)
	add("GET", "encounters/{id}/critical-results", "emr.read", s.listCriticalHTTP)
	for _, action := range []string{"acknowledge", "escalate"} {
		add("POST", "critical-results/{id}/"+action, "emr.critical.ack", s.criticalTransitionHTTP(action))
	}
}
func (s *Service) readOrder(ctx context.Context, p identityapi.Principal, id string) (Order, error) {
	var item Order
	if !emrUUID.MatchString(id) {
		return item, emrInvalid("ID order tidak valid.")
	}
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&item).Error; e != nil {
			return e
		}
		_, e := s.authorize(ctx, tx, p, item.EncounterID, nil, "")
		return e
	})
	return item, e
}
func (s *Service) saveOrderHTTP(patch bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := emrPrincipal(w, r)
		if !ok {
			return
		}
		var in OrderInput
		if !emrDecode(w, r, &in) {
			return
		}
		id := ""
		operation := "order.create"
		status := 201
		if patch {
			id = strings.ToLower(r.PathValue("id"))
			if _, e := s.readOrder(r.Context(), p, id); e != nil {
				emrFailure(w, e)
				return
			}
			if in.Version < 1 {
				emrFailure(w, emrInvalid("Versi draft wajib diisi."))
				return
			}
			operation = "order." + id + ".update"
			status = 200
		} else {
			if in.Version != 0 {
				emrFailure(w, emrInvalid("Order baru tidak memakai versi lama."))
				return
			}
			if !strings.EqualFold(r.PathValue("id"), in.EncounterID) {
				emrFailure(w, emrConflict("Kunjungan pada route berbeda dari konteks pasien."))
				return
			}
		}
		s.mutationHTTP(w, r, p, operation, in.IdempotencyKey, in, status, func(tx *gorm.DB) (any, error) {
			return s.saveOrder(r.Context(), tx, p, id, in, httpserver.RequestID(r.Context()))
		})
	}
}
func (s *Service) orderTransitionHTTP(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := emrPrincipal(w, r)
		if !ok {
			return
		}
		var in OrderMutation
		if !emrDecode(w, r, &in) {
			return
		}
		id := strings.ToLower(r.PathValue("id"))
		item, e := s.readOrder(r.Context(), p, id)
		if e != nil {
			emrFailure(w, e)
			return
		}
		if item.EncounterID != in.EncounterID {
			emrFailure(w, emrConflict("Order dan konteks kunjungan berbeda."))
			return
		}
		status := 200
		if action == "corrections" {
			status = 201
		}
		s.mutationHTTP(w, r, p, "order."+id+"."+action, in.IdempotencyKey, in, status, func(tx *gorm.DB) (any, error) {
			return s.transitionOrder(r.Context(), tx, p, id, action, in, httpserver.RequestID(r.Context()))
		})
	}
}
func (s *Service) getOrderHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	item, e := s.readOrder(r.Context(), p, r.PathValue("id"))
	if e != nil {
		emrFailure(w, e)
		return
	}
	history := []OrderHistory{}
	corrections := []OrderCorrection{}
	var task *Task
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if _, e := s.authorize(r.Context(), tx, p, item.EncounterID, nil, ""); e != nil {
			return e
		}
		if e := tx.Where("facility_id=? AND order_id=?", p.FacilityID, item.ID).Order("version").Find(&history).Error; e != nil {
			return e
		}
		if e := tx.Where("facility_id=? AND order_id=?", p.FacilityID, item.ID).Order("created_at,id").Find(&corrections).Error; e != nil {
			return e
		}
		var rows []Task
		if e := tx.Where("facility_id=? AND order_id=?", p.FacilityID, item.ID).Find(&rows).Error; e != nil {
			return e
		}
		if len(rows) > 0 {
			task = &rows[0]
		}
		return nil
	})
	if e != nil {
		emrFailure(w, e)
		return
	}
	emrRespond(w, 200, map[string]any{"item": item, "history": history, "task": task, "corrections": corrections})
}
func (s *Service) listOrdersHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, e := emrPage(r)
	if e != nil {
		emrFailure(w, e)
		return
	}
	items := []Order{}
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		enc := r.PathValue("id")
		if _, e := s.authorize(teamRead(r.Context()), tx, p, enc, nil, ""); e != nil {
			return e
		}
		q := tx.Where("facility_id=? AND encounter_id=?", p.FacilityID, enc)
		if kind := r.URL.Query().Get("kind"); kind != "" {
			if !orderKind(kind) {
				return emrInvalid("Jenis order tidak valid.")
			}
			q = q.Where("kind=?", kind)
		}
		if status := r.URL.Query().Get("status"); status != "" {
			if status != "draft" && status != "submitted" && status != "cancelled" {
				return emrInvalid("Status order tidak valid.")
			}
			q = q.Where("status=?", status)
		}
		return q.Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&items).Error
	})
	if e != nil {
		emrFailure(w, e)
		return
	}
	emrRespond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
func (s *Service) listTasksHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, e := emrPage(r)
	if e != nil {
		emrFailure(w, e)
		return
	}
	items := []Task{}
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		enc := r.PathValue("id")
		if _, e := s.authorize(teamRead(r.Context()), tx, p, enc, nil, ""); e != nil {
			return e
		}
		return tx.Where("facility_id=? AND encounter_id=?", p.FacilityID, enc).Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&items).Error
	})
	if e != nil {
		emrFailure(w, e)
		return
	}
	emrRespond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
func (s *Service) listCriticalHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, e := emrPage(r)
	if e != nil {
		emrFailure(w, e)
		return
	}
	items := []CriticalResult{}
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		enc := r.PathValue("id")
		if _, e := s.authorize(teamRead(r.Context()), tx, p, enc, nil, ""); e != nil {
			return e
		}
		return tx.Where("facility_id=? AND encounter_id=?", p.FacilityID, enc).Order("received_at DESC,id").Limit(limit).Offset(offset).Find(&items).Error
	})
	if e != nil {
		emrFailure(w, e)
		return
	}
	emrRespond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
func (s *Service) criticalTransitionHTTP(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := emrPrincipal(w, r)
		if !ok {
			return
		}
		var in OrderMutation
		if !emrDecode(w, r, &in) {
			return
		}
		id := strings.ToLower(r.PathValue("id"))
		if !emrUUID.MatchString(id) {
			emrFailure(w, emrInvalid("ID hasil kritis tidak valid."))
			return
		}
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			var item CriticalResult
			if e := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&item).Error; e != nil {
				return e
			}
			if item.EncounterID != in.EncounterID {
				return emrConflict("Konteks hasil kritis berbeda.")
			}
			_, e := s.authorize(r.Context(), tx, p, item.EncounterID, nil, "")
			return e
		})
		if e != nil {
			emrFailure(w, e)
			return
		}
		s.mutationHTTP(w, r, p, "critical."+id+"."+action, in.IdempotencyKey, in, 200, func(tx *gorm.DB) (any, error) {
			return s.transitionCritical(r.Context(), tx, p, id, action, in, httpserver.RequestID(r.Context()))
		})
	}
}
