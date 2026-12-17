package frontdesk

import (
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"strings"
	"time"
)

func epRef(v Episode, patientVersion int64, canonical string) frontdeskapi.EpisodeReference {
	return frontdeskapi.EpisodeReference{ID: v.ID, FacilityID: v.FacilityID, Kind: v.Kind, OriginalPatientID: v.OriginalPatientID, CanonicalPatientID: canonical, PatientVersion: patientVersion, UnitID: v.UnitID, ServiceClassID: v.ServiceClassID, DoctorStaffID: v.DoctorStaffID, DoctorUserID: v.DoctorUserID, ActionCode: v.ActionCode, Status: v.Status, ClinicalOutcome: v.ClinicalOutcome, Version: v.Version, RegisteredAt: v.RegisteredAt, OutcomeAt: v.OutcomeAt, PhysicalExitedAt: v.PhysicalExitedAt}
}
func (s *EpisodeService) LookupEpisode(ctx context.Context, tx *gorm.DB, facility, id string) (frontdeskapi.EpisodeReference, error) {
	var empty frontdeskapi.EpisodeReference
	if !epTx(tx) {
		return empty, fdInvalid("Lookup episode memerlukan transaksi owner aktif.")
	}
	if e := s.configured(); e != nil {
		return empty, e
	}
	v, e := s.episode(ctx, tx, facility, id, false)
	if e != nil {
		return empty, e
	}
	patient, e := s.core.ports.MPIIdentitySnapshots.SnapshotReference(ctx, tx, facility, v.OriginalPatientID)
	if e != nil {
		return empty, e
	}
	return epRef(v, patient.Canonical.Version, patient.Canonical.ID), nil
}
func (s *EpisodeService) ValidateEpisodePatient(ctx context.Context, tx *gorm.DB, facility, id string, in frontdeskapi.EpisodePatientContext) (frontdeskapi.EpisodeReference, error) {
	var empty frontdeskapi.EpisodeReference
	if !epTx(tx) {
		return empty, fdInvalid("Validasi episode memerlukan transaksi owner aktif.")
	}
	v, e := s.episode(ctx, tx, facility, id, false)
	if e != nil {
		return empty, e
	}
	patient, e := s.patient(ctx, tx, facility, v.OriginalPatientID, in)
	if e != nil {
		return empty, e
	}
	return epRef(v, patient.Canonical.Version, patient.Canonical.ID), nil
}
func (s *EpisodeService) hook(ctx context.Context, tx *gorm.DB, facility, actor, id string, in frontdeskapi.EpisodePatientContext, version int64) (Episode, identityapi.Principal, error) {
	var empty Episode
	p := identityapi.Principal{ID: actor, FacilityID: facility, Role: "admin"}
	if !epTx(tx) {
		return empty, p, fdInvalid("Mutasi episode memerlukan transaksi owner aktif.")
	}
	if e := s.actor(ctx, tx, p, false); e != nil {
		return empty, p, e
	}
	v, e := s.episode(ctx, tx, facility, id, true)
	if e != nil {
		return empty, p, e
	}
	if e = fdVersion(v.Version, version); e != nil {
		return empty, p, e
	}
	if _, e = s.patient(ctx, tx, facility, v.OriginalPatientID, in); e != nil {
		return empty, p, e
	}
	return v, p, nil
}
func (s *EpisodeService) location(ctx context.Context, tx *gorm.DB, facility, actor, id string, in frontdeskapi.EpisodeLocationInput, request string, place bool) (frontdeskapi.EpisodeReference, error) {
	var empty frontdeskapi.EpisodeReference
	v, p, e := s.hook(ctx, tx, facility, actor, id, in.EpisodePatientContext, in.ExpectedVersion)
	if e != nil {
		return empty, e
	}
	if v.Kind != "inpatient" || v.ClinicalOutcome != "pending" || place && v.Status != "waiting" || !place && v.Status != "active" {
		return empty, fdConflict("Status episode tidak memungkinkan penempatan atau transfer.")
	}
	if e := epEvidence(in.Reason, in.EvidenceRef); e != nil {
		return empty, e
	}
	if in.EffectiveAt.IsZero() || in.EffectiveAt.After(s.now()) || in.EffectiveAt.Before(v.LocationEffectiveAt) || in.EffectiveAt.Before(v.RegisteredAt) {
		return empty, fdConflict("Waktu lokasi tidak boleh mendahului episode/lokasi terakhir atau di masa depan.")
	}
	unit, e := s.core.ports.ResolveUnit(ctx, tx, facility, in.UnitID)
	if e != nil {
		return empty, e
	}
	doc, e := s.core.ports.ResolveDoctor(ctx, tx, facility, in.DoctorStaffID, in.UnitID, in.ActionCode, s.now(), s.now().Add(time.Microsecond))
	if e != nil {
		return empty, e
	}
	if !fdUUID.MatchString(doc.UserID) {
		return empty, fdConflict("Dokter tujuan harus tertaut akun aktif.")
	}
	if !fdUUID.MatchString(in.ServiceClassID) || s.ports.ResolveClass == nil {
		return empty, fdConflict("Kelas layanan dan resolver owner wajib tersedia.")
	}
	classSnapshot, e := s.ports.ResolveClass(ctx, tx, facility, in.ServiceClassID)
	if e != nil {
		return empty, e
	}
	var class struct {
		Name string `json:"name"`
	}
	if e = json.Unmarshal(classSnapshot, &class); e != nil {
		return empty, e
	}
	action := "transferred"
	if place {
		action = "placed"
	}
	at := in.EffectiveAt.UTC().Truncate(time.Microsecond)
	if e := s.save(ctx, tx, p, &v, map[string]any{"status": "active", "unit_id": unit.ID, "service_class_id": in.ServiceClassID, "service_class_name": class.Name, "doctor_staff_id": doc.ID, "doctor_user_id": doc.UserID, "action_code": in.ActionCode, "location_effective_at": at}, action, in.Reason, in.EvidenceRef, request); e != nil {
		return empty, e
	}
	return s.LookupEpisode(ctx, tx, facility, id)
}
func (s *EpisodeService) PlaceEpisode(ctx context.Context, tx *gorm.DB, facility, actor, id string, in frontdeskapi.EpisodeLocationInput, request string) (frontdeskapi.EpisodeReference, error) {
	return s.location(ctx, tx, facility, actor, id, in, request, true)
}
func (s *EpisodeService) TransferEpisode(ctx context.Context, tx *gorm.DB, facility, actor, id string, in frontdeskapi.EpisodeLocationInput, request string) (frontdeskapi.EpisodeReference, error) {
	return s.location(ctx, tx, facility, actor, id, in, request, false)
}
func (s *EpisodeService) ExitEpisode(ctx context.Context, tx *gorm.DB, facility, actor, id string, in frontdeskapi.EpisodeExitInput, request string) (frontdeskapi.EpisodeReference, error) {
	var empty frontdeskapi.EpisodeReference
	v, p, e := s.hook(ctx, tx, facility, actor, id, in.EpisodePatientContext, in.ExpectedVersion)
	if e != nil {
		return empty, e
	}
	if e := epEvidence(in.Reason, in.EvidenceRef); e != nil {
		return empty, e
	}
	if (v.Status != "active" && v.Status != "waiting") || v.ClinicalOutcome == "pending" || v.OutcomeAt == nil {
		return empty, fdConflict("Keluar fisik memerlukan keputusan klinis final; tagihan tidak menjadi prasyarat.")
	}
	if in.EffectiveAt.IsZero() || in.EffectiveAt.After(s.now()) || in.EffectiveAt.Before(*v.OutcomeAt) || in.EffectiveAt.Before(v.LocationEffectiveAt) {
		return empty, fdConflict("Waktu keluar fisik wajib sesudah outcome/lokasi terakhir dan bukan masa depan.")
	}
	at := in.EffectiveAt.UTC().Truncate(time.Microsecond)
	if e := s.save(ctx, tx, p, &v, map[string]any{"status": "exited", "physical_exited_at": at}, "physical_exit", in.Reason, in.EvidenceRef, request); e != nil {
		return empty, e
	}
	return s.LookupEpisode(ctx, tx, facility, id)
}
func episodeClinicalReference(v Episode) frontdeskapi.EncounterReference {
	return frontdeskapi.EncounterReference{ID: v.ID, EncounterKind: v.Kind, FacilityID: v.FacilityID, OriginalPatientID: v.OriginalPatientID, CanonicalPatientID: v.CanonicalPatientID, UnitID: v.UnitID, DoctorStaffID: v.DoctorStaffID, DoctorUserID: v.DoctorUserID, ActionCode: v.ActionCode, AdministrativeStatus: v.AdministrativeStatus, Version: v.Version, RegisteredAt: v.RegisteredAt}
}
func (s *EpisodeService) clinical(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in EpisodeAction, document, purpose, destination string, occurred time.Time, request string) (Episode, error) {
	if purpose == "admitted" {
		destination = strings.ToLower(destination)
	}
	v, e := s.episode(ctx, tx, p.FacilityID, id, true)
	if e != nil {
		return v, e
	}
	if e = fdVersion(v.Version, in.Version); e != nil {
		return v, e
	}
	if v.Status != "active" && v.Status != "waiting" || v.ClinicalOutcome != "pending" {
		return v, fdConflict("Episode telah mempunyai outcome atau tidak lagi aktif.")
	}
	nurse := false
	if e = s.doctor(ctx, tx, p, v); e != nil {
		if purpose != "triage" || !s.triageNurse(p, v) || s.ports.LookupNurseTriageProof == nil {
			return v, e
		}
		nurse = true
	}
	if _, e = s.patient(ctx, tx, p.FacilityID, v.OriginalPatientID, in.EpisodePatientContext); e != nil {
		return v, e
	}
	if !fdUUID.MatchString(document) || (!nurse && s.ports.LookupClinicalProof == nil) {
		return v, fdConflict("Dokumen final dan resolver klinis wajib tersedia.")
	}
	if purpose == "triage" && v.Kind != "emergency" {
		return v, fdConflict("Triase hanya untuk episode IGD.")
	}
	if purpose != "triage" && (occurred.IsZero() || occurred.After(s.now()) || occurred.Before(v.LocationEffectiveAt)) {
		return v, fdInvalid("Waktu outcome wajib sesuai urutan episode aktual.")
	}
	if purpose == "referred" && !fdText(destination, 8, 500) {
		return v, fdInvalid("Rujukan memerlukan referensi tujuan.")
	}
	if purpose == "admitted" {
		if v.Kind != "emergency" || !fdUUID.MatchString(destination) {
			return v, fdInvalid("Disposition admitted memerlukan episode IGD dan ID episode inap tujuan.")
		}
		child, e := s.episode(ctx, tx, p.FacilityID, destination, false)
		if e != nil {
			return v, e
		}
		if child.Kind != "inpatient" || child.Status != "active" || child.ParentEncounterID == nil || *child.ParentEncounterID != v.ID || occurred.Before(child.RegisteredAt) {
			return v, fdConflict("Tujuan admitted harus episode inap aktif yang berasal dari IGD ini.")
		}
		ids, e := s.core.ports.MPIReferenceGroups.ResolveReferenceIDs(ctx, tx, p.FacilityID, v.OriginalPatientID)
		if e != nil {
			return v, e
		}
		same := false
		for _, id := range ids {
			if id == child.OriginalPatientID || id == child.CanonicalPatientID {
				same = true
			}
		}
		if !same {
			return v, fdConflict("Pasien tujuan admitted berbeda dari episode IGD.")
		}
		if s.ports.HasActivePlacement == nil {
			return v, fdConflict("Bukti penempatan inap belum tersedia.")
		}
		placed, e := s.ports.HasActivePlacement(ctx, tx, p.FacilityID, child.ID)
		if e != nil {
			return v, e
		}
		if !placed {
			return v, fdConflict("Tujuan admitted belum mempunyai penempatan bed aktif.")
		}
	}
	var proof frontdeskapi.EpisodeClinicalReference
	if nurse {
		proof, e = s.ports.LookupNurseTriageProof(ctx, tx, p.FacilityID, p.ID, v.ID, document)
	} else {
		proof, e = s.ports.LookupClinicalProof(ctx, tx, p.FacilityID, p.ID, frontdeskapi.EpisodeClinicalProofInput{EncounterID: v.ID, EpisodePatientContext: in.EpisodePatientContext, EncounterVersion: v.Version, DocumentID: strings.ToLower(document), Purpose: purpose, OccurredAt: occurred})
	}
	if e != nil {
		return v, e
	}
	if !strings.EqualFold(proof.DocumentID, document) || proof.Status != "final" || len(proof.SHA256) != 64 {
		return v, fdConflict("Bukti final klinis tidak cocok dengan sumber.")
	}
	if purpose == "triage" && (proof.ProtocolDocumentID == "" || len(proof.ProtocolHash) != 64 || proof.LevelCode == "") {
		return v, fdConflict("Triase final harus memiliki bukti protokol terbit dan kategori dari RME.")
	}
	if purpose == "referred" && proof.DestinationRef != destination || purpose == "admitted" && !strings.EqualFold(proof.DestinationRef, destination) {
		return v, fdConflict("Tujuan layanan berbeda dari bukti final RME.")
	}
	if e := tx.Create(&EpisodeClinicalReceipt{ID: wfID(), FacilityID: p.FacilityID, EpisodeID: v.ID, Kind: purpose, Reference: proof, ActorID: p.ID, CreatedAt: s.now()}).Error; e != nil {
		return v, e
	}
	updates := map[string]any{}
	action := "triage_attached"
	if purpose != "triage" {
		at := occurred.UTC().Truncate(time.Microsecond)
		updates["clinical_outcome"] = purpose
		updates["outcome_document_id"] = document
		updates["outcome_at"] = at
		updates["destination_ref"] = destination
		action = "outcome_recorded"
	}
	e = s.save(ctx, tx, p, &v, updates, action, in.Reason, in.EvidenceRef, request)
	return v, e
}
