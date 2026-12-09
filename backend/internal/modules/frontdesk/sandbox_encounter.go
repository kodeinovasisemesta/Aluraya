package frontdesk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/satusehat"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SandboxEncounterProvider interface {
	ModeForFacility(string) string
	EncounterMapping(facility, unit, staff string) (satusehat.EncounterMapping, bool)
	CanReconcileEncounter(facility string, input satusehat.EncounterInput) bool
	CreateEncounter(context.Context, string, satusehat.EncounterInput) satusehat.EncounterOutcome
	ReconcileEncounter(context.Context, string, satusehat.EncounterInput) satusehat.EncounterOutcome
}

type SandboxPatientLookup func(context.Context, *gorm.DB, string, string) (string, int64, error)

type sandboxRegistration struct {
	*Service
	provider SandboxEncounterProvider
	patient  SandboxPatientLookup
}

type registrationAttempt struct {
	FacilityID  string
	EncounterID string
	Revision    int64
	Action      string
	Source      satusehat.EncounterInput `gorm:"serializer:json;type:jsonb"`
	SourceHash  string
	Status      string
	ResultCode  string
	ActorID     string
	StartedAt   time.Time
	FinishedAt  *time.Time
}

func (registrationAttempt) TableName() string { return "frontdesk.sandbox_encounter_attempts" }

type registrationReceipt struct {
	FacilityID     string
	EncounterID    string
	Revision       int64
	OrganizationID string
	PartnerID      string
	PartnerVersion string
	ConfirmedAt    time.Time
}

func (registrationReceipt) TableName() string { return "frontdesk.sandbox_encounter_receipts" }

type registrationView struct {
	Mode            string     `json:"mode"`
	Status          string     `json:"status"`
	ResultCode      string     `json:"result_code,omitempty"`
	Blockers        []string   `json:"blockers"`
	CanSend         bool       `json:"can_send"`
	CanReconcile    bool       `json:"can_reconcile"`
	SourceChanged   bool       `json:"source_changed"`
	ReviewToken     string     `json:"review_token"`
	PartnerID       string     `json:"partner_id,omitempty"`
	PartnerVersion  string     `json:"partner_version,omitempty"`
	UpdatedAt       *time.Time `json:"updated_at,omitempty"`
	DoctorStartedAt *time.Time `json:"doctor_started_at,omitempty"`
}

type registrationCommand struct {
	Action      string `json:"action"`
	ReviewToken string `json:"review_token"`
}

type registrationState struct {
	view    registrationView
	input   satusehat.EncounterInput
	hash    string
	attempt registrationAttempt
}

func registrationHash(values ...any) (string, error) {
	b, err := json.Marshal(values)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

// A lost process can leave either network operation unfinished. Recovery
// always searches the remote namespace. It never repeats a create.
const registrationLease = 2 * time.Minute

func (s sandboxRegistration) state(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, write bool) (registrationState, error) {
	if !p.HasPermission("frontdesk.read") || !p.HasPermission("integrations.read") {
		return registrationState{}, fdForbidden("Akses status integrasi kunjungan diperlukan.")
	}
	manage := p.HasPermission("integrations.manage")
	if write && !manage {
		return registrationState{}, fdForbidden("Kewenangan mengelola integrasi diperlukan.")
	}
	return s.registrationState(ctx, tx, p.FacilityID, id, write, manage)
}

func (s sandboxRegistration) registrationState(ctx context.Context, tx *gorm.DB, facility, id string, write, manage bool) (registrationState, error) {
	st := registrationState{view: registrationView{Mode: "disabled", Status: "not_sent", Blockers: []string{}}}
	v := &st.view
	if !fdUUID.MatchString(id) {
		return st, fdInvalid("ID kunjungan harus UUID.")
	}
	lock := "SHARE"
	if write {
		if err := fdLockFacility(ctx, tx, facility); err != nil {
			return st, err
		}
		lock = "UPDATE"
	}
	var encounter Encounter
	err := tx.WithContext(ctx).Select("id, facility_id, canonical_patient_id, unit_id, doctor_staff_id, registered_at, administrative_status").
		Clauses(clause.Locking{Strength: lock}).Where("facility_id=? AND id=? AND encounter_kind='outpatient'", facility, id).Take(&encounter).Error
	if err != nil {
		return st, err
	}
	if s.provider != nil {
		v.Mode = s.provider.ModeForFacility(facility)
	}
	st.input = satusehat.EncounterInput{EncounterID: encounter.ID, UnitID: encounter.UnitID, StaffID: encounter.DoctorStaffID, RegisteredAt: encounter.RegisteredAt.UTC()}
	var patientVersion int64
	if v.Mode != "sandbox" {
		v.Mode = "disabled"
		v.Blockers = append(v.Blockers, "connector_disabled")
	} else {
		var mapped bool
		st.input.Mapping, mapped = s.provider.EncounterMapping(facility, encounter.UnitID, encounter.DoctorStaffID)
		if !mapped {
			v.Blockers = append(v.Blockers, "mapping_missing")
		}
		if s.patient != nil {
			st.input.PatientIHS, patientVersion, err = s.patient(ctx, tx, facility, encounter.CanonicalPatientID)
			if err != nil {
				return st, err
			}
		}
		if st.input.PatientIHS == "" || patientVersion < 1 {
			v.Blockers = append(v.Blockers, "ihs_missing")
		} else if mapped && !s.provider.CanReconcileEncounter(facility, st.input) {
			v.Blockers = append(v.Blockers, "registration_invalid")
		}
	}
	cancelled := encounter.AdministrativeStatus == "cancelled"
	if cancelled {
		v.Blockers = append(v.Blockers, "encounter_cancelled")
	}
	// A completed visit can still report the original arrival. Payer updates
	// and later clinical documents do not change the registration payload.
	st.hash, err = registrationHash(encounter.CanonicalPatientID, patientVersion, cancelled, st.input)
	if err != nil {
		return st, err
	}
	q := tx.WithContext(ctx).Where("facility_id=? AND encounter_id=?", facility, encounter.ID)
	var receipt registrationReceipt
	if err := q.Session(&gorm.Session{}).Take(&receipt).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return st, err
	}
	attempts := q.Session(&gorm.Session{})
	if receipt.Revision > 0 {
		attempts = attempts.Where("revision=?", receipt.Revision)
	} else {
		attempts = attempts.Order("revision DESC")
	}
	if err := attempts.Take(&st.attempt).Error; err != nil && (!errors.Is(err, gorm.ErrRecordNotFound) || receipt.Revision > 0) {
		return st, err
	}
	a := st.attempt
	eligible := len(v.Blockers) == 0 && manage
	v.CanSend = eligible
	if a.Revision > 0 {
		v.Status, v.ResultCode, v.UpdatedAt = a.Status, a.ResultCode, a.FinishedAt
		if v.UpdatedAt == nil {
			v.UpdatedAt = &a.StartedAt
		}
		if (v.Status == "sending" || v.Status == "reconciling") && !s.now().Before(a.StartedAt.Add(registrationLease)) {
			v.Status = "unknown"
		}
		v.SourceChanged = v.Mode == "sandbox" && st.hash != a.SourceHash
		if v.SourceChanged {
			v.Blockers = append(v.Blockers, "source_changed")
		}
		v.CanSend = eligible && v.Status == "rejected"
		v.CanReconcile = manage && v.Mode == "sandbox" && (v.Status == "unknown" || v.Status == "needs_review") && s.provider.CanReconcileEncounter(facility, a.Source)
	}
	if receipt.Revision > 0 {
		v.Status, v.PartnerID, v.PartnerVersion = "accepted", receipt.PartnerID, receipt.PartnerVersion
		v.UpdatedAt = &receipt.ConfirmedAt
		v.CanSend, v.CanReconcile = false, false
	}
	v.ReviewToken, err = registrationHash(facility, encounter.ID, st.hash, v.Mode, v.Status, a.Revision, v.CanSend, v.CanReconcile)
	return st, err
}

func (s sandboxRegistration) read(ctx context.Context, p identityapi.Principal, id, requestID string) (registrationView, error) {
	var st registrationState
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		st, err = s.state(ctx, tx, p, id, false)
		if err != nil {
			return err
		}
		return s.event(ctx, tx, p, "frontdesk.sandbox_encounter.read", "frontdesk_encounter", id, requestID)
	})
	return st.view, err
}

// SandboxConditionEncounter reads local registration evidence in the caller's
// clinical transaction. EMR checks the doctor's relationship before using it.
func (s *Service) SandboxConditionEncounter(provider SandboxEncounterProvider, patient SandboxPatientLookup) func(context.Context, *gorm.DB, string, string) (frontdeskapi.SandboxConditionEncounter, error) {
	reg := sandboxRegistration{s, provider, patient}
	return func(ctx context.Context, tx *gorm.DB, facility, id string) (frontdeskapi.SandboxConditionEncounter, error) {
		var result frontdeskapi.SandboxConditionEncounter
		if tx == nil || tx.Statement == nil {
			return result, gorm.ErrInvalidTransaction
		}
		if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
			return result, gorm.ErrInvalidTransaction
		}
		state, err := reg.registrationState(ctx, tx, facility, id, false, false)
		if err != nil {
			return result, err
		}
		result.Blockers = state.view.Blockers
		if state.view.Status != "accepted" {
			result.Blockers = append(result.Blockers, "registration_unconfirmed")
			return result, nil
		}
		result.PartnerID = state.view.PartnerID
		result.Registration = state.attempt.Source
		return result, nil
	}
}

func (s sandboxRegistration) start(ctx context.Context, p identityapi.Principal, id, requestID string, cmd registrationCommand) (registrationView, registrationAttempt, error) {
	var st registrationState
	var a registrationAttempt
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		st, err = s.state(ctx, tx, p, id, true)
		if err != nil {
			return err
		}
		// A retried command after local commit can observe its receipt safely.
		if st.view.Status == "accepted" {
			return s.event(ctx, tx, p, "frontdesk.sandbox_encounter.replayed", "frontdesk_encounter", id, requestID)
		}
		if st.view.ReviewToken != cmd.ReviewToken {
			return fdConflict("Status atau sumber kunjungan berubah. Muat ulang sebelum melanjutkan.")
		}
		a = registrationAttempt{FacilityID: p.FacilityID, EncounterID: st.input.EncounterID, Revision: st.attempt.Revision + 1, Action: cmd.Action, ActorID: p.ID, StartedAt: s.now()}
		switch cmd.Action {
		case "send":
			if !st.view.CanSend {
				return fdConflict("Registrasi kunjungan ini belum dapat dikirim ke sandbox.")
			}
			a.Status, a.Source, a.SourceHash = "sending", st.input, st.hash
		case "reconcile":
			if !st.view.CanReconcile {
				return fdConflict("Pencarian konfirmasi kunjungan ini belum dapat dilakukan.")
			}
			a.Status, a.Source, a.SourceHash = "reconciling", st.attempt.Source, st.attempt.SourceHash
		default:
			return fdInvalid("Aksi pengiriman tidak dikenal.")
		}
		if err := tx.Create(&a).Error; err != nil {
			return err
		}
		return s.event(ctx, tx, p, "frontdesk.sandbox_encounter."+a.Status, "frontdesk_encounter", id, requestID)
	})
	return st.view, a, err
}

var partnerResourceID = regexp.MustCompile(`^[A-Za-z0-9.-]{1,64}$`)

func (s sandboxRegistration) finish(ctx context.Context, p identityapi.Principal, a registrationAttempt, out satusehat.EncounterOutcome, requestID string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := fdLockFacility(ctx, tx, p.FacilityID); err != nil {
			return err
		}
		// GET holds a shared lock on the encounter while reading the receipt
		// and its attempt. Publish both facts under the opposing row lock.
		var visit Encounter
		if err := tx.Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=?", a.EncounterID, a.FacilityID).Take(&visit).Error; err != nil {
			return err
		}
		now := s.now()
		status, code := "unknown", "unknown"
		switch out.Status {
		case "accepted":
			if !partnerResourceID.MatchString(out.ExternalID) || (out.ExternalVersion != "" && !partnerResourceID.MatchString(out.ExternalVersion)) {
				break
			}
			receipt := registrationReceipt{FacilityID: a.FacilityID, EncounterID: a.EncounterID, Revision: a.Revision, OrganizationID: a.Source.Mapping.OrganizationID, PartnerID: out.ExternalID, PartnerVersion: out.ExternalVersion, ConfirmedAt: now}
			q := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&receipt)
			if q.Error != nil {
				return q.Error
			}
			if q.RowsAffected == 0 {
				var same int64
				if err := tx.Model(&registrationReceipt{}).Where("facility_id=? AND encounter_id=? AND organization_id=? AND partner_id=?", a.FacilityID, a.EncounterID, receipt.OrganizationID, out.ExternalID).Count(&same).Error; err != nil {
					return err
				}
				if same == 0 {
					status, code = "needs_review", "needs_review"
					break
				}
			}
			status, code = "accepted", "created"
			if a.Action == "reconcile" {
				code = "found"
			}
		case "rejected":
			if a.Action == "send" {
				status, code = "rejected", "rejected"
			}
		case "needs_review":
			status, code = "needs_review", "needs_review"
		case "not_found", "unavailable":
			if a.Action == "reconcile" {
				code = out.Status
			}
		}
		q := tx.Model(&registrationAttempt{}).Where("facility_id=? AND encounter_id=? AND revision=? AND finished_at IS NULL", a.FacilityID, a.EncounterID, a.Revision).Updates(map[string]any{"finished_at": now, "status": status, "result_code": code})
		if q.Error != nil {
			return q.Error
		}
		if q.RowsAffected != 1 {
			return fdConflict("Pemeriksaan pengiriman sudah selesai. Muat ulang status.")
		}
		return s.event(ctx, tx, p, "frontdesk.sandbox_encounter."+code, "frontdesk_encounter", a.EncounterID, requestID)
	})
}

func validatePublicationCommand(cmd registrationCommand) error {
	if cmd.Action != "send" && cmd.Action != "reconcile" {
		return fdInvalid("Pilih tindakan pengiriman atau rekonsiliasi.")
	}
	if _, err := hex.DecodeString(cmd.ReviewToken); len(cmd.ReviewToken) != sha256.Size*2 || err != nil {
		return fdInvalid("Tinjauan pengiriman terkini diperlukan.")
	}
	return nil
}

func (s sandboxRegistration) act(ctx context.Context, p identityapi.Principal, id, requestID string, cmd registrationCommand) (registrationView, error) {
	if err := validatePublicationCommand(cmd); err != nil {
		return registrationView{}, err
	}
	view, attempt, err := s.start(ctx, p, id, requestID, cmd)
	if err != nil || attempt.Revision == 0 {
		return view, err
	}
	var outcome satusehat.EncounterOutcome
	if cmd.Action == "send" {
		outcome = s.provider.CreateEncounter(ctx, p.FacilityID, attempt.Source)
	} else {
		outcome = s.provider.ReconcileEncounter(ctx, p.FacilityID, attempt.Source)
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.finish(finishCtx, p, attempt, outcome, requestID); err != nil {
		return registrationView{}, err
	}
	return s.read(finishCtx, p, id, requestID)
}

func (s *Service) RegisterSandboxEncounter(mux *http.ServeMux, access identityapi.Access, provider SandboxEncounterProvider, patient SandboxPatientLookup) {
	reg := sandboxRegistration{s, provider, patient}
	registerPublicationRoutes(mux, access, " /api/v1/frontdesk/encounters/{id}/satusehat", reg.read, reg.act)
}

func registerPublicationRoutes(mux *http.ServeMux, access identityapi.Access, path string,
	read func(context.Context, identityapi.Principal, string, string) (registrationView, error),
	act func(context.Context, identityapi.Principal, string, string, registrationCommand) (registrationView, error),
) {
	for _, route := range []struct{ method, permission string }{{"GET", "integrations.read"}, {"POST", "integrations.manage"}} {
		mux.Handle(route.method+path, access.Require(route.permission)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := fdPrincipal(w, r)
			if !ok {
				return
			}
			id := strings.ToLower(r.PathValue("id"))
			var view registrationView
			var err error
			if r.Method == http.MethodGet {
				view, err = read(r.Context(), p, id, requestID(r))
			} else {
				var cmd registrationCommand
				if !fdDecode(w, r, &cmd) {
					return
				}
				view, err = act(r.Context(), p, id, requestID(r), cmd)
			}
			if err != nil {
				fdFailure(w, err)
				return
			}
			fdRespond(w, 200, view)
		})))
	}
}
