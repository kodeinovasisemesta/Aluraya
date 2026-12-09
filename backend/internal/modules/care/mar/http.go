package mar

import (
	careapi "aluraya/backend/internal/modules/care/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"io"
	"mime"
	"net/http"
	"strconv"
)

func (e fault) HTTPStatus() int { return e.status }
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter, e error) {
	status := 503
	message := "Sumber eMAR belum tersedia; tidak ada kejadian yang dinyatakan berhasil."
	var f interface{ HTTPStatus() int }
	if errors.As(e, &f) {
		status = f.HTTPStatus()
		message = e.Error()
	}
	if errors.Is(e, gorm.ErrRecordNotFound) {
		status = 404
		message = "Sumber tidak ditemukan pada fasilitas ini."
	}
	var st interface{ SQLState() string }
	if errors.As(e, &st) && (st.SQLState() == "23505" || st.SQLState() == "23514" || st.SQLState() == "23503") {
		status = 409
		message = "Sumber sudah tercatat atau bertentangan dengan lifecycle/versi saat ini."
	}
	respond(w, status, map[string]any{"error": map[string]any{"code": "CARE_MAR_SOURCE", "message": message}})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		failure(w, fault{415, "Gunakan application/json."})
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 96<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || !errors.Is(d.Decode(new(any)), io.EOF) {
		failure(w, invalid("Isi JSON tidak sah atau mempunyai field yang tidak didukung."))
		return false
	}
	return true
}
func principal(w http.ResponseWriter, r *http.Request) (identityapi.Principal, bool) {
	p, ok := identityapi.PrincipalFromContext(r.Context())
	if !ok {
		failure(w, fault{401, "Silakan masuk."})
	}
	return p, ok
}
func (s *Service) answer(w http.ResponseWriter, v json.RawMessage, replay bool, e error) {
	if e != nil {
		failure(w, e)
		return
	}
	status := 201
	if replay {
		status = 200
	}
	respond(w, status, v)
}
func page(r *http.Request) (int, int, error) {
	limit, offset := 50, 0
	var e error
	if v := r.URL.Query().Get("limit"); v != "" {
		limit, e = strconv.Atoi(v)
		if e != nil {
			return 0, 0, invalid("Limit tidak sah.")
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		offset, e = strconv.Atoi(v)
		if e != nil {
			return 0, 0, invalid("Offset tidak sah.")
		}
	}
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return 0, 0, invalid("Limit1–100 dan offset0–100000 diperlukan.")
	}
	return limit, offset, nil
}
func (s *Service) RegisterRoutes(mux *http.ServeMux, auth identityapi.Access) {
	add := func(method, path, permission string, h http.HandlerFunc) {
		mux.Handle(method+" /api/v1/care/mar"+path, auth.Require(permission)(h))
	}
	add("GET", "/encounters/{id}", "care.read", s.detailHTTP)
	add("GET", "/encounters/{id}/sources", "care.read", s.sourcesHTTP)
	add("GET", "/policies/{id}", "care.read", s.policyHTTP)
	add("GET", "/prescriptions/{id}", "care.read", s.prescriptionHTTP)
	add("GET", "/dispenses/{id}", "care.read", s.dispenseHTTP)
	add("GET", "/stock", "care.read", s.stockHTTP)
	add("GET", "/drug", "care.read", s.drugHTTP)
	add("GET", "/events/{id}/review-source", "care.mar.review", s.reviewSourceHTTP)
	add("POST", "/schedules", "care.mar.write", func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var in ScheduleInput
		if !decode(w, r, &in) {
			return
		}
		v, b, e := s.CreateSchedule(r.Context(), p, in)
		s.answer(w, v, b, e)
	})
	add("POST", "/schedules/{id}/verify", "care.mar.write", func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var in Action
		if !decode(w, r, &in) {
			return
		}
		v, b, e := s.Verify(r.Context(), p, r.PathValue("id"), in)
		s.answer(w, v, b, e)
	})
	add("POST", "/schedules/{id}/events", "care.mar.write", func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var in EventInput
		if !decode(w, r, &in) {
			return
		}
		v, b, e := s.Record(r.Context(), p, r.PathValue("id"), in)
		s.answer(w, v, b, e)
	})
	add("POST", "/schedules/{id}/stop", "care.mar.write", func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var in Action
		if !decode(w, r, &in) {
			return
		}
		v, b, e := s.Stop(r.Context(), p, r.PathValue("id"), in)
		s.answer(w, v, b, e)
	})
	add("POST", "/encounters/{id}/reconcile", "care.mar.write", func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var in Action
		if !decode(w, r, &in) {
			return
		}
		if in.EncounterID != r.PathValue("id") {
			failure(w, invalid("Encounter path dan body harus sama."))
			return
		}
		v, b, e := s.ReconcileOrders(r.Context(), p, in)
		s.answer(w, v, b, e)
	})
	add("POST", "/emergencies", "care.mar.write", func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var in EmergencyInput
		if !decode(w, r, &in) {
			return
		}
		v, b, e := s.Emergency(r.Context(), p, in)
		s.answer(w, v, b, e)
	})
	add("POST", "/events/{id}/reviews", "care.mar.review", func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var in ReviewInput
		if !decode(w, r, &in) {
			return
		}
		v, b, e := s.Review(r.Context(), p, r.PathValue("id"), in)
		s.answer(w, v, b, e)
	})
	add("POST", "/events/{id}/addenda", "care.mar.write", func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var in AddendumInput
		if !decode(w, r, &in) {
			return
		}
		v, b, e := s.Addendum(r.Context(), p, r.PathValue("id"), in)
		s.answer(w, v, b, e)
	})
	add("POST", "/events/{id}/stock", "care.mar.write", func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var in StockInput
		if !decode(w, r, &in) {
			return
		}
		v, b, e := s.ReconcileStock(r.Context(), p, r.PathValue("id"), in)
		s.answer(w, v, b, e)
	})
}
func (s *Service) readContext(r *http.Request, p identityapi.Principal, encounter string, fn func(*gorm.DB, careapi.Context) error) error {
	return s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := s.configured(); e != nil {
			return e
		}
		if !uuid.MatchString(encounter) {
			return invalid("Encounter wajib UUID.")
		}
		if e := careapi.LockFacility(r.Context(), tx, p.FacilityID); e != nil {
			return e
		}
		c, e := s.ports.ResolveContext(r.Context(), tx, p, encounter)
		if e != nil {
			return e
		}
		return fn(tx, c)
	})
}
func (s *Service) detailHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	limit, offset, e := page(r)
	if e != nil {
		failure(w, e)
		return
	}
	var result any
	e = s.readContext(r, p, r.PathValue("id"), func(tx *gorm.DB, c careapi.Context) error {
		schedules := []Schedule{}
		events := []Event{}
		checks := []Verification{}
		reviews := []Review{}
		addenda := []Addendum{}
		stock := []StockReconciliation{}
		more := map[string]bool{}
		if e := tx.Where("facility_id=? AND encounter_id=?", p.FacilityID, c.Encounter.ID).Order("scheduled_at,id").Limit(limit + 1).Offset(offset).Find(&schedules).Error; e != nil {
			return e
		}
		if len(schedules) > limit {
			more["schedules"] = true
			schedules = schedules[:limit]
		}
		if e := tx.Where("facility_id=? AND encounter_id=?", p.FacilityID, c.Encounter.ID).Order("actual_at,id").Limit(limit + 1).Offset(offset).Find(&events).Error; e != nil {
			return e
		}
		if len(events) > limit {
			more["events"] = true
			events = events[:limit]
		}
		scheduleIDs := []string{}
		for _, v := range schedules {
			scheduleIDs = append(scheduleIDs, v.ID)
		}
		eventIDs := []string{}
		for _, v := range events {
			eventIDs = append(eventIDs, v.ID)
		}
		if len(scheduleIDs) > 0 {
			if e := tx.Where("facility_id=? AND schedule_id IN ?", p.FacilityID, scheduleIDs).Order("created_at,id").Find(&checks).Error; e != nil {
				return e
			}
		}
		if len(eventIDs) > 0 {
			for _, target := range []any{&reviews, &addenda, &stock} {
				if e := tx.Where("facility_id=? AND event_id IN ?", p.FacilityID, eventIDs).Order("created_at,id").Find(target).Error; e != nil {
					return e
				}
			}
		}
		states := map[string]string{}
		for _, v := range events {
			if v.Kind != "emergency" {
				continue
			}
			rr := []Review{}
			for _, review := range reviews {
				if review.EventID == v.ID {
					rr = append(rr, review)
				}
			}
			states[v.ID] = reviewState(rr)
		}
		result = map[string]any{"context": c, "schedules": schedules, "events": events, "verifications": checks, "reviews": reviews, "addenda": addenda, "stock_reconciliations": stock, "review_states": states, "limit": limit, "offset": offset, "has_more": more, "external_notification_delivery_verified": false}
		return nil
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, result)
}
func (s *Service) sourcesHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	limit, offset, e := page(r)
	if e != nil {
		failure(w, e)
		return
	}
	var result any
	e = s.readContext(r, p, r.PathValue("id"), func(tx *gorm.DB, c careapi.Context) error {
		if s.ports.ListPrescriptions == nil || s.ports.ListDispenses == nil || s.ports.ListTemplates == nil {
			return conflict("Daftar sumber owner eMAR belum dikonfigurasi.")
		}
		rx, e := s.ports.ListPrescriptions(r.Context(), tx, p.FacilityID, c.Encounter.ID, limit, offset)
		if e != nil {
			return e
		}
		dispenses, e := s.ports.ListDispenses(r.Context(), tx, p.FacilityID, c.Encounter.ID, limit, offset)
		if e != nil {
			return e
		}
		templates, e := s.ports.ListTemplates(r.Context(), tx, p.FacilityID, limit, offset)
		if e != nil {
			return e
		}
		policies := []json.RawMessage{}
		for _, v := range templates {
			var meta struct {
				ID          string `json:"id"`
				ContentHash string `json:"content_hash"`
			}
			if json.Unmarshal(v, &meta) != nil {
				continue
			}
			if _, e = parsePolicy(v, meta.ID, meta.ContentHash); e == nil {
				policies = append(policies, v)
			}
		}
		result = map[string]any{"context": c, "prescriptions": rx, "dispenses": dispenses, "policies": policies, "limit": limit, "offset": offset, "has_more": map[string]bool{"prescriptions": len(rx) == limit, "dispenses": len(dispenses) == limit, "policies": len(templates) == limit}}
		return nil
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, result)
}
func (s *Service) policyHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var result any
	e := s.readContext(r, p, r.URL.Query().Get("encounter_id"), func(tx *gorm.DB, c careapi.Context) error {
		v, e := s.ports.ResolveTemplate(r.Context(), tx, p.FacilityID, r.PathValue("id"))
		if e != nil {
			return e
		}
		var meta struct {
			ID          string `json:"id"`
			ContentHash string `json:"content_hash"`
		}
		if json.Unmarshal(v, &meta) != nil {
			return conflict("Kebijakan tidak dapat dibaca.")
		}
		pol, e := parsePolicy(v, meta.ID, meta.ContentHash)
		if e != nil {
			return e
		}
		result = map[string]any{"context": c, "item": json.RawMessage(v), "policy": pol}
		return nil
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, result)
}
func (s *Service) prescriptionHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var result any
	e := s.readContext(r, p, r.URL.Query().Get("encounter_id"), func(tx *gorm.DB, c careapi.Context) error {
		v, e := s.ports.LookupPrescription(r.Context(), tx, p.FacilityID, r.PathValue("id"))
		if e != nil {
			return e
		}
		if v.EncounterID != c.Encounter.ID || v.CanonicalPatientID != c.Patient.Canonical.ID {
			return forbidden("Sumber resep bukan untuk konteks ini.")
		}
		result = map[string]any{"context": c, "item": v}
		return nil
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, result)
}
func (s *Service) dispenseHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var result any
	e := s.readContext(r, p, r.URL.Query().Get("encounter_id"), func(tx *gorm.DB, c careapi.Context) error {
		v, e := s.ports.LookupDispense(r.Context(), tx, p.FacilityID, r.PathValue("id"))
		if e != nil {
			return e
		}
		if v.EncounterID != c.Encounter.ID {
			return forbidden("Sumber penyerahan bukan untuk konteks ini.")
		}
		result = map[string]any{"context": c, "item": v}
		return nil
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, result)
}
func (s *Service) stockHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var result any
	e := s.readContext(r, p, r.URL.Query().Get("encounter_id"), func(tx *gorm.DB, c careapi.Context) error {
		if s.ports.LookupStock == nil {
			return conflict("Kontrak stok belum dikonfigurasi.")
		}
		v, e := s.ports.LookupStock(r.Context(), tx, p.FacilityID, r.URL.Query().Get("batch_id"), r.URL.Query().Get("location_id"))
		if e != nil {
			return e
		}
		result = map[string]any{"context": c, "item": v}
		return nil
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, result)
}
func (s *Service) drugHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var result any
	e := s.readContext(r, p, r.URL.Query().Get("encounter_id"), func(tx *gorm.DB, c careapi.Context) error {
		if s.ports.ResolveDrug == nil {
			return conflict("Owner formularium belum dikonfigurasi.")
		}
		v, e := s.ports.ResolveDrug(r.Context(), tx, p.FacilityID, r.URL.Query().Get("code"), s.now())
		if e != nil {
			return e
		}
		result = map[string]any{"context": c, "item": v}
		return nil
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, result)
}
func (s *Service) reviewSourceHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var result any
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if s.ports.ResolveReviewContext == nil {
			return conflict("Kontrak review apoteker belum dikonfigurasi.")
		}
		if e := careapi.LockFacility(r.Context(), tx, p.FacilityID); e != nil {
			return e
		}
		v, e := s.event(tx, p.FacilityID, r.PathValue("id"))
		if e != nil {
			return e
		}
		if v.Kind != "emergency" {
			return forbidden("Akses terbatas ini hanya untuk review kejadian darurat.")
		}
		c, e := s.ports.ResolveReviewContext(r.Context(), tx, p, v.EncounterID, r.URL.Query().Get("pharmacist_staff_id"), r.URL.Query().Get("action_code"))
		if e != nil {
			return e
		}
		reviews := []Review{}
		if e = tx.Where("facility_id=? AND event_id=?", p.FacilityID, v.ID).Order("created_at,id").Find(&reviews).Error; e != nil {
			return e
		}
		result = map[string]any{"context": c, "item": v, "reviews": reviews, "review_status": reviewState(reviews), "access_scope": "emergency_review_source_only"}
		return nil
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, result)
}
