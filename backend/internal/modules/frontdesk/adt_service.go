package frontdesk

import (
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/outbox"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

func aJSON(v any) json.RawMessage  { b, _ := json.Marshal(v); return b }
func aTime(at time.Time) time.Time { return at.UTC().Truncate(time.Microsecond) }
func aEvidence(in ADTAction) error {
	if e := wfReason(in.Reason); e != nil {
		return e
	}
	if !fdText(in.EvidenceRef, 8, 500) || strings.ContainsAny(in.EvidenceRef, "\x00\r\n") {
		return fdInvalid("Referensi bukti ADT 8–500 karakter wajib sah.")
	}
	return nil
}
func aTx(tx *gorm.DB) bool {
	if tx == nil || tx.Statement == nil {
		return false
	}
	_, ok := tx.Statement.ConnPool.(gorm.TxCommitter)
	return ok
}
func (s *ADTService) lock(ctx context.Context, tx *gorm.DB, p identityapi.Principal) error {
	if !aTx(tx) || !fdUUID.MatchString(p.ID) || !fdUUID.MatchString(p.FacilityID) {
		return fdInvalid("Transaksi owner dan identitas petugas ADT wajib sah.")
	}
	for _, prefix := range []string{"emr:", "pharmacy-dispensing:", "supply:", "diagnostics:", "revenue-billing:", "revenue-claims:", "frontdesk:", "adt:"} {
		if e := tx.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", prefix+strings.ToLower(p.FacilityID)).Error; e != nil {
			return e
		}
	}
	u, e := identityapi.LookupUser(ctx, tx, p.FacilityID, p.ID)
	if e != nil || !u.Active || u.Role != "admin" {
		return fdForbidden("Tindakan ADT memerlukan petugas administrator aktif dan berwenang.")
	}
	return nil
}
func (s *ADTService) operation(ctx context.Context, p identityapi.Principal, op string, in ADTAction, input any, guard func(*gorm.DB) error, fn func(*gorm.DB) (any, error)) (json.RawMessage, bool, error) {
	if !wfKey(in.IdempotencyKey) {
		return nil, false, fdInvalid("Key idempotensi stabil 8–128 karakter wajib diisi.")
	}
	if e := aEvidence(in); e != nil {
		return nil, false, e
	}
	sum := sha256.Sum256(aJSON(input))
	hash := hex.EncodeToString(sum[:])
	var raw json.RawMessage
	replay := false
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := s.lock(ctx, tx, p); e != nil {
			return e
		}
		if guard != nil {
			if e := guard(tx); e != nil {
				return e
			}
		}
		var old adtRequest
		e := tx.Where("facility_id=? AND actor_id=? AND operation=? AND request_key=?", p.FacilityID, p.ID, op, in.IdempotencyKey).Take(&old).Error
		if e == nil {
			if old.PayloadHash != hash {
				return fdConflict("Key ADT telah digunakan dengan isi berbeda.")
			}
			raw = old.Result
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
		raw = aJSON(value)
		return tx.Create(&adtRequest{FacilityID: p.FacilityID, ActorID: p.ID, Operation: op, RequestKey: in.IdempotencyKey, PayloadHash: hash, Result: raw, CreatedAt: s.now()}).Error
	})
	return raw, replay, e
}
func (s *ADTService) record(ctx context.Context, tx *gorm.DB, p identityapi.Principal, kind, id string, version int64, action string, item any, in ADTAction, request string) error {
	if e := tx.Create(&ADTHistory{ID: wfID(), FacilityID: p.FacilityID, ObjectType: kind, ObjectID: id, Version: version, Action: action, Snapshot: aJSON(map[string]any{"item": item, "reason": in.Reason, "evidence_ref": in.EvidenceRef}), ActorID: p.ID, OccurredAt: s.now()}).Error; e != nil {
		return e
	}
	if e := audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "frontdesk.adt." + action, ObjectType: "adt_" + kind, ObjectID: id, RequestID: request, Outcome: "success"}); e != nil {
		return e
	}
	_, e := outbox.Enqueue(ctx, tx, outbox.Input{FacilityID: p.FacilityID, Kind: "frontdesk.adt." + action + ".v1", SourceKey: id + ":" + fmt.Sprint(version), Payload: aJSON(map[string]any{"object_type": kind, "object_id": id, "version": version, "external_publication_verified": false})})
	if e == nil && kind == "allocation" {
		if allocation, ok := item.(ADTAllocation); ok {
			return s.allocationCapacityEvent(ctx, tx, allocation)
		}
	}
	return e
}
func (s *ADTService) allocationCapacityEvent(ctx context.Context, tx *gorm.DB, v ADTAllocation) error {
	var bed ADTBed
	if e := tx.Where("facility_id=? AND id=?", v.FacilityID, v.BedID).Take(&bed).Error; e != nil {
		return e
	}
	row, e := s.boardItem(ctx, tx, bed)
	if e != nil {
		return e
	}
	_, e = outbox.Enqueue(ctx, tx, outbox.Input{FacilityID: v.FacilityID, Kind: "frontdesk.adt.capacity.changed.v1", SourceKey: "allocation:" + v.ID + ":" + fmt.Sprint(v.Version), Payload: aJSON(map[string]any{"bed_id": bed.ID, "unit_id": bed.UnitID, "availability": row.Availability, "external_publication_verified": false})})
	return e
}
func (s *ADTService) capacityEvent(ctx context.Context, tx *gorm.DB, bed ADTBed) error {
	_, e := outbox.Enqueue(ctx, tx, outbox.Input{FacilityID: bed.FacilityID, Kind: "frontdesk.adt.capacity.changed.v1", SourceKey: bed.ID + ":" + fmt.Sprint(bed.Version), Payload: aJSON(map[string]any{"bed_id": bed.ID, "state": bed.State, "external_publication_verified": false})})
	return e
}
func (s *ADTService) episode(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in ADTContext, version bool) (frontdeskapi.EpisodeReference, error) {
	var v frontdeskapi.EpisodeReference
	if s.ports.Episodes == nil || !fdUUID.MatchString(in.EpisodeID) {
		return v, fdInvalid("Konteks episode ADT belum tersedia.")
	}
	v, e := s.ports.Episodes.ValidateEpisodePatient(ctx, tx, p.FacilityID, in.EpisodeID, in.EpisodePatientContext)
	if e != nil {
		return v, e
	}
	if version {
		e = fdVersion(v.Version, in.EpisodeVersion)
	}
	return v, e
}
func (s *ADTService) guard(ctx context.Context, p identityapi.Principal, in ADTContext) func(*gorm.DB) error {
	return func(tx *gorm.DB) error { _, e := s.episode(ctx, tx, p, in, false); return e }
}
func (s *ADTService) usePatient(ctx context.Context, tx *gorm.DB, p identityapi.Principal, v frontdeskapi.EpisodeReference, key string) error {
	if s.ports.MPIReferences == nil {
		return fdInvalid("Owner reference-use MPI ADT belum tersedia.")
	}
	return s.ports.MPIReferences.RecordReferenceUse(ctx, tx, p.FacilityID, v.OriginalPatientID, "frontdesk.adt", key)
}
func (s *ADTService) actual(at time.Time) error {
	if at.IsZero() || at.After(s.now().Add(time.Second)) {
		return fdInvalid("Waktu aktual wajib sah dan tidak boleh di masa depan.")
	}
	return nil
}
func (s *ADTService) bed(tx *gorm.DB, fac, id string) (ADTBed, error) {
	var v ADTBed
	if !fdUUID.MatchString(id) {
		return v, fdInvalid("ID bed operasional wajib UUID.")
	}
	e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", fac, id).Take(&v).Error
	return v, e
}
func (s *ADTService) admission(tx *gorm.DB, fac, id string) (ADTAdmission, error) {
	var v ADTAdmission
	if !fdUUID.MatchString(id) {
		return v, fdInvalid("ID admisi wajib UUID.")
	}
	e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", fac, id).Take(&v).Error
	return v, e
}
func (s *ADTService) allocation(tx *gorm.DB, fac, id string) (ADTAllocation, error) {
	var v ADTAllocation
	if !fdUUID.MatchString(id) {
		return v, fdInvalid("ID alokasi wajib UUID.")
	}
	e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", fac, id).Take(&v).Error
	return v, e
}
func (s *ADTService) transfer(tx *gorm.DB, fac, id string) (ADTTransfer, error) {
	var v ADTTransfer
	if !fdUUID.MatchString(id) {
		return v, fdInvalid("ID transfer wajib UUID.")
	}
	e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", fac, id).Take(&v).Error
	return v, e
}
func (s *ADTService) policy(tx *gorm.DB, fac, id string) (ADTRoomPolicy, error) {
	var v ADTRoomPolicy
	if !fdUUID.MatchString(id) {
		return v, fdInvalid("ID kebijakan wajib UUID.")
	}
	e := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=?", fac, id).Take(&v).Error
	return v, e
}
func (s *ADTService) resolveBed(ctx context.Context, tx *gorm.DB, v ADTBed) (frontdeskapi.ADTBedReference, error) {
	if s.ports.ResolveBed == nil {
		return frontdeskapi.ADTBedReference{}, fdInvalid("Owner Master bed belum dikonfigurasi.")
	}
	r, e := s.ports.ResolveBed(ctx, tx, v.FacilityID, v.BedID)
	if e != nil {
		return r, fdConflict("Bed/room/unit Master tidak lagi aktif pada fasilitas ini.")
	}
	if r.BedID != v.BedID || r.RoomID != v.RoomID || r.UnitID != v.UnitID {
		return r, fdConflict("Lineage Master bed berubah; rekonsiliasi pemetaan diperlukan.")
	}
	return r, nil
}
func (s *ADTService) resolveClass(ctx context.Context, tx *gorm.DB, fac, id string) (frontdeskapi.ADTClassReference, error) {
	if s.ports.ResolveClass == nil || !fdUUID.MatchString(id) {
		return frontdeskapi.ADTClassReference{}, fdInvalid("Kelas layanan aktif wajib dipilih.")
	}
	r, e := s.ports.ResolveClass(ctx, tx, fac, id)
	if e != nil {
		return r, fdConflict("Kelas layanan tidak aktif pada fasilitas ini.")
	}
	if r.ID != id {
		return r, fdConflict("Sumber kelas layanan tidak cocok.")
	}
	return r, nil
}
func (s *ADTService) bedFree(tx *gorm.DB, bed ADTBed, at time.Time) error {
	if bed.State != "ready" || bed.ReadyAt == nil || at.Before(*bed.ReadyAt) {
		return fdConflict("Bed belum siap atau waktu penempatan mendahului inspeksi terakhir.")
	}
	var n int64
	e := tx.Model(&ADTAllocation{}).Where("facility_id=? AND bed_id=? AND claim_start_at<=? AND (claim_end_at IS NULL OR claim_end_at>?)", bed.FacilityID, bed.ID, at, at).Count(&n).Error
	if e != nil {
		return e
	}
	if n > 0 {
		return fdConflict("Bed telah dipesan atau ditempati pada interval tersebut.")
	}
	return nil
}
func (s *ADTService) patientFree(ctx context.Context, tx *gorm.DB, fac, patient string, start time.Time, except string) error {
	if s.ports.MPIReferenceGroups == nil {
		return fdInvalid("Resolver kelompok pasien ADT belum tersedia.")
	}
	ids, e := s.ports.MPIReferenceGroups.ResolveReferenceIDs(ctx, tx, fac, patient)
	if e != nil {
		return e
	}
	var n int64
	q := tx.Model(&ADTAllocation{}).Where("facility_id=? AND occupied_at IS NOT NULL AND (original_patient_id IN ? OR canonical_patient_id IN ?) AND (exited_at IS NULL OR exited_at>?)", fac, ids, ids, start)
	if except != "" {
		q = q.Where("id<>?", except)
	}
	if e = q.Count(&n).Error; e != nil {
		return e
	}
	if n > 0 {
		return fdConflict("Kelompok identitas pasien mempunyai interval penempatan lain yang bertumpang tindih.")
	}
	return nil
}
func (s *ADTService) readAllocation(v ADTAllocation) ADTAllocation {
	v.EffectiveStatus = v.Status
	if v.Status == "reserved" && v.ClaimEndAt != nil && !v.ClaimEndAt.After(s.now()) {
		v.EffectiveStatus = "expired"
	}
	return v
}
func (s *ADTService) save(tx *gorm.DB, model any, id string, updates map[string]any) error {
	updates["version"] = gorm.Expr("version+1")
	updates["updated_at"] = s.now()
	return tx.Model(model).Where("id=?", id).Updates(updates).Error
}

func (s *ADTService) registerBed(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in ADTBedInput, req string) (any, error) {
	if s.ports.ResolveBed == nil || !fdUUID.MatchString(in.BedID) {
		return nil, fdInvalid("Bed Master wajib dipilih.")
	}
	ref, e := s.ports.ResolveBed(ctx, tx, p.FacilityID, in.BedID)
	if e != nil {
		return nil, e
	}
	class, e := s.resolveClass(ctx, tx, p.FacilityID, in.ServiceClassID)
	if e != nil {
		return nil, e
	}
	if ref.BedID != in.BedID || !fdUUID.MatchString(ref.UnitID) || !fdUUID.MatchString(ref.RoomID) || ref.RoomCode == "" {
		return nil, fdConflict("Sumber Master bed/room/unit tidak lengkap.")
	}
	v := ADTBed{ID: wfID(), FacilityID: p.FacilityID, BedID: ref.BedID, RoomID: ref.RoomID, UnitID: ref.UnitID, ServiceClassID: class.ID, BedSnapshot: aJSON(ref), ClassSnapshot: aJSON(class), State: "blocked", Version: 1, LastStateActor: p.ID, LastStateAt: s.now(), CreatedBy: p.ID, CreatedAt: s.now(), UpdatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	if e = s.record(ctx, tx, p, "bed", v.ID, v.Version, "bed_registered", v, in.ADTAction, req); e != nil {
		return nil, e
	}
	return map[string]any{"item": v}, s.capacityEvent(ctx, tx, v)
}
func (s *ADTService) changeBed(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ADTBedStatusInput, req string) (any, error) {
	v, e := s.bed(tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	if e = fdVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	if e = s.actual(in.EffectiveAt); e != nil {
		return nil, e
	}
	at := aTime(in.EffectiveAt)
	if at.Before(v.LastStateAt) || in.Status == v.State || in.Status != "blocked" && in.Status != "cleaning" && in.Status != "ready" {
		return nil, fdConflict("Status/waktu bed tidak mengikuti histori terbaru.")
	}
	var n int64
	if e = tx.Model(&ADTAllocation{}).Where("facility_id=? AND bed_id=? AND (claim_end_at IS NULL OR claim_end_at>?)", p.FacilityID, v.ID, at).Count(&n).Error; e != nil {
		return nil, e
	}
	if n > 0 {
		return nil, fdConflict("Bed yang masih mempunyai reservasi/penempatan tidak dapat diubah kesiapan fisiknya.")
	}
	if _, e = s.resolveBed(ctx, tx, v); e != nil {
		return nil, e
	}
	if _, e = s.resolveClass(ctx, tx, p.FacilityID, v.ServiceClassID); e != nil {
		return nil, e
	}
	updates := map[string]any{"state": in.Status, "last_state_actor": p.ID, "last_state_at": at}
	if in.Status == "ready" {
		if p.ID == v.LastStateActor {
			return nil, fdForbidden("Inspeksi siap pakai memerlukan petugas berbeda dari perubahan fisik terakhir.")
		}
		updates["ready_at"] = at
	}
	if e = s.save(tx, &ADTBed{}, id, updates); e != nil {
		return nil, e
	}
	v, e = s.bed(tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	if e = s.record(ctx, tx, p, "bed", v.ID, v.Version, "bed_state_changed", v, in.ADTAction, req); e != nil {
		return nil, e
	}
	return map[string]any{"item": v}, s.capacityEvent(ctx, tx, v)
}
func (s *ADTService) createAdmission(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in ADTAdmissionInput, req string) (any, error) {
	episode, e := s.episode(ctx, tx, p, in.ADTContext, true)
	if e != nil {
		return nil, e
	}
	if episode.Kind != "inpatient" || episode.Status != "waiting" || episode.ClinicalOutcome != "pending" || in.UnitID != episode.UnitID {
		return nil, fdConflict("Permintaan bed memerlukan episode inap waiting pada unit yang sesuai.")
	}
	if _, e = s.resolveClass(ctx, tx, p.FacilityID, in.ServiceClassID); e != nil {
		return nil, e
	}
	v := ADTAdmission{ID: wfID(), FacilityID: p.FacilityID, EpisodeID: episode.ID, OriginalPatientID: episode.OriginalPatientID, CanonicalPatientID: episode.CanonicalPatientID, UnitID: episode.UnitID, ServiceClassID: in.ServiceClassID, Status: "waiting", Version: 1, CreatedBy: p.ID, CreatedAt: s.now(), UpdatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	if e = s.usePatient(ctx, tx, p, episode, "admission:"+v.ID); e != nil {
		return nil, e
	}
	e = s.record(ctx, tx, p, "admission", v.ID, v.Version, "admission_requested", v, in.ADTAction, req)
	return map[string]any{"item": v}, e
}
func (s *ADTService) newAllocation(ctx context.Context, tx *gorm.DB, p identityapi.Principal, adm ADTAdmission, ep frontdeskapi.EpisodeReference, bed ADTBed, start, end time.Time, occupied bool) (ADTAllocation, error) {
	var v ADTAllocation
	ref, e := s.resolveBed(ctx, tx, bed)
	if e != nil {
		return v, e
	}
	class, e := s.resolveClass(ctx, tx, p.FacilityID, bed.ServiceClassID)
	if e != nil {
		return v, e
	}
	if e = s.bedFree(tx, bed, start); e != nil {
		return v, e
	}
	v = ADTAllocation{ID: wfID(), FacilityID: p.FacilityID, BedID: bed.ID, AdmissionID: adm.ID, EpisodeID: ep.ID, OriginalPatientID: ep.OriginalPatientID, CanonicalPatientID: ep.CanonicalPatientID, UnitID: bed.UnitID, RoomID: bed.RoomID, ServiceClassID: bed.ServiceClassID, RoomCode: ref.RoomCode, BedSnapshot: aJSON(ref), ClassSnapshot: aJSON(class), Status: "reserved", ClaimStartAt: start, ClaimEndAt: &end, Version: 1, CreatedBy: p.ID, CreatedAt: s.now(), UpdatedAt: s.now(), ChargeSnapshot: aJSON(map[string]any{})}
	if occupied {
		v.Status = "occupied"
		v.OccupiedAt = &start
		v.ClaimEndAt = nil
	}
	e = tx.Create(&v).Error
	return v, e
}
func (s *ADTService) reserve(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ADTPlacementInput, req string) (any, error) {
	adm, e := s.admission(tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	ep, e := s.episode(ctx, tx, p, in.ADTContext, true)
	if e != nil {
		return nil, e
	}
	if adm.EpisodeID != ep.ID || ep.Status != "waiting" || ep.ClinicalOutcome != "pending" || adm.Status != "waiting" && adm.Status != "reserved" {
		return nil, fdConflict("Episode atau permintaan bed tidak dapat dipesan.")
	}
	if e = fdVersion(adm.Version, in.Version); e != nil {
		return nil, e
	}
	bed, e := s.bed(tx, p.FacilityID, in.BedID)
	if e != nil {
		return nil, e
	}
	if bed.UnitID != adm.UnitID || bed.ServiceClassID != adm.ServiceClassID {
		return nil, fdConflict("Bed tidak cocok dengan unit dan kelas permintaan.")
	}
	end := aTime(in.ExpiresAt)
	if !end.After(s.now()) || end.After(s.now().Add(24*time.Hour)) {
		return nil, fdInvalid("Expiry reservasi wajib di masa depan, maksimum24jam.")
	}
	var n int64
	if e = tx.Model(&ADTAllocation{}).Where("facility_id=? AND admission_id=? AND status='reserved' AND claim_end_at>?", p.FacilityID, adm.ID, s.now()).Count(&n).Error; e != nil {
		return nil, e
	}
	if n > 0 {
		return nil, fdConflict("Permintaan sudah mempunyai reservasi aktif.")
	}
	v, e := s.newAllocation(ctx, tx, p, adm, ep, bed, s.now(), end, false)
	if e != nil {
		return nil, e
	}
	if e = s.save(tx, &ADTAdmission{}, adm.ID, map[string]any{"status": "reserved"}); e != nil {
		return nil, e
	}
	adm, e = s.admission(tx, p.FacilityID, adm.ID)
	if e != nil {
		return nil, e
	}
	if e = s.usePatient(ctx, tx, p, ep, "reservation:"+v.ID); e != nil {
		return nil, e
	}
	if e = s.record(ctx, tx, p, "allocation", v.ID, v.Version, "bed_reserved", v, in.ADTAction, req); e != nil {
		return nil, e
	}
	if e = s.record(ctx, tx, p, "admission", adm.ID, adm.Version, "admission_reserved", adm, in.ADTAction, req); e != nil {
		return nil, e
	}
	return map[string]any{"item": v, "admission": adm}, nil
}
func (s *ADTService) place(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ADTPlacementInput, req string) (any, error) {
	adm, e := s.admission(tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	ep, e := s.episode(ctx, tx, p, in.ADTContext, true)
	if e != nil {
		return nil, e
	}
	if adm.EpisodeID != ep.ID || ep.Status != "waiting" || ep.ClinicalOutcome != "pending" || adm.Status != "waiting" && adm.Status != "reserved" {
		return nil, fdConflict("Episode atau permintaan tidak menunggu penempatan.")
	}
	if e = fdVersion(adm.Version, in.Version); e != nil {
		return nil, e
	}
	if e = s.actual(in.EffectiveAt); e != nil {
		return nil, e
	}
	at := aTime(in.EffectiveAt)
	if at.Before(ep.RegisteredAt) {
		return nil, fdConflict("Penempatan tidak boleh mendahului registrasi episode.")
	}
	bed, e := s.bed(tx, p.FacilityID, in.BedID)
	if e != nil {
		return nil, e
	}
	if bed.UnitID != adm.UnitID || bed.ServiceClassID != adm.ServiceClassID {
		return nil, fdConflict("Bed tidak cocok dengan unit/kelas permintaan.")
	}
	if e = s.patientFree(ctx, tx, p.FacilityID, ep.OriginalPatientID, at, ""); e != nil {
		return nil, e
	}
	if _, e = s.resolveBed(ctx, tx, bed); e != nil {
		return nil, e
	}
	if _, e = s.resolveClass(ctx, tx, p.FacilityID, bed.ServiceClassID); e != nil {
		return nil, e
	}
	var v ADTAllocation
	e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND admission_id=? AND status='reserved' AND claim_end_at>?", p.FacilityID, adm.ID, s.now()).Take(&v).Error
	if e == nil {
		if v.BedID != bed.ID || at.Before(v.ClaimStartAt) || v.ClaimEndAt == nil || !at.Before(*v.ClaimEndAt) || bed.State != "ready" || bed.ReadyAt == nil || at.Before(*bed.ReadyAt) {
			return nil, fdConflict("Reservasi/bed/waktu tidak cocok dengan penempatan aktual.")
		}
		if e = s.save(tx, &ADTAllocation{}, v.ID, map[string]any{"status": "occupied", "occupied_at": at, "claim_end_at": nil}); e != nil {
			return nil, e
		}
		v, e = s.allocation(tx, p.FacilityID, v.ID)
	} else if errors.Is(e, gorm.ErrRecordNotFound) {
		v, e = s.newAllocation(ctx, tx, p, adm, ep, bed, at, time.Time{}, true)
	}
	if e != nil {
		return nil, e
	}
	ep, e = s.ports.Episodes.PlaceEpisode(ctx, tx, p.FacilityID, p.ID, ep.ID, frontdeskapi.EpisodeLocationInput{EpisodePatientContext: in.EpisodePatientContext, ExpectedVersion: in.EpisodeVersion, UnitID: bed.UnitID, ServiceClassID: bed.ServiceClassID, DoctorStaffID: ep.DoctorStaffID, ActionCode: ep.ActionCode, EffectiveAt: at, Reason: in.Reason, EvidenceRef: in.EvidenceRef}, req)
	if e != nil {
		return nil, e
	}
	if e = s.save(tx, &ADTAdmission{}, adm.ID, map[string]any{"status": "admitted"}); e != nil {
		return nil, e
	}
	adm, e = s.admission(tx, p.FacilityID, adm.ID)
	if e != nil {
		return nil, e
	}
	if e = s.usePatient(ctx, tx, p, ep, "placement:"+v.ID); e != nil {
		return nil, e
	}
	if e = s.record(ctx, tx, p, "allocation", v.ID, v.Version, "patient_placed", v, in.ADTAction, req); e != nil {
		return nil, e
	}
	if e = s.record(ctx, tx, p, "admission", adm.ID, adm.Version, "admission_placed", adm, in.ADTAction, req); e != nil {
		return nil, e
	}
	return map[string]any{"item": v, "admission": adm, "episode": ep}, nil
}

func (s *ADTService) releaseHold(ctx context.Context, tx *gorm.DB, p identityapi.Principal, v ADTAllocation, status string, in ADTAction, req string) (ADTAllocation, error) {
	if v.Status != "reserved" || v.OccupiedAt != nil || v.ClaimEndAt == nil {
		return v, fdConflict("Hanya hold reservasi yang dapat dilepas.")
	}
	end := s.now()
	if end.After(*v.ClaimEndAt) {
		end = *v.ClaimEndAt
	}
	if end.Before(v.ClaimStartAt) {
		end = v.ClaimStartAt
	}
	if status == "expired" {
		if v.ClaimEndAt.After(s.now()) {
			return v, fdConflict("Reservasi belum kedaluwarsa.")
		}
		end = *v.ClaimEndAt
	}
	if e := s.save(tx, &ADTAllocation{}, v.ID, map[string]any{"status": status, "claim_end_at": end}); e != nil {
		return v, e
	}
	updated, e := s.allocation(tx, p.FacilityID, v.ID)
	if e != nil {
		return v, e
	}
	e = s.record(ctx, tx, p, "allocation", updated.ID, updated.Version, "reservation_"+status, updated, in, req)
	return updated, e
}
func (s *ADTService) cancelAdmission(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ADTPatientAction, req string) (any, error) {
	adm, e := s.admission(tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	ep, e := s.episode(ctx, tx, p, in.ADTContext, true)
	if e != nil {
		return nil, e
	}
	if adm.EpisodeID != ep.ID || adm.Status == "admitted" || adm.Status == "cancelled" {
		return nil, fdConflict("Permintaan yang sudah ditempati/dibatalkan tidak dapat dibatalkan.")
	}
	if e = fdVersion(adm.Version, in.Version); e != nil {
		return nil, e
	}
	var holds []ADTAllocation
	if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND admission_id=? AND status='reserved'", p.FacilityID, adm.ID).Find(&holds).Error; e != nil {
		return nil, e
	}
	for _, h := range holds {
		if _, e = s.releaseHold(ctx, tx, p, h, "cancelled", in.ADTAction, req); e != nil {
			return nil, e
		}
	}
	if e = s.save(tx, &ADTAdmission{}, adm.ID, map[string]any{"status": "cancelled"}); e != nil {
		return nil, e
	}
	adm, e = s.admission(tx, p.FacilityID, adm.ID)
	if e != nil {
		return nil, e
	}
	if e = s.usePatient(ctx, tx, p, ep, "cancel-admission:"+adm.ID); e != nil {
		return nil, e
	}
	e = s.record(ctx, tx, p, "admission", adm.ID, adm.Version, "admission_cancelled", adm, in.ADTAction, req)
	return map[string]any{"item": adm}, e
}
func (s *ADTService) expire(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ADTPatientAction, req string) (any, error) {
	v, e := s.allocation(tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	ep, e := s.episode(ctx, tx, p, in.ADTContext, true)
	if e != nil {
		return nil, e
	}
	if v.EpisodeID != ep.ID {
		return nil, fdConflict("Reservasi berbeda episode.")
	}
	if e = fdVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	v, e = s.releaseHold(ctx, tx, p, v, "expired", in.ADTAction, req)
	if e != nil {
		return nil, e
	}
	if e = s.usePatient(ctx, tx, p, ep, "expire:"+v.ID); e != nil {
		return nil, e
	}
	return map[string]any{"item": v}, nil
}

func (s *ADTService) closeStay(ctx context.Context, tx *gorm.DB, p identityapi.Principal, v ADTAllocation, bed ADTBed, at time.Time, in ADTAction, req string) (ADTAllocation, error) {
	if v.Status != "occupied" || v.OccupiedAt == nil || !at.After(*v.OccupiedAt) {
		return v, fdConflict("Waktu keluar harus setelah awal penempatan aktif.")
	}
	if e := s.save(tx, &ADTAllocation{}, v.ID, map[string]any{"status": "closed", "exited_at": at, "claim_end_at": at}); e != nil {
		return v, e
	}
	v, e := s.allocation(tx, p.FacilityID, v.ID)
	if e != nil {
		return v, e
	}
	if e = s.save(tx, &ADTBed{}, bed.ID, map[string]any{"state": "cleaning", "last_state_actor": p.ID, "last_state_at": at}); e != nil {
		return v, e
	}
	bed, e = s.bed(tx, p.FacilityID, bed.ID)
	if e != nil {
		return v, e
	}
	if e = s.record(ctx, tx, p, "allocation", v.ID, v.Version, "stay_closed", v, in, req); e != nil {
		return v, e
	}
	if e = s.record(ctx, tx, p, "bed", bed.ID, bed.Version, "bed_requires_cleaning", bed, in, req); e != nil {
		return v, e
	}
	return v, s.capacityEvent(ctx, tx, bed)
}
func (s *ADTService) exit(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ADTPatientAction, req string) (any, error) {
	v, e := s.allocation(tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	ep, e := s.episode(ctx, tx, p, in.ADTContext, true)
	if e != nil {
		return nil, e
	}
	if ep.ID != v.EpisodeID || ep.Status != "active" || ep.ClinicalOutcome == "pending" {
		return nil, fdConflict("Keluar fisik memerlukan outcome klinis episode ini; tidak bergantung status tagihan.")
	}
	if e = fdVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	if e = s.actual(in.EffectiveAt); e != nil {
		return nil, e
	}
	var pending int64
	if e = tx.Model(&ADTTransfer{}).Where("facility_id=? AND episode_id=? AND status='pending'", p.FacilityID, ep.ID).Count(&pending).Error; e != nil {
		return nil, e
	}
	if pending > 0 {
		return nil, fdConflict("Batalkan atau rekonsiliasi transfer pending sebelum keluar fisik.")
	}
	at := aTime(in.EffectiveAt)
	bed, e := s.bed(tx, p.FacilityID, v.BedID)
	if e != nil {
		return nil, e
	}
	ep, e = s.ports.Episodes.ExitEpisode(ctx, tx, p.FacilityID, p.ID, ep.ID, frontdeskapi.EpisodeExitInput{EpisodePatientContext: in.EpisodePatientContext, ExpectedVersion: in.EpisodeVersion, EffectiveAt: at, Reason: in.Reason, EvidenceRef: in.EvidenceRef}, req)
	if e != nil {
		return nil, e
	}
	v, e = s.closeStay(ctx, tx, p, v, bed, at, in.ADTAction, req)
	if e != nil {
		return nil, e
	}
	return map[string]any{"item": v, "episode": ep}, nil
}
