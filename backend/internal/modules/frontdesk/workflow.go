package frontdesk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var workflowZone = func() *time.Location {
	loc, e := time.LoadLocation("Asia/Jakarta")
	if e != nil {
		return time.FixedZone("Asia/Jakarta", 7*60*60)
	}
	return loc
}()

func wfDate(at time.Time) string { return at.In(workflowZone).Format("2006-01-02") }
func wfKey(key string) bool {
	return len(key) >= 8 && len(key) <= 128 && !strings.ContainsAny(key, "\r\n\x00") && key == strings.TrimSpace(key)
}
func wfID() string {
	id, e := audit.NewID()
	if e != nil {
		return ""
	}
	return id
}
func wfJSON(v any) (json.RawMessage, error) { return json.Marshal(v) }
func wfReason(reason string) error {
	if !fdText(reason, 10, 1000) {
		return fdInvalid("Alasan minimal 10 dan maksimal 1000 karakter wajib dicatat.")
	}
	return nil
}
func wfOptionalID(value string) bool { return value == "" || fdUUID.MatchString(value) }
func (s *Service) workflowPatientIDs(ctx context.Context, tx *gorm.DB, facility, patient string) ([]string, error) {
	if s.ports.MPIReferenceGroups == nil {
		return nil, fdInvalid("Resolver kelompok referensi pasien belum tersedia.")
	}
	ids, e := s.ports.MPIReferenceGroups.ResolveReferenceIDs(ctx, tx, facility, patient)
	if e != nil {
		return nil, e
	}
	if len(ids) == 0 {
		return nil, fdInvalid("Referensi pasien tidak ditemukan.")
	}
	return ids, nil
}
func (s *Service) workflowList(ctx context.Context, facility, patient string, r *http.Request, kind string, limit, offset int, out any) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q, e := wfListFilter(tx.Where("facility_id=?", facility), r)
		if e != nil {
			return e
		}
		if status := r.URL.Query().Get("status"); status != "" {
			if kind == "booking" {
				if !wfBookingStatus(status) {
					return fdInvalid("Status booking tidak valid.")
				}
				q = q.Where("status=?", status)
			} else {
				if status != "registered" && status != "completed" && status != "cancelled" {
					return fdInvalid("Status administratif tidak valid.")
				}
				q = q.Where("administrative_status=?", status)
			}
		}
		if patient != "" {
			ids, e := s.workflowPatientIDs(ctx, tx, facility, patient)
			if e != nil {
				return e
			}
			q = q.Where("(original_patient_id IN ? OR canonical_patient_id IN ?)", ids, ids)
		}
		if kind == "booking" {
			q = q.Order("service_date DESC,created_at DESC,id")
		} else {
			q = q.Order("registered_at DESC,id")
		}
		return q.Limit(limit).Offset(offset).Find(out).Error
	})
}

// The durable response is actor/operation scoped. Replays are evaluated before
// current state/version, so a response lost after commit remains retryable.
func (s *Service) workflowOperation(ctx context.Context, p identityapi.Principal, operation, key string, input any, status int, fn func(*gorm.DB) (any, error)) (json.RawMessage, int, bool, error) {
	p.FacilityID, p.ID = strings.ToLower(p.FacilityID), strings.ToLower(p.ID)
	if !wfKey(key) || !fdUUID.MatchString(p.ID) {
		return nil, 0, false, fdInvalid("Idempotency key 8–128 karakter wajib stabil per aksi.")
	}
	encoded, e := json.Marshal(input)
	if e != nil {
		return nil, 0, false, e
	}
	sum := sha256.Sum256(encoded)
	hash := hex.EncodeToString(sum[:])
	var result json.RawMessage
	replayed := false
	responseStatus := status
	e = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := fdLockFacility(ctx, tx, p.FacilityID); err != nil {
			return err
		}
		if err := identityapi.ValidateUser(ctx, tx, p.FacilityID, p.ID); err != nil {
			return fdForbidden("Petugas tidak aktif pada fasilitas ini.")
		}
		var old workflowRequest
		err := tx.Where("facility_id=? AND actor_id=? AND operation=? AND request_key=?", p.FacilityID, p.ID, operation, key).Take(&old).Error
		if err == nil {
			if old.PayloadHash != hash {
				return fdConflict("Key aksi telah digunakan dengan isi berbeda.")
			}
			result = old.Result
			replayed = true
			responseStatus = 200
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		value, err := fn(tx)
		if err != nil {
			return err
		}
		result, err = json.Marshal(value)
		if err != nil {
			return err
		}
		return tx.Create(&workflowRequest{FacilityID: p.FacilityID, ActorID: p.ID, Operation: operation, RequestKey: key, PayloadHash: hash, Result: result, HTTPStatus: status, CreatedAt: s.now()}).Error
	})
	return result, responseStatus, replayed, e
}
func (s *Service) wfHTTP(w http.ResponseWriter, r *http.Request, p identityapi.Principal, operation, key string, input any, status int, fn func(*gorm.DB) (any, error)) {
	result, status, replayed, e := s.workflowOperation(r.Context(), p, operation, key, input, status, fn)
	if e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, status, map[string]any{"item": result, "replayed": replayed})
}
func (s *Service) workflowReservedCount(ctx context.Context, tx *gorm.DB, facility, scheduleID string) (int, error) {
	var count int64
	e := tx.WithContext(ctx).Model(&Booking{}).Where("facility_id=? AND schedule_id=? AND status IN ?", facility, scheduleID, []string{"booked", "confirmed", "needs_reschedule", "checked_in"}).Count(&count).Error
	return int(count), e
}
func (s *Service) recordBooking(ctx context.Context, tx *gorm.DB, item Booking, action, actor string) error {
	raw, e := json.Marshal(item)
	if e != nil {
		return e
	}
	return tx.WithContext(ctx).Create(&BookingHistory{ID: wfID(), FacilityID: item.FacilityID, BookingID: item.ID, Version: item.Version, Snapshot: raw, Action: action, ActorID: actor, OccurredAt: s.now()}).Error
}
func (s *Service) invalidateBookings(ctx context.Context, tx *gorm.DB, facility, scheduleID, reason, actorID, requestID string) error {
	items := []Booking{}
	if e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND schedule_id=? AND status IN ?", facility, scheduleID, []string{"booked", "confirmed", "needs_reschedule"}).Find(&items).Error; e != nil {
		return e
	}
	for _, v := range items {
		if e := tx.Model(&v).Updates(map[string]any{"status": "needs_reschedule", "impact_reason": reason, "version": v.Version + 1, "updated_by": actorID, "updated_at": s.now()}).Error; e != nil {
			return e
		}
		if e := tx.Where("facility_id=? AND id=?", facility, v.ID).Take(&v).Error; e != nil {
			return e
		}
		if e := s.recordBooking(ctx, tx, v, "impacted", actorID); e != nil {
			return e
		}
		p := identityapi.Principal{ID: actorID, FacilityID: facility}
		if e := s.event(ctx, tx, p, "frontdesk.booking.impacted", "frontdesk_booking", v.ID, requestID); e != nil {
			return e
		}
	}
	return nil
}
func (s *Service) affectedBookingsHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, e := fdPagination(r)
	if e != nil {
		fdFailure(w, e)
		return
	}
	var schedule Schedule
	if e = s.db.WithContext(r.Context()).Where("facility_id=? AND id=?", p.FacilityID, r.PathValue("id")).Take(&schedule).Error; e != nil {
		fdFailure(w, e)
		return
	}
	items := []Booking{}
	e = s.db.WithContext(r.Context()).Where("facility_id=? AND schedule_id=? AND status=?", p.FacilityID, schedule.ID, "needs_reschedule").Order("created_at,id").Limit(limit).Offset(offset).Find(&items).Error
	if e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
func (s *Service) lockBooking(ctx context.Context, tx *gorm.DB, facility, id string) (Booking, error) {
	var v Booking
	if !fdUUID.MatchString(id) {
		return v, fdInvalid("ID booking tidak valid.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", facility, id).Take(&v).Error
	return v, e
}
func (s *Service) lockEncounter(ctx context.Context, tx *gorm.DB, facility, id string) (Encounter, error) {
	var v Encounter
	if !fdUUID.MatchString(id) {
		return v, fdInvalid("ID encounter tidak valid.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", facility, id).Take(&v).Error
	return v, e
}
func (s *Service) patientBinding(ctx context.Context, tx *gorm.DB, facility, patient, reference string, expected int64, confirmed bool) (mpiapi.IdentitySnapshot, json.RawMessage, error) {
	var empty mpiapi.IdentitySnapshot
	if !fdUUID.MatchString(patient) || expected < 1 || !confirmed {
		return empty, nil, fdInvalid("Pilih pasien, periksa identitas dan konfirmasikan versi identitas terbaru.")
	}
	if s.ports.MPIReferences == nil || s.ports.MPIResolver == nil || s.ports.MPIIdentitySnapshots == nil {
		return empty, nil, fdInvalid("Kontrak identitas pasien belum tersedia.")
	}
	patient = strings.ToLower(patient)
	if e := s.ports.MPIReferences.RecordReferenceUse(ctx, tx, facility, patient, "frontdesk", reference); e != nil {
		return empty, nil, e
	}
	resolved, e := s.ports.MPIResolver.ResolveReference(ctx, tx, facility, patient)
	if e != nil {
		return empty, nil, e
	}
	if resolved.Version != expected {
		return empty, nil, fdConflict("Identitas pasien berubah; periksa ulang identitas sebelum melanjutkan.")
	}
	snapshot, e := s.ports.MPIIdentitySnapshots.SnapshotReference(ctx, tx, facility, patient)
	if e != nil {
		return empty, nil, e
	}
	raw, e := json.Marshal(snapshot)
	return snapshot, raw, e
}
func (s *Service) ensureNoDuplicate(ctx context.Context, tx *gorm.DB, facility, canonical string, schedule Schedule, exclude string) error {
	items := []Booking{}
	q := tx.WithContext(ctx).Where("facility_id=? AND doctor_staff_id=? AND unit_id=? AND service_date=? AND status IN ?", facility, schedule.DoctorStaffID, schedule.UnitID, wfDate(schedule.StartsAt), []string{"booked", "confirmed", "needs_reschedule", "checked_in"})
	if exclude != "" {
		q = q.Where("id<>?", exclude)
	}
	if e := q.Find(&items).Error; e != nil {
		return e
	}
	for _, v := range items {
		resolved, e := s.ports.MPIResolver.ResolveReference(ctx, tx, facility, v.OriginalPatientID)
		if e != nil {
			return e
		}
		if strings.EqualFold(resolved.CanonicalPatientID, canonical) {
			return fdConflict("Pasien sudah mempunyai booking/kunjungan aktif untuk dokter, poli dan hari yang sama.")
		}
	}
	return nil
}
func normalizeBookingInput(in BookingInput) BookingInput {
	in.PatientID = strings.ToLower(in.PatientID)
	in.ScheduleID = strings.ToLower(in.ScheduleID)
	in.GuarantorID = strings.ToLower(in.GuarantorID)
	in.ContractID = strings.ToLower(in.ContractID)
	in.ServiceClassID = strings.ToLower(in.ServiceClassID)
	return in
}
func (s *Service) verificationValue(in VerificationInput) (Verification, error) {
	in.Source = strings.TrimSpace(in.Source)
	in.Reference = strings.TrimSpace(in.Reference)
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Status == "" {
		in.Status = "pending"
	}
	if len(in.Source) > 200 || len(in.Reference) > 200 || len(in.Reason) > 1000 {
		return Verification{}, fdInvalid("Catatan verifikasi terlalu panjang.")
	}
	switch in.Status {
	case "pending":
	case "manual":
		if !fdText(in.Source, 3, 200) || !fdText(in.Reference, 3, 200) {
			return Verification{}, fdInvalid("Verifikasi administratif manual memerlukan sumber dan referensi bukti.")
		}
	case "failed", "override":
		if !fdText(in.Source, 3, 200) || wfReason(in.Reason) != nil {
			return Verification{}, fdInvalid("Kegagalan/override administratif memerlukan sumber dan alasan minimal 10 karakter.")
		}
	default:
		return Verification{}, fdInvalid("Status verifikasi harus pending, manual, failed atau override; keberhasilan API mitra belum tersedia.")
	}
	return Verification{Status: in.Status, Source: in.Source, Reference: in.Reference, Reason: in.Reason, CheckedAt: s.now(), AdapterStatus: "unconfigured"}, nil
}
func validateReferral(in Referral) error {
	if len(in.Reference) > 200 || len(in.Source) > 200 {
		return fdInvalid("Sumber rujukan terlalu panjang.")
	}
	switch in.Kind {
	case "self":
		return nil
	case "internal", "external":
		if fdText(in.Reference, 3, 200) && fdText(in.Source, 3, 200) {
			return nil
		}
	}
	return fdInvalid("Rujukan self/internal/external dan sumber/referensinya wajib sesuai.")
}
func (s *Service) RegisterWorkflowRoutes(mux *http.ServeMux, access identityapi.Access) {
	add := func(method, path, permission string, h http.HandlerFunc) {
		mux.Handle(method+" /api/v1/frontdesk/"+path, access.Require(permission)(h))
	}
	add("GET", "bookings", "frontdesk.read", s.listBookingsHTTP)
	add("GET", "outpatient-board", "frontdesk.read", s.outpatientBoardHTTP)
	// A3. Papan perawat: selalu terbatas pada unit tempat perawat sedang bertugas.
	add("GET", "outpatient-board/nurse", "care.read", s.nurseBoardHTTP)
	// I4. Laporan harian rawat jalan: tanpa nama pasien, izin tersendiri.
	add("GET", "outpatient-report", "frontdesk.report", s.outpatientReportHTTP)
	add("POST", "outpatient-report/prints", "frontdesk.report", s.printOutpatientReportHTTP)
	// A4. Keluhan utama: dibaca petugas pendaftaran, perawat dan dokter (diperiksa lagi di handler).
	add("GET", "chief-complaint-options", "frontdesk.read", s.complaintOptionsHTTP)
	add("GET", "encounters/{id}/chief-complaint", "scope.read", s.getComplaintHTTP)
	add("POST", "encounters/{id}/chief-complaint", "frontdesk.write", s.recordComplaintHTTP)
	add("POST", "encounters/{id}/prints", "frontdesk.read", s.printRegistrationSlipHTTP)
	add("POST", "queue/{id}/prints", "frontdesk.read", s.printQueueTicketHTTP)
	add("POST", "bookings/search", "frontdesk.read", s.searchBookingsHTTP)
	add("GET", "bookings/{id}", "frontdesk.read", s.getBookingHTTP)
	add("POST", "bookings", "frontdesk.write", s.createBookingHTTP)
	for _, action := range []string{"confirm", "cancel", "no-show"} {
		add("POST", "bookings/{id}/"+action, "frontdesk.write", s.bookingTransitionHTTP(action))
	}
	add("POST", "bookings/{id}/arrive", "frontdesk.write", s.arriveBookingHTTP)
	add("POST", "bookings/{id}/reschedule", "frontdesk.write", s.rescheduleBookingHTTP)
	add("POST", "bookings/{id}/check-in", "frontdesk.write", s.checkinHTTP)
	add("GET", "encounters", "frontdesk.read", s.listEncountersHTTP)
	add("POST", "encounters/search", "frontdesk.read", s.searchEncountersHTTP)
	add("GET", "encounters/{id}", "frontdesk.read", s.getEncounterHTTP)
	add("POST", "encounters/{id}/admin-status", "frontdesk.write", s.encounterStatusHTTP)
	add("POST", "encounters/{id}/verification", "frontdesk.write", s.encounterVerificationHTTP)
	add("GET", "queue", "frontdesk.read", s.listQueueHTTP)
	add("GET", "queue/display", "frontdesk.display", s.queueDisplayHTTP)
	add("GET", "queue/{id}", "frontdesk.read", s.getQueueHTTP)
	for _, action := range []string{"call", "start", "skip", "finish", "cancel"} {
		add("POST", "queue/{id}/"+action, "frontdesk.queue", s.queueTransitionHTTP(action))
	}
}
func requestID(r *http.Request) string { return httpserver.RequestID(r.Context()) }
