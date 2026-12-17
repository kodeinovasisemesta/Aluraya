package diagnostics

import (
	diagnosticapi "aluraya/backend/internal/modules/diagnostics/api"
	emrapi "aluraya/backend/internal/modules/emr/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/outbox"
	"bytes"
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

type Ports struct {
	LookupOrder          func(context.Context, *gorm.DB, string, string) (json.RawMessage, error)
	ListOrders           func(context.Context, *gorm.DB, string, string, int, int) ([]json.RawMessage, error)
	ResolveCatalog       func(context.Context, *gorm.DB, string, string, string, time.Time) (json.RawMessage, error)
	ListReferences       func(context.Context, *gorm.DB, string, string, time.Time, int, int) ([]json.RawMessage, error)
	AuthorizeValidator   func(context.Context, *gorm.DB, string, string, string, string, string, time.Time) (json.RawMessage, error)
	AuthorizeViewer      func(context.Context, *gorm.DB, string, string, string) error
	MPIResolver          mpiapi.Resolver
	MPIReferences        mpiapi.ReferenceRecorder
	MPIIdentitySnapshots mpiapi.Snapshotter
	Tasks                emrapi.TaskRecorder
	Critical             emrapi.CriticalRecorder
	ResultPublisher      func(context.Context, *gorm.DB, string, diagnosticapi.ResultPublication, string, string) (json.RawMessage, error)
	CaptureCharge        func(context.Context, *gorm.DB, string, diagnosticapi.ChargeInput, string, string) (json.RawMessage, error)
}
type Service struct {
	db    *gorm.DB
	ports Ports
	now   func() time.Time
}

func New(db *gorm.DB, p Ports) *Service {
	return &Service{db: db, ports: p, now: func() time.Time { return time.Now().UTC() }}
}

type problem struct {
	Status        int
	Code, Message string
}

func (p *problem) Error() string { return p.Code }
func invalid(m string) error     { return &problem{422, "INVALID_DIAGNOSTICS_DATA", m} }
func conflict(m string) error    { return &problem{409, "DIAGNOSTICS_CONFLICT", m} }
func forbidden(m string) error   { return &problem{403, "DIAGNOSTICS_FORBIDDEN", m} }

var uuidRE = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
var codeRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$`)

func newID() string {
	v, e := audit.NewID()
	if e != nil {
		panic("secure identifier unavailable")
	}
	return v
}
func text(v string, min, max int) bool { return len(strings.TrimSpace(v)) >= min && len(v) <= max }
func raw(v any) json.RawMessage        { b, _ := json.Marshal(v); return b }
func hash(v any) string {
	b := raw(v)
	var object any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if d.Decode(&object) == nil {
		b = raw(object)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
func actualTx(tx *gorm.DB) bool {
	if tx == nil || tx.Statement == nil {
		return false
	}
	_, ok := tx.Statement.ConnPool.(gorm.TxCommitter)
	return ok
}
func checkVersion(actual, want int64) error {
	if want < 1 {
		return invalid("Versi wajib diisi.")
	}
	if actual != want {
		return conflict("Data berubah; muat ulang konteks dan versi.")
	}
	return nil
}
func (s *Service) lock(ctx context.Context, tx *gorm.DB, p identityapi.Principal) error {
	if !actualTx(tx) || !uuidRE.MatchString(p.ID) || !uuidRE.MatchString(p.FacilityID) {
		return invalid("Transaksi aktif dan actor/fasilitas sah wajib digunakan.")
	}
	for _, prefix := range []string{"emr:", "diagnostics:", "revenue-billing:"} {
		if e := tx.WithContext(ctx).Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?,0))`, prefix+strings.ToLower(p.FacilityID)).Error; e != nil {
			return e
		}
	}
	if e := identityapi.ValidateUser(ctx, tx, p.FacilityID, p.ID); e != nil {
		return forbidden("Akun petugas tidak aktif.")
	}
	return nil
}

type request struct {
	FacilityID, ActorID, Operation, RequestKey, PayloadHash string
	Result                                                  json.RawMessage `gorm:"type:jsonb"`
	CreatedAt                                               time.Time
}

func (request) TableName() string { return "diagnostics.requests" }
func (s *Service) operation(ctx context.Context, p identityapi.Principal, op, key string, input any, guard func(*gorm.DB) error, fn func(*gorm.DB) (any, error)) (json.RawMessage, bool, error) {
	if !text(key, 8, 128) || strings.ContainsAny(key, "\r\n\x00") {
		return nil, false, invalid("Key idempotensi stabil8–128 karakter wajib diisi.")
	}
	var result json.RawMessage
	replay := false
	payload := hash(input)
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := s.lock(ctx, tx, p); e != nil {
			return e
		}
		if guard != nil {
			if e := guard(tx); e != nil {
				return e
			}
		}
		var old request
		e := tx.Where("facility_id=? AND actor_id=? AND operation=? AND request_key=?", p.FacilityID, p.ID, op, key).Take(&old).Error
		if e == nil {
			if old.PayloadHash != payload {
				return conflict("Key sudah digunakan untuk payload berbeda.")
			}
			result = old.Result
			replay = true
			return s.audit(ctx, tx, p, "diagnostics.replayed", op, "", "")
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		obj, e := fn(tx)
		if e != nil {
			return e
		}
		result = raw(obj)
		return tx.Create(&request{FacilityID: p.FacilityID, ActorID: p.ID, Operation: op, RequestKey: key, PayloadHash: payload, Result: result, CreatedAt: s.now()}).Error
	})
	return result, replay, e
}
func (s *Service) audit(ctx context.Context, tx *gorm.DB, p identityapi.Principal, action, kind, id, req string) error {
	return audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: kind, ObjectID: id, Outcome: "success", RequestID: req})
}
func (s *Service) history(ctx context.Context, tx *gorm.DB, p identityapi.Principal, caseID *string, kind, id string, v int64, action string, obj any, reason, evidence, req string) error {
	h := History{ID: newID(), FacilityID: p.FacilityID, CaseID: caseID, ObjectType: kind, ObjectID: id, Version: v, Action: action, Snapshot: raw(obj), ActorID: p.ID, OccurredAt: s.now(), Reason: reason, EvidenceRef: evidence}
	if e := tx.Create(&h).Error; e != nil {
		return e
	}
	if e := s.audit(ctx, tx, p, "diagnostics."+action, kind, id, req); e != nil {
		return e
	}
	eventAction := strings.ReplaceAll(action, "-", "_")
	_, e := outbox.Enqueue(ctx, tx, outbox.Input{FacilityID: p.FacilityID, Kind: "diagnostics." + eventAction + ".v1", SourceKey: h.ID, Payload: raw(map[string]any{"object_id": id, "object_type": kind, "version": v, "action": action})})
	return e
}

type ContextInput struct {
	PatientID         string `json:"patient_id"`
	PatientVersion    int64  `json:"patient_version"`
	EncounterVersion  int64  `json:"encounter_version"`
	IdentityConfirmed bool   `json:"identity_confirmed"`
}
type orderRef struct {
	BaseTariffEligible   bool   `json:"base_tariff_eligible,omitempty"`
	ID                   string `json:"id"`
	EncounterID          string `json:"encounter_id"`
	OriginalPatientID    string `json:"original_patient_id"`
	CanonicalPatientID   string `json:"canonical_patient_id"`
	Kind                 string `json:"kind"`
	Code                 string `json:"code"`
	Quantity             string `json:"quantity"`
	Status               string `json:"status"`
	Version              int64  `json:"version"`
	EncounterVersion     int64  `json:"encounter_version"`
	AdministrativeStatus string `json:"administrative_status"`
	Task                 struct {
		ID      string `json:"id"`
		Status  string `json:"status"`
		Version int64  `json:"version"`
	} `json:"task"`
}

func (s *Service) order(ctx context.Context, tx *gorm.DB, fac, id string) (orderRef, json.RawMessage, error) {
	var v orderRef
	if !uuidRE.MatchString(id) || s.ports.LookupOrder == nil {
		return v, nil, invalid("Sumber order belum tersedia.")
	}
	data, e := s.ports.LookupOrder(ctx, tx, fac, strings.ToLower(id))
	if e != nil {
		return v, nil, e
	}
	if e = json.Unmarshal(data, &v); e != nil {
		return v, nil, e
	}
	if !uuidRE.MatchString(v.ID) || !uuidRE.MatchString(v.OriginalPatientID) || !uuidRE.MatchString(v.EncounterID) || !uuidRE.MatchString(v.Task.ID) || (v.Kind != "lab" && v.Kind != "radiology") {
		return v, nil, invalid("Referensi order penunjang tidak lengkap.")
	}
	return v, data, nil
}
func (s *Service) context(ctx context.Context, tx *gorm.DB, fac string, o orderRef, in *ContextInput) (mpiapi.IdentitySnapshot, error) {
	var snap mpiapi.IdentitySnapshot
	if s.ports.MPIResolver == nil || s.ports.MPIIdentitySnapshots == nil {
		return snap, invalid("Referensi identitas belum tersedia.")
	}
	resolution, e := s.ports.MPIResolver.ResolveReference(ctx, tx, fac, o.OriginalPatientID)
	if e != nil {
		return snap, e
	}
	if in != nil {
		if !in.IdentityConfirmed || !strings.EqualFold(in.PatientID, o.OriginalPatientID) && !strings.EqualFold(in.PatientID, resolution.CanonicalPatientID) || in.PatientVersion != resolution.Version || in.EncounterVersion != o.EncounterVersion {
			return snap, conflict("Identitas/kunjungan berubah atau belum dikonfirmasi.")
		}
		if o.Status != "submitted" || o.AdministrativeStatus == "cancelled" {
			return snap, conflict("Order atau kunjungan tidak lagi aktif.")
		}
	}
	return s.ports.MPIIdentitySnapshots.SnapshotReference(ctx, tx, fac, o.OriginalPatientID)
}
func (s *Service) caseByID(ctx context.Context, tx *gorm.DB, fac, id string) (Case, error) {
	var c Case
	if !uuidRE.MatchString(id) {
		return c, invalid("ID kasus tidak valid.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", fac, id).Take(&c).Error
	return c, e
}
func (s *Service) authorizeCase(ctx context.Context, tx *gorm.DB, fac, id string, in *ContextInput) (Case, orderRef, error) {
	c, e := s.caseByID(ctx, tx, fac, id)
	if e != nil {
		return c, orderRef{}, e
	}
	o, _, e := s.order(ctx, tx, fac, c.OrderID)
	if e != nil {
		return c, o, e
	}
	_, e = s.context(ctx, tx, fac, o, in)
	return c, o, e
}
func (s *Service) saveCase(ctx context.Context, tx *gorm.DB, c *Case) error {
	c.Version++
	c.UpdatedAt = s.now()
	return tx.WithContext(ctx).Save(c).Error
}
func (s *Service) reference(ctx context.Context, tx *gorm.DB, p identityapi.Principal, c Case, kind, id string, v int64) error {
	if s.ports.MPIReferences == nil {
		return invalid("Pencatatan referensi MPI wajib tersedia.")
	}
	return s.ports.MPIReferences.RecordReferenceUse(ctx, tx, p.FacilityID, c.OriginalPatientID, "diagnostics", fmt.Sprintf("%s:%s:%d", kind, id, v))
}
func (s *Service) task(ctx context.Context, tx *gorm.DB, p identityapi.Principal, c *Case, status, req string) error {
	if s.ports.Tasks == nil {
		return invalid("Recorder task belum tersedia.")
	}
	c.TaskSourceRevision++
	r, e := s.ports.Tasks.RecordTaskTransition(ctx, tx, p.FacilityID, emrapi.TaskTransition{TaskID: c.TaskID, ExpectedVersion: c.TaskVersion, Status: status, SourceDomain: "diagnostics." + c.Kind, SourceKey: c.ID, SourceRevision: c.TaskSourceRevision}, p.ID, req)
	if e != nil {
		return e
	}
	c.TaskVersion = r.Version
	return nil
}
func verifyEvidence(reason, evidence string) error {
	if !text(reason, 10, 1000) || !text(evidence, 3, 500) {
		return invalid("Alasan minimal10 karakter dan referensi bukti wajib diisi.")
	}
	return nil
}
