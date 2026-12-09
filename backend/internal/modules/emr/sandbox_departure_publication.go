package emr

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/httpserver"
	"aluraya/backend/internal/platform/satusehat"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SandboxDepartureProvider interface {
	SandboxFinishProvider
	PreflightEncounterDepartureCorrection(context.Context, string, satusehat.EncounterDepartureCorrectionInput) (bool, satusehat.EncounterOutcome)
	CanReconcileEncounterDepartureCorrection(string, satusehat.EncounterDepartureCorrectionInput) bool
	UpdateEncounterDepartureCorrection(context.Context, string, satusehat.EncounterDepartureCorrectionInput) satusehat.EncounterOutcome
	ReconcileEncounterDepartureCorrection(context.Context, string, satusehat.EncounterDepartureCorrectionInput) satusehat.EncounterOutcome
}

type departurePublication struct {
	finishPublication
	partner SandboxDepartureProvider
}

type departurePublicationAttempt struct {
	FacilityID, EncounterID     string
	Revision, DepartureRevision int64
	Action                      string
	Source                      satusehat.EncounterDepartureCorrectionInput `gorm:"serializer:json;type:jsonb"`
	Status, ResultCode, ActorID string
	StartedAt                   time.Time
	FinishedAt                  *time.Time
}

func (departurePublicationAttempt) TableName() string { return "emr.sandbox_departure_attempts" }

type departurePublicationReceipt struct {
	FacilityID, EncounterID   string
	Revision                  int64
	PartnerID, PartnerVersion string
	ConfirmedAt               time.Time
}

func (departurePublicationReceipt) TableName() string { return "emr.sandbox_departure_receipts" }

type departurePublicationView struct {
	Mode              string     `json:"mode"`
	Status            string     `json:"status"`
	Blockers          []string   `json:"blockers"`
	CanSend           bool       `json:"can_send"`
	CanReconcile      bool       `json:"can_reconcile"`
	ReviewToken       string     `json:"review_token"`
	PartnerID         string     `json:"partner_id,omitempty"`
	PartnerVersion    string     `json:"partner_version,omitempty"`
	RemoteDepartedAt  *time.Time `json:"remote_departed_at,omitempty"`
	LocalDepartedAt   *time.Time `json:"local_departed_at,omitempty"`
	DepartureRevision int64      `json:"departure_revision,omitempty"`
	UpdatedAt         *time.Time `json:"updated_at,omitempty"`
	ResultCode        string     `json:"result_code,omitempty"`
}
type departurePublicationState struct {
	view    departurePublicationView
	input   satusehat.EncounterDepartureCorrectionInput
	attempt departurePublicationAttempt
}

func (s departurePublication) state(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, write bool) (departurePublicationState, error) {
	st := departurePublicationState{view: departurePublicationView{Mode: "disabled", Status: "not_sent", Blockers: []string{}}}
	v := &st.view
	finished, err := s.finishPublication.state(ctx, tx, p, id, write)
	if err != nil {
		return st, err
	}
	v.Mode, v.PartnerID = finished.view.Mode, finished.view.PartnerID
	v.LocalDepartedAt, v.DepartureRevision = finished.view.DepartedAt, finished.view.DepartureRevision
	for _, blocker := range finished.view.Blockers {
		if blocker != "source_changed" && blocker != "partner_correction_required" {
			v.Blockers = append(v.Blockers, blocker)
		}
	}
	if finished.view.Status != "accepted" {
		v.Blockers = append(v.Blockers, "finish_unconfirmed")
	}
	if v.LocalDepartedAt == nil || v.DepartureRevision < 2 {
		v.Blockers = append(v.Blockers, "departure_missing")
	}
	q := tx.WithContext(ctx).Where("facility_id=? AND encounter_id=?", p.FacilityID, id)
	var receipt finishReceipt
	err = q.Session(&gorm.Session{}).Take(&receipt).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		v.ReviewToken, err = finishHash([]any{"departure-publication", p.FacilityID, id, finished.view.ReviewToken, v})
		return st, err
	}
	if err != nil {
		return st, err
	}
	var baseline finishAttempt
	if err = q.Session(&gorm.Session{}).Where("revision=?", receipt.Revision).Take(&baseline).Error; err != nil {
		return st, err
	}
	original, version := baseline.Source, receipt.PartnerVersion
	var confirmed departurePublicationReceipt
	err = q.Session(&gorm.Session{}).Order("revision DESC").Take(&confirmed).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return st, err
	}
	if err == nil {
		var sent departurePublicationAttempt
		if err = q.Session(&gorm.Session{}).Where("revision=?", confirmed.Revision).Take(&sent).Error; err != nil {
			return st, err
		}
		original, version = sent.Source.Original, confirmed.PartnerVersion
		original.CompletedAt = sent.Source.CorrectedAt
	}
	st.input.Original, st.input.ExternalVersion = original, version
	remote := original.CompletedAt.UTC()
	v.RemoteDepartedAt, v.PartnerID, v.PartnerVersion = &remote, receipt.PartnerID, version
	if v.LocalDepartedAt != nil {
		st.input.CorrectedAt = v.LocalDepartedAt.UTC()
	}
	current := finished.input
	current.CompletedAt = original.CompletedAt
	currentHash, err := finishHash(current)
	if err != nil {
		return st, err
	}
	originalHash, err := finishHash(original)
	if err != nil {
		return st, err
	}
	if currentHash != originalHash || finished.view.PartnerID != receipt.PartnerID {
		v.Blockers = append(v.Blockers, "source_changed")
	}
	if v.LocalDepartedAt != nil && v.LocalDepartedAt.UTC().Truncate(time.Second).Equal(remote.Truncate(time.Second)) {
		v.Blockers = append(v.Blockers, "no_change")
	}
	if len(v.Blockers) == 0 && !s.partner.CanReconcileEncounterDepartureCorrection(p.FacilityID, st.input) {
		v.Blockers = append(v.Blockers, "correction_invalid")
	}
	err = q.Session(&gorm.Session{}).Order("revision DESC").Take(&st.attempt).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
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
		switch v.Status {
		case "accepted":
			if v.LocalDepartedAt != nil && !v.LocalDepartedAt.UTC().Truncate(time.Second).Equal(remote.Truncate(time.Second)) {
				v.Status = "not_sent"
			}
			v.CanSend = v.CanSend && v.Status == "not_sent"
		case "rejected":
			// A definitive rejection permits an explicitly reviewed retry.
		default:
			v.CanSend = false
		}
		v.CanReconcile = p.HasPermission("emr.finalize") && v.Mode == "sandbox" && (v.Status == "unknown" || v.Status == "needs_review") && s.partner.CanReconcileEncounterDepartureCorrection(p.FacilityID, a.Source)
	}
	v.ReviewToken, err = finishHash([]any{"departure-publication", p.FacilityID, id, finished.view.ReviewToken, st.input, v, a.Revision})
	return st, err
}

func (s departurePublication) read(ctx context.Context, p identityapi.Principal, id, request string) (departurePublicationView, error) {
	var st departurePublicationState
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		st, err = s.state(ctx, tx, p, id, false)
		if err != nil {
			return err
		}
		return s.event(ctx, tx, p, "emr.sandbox_departure.read", "emr_encounter", id, request)
	})
	return st.view, err
}

func (s departurePublication) reserve(ctx context.Context, p identityapi.Principal, id, request string, cmd finishCommand, lengthPresent *bool) (departurePublicationView, departurePublicationAttempt, error) {
	var st departurePublicationState
	var a departurePublicationAttempt
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		st, err = s.state(ctx, tx, p, id, true)
		if err != nil {
			return err
		}
		if st.view.Status == "accepted" && slices.Contains(st.view.Blockers, "no_change") {
			return s.event(ctx, tx, p, "emr.sandbox_departure.replayed", "emr_encounter", id, request)
		}
		if st.view.ReviewToken != cmd.ReviewToken {
			return emrConflict("Status koreksi berubah. Muat ulang.")
		}
		a = departurePublicationAttempt{FacilityID: p.FacilityID, EncounterID: id, Revision: st.attempt.Revision + 1, Action: cmd.Action, ActorID: p.ID, StartedAt: s.now()}
		if cmd.Action == "send" {
			if !st.view.CanSend {
				return emrConflict("Koreksi belum dapat dikirim.")
			}
			a.Status, a.Source, a.DepartureRevision = "sending", st.input, st.view.DepartureRevision
			if lengthPresent == nil {
				return emrInvalid("Hasil pemeriksaan sumber mitra diperlukan.")
			}
			a.Source.LengthPresent = lengthPresent
		} else {
			if !st.view.CanReconcile {
				return emrConflict("Penerimaan koreksi belum dapat diperiksa.")
			}
			a.Status, a.Source, a.DepartureRevision = "reconciling", st.attempt.Source, st.attempt.DepartureRevision
		}
		if err = tx.Create(&a).Error; err != nil {
			return err
		}
		return s.event(ctx, tx, p, "emr.sandbox_departure."+a.Status, "emr_encounter", id, request)
	})
	return st.view, a, err
}

func (s departurePublication) finish(ctx context.Context, p identityapi.Principal, a departurePublicationAttempt, out satusehat.EncounterOutcome, request string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := conditionLock(ctx, tx, p.FacilityID, true); err != nil {
			return err
		}
		now := s.now()
		status, code := "unknown", "unknown"
		switch out.Status {
		case "accepted", "found":
			if out.ExternalID != a.Source.Original.Progress.ExternalID || !emrUUID.MatchString(out.ExternalID) || out.ExternalVersion == "" || !conditionVersion.MatchString(out.ExternalVersion) {
				status, code = "needs_review", "needs_review"
				break
			}
			r := departurePublicationReceipt{FacilityID: a.FacilityID, EncounterID: a.EncounterID, Revision: a.Revision, PartnerID: out.ExternalID, PartnerVersion: out.ExternalVersion, ConfirmedAt: now}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&r).Error; err != nil {
				return err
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
		q := tx.Model(&departurePublicationAttempt{}).Where("facility_id=? AND encounter_id=? AND revision=? AND finished_at IS NULL", a.FacilityID, a.EncounterID, a.Revision).Updates(map[string]any{"status": status, "result_code": code, "finished_at": now})
		if q.Error != nil {
			return q.Error
		}
		if q.RowsAffected != 1 {
			return emrConflict("Pemeriksaan sudah selesai. Muat ulang.")
		}
		return s.event(ctx, tx, p, "emr.sandbox_departure."+code, "emr_encounter", a.EncounterID, request)
	})
}

func (s departurePublication) act(ctx context.Context, p identityapi.Principal, id, request string, cmd finishCommand) (departurePublicationView, error) {
	if _, err := hex.DecodeString(cmd.ReviewToken); err != nil || len(cmd.ReviewToken) != 64 || (cmd.Action != "send" && cmd.Action != "reconcile") {
		return departurePublicationView{}, emrInvalid("Tindakan dan tinjauan terkini diperlukan.")
	}
	var lengthPresent *bool
	if cmd.Action == "send" {
		if !p.HasPermission("emr.finalize") {
			return departurePublicationView{}, emrForbidden("Kewenangan klinis untuk pengiriman diperlukan.")
		}
		var state departurePublicationState
		err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var err error
			state, err = s.state(ctx, tx, p, id, false)
			return err
		})
		if err != nil {
			return departurePublicationView{}, err
		}
		// A completed replay is local and needs no partner request.
		if state.view.Status != "accepted" || !slices.Contains(state.view.Blockers, "no_change") {
			if state.view.ReviewToken != cmd.ReviewToken {
				return departurePublicationView{}, emrConflict("Status koreksi berubah. Muat ulang.")
			}
			if !state.view.CanSend {
				return departurePublicationView{}, emrConflict("Koreksi belum dapat dikirim.")
			}
			present, outcome := s.partner.PreflightEncounterDepartureCorrection(ctx, p.FacilityID, state.input)
			switch outcome.Status {
			case "ready":
				lengthPresent = &present
			case "unavailable", "rejected":
				return departurePublicationView{}, &problem{503, "SATUSEHAT_PREFLIGHT_UNAVAILABLE", "Pemeriksaan Encounter di sandbox belum tersedia. Coba lagi setelah koneksi tersedia."}
			default:
				return departurePublicationView{}, &problem{422, "SATUSEHAT_PREFLIGHT_REVIEW", "Data Encounter atau durasi di sandbox perlu ditelaah sebelum koreksi dapat dikirim."}
			}
		}
	}
	view, a, err := s.reserve(ctx, p, id, request, cmd, lengthPresent)
	if err != nil || a.Revision == 0 {
		return view, err
	}
	var out satusehat.EncounterOutcome
	if cmd.Action == "send" {
		out = s.partner.UpdateEncounterDepartureCorrection(ctx, p.FacilityID, a.Source)
	} else {
		out = s.partner.ReconcileEncounterDepartureCorrection(ctx, p.FacilityID, a.Source)
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err = s.finish(finishCtx, p, a, out, request); err != nil {
		return departurePublicationView{}, err
	}
	return s.read(finishCtx, p, id, request)
}

func (s *Service) RegisterSandboxDeparturePublication(mux *http.ServeMux, access identityapi.Access, partner SandboxDepartureProvider, encounter SandboxConditionLookup, progress SandboxFinishLookup) {
	publication := departurePublication{finishPublication{conditionPublication{s, partner, encounter}, progress, partner}, partner}
	const path = " /api/v1/emr/encounters/{id}/satusehat/departure/publication"
	for _, route := range []struct{ method, permission string }{{"GET", "emr.read"}, {"POST", "emr.finalize"}} {
		mux.Handle(route.method+path, access.Require(route.permission)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := emrPrincipal(w, r)
			if !ok {
				return
			}
			id := strings.ToLower(r.PathValue("id"))
			var v departurePublicationView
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
}

// Preserve the last confirmed time independently from local corrections.
func latestConfirmedDeparture(ctx context.Context, tx *gorm.DB, facility, id string, fallback time.Time) (time.Time, error) {
	var receipt departurePublicationReceipt
	err := tx.WithContext(ctx).Where("facility_id=? AND encounter_id=?", facility, id).Order("revision DESC").Take(&receipt).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return fallback, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	var attempt departurePublicationAttempt
	if err = tx.WithContext(ctx).Where("facility_id=? AND encounter_id=? AND revision=?", facility, id, receipt.Revision).Take(&attempt).Error; err != nil {
		return time.Time{}, err
	}
	return attempt.Source.CorrectedAt, nil
}
