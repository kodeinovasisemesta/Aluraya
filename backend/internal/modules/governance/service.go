// Package governance provides versioned configuration/SOP documents and the
// limited Quality intake used by T03. It does not implement clinical care.
package governance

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

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Resolver interface {
	ValidateUnit(context.Context, *gorm.DB, string, string) error
	ValidateUser(context.Context, *gorm.DB, string, string) error
}
type Service struct {
	db   *gorm.DB
	refs Resolver
	now  func() time.Time
}

func New(db *gorm.DB, refs Resolver) *Service {
	return &Service{db: db, refs: refs, now: func() time.Time { return time.Now().UTC() }}
}

type Document struct {
	ID           string     `json:"id"`
	StreamID     string     `json:"stream_id"`
	FacilityID   string     `json:"facility_id"`
	Type         string     `json:"type"`
	Code         string     `json:"code"`
	Title        string     `json:"title"`
	Body         string     `json:"body"`
	ContentType  string     `json:"content_type"`
	Revision     int        `json:"revision"`
	Version      int        `json:"version"`
	Status       string     `json:"status"`
	EffectiveAt  time.Time  `json:"effective_at"`
	CreatedBy    string     `json:"created_by"`
	LastEditedBy string     `json:"last_edited_by"`
	SubmittedBy  *string    `json:"submitted_by"`
	ReviewedBy   *string    `json:"reviewed_by"`
	ReviewedAt   *time.Time `json:"reviewed_at"`
	PublishedAt  *time.Time `json:"published_at"`
	RetiredAt    *time.Time `json:"retired_at"`
	ContentHash  string     `json:"content_hash"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func (Document) TableName() string { return "governance.documents" }

type Case struct {
	ID          string    `json:"id"`
	FacilityID  string    `json:"facility_id"`
	UnitID      string    `json:"unit_id"`
	Type        string    `json:"type"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Priority    string    `json:"priority"`
	OccurredAt  time.Time `json:"occurred_at"`
	ReportedBy  string    `json:"reported_by"`
	AssignedTo  *string   `json:"assigned_to"`
	Status      string    `json:"status"`
	Version     int       `json:"version"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (Case) TableName() string { return "quality.cases" }

var uuid = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
var codePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
var errConflict = errors.New("version or state conflict")
var errSelfReview = errors.New("reviewer must be different")
var errInvalid = errors.New("invalid input")

func validDocument(d Document) bool { return checkDocument(d) == nil }

// checkDocument returns errTriageThresholds for a triage protocol whose danger
// thresholds are malformed, so the reviewer sees a specific reason.
func checkDocument(d Document) error {
	if !validDocumentShape(d) {
		return errInvalid
	}
	if d.Type == "clinical_template" && d.ContentType == "application/json" {
		if _, ok, e := ParseScreeningInstrument(d.Body); ok {
			return e
		}
		return validateTriageProtocolBody(d.Body)
	}
	return nil
}

func validDocumentShape(d Document) bool {
	if d.Type != "clinical_template" && d.Type != "configuration" && d.Type != "sop" {
		return false
	}
	if !codePattern.MatchString(d.Code) || len(strings.TrimSpace(d.Title)) < 2 || len(d.Title) > 200 || len(strings.TrimSpace(d.Body)) == 0 || len(d.Body) > 32768 {
		return false
	}
	if d.ContentType == "application/json" {
		return json.Valid([]byte(d.Body))
	}
	return d.ContentType == "text/plain"
}
func hashDocument(d Document) string {
	b, _ := json.Marshal(struct {
		StreamID, Type, Code, Title, Body, ContentType string
		Revision                                       int
		EffectiveAt                                    time.Time
	}{d.StreamID, d.Type, d.Code, d.Title, d.Body, d.ContentType, d.Revision, d.EffectiveAt.UTC()})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func (s *Service) record(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, kind, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: kind, ObjectID: id, Outcome: "success", RequestID: httpserver.RequestID(r.Context())})
}
func (s *Service) scopedDoc(tx *gorm.DB, p identityapi.Principal, id string, lock bool) (Document, error) {
	var d Document
	if !uuid.MatchString(id) {
		return d, gorm.ErrRecordNotFound
	}
	q := tx.Where("id=? AND facility_id=?", id, p.FacilityID)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.Take(&d).Error
	if err == nil && p.Role != "admin" && d.PublishedAt == nil {
		return Document{}, gorm.ErrRecordNotFound
	}
	return d, err
}
func lockStream(tx *gorm.DB, d Document) error {
	var id string
	return tx.Raw("SELECT id FROM governance.document_streams WHERE id=? AND facility_id=? FOR UPDATE", d.StreamID, d.FacilityID).Scan(&id).Error
}
func (s *Service) transition(r *http.Request, p identityapi.Principal, id, action string, version int) (Document, error) {
	var d Document
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		// Every transition in a document stream uses one stable lock order.
		var e error
		d, e = s.scopedDoc(tx, p, id, false)
		if e != nil {
			return e
		}
		if e = lockStream(tx, d); e != nil {
			return e
		}
		d, e = s.scopedDoc(tx, p, id, true)
		if e != nil {
			return e
		}
		if d.Version != version {
			return errConflict
		}
		updates := map[string]any{"version": d.Version + 1, "updated_at": s.now()}
		if action == "submit" || action == "approve" || action == "publish" {
			if e = checkDocument(d); errors.Is(e, errTriageThresholds) || errors.Is(e, ErrScreeningInstrument) {
				return e
			}
		}
		switch action {
		case "submit":
			if d.Status != "draft" {
				return errConflict
			}
			updates["status"] = "submitted"
			updates["submitted_by"] = p.ID
		case "approve":
			if d.Status != "submitted" {
				return errConflict
			}
			if d.CreatedBy == p.ID || d.LastEditedBy == p.ID || (d.SubmittedBy != nil && *d.SubmittedBy == p.ID) {
				return errSelfReview
			}
			updates["status"] = "approved"
			updates["reviewed_by"] = p.ID
			updates["reviewed_at"] = s.now()
			updates["content_hash"] = hashDocument(d)
		case "publish":
			if d.Status != "approved" {
				return errConflict
			}
			if d.EffectiveAt.After(s.now()) {
				return errInvalid
			}
			if e = tx.Model(&Document{}).Where("stream_id=? AND status='active'", d.StreamID).Updates(map[string]any{"status": "retired", "retired_at": s.now(), "version": gorm.Expr("version+1"), "updated_at": s.now()}).Error; e != nil {
				return e
			}
			updates["status"] = "active"
			updates["published_at"] = s.now()
		case "retire":
			if d.Status != "active" {
				return errConflict
			}
			updates["status"] = "retired"
			updates["retired_at"] = s.now()
		default:
			return errInvalid
		}
		if e = tx.Model(&d).Updates(updates).Error; e != nil {
			return e
		}
		if e = tx.Take(&d, "id=?", d.ID).Error; e != nil {
			return e
		}
		return s.record(r, tx, p, "governance.document."+action, "governance_document", d.ID)
	})
	return d, err
}
