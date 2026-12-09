package care

import (
	careapi "aluraya/backend/internal/modules/care/api"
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
	"regexp"
	"strings"
	"time"
)

type problem struct {
	status  int
	message string
}

func (e *problem) Error() string   { return e.message }
func (e *problem) HTTPStatus() int { return e.status }
func invalid(m string) error       { return &problem{422, m} }
func conflict(m string) error      { return &problem{409, m} }
func forbidden(m string) error     { return &problem{403, m} }

var uuidRE = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func validID(v string) bool { return uuidRE.MatchString(v) }
func text(v string, min, max int) bool {
	return len(strings.TrimSpace(v)) >= min && len(v) <= max && !strings.ContainsRune(v, 0)
}
func raw(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
func digest(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func newID() string {
	v, e := audit.NewID()
	if e != nil {
		panic(e)
	}
	return v
}
func (s *Service) configured() error {
	if s.ports.Encounters == nil || s.ports.MPIIdentitySnapshots == nil || s.ports.MPIReferences == nil || s.ports.AuthorizeNurse == nil || s.ports.AuthorizeDoctor == nil {
		return conflict("Kontrak owner Care belum dikonfigurasi.")
	}
	return nil
}
func (s *Service) actor(ctx context.Context, tx *gorm.DB, p identityapi.Principal) error {
	u, e := identityapi.LookupUser(ctx, tx, p.FacilityID, p.ID)
	if e != nil || !u.Active || u.Role != p.Role {
		return forbidden("Akun Care tidak lagi aktif atau sesuai sesi.")
	}
	return nil
}
func (s *Service) coordinator(ctx context.Context, tx *gorm.DB, p identityapi.Principal) error {
	if e := s.actor(ctx, tx, p); e != nil {
		return e
	}
	if p.Role != "admin" {
		return forbidden("Penugasan Care memerlukan koordinator berwenang.")
	}
	return nil
}
func (s *Service) ResolveContext(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string) (careapi.Context, error) {
	var result careapi.Context
	if e := s.configured(); e != nil {
		return result, e
	}
	if !validID(id) {
		return result, invalid("Encounter wajib UUID.")
	}
	if e := careapi.LockFacility(ctx, tx, p.FacilityID); e != nil {
		return result, e
	}
	if e := s.actor(ctx, tx, p); e != nil {
		return result, e
	}
	encounter, e := s.ports.Encounters.LookupEncounter(ctx, tx, p.FacilityID, id)
	if e != nil {
		return result, e
	}
	var qualification json.RawMessage
	if encounter.DoctorUserID == p.ID {
		qualification, e = s.ports.AuthorizeDoctor(ctx, tx, p.FacilityID, p.ID, encounter.DoctorStaffID, encounter.UnitID, encounter.ActionCode, s.now())
		if e != nil {
			return result, forbidden("Kewenangan DPJP Care tidak lagi berlaku.")
		}
		result.StaffID = encounter.DoctorStaffID
		result.Profession = "doctor"
	} else {
		var assignments []Assignment
		if e = tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND user_id=? AND unit_id=? AND status='active' AND shift_start<=? AND shift_end>?", p.FacilityID, p.ID, encounter.UnitID, s.now(), s.now()).Order("shift_end,id").Find(&assignments).Error; e != nil {
			return result, e
		}
		for _, a := range assignments {
			q, err := s.ports.AuthorizeNurse(ctx, tx, p.FacilityID, p.ID, a.StaffID, a.UnitID, a.ActionCode, s.now())
			if err == nil {
				qualification = q
				result.StaffID = a.StaffID
				result.AssignmentID = a.ID
				result.AssignmentVersion = a.Version
				var meta struct {
					Profession string `json:"profession"`
				}
				_ = json.Unmarshal(q, &meta)
				result.Profession = meta.Profession
				if result.Profession == "" {
					result.Profession = "nurse"
				}
				break
			}
		}
		if len(qualification) == 0 {
			return result, forbidden("Care memerlukan penugasan shift dan kewenangan perawat/bidan pada unit pasien saat ini.")
		}
	}
	patient, e := s.ports.MPIIdentitySnapshots.SnapshotReference(ctx, tx, p.FacilityID, encounter.OriginalPatientID)
	if e != nil {
		return result, e
	}
	result.Encounter = encounter
	result.Patient = patient
	result.Snapshot = raw(map[string]any{"encounter": encounter, "patient": patient, "qualification": json.RawMessage(qualification), "assignment_id": result.AssignmentID, "assignment_version": result.AssignmentVersion, "checked_at": s.now()})
	return result, nil
}
func checkPatient(c careapi.Context, in Action) error {
	if !in.IdentityConfirmed || !validID(in.PatientID) || in.PatientVersion != c.Patient.Canonical.Version || in.EncounterVersion != c.Encounter.Version || (!strings.EqualFold(in.PatientID, c.Patient.Canonical.ID) && !strings.EqualFold(in.PatientID, c.Patient.Original.ID)) {
		return conflict("Konfirmasi pasien atau versi konteks berubah; muat ulang dan telaah identitas.")
	}
	return nil
}
func checkAction(in Action) error {
	if !validID(in.IdempotencyKey) || !text(in.Reason, 10, 1000) || !text(in.EvidenceRef, 8, 500) {
		return invalid("Key UUID, alasan10–1000 dan referensi bukti8–500 wajib sah.")
	}
	return nil
}
func (s *Service) event(at time.Time, late string) error {
	if at.IsZero() || at.After(s.now().Add(time.Second)) {
		return invalid("Waktu kejadian wajib nyata dan tidak di masa depan.")
	}
	if s.now().Sub(at) > time.Hour && !text(late, 10, 1000) {
		return invalid("Pencatatan lebih dari satu jam memerlukan alasan terlambat10–1000 karakter.")
	}
	return nil
}
func (s *Service) operation(ctx context.Context, p identityapi.Principal, name, encounter string, in Action, payload any, fn func(*gorm.DB, careapi.Context) (any, error)) (json.RawMessage, bool, error) {
	if e := s.configured(); e != nil {
		return nil, false, e
	}
	if e := checkAction(in); e != nil {
		return nil, false, e
	}
	var result json.RawMessage
	replay := false
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := careapi.LockFacility(ctx, tx, p.FacilityID); e != nil {
			return e
		}
		var c careapi.Context
		if encounter != "" {
			v, e := s.ResolveContext(ctx, tx, p, encounter)
			if e != nil {
				return e
			}
			c = v
			if e = checkPatient(c, in); e != nil {
				return e
			}
		} else if e := s.coordinator(ctx, tx, p); e != nil {
			return e
		}
		hash := digest(payload)
		var previous request
		e := tx.Where("facility_id=? AND actor_id=? AND operation=? AND request_key=?", p.FacilityID, p.ID, name, in.IdempotencyKey).Take(&previous).Error
		if e == nil {
			if hash != previous.PayloadHash {
				return conflict("Key idempotensi telah digunakan untuk payload lain.")
			}
			result = previous.Result
			replay = true
			return nil
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		value, e := fn(tx, c)
		if e != nil {
			return e
		}
		result = raw(value)
		return tx.Create(&request{FacilityID: p.FacilityID, ActorID: p.ID, Operation: name, RequestKey: in.IdempotencyKey, PayloadHash: hash, Result: result, CreatedAt: s.now()}).Error
	})
	return result, replay, e
}
func (s *Service) record(ctx context.Context, tx *gorm.DB, p identityapi.Principal, kind, id, action string, version int64, value any, in Action, patient string) error {
	h := History{ID: newID(), FacilityID: p.FacilityID, ObjectType: kind, ObjectID: id, Action: action, Version: version, Snapshot: raw(value), Reason: in.Reason, EvidenceRef: in.EvidenceRef, ActorID: p.ID, CreatedAt: s.now()}
	if e := tx.Create(&h).Error; e != nil {
		return e
	}
	if patient != "" {
		if e := s.ports.MPIReferences.RecordReferenceUse(ctx, tx, p.FacilityID, patient, "care", fmt.Sprintf("%s:%s:%d", kind, id, version)); e != nil {
			return e
		}
	}
	if e := audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "care." + action, ObjectType: "care_" + kind, ObjectID: id, Outcome: "success", Details: raw(map[string]any{"version": version})}); e != nil {
		return e
	}
	_, e := outbox.Enqueue(ctx, tx, outbox.Input{FacilityID: p.FacilityID, Kind: "care." + strings.ReplaceAll(action, "-", "_") + ".v1", SourceKey: fmt.Sprintf("%s:%d", id, version), Payload: raw(map[string]any{"object_type": kind, "object_id": id, "version": version})})
	return e
}
