package frontdesk

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	"aluraya/backend/internal/platform/audit"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type UnitRef struct {
	ID       string          `json:"id"`
	Code     string          `json:"code"`
	Name     string          `json:"name"`
	Version  int64           `json:"version"`
	Snapshot json.RawMessage `json:"snapshot"`
}
type DoctorRef struct {
	ID         string          `json:"id"`
	UserID     string          `json:"user_id"`
	Name       string          `json:"name"`
	Profession string          `json:"profession"`
	UnitID     string          `json:"unit_id"`
	ActionCode string          `json:"action_code"`
	Version    int64           `json:"version"`
	Snapshot   json.RawMessage `json:"snapshot"`
}
type Ports struct {
	ResolveUnit           func(context.Context, *gorm.DB, string, string) (UnitRef, error)
	ResolveDoctor         func(context.Context, *gorm.DB, string, string, string, string, time.Time, time.Time) (DoctorRef, error)
	ResolveDoctorIdentity func(context.Context, *gorm.DB, string, string) (DoctorRef, error)
	ResolveCoverage       func(context.Context, *gorm.DB, string, string, string, string, time.Time) (json.RawMessage, error)
	MPIResolver           mpiapi.Resolver
	MPIReferences         mpiapi.ReferenceRecorder
	MPIIdentitySnapshots  mpiapi.Snapshotter
	MPIReferenceGroups    mpiapi.ReferenceGroupResolver
}
type Service struct {
	db    *gorm.DB
	ports Ports
	now   func() time.Time
	// boardStages fills visit stages on the outpatient board (A2).
	boardStages BoardStageReader
	// dutyUnits limits the nurse board to units on duty (A3).
	dutyUnits DutyUnitReader
	// visitTimes adds pharmacy and billing times of a visit (I2).
	visitTimes VisitTimeReader
}

func New(db *gorm.DB, ports Ports) *Service {
	return &Service{db: db, ports: ports, now: func() time.Time { return time.Now().UTC() }}
}

type frontdeskProblem struct {
	Status        int
	Code, Message string
}

func (e *frontdeskProblem) Error() string { return e.Code }
func fdInvalid(message string) error {
	return &frontdeskProblem{422, "INVALID_FRONTDESK_DATA", message}
}
func fdConflict(message string) error  { return &frontdeskProblem{409, "FRONTDESK_CONFLICT", message} }
func fdForbidden(message string) error { return &frontdeskProblem{403, "FRONTDESK_FORBIDDEN", message} }

var fdUUID = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
var fdCode = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,63}$`)

func fdText(v string, min, max int) bool { return len(strings.TrimSpace(v)) >= min && len(v) <= max }
func fdVersion(current, in int64) error {
	if in < 1 {
		return fdInvalid("Versi wajib diisi.")
	}
	if current != in {
		return fdConflict("Data telah berubah; muat ulang sebelum melanjutkan.")
	}
	return nil
}

// All Frontdesk writes serialize within one facility before locking any row.
// This explicit pilot tradeoff keeps capacity and doctor leave authoritative.
func fdLockFacility(ctx context.Context, tx *gorm.DB, facility string) error {
	if !fdUUID.MatchString(facility) {
		return fdInvalid("Fasilitas tidak valid.")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return fdInvalid("Transaksi SQL sebenarnya wajib digunakan.")
	}
	return tx.WithContext(ctx).Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?,0))`, "frontdesk:"+strings.ToLower(facility)).Error
}
func (s *Service) event(ctx context.Context, tx *gorm.DB, p identityapi.Principal, action, kind, id, requestID string) error {
	return audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: kind, ObjectID: id, RequestID: requestID, Outcome: "success"})
}
func (s *Service) lockSchedule(ctx context.Context, tx *gorm.DB, facility, id string) (Schedule, error) {
	var item Schedule
	if !fdUUID.MatchString(id) {
		return item, fdInvalid("Jadwal harus UUID valid.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", facility, id).Take(&item).Error
	return item, e
}
func fdRespond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func fdFailure(w http.ResponseWriter, err error) {
	var p *frontdeskProblem
	if errors.As(err, &p) {
		fdRespond(w, p.Status, map[string]any{"error": map[string]string{"code": p.Code, "message": p.Message}})
		return
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		fdRespond(w, 404, map[string]any{"error": map[string]string{"code": "FRONTDESK_NOT_FOUND", "message": "Data tidak ditemukan pada fasilitas ini."}})
		return
	}
	var state interface{ SQLState() string }
	if errors.As(err, &state) && (state.SQLState() == "23505" || state.SQLState() == "23503" || state.SQLState() == "23514") {
		fdRespond(w, 409, map[string]any{"error": map[string]string{"code": "FRONTDESK_CONSTRAINT", "message": "Referensi, kuota atau perubahan status bertentangan dengan data terbaru."}})
		return
	}
	fdRespond(w, 503, map[string]any{"error": map[string]string{"code": "FRONTDESK_UNAVAILABLE", "message": "Layanan pendaftaran belum tersedia."}})
}
func fdDecode(w http.ResponseWriter, r *http.Request, v any) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		fdFailure(w, &frontdeskProblem{415, "JSON_REQUIRED", "Gunakan JSON."})
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 96<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || !errors.Is(d.Decode(new(any)), io.EOF) {
		fdFailure(w, fdInvalid("Isi JSON tidak valid."))
		return false
	}
	return true
}
func fdPrincipal(w http.ResponseWriter, r *http.Request) (identityapi.Principal, bool) {
	p, ok := identityapi.PrincipalFromContext(r.Context())
	if !ok {
		fdFailure(w, &frontdeskProblem{401, "UNAUTHENTICATED", "Silakan masuk."})
	}
	return p, ok
}
func fdPagination(r *http.Request) (int, int, error) {
	limit, offset := 50, 0
	for k, out := range map[string]*int{"limit": &limit, "offset": &offset} {
		if v := r.URL.Query().Get(k); v != "" {
			n, e := strconv.Atoi(v)
			if e != nil {
				return 0, 0, fdInvalid("Pagination tidak valid.")
			}
			*out = n
		}
	}
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return 0, 0, fdInvalid("Limit1–100 dan offset0–100000.")
	}
	return limit, offset, nil
}
