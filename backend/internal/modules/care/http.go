package care

import (
	careapi "aluraya/backend/internal/modules/care/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
	"io"
	"net/http"
	"strconv"
	"strings"
)

func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter, e error) {
	var p *problem
	var pg *pgconn.PgError
	status := 500
	message := "Care gagal memproses transaksi; tidak ada sukses yang dinyatakan."
	if errors.As(e, &p) {
		status = p.status
		message = p.message
	} else if errors.Is(e, gorm.ErrRecordNotFound) {
		status = 404
		message = "Sumber Care tidak ditemukan pada fasilitas ini."
	} else if boundary := (interface{ HTTPStatus() int })(nil); errors.As(e, &boundary) && (boundary.HTTPStatus() == 403 || boundary.HTTPStatus() == 409 || boundary.HTTPStatus() == 422) {
		// Owner modules such as Revenue explain a refused charge themselves.
		status = boundary.HTTPStatus()
		message = e.Error()
	} else if errors.As(e, &pg) && (pg.Code == "23505" || pg.Code == "23P01" || pg.Code == "23514") {
		status = 409
		message = "Sumber/interval/versi Care bertentangan dengan fakta yang tersimpan."
	}
	respond(w, status, map[string]any{"error": map[string]string{"code": "care_error", "message": message}})
}
func principal(w http.ResponseWriter, r *http.Request) (identityapi.Principal, bool) {
	p, ok := identityapi.PrincipalFromContext(r.Context())
	if !ok {
		respond(w, 401, map[string]any{"error": map[string]string{"message": "Sesi staf diperlukan."}})
	}
	return p, ok
}
func decode(w http.ResponseWriter, r *http.Request, out any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 131072)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(out); e != nil {
		failure(w, invalid("Body JSON tidak sah atau memuat field yang tidak didukung."))
		return false
	}
	var rest any
	if e := d.Decode(&rest); e != io.EOF {
		failure(w, invalid("Body JSON hanya satu objek."))
		return false
	}
	return true
}
func mutation[T any](s *Service, fn func(context.Context, identityapi.Principal, string, T) (json.RawMessage, bool, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		var in T
		if !decode(w, r, &in) {
			return
		}
		result, replay, e := fn(r.Context(), p, strings.ToLower(r.PathValue("id")), in)
		if e != nil {
			failure(w, e)
			return
		}
		status := 201
		if replay {
			status = 200
		}
		respond(w, status, json.RawMessage(result))
	}
}
func (s *Service) RegisterRoutes(mux *http.ServeMux, auth identityapi.Access) {
	add := func(method, path, permission string, h http.HandlerFunc) {
		mux.Handle(method+" /api/v1/care"+path, auth.Require(permission)(h))
	}
	add("GET", "/worklist", "care.read", s.worklistHTTP)
	s.registerFluids(mux, auth)
	add("GET", "/encounters/{id}", "care.read", s.detailHTTP)
	add("GET", "/assignments", "care.assign", s.assignmentsHTTP)
	add("GET", "/references/{kind}", "care.read", s.referencesHTTP)
	add("GET", "/encounters/{id}/critical", "care.read", s.criticalHTTP)
	add("POST", "/assignments", "care.assign", mutation(s, func(ctx context.Context, p identityapi.Principal, _ string, in AssignmentInput) (json.RawMessage, bool, error) {
		return s.CreateAssignment(ctx, p, in)
	}))
	add("POST", "/assignments/{id}/revoke", "care.assign", mutation(s, s.RevokeAssignment))
	add("POST", "/encounters/{id}/notes", "care.write", mutation(s, s.CreateNote))
	add("POST", "/notes/{id}/finalize", "care.write", mutation(s, s.FinalizeNote))
	add("POST", "/notes/{id}/addenda", "care.write", mutation(s, s.Addendum))
	add("POST", "/encounters/{id}/handovers", "care.write", mutation(s, s.SendHandover))
	add("POST", "/handovers/{id}/acknowledge", "care.write", mutation(s, s.AcknowledgeHandover))
	add("POST", "/encounters/{id}/plans", "care.write", mutation(s, s.ApplyPlan))
	add("POST", "/tasks/{id}/record", "care.write", mutation(s, s.RecordTask))
	add("POST", "/plans/{id}/evaluate", "care.write", mutation(s, s.EvaluatePlan))
	add("POST", "/encounters/{id}/critical-records", "care.write", mutation(s, s.RecordCritical))
}
func pagination(r *http.Request) (int, int, error) {
	limit, offset := 50, 0
	var e error
	if v := r.URL.Query().Get("limit"); v != "" {
		limit, e = strconv.Atoi(v)
		if e != nil {
			return 0, 0, invalid("Limit wajib integer.")
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		offset, e = strconv.Atoi(v)
		if e != nil {
			return 0, 0, invalid("Offset wajib integer.")
		}
	}
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return 0, 0, invalid("Limit1–100 dan offset0–100000.")
	}
	return limit, offset, nil
}
func (s *Service) worklistHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	limit, offset, e := pagination(r)
	if e != nil {
		failure(w, e)
		return
	}
	unit := strings.ToLower(r.URL.Query().Get("unit_id"))
	if !validID(unit) {
		failure(w, invalid("Unit worklist wajib UUID."))
		return
	}
	items := []any{}
	hasMore := false
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := careapi.LockFacility(r.Context(), tx, p.FacilityID); e != nil {
			return e
		}
		if e := s.actor(r.Context(), tx, p); e != nil {
			return e
		}
		if s.ports.ListUnitEncounters == nil {
			return conflict("Owner worklist belum dikonfigurasi.")
		}
		candidates, e := s.ports.ListUnitEncounters(r.Context(), tx, p.FacilityID, unit, limit, offset)
		if e != nil {
			return e
		}
		hasMore = len(candidates) == limit
		for _, item := range candidates {
			c, e := s.ResolveContext(r.Context(), tx, p, item.ID)
			if e != nil {
				var denied *problem
				if errors.As(e, &denied) && denied.status == 403 {
					continue
				}
				return e
			}
			var pending int64
			if e = tx.Model(&Task{}).Where("facility_id=? AND encounter_id=? AND status<>'completed'", p.FacilityID, item.ID).Count(&pending).Error; e != nil {
				return e
			}
			items = append(items, map[string]any{"context": c, "pending_tasks": pending})
		}
		return nil
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset, "has_more": hasMore, "scope": "currently_authorized_unit_patients"})
}
func (s *Service) detailHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	var result any
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		c, e := s.ResolveContext(r.Context(), tx, p, r.PathValue("id"))
		if e != nil {
			return e
		}
		id := c.Encounter.ID
		notes := []Note{}
		handovers := []Handover{}
		plans := []Plan{}
		tasks := []Task{}
		addenda := []Addendum{}
		records := []TaskRecord{}
		history := []History{}
		for _, q := range []struct {
			out  any
			sql  string
			args []any
		}{{&notes, "facility_id=? AND encounter_id=?", []any{p.FacilityID, id}}, {&handovers, "facility_id=? AND encounter_id=?", []any{p.FacilityID, id}}, {&plans, "facility_id=? AND encounter_id=?", []any{p.FacilityID, id}}, {&tasks, "facility_id=? AND encounter_id=?", []any{p.FacilityID, id}}} {
			if e = tx.Where(q.sql, q.args...).Order("id").Limit(501).Find(q.out).Error; e != nil {
				return e
			}
		}
		if len(notes) > 500 || len(handovers) > 500 || len(plans) > 500 || len(tasks) > 500 {
			return conflict("Detail Care melebihi500 sumber perjenis; gunakan rekonsiliasi arsip terotorisasi.")
		}
		if c.Profession == "doctor" {
			visible := make([]Note, 0, len(notes))
			for _, note := range notes {
				if note.Assessment == nil || note.Status == "final" {
					visible = append(visible, note)
				}
			}
			notes = visible
		}
		noteIDs := []string{}
		for _, n := range notes {
			noteIDs = append(noteIDs, n.ID)
		}
		if len(noteIDs) > 0 {
			if e = tx.Where("facility_id=? AND note_id IN ?", p.FacilityID, noteIDs).Order("created_at,id").Limit(501).Find(&addenda).Error; e != nil {
				return e
			}
		}
		planIDs := []string{}
		for _, v := range plans {
			planIDs = append(planIDs, v.ID)
		}
		if len(planIDs) > 0 {
			if e = tx.Where("facility_id=? AND plan_id IN ?", p.FacilityID, planIDs).Order("created_at,id").Limit(501).Find(&records).Error; e != nil {
				return e
			}
		}
		if len(addenda) > 500 || len(records) > 500 {
			return conflict("Addendum atau riwayat task melebihi500 sumber; rekonsiliasi arsip diperlukan.")
		}
		objectIDs := []string{}
		for _, v := range notes {
			objectIDs = append(objectIDs, v.ID)
		}
		for _, v := range addenda {
			objectIDs = append(objectIDs, v.ID)
		}
		for _, v := range handovers {
			objectIDs = append(objectIDs, v.ID)
		}
		for _, v := range plans {
			objectIDs = append(objectIDs, v.ID)
		}
		for _, v := range tasks {
			objectIDs = append(objectIDs, v.ID)
		}
		for _, v := range records {
			objectIDs = append(objectIDs, v.ID)
		}
		if len(objectIDs) > 0 {
			if e = tx.Where("facility_id=? AND object_id IN ?", p.FacilityID, objectIDs).Order("created_at,id").Limit(501).Find(&history).Error; e != nil {
				return e
			}
		}
		if len(history) > 500 {
			return conflict("Histori Care melebihi500 sumber; rekonsiliasi arsip diperlukan.")
		}
		result = map[string]any{"context": c, "notes": notes, "addenda": addenda, "handovers": handovers, "plans": plans, "tasks": tasks, "task_records": records, "history": history}
		return nil
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, result)
}
func (s *Service) assignmentsHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	limit, offset, e := pagination(r)
	if e != nil {
		failure(w, e)
		return
	}
	items := []Assignment{}
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := s.coordinator(r.Context(), tx, p); e != nil {
			return e
		}
		q := tx.Where("facility_id=?", p.FacilityID)
		if unit := r.URL.Query().Get("unit_id"); unit != "" {
			if !validID(unit) {
				return invalid("Unit penugasan wajib UUID.")
			}
			q = q.Where("unit_id=?", unit)
		}
		return q.Order("shift_start DESC,id").Limit(limit).Offset(offset).Find(&items).Error
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset, "has_more": len(items) == limit, "scope": "staff_coordination_without_clinical_notes"})
}
func (s *Service) referencesHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	limit, offset, e := pagination(r)
	if e != nil {
		failure(w, e)
		return
	}
	kind := r.PathValue("kind")
	switch kind {
	case "nurse", "unit", "action", "template":
	default:
		failure(w, invalid("Jenis referensi Care tidak didukung."))
		return
	}
	var items []json.RawMessage
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := s.actor(r.Context(), tx, p); e != nil {
			return e
		}
		if s.ports.ListReferences == nil {
			return conflict("Owner referensi Care belum dikonfigurasi.")
		}
		var e error
		items, e = s.ports.ListReferences(r.Context(), tx, p.FacilityID, kind, limit, offset)
		return e
	})
	if e != nil {
		failure(w, e)
		return
	}
	if items == nil {
		items = []json.RawMessage{}
	}
	respond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset, "has_more": len(items) == limit})
}
func (s *Service) criticalHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	limit, offset, e := pagination(r)
	if e != nil {
		failure(w, e)
		return
	}
	var result any
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		c, e := s.ResolveContext(r.Context(), tx, p, r.PathValue("id"))
		if e != nil {
			return e
		}
		if s.ports.ListCritical == nil {
			return conflict("Owner hasil kritis belum dikonfigurasi.")
		}
		items, e := s.ports.ListCritical(r.Context(), tx, p.FacilityID, c.Encounter.ID, limit, offset)
		if e != nil {
			return e
		}
		records := []CriticalRecord{}
		if e = tx.Where("facility_id=? AND encounter_id=?", p.FacilityID, c.Encounter.ID).Order("created_at,id").Limit(501).Find(&records).Error; e != nil {
			return e
		}
		if len(records) > 500 {
			return conflict("Receipt kritis Care melebihi500 sumber.")
		}
		result = map[string]any{"items": items, "records": records, "limit": limit, "offset": offset, "has_more": len(items) == limit, "acknowledgement_scope": "care_receipt_only", "doctor_acknowledgement_unchanged": true}
		return nil
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, result)
}
