package emr

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type OutpatientCompletion struct {
	ID                   string          `json:"id"`
	FacilityID           string          `json:"-"`
	EncounterID          string          `json:"encounter_id"`
	OriginalPatientID    string          `json:"-"`
	PatientVersion       int64           `json:"patient_version"`
	EncounterVersion     int64           `json:"encounter_version"`
	DocumentID           string          `json:"document_id"`
	DocumentSHA256       string          `json:"document_sha256"`
	ReviewHash           string          `json:"review_hash"`
	ReviewedSnapshot     json.RawMessage `json:"reviewed_snapshot" gorm:"type:jsonb"`
	FollowupInstructions string          `json:"followup_instructions"`
	ResponsibleUserID    string          `json:"responsible_user_id"`
	CompletedAt          time.Time       `json:"completed_at"`
}

func (OutpatientCompletion) TableName() string { return "emr.outpatient_completions" }

type completionDocument struct {
	ID          string     `json:"id"`
	Kind        string     `json:"kind"`
	Title       string     `json:"title"`
	Status      string     `json:"status"`
	Version     int64      `json:"version"`
	SHA256      string     `json:"sha256"`
	FinalizedAt *time.Time `json:"finalized_at"`
}
type completionOrder struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Code    string `json:"code"`
	Status  string `json:"status"`
	Version int64  `json:"version"`
}
type completionTask struct {
	ID      string `json:"id"`
	OrderID string `json:"order_id"`
	Kind    string `json:"kind"`
	Status  string `json:"status"`
	Version int64  `json:"version"`
}
type completionCritical struct {
	ID         string    `json:"id"`
	OrderID    string    `json:"order_id"`
	Status     string    `json:"status"`
	Summary    string    `json:"summary"`
	OccurredAt time.Time `json:"occurred_at"`
	Version    int64     `json:"version"`
}
type completionResult struct {
	ID             string    `json:"id"`
	OrderID        string    `json:"order_id"`
	SourceRevision int64     `json:"source_revision"`
	ReceivedAt     time.Time `json:"received_at"`
}
type completionSources struct {
	Documents []completionDocument `json:"documents"`
	Orders    []completionOrder    `json:"orders"`
	Tasks     []completionTask     `json:"tasks"`
	Results   []completionResult   `json:"results"`
	Critical  []completionCritical `json:"critical"`
}
type completionReview struct {
	Context    ClinicalContext       `json:"context"`
	Sources    completionSources     `json:"sources"`
	ReviewHash string                `json:"review_hash"`
	Completion *OutpatientCompletion `json:"completion"`
}
type completionInput struct {
	ContextInput
	IdempotencyKey       string `json:"idempotency_key"`
	ReviewHash           string `json:"review_hash"`
	DocumentID           string `json:"document_id"`
	FollowupInstructions string `json:"followup_instructions"`
	ResponsibleConfirmed bool   `json:"responsible_confirmed"`
}

func (s *Service) completionReview(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, input *ContextInput, lock bool) (completionReview, error) {
	var review completionReview
	bound, err := s.authorize(ctx, tx, p, id, input, "")
	if err != nil {
		return review, err
	}
	if bound.Encounter.EncounterKind != "outpatient" {
		return review, emrInvalid("Penyelesaian ini hanya untuk rawat jalan.")
	}
	review.Context = bound
	review.Sources = completionSources{Documents: []completionDocument{}, Orders: []completionOrder{}, Tasks: []completionTask{}, Results: []completionResult{}, Critical: []completionCritical{}}
	base := func(model any) *gorm.DB {
		q := tx.WithContext(ctx).Model(model).Where("facility_id=? AND encounter_id=?", p.FacilityID, id).Order("id")
		if lock {
			q = q.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		return q
	}
	if err = base(&Document{}).Select("id,kind,title,status,version,sha256,finalized_at").Find(&review.Sources.Documents).Error; err != nil {
		return review, err
	}
	if err = base(&Order{}).Select("id,kind,code,status,version").Find(&review.Sources.Orders).Error; err != nil {
		return review, err
	}
	if err = base(&Task{}).Select("id,order_id,kind,status,version").Find(&review.Sources.Tasks).Error; err != nil {
		return review, err
	}
	if err = tx.WithContext(ctx).Model(&diagnosticResult{}).Where("facility_id=? AND encounter_id=?", p.FacilityID, id).Order("id").Select("id,order_id,source_revision,received_at").Find(&review.Sources.Results).Error; err != nil {
		return review, err
	}
	if err = base(&CriticalResult{}).Select("id,order_id,status,version,summary,occurred_at").Find(&review.Sources.Critical).Error; err != nil {
		return review, err
	}
	// Include patient and encounter versions so stale identity or administration invalidates a review.
	payload, err := json.Marshal(struct {
		Sources          completionSources `json:"sources"`
		PatientVersion   int64             `json:"patient_version"`
		EncounterVersion int64             `json:"encounter_version"`
	}{review.Sources, bound.Patient.Canonical.Version, bound.Encounter.Version})
	if err != nil {
		return review, err
	}
	digest := sha256.Sum256(payload)
	review.ReviewHash = hex.EncodeToString(digest[:])
	var existing OutpatientCompletion
	err = tx.WithContext(ctx).Where("facility_id=? AND encounter_id=?", p.FacilityID, id).Take(&existing).Error
	if err == nil {
		review.Completion = &existing
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return review, err
	}
	return review, nil
}

func (s *Service) RegisterOutpatientCompletion(mux *http.ServeMux, access identityapi.Access) {
	path := "/api/v1/emr/encounters/{id}/completion"
	mux.Handle("GET "+path, access.Require("emr.read")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.readContext(w, r, func(tx *gorm.DB, p identityapi.Principal, _ ClinicalContext) (any, error) {
			return s.completionReview(r.Context(), tx, p, r.PathValue("id"), nil, false)
		})
	})))
	mux.Handle("POST "+path, access.Require("emr.finalize")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := emrPrincipal(w, r)
		if !ok {
			return
		}
		var in completionInput
		if !emrDecode(w, r, &in) {
			return
		}
		id := strings.ToLower(r.PathValue("id"))
		if !strings.EqualFold(in.EncounterID, id) || !emrUUID.MatchString(in.DocumentID) || len(in.ReviewHash) != 64 || !in.ResponsibleConfirmed || len(in.FollowupInstructions) > 4000 {
			emrFailure(w, emrInvalid("Konteks, dokumen final, tinjauan, dan penanggung jawab wajib dikonfirmasi."))
			return
		}
		value, status, _, err := s.operation(r.Context(), p, "outpatient.complete", in.IdempotencyKey, in, 201, func(tx *gorm.DB) (any, error) {
			review, err := s.completionReview(r.Context(), tx, p, id, &in.ContextInput, true)
			if err != nil {
				return nil, err
			}
			if review.Completion != nil {
				return nil, emrConflict("Kunjungan sudah diselesaikan. Muat ulang untuk melihat hasil.")
			}
			if review.ReviewHash != in.ReviewHash {
				return nil, emrConflict("Dokumen atau pekerjaan berubah. Muat ulang dan tinjau kembali.")
			}
			var selected *completionDocument
			for i := range review.Sources.Documents {
				d := &review.Sources.Documents[i]
				if strings.EqualFold(d.ID, in.DocumentID) {
					selected = d
					break
				}
			}
			if selected == nil || selected.Status != "final" || selected.FinalizedAt == nil || len(selected.SHA256) != 64 {
				return nil, emrConflict("Pilih dokumen final dari kunjungan ini.")
			}
			pending := false
			for _, task := range review.Sources.Tasks {
				if task.Status != "completed" && task.Status != "cancelled" {
					pending = true
				}
			}
			for _, order := range review.Sources.Orders {
				if order.Status == "draft" {
					pending = true
				}
			}
			for _, critical := range review.Sources.Critical {
				if critical.Status == "received" || critical.Status == "escalated" {
					pending = true
				}
			}
			if pending && len(strings.TrimSpace(in.FollowupInstructions)) < 10 {
				return nil, emrInvalid("Catat rencana tindak lanjut minimal 10 karakter untuk pekerjaan yang belum selesai.")
			}
			snapshot, err := json.Marshal(review.Sources)
			if err != nil {
				return nil, err
			}
			item := OutpatientCompletion{ID: emrID(), FacilityID: p.FacilityID, EncounterID: id, OriginalPatientID: review.Context.Encounter.OriginalPatientID, PatientVersion: review.Context.Patient.Canonical.Version, EncounterVersion: review.Context.Encounter.Version, DocumentID: selected.ID, DocumentSHA256: selected.SHA256, ReviewHash: review.ReviewHash, ReviewedSnapshot: snapshot, FollowupInstructions: strings.TrimSpace(in.FollowupInstructions), ResponsibleUserID: p.ID, CompletedAt: s.now()}
			if err = tx.Create(&item).Error; err != nil {
				return nil, err
			}
			if err = s.event(r.Context(), tx, p, "emr.outpatient.completed", "emr_encounter", id, httpserver.RequestID(r.Context())); err != nil {
				return nil, err
			}
			return map[string]any{"item": item}, nil
		})
		if err != nil {
			emrFailure(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "private, no-store")
		w.WriteHeader(status)
		_, _ = w.Write(value)
	})))
}

// LatestOutpatientCompletion exposes the recorded completion state only to an
// authorized clinician. A nil result denotes absence of clinical access.
func (s *Service) LatestOutpatientCompletion(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string) (*frontdeskapi.VisitStatus, error) {
	if _, err := s.authorize(ctx, tx, p, id, nil, ""); err != nil {
		var denied *problem
		if errors.As(err, &denied) && denied.Status == 403 {
			return nil, nil
		}
		return nil, err
	}
	var item OutpatientCompletion
	err := tx.WithContext(ctx).Select("id,completed_at").Where("facility_id=? AND encounter_id=?", p.FacilityID, id).Take(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &frontdeskapi.VisitStatus{Status: "open"}, nil
	}
	if err != nil {
		return nil, err
	}
	return &frontdeskapi.VisitStatus{ID: item.ID, Status: "completed", UpdatedAt: &item.CompletedAt}, nil
}
