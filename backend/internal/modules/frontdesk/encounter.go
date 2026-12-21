package frontdesk

import (
	"context"
	"net/http"
	"strings"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

func (s *Service) checkin(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in CheckinInput, request string) (Encounter, error) {
	var empty Encounter
	item, e := s.lockBooking(ctx, tx, p.FacilityID, id)
	if e != nil {
		return empty, e
	}
	if e = fdVersion(item.Version, in.Version); e != nil {
		return empty, e
	}
	if item.Status != "booked" && item.Status != "confirmed" {
		return empty, fdConflict("Booking harus aktif, belum check-in dan tidak memerlukan penjadwalan ulang.")
	}
	schedule, e := s.lockSchedule(ctx, tx, p.FacilityID, item.ScheduleID)
	if e != nil {
		return empty, e
	}
	if e = s.scheduleAvailable(ctx, tx, schedule); e != nil {
		return empty, e
	}
	if wfDate(s.now()) != wfDate(schedule.StartsAt) || !s.now().Before(schedule.EndsAt) {
		return empty, fdConflict("Check-in hanya pada hari jadwal dan sebelum jadwal berakhir.")
	}
	encounterID := wfID()
	if encounterID == "" {
		return empty, fdInvalid("Identifier kunjungan belum tersedia.")
	}
	// Bind the booking's patient first: a newly supplied patient may never replace
	// the booking identity merely because its demographics look similar.
	identity, raw, e := s.patientBinding(ctx, tx, p.FacilityID, item.OriginalPatientID, "encounter:"+encounterID, in.ExpectedPatientVersion, in.IdentityConfirmed)
	if e != nil {
		return empty, e
	}
	if !strings.EqualFold(in.PatientID, item.OriginalPatientID) && !strings.EqualFold(in.PatientID, identity.Canonical.ID) {
		return empty, fdConflict("Pasien check-in berbeda dari pasien pada booking.")
	}
	if e = s.ensureNoDuplicate(ctx, tx, p.FacilityID, identity.Canonical.ID, schedule, item.ID); e != nil {
		return empty, e
	}
	now := s.now()
	encounter := Encounter{ID: encounterID, FacilityID: p.FacilityID, BookingID: item.ID, ScheduleID: item.ScheduleID, OriginalPatientID: item.OriginalPatientID, CanonicalPatientID: identity.Canonical.ID, UnitID: item.UnitID, DoctorStaffID: item.DoctorStaffID, ServiceDate: item.ServiceDate, PatientSnapshot: raw, ScheduleSnapshot: item.ScheduleSnapshot, CoverageSnapshot: item.CoverageSnapshot, Referral: item.Referral, Verification: item.Verification, AdministrativeStatus: "registered", ClinicalStatus: "not_documented", FinancialStatus: "not_invoiced", Version: 1, RegisteredBy: p.ID, UpdatedBy: p.ID, RegisteredAt: now, UpdatedAt: now}
	if e = tx.Create(&encounter).Error; e != nil {
		return empty, e
	}
	if e = tx.Model(&item).Updates(map[string]any{"status": "checked_in", "encounter_id": encounter.ID, "version": item.Version + 1, "updated_by": p.ID, "updated_at": now}).Error; e != nil {
		return empty, e
	}
	if e = tx.Where("facility_id=? AND id=?", p.FacilityID, item.ID).Take(&item).Error; e != nil {
		return empty, e
	}
	if e = s.recordBooking(ctx, tx, item, "checked_in", p.ID); e != nil {
		return empty, e
	}
	if _, e = s.createQueueTicket(ctx, tx, encounter, "registration", item.Priority, p, request); e != nil {
		return empty, e
	}
	if e = s.event(ctx, tx, p, "frontdesk.encounter.registered", "frontdesk_encounter", encounter.ID, request); e != nil {
		return empty, e
	}
	if !in.ChiefComplaint.empty() {
		if _, e = s.recordComplaint(ctx, tx, p, encounter.ID, *in.ChiefComplaint, request); e != nil {
			return empty, e
		}
	}
	return encounter, nil
}
func (s *Service) checkinHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in CheckinInput
	if !fdDecode(w, r, &in) {
		return
	}
	in.PatientID = strings.ToLower(in.PatientID)
	id := strings.ToLower(r.PathValue("id"))
	s.wfHTTP(w, r, p, "booking."+id+".check-in", in.IdempotencyKey, in, 201, func(tx *gorm.DB) (any, error) { return s.checkin(r.Context(), tx, p, id, in, requestID(r)) })
}
func (s *Service) getEncounterHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !fdUUID.MatchString(id) {
		fdFailure(w, fdInvalid("ID kunjungan tidak valid."))
		return
	}
	var item Encounter
	tx := s.db.WithContext(r.Context())
	if e := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&item).Error; e != nil {
		fdFailure(w, e)
		return
	}
	queue := []QueueTicket{}
	history := []VerificationHistory{}
	if e := tx.Where("facility_id=? AND encounter_id=?", p.FacilityID, id).Order("created_at,id").Find(&queue).Error; e != nil {
		fdFailure(w, e)
		return
	}
	if e := tx.Where("facility_id=? AND encounter_id=?", p.FacilityID, id).Order("occurred_at,id").Find(&history).Error; e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, map[string]any{"item": item, "queue": queue, "verification_history": history})
}
func (s *Service) listEncountersHTTP(w http.ResponseWriter, r *http.Request) {
	s.encountersList(w, r, "")
}
func (s *Service) encountersList(w http.ResponseWriter, r *http.Request, patient string) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, e := fdPagination(r)
	if e != nil {
		fdFailure(w, e)
		return
	}
	items := []Encounter{}
	if e = s.workflowList(r.Context(), p.FacilityID, patient, r, "encounter", limit, offset, &items); e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
func (s *Service) searchEncountersHTTP(w http.ResponseWriter, r *http.Request) {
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
	s.encountersList(w, r, strings.ToLower(in.PatientID))
}
func (s *Service) encounterStatusHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		MutationInput
		Status string `json:"status"`
	}
	if !fdDecode(w, r, &in) {
		return
	}
	id := strings.ToLower(r.PathValue("id"))
	s.wfHTTP(w, r, p, "encounter."+id+".admin-status", in.IdempotencyKey, in, 200, func(tx *gorm.DB) (any, error) {
		item, e := s.lockEncounter(r.Context(), tx, p.FacilityID, id)
		if e != nil {
			return nil, e
		}
		if item.EncounterKind != "outpatient" {
			return nil, fdConflict("Gunakan workflow episode IGD/rawat inap untuk perubahan administratif.")
		}
		if e = fdVersion(item.Version, in.Version); e != nil {
			return nil, e
		}
		if e = wfReason(in.Reason); e != nil {
			return nil, e
		}
		if item.AdministrativeStatus != "registered" {
			return nil, fdConflict("Kunjungan administratif sudah terminal.")
		}
		if in.Status != "completed" && in.Status != "cancelled" {
			return nil, fdInvalid("Status administratif hanya completed atau cancelled.")
		}
		if in.Status == "completed" {
			var count int64
			if e = tx.Model(&QueueTicket{}).Where("facility_id=? AND encounter_id=? AND stage=? AND status=?", p.FacilityID, id, "doctor", "finished").Count(&count).Error; e != nil {
				return nil, e
			}
			if count != 1 {
				return nil, fdConflict("Selesaikan alur antrean dokter sebelum penyelesaian administratif.")
			}
		}
		if in.Status == "cancelled" {
			tickets := []QueueTicket{}
			if e = tx.Where("facility_id=? AND encounter_id=?", p.FacilityID, id).Find(&tickets).Error; e != nil {
				return nil, e
			}
			for _, ticket := range tickets {
				if ticket.Status == "serving" || (ticket.Stage == "doctor" && ticket.Status == "finished") {
					return nil, fdConflict("Selesaikan antrean yang sedang dilayani; kunjungan dokter selesai harus memakai penyelesaian administratif.")
				}
				if ticket.Status != "cancelled" && ticket.Status != "finished" {
					if _, e = s.transitionQueue(r.Context(), tx, p, ticket.ID, MutationInput{Version: ticket.Version, Reason: in.Reason}, "cancel", requestID(r)); e != nil {
						return nil, e
					}
				}
			}
		}
		now := s.now()
		if e = tx.Model(&item).Updates(map[string]any{"administrative_status": in.Status, "administrative_reason": in.Reason, "version": item.Version + 1, "updated_by": p.ID, "updated_at": now}).Error; e != nil {
			return nil, e
		}
		if e = tx.Where("facility_id=? AND id=?", p.FacilityID, item.ID).Take(&item).Error; e != nil {
			return nil, e
		}
		if e = s.event(r.Context(), tx, p, "frontdesk.encounter.administrative_"+in.Status, "frontdesk_encounter", id, requestID(r)); e != nil {
			return nil, e
		}
		return item, nil
	})
}
func (s *Service) encounterVerificationHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		Version        int64             `json:"version"`
		IdempotencyKey string            `json:"idempotency_key"`
		Verification   VerificationInput `json:"verification"`
	}
	if !fdDecode(w, r, &in) {
		return
	}
	id := strings.ToLower(r.PathValue("id"))
	s.wfHTTP(w, r, p, "encounter."+id+".verification", in.IdempotencyKey, in, 200, func(tx *gorm.DB) (any, error) {
		item, e := s.lockEncounter(r.Context(), tx, p.FacilityID, id)
		if e != nil {
			return nil, e
		}
		if item.EncounterKind != "outpatient" {
			return nil, fdConflict("Perubahan episode IGD/rawat inap mengikuti owner episode.")
		}
		if e = fdVersion(item.Version, in.Version); e != nil {
			return nil, e
		}
		if item.AdministrativeStatus == "cancelled" {
			return nil, fdConflict("Kunjungan dibatalkan tidak dapat diperbarui.")
		}
		verification, e := s.verificationValue(in.Verification)
		if e != nil {
			return nil, e
		}
		history := VerificationHistory{ID: wfID(), FacilityID: p.FacilityID, EncounterID: id, Verification: verification, ActorID: p.ID, OccurredAt: s.now()}
		if e = tx.Create(&history).Error; e != nil {
			return nil, e
		}
		item.Verification = verification
		item.Version++
		item.UpdatedBy = p.ID
		item.UpdatedAt = s.now()
		if e = tx.Model(&item).Select("verification", "version", "updated_by", "updated_at").Updates(&item).Error; e != nil {
			return nil, e
		}
		if e = s.event(r.Context(), tx, p, "frontdesk.encounter.verification_recorded", "frontdesk_encounter", id, requestID(r)); e != nil {
			return nil, e
		}
		return item, nil
	})
}
