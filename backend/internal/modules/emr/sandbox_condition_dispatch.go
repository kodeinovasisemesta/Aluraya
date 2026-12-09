package emr

import (
	"context"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/httpserver"
	"aluraya/backend/internal/platform/satusehat"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type conditionCommand struct {
	Action       string `json:"action"`
	DiagnosisKey string `json:"diagnosis_key"`
	ReviewToken  string `json:"review_token"`
}

func (s conditionPublication) read(ctx context.Context, p identityapi.Principal, id, request string) (conditionView, error) {
	var r conditionReview
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		r, err = s.state(ctx, tx, p, id, false)
		if err != nil {
			return err
		}
		return s.event(ctx, tx, p, "emr.sandbox_condition.read", "emr_encounter", id, request)
	})
	return r.conditionView, err
}

func (s conditionPublication) reserve(ctx context.Context, p identityapi.Principal, id, request string, cmd conditionCommand) (conditionView, conditionAttempt, error) {
	var r conditionReview
	var next conditionAttempt
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var err error
		r, err = s.state(ctx, tx, p, id, true)
		if err != nil {
			return err
		}
		row, ok := r.rows[cmd.DiagnosisKey]
		if !ok {
			return emrConflict("Diagnosis pada dokumen akhir berubah. Muat ulang tinjauan.")
		}
		if row.Status == "accepted" {
			return s.event(ctx, tx, p, "emr.sandbox_condition.replayed", "emr_condition", cmd.DiagnosisKey, request)
		}
		if row.ReviewToken != cmd.ReviewToken {
			return emrConflict("Status diagnosis sudah berubah. Muat ulang tinjauan.")
		}
		next = conditionAttempt{FacilityID: p.FacilityID, EncounterID: id, DiagnosisKey: row.DiagnosisKey, Revision: row.attempt.Revision + 1, Action: cmd.Action, DocumentID: r.DocumentID, DocumentSHA256: r.documentHash, ActorID: p.ID, StartedAt: s.now()}
		if cmd.Action == "reconcile" {
			if !row.CanReconcile {
				return emrConflict("Bukti pengiriman diagnosis belum dapat diperiksa.")
			}
			next.Status, next.Source = "reconciling", row.attempt.Source
		} else {
			if !row.CanSend {
				return emrConflict("Diagnosis belum dapat dikirim. Periksa prasyarat pada tinjauan.")
			}
			next.Status, next.Source = "sending", row.source
		}
		if err := tx.Create(&next).Error; err != nil {
			return err
		}
		return s.event(ctx, tx, p, "emr.sandbox_condition."+next.Status, "emr_condition", row.DiagnosisKey, request)
	})
	return r.conditionView, next, err
}

var conditionVersion = regexp.MustCompile(`^[A-Za-z0-9.-]{0,64}$`)

func (s conditionPublication) finish(ctx context.Context, p identityapi.Principal, a conditionAttempt, out satusehat.EncounterOutcome, request string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := conditionLock(ctx, tx, p.FacilityID, true); err != nil {
			return err
		}
		now := s.now()
		status, code := "unknown", "unknown"
		switch out.Status {
		case "accepted":
			if !emrUUID.MatchString(out.ExternalID) || out.ExternalID == "00000000-0000-0000-0000-000000000000" || !conditionVersion.MatchString(out.ExternalVersion) {
				status, code = "needs_review", "needs_review"
				break
			}
			receipt := conditionReceipt{FacilityID: a.FacilityID, EncounterID: a.EncounterID, DiagnosisKey: a.DiagnosisKey, Revision: a.Revision, PartnerID: strings.ToLower(out.ExternalID), PartnerVersion: out.ExternalVersion, OrganizationID: a.Source.Registration.Mapping.OrganizationID, ConfirmedAt: now}
			created := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&receipt)
			if created.Error != nil {
				return created.Error
			}
			if created.RowsAffected == 0 {
				var count int64
				err := tx.Model(&conditionReceipt{}).Where("facility_id=? AND encounter_id=? AND diagnosis_key=? AND organization_id=? AND partner_id=?", a.FacilityID, a.EncounterID, a.DiagnosisKey, receipt.OrganizationID, receipt.PartnerID).Count(&count).Error
				if err != nil {
					return err
				}
				if count != 1 {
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
		q := tx.Model(&conditionAttempt{}).Where("facility_id=? AND encounter_id=? AND diagnosis_key=? AND revision=? AND finished_at IS NULL", a.FacilityID, a.EncounterID, a.DiagnosisKey, a.Revision).Updates(map[string]any{"status": status, "result_code": code, "finished_at": now})
		if q.Error != nil {
			return q.Error
		}
		if q.RowsAffected != 1 {
			return emrConflict("Upaya pengiriman diagnosis sudah ditutup.")
		}
		return s.event(ctx, tx, p, "emr.sandbox_condition."+code, "emr_condition", a.DiagnosisKey, request)
	})
}

func (s conditionPublication) act(ctx context.Context, p identityapi.Principal, id, request string, cmd conditionCommand) (conditionView, error) {
	_, err := hex.DecodeString(cmd.ReviewToken)
	if err != nil || len(cmd.ReviewToken) != 64 || !emrUUID.MatchString(cmd.DiagnosisKey) || (cmd.Action != "send" && cmd.Action != "reconcile") {
		return conditionView{}, emrInvalid("Pilih diagnosis, tinjauan terkini dan tindakan yang valid.")
	}
	view, a, err := s.reserve(ctx, p, id, request, cmd)
	if err != nil || a.Revision == 0 {
		return view, err
	}
	var outcome satusehat.EncounterOutcome
	if cmd.Action == "send" {
		outcome = s.partner.CreateCondition(ctx, p.FacilityID, a.Source)
	} else {
		outcome = s.partner.ReconcileCondition(ctx, p.FacilityID, a.Source)
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err = s.finish(finishCtx, p, a, outcome, request); err != nil {
		return conditionView{}, err
	}
	return s.read(finishCtx, p, id, request)
}

func (s *Service) RegisterSandboxConditions(mux *http.ServeMux, access identityapi.Access, partner SandboxConditionProvider, encounter SandboxConditionLookup) {
	publication := conditionPublication{s, partner, encounter}
	const path = " /api/v1/emr/encounters/{id}/satusehat/conditions"
	for _, route := range []struct{ method, permission string }{{"GET", "emr.read"}, {"POST", "emr.finalize"}} {
		mux.Handle(route.method+path, access.Require(route.permission)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := emrPrincipal(w, r)
			if !ok {
				return
			}
			id := strings.ToLower(r.PathValue("id"))
			var v conditionView
			var err error
			if r.Method == http.MethodGet {
				v, err = publication.read(r.Context(), p, id, httpserver.RequestID(r.Context()))
			} else {
				var cmd conditionCommand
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
