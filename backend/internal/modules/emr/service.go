package emr

import (
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	"aluraya/backend/internal/platform/audit"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Ports struct {
	Worklist             frontdeskapi.Worklist
	Encounters           frontdeskapi.Resolver
	MPIResolver          mpiapi.Resolver
	MPIReferences        mpiapi.ReferenceRecorder
	MPIIdentitySnapshots mpiapi.Snapshotter
	MPIReferenceGroups   mpiapi.ReferenceGroupResolver
	AuthorizeDoctor      func(context.Context, *gorm.DB, string, string, string, string, string, time.Time) (json.RawMessage, error)
	ResolveCatalog       func(context.Context, *gorm.DB, string, string, string, time.Time) (json.RawMessage, error)
	ResolveDrug          func(context.Context, *gorm.DB, string, string, time.Time) (json.RawMessage, error)
	ResolveTemplate      func(context.Context, *gorm.DB, string, string) (json.RawMessage, error)
	ListReferences       func(context.Context, *gorm.DB, string, string, time.Time, int, int) ([]json.RawMessage, error)
	// CareTeam resolves a consultant or co-care doctor of an episode (F3).
	CareTeam func(ctx context.Context, tx *gorm.DB, facility, encounter, user string) (frontdeskapi.CareTeamMember, error)
}

// SetCareTeam wires the episode owner after both services exist (F3).
func (s *Service) SetCareTeam(fn func(ctx context.Context, tx *gorm.DB, facility, encounter, user string) (frontdeskapi.CareTeamMember, error)) {
	s.ports.CareTeam = fn
}

// Team access (F3) is opt-in per route: a consultant may only read the routes
// marked teamRead; a co-care doctor may also write on routes marked teamWrite.
// Every other route stays limited to the responsible doctor.
type teamAccessKey struct{}

func teamRead(ctx context.Context) context.Context {
	return context.WithValue(ctx, teamAccessKey{}, "read")
}
func teamWrite(ctx context.Context) context.Context {
	return context.WithValue(ctx, teamAccessKey{}, "write")
}
func teamLevel(ctx context.Context) string { v, _ := ctx.Value(teamAccessKey{}).(string); return v }

type Service struct {
	db     *gorm.DB
	ports  Ports
	visits ProcedurePorts
	now    func() time.Time
}

func New(db *gorm.DB, ports Ports) *Service {
	return &Service{db: db, ports: ports, now: func() time.Time { return time.Now().UTC() }}
}

type ContextInput struct {
	EncounterID       string `json:"encounter_id"`
	PatientID         string `json:"patient_id"`
	PatientVersion    int64  `json:"patient_version"`
	EncounterVersion  int64  `json:"encounter_version"`
	IdentityConfirmed bool   `json:"identity_confirmed"`
}
type ClinicalContext struct {
	Encounter frontdeskapi.EncounterReference `json:"encounter"`
	Patient   mpiapi.IdentitySnapshot         `json:"patient"`
	Doctor    json.RawMessage                 `json:"doctor"`
	// StaffID is the acting doctor: the DPJP, or the care-team doctor.
	StaffID string `json:"staff_id"`
	// TeamRole is empty for the DPJP, else "consultant" or "co_care".
	TeamRole string `json:"team_role,omitempty"`
}
type problem struct {
	Status        int
	Code, Message string
}

func (e *problem) Error() string  { return e.Code }
func emrInvalid(m string) error   { return &problem{422, "INVALID_EMR_DATA", m} }
func emrConflict(m string) error  { return &problem{409, "EMR_CONFLICT", m} }
func emrForbidden(m string) error { return &problem{403, "EMR_FORBIDDEN", m} }

var emrUUID = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
var emrCode = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$`)

func emrID() string                       { id, _ := audit.NewID(); return id }
func emrText(v string, min, max int) bool { return len(strings.TrimSpace(v)) >= min && len(v) <= max }
func emrVersion(current, in int64) error {
	if in < 1 {
		return emrInvalid("Versi wajib diisi.")
	}
	if current != in {
		return emrConflict("Data berubah. Muat ulang dan tinjau kembali konteks pasien.")
	}
	return nil
}
func emrTx(tx *gorm.DB) bool {
	if tx == nil || tx.Statement == nil {
		return false
	}
	_, ok := tx.Statement.ConnPool.(gorm.TxCommitter)
	return ok
}
func (s *Service) event(ctx context.Context, tx *gorm.DB, p identityapi.Principal, action, kind, id, requestID string) error {
	return audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: kind, ObjectID: id, RequestID: requestID, Outcome: "success"})
}

// authorize is mandatory even for reads and idempotent replays. Permission at
// the HTTP layer never substitutes for the current assigned-doctor relation.
func (s *Service) authorize(ctx context.Context, tx *gorm.DB, p identityapi.Principal, encID string, in *ContextInput, reference string) (ClinicalContext, error) {
	var result ClinicalContext
	if !emrTx(tx) || !emrUUID.MatchString(encID) || s.ports.Encounters == nil || s.ports.AuthorizeDoctor == nil || s.ports.MPIResolver == nil || s.ports.MPIIdentitySnapshots == nil {
		return result, emrInvalid("Konteks klinis atau transaksi belum tersedia.")
	}
	ref, e := s.ports.Encounters.LookupEncounter(ctx, tx, p.FacilityID, strings.ToLower(encID))
	if e != nil {
		return result, e
	}
	staffID, role := ref.DoctorStaffID, ""
	var doctor json.RawMessage
	if ref.DoctorUserID == "" || !strings.EqualFold(ref.DoctorUserID, p.ID) {
		level := teamLevel(ctx)
		if level == "" || s.ports.CareTeam == nil {
			return result, emrForbidden("Hanya dokter penanggung jawab kunjungan yang masih berwenang dapat mengakses RME ini.")
		}
		member, e := s.ports.CareTeam(ctx, tx, p.FacilityID, ref.ID, p.ID)
		if e != nil {
			return result, emrForbidden("Hanya dokter penanggung jawab atau dokter konsultasi/rawat bersama yang aktif dapat mengakses RME ini.")
		}
		if (in != nil || level == "write") && (level != "write" || member.Role != "co_care") {
			return result, emrForbidden("Dokter konsulen hanya dapat membaca RME. Dokter rawat bersama hanya dapat menulis catatan dokter miliknya.")
		}
		staffID, role, doctor = member.StaffID, member.Role, member.Snapshot
	} else {
		var e error
		doctor, e = s.ports.AuthorizeDoctor(ctx, tx, p.FacilityID, p.ID, ref.DoctorStaffID, ref.UnitID, ref.ActionCode, s.now())
		if e != nil {
			return result, emrForbidden("Penugasan, credential atau privilege dokter tidak lagi sah.")
		}
	}
	if in != nil {
		if !in.IdentityConfirmed || !strings.EqualFold(in.EncounterID, ref.ID) || !emrUUID.MatchString(in.PatientID) || in.EncounterVersion != ref.Version {
			return result, emrConflict("Konteks kunjungan berubah atau identitas belum dikonfirmasi.")
		}
		if ref.AdministrativeStatus == "cancelled" {
			return result, emrConflict("Kunjungan dibatalkan; catatan lama tetap dapat dibaca.")
		}
		if reference != "" {
			if s.ports.MPIReferences == nil {
				return result, emrInvalid("Pencatatan referensi MPI belum tersedia.")
			}
			if e = s.ports.MPIReferences.RecordReferenceUse(ctx, tx, p.FacilityID, ref.OriginalPatientID, "emr", reference); e != nil {
				return result, e
			}
		}
	}
	resolution, e := s.ports.MPIResolver.ResolveReference(ctx, tx, p.FacilityID, ref.OriginalPatientID)
	if e != nil {
		return result, e
	}
	if in != nil && (!strings.EqualFold(in.PatientID, ref.OriginalPatientID) && !strings.EqualFold(in.PatientID, resolution.CanonicalPatientID) || in.PatientVersion != resolution.Version) {
		return result, emrConflict("Identitas pasien berubah atau berbeda. Muat ulang konteks sebelum menulis.")
	}
	snapshot, e := s.ports.MPIIdentitySnapshots.SnapshotReference(ctx, tx, p.FacilityID, ref.OriginalPatientID)
	if e != nil {
		return result, e
	}
	result = ClinicalContext{Encounter: ref, Patient: snapshot, Doctor: doctor, StaffID: staffID, TeamRole: role}
	return result, nil
}

type emrRequest struct {
	FacilityID  string
	ActorID     string
	Operation   string
	RequestKey  string
	PayloadHash string
	Result      json.RawMessage `gorm:"type:jsonb"`
	HTTPStatus  int
	CreatedAt   time.Time
}

func (emrRequest) TableName() string { return "emr.requests" }
func (s *Service) operation(ctx context.Context, p identityapi.Principal, operation, key string, input any, status int, fn func(*gorm.DB) (any, error)) (json.RawMessage, int, bool, error) {
	if !emrUUID.MatchString(p.FacilityID) || !emrUUID.MatchString(p.ID) || len(key) < 8 || len(key) > 128 || strings.ContainsAny(key, "\r\n\x00") {
		return nil, 0, false, emrInvalid("Key idempotensi stabil 8–128 karakter wajib diisi.")
	}
	encoded, e := json.Marshal(input)
	if e != nil {
		return nil, 0, false, e
	}
	sum := sha256.Sum256(encoded)
	hash := hex.EncodeToString(sum[:])
	var result json.RawMessage
	replayed := false
	code := status
	e = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?,0))`, "emr:"+strings.ToLower(p.FacilityID)).Error; err != nil {
			return err
		}
		if err := identityapi.ValidateUser(ctx, tx, p.FacilityID, p.ID); err != nil {
			return emrForbidden("Petugas tidak aktif.")
		}
		// Callers run a read authorization before operation. Replays additionally
		// revalidate the same context without new writes using this bound input.
		var contextInput ContextInput
		_ = json.Unmarshal(encoded, &contextInput)
		if contextInput.EncounterID != "" {
			if _, err := s.authorize(ctx, tx, p, contextInput.EncounterID, nil, ""); err != nil {
				return err
			}
		}
		var old emrRequest
		err := tx.Where("facility_id=? AND actor_id=? AND operation=? AND request_key=?", p.FacilityID, p.ID, operation, key).Take(&old).Error
		if err == nil {
			if old.PayloadHash != hash {
				return emrConflict("Key aksi telah dipakai dengan isi berbeda.")
			}
			result = old.Result
			replayed = true
			code = 200
			return s.event(ctx, tx, p, "emr.request.replayed", "emr_request", operation, "")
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
		return tx.Create(&emrRequest{FacilityID: p.FacilityID, ActorID: p.ID, Operation: operation, RequestKey: key, PayloadHash: hash, Result: result, HTTPStatus: status, CreatedAt: s.now()}).Error
	})
	return result, code, replayed, e
}
func emrRespond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func emrFailure(w http.ResponseWriter, e error) {
	var p *problem
	if errors.As(e, &p) {
		emrRespond(w, p.Status, map[string]any{"error": map[string]string{"code": p.Code, "message": p.Message}})
		return
	}
	if errors.Is(e, gorm.ErrRecordNotFound) {
		emrRespond(w, 404, map[string]any{"error": map[string]string{"code": "EMR_NOT_FOUND", "message": "Data RME tidak ditemukan dalam fasilitas ini."}})
		return
	}
	var state interface{ SQLState() string }
	if errors.As(e, &state) && (state.SQLState() == "23505" || state.SQLState() == "23514" || state.SQLState() == "23503") {
		emrRespond(w, 409, map[string]any{"error": map[string]string{"code": "EMR_CONSTRAINT", "message": "Versi, referensi atau data historis bertentangan."}})
		return
	}
	emrRespond(w, 503, map[string]any{"error": map[string]string{"code": "EMR_UNAVAILABLE", "message": "Layanan RME belum tersedia."}})
}
func emrDecode(w http.ResponseWriter, r *http.Request, v any) bool {
	media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		emrFailure(w, &problem{415, "JSON_REQUIRED", "Gunakan JSON."})
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 96<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || !errors.Is(d.Decode(new(any)), io.EOF) {
		emrFailure(w, emrInvalid("Isi JSON tidak valid."))
		return false
	}
	return true
}
func emrPrincipal(w http.ResponseWriter, r *http.Request) (identityapi.Principal, bool) {
	p, ok := identityapi.PrincipalFromContext(r.Context())
	if !ok {
		emrFailure(w, &problem{401, "UNAUTHENTICATED", "Silakan masuk."})
	}
	return p, ok
}
func emrPage(r *http.Request) (int, int, error) {
	limit, offset := 50, 0
	for k, out := range map[string]*int{"limit": &limit, "offset": &offset} {
		if v := r.URL.Query().Get(k); v != "" {
			n, e := strconv.Atoi(v)
			if e != nil {
				return 0, 0, emrInvalid("Pagination tidak valid.")
			}
			*out = n
		}
	}
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return 0, 0, emrInvalid("Limit1–100 dan offset0–100000.")
	}
	return limit, offset, nil
}
func (s *Service) mutationHTTP(w http.ResponseWriter, r *http.Request, p identityapi.Principal, operation, key string, input any, status int, fn func(*gorm.DB) (any, error)) {
	result, code, replayed, e := s.operation(r.Context(), p, operation, key, input, status, fn)
	if e != nil {
		emrFailure(w, e)
		return
	}
	emrRespond(w, code, map[string]any{"item": result, "replayed": replayed})
}
