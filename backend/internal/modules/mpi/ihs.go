package mpi

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/httpserver"
	"aluraya/backend/internal/platform/satusehat"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// IHSProvider queries a facility's sandbox patient directory. Only an explicit
// lookup may call the provider. Reading MPI and check-in never initiate an exchange.
type IHSProvider interface {
	ModeForFacility(facilityID string) string
	LookupNIK(ctx context.Context, facilityID, nik string) (status, ihsID string, err error)
}

// SetIHSProvider is called once by the application at startup.
func (s *Service) SetIHSProvider(provider IHSProvider) { s.ihs = provider }

const ihsLease = 2 * time.Minute

var ihsFHIRID = regexp.MustCompile(`^[A-Za-z0-9.-]{1,64}$`)

type ihsCheck struct {
	FacilityID     string
	PatientID      string
	Environment    string
	Revision       int64
	PatientVersion int64
	IdentifierID   string
	Status         string
	StartedAt      time.Time
	CheckedAt      *time.Time
	ActorID        string
}

func (ihsCheck) TableName() string { return "mpi.ihs_checks" }

type ihsBinding struct {
	FacilityID  string
	PatientID   string
	Environment string
	IHSID       string `gorm:"column:ihs_id"`
	CreatedAt   time.Time
}

func (ihsBinding) TableName() string { return "mpi.ihs_bindings" }

type ihsView struct {
	Mode           string     `json:"mode"`
	Status         string     `json:"status"`
	PatientVersion int64      `json:"patient_version"`
	Revision       int64      `json:"revision"`
	IHSID          string     `json:"ihs_id,omitempty"`
	CheckedAt      *time.Time `json:"checked_at,omitempty"`
	CanLookup      bool       `json:"can_lookup"`
}

type ihsCommand struct {
	PatientVersion int64  `json:"patient_version"`
	Revision       *int64 `json:"revision"` // zero represents the first lookup
}

type ihsSource struct {
	ID      string
	Version int64
	Status  string
}
type ihsState struct {
	patient  ihsSource
	nik      Identifier
	nikCount int
	check    ihsCheck
	boundID  string
	mode     string
}

// Every writer of identifiers and every merge locks the patient first. Take
// that same lock before reading the NIK and the lookup revision.
func (s *Service) ihsState(ctx context.Context, tx *gorm.DB, facility, id string, write bool) (ihsState, error) {
	st := ihsState{mode: "disabled"}
	if !mpiUUID.MatchString(id) {
		return st, mpiInvalid("ID pasien harus UUID.")
	}
	strength := "SHARE"
	if write {
		strength = "UPDATE"
	}
	q := tx.WithContext(ctx)
	if err := q.Table("mpi.patients").Select("id,version,status").Clauses(clause.Locking{Strength: strength}).
		Where("facility_id=? AND id=?", facility, id).Take(&st.patient).Error; err != nil {
		return st, err
	}
	if s.ihs != nil && s.ihs.ModeForFacility(facility) == "sandbox" {
		st.mode = "sandbox"
	}
	var niks []Identifier
	if err := q.Select("id,value").Where("facility_id=? AND patient_id=? AND active AND system='nik'", facility, id).
		Order("id").Limit(2).Find(&niks).Error; err != nil {
		return st, err
	}
	st.nikCount = len(niks)
	if st.nikCount == 1 {
		st.nik = niks[0]
	}
	match := "facility_id=? AND patient_id=? AND environment='sandbox'"
	if err := q.Where(match, facility, id).Take(&st.check).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return st, err
	}
	if st.check.Status == "matched" {
		var b ihsBinding
		if err := q.Where(match, facility, id).Take(&b).Error; err != nil {
			return st, err
		}
		st.boundID = b.IHSID
	}
	return st, nil
}

func (st ihsState) view(now time.Time) ihsView {
	v := ihsView{Mode: st.mode, Status: "unchecked", PatientVersion: st.patient.Version, Revision: st.check.Revision}
	switch {
	case st.patient.Status != "active":
		v.Status = "merged"
	case st.nikCount == 0:
		v.Status = "no_nik"
	case st.nikCount != 1:
		v.Status = "multiple_nik"
	default:
		if st.mode == "sandbox" && !satusehat.IsSandboxNIK(st.nik.Value) {
			v.Status = "sandbox_only"
			return v
		}
		v.CanLookup = st.mode == "sandbox"
		if st.check.Revision == 0 {
			return v
		}
		if st.check.PatientVersion != st.patient.Version || st.check.IdentifierID != st.nik.ID {
			v.Status = "stale"
			return v
		}
		v.Status = st.check.Status
		if v.Status == "in_progress" {
			if now.Before(st.check.StartedAt.Add(ihsLease)) {
				v.CanLookup = false
			} else {
				v.Status = "unavailable"
			}
			return v
		}
		v.CheckedAt = st.check.CheckedAt
		if v.Status == "matched" {
			v.IHSID = st.boundID
		}
	}
	return v
}

// CurrentSandboxIHS supplies the current subject for an outbound registration.
// Read under the caller's transaction so editing or merging the patient cannot
// race the reservation of a new publication. A historic sandbox match remains
// readable in MPI when disabled, but is ineligible for a new publication.
func (s *Service) CurrentSandboxIHS(ctx context.Context, tx *gorm.DB, facility, patientID string) (string, int64, error) {
	if tx == nil {
		return "", 0, mpiInvalid("Gunakan transaksi untuk membaca identitas pengiriman.")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return "", 0, mpiInvalid("Gunakan transaksi untuk membaca identitas pengiriman.")
	}
	st, err := s.ihsState(ctx, tx, facility, patientID, false)
	if err != nil {
		return "", 0, err
	}
	view := st.view(s.now())
	if view.Mode != "sandbox" || view.Status != "matched" {
		return "", view.PatientVersion, nil
	}
	return view.IHSID, view.PatientVersion, nil
}

func (s *Service) ihsStatusHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := mpiPrincipal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	var view ihsView
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		st, err := s.ihsState(r.Context(), tx, p.FacilityID, id, false)
		if err != nil {
			return err
		}
		view = st.view(s.now())
		return s.writeAudit(r.Context(), tx, p, "mpi.ihs.read", "patient", st.patient.ID, httpserver.RequestID(r.Context()))
	})
	if err != nil {
		mpiFailure(w, err)
		return
	}
	mpiRespond(w, 200, view)
}

func (s *Service) beginIHS(ctx context.Context, p identityapi.Principal, id string, in ihsCommand, requestID string) (ihsState, error) {
	var st ihsState
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		st, err = s.ihsState(ctx, tx, p.FacilityID, id, true)
		if err != nil {
			return err
		}
		now := s.now()
		view := st.view(now)
		if view.PatientVersion != in.PatientVersion || view.Revision != *in.Revision {
			return mpiConflict("Identitas atau pemeriksaan IHS sudah berubah. Muat ulang status pasien.")
		}
		if !view.CanLookup {
			return mpiConflict("Pemeriksaan IHS belum dapat dilakukan. Muat ulang status pasien.")
		}
		st.check = ihsCheck{FacilityID: p.FacilityID, PatientID: st.patient.ID, Environment: "sandbox", Revision: view.Revision + 1,
			PatientVersion: st.patient.Version, IdentifierID: st.nik.ID, Status: "in_progress", StartedAt: now, ActorID: p.ID}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "facility_id"}, {Name: "patient_id"}, {Name: "environment"}},
			DoUpdates: clause.AssignmentColumns([]string{"revision", "patient_version", "identifier_id", "status", "started_at", "checked_at", "actor_id"})}).Create(&st.check).Error; err != nil {
			return err
		}
		return s.writeAudit(ctx, tx, p, "mpi.ihs.started", "patient", st.patient.ID, requestID)
	})
	return st, err
}

func ihsOutcome(status, id string, lookupErr error) (string, string) {
	if lookupErr != nil {
		return "unavailable", ""
	}
	switch status {
	case "matched":
		if ihsFHIRID.MatchString(id) {
			return status, id
		}
	case "not_found", "needs_review", "unavailable":
		return status, ""
	}
	return "unavailable", ""
}

// The unique constraints serialize candidates for different MPI records too.
// A divergent previous binding is durable and requires identity review.
func reserveIHS(tx *gorm.DB, b ihsBinding) (bool, error) {
	q := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&b)
	if q.Error != nil {
		return false, q.Error
	}
	if q.RowsAffected == 1 {
		return true, nil
	}
	var n int64
	err := tx.Model(&ihsBinding{}).Where("facility_id=? AND patient_id=? AND environment=? AND ihs_id=?", b.FacilityID, b.PatientID, b.Environment, b.IHSID).Count(&n).Error
	return n == 1, err
}

func (s *Service) finishIHS(ctx context.Context, p identityapi.Principal, started ihsState, status, id, requestID string) (ihsView, error) {
	var view ihsView
	var discarded bool
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		st, err := s.ihsState(ctx, tx, p.FacilityID, started.patient.ID, true)
		if err != nil {
			return err
		}
		if st.check.Revision != started.check.Revision || st.check.Status != "in_progress" ||
			st.patient.Status != "active" || st.patient.Version != started.patient.Version || st.nikCount != 1 || st.nik.ID != started.nik.ID {
			discarded = true
			return s.writeAudit(ctx, tx, p, "mpi.ihs.discarded", "patient", st.patient.ID, requestID)
		}
		now := s.now()
		if status == "matched" {
			ok, err := reserveIHS(tx, ihsBinding{FacilityID: p.FacilityID, PatientID: st.patient.ID, Environment: "sandbox", IHSID: id, CreatedAt: now})
			if err != nil {
				return err
			}
			if ok {
				st.boundID = id
			} else {
				status = "needs_review"
			}
		}
		if err := tx.Model(&ihsCheck{}).Where("facility_id=? AND patient_id=? AND environment='sandbox'", p.FacilityID, st.patient.ID).
			Updates(map[string]any{"status": status, "checked_at": now}).Error; err != nil {
			return err
		}
		st.check.Status, st.check.CheckedAt = status, &now
		view = st.view(now)
		return s.writeAudit(ctx, tx, p, "mpi.ihs."+status, "patient", st.patient.ID, requestID)
	})
	if err == nil && discarded {
		return ihsView{}, mpiConflict("Identitas atau pemeriksaan IHS sudah berubah. Muat ulang status pasien.")
	}
	return view, err
}

func (s *Service) ihsLookupHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := mpiPrincipal(w, r)
	if !ok {
		return
	}
	var in ihsCommand
	if !mpiDecode(w, r, &in) {
		return
	}
	if in.PatientVersion < 1 || in.Revision == nil || *in.Revision < 0 {
		mpiFailure(w, mpiInvalid("Versi pasien dan revisi pemeriksaan IHS diperlukan."))
		return
	}
	reqID := httpserver.RequestID(r.Context())
	st, err := s.beginIHS(r.Context(), p, r.PathValue("id"), in, reqID)
	if err != nil {
		mpiFailure(w, err)
		return
	}
	status, id := ihsOutcome(s.ihs.LookupNIK(r.Context(), p.FacilityID, st.nik.Value))
	// Finish the durable attempt even if the caller disconnected during the read.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	defer cancel()
	view, err := s.finishIHS(ctx, p, st, status, id, reqID)
	if err != nil {
		mpiFailure(w, err)
		return
	}
	mpiRespond(w, 200, view)
}
