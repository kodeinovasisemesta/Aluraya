package frontdesk

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

func (s *Service) createBooking(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in BookingInput, request string) (Booking, error) {
	var empty Booking
	in = normalizeBookingInput(in)
	if !wfOptionalID(in.GuarantorID) || !wfOptionalID(in.ContractID) || !wfOptionalID(in.ServiceClassID) {
		return empty, fdInvalid("Referensi penjamin, kontrak dan kelas tidak valid.")
	}
	if err := validateReferral(in.Referral); err != nil {
		return empty, err
	}
	verification, e := s.verificationValue(in.Verification)
	if e != nil {
		return empty, e
	}
	if in.Priority == "" {
		in.Priority = "normal"
	}
	if in.Priority != "normal" && in.Priority != "priority" {
		return empty, fdInvalid("Prioritas administratif tidak valid.")
	}
	if in.Priority == "priority" && wfReason(in.PriorityReason) != nil {
		return empty, fdInvalid("Prioritas manual memerlukan alasan minimal 10 karakter.")
	}
	if len(in.PriorityReason) > 1000 {
		return empty, fdInvalid("Alasan prioritas terlalu panjang.")
	}
	schedule, e := s.lockSchedule(ctx, tx, p.FacilityID, in.ScheduleID)
	if e != nil {
		return empty, e
	}
	if e = s.scheduleAvailable(ctx, tx, schedule); e != nil {
		return empty, e
	}
	if !s.now().Before(schedule.EndsAt) {
		return empty, fdConflict("Jadwal telah berakhir.")
	}
	reserved, e := s.workflowReservedCount(ctx, tx, p.FacilityID, schedule.ID)
	if e != nil {
		return empty, e
	}
	if reserved >= schedule.Quota {
		return empty, fdConflict("Kuota jadwal telah penuh.")
	}
	id := wfID()
	if id == "" {
		return empty, fdInvalid("Identifier booking belum tersedia.")
	}
	snapshot, raw, e := s.patientBinding(ctx, tx, p.FacilityID, in.PatientID, "booking:"+id+":1", in.ExpectedPatientVersion, in.IdentityConfirmed)
	if e != nil {
		return empty, e
	}
	if e = s.ensureNoDuplicate(ctx, tx, p.FacilityID, snapshot.Canonical.ID, schedule, ""); e != nil {
		return empty, e
	}
	if s.ports.ResolveCoverage == nil {
		return empty, fdInvalid("Kontrak referensi penjamin belum tersedia.")
	}
	coverage, e := s.ports.ResolveCoverage(ctx, tx, p.FacilityID, in.GuarantorID, in.ContractID, in.ServiceClassID, schedule.StartsAt)
	if e != nil {
		return empty, e
	}
	if !json.Valid(coverage) {
		return empty, fdInvalid("Snapshot penjamin tidak valid.")
	}
	scheduleSnapshot, e := json.Marshal(schedule)
	if e != nil {
		return empty, e
	}
	now := s.now()
	item := Booking{ID: id, FacilityID: p.FacilityID, ScheduleID: schedule.ID, OriginalPatientID: in.PatientID, CanonicalPatientID: snapshot.Canonical.ID, UnitID: schedule.UnitID, DoctorStaffID: schedule.DoctorStaffID, ServiceDate: wfDate(schedule.StartsAt), PatientSnapshot: raw, ScheduleSnapshot: scheduleSnapshot, CoverageSnapshot: coverage, GuarantorID: in.GuarantorID, ContractID: in.ContractID, ServiceClassID: in.ServiceClassID, Referral: in.Referral, Verification: verification, Priority: in.Priority, PriorityReason: in.PriorityReason, Status: "booked", Version: 1, CreatedBy: p.ID, UpdatedBy: p.ID, CreatedAt: now, UpdatedAt: now}
	if e = tx.Create(&item).Error; e != nil {
		return empty, e
	}
	if e = s.recordBooking(ctx, tx, item, "created", p.ID); e != nil {
		return empty, e
	}
	if e = s.event(ctx, tx, p, "frontdesk.booking.created", "frontdesk_booking", item.ID, request); e != nil {
		return empty, e
	}
	return item, nil
}
func (s *Service) createBookingHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in BookingInput
	if !fdDecode(w, r, &in) {
		return
	}
	in = normalizeBookingInput(in)
	s.wfHTTP(w, r, p, "booking.create", in.IdempotencyKey, in, 201, func(tx *gorm.DB) (any, error) { return s.createBooking(r.Context(), tx, p, in, requestID(r)) })
}
func (s *Service) transitionBooking(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in MutationInput, action, request string) (Booking, error) {
	if len(in.Reason) > 1000 {
		return Booking{}, fdInvalid("Alasan maksimal 1000 karakter.")
	}
	item, e := s.lockBooking(ctx, tx, p.FacilityID, id)
	if e != nil {
		return Booking{}, e
	}
	if e = fdVersion(item.Version, in.Version); e != nil {
		return Booking{}, e
	}
	next := ""
	switch action {
	case "confirm":
		if item.Status != "booked" {
			return Booking{}, fdConflict("Hanya booking baru yang dapat dikonfirmasi.")
		}
		var schedule Schedule
		schedule, e = s.lockSchedule(ctx, tx, p.FacilityID, item.ScheduleID)
		if e != nil {
			return Booking{}, e
		}
		if e = s.scheduleAvailable(ctx, tx, schedule); e != nil {
			return Booking{}, e
		}
		if !s.now().Before(schedule.EndsAt) {
			return Booking{}, fdConflict("Jadwal telah berakhir.")
		}
		next = "confirmed"
	case "cancel":
		if item.Status != "booked" && item.Status != "confirmed" && item.Status != "needs_reschedule" {
			return Booking{}, fdConflict("Booking yang sudah check-in atau terminal tidak dapat dibatalkan di sini.")
		}
		if e = wfReason(in.Reason); e != nil {
			return Booking{}, e
		}
		next = "cancelled"
	case "no-show":
		if item.Status != "booked" && item.Status != "confirmed" {
			return Booking{}, fdConflict("No-show hanya untuk booking aktif yang belum check-in.")
		}
		if e = wfReason(in.Reason); e != nil {
			return Booking{}, e
		}
		var schedule Schedule
		schedule, e = s.lockSchedule(ctx, tx, p.FacilityID, item.ScheduleID)
		if e != nil {
			return Booking{}, e
		}
		if s.now().Before(schedule.EndsAt) {
			return Booking{}, fdConflict("No-show hanya dapat ditetapkan setelah jadwal berakhir.")
		}
		next = "no_show"
	}
	now := s.now()
	if e = tx.Model(&item).Updates(map[string]any{"status": next, "impact_reason": in.Reason, "version": item.Version + 1, "updated_by": p.ID, "updated_at": now}).Error; e != nil {
		return Booking{}, e
	}
	if e = tx.Where("facility_id=? AND id=?", p.FacilityID, item.ID).Take(&item).Error; e != nil {
		return Booking{}, e
	}
	if e = s.recordBooking(ctx, tx, item, action, p.ID); e != nil {
		return Booking{}, e
	}
	if e = s.event(ctx, tx, p, "frontdesk.booking."+action, "frontdesk_booking", item.ID, request); e != nil {
		return Booking{}, e
	}
	return item, nil
}
func (s *Service) bookingTransitionHTTP(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := fdPrincipal(w, r)
		if !ok {
			return
		}
		var in MutationInput
		if !fdDecode(w, r, &in) {
			return
		}
		id := strings.ToLower(r.PathValue("id"))
		s.wfHTTP(w, r, p, "booking."+id+"."+action, in.IdempotencyKey, in, 200, func(tx *gorm.DB) (any, error) {
			return s.transitionBooking(r.Context(), tx, p, id, in, action, requestID(r))
		})
	}
}
func (s *Service) rescheduleBookingHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in RescheduleInput
	if !fdDecode(w, r, &in) {
		return
	}
	in.TargetScheduleID = strings.ToLower(in.TargetScheduleID)
	id := strings.ToLower(r.PathValue("id"))
	s.wfHTTP(w, r, p, "booking."+id+".reschedule", in.IdempotencyKey, in, 200, func(tx *gorm.DB) (any, error) {
		item, e := s.lockBooking(r.Context(), tx, p.FacilityID, id)
		if e != nil {
			return nil, e
		}
		if e = fdVersion(item.Version, in.Version); e != nil {
			return nil, e
		}
		if e = wfReason(in.Reason); e != nil {
			return nil, e
		}
		if item.Status != "booked" && item.Status != "confirmed" && item.Status != "needs_reschedule" {
			return nil, fdConflict("Booking terminal/check-in tidak dapat dijadwalkan ulang.")
		}
		target, e := s.lockSchedule(r.Context(), tx, p.FacilityID, in.TargetScheduleID)
		if e != nil {
			return nil, e
		}
		if e = s.scheduleAvailable(r.Context(), tx, target); e != nil {
			return nil, e
		}
		if !s.now().Before(target.EndsAt) {
			return nil, fdConflict("Jadwal tujuan telah berakhir.")
		}
		if item.ScheduleID == target.ID && item.Status != "needs_reschedule" {
			return nil, fdConflict("Pilih jadwal tujuan yang berbeda.")
		}
		reserved, e := s.workflowReservedCount(r.Context(), tx, p.FacilityID, target.ID)
		if e != nil {
			return nil, e
		}
		if item.ScheduleID == target.ID {
			reserved--
		}
		if reserved >= target.Quota {
			return nil, fdConflict("Kuota jadwal tujuan telah penuh.")
		}
		identity, raw, e := s.patientBinding(r.Context(), tx, p.FacilityID, item.OriginalPatientID, "booking:"+item.ID+":"+strconv.FormatInt(item.Version+1, 10), in.ExpectedPatientVersion, in.IdentityConfirmed)
		if e != nil {
			return nil, e
		}
		if e = s.ensureNoDuplicate(r.Context(), tx, p.FacilityID, identity.Canonical.ID, target, item.ID); e != nil {
			return nil, e
		}
		if s.ports.ResolveCoverage == nil {
			return nil, fdInvalid("Kontrak referensi penjamin belum tersedia.")
		}
		coverage, e := s.ports.ResolveCoverage(r.Context(), tx, p.FacilityID, item.GuarantorID, item.ContractID, item.ServiceClassID, target.StartsAt)
		if e != nil {
			return nil, e
		}
		scheduleRaw, e := json.Marshal(target)
		if e != nil {
			return nil, e
		}
		now := s.now()
		updates := map[string]any{"schedule_id": target.ID, "unit_id": target.UnitID, "doctor_staff_id": target.DoctorStaffID, "service_date": wfDate(target.StartsAt), "canonical_patient_id": identity.Canonical.ID, "patient_snapshot": raw, "schedule_snapshot": scheduleRaw, "coverage_snapshot": coverage, "status": "booked", "impact_reason": in.Reason, "version": item.Version + 1, "updated_by": p.ID, "updated_at": now}
		// The patient arrived for one service day; another day starts without it.
		if updates["service_date"] != item.ServiceDate {
			updates["arrived_at"], updates["arrived_by"] = nil, nil
		}
		if e = tx.Model(&item).Updates(updates).Error; e != nil {
			return nil, e
		}
		if e = tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&item).Error; e != nil {
			return nil, e
		}
		if e = s.recordBooking(r.Context(), tx, item, "rescheduled", p.ID); e != nil {
			return nil, e
		}
		if e = s.event(r.Context(), tx, p, "frontdesk.booking.rescheduled", "frontdesk_booking", id, requestID(r)); e != nil {
			return nil, e
		}
		return item, nil
	})
}

func (s *Service) getBookingHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var item Booking
	if !fdUUID.MatchString(r.PathValue("id")) {
		fdFailure(w, fdInvalid("ID booking tidak valid."))
		return
	}
	if e := s.db.WithContext(r.Context()).Where("facility_id=? AND id=?", p.FacilityID, r.PathValue("id")).Take(&item).Error; e != nil {
		fdFailure(w, e)
		return
	}
	history := []BookingHistory{}
	if e := s.db.WithContext(r.Context()).Where("facility_id=? AND booking_id=?", p.FacilityID, item.ID).Order("version").Find(&history).Error; e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, map[string]any{"item": item, "history": history})
}
func wfListFilter(q *gorm.DB, r *http.Request) (*gorm.DB, error) {
	for _, field := range []string{"schedule_id", "unit_id"} {
		if value := r.URL.Query().Get(field); value != "" {
			if !fdUUID.MatchString(value) {
				return nil, fdInvalid("Referensi filter tidak valid.")
			}
			q = q.Where(field+"=?", value)
		}
	}
	if date := r.URL.Query().Get("date"); date != "" {
		if parsed, e := time.Parse("2006-01-02", date); e != nil || parsed.Format("2006-01-02") != date {
			return nil, fdInvalid("Tanggal filter tidak valid.")
		}
		q = q.Where("service_date=?", date)
	}
	return q, nil
}
func (s *Service) listBookingsHTTP(w http.ResponseWriter, r *http.Request) { s.bookingsList(w, r, "") }
func (s *Service) bookingsList(w http.ResponseWriter, r *http.Request, patient string) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, e := fdPagination(r)
	if e != nil {
		fdFailure(w, e)
		return
	}
	items := []Booking{}
	if e = s.workflowList(r.Context(), p.FacilityID, patient, r, "booking", limit, offset, &items); e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
func wfBookingStatus(v string) bool {
	switch v {
	case "booked", "confirmed", "needs_reschedule", "cancelled", "no_show", "checked_in":
		return true
	}
	return false
}
func (s *Service) searchBookingsHTTP(w http.ResponseWriter, r *http.Request) {
	var in struct {
		PatientID string `json:"patient_id"`
	}
	if !fdDecode(w, r, &in) {
		return
	}
	if !fdUUID.MatchString(in.PatientID) {
		fdFailure(w, fdInvalid("Pasien tidak valid."))
		return
	}
	s.bookingsList(w, r, strings.ToLower(in.PatientID))
}
