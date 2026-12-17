package frontdesk

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

func (s *Service) validateSchedule(ctx context.Context, tx *gorm.DB, facility string, in ScheduleInput) (Schedule, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Name = strings.TrimSpace(in.Name)
	item := Schedule{Code: in.Code, Name: in.Name, UnitID: strings.ToLower(in.UnitID), DoctorStaffID: strings.ToLower(in.DoctorStaffID), ActionCode: strings.TrimSpace(in.ActionCode), StartsAt: in.StartsAt.UTC(), EndsAt: in.EndsAt.UTC(), Quota: in.Quota}
	if id := strings.ToLower(strings.TrimSpace(in.EquipmentID)); id != "" {
		if !fdUUID.MatchString(id) {
			return item, fdInvalid("ID alat harus berupa UUID.")
		}
		item.EquipmentID = &id
	}
	if !fdCode.MatchString(item.Code) || !fdText(item.Name, 2, 200) || !fdUUID.MatchString(item.UnitID) || !fdUUID.MatchString(item.DoctorStaffID) || !fdCode.MatchString(item.ActionCode) || item.Quota < 1 || item.Quota > 500 || item.StartsAt.IsZero() || !item.EndsAt.After(item.StartsAt) || item.EndsAt.Sub(item.StartsAt) > 24*time.Hour || item.StartsAt.Before(s.now()) || len(in.Reason) > 1000 {
		return item, fdInvalid("Kode/nama, unit, dokter, tindakan, interval mendatang maksimal24 jam dan kuota1–500 wajib valid.")
	}
	if s.ports.ResolveUnit == nil || s.ports.ResolveDoctor == nil {
		return item, fdInvalid("Resolver unit/dokter belum tersedia.")
	}
	unit, e := s.ports.ResolveUnit(ctx, tx, facility, item.UnitID)
	if e != nil || !strings.EqualFold(unit.ID, item.UnitID) || unit.Version < 1 {
		return item, fdInvalid("Unit harus aktif pada fasilitas yang sama.")
	}
	doctor, e := s.ports.ResolveDoctor(ctx, tx, facility, item.DoctorStaffID, item.UnitID, item.ActionCode, item.StartsAt, item.EndsAt)
	if e != nil || !strings.EqualFold(doctor.ID, item.DoctorStaffID) || doctor.Version < 1 || !strings.EqualFold(doctor.UnitID, item.UnitID) || !strings.EqualFold(doctor.ActionCode, item.ActionCode) {
		return item, fdInvalid("Dokter, penugasan, credential dan privilege harus sah sepanjang sesi.")
	}
	item.UnitSnapshot, e = json.Marshal(unit)
	if e != nil {
		return item, e
	}
	item.DoctorSnapshot, e = json.Marshal(doctor)
	return item, e
}
func (s *Service) recordSchedule(ctx context.Context, tx *gorm.DB, item Schedule, actor, reason string) error {
	data, e := json.Marshal(item)
	if e != nil {
		return e
	}
	id, e := audit.NewID()
	if e != nil {
		return e
	}
	return tx.WithContext(ctx).Table("frontdesk.schedule_revisions").Create(map[string]any{"id": id, "facility_id": item.FacilityID, "schedule_id": item.ID, "version": item.Version, "snapshot": json.RawMessage(data), "actor_id": actor, "reason": reason, "created_at": s.now()}).Error
}
func (s *Service) scheduleAvailable(ctx context.Context, tx *gorm.DB, item Schedule) error {
	if item.Status != "published" || !item.EndsAt.After(s.now()) {
		return fdConflict("Jadwal belum dipublikasikan, ditangguhkan, dibatalkan atau telah berakhir.")
	}
	if s.ports.ResolveUnit == nil || s.ports.ResolveDoctor == nil {
		return fdInvalid("Resolver unit/dokter belum tersedia.")
	}
	if ref, e := s.ports.ResolveUnit(ctx, tx, item.FacilityID, item.UnitID); e != nil || !strings.EqualFold(ref.ID, item.UnitID) || ref.Version < 1 {
		return fdConflict("Unit jadwal tidak aktif.")
	}
	if ref, e := s.ports.ResolveDoctor(ctx, tx, item.FacilityID, item.DoctorStaffID, item.UnitID, item.ActionCode, item.StartsAt, item.EndsAt); e != nil || !strings.EqualFold(ref.ID, item.DoctorStaffID) || ref.Version < 1 || !strings.EqualFold(ref.UnitID, item.UnitID) || !strings.EqualFold(ref.ActionCode, item.ActionCode) {
		return fdConflict("Kewenangan dokter tidak lagi memenuhi seluruh interval sesi.")
	}
	var count int64
	if e := tx.WithContext(ctx).Model(&Leave{}).Where("facility_id=? AND doctor_staff_id=? AND status='active' AND starts_at<? AND ends_at>?", item.FacilityID, item.DoctorStaffID, item.EndsAt, item.StartsAt).Count(&count).Error; e != nil {
		return e
	}
	if count > 0 {
		return fdConflict("Dokter memiliki cuti pada interval jadwal.")
	}
	return checkEquipment(ctx, tx, item)
}
func (s *Service) CreateSchedule(ctx context.Context, p identityapi.Principal, in ScheduleInput, requestID string) (Schedule, error) {
	var item Schedule
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := fdLockFacility(ctx, tx, p.FacilityID); e != nil {
			return e
		}
		candidate, e := s.validateSchedule(ctx, tx, p.FacilityID, in)
		if e != nil {
			return e
		}
		id, e := audit.NewID()
		if e != nil {
			return e
		}
		now := s.now()
		candidate.ID = id
		candidate.FacilityID = strings.ToLower(p.FacilityID)
		if e = checkEquipment(ctx, tx, candidate); e != nil {
			return e
		}
		candidate.Status = "draft"
		candidate.Version = 1
		candidate.CreatedBy = p.ID
		candidate.UpdatedBy = p.ID
		candidate.CreatedAt = now
		candidate.UpdatedAt = now
		if e = tx.Create(&candidate).Error; e != nil {
			return e
		}
		if e = s.recordSchedule(ctx, tx, candidate, p.ID, ""); e != nil {
			return e
		}
		if e = s.event(ctx, tx, p, "frontdesk.schedule.created", "frontdesk.schedule", id, requestID); e != nil {
			return e
		}
		item = candidate
		return nil
	})
	return item, e
}
func (s *Service) UpdateSchedule(ctx context.Context, p identityapi.Principal, id string, in ScheduleInput, requestID string) (Schedule, error) {
	var out Schedule
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := fdLockFacility(ctx, tx, p.FacilityID); e != nil {
			return e
		}
		item, e := s.lockSchedule(ctx, tx, p.FacilityID, id)
		if e != nil {
			return e
		}
		if e = fdVersion(item.Version, in.Version); e != nil {
			return e
		}
		if len(in.Reason) > 1000 {
			return fdInvalid("Alasan maksimal1000 karakter.")
		}
		if item.Status == "cancelled" {
			return fdConflict("Jadwal batal tidak dapat diubah.")
		}
		candidate, e := s.validateSchedule(ctx, tx, p.FacilityID, in)
		if e != nil {
			return e
		}
		if !strings.EqualFold(candidate.Code, item.Code) {
			return fdInvalid("Kode jadwal tidak dapat diubah.")
		}
		if item.Status != "draft" && !fdText(in.Reason, 10, 1000) {
			return fdInvalid("Alasan perubahan jadwal terbit minimal10 karakter wajib diisi.")
		}
		if item.Status != "draft" && item.EquipmentID != nil && candidate.EquipmentID == nil {
			return fdConflict("Pilih alat pengganti untuk jadwal yang telah terbit.")
		}
		candidate.ID, candidate.FacilityID = item.ID, item.FacilityID
		if e = checkEquipment(ctx, tx, candidate); e != nil {
			return e
		}
		reserved, e := s.workflowReservedCount(ctx, tx, p.FacilityID, id)
		if e != nil {
			return e
		}
		if candidate.Quota < reserved {
			return fdConflict("Kuota baru lebih kecil daripada reservasi yang masih memakai sesi.")
		}
		changed := !sameEquipment(item.EquipmentID, candidate.EquipmentID) || item.UnitID != candidate.UnitID || item.DoctorStaffID != candidate.DoctorStaffID || item.ActionCode != candidate.ActionCode || !item.StartsAt.Equal(candidate.StartsAt) || !item.EndsAt.Equal(candidate.EndsAt)
		item.Name = candidate.Name
		item.UnitID = candidate.UnitID
		item.DoctorStaffID = candidate.DoctorStaffID
		item.ActionCode = candidate.ActionCode
		item.StartsAt = candidate.StartsAt
		item.EndsAt = candidate.EndsAt
		item.Quota = candidate.Quota
		item.EquipmentID = candidate.EquipmentID
		item.UnitSnapshot = candidate.UnitSnapshot
		item.DoctorSnapshot = candidate.DoctorSnapshot
		item.UpdatedAt = s.now()
		item.UpdatedBy = p.ID
		item.Version++
		item.ChangeReason = strings.TrimSpace(in.Reason)
		if changed && item.Status != "draft" {
			item.Status = "suspended"
			if e = s.invalidateBookings(ctx, tx, p.FacilityID, id, item.ChangeReason, p.ID, requestID); e != nil {
				return e
			}
		}
		if e = tx.Save(&item).Error; e != nil {
			return e
		}
		if e = s.recordSchedule(ctx, tx, item, p.ID, item.ChangeReason); e != nil {
			return e
		}
		if e = s.event(ctx, tx, p, "frontdesk.schedule.updated", "frontdesk.schedule", id, requestID); e != nil {
			return e
		}
		out = item
		return nil
	})
	return out, e
}
func (s *Service) TransitionSchedule(ctx context.Context, p identityapi.Principal, id, action string, in ScheduleAction, requestID string) (Schedule, error) {
	var out Schedule
	if len(in.Reason) > 1000 {
		return out, fdInvalid("Alasan maksimal1000 karakter.")
	}
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := fdLockFacility(ctx, tx, p.FacilityID); e != nil {
			return e
		}
		item, e := s.lockSchedule(ctx, tx, p.FacilityID, id)
		if e != nil {
			return e
		}
		if e = fdVersion(item.Version, in.Version); e != nil {
			return e
		}
		if item.Status == "cancelled" {
			return fdConflict("Jadwal batal merupakan status akhir.")
		}
		now := s.now()
		switch action {
		case "publish":
			if item.Status != "draft" && item.Status != "suspended" {
				return fdConflict("Hanya draft/ditangguhkan dapat dipublikasikan.")
			}
			if item.StartsAt.Before(now) {
				return fdConflict("Jadwal yang sudah mulai tidak dapat dipublikasikan.")
			}
			item.Status = "published"
			if e = s.scheduleAvailable(ctx, tx, item); e != nil {
				return e
			}
			var other int64
			if e = tx.Model(&Schedule{}).Where("facility_id=? AND doctor_staff_id=? AND id<>? AND status='published' AND starts_at<? AND ends_at>?", p.FacilityID, item.DoctorStaffID, item.ID, item.EndsAt, item.StartsAt).Count(&other).Error; e != nil {
				return e
			}
			if other > 0 {
				return fdConflict("Dokter telah memiliki jadwal terbit yang bertumpang tindih.")
			}
			item.PublishedAt = &now
		case "suspend", "cancel":
			if !fdText(in.Reason, 10, 1000) {
				return fdInvalid("Alasan penangguhan/pembatalan minimal10 karakter wajib diisi.")
			}
			if action == "suspend" && item.Status != "published" {
				return fdConflict("Hanya jadwal terbit yang dapat ditangguhkan.")
			}
			if action == "cancel" {
				item.Status = "cancelled"
			} else {
				item.Status = "suspended"
			}
			if e = s.invalidateBookings(ctx, tx, p.FacilityID, id, strings.TrimSpace(in.Reason), p.ID, requestID); e != nil {
				return e
			}
		default:
			return fdInvalid("Aksi jadwal tidak dikenal.")
		}
		item.ChangeReason = strings.TrimSpace(in.Reason)
		item.UpdatedBy = p.ID
		item.UpdatedAt = now
		item.Version++
		if e = tx.Save(&item).Error; e != nil {
			return e
		}
		if e = s.recordSchedule(ctx, tx, item, p.ID, item.ChangeReason); e != nil {
			return e
		}
		if e = s.event(ctx, tx, p, "frontdesk.schedule."+action, "frontdesk.schedule", id, requestID); e != nil {
			return e
		}
		out = item
		return nil
	})
	return out, e
}
func (s *Service) CreateLeave(ctx context.Context, p identityapi.Principal, in LeaveInput, requestID string) (Leave, error) {
	var out Leave
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := fdLockFacility(ctx, tx, p.FacilityID); e != nil {
			return e
		}
		if !fdUUID.MatchString(in.DoctorStaffID) || in.StartsAt.IsZero() || !in.EndsAt.After(in.StartsAt) || in.EndsAt.Sub(in.StartsAt) > 366*24*time.Hour || !in.EndsAt.After(s.now()) || !fdText(in.Reason, 10, 1000) {
			return fdInvalid("Dokter, interval cuti maksimal366hari dan alasan umum minimal10 karakter wajib valid.")
		}
		if s.ports.ResolveDoctorIdentity == nil {
			return fdInvalid("Resolver dokter belum tersedia.")
		}
		if _, e := s.ports.ResolveDoctorIdentity(ctx, tx, p.FacilityID, in.DoctorStaffID); e != nil {
			return fdInvalid("Dokter aktif pada fasilitas yang sama wajib dipilih.")
		}
		var count int64
		if e := tx.Model(&Leave{}).Where("facility_id=? AND doctor_staff_id=? AND status='active' AND starts_at<? AND ends_at>?", p.FacilityID, in.DoctorStaffID, in.EndsAt, in.StartsAt).Count(&count).Error; e != nil {
			return e
		}
		if count > 0 {
			return fdConflict("Interval cuti dokter bertumpang tindih dengan cuti aktif.")
		}
		id, e := audit.NewID()
		if e != nil {
			return e
		}
		now := s.now()
		item := Leave{ID: id, FacilityID: strings.ToLower(p.FacilityID), DoctorStaffID: strings.ToLower(in.DoctorStaffID), StartsAt: in.StartsAt.UTC(), EndsAt: in.EndsAt.UTC(), Reason: strings.TrimSpace(in.Reason), Status: "active", Version: 1, CreatedBy: p.ID, CreatedAt: now, UpdatedAt: now}
		if e = tx.Create(&item).Error; e != nil {
			return e
		}
		sessions := []Schedule{}
		if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND doctor_staff_id=? AND status='published' AND starts_at<? AND ends_at>? AND ends_at>?", p.FacilityID, in.DoctorStaffID, in.EndsAt, in.StartsAt, now).Order("id").Find(&sessions).Error; e != nil {
			return e
		}
		for _, session := range sessions {
			session.Status = "suspended"
			session.ChangeReason = "Cuti dokter: tindak lanjut jadwal dan booking diperlukan."
			session.Version++
			session.UpdatedBy = p.ID
			session.UpdatedAt = now
			if e = tx.Save(&session).Error; e != nil {
				return e
			}
			if e = s.recordSchedule(ctx, tx, session, p.ID, session.ChangeReason); e != nil {
				return e
			}
			if e = s.invalidateBookings(ctx, tx, p.FacilityID, session.ID, session.ChangeReason, p.ID, requestID); e != nil {
				return e
			}
			if e = s.event(ctx, tx, p, "frontdesk.schedule.leave_affected", "frontdesk.schedule", session.ID, requestID); e != nil {
				return e
			}
		}
		if e = s.event(ctx, tx, p, "frontdesk.leave.created", "frontdesk.leave", id, requestID); e != nil {
			return e
		}
		out = item
		return nil
	})
	return out, e
}
func (s *Service) RevokeLeave(ctx context.Context, p identityapi.Principal, id string, in ScheduleAction, requestID string) (Leave, error) {
	var out Leave
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := fdLockFacility(ctx, tx, p.FacilityID); e != nil {
			return e
		}
		if !fdUUID.MatchString(id) || !fdText(in.Reason, 10, 1000) {
			return fdInvalid("ID dan alasan pencabutan minimal10 karakter wajib valid.")
		}
		var item Leave
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&item).Error; e != nil {
			return e
		}
		if e := fdVersion(item.Version, in.Version); e != nil {
			return e
		}
		if item.Status != "active" {
			return fdConflict("Cuti telah dicabut.")
		}
		now := s.now()
		reason := strings.TrimSpace(in.Reason)
		item.Status = "revoked"
		item.RevokedBy = &p.ID
		item.RevokedAt = &now
		item.RevokeReason = &reason
		item.Version++
		item.UpdatedAt = now
		if e := tx.Save(&item).Error; e != nil {
			return e
		}
		if e := s.event(ctx, tx, p, "frontdesk.leave.revoked", "frontdesk.leave", id, requestID); e != nil {
			return e
		}
		out = item
		return nil
	})
	return out, e
}
