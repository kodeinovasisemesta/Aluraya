package emr

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/httpserver"
	"aluraya/backend/internal/platform/satusehat"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SandboxFinishProvider interface {
	SandboxConditionProvider
	CanReconcileEncounterFinish(string, satusehat.EncounterFinishInput) bool
	UpdateEncounterFinish(context.Context, string, satusehat.EncounterFinishInput) satusehat.EncounterOutcome
	ReconcileEncounterFinish(context.Context, string, satusehat.EncounterFinishInput) satusehat.EncounterOutcome
}

type SandboxFinishLookup func(context.Context, *gorm.DB, string, string) (frontdeskapi.SandboxFinishedEncounter, error)

type finishPublication struct {
	conditionPublication
	progress SandboxFinishLookup
	partner  SandboxFinishProvider
}
type finishAttempt struct {
	FacilityID, EncounterID                 string
	Revision                                int64
	Action                                  string
	Source                                  satusehat.EncounterFinishInput `gorm:"serializer:json;type:jsonb"`
	SourceHash, Status, ResultCode, ActorID string
	StartedAt                               time.Time
	FinishedAt                              *time.Time
}

func (finishAttempt) TableName() string { return "emr.sandbox_finish_attempts" }

type finishReceipt struct {
	FacilityID, EncounterID   string
	Revision                  int64
	PartnerID, PartnerVersion string
	ConfirmedAt               time.Time
}
type outpatientDeparture struct {
	FacilityID, EncounterID string
	DepartedAt              time.Time
	RecordedBy              string
	RecordedAt              time.Time
}

func (outpatientDeparture) TableName() string { return "emr.outpatient_departures" }

type outpatientDepartureCorrection struct {
	FacilityID, EncounterID string
	Revision                int64
	DepartedAt              time.Time
	RecordedBy              string
	RecordedAt              time.Time
	Reason                  string
}

func (outpatientDepartureCorrection) TableName() string {
	return "emr.outpatient_departure_corrections"
}

func (finishReceipt) TableName() string { return "emr.sandbox_finish_receipts" }

type finishDiagnosis struct {
	Code      string `json:"code"`
	Role      string `json:"role"`
	PartnerID string `json:"partner_id,omitempty"`
}
type finishView struct {
	Mode                string            `json:"mode"`
	Status              string            `json:"status"`
	Blockers            []string          `json:"blockers"`
	CanSend             bool              `json:"can_send"`
	CanReconcile        bool              `json:"can_reconcile"`
	CanRecordDeparture  bool              `json:"can_record_departure"`
	CanCorrectDeparture bool              `json:"can_correct_departure"`
	DepartureRevision   int64             `json:"departure_revision,omitempty"`
	ReviewToken         string            `json:"review_token"`
	PartnerID           string            `json:"partner_id,omitempty"`
	PartnerVersion      string            `json:"partner_version,omitempty"`
	CompletedAt         *time.Time        `json:"completed_at,omitempty"`
	DepartedAt          *time.Time        `json:"departed_at,omitempty"`
	UpdatedAt           *time.Time        `json:"updated_at,omitempty"`
	ResultCode          string            `json:"result_code,omitempty"`
	Diagnoses           []finishDiagnosis `json:"diagnoses"`
}
type finishState struct {
	view            finishView
	input           satusehat.EncounterFinishInput
	hash            string
	attempt         finishAttempt
	doctorStartedAt time.Time
}
type finishCommand struct {
	Action      string `json:"action"`
	ReviewToken string `json:"review_token"`
}
type departureCommand struct {
	DepartedAt  time.Time `json:"departed_at"`
	ReviewToken string    `json:"review_token"`
}

func (s finishPublication) recordDeparture(ctx context.Context, p identityapi.Principal, id, request string, cmd departureCommand) (finishView, error) {
	if _, err := hex.DecodeString(cmd.ReviewToken); err != nil || len(cmd.ReviewToken) != 64 || cmd.DepartedAt.IsZero() {
		return finishView{}, emrInvalid("Waktu kepulangan dan tinjauan terkini diperlukan.")
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		st, err := s.state(ctx, tx, p, id, true)
		if err != nil {
			return err
		}
		if st.view.ReviewToken != cmd.ReviewToken {
			return emrConflict("Status kunjungan berubah. Muat ulang.")
		}
		if !st.view.CanRecordDeparture {
			return emrConflict("Waktu kepulangan belum dapat dicatat.")
		}
		now := s.now().UTC()
		at := cmd.DepartedAt.UTC()
		if at.Before(st.doctorStartedAt) || at.After(now) {
			return emrInvalid("Waktu kepulangan harus setelah mulai pelayanan dokter dan tidak boleh di masa depan.")
		}
		departure := outpatientDeparture{FacilityID: p.FacilityID, EncounterID: id, DepartedAt: at, RecordedBy: p.ID, RecordedAt: now}
		if err := tx.Create(&departure).Error; err != nil {
			return err
		}
		return s.event(ctx, tx, p, "emr.outpatient.departed", "emr_encounter", id, request)
	})
	if err != nil {
		return finishView{}, err
	}
	return s.read(ctx, p, id, request)
}

func finishHash(value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func (s finishPublication) state(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, write bool) (finishState, error) {
	st := finishState{view: finishView{Mode: "disabled", Status: "not_sent", Blockers: []string{}, Diagnoses: []finishDiagnosis{}}}
	v := &st.view
	conditions, err := s.conditionPublication.state(ctx, tx, p, id, write)
	if err != nil {
		return st, err
	}
	v.Mode = conditions.Mode
	v.Blockers = append(v.Blockers, conditions.Blockers...)
	binding, err := s.progress(ctx, tx, p.FacilityID, id)
	if err != nil {
		return st, err
	}
	v.Blockers = append(v.Blockers, binding.Blockers...)
	v.PartnerID = binding.PartnerID
	st.input.Progress = binding.Progress
	st.input.Progress.ExternalVersion = binding.ProgressVersion
	st.doctorStartedAt = binding.DoctorStartedAt.UTC()
	var completion OutpatientCompletion
	err = tx.WithContext(ctx).Where("facility_id=? AND encounter_id=?", p.FacilityID, id).Take(&completion).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return st, err
	}
	if err == nil {
		completedAt := completion.CompletedAt.UTC()
		v.CompletedAt = &completedAt
		var departure outpatientDeparture
		departureErr := tx.WithContext(ctx).Where("facility_id=? AND encounter_id=?", p.FacilityID, id).Take(&departure).Error
		if errors.Is(departureErr, gorm.ErrRecordNotFound) {
			v.Blockers = append(v.Blockers, "departure_missing")
			v.CanRecordDeparture = p.HasPermission("emr.finalize") && !st.doctorStartedAt.IsZero() && !slices.Contains(v.Blockers, "encounter_cancelled")
		} else if departureErr != nil {
			return st, departureErr
		} else {
			st.input.CompletedAt = departure.DepartedAt.UTC()
			v.DepartureRevision = 1
			var correction outpatientDepartureCorrection
			correctionErr := tx.WithContext(ctx).Where("facility_id=? AND encounter_id=?", p.FacilityID, id).Order("revision DESC").Take(&correction).Error
			if correctionErr == nil {
				st.input.CompletedAt = correction.DepartedAt.UTC()
				v.DepartureRevision = correction.Revision
			} else if !errors.Is(correctionErr, gorm.ErrRecordNotFound) {
				return st, correctionErr
			}
			v.CanCorrectDeparture = p.HasPermission("emr.finalize") && !st.doctorStartedAt.IsZero() && !slices.Contains(v.Blockers, "encounter_cancelled")
			v.DepartedAt = &st.input.CompletedAt
		}
		if v.DepartedAt != nil && (st.doctorStartedAt.IsZero() || st.input.CompletedAt.Before(st.doctorStartedAt) || st.input.CompletedAt.After(s.now())) {
			v.Blockers = append(v.Blockers, "completion_time_invalid")
		}
	}
	primary := 0
	for _, item := range conditions.Items {
		v.Diagnoses = append(v.Diagnoses, finishDiagnosis{item.Code, item.Role, item.PartnerID})
		if item.Role == "primary" {
			primary++
		}
		if item.Status != "accepted" || item.PartnerID == "" || len(item.Blockers) > 0 {
			v.Blockers = append(v.Blockers, "diagnosis_unconfirmed")
			continue
		}
		var receipt conditionReceipt
		if err := tx.WithContext(ctx).Where("facility_id=? AND encounter_id=? AND diagnosis_key=?", p.FacilityID, id, item.DiagnosisKey).Take(&receipt).Error; err != nil {
			return st, err
		}
		var attempt conditionAttempt
		if err := tx.WithContext(ctx).Where("facility_id=? AND encounter_id=? AND diagnosis_key=? AND revision=?", p.FacilityID, id, item.DiagnosisKey, receipt.Revision).Take(&attempt).Error; err != nil {
			return st, err
		}
		st.input.Diagnoses = append(st.input.Diagnoses, satusehat.EncounterFinishDiagnosis{ConditionID: item.PartnerID, Role: item.Role, Source: attempt.Source})
	}
	if len(conditions.Items) > 0 && primary != 1 {
		v.Blockers = append(v.Blockers, "primary_diagnosis_invalid")
	}
	if len(v.Blockers) == 0 && !s.partner.CanReconcileEncounterFinish(p.FacilityID, st.input) {
		v.Blockers = append(v.Blockers, "finish_invalid")
	}
	st.hash, err = finishHash([]any{conditions.documentHash, st.input, st.doctorStartedAt, v.Blockers})
	if err != nil {
		return st, err
	}
	q := tx.WithContext(ctx).Where("facility_id=? AND encounter_id=?", p.FacilityID, id)
	var receipt finishReceipt
	if err = q.Session(&gorm.Session{}).Take(&receipt).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return st, err
	}
	attempts := q.Session(&gorm.Session{})
	if receipt.Revision > 0 {
		attempts = attempts.Where("revision=?", receipt.Revision)
	} else {
		attempts = attempts.Order("revision DESC")
	}
	if err = attempts.Take(&st.attempt).Error; err != nil && (!errors.Is(err, gorm.ErrRecordNotFound) || receipt.Revision > 0) {
		return st, err
	}
	a := st.attempt
	v.CanSend = len(v.Blockers) == 0 && p.HasPermission("emr.finalize")
	if a.Revision > 0 {
		v.Status, v.ResultCode, v.UpdatedAt = a.Status, a.ResultCode, a.FinishedAt
		if v.UpdatedAt == nil {
			v.UpdatedAt = &a.StartedAt
			if !s.now().Before(a.StartedAt.Add(conditionLease)) {
				v.Status = "unknown"
			}
		}
		confirmedTime := a.Source.CompletedAt
		if receipt.Revision > 0 {
			confirmedTime, err = latestConfirmedDeparture(ctx, tx, p.FacilityID, id, confirmedTime)
			if err != nil {
				return st, err
			}
		}
		sourceChanged := st.hash != a.SourceHash
		if receipt.Revision > 0 && v.DepartedAt != nil && confirmedTime.UTC().Truncate(time.Second).Equal(v.DepartedAt.UTC().Truncate(time.Second)) {
			current := st.input
			current.CompletedAt = a.Source.CompletedAt
			currentHash, hashErr := finishHash(current)
			if hashErr != nil {
				return st, hashErr
			}
			originalHash, hashErr := finishHash(a.Source)
			if hashErr != nil {
				return st, hashErr
			}
			if currentHash == originalHash {
				sourceChanged = false
			}
		}
		if v.Mode == "sandbox" && sourceChanged && v.Status != "rejected" {
			v.Blockers = append(v.Blockers, "source_changed")
		}
		if v.DepartedAt != nil && !confirmedTime.UTC().Truncate(time.Second).Equal(v.DepartedAt.UTC().Truncate(time.Second)) && v.Status != "rejected" {
			v.Blockers = append(v.Blockers, "partner_correction_required")
		}
		v.CanSend = v.CanSend && len(v.Blockers) == 0 && v.Status == "rejected"
		v.CanReconcile = p.HasPermission("emr.finalize") && v.Mode == "sandbox" && (v.Status == "unknown" || v.Status == "needs_review") && s.partner.CanReconcileEncounterFinish(p.FacilityID, a.Source)
	}
	if receipt.Revision > 0 {
		v.Status, v.PartnerID, v.PartnerVersion, v.UpdatedAt = "accepted", receipt.PartnerID, receipt.PartnerVersion, &receipt.ConfirmedAt
		v.CanSend, v.CanReconcile = false, false
	}
	v.ReviewToken, err = finishHash([]any{p.FacilityID, id, st.hash, v, a.Revision})
	return st, err
}
func (s finishPublication) read(ctx context.Context, p identityapi.Principal, id, request string) (finishView, error) {
	var st finishState
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		st, err = s.state(ctx, tx, p, id, false)
		if err != nil {
			return err
		}
		return s.event(ctx, tx, p, "emr.sandbox_finish.read", "emr_encounter", id, request)
	})
	return st.view, err
}
func (s finishPublication) reserve(ctx context.Context, p identityapi.Principal, id, request string, cmd finishCommand) (finishView, finishAttempt, error) {
	var st finishState
	var a finishAttempt
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		st, err = s.state(ctx, tx, p, id, true)
		if err != nil {
			return err
		}
		if st.view.Status == "accepted" {
			return s.event(ctx, tx, p, "emr.sandbox_finish.replayed", "emr_encounter", id, request)
		}
		if st.view.ReviewToken != cmd.ReviewToken {
			return emrConflict("Status penyelesaian berubah. Muat ulang.")
		}
		a = finishAttempt{FacilityID: p.FacilityID, EncounterID: id, Revision: st.attempt.Revision + 1, Action: cmd.Action, ActorID: p.ID, StartedAt: s.now()}
		if cmd.Action == "send" {
			if !st.view.CanSend {
				return emrConflict("Penyelesaian belum dapat dikirim.")
			}
			a.Status, a.Source, a.SourceHash = "sending", st.input, st.hash
		} else {
			if !st.view.CanReconcile {
				return emrConflict("Penerimaan belum dapat diperiksa.")
			}
			a.Status, a.Source, a.SourceHash = "reconciling", st.attempt.Source, st.attempt.SourceHash
		}
		if err = tx.Create(&a).Error; err != nil {
			return err
		}
		return s.event(ctx, tx, p, "emr.sandbox_finish."+a.Status, "emr_encounter", id, request)
	})
	return st.view, a, err
}
func (s finishPublication) finish(ctx context.Context, p identityapi.Principal, a finishAttempt, out satusehat.EncounterOutcome, request string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := conditionLock(ctx, tx, p.FacilityID, true); err != nil {
			return err
		}
		now := s.now()
		status, code := "unknown", "unknown"
		switch out.Status {
		case "accepted", "found":
			if out.ExternalID != a.Source.Progress.ExternalID || !emrUUID.MatchString(out.ExternalID) || out.ExternalVersion == "" || !conditionVersion.MatchString(out.ExternalVersion) {
				status, code = "needs_review", "needs_review"
				break
			}
			r := finishReceipt{FacilityID: a.FacilityID, EncounterID: a.EncounterID, Revision: a.Revision, PartnerID: out.ExternalID, PartnerVersion: out.ExternalVersion, ConfirmedAt: now}
			insert := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&r)
			if insert.Error != nil {
				return insert.Error
			}
			if insert.RowsAffected == 0 {
				var existing finishReceipt
				if err := tx.Where("facility_id=? AND encounter_id=?", a.FacilityID, a.EncounterID).Take(&existing).Error; err != nil {
					return err
				}
				if existing.PartnerID != r.PartnerID {
					status, code = "needs_review", "needs_review"
					break
				}
			}
			status, code = "accepted", "updated"
			if a.Action == "reconcile" || out.Status == "found" {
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
		q := tx.Model(&finishAttempt{}).Where("facility_id=? AND encounter_id=? AND revision=? AND finished_at IS NULL", a.FacilityID, a.EncounterID, a.Revision).Updates(map[string]any{"status": status, "result_code": code, "finished_at": now})
		if q.Error != nil {
			return q.Error
		}
		if q.RowsAffected != 1 {
			return emrConflict("Pemeriksaan sudah selesai. Muat ulang.")
		}
		return s.event(ctx, tx, p, "emr.sandbox_finish."+code, "emr_encounter", a.EncounterID, request)
	})
}
func (s finishPublication) act(ctx context.Context, p identityapi.Principal, id, request string, cmd finishCommand) (finishView, error) {
	if _, err := hex.DecodeString(cmd.ReviewToken); err != nil || len(cmd.ReviewToken) != 64 || (cmd.Action != "send" && cmd.Action != "reconcile") {
		return finishView{}, emrInvalid("Tindakan dan tinjauan terkini diperlukan.")
	}
	view, a, err := s.reserve(ctx, p, id, request, cmd)
	if err != nil || a.Revision == 0 {
		return view, err
	}
	var out satusehat.EncounterOutcome
	if cmd.Action == "send" {
		out = s.partner.UpdateEncounterFinish(ctx, p.FacilityID, a.Source)
	} else {
		out = s.partner.ReconcileEncounterFinish(ctx, p.FacilityID, a.Source)
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err = s.finish(finishCtx, p, a, out, request); err != nil {
		return finishView{}, err
	}
	return s.read(finishCtx, p, id, request)
}
func (s *Service) RegisterSandboxFinished(mux *http.ServeMux, access identityapi.Access, partner SandboxFinishProvider, encounter SandboxConditionLookup, progress SandboxFinishLookup) {
	publication := finishPublication{conditionPublication{s, partner, encounter}, progress, partner}
	publication.registerDepartureCorrections(mux, access)
	const path = " /api/v1/emr/encounters/{id}/satusehat/finished"
	for _, route := range []struct{ method, permission string }{{"GET", "emr.read"}, {"POST", "emr.finalize"}} {
		mux.Handle(route.method+path, access.Require(route.permission)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := emrPrincipal(w, r)
			if !ok {
				return
			}
			id := strings.ToLower(r.PathValue("id"))
			var v finishView
			var err error
			if r.Method == http.MethodGet {
				v, err = publication.read(r.Context(), p, id, httpserver.RequestID(r.Context()))
			} else {
				var cmd finishCommand
				if !emrDecode(w, r, &cmd) {
					return
				}
				v, err = publication.act(r.Context(), p, id, httpserver.RequestID(r.Context()), cmd)
			}
			if err != nil {
				emrFailure(w, err)
				return
			}
			emrRespond(w, 200, v)
		})))
	}
	mux.Handle("POST /api/v1/emr/encounters/{id}/satusehat/departure", access.Require("emr.finalize")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := emrPrincipal(w, r)
		if !ok {
			return
		}
		var cmd departureCommand
		if !emrDecode(w, r, &cmd) {
			return
		}
		v, err := publication.recordDeparture(r.Context(), p, strings.ToLower(r.PathValue("id")), httpserver.RequestID(r.Context()), cmd)
		if err != nil {
			emrFailure(w, err)
			return
		}
		emrRespond(w, 200, v)
	})))
}
