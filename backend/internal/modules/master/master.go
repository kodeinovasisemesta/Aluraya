// Package master owns organizational references and versioned clinical catalogs.
package master

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Service struct{ db *gorm.DB }

func New(db *gorm.DB) *Service { return &Service{db: db} }

type Node struct {
	ID         string          `json:"id"`
	FacilityID string          `json:"facility_id"`
	Kind       string          `json:"kind"`
	ParentID   *string         `json:"parent_id"`
	Code       string          `json:"code"`
	Name       string          `json:"name"`
	Attributes json.RawMessage `json:"attributes" gorm:"type:jsonb"`
	Active     bool            `json:"active"`
	Version    int             `json:"version"`
	CreatedBy  string          `json:"created_by"`
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  time.Time       `json:"updated_at"`
}

func (Node) TableName() string { return "master.organization_nodes" }

var uuid = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)
var code = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,63}$`)
var conflict = errors.New("version or lifecycle conflict")
var invalid = errors.New("invalid reference or input")
var selfReview = errors.New("separate reviewer required")
var kinds = map[string]string{"facilities": "facility", "units": "unit", "rooms": "room", "beds": "bed", "warehouses": "warehouse", "service-classes": "service_class"}

func textOK(v string, min, max int) bool {
	return utf8.RuneCountInString(strings.TrimSpace(v)) >= min && utf8.RuneCountInString(v) <= max
}
func pagination(r *http.Request) (int, int, error) {
	limit, offset := 50, 0
	var err error
	if v := r.URL.Query().Get("limit"); v != "" {
		limit, err = strconv.Atoi(v)
		if err != nil {
			return 0, 0, invalid
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		offset, err = strconv.Atoi(v)
		if err != nil {
			return 0, 0, invalid
		}
	}
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return 0, 0, invalid
	}
	return limit, offset, nil
}

// ServiceSettings are the care settings a unit can serve. ICU/HCU count as
// inpatient; supporting services use "other".
var ServiceSettings = map[string]bool{"outpatient": true, "emergency": true, "inpatient": true, "other": true}

// nodeAttributesOK checks the attributes the system itself reads. Other keys
// stay free-form configuration.
func nodeAttributesOK(kind string, v json.RawMessage) bool {
	if !object(v) {
		return false
	}
	var attrs map[string]json.RawMessage
	if json.Unmarshal(v, &attrs) != nil {
		return false
	}
	for key, max := range letterheadFields {
		if raw, ok := attrs[key]; ok {
			var text string
			if kind != "facility" || json.Unmarshal(raw, &text) != nil || utf8.RuneCountInString(text) > max {
				return false
			}
		}
	}
	raw, ok := attrs["service_setting"]
	if !ok {
		return true
	}
	var setting string
	return kind == "unit" && json.Unmarshal(raw, &setting) == nil && ServiceSettings[setting]
}

func object(v json.RawMessage) bool {
	var data map[string]any
	return len(v) <= 8192 && json.Unmarshal(v, &data) == nil && data != nil
}
func respond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func fail(w http.ResponseWriter, err error) {
	status, msg := 503, "Data master belum dapat diproses."
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		status, msg = 404, "Data master tidak ditemukan."
	case errors.Is(err, invalid):
		status, msg = 422, "Data atau referensi tidak valid."
	case errors.Is(err, selfReview):
		status, msg = 403, "Reviewer harus berbeda dari pembuat dan editor draft."
	case errors.Is(err, conflict):
		status, msg = 409, "Versi/status berubah atau referensi masih digunakan."
	default:
		var state interface{ SQLState() string }
		if errors.As(err, &state) && state.SQLState() == "23505" {
			status, msg = 409, "Kode atau revisi sudah digunakan."
		}
	}
	respond(w, status, map[string]any{"error": map[string]string{"message": msg}})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		fail(w, invalid)
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		fail(w, invalid)
		return false
	}
	return true
}
func event(ctx context.Context, tx *gorm.DB, p identityapi.Principal, action, typ, id, request string) error {
	return audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: typ, ObjectID: id, RequestID: request, Outcome: "success"})
}

func (s *Service) RegisterRoutes(mux *http.ServeMux, auth identityapi.Access) {
	mux.Handle("GET /api/v1/master/organization/{kind}", auth.Require("master.read")(http.HandlerFunc(s.listNodes)))
	mux.Handle("POST /api/v1/master/organization/{kind}", auth.Require("master.write")(http.HandlerFunc(s.createNode)))
	mux.Handle("PATCH /api/v1/master/organization/{kind}/{id}", auth.Require("master.write")(http.HandlerFunc(s.patchNode)))
	mux.Handle("GET /api/v1/master/letterhead", auth.Require("")(http.HandlerFunc(s.letterhead)))
	s.catalogRoutes(mux, auth)
}

// letterheadFields are the facility attributes printed in the letterhead (B1),
// with their maximum length.
var letterheadFields = map[string]int{"letterhead_address": 300, "letterhead_phone": 60, "letterhead_email": 120, "letterhead_website": 120, "letterhead_license": 120}

// Letterhead is the hospital header on every printed document. It holds no
// patient data, so any signed-in staff member may read it.
type Letterhead struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Phone   string `json:"phone"`
	Email   string `json:"email"`
	Website string `json:"website"`
	License string `json:"license"`
}

func (s *Service) letterhead(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var n Node
	if err := s.db.WithContext(r.Context()).Where("facility_id=? AND kind='facility' AND active", p.FacilityID).Order("created_at").Take(&n).Error; err != nil {
		fail(w, err)
		return
	}
	var attrs map[string]any
	_ = json.Unmarshal(n.Attributes, &attrs)
	text := func(key string) string { v, _ := attrs[key].(string); return v }
	respond(w, http.StatusOK, Letterhead{Name: n.Name, Address: text("letterhead_address"), Phone: text("letterhead_phone"), Email: text("letterhead_email"), Website: text("letterhead_website"), License: text("letterhead_license")})
}
func (s *Service) listNodes(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	kind, ok := kinds[r.PathValue("kind")]
	if !ok {
		fail(w, gorm.ErrRecordNotFound)
		return
	}
	limit, offset, err := pagination(r)
	if err != nil {
		fail(w, err)
		return
	}
	var items = []Node{}
	q := s.db.WithContext(r.Context()).Where("facility_id=? AND kind=?", p.FacilityID, kind)
	if search := strings.TrimSpace(r.URL.Query().Get("q")); search != "" {
		if len(search) > 100 {
			fail(w, invalid)
			return
		}
		q = q.Where("(name ILIKE ? OR code ILIKE ?)", "%"+search+"%", "%"+search+"%")
	}
	if err := q.Order("code").Limit(limit).Offset(offset).Find(&items).Error; err != nil {
		fail(w, err)
		return
	}
	respond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}

func (s *Service) validateParent(ctx context.Context, tx *gorm.DB, facilityID, kind string, parentID *string) error {
	if kind == "facility" {
		if parentID != nil {
			return invalid
		}
		return nil
	}
	if parentID == nil || !uuid.MatchString(*parentID) {
		return invalid
	}
	var p Node
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=? AND active=true", *parentID, facilityID).Take(&p).Error; err != nil {
		return invalid
	}
	allowed := false
	switch kind {
	case "unit", "service_class":
		allowed = p.Kind == "facility"
	case "room":
		allowed = p.Kind == "unit"
	case "bed":
		allowed = p.Kind == "room"
	case "warehouse":
		allowed = p.Kind == "facility" || p.Kind == "unit"
	}
	if !allowed {
		return invalid
	}
	return nil
}
func (s *Service) createNode(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	kind, ok := kinds[r.PathValue("kind")]
	if !ok {
		fail(w, gorm.ErrRecordNotFound)
		return
	}
	var in struct {
		ID         string          `json:"id"`
		Code       string          `json:"code"`
		Name       string          `json:"name"`
		ParentID   *string         `json:"parent_id"`
		Attributes json.RawMessage `json:"attributes"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if len(in.Attributes) == 0 {
		in.Attributes = json.RawMessage(`{}`)
	}
	if !code.MatchString(in.Code) || !textOK(in.Name, 2, 200) || !nodeAttributesOK(kind, in.Attributes) {
		fail(w, invalid)
		return
	}
	id, err := audit.NewID()
	if err != nil {
		fail(w, err)
		return
	}
	if kind == "facility" {
		id = p.FacilityID
		if in.ID != "" && in.ID != p.FacilityID {
			fail(w, invalid)
			return
		}
	} else if in.ID != "" {
		if kind != "unit" || in.ID != p.UnitID || !uuid.MatchString(in.ID) {
			fail(w, invalid)
			return
		}
		id = in.ID
	}
	now := time.Now().UTC()
	n := Node{ID: id, FacilityID: p.FacilityID, Kind: kind, ParentID: in.ParentID, Code: strings.ToUpper(in.Code), Name: in.Name, Attributes: in.Attributes, Active: true, Version: 1, CreatedBy: p.ID, CreatedAt: now, UpdatedAt: now}
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := s.validateParent(r.Context(), tx, p.FacilityID, kind, in.ParentID); err != nil {
			return err
		}
		if err := tx.Create(&n).Error; err != nil {
			return err
		}
		return event(r.Context(), tx, p, "master.organization.created", kind, id, httpserver.RequestID(r.Context()))
	})
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, 201, map[string]any{"item": n})
}
func (s *Service) patchNode(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	kind, ok := kinds[r.PathValue("kind")]
	id := r.PathValue("id")
	if !ok || !uuid.MatchString(id) {
		fail(w, gorm.ErrRecordNotFound)
		return
	}
	var in struct {
		Version    int             `json:"version"`
		Name       *string         `json:"name"`
		Active     *bool           `json:"active"`
		Attributes json.RawMessage `json:"attributes"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Version < 1 || (in.Name != nil && !textOK(*in.Name, 2, 200)) || (len(in.Attributes) > 0 && !nodeAttributesOK(kind, in.Attributes)) {
		fail(w, invalid)
		return
	}
	var n Node
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		// Facility lock serializes parent changes/child creation in this hierarchy.
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "organization:"+p.FacilityID).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=? AND kind=?", id, p.FacilityID, kind).Take(&n).Error; err != nil {
			return err
		}
		if n.Version != in.Version {
			return conflict
		}
		if in.Active != nil && !*in.Active {
			var count int64
			if err := tx.Model(&Node{}).Where("facility_id=? AND parent_id=? AND active=true", p.FacilityID, id).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return conflict
			}
		}
		if in.Active != nil && *in.Active && !n.Active {
			if err := s.validateParent(r.Context(), tx, p.FacilityID, n.Kind, n.ParentID); err != nil {
				return err
			}
		}
		if in.Name != nil {
			n.Name = strings.TrimSpace(*in.Name)
		}
		if in.Active != nil {
			n.Active = *in.Active
		}
		if len(in.Attributes) > 0 {
			n.Attributes = in.Attributes
		}
		n.Version++
		n.UpdatedAt = time.Now().UTC()
		if err := tx.Save(&n).Error; err != nil {
			return err
		}
		return event(r.Context(), tx, p, "master.organization.updated", kind, id, httpserver.RequestID(r.Context()))
	})
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, 200, map[string]any{"item": n})
}

func (s *Service) ValidateUnit(ctx context.Context, tx *gorm.DB, facilityID, unitID string) error {
	if tx == nil {
		tx = s.db
	}
	if !uuid.MatchString(facilityID) || !uuid.MatchString(unitID) {
		return invalid
	}
	// A caller-owned transaction keeps the validated reference active until its
	// write commits, including when organization deactivation runs concurrently.
	var node Node
	err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Select("id").Where("id=? AND facility_id=? AND kind='unit' AND active=true", unitID, facilityID).Take(&node).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return invalid
	}
	return err
}
func (s *Service) ValidateAction(ctx context.Context, tx *gorm.DB, facilityID, actionCode string) error {
	if tx == nil {
		tx = s.db
	}
	if !uuid.MatchString(facilityID) || !code.MatchString(strings.TrimSpace(actionCode)) {
		return invalid
	}
	var entry CatalogEntry
	err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Select("id").Where("facility_id=? AND kind='procedure' AND lower(code)=lower(?) AND status='active' AND effective_from <= (CURRENT_TIMESTAMP AT TIME ZONE 'Asia/Jakarta')::date AND (effective_to IS NULL OR effective_to >= (CURRENT_TIMESTAMP AT TIME ZONE 'Asia/Jakarta')::date)", facilityID, strings.TrimSpace(actionCode)).Take(&entry).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return invalid
	}
	return err
}
