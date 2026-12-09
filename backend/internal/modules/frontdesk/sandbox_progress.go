package frontdesk

import (
	"context"
	"errors"
	"net/http"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/satusehat"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SandboxEncounterProgressProvider interface {
	SandboxEncounterProvider
	CanReconcileEncounterProgress(string, satusehat.EncounterProgressInput) bool
	UpdateEncounterProgress(context.Context, string, satusehat.EncounterProgressInput) satusehat.EncounterOutcome
	ReconcileEncounterProgress(context.Context, string, satusehat.EncounterProgressInput) satusehat.EncounterOutcome
}

type sandboxProgress struct {
	sandboxRegistration
	partner SandboxEncounterProgressProvider
}

type progressAttempt struct {
	FacilityID         string
	EncounterID        string
	Revision           int64
	DoctorStartEventID string
	Action             string
	Source             satusehat.EncounterProgressInput `gorm:"serializer:json;type:jsonb"`
	SourceHash         string
	Status             string
	ResultCode         string
	ActorID            string
	StartedAt          time.Time
	FinishedAt         *time.Time
}

func (progressAttempt) TableName() string { return "frontdesk.sandbox_progress_attempts" }

type progressReceipt struct {
	FacilityID     string
	EncounterID    string
	Revision       int64
	PartnerVersion string
	ConfirmedAt    time.Time
}

func (progressReceipt) TableName() string { return "frontdesk.sandbox_progress_receipts" }

type progressState struct {
	view    registrationView
	input   satusehat.EncounterProgressInput
	hash    string
	eventID string
	attempt progressAttempt
}

func (s sandboxProgress) state(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, write bool) (progressState, error) {
	var st progressState
	// Both phases use the same facility and encounter locks. This also validates
	// the operator, outpatient scope, current MPI binding and registration source.
	arrival, err := s.sandboxRegistration.state(ctx, tx, p, id, write)
	if err != nil {
		return st, err
	}
	r := arrival.view
	v := &st.view
	v.Mode, v.Status, v.PartnerID, v.PartnerVersion = r.Mode, "not_sent", r.PartnerID, r.PartnerVersion
	v.Blockers = []string{}
	for _, code := range r.Blockers {
		if code != "source_changed" {
			v.Blockers = append(v.Blockers, code)
		}
	}
	if r.Status != "accepted" {
		v.Blockers = append(v.Blockers, "registration_unconfirmed")
	} else {
		st.input.Registration = arrival.attempt.Source
		st.input.ExternalID, st.input.ExternalVersion = r.PartnerID, r.PartnerVersion
		if r.SourceChanged {
			v.SourceChanged = true
			v.Blockers = append(v.Blockers, "registration_source_changed")
		}
	}
	// A skipped ticket can be called and started again. Its mutable started_at
	// would then lose the first event that actually began the doctor stage.
	var firstStart struct {
		ID         string
		OccurredAt time.Time
	}
	err = tx.WithContext(ctx).Table("frontdesk.queue_history h").Select("h.id, h.occurred_at").
		Joins("JOIN frontdesk.queue_tickets t ON t.facility_id=h.facility_id AND t.id=h.ticket_id").
		Where("t.facility_id=? AND t.encounter_id=? AND t.stage='doctor' AND h.action='start' AND h.from_status='called' AND h.to_status='serving'", p.FacilityID, id).
		Order("h.occurred_at, h.id").Limit(1).Find(&firstStart).Error
	if err != nil {
		return st, err
	}
	st.eventID = firstStart.ID
	if st.eventID == "" {
		v.Blockers = append(v.Blockers, "doctor_not_started")
	} else {
		st.input.StartedAt = firstStart.OccurredAt.UTC()
		v.DoctorStartedAt = &st.input.StartedAt
		if st.input.StartedAt.Before(arrival.input.RegisteredAt) || st.input.StartedAt.After(s.now()) {
			v.Blockers = append(v.Blockers, "doctor_start_invalid")
		}
	}
	if len(v.Blockers) == 0 && !s.partner.CanReconcileEncounterProgress(p.FacilityID, st.input) {
		v.Blockers = append(v.Blockers, "registration_invalid")
	}
	st.hash, err = registrationHash(arrival.hash, st.input, st.eventID)
	if err != nil {
		return st, err
	}
	q := tx.WithContext(ctx).Where("facility_id=? AND encounter_id=?", p.FacilityID, id)
	var receipt progressReceipt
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
	manage := p.HasPermission("integrations.manage")
	v.CanSend = len(v.Blockers) == 0 && manage
	if a.Revision > 0 {
		v.Status, v.ResultCode, v.UpdatedAt = a.Status, a.ResultCode, a.FinishedAt
		if v.UpdatedAt == nil {
			v.UpdatedAt = &a.StartedAt
			if !s.now().Before(a.StartedAt.Add(registrationLease)) {
				v.Status = "unknown"
			}
		}
		if v.Mode == "sandbox" && st.hash != a.SourceHash && !v.SourceChanged {
			v.SourceChanged = true
			v.Blockers = append(v.Blockers, "source_changed")
		}
		v.CanSend = v.CanSend && !v.SourceChanged && v.Status == "rejected"
		v.CanReconcile = manage && v.Mode == "sandbox" && (v.Status == "unknown" || v.Status == "needs_review") && s.partner.CanReconcileEncounterProgress(p.FacilityID, a.Source)
	}
	if receipt.Revision > 0 {
		v.Status, v.PartnerVersion, v.UpdatedAt = "accepted", receipt.PartnerVersion, &receipt.ConfirmedAt
		v.CanSend, v.CanReconcile = false, false
	}
	v.ReviewToken, err = registrationHash("in-progress", p.FacilityID, id, st.hash, r.ReviewToken, v.Status, a.Revision, v.CanSend, v.CanReconcile)
	return st, err
}

func (s sandboxProgress) read(ctx context.Context, p identityapi.Principal, id, requestID string) (registrationView, error) {
	var st progressState
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		st, err = s.state(ctx, tx, p, id, false)
		if err != nil {
			return err
		}
		return s.event(ctx, tx, p, "frontdesk.sandbox_progress.read", "frontdesk_encounter", id, requestID)
	})
	return st.view, err
}

func (s sandboxProgress) start(ctx context.Context, p identityapi.Principal, id, requestID string, cmd registrationCommand) (registrationView, progressAttempt, error) {
	var st progressState
	var a progressAttempt
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		st, err = s.state(ctx, tx, p, id, true)
		if err != nil {
			return err
		}
		if st.view.Status == "accepted" {
			return s.event(ctx, tx, p, "frontdesk.sandbox_progress.replayed", "frontdesk_encounter", id, requestID)
		}
		if st.view.ReviewToken != cmd.ReviewToken {
			return fdConflict("Status pemeriksaan berubah. Muat ulang sebelum melanjutkan.")
		}
		a = progressAttempt{FacilityID: p.FacilityID, EncounterID: id, Revision: st.attempt.Revision + 1, Action: cmd.Action, ActorID: p.ID, StartedAt: s.now()}
		switch cmd.Action {
		case "send":
			if !st.view.CanSend {
				return fdConflict("Mulai pemeriksaan belum dapat dikirim ke sandbox.")
			}
			a.Status, a.Source, a.SourceHash, a.DoctorStartEventID = "sending", st.input, st.hash, st.eventID
		case "reconcile":
			if !st.view.CanReconcile {
				return fdConflict("Konfirmasi mulai pemeriksaan belum dapat diperiksa.")
			}
			prev := st.attempt
			a.Status, a.Source, a.SourceHash, a.DoctorStartEventID = "reconciling", prev.Source, prev.SourceHash, prev.DoctorStartEventID
		default:
			return fdInvalid("Aksi pengiriman tidak dikenal.")
		}
		if err := tx.Create(&a).Error; err != nil {
			return err
		}
		return s.event(ctx, tx, p, "frontdesk.sandbox_progress."+a.Status, "frontdesk_encounter", id, requestID)
	})
	return st.view, a, err
}

func (s sandboxProgress) finish(ctx context.Context, p identityapi.Principal, a progressAttempt, outcome satusehat.EncounterOutcome, requestID string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := fdLockFacility(ctx, tx, p.FacilityID); err != nil {
			return err
		}
		var enc Encounter
		if err := tx.Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", a.FacilityID, a.EncounterID).Take(&enc).Error; err != nil {
			return err
		}
		now := s.now()
		status, code := "unknown", "unknown"
		switch outcome.Status {
		case "accepted", "found":
			if outcome.ExternalID != a.Source.ExternalID || !partnerResourceID.MatchString(outcome.ExternalVersion) {
				status, code = "needs_review", "needs_review"
				break
			}
			receipt := progressReceipt{FacilityID: a.FacilityID, EncounterID: a.EncounterID, Revision: a.Revision, PartnerVersion: outcome.ExternalVersion, ConfirmedAt: now}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&receipt).Error; err != nil {
				return err
			}
			status, code = "accepted", "updated"
			if a.Action == "reconcile" || outcome.Status == "found" {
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
				code = outcome.Status
			}
		}
		q := tx.Model(&progressAttempt{}).Where("facility_id=? AND encounter_id=? AND revision=? AND finished_at IS NULL", a.FacilityID, a.EncounterID, a.Revision).
			Updates(map[string]any{"status": status, "result_code": code, "finished_at": now})
		if q.Error != nil {
			return q.Error
		}
		if q.RowsAffected != 1 {
			return fdConflict("Pemeriksaan pengiriman sudah selesai. Muat ulang status.")
		}
		return s.event(ctx, tx, p, "frontdesk.sandbox_progress."+code, "frontdesk_encounter", a.EncounterID, requestID)
	})
}

func (s sandboxProgress) act(ctx context.Context, p identityapi.Principal, id, requestID string, cmd registrationCommand) (registrationView, error) {
	if err := validatePublicationCommand(cmd); err != nil {
		return registrationView{}, err
	}
	view, attempt, err := s.start(ctx, p, id, requestID, cmd)
	if err != nil || attempt.Revision == 0 {
		return view, err
	}
	var out satusehat.EncounterOutcome
	if cmd.Action == "send" {
		out = s.partner.UpdateEncounterProgress(ctx, p.FacilityID, attempt.Source)
	} else {
		out = s.partner.ReconcileEncounterProgress(ctx, p.FacilityID, attempt.Source)
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.finish(finishCtx, p, attempt, out, requestID); err != nil {
		return registrationView{}, err
	}
	return s.read(finishCtx, p, id, requestID)
}

func (s *Service) RegisterSandboxEncounterProgress(mux *http.ServeMux, access identityapi.Access, partner SandboxEncounterProgressProvider, patient SandboxPatientLookup) {
	progress := sandboxProgress{sandboxRegistration{s, partner, patient}, partner}
	registerPublicationRoutes(mux, access, " /api/v1/frontdesk/encounters/{id}/satusehat/in-progress", progress.read, progress.act)
}
