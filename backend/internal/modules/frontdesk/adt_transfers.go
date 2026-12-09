package frontdesk

import (
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"context"
	"gorm.io/gorm"
	"time"
)

func (s *ADTService) createTransfer(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in ADTTransferInput, req string) (any, error) {
	source, e := s.allocation(tx, p.FacilityID, in.SourceAllocationID)
	if e != nil {
		return nil, e
	}
	ep, e := s.episode(ctx, tx, p, in.ADTContext, true)
	if e != nil {
		return nil, e
	}
	if e = fdVersion(source.Version, in.Version); e != nil {
		return nil, e
	}
	if ep.ID != source.EpisodeID || ep.Kind != "inpatient" || ep.Status != "active" || ep.ClinicalOutcome != "pending" || source.Status != "occupied" {
		return nil, fdConflict("Transfer memerlukan penempatan inap aktif tanpa outcome pulang.")
	}
	if !fdUUID.MatchString(in.TargetDoctorStaffID) || !fdCode.MatchString(in.TargetActionCode) {
		return nil, fdInvalid("Dokter dan kewenangan unit tujuan wajib dipilih.")
	}
	targetBed, e := s.bed(tx, p.FacilityID, in.TargetBedID)
	if e != nil {
		return nil, e
	}
	if targetBed.ID == source.BedID {
		return nil, fdConflict("Bed asal dan tujuan harus berbeda.")
	}
	end := aTime(in.ExpiresAt)
	if !end.After(s.now()) || end.After(s.now().Add(24*time.Hour)) {
		return nil, fdInvalid("Expiry hold transfer wajib di masa depan, maksimal24jam.")
	}
	adm, e := s.admission(tx, p.FacilityID, source.AdmissionID)
	if e != nil {
		return nil, e
	}
	target, e := s.newAllocation(ctx, tx, p, adm, ep, targetBed, s.now(), end, false)
	if e != nil {
		return nil, e
	}
	v := ADTTransfer{ID: wfID(), FacilityID: p.FacilityID, EpisodeID: ep.ID, SourceAllocationID: source.ID, TargetAllocationID: target.ID, TargetDoctorStaffID: in.TargetDoctorStaffID, TargetActionCode: in.TargetActionCode, Status: "pending", Version: 1, SentBy: p.ID, CreatedAt: s.now(), UpdatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	if e = s.usePatient(ctx, tx, p, ep, "transfer-plan:"+v.ID); e != nil {
		return nil, e
	}
	if e = s.record(ctx, tx, p, "allocation", target.ID, target.Version, "transfer_target_reserved", target, in.ADTAction, req); e != nil {
		return nil, e
	}
	if e = s.record(ctx, tx, p, "transfer", v.ID, v.Version, "transfer_planned", v, in.ADTAction, req); e != nil {
		return nil, e
	}
	return map[string]any{"item": v, "source": source, "target": target}, nil
}
func (s *ADTService) receiveTransfer(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ADTPatientAction, req string) (any, error) {
	v, e := s.transfer(tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	ep, e := s.episode(ctx, tx, p, in.ADTContext, true)
	if e != nil {
		return nil, e
	}
	if v.EpisodeID != ep.ID || v.Status != "pending" || ep.Status != "active" || ep.ClinicalOutcome != "pending" {
		return nil, fdConflict("Transfer atau episode tidak lagi dapat diterima.")
	}
	if e = fdVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	if v.SentBy == p.ID {
		return nil, fdForbidden("Penerima transfer harus berbeda dari pengirim.")
	}
	if e = s.actual(in.EffectiveAt); e != nil {
		return nil, e
	}
	at := aTime(in.EffectiveAt)
	source, e := s.allocation(tx, p.FacilityID, v.SourceAllocationID)
	if e != nil {
		return nil, e
	}
	target, e := s.allocation(tx, p.FacilityID, v.TargetAllocationID)
	if e != nil {
		return nil, e
	}
	if source.Status != "occupied" || target.Status != "reserved" || target.ClaimEndAt == nil || !target.ClaimEndAt.After(s.now()) || at.Before(target.ClaimStartAt) || !at.Before(*target.ClaimEndAt) {
		return nil, fdConflict("Sumber berubah atau hold tujuan kedaluwarsa/tidak mencakup waktu aktual.")
	}
	if source.OccupiedAt == nil || !at.After(*source.OccupiedAt) {
		return nil, fdConflict("Waktu transfer harus setelah penempatan asal.")
	}
	oldBed, e := s.bed(tx, p.FacilityID, source.BedID)
	if e != nil {
		return nil, e
	}
	newBed, e := s.bed(tx, p.FacilityID, target.BedID)
	if e != nil {
		return nil, e
	}
	if newBed.State != "ready" || newBed.ReadyAt == nil || at.Before(*newBed.ReadyAt) {
		return nil, fdConflict("Bed tujuan belum siap pada waktu transfer.")
	}
	if _, e = s.resolveBed(ctx, tx, newBed); e != nil {
		return nil, e
	}
	if _, e = s.resolveClass(ctx, tx, p.FacilityID, target.ServiceClassID); e != nil {
		return nil, e
	}
	if e = s.patientFree(ctx, tx, p.FacilityID, ep.OriginalPatientID, at, source.ID); e != nil {
		return nil, e
	}
	ep, e = s.ports.Episodes.TransferEpisode(ctx, tx, p.FacilityID, p.ID, ep.ID, frontdeskapi.EpisodeLocationInput{EpisodePatientContext: in.EpisodePatientContext, ExpectedVersion: in.EpisodeVersion, UnitID: target.UnitID, ServiceClassID: target.ServiceClassID, DoctorStaffID: v.TargetDoctorStaffID, ActionCode: v.TargetActionCode, EffectiveAt: at, Reason: in.Reason, EvidenceRef: in.EvidenceRef}, req)
	if e != nil {
		return nil, e
	}
	source, e = s.closeStay(ctx, tx, p, source, oldBed, at, in.ADTAction, req)
	if e != nil {
		return nil, e
	}
	if e = s.save(tx, &ADTAllocation{}, target.ID, map[string]any{"status": "occupied", "occupied_at": at, "claim_end_at": nil}); e != nil {
		return nil, e
	}
	target, e = s.allocation(tx, p.FacilityID, target.ID)
	if e != nil {
		return nil, e
	}
	if e = s.save(tx, &ADTTransfer{}, v.ID, map[string]any{"status": "received", "received_by": p.ID, "effective_at": at}); e != nil {
		return nil, e
	}
	v, e = s.transfer(tx, p.FacilityID, v.ID)
	if e != nil {
		return nil, e
	}
	if e = s.record(ctx, tx, p, "allocation", target.ID, target.Version, "transfer_target_occupied", target, in.ADTAction, req); e != nil {
		return nil, e
	}
	if e = s.record(ctx, tx, p, "transfer", v.ID, v.Version, "transfer_received", v, in.ADTAction, req); e != nil {
		return nil, e
	}
	return map[string]any{"item": v, "source": source, "target": target, "episode": ep}, nil
}
func (s *ADTService) cancelTransfer(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ADTPatientAction, req string) (any, error) {
	v, e := s.transfer(tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	ep, e := s.episode(ctx, tx, p, in.ADTContext, true)
	if e != nil {
		return nil, e
	}
	if v.EpisodeID != ep.ID || v.Status != "pending" {
		return nil, fdConflict("Transfer tidak lagi pending pada episode ini.")
	}
	if e = fdVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	target, e := s.allocation(tx, p.FacilityID, v.TargetAllocationID)
	if e != nil {
		return nil, e
	}
	status := "cancelled"
	if target.ClaimEndAt != nil && !target.ClaimEndAt.After(s.now()) {
		status = "expired"
	}
	if target.Status == "reserved" {
		target, e = s.releaseHold(ctx, tx, p, target, status, in.ADTAction, req)
		if e != nil {
			return nil, e
		}
	} else if target.Status == "expired" || target.Status == "cancelled" {
		// Explicit hold expiry may precede the transfer acknowledgement. Its
		// history remains terminal while this pending transfer is reconciled.
		status = target.Status
	} else {
		return nil, fdConflict("Hold transfer sudah menjadi penempatan; pembatalan tidak dapat membatalkan kejadian fisik.")
	}
	if e = s.save(tx, &ADTTransfer{}, v.ID, map[string]any{"status": status}); e != nil {
		return nil, e
	}
	v, e = s.transfer(tx, p.FacilityID, v.ID)
	if e != nil {
		return nil, e
	}
	if e = s.usePatient(ctx, tx, p, ep, "transfer-cancel:"+v.ID); e != nil {
		return nil, e
	}
	if e = s.record(ctx, tx, p, "transfer", v.ID, v.Version, "transfer_"+status, v, in.ADTAction, req); e != nil {
		return nil, e
	}
	return map[string]any{"item": v, "target": target}, nil
}
