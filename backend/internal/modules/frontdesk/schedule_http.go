package frontdesk

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/httpserver"
	"net/http"
	"strings"
	"time"
)

func (s *Service) RegisterRoutes(mux *http.ServeMux, access identityapi.Access) {
	add := func(method, path, permission string, h http.HandlerFunc) {
		mux.Handle(method+" /api/v1/frontdesk/"+path, access.Require(permission)(h))
	}
	add("GET", "schedule-equipment", "frontdesk.schedule.write", s.scheduleEquipmentHTTP)
	add("GET", "schedules", "frontdesk.read", s.schedulesHTTP)
	add("POST", "schedules", "frontdesk.schedule.write", s.createScheduleHTTP)
	add("GET", "schedules/{id}", "frontdesk.read", s.getScheduleHTTP)
	add("PATCH", "schedules/{id}", "frontdesk.schedule.write", s.updateScheduleHTTP)
	for _, action := range []string{"publish", "suspend", "cancel"} {
		add("POST", "schedules/{id}/"+action, "frontdesk.schedule.write", s.scheduleActionHTTP(action))
	}
	add("GET", "schedules/{id}/affected-bookings", "frontdesk.read", s.affectedBookingsHTTP)
	add("GET", "leaves", "frontdesk.read", s.leavesHTTP)
	add("POST", "leaves", "frontdesk.schedule.write", s.createLeaveHTTP)
	add("POST", "leaves/{id}/revoke", "frontdesk.schedule.write", s.revokeLeaveHTTP)
	s.RegisterWorkflowRoutes(mux, access)
}
func (s *Service) schedulesHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, e := fdPagination(r)
	if e != nil {
		fdFailure(w, e)
		return
	}
	q := s.db.WithContext(r.Context()).Table("frontdesk.schedule_info").Where("facility_id=?", p.FacilityID)
	if v := strings.TrimSpace(r.URL.Query().Get("q")); v != "" {
		if len(v) > 100 {
			fdFailure(w, fdInvalid("Pencarian terlalu panjang."))
			return
		}
		q = q.Where("(code ILIKE ? OR name ILIKE ?)", "%"+v+"%", "%"+v+"%")
	}
	if r.URL.Query().Get("equipment") == "blocked" {
		q = q.Where("status='published' AND equipment_id IS NOT NULL AND ends_at>now() AND equipment_blocked")
	}
	if v := r.URL.Query().Get("status"); v != "" {
		if v != "draft" && v != "published" && v != "suspended" && v != "cancelled" {
			fdFailure(w, fdInvalid("Status jadwal tidak valid."))
			return
		}
		q = q.Where("status=?", v)
		if v == "published" {
			q = q.Where("NOT equipment_blocked")
		}
	}
	for _, key := range []string{"unit_id", "doctor_staff_id"} {
		if v := r.URL.Query().Get(key); v != "" {
			if !fdUUID.MatchString(v) {
				fdFailure(w, fdInvalid("Filter referensi harus UUID."))
				return
			}
			q = q.Where(key+"=?", v)
		}
	}
	for _, key := range []string{"from", "until"} {
		if v := r.URL.Query().Get(key); v != "" {
			at, e := time.Parse(time.RFC3339, v)
			if e != nil {
				fdFailure(w, fdInvalid("Filter waktu harus RFC3339."))
				return
			}
			if key == "from" {
				q = q.Where("ends_at>?", at)
			} else {
				q = q.Where("starts_at<?", at)
			}
		}
	}
	items := []Schedule{}
	if e = q.Order("starts_at,id").Limit(limit).Offset(offset).Find(&items).Error; e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
func (s *Service) getScheduleHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !fdUUID.MatchString(id) {
		fdFailure(w, fdInvalid("ID harus UUID."))
		return
	}
	var item Schedule
	if e := s.db.WithContext(r.Context()).Table("frontdesk.schedule_info").Where("facility_id=? AND id=?", p.FacilityID, id).Take(&item).Error; e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, map[string]any{"item": item})
}
func (s *Service) createScheduleHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in ScheduleInput
	if !fdDecode(w, r, &in) {
		return
	}
	item, e := s.CreateSchedule(r.Context(), p, in, httpserver.RequestID(r.Context()))
	if e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 201, map[string]any{"item": item})
}
func (s *Service) updateScheduleHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in ScheduleInput
	if !fdDecode(w, r, &in) {
		return
	}
	item, e := s.UpdateSchedule(r.Context(), p, r.PathValue("id"), in, httpserver.RequestID(r.Context()))
	if e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, map[string]any{"item": item})
}
func (s *Service) scheduleActionHTTP(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := fdPrincipal(w, r)
		if !ok {
			return
		}
		var in ScheduleAction
		if !fdDecode(w, r, &in) {
			return
		}
		item, e := s.TransitionSchedule(r.Context(), p, r.PathValue("id"), action, in, httpserver.RequestID(r.Context()))
		if e != nil {
			fdFailure(w, e)
			return
		}
		fdRespond(w, 200, map[string]any{"item": item})
	}
}
func (s *Service) leavesHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, e := fdPagination(r)
	if e != nil {
		fdFailure(w, e)
		return
	}
	q := s.db.WithContext(r.Context()).Model(&Leave{}).Where("facility_id=?", p.FacilityID)
	if v := r.URL.Query().Get("doctor_staff_id"); v != "" {
		if !fdUUID.MatchString(v) {
			fdFailure(w, fdInvalid("Dokter harus UUID."))
			return
		}
		q = q.Where("doctor_staff_id=?", v)
	}
	if v := r.URL.Query().Get("status"); v != "" {
		if v != "active" && v != "revoked" {
			fdFailure(w, fdInvalid("Status cuti tidak valid."))
			return
		}
		q = q.Where("status=?", v)
	}
	items := []Leave{}
	if e = q.Order("starts_at DESC,id").Limit(limit).Offset(offset).Find(&items).Error; e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
func (s *Service) createLeaveHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in LeaveInput
	if !fdDecode(w, r, &in) {
		return
	}
	item, e := s.CreateLeave(r.Context(), p, in, httpserver.RequestID(r.Context()))
	if e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 201, map[string]any{"item": item})
}
func (s *Service) revokeLeaveHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in ScheduleAction
	if !fdDecode(w, r, &in) {
		return
	}
	item, e := s.RevokeLeave(r.Context(), p, r.PathValue("id"), in, httpserver.RequestID(r.Context()))
	if e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, map[string]any{"item": item})
}
