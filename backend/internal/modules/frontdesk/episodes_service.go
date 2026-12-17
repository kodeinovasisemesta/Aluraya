package frontdesk

import (
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/outbox"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

func epTx(tx *gorm.DB) bool {
	if tx == nil || tx.Statement == nil {
		return false
	}
	_, ok := tx.Statement.ConnPool.(gorm.TxCommitter)
	return ok
}

// EpisodeLockFacility is shared by Episodes and bed ADT before any MPI or row lock.
func EpisodeLockFacility(ctx context.Context, tx *gorm.DB, facility string) error {
	if !epTx(tx) || !fdUUID.MatchString(facility) {
		return fdInvalid("Transaksi dan fasilitas episode wajib sah.")
	}
	for _, prefix := range []string{"emr:", "pharmacy-dispensing:", "supply:", "diagnostics:", "revenue-billing:", "revenue-claims:", "frontdesk:", "adt:"} {
		if e := tx.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", prefix+strings.ToLower(facility)).Error; e != nil {
			return e
		}
	}
	return nil
}
func epJSON(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
func epOptional(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}
func epEvidence(reason, evidence string) error {
	if wfReason(reason) != nil || !fdText(evidence, 8, 500) || strings.ContainsAny(evidence, "\x00\r\n") {
		return fdInvalid("Alasan10–1000 dan referensi bukti8–500 karakter wajib sah.")
	}
	return nil
}
func (s *EpisodeService) configured() error {
	if s.core == nil || s.core.ports.ResolveDoctor == nil || s.core.ports.ResolveUnit == nil || s.core.ports.MPIResolver == nil || s.core.ports.MPIIdentitySnapshots == nil || s.core.ports.MPIReferenceGroups == nil || s.core.ports.MPIReferences == nil {
		return fdConflict("Kontrak owner episode belum dikonfigurasi.")
	}
	return nil
}
func (s *EpisodeService) actor(ctx context.Context, tx *gorm.DB, p identityapi.Principal, clinical bool) error {
	u, e := identityapi.LookupUser(ctx, tx, p.FacilityID, p.ID)
	if e != nil || !u.Active || u.Role != p.Role {
		return fdForbidden("Akun petugas tidak lagi aktif atau berwenang.")
	}
	if clinical {
		if u.Role != "admin" && u.Role != "clinician" {
			return fdForbidden("Tindakan klinis memerlukan dokter berwenang.")
		}
	} else if u.Role != "admin" {
		return fdForbidden("Tindakan administratif episode memerlukan petugas berwenang.")
	}
	return nil
}
func (s *EpisodeService) episode(ctx context.Context, tx *gorm.DB, facility, id string, lock bool) (Episode, error) {
	var v Episode
	if !fdUUID.MatchString(id) {
		return v, fdInvalid("ID episode wajib UUID.")
	}
	q := tx.WithContext(ctx).Where("facility_id=? AND id=?", facility, strings.ToLower(id))
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	e := q.Take(&v).Error
	return v, e
}
func (s *EpisodeService) patient(ctx context.Context, tx *gorm.DB, facility, original string, in frontdeskapi.EpisodePatientContext) (mpiapi.IdentitySnapshot, error) {
	var empty mpiapi.IdentitySnapshot
	if e := s.configured(); e != nil {
		return empty, e
	}
	if !in.IdentityConfirmed || !fdUUID.MatchString(in.PatientID) || in.PatientVersion < 1 {
		return empty, fdInvalid("Konfirmasi identitas dan versi pasien wajib sah.")
	}
	v, e := s.core.ports.MPIIdentitySnapshots.SnapshotReference(ctx, tx, facility, original)
	if e != nil {
		return empty, e
	}
	if (!strings.EqualFold(in.PatientID, original) && !strings.EqualFold(in.PatientID, v.Canonical.ID)) || in.PatientVersion != v.Canonical.Version {
		return empty, fdConflict("Pasien berbeda atau identitas telah berubah; muat ulang konteks.")
	}
	return v, nil
}
func (s *EpisodeService) doctor(ctx context.Context, tx *gorm.DB, p identityapi.Principal, v Episode) error {
	if v.DoctorUserID != p.ID {
		return fdForbidden("Hanya dokter penanggung jawab saat ini dapat mencatat fakta klinis episode.")
	}
	d, e := s.core.ports.ResolveDoctor(ctx, tx, p.FacilityID, v.DoctorStaffID, v.UnitID, v.ActionCode, s.now(), s.now().Add(time.Microsecond))
	if e != nil || d.UserID != p.ID {
		return fdForbidden("Relasi, assignment, credential atau privilege dokter tidak lagi berlaku.")
	}
	return nil
}

type episodeRequest workflowRequest

func (episodeRequest) TableName() string { return "frontdesk.episode_requests" }
func (s *EpisodeService) operation(ctx context.Context, p identityapi.Principal, operation string, in EpisodeAction, payload any, clinical bool, validate func(*gorm.DB) error, fn func(*gorm.DB) (any, error)) (json.RawMessage, bool, error) {
	if e := s.configured(); e != nil {
		return nil, false, e
	}
	if !fdUUID.MatchString(in.IdempotencyKey) || !fdUUID.MatchString(p.ID) || !fdUUID.MatchString(p.FacilityID) {
		return nil, false, fdInvalid("Key idempotensi dan aktor wajib UUID.")
	}
	if e := epEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, false, e
	}
	b, e := json.Marshal(payload)
	if e != nil {
		return nil, false, e
	}
	h := sha256.Sum256(b)
	hash := hex.EncodeToString(h[:])
	var data json.RawMessage
	replay := false
	e = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := EpisodeLockFacility(ctx, tx, p.FacilityID); e != nil {
			return e
		}
		if e := s.actor(ctx, tx, p, clinical); e != nil {
			return e
		}
		if validate != nil {
			if e := validate(tx); e != nil {
				return e
			}
		}
		var previous episodeRequest
		e := tx.Where("facility_id=? AND actor_id=? AND operation=? AND request_key=?", p.FacilityID, p.ID, operation, in.IdempotencyKey).Take(&previous).Error
		if e == nil {
			if previous.PayloadHash != hash {
				return fdConflict("Key idempotensi sudah dipakai dengan sumber berbeda.")
			}
			data = previous.Result
			replay = true
			return nil
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		value, e := fn(tx)
		if e != nil {
			return e
		}
		data, e = json.Marshal(value)
		if e != nil {
			return e
		}
		return tx.Create(&episodeRequest{FacilityID: p.FacilityID, ActorID: p.ID, Operation: operation, RequestKey: in.IdempotencyKey, PayloadHash: hash, Result: data, HTTPStatus: 201, CreatedAt: s.now()}).Error
	})
	return data, replay, e
}
func (s *EpisodeService) record(ctx context.Context, tx *gorm.DB, p identityapi.Principal, v Episode, action, reason, evidence, request string) error {
	if e := tx.Create(&EpisodeHistory{ID: wfID(), FacilityID: v.FacilityID, EpisodeID: v.ID, Version: v.Version, Action: action, Snapshot: epJSON(v), Reason: reason, EvidenceRef: evidence, ActorID: p.ID, OccurredAt: s.now()}).Error; e != nil {
		return e
	}
	if e := audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "frontdesk.episode." + action, ObjectType: "frontdesk_episode", ObjectID: v.ID, Outcome: "success", RequestID: request}); e != nil {
		return e
	}
	_, e := outbox.Enqueue(ctx, tx, outbox.Input{FacilityID: v.FacilityID, Kind: "frontdesk.episode." + strings.ReplaceAll(action, "-", "_") + ".v1", SourceKey: v.ID + ":" + action + ":" + stringVersion(v.Version), Payload: epJSON(map[string]any{"episode_id": v.ID, "kind": v.Kind, "status": v.Status, "version": v.Version})})
	return e
}
func stringVersion(v int64) string { b, _ := json.Marshal(v); return string(b) }
func (s *EpisodeService) save(ctx context.Context, tx *gorm.DB, p identityapi.Principal, v *Episode, updates map[string]any, action, reason, evidence, request string) error {
	version := v.Version
	updates["version"] = version + 1
	updates["updated_by"] = p.ID
	updates["updated_at"] = s.now()
	r := tx.Model(&Episode{}).Where("facility_id=? AND id=? AND version=?", p.FacilityID, v.ID, version).Updates(updates)
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return fdConflict("Versi episode telah berubah.")
	}
	if e := tx.Model(&Encounter{}).Where("facility_id=? AND id=?", p.FacilityID, v.ID).Updates(map[string]any{"version": version + 1, "updated_by": p.ID, "updated_at": s.now(), "administrative_status": func() string {
		if a, ok := updates["administrative_status"].(string); ok {
			return a
		}
		return v.AdministrativeStatus
	}()}).Error; e != nil {
		return e
	}
	if e := tx.Where("facility_id=? AND id=?", p.FacilityID, v.ID).Take(v).Error; e != nil {
		return e
	}
	if e := s.core.ports.MPIReferences.RecordReferenceUse(ctx, tx, p.FacilityID, v.OriginalPatientID, "frontdesk", "episode:"+v.ID+":"+stringVersion(v.Version)); e != nil {
		return e
	}
	return s.record(ctx, tx, p, *v, action, reason, evidence, request)
}
func (s *EpisodeService) create(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in EpisodeInput, request string) (Episode, error) {
	var empty Episode
	if in.Kind != "emergency" && in.Kind != "inpatient" || !fdUUID.MatchString(in.UnitID) || !fdUUID.MatchString(in.DoctorStaffID) || !fdCode.MatchString(in.ActionCode) || in.RegisteredAt.IsZero() || in.RegisteredAt.After(s.now()) {
		return empty, fdInvalid("Jenis, unit, dokter, tindakan dan waktu registrasi aktual wajib sah.")
	}
	unit, e := s.core.ports.ResolveUnit(ctx, tx, p.FacilityID, in.UnitID)
	if e != nil {
		return empty, e
	}
	doctor, e := s.core.ports.ResolveDoctor(ctx, tx, p.FacilityID, in.DoctorStaffID, in.UnitID, in.ActionCode, s.now(), s.now().Add(time.Microsecond))
	if e != nil {
		return empty, e
	}
	if !fdUUID.MatchString(doctor.UserID) {
		return empty, fdConflict("Dokter harus tertaut akun aktif.")
	}
	patient, e := s.patient(ctx, tx, p.FacilityID, in.PatientID, in.EpisodePatientContext)
	if e != nil {
		return empty, e
	}
	ids, e := s.core.ports.MPIReferenceGroups.ResolveReferenceIDs(ctx, tx, p.FacilityID, in.PatientID)
	if e != nil {
		return empty, e
	}
	if in.ParentVersion != nil && (in.ParentEncounterID == nil || in.Kind != "inpatient" || *in.ParentVersion < 1) {
		return empty, fdInvalid("Versi episode asal hanya berlaku untuk permintaan rawat inap dari IGD.")
	}
	var emergencyParent string
	if in.ParentEncounterID != nil {
		if !fdUUID.MatchString(*in.ParentEncounterID) {
			return empty, fdInvalid("Sumber episode wajib UUID.")
		}
		parent, e := s.core.LookupEncounter(ctx, tx, p.FacilityID, *in.ParentEncounterID)
		if e != nil {
			return empty, e
		}
		same := false
		for _, id := range ids {
			if id == parent.OriginalPatientID || id == parent.CanonicalPatientID {
				same = true
			}
		}
		if !same {
			return empty, fdConflict("Sumber kunjungan milik pasien berbeda.")
		}
		if in.ParentVersion != nil {
			if parent.EncounterKind != "emergency" {
				return empty, fdInvalid("Kunjungan asal harus berupa episode IGD.")
			}
			if e := fdVersion(parent.Version, *in.ParentVersion); e != nil {
				return empty, e
			}
		}
		if in.Kind == "inpatient" && parent.EncounterKind == "emergency" {
			emergencyParent = parent.ID
			origin, e := s.episode(ctx, tx, p.FacilityID, parent.ID, false)
			if e != nil {
				return empty, e
			}
			if origin.Status != "active" || origin.ClinicalOutcome != "pending" {
				return empty, fdConflict("Episode IGD sudah memiliki hasil akhir atau sudah ditutup. Muat ulang episode asal.")
			}
		}
		if in.RegisteredAt.Before(parent.RegisteredAt) {
			return empty, fdConflict("Admission tidak boleh mendahului kunjungan sumber.")
		}
	}
	if in.Kind == "inpatient" {
		var n int64
		if e := tx.Model(&Episode{}).Where("facility_id=? AND kind='inpatient' AND status IN('waiting','active') AND (original_patient_id IN ? OR canonical_patient_id IN ?)", p.FacilityID, ids, ids).Count(&n).Error; e != nil {
			return empty, e
		}
		if n > 0 {
			return empty, fdConflict("Pasien/alias telah memiliki admission rawat inap yang belum keluar.")
		}
	}
	id := wfID()
	if e := s.core.ports.MPIReferences.RecordReferenceUse(ctx, tx, p.FacilityID, patient.Original.ID, "frontdesk", "episode:"+id+":1"); e != nil {
		return empty, e
	}
	now := s.now()
	at := in.RegisteredAt.UTC().Truncate(time.Microsecond)
	coverage, e := s.registrationCoverage(ctx, tx, p.FacilityID, emergencyParent, in.Coverage, at)
	if e != nil {
		return empty, e
	}
	ref, e := coverageReference(coverage)
	if e != nil {
		return empty, e
	}
	registrationName := "IGD tanpa jadwal"
	if in.Kind == "inpatient" {
		registrationName = "Admission rawat inap"
	}
	registrationSnapshot := map[string]any{"source_kind": in.Kind, "name": registrationName, "unit_id": unit.ID, "unit_snapshot": unit, "doctor_staff_id": doctor.ID, "doctor_snapshot": doctor, "action_code": in.ActionCode}
	enc := Encounter{ID: id, EncounterKind: in.Kind, FacilityID: p.FacilityID, OriginalPatientID: patient.Original.ID, CanonicalPatientID: patient.Canonical.ID, UnitID: unit.ID, DoctorStaffID: doctor.ID, ServiceDate: wfDate(at), PatientSnapshot: epJSON(patient), ScheduleSnapshot: epJSON(registrationSnapshot), CoverageSnapshot: coverage, Referral: Referral{Kind: "self"}, Verification: Verification{Status: "pending", Source: "acute_registration", AdapterStatus: "not_configured"}, AdministrativeStatus: "registered", ClinicalStatus: "not_documented", FinancialStatus: "not_invoiced", Version: 1, RegisteredBy: p.ID, UpdatedBy: p.ID, RegisteredAt: at, UpdatedAt: now}
	if e := tx.Omit("booking_id", "schedule_id").Create(&enc).Error; e != nil {
		return empty, e
	}
	status := "active"
	if in.Kind == "inpatient" {
		status = "waiting"
	}
	v := Episode{ID: id, FacilityID: p.FacilityID, Kind: in.Kind, ParentEncounterID: in.ParentEncounterID, ServiceClassID: ref.ServiceClassID, ServiceClassName: ref.ServiceClassName, OriginalPatientID: patient.Original.ID, CanonicalPatientID: patient.Canonical.ID, PatientSnapshot: epJSON(patient), UnitID: unit.ID, DoctorStaffID: doctor.ID, DoctorUserID: doctor.UserID, ActionCode: in.ActionCode, DoctorSnapshot: epJSON(doctor), Status: status, ClinicalOutcome: "pending", AdministrativeStatus: "registered", LocationEffectiveAt: at, Version: 1, RegisteredAt: at, CreatedBy: p.ID, UpdatedBy: p.ID, CreatedAt: now, UpdatedAt: now}
	if e := tx.Create(&v).Error; e != nil {
		return empty, e
	}
	if e := tx.Where("facility_id=? AND id=?", p.FacilityID, v.ID).Take(&v).Error; e != nil {
		return empty, e
	}
	return v, s.record(ctx, tx, p, v, "registered", in.Reason, in.EvidenceRef, request)
}
