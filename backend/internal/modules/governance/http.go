package governance

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) RegisterRoutes(mux *http.ServeMux, auth identityapi.Access) {
	add := func(method, path, permission string, handler http.HandlerFunc) {
		mux.Handle(method+" /api/v1/"+path, auth.Require(permission)(handler))
	}
	add("GET", "governance/documents", "governance.read", s.listDocuments)
	add("POST", "governance/documents", "governance.write", s.createDocument)
	add("GET", "governance/documents/{id}", "governance.read", s.getDocument)
	add("PATCH", "governance/documents/{id}", "governance.write", s.patchDocument)
	add("GET", "governance/documents/{id}/snapshot", "governance.read", s.snapshot)
	add("POST", "governance/documents/{id}/revisions", "governance.write", s.revise)
	for _, action := range []string{"submit", "approve", "publish", "retire"} {
		permission := "governance.write"
		if action == "approve" || action == "publish" || action == "retire" {
			permission = "governance.review"
		}
		add("POST", "governance/documents/{id}/"+action, permission, func(w http.ResponseWriter, r *http.Request) { s.transitionHTTP(w, r, action) })
	}
	add("GET", "quality/cases", "quality.read", s.listCases)
	add("POST", "quality/cases", "quality.report", s.createCase)
	add("POST", "quality/cases/{id}/assign", "quality.manage", s.assignCase)
	add("PATCH", "quality/cases/{id}", "quality.manage", s.patchCase)
}
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, code, message string) {
	respond(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		fail(w, 415, "JSON_REQUIRED", "Gunakan JSON.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 48<<10)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if dec.Decode(dst) != nil || !errors.Is(dec.Decode(new(any)), io.EOF) {
		fail(w, 400, "INVALID_JSON", "Isi permintaan tidak valid.")
		return false
	}
	return true
}
func resultError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		fail(w, 404, "NOT_FOUND", "Data tidak ditemukan pada scope ini.")
	case errors.Is(err, errConflict):
		fail(w, 409, "VERSION_CONFLICT", "Versi atau status berubah. Muat ulang data.")
	case errors.Is(err, errSelfReview):
		fail(w, 403, "SEPARATE_REVIEWER_REQUIRED", "Review harus dilakukan petugas berbeda dari pembuat.")
	case errors.Is(err, errTriageThresholds):
		fail(w, 422, "INVALID_TRIAGE_THRESHOLDS", "Ambang tanda bahaya pada protokol triase belum sesuai format. Periksa sumber, kelompok usia, tanda vital (min/maks) dan angka bulat GCS, nyeri serta target waktu tanggap.")
	case errors.Is(err, ErrScreeningInstrument):
		fail(w, 422, "INVALID_SCREENING_INSTRUMENT", "Instrumen skrining belum sesuai format. Periksa domain, sumber, tempat pakai (outpatient, emergency, inpatient), butir dan pilihan berskor bulat, serta kategori skor yang berurutan tanpa celah dan menutup seluruh rentang skor.")
	case errors.Is(err, errInvalid):
		fail(w, 422, "INVALID_INPUT", "Data atau waktu efektif belum memenuhi syarat.")
	default:
		fail(w, 503, "GOVERNANCE_UNAVAILABLE", "Layanan belum dapat memproses permintaan.")
	}
}
func pagination(r *http.Request) (int, int) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit < 1 || limit > 100 {
		limit = 50
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if offset < 0 || offset > 100000 {
		offset = 0
	}
	return limit, offset
}

func (s *Service) listDocuments(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	q := s.db.WithContext(r.Context()).Where("facility_id=?", p.FacilityID)
	if p.Role != "admin" {
		q = q.Where("published_at IS NOT NULL")
	}
	if kind := r.URL.Query().Get("type"); kind != "" {
		q = q.Where("type=?", kind)
	}
	if status := r.URL.Query().Get("status"); status != "" {
		q = q.Where("status=?", status)
	}
	if search := strings.TrimSpace(r.URL.Query().Get("q")); search != "" {
		if len(search) > 120 {
			resultError(w, errInvalid)
			return
		}
		q = q.Where("(title ILIKE ? OR code ILIKE ?)", "%"+search+"%", "%"+search+"%")
	}
	limit, offset := pagination(r)
	items := []Document{}
	if err := q.Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&items).Error; err != nil {
		resultError(w, err)
		return
	}
	respond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
func (s *Service) getDocument(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	d, err := s.scopedDoc(s.db.WithContext(r.Context()), p, r.PathValue("id"), false)
	if err != nil {
		resultError(w, err)
		return
	}
	respond(w, 200, map[string]any{"item": d})
}
func (s *Service) createDocument(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var input struct {
		Type        string     `json:"type"`
		Code        string     `json:"code"`
		Title       string     `json:"title"`
		Body        string     `json:"body"`
		ContentType string     `json:"content_type"`
		EffectiveAt *time.Time `json:"effective_at"`
	}
	if !decode(w, r, &input) {
		return
	}
	now := s.now()
	d := Document{FacilityID: p.FacilityID, Type: input.Type, Code: strings.TrimSpace(input.Code), Title: strings.TrimSpace(input.Title), Body: input.Body, ContentType: input.ContentType, Revision: 1, Version: 1, Status: "draft", EffectiveAt: now, CreatedBy: p.ID, LastEditedBy: p.ID, CreatedAt: now, UpdatedAt: now}
	if input.EffectiveAt != nil {
		d.EffectiveAt = input.EffectiveAt.UTC()
	}
	if d.ContentType == "" {
		d.ContentType = "text/plain"
	}
	if e := checkDocument(d); e != nil {
		resultError(w, e)
		return
	}
	var err error
	d.ID, err = audit.NewID()
	if err != nil {
		resultError(w, err)
		return
	}
	d.StreamID, err = audit.NewID()
	if err != nil {
		resultError(w, err)
		return
	}
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		res := tx.Exec("INSERT INTO governance.document_streams(id,facility_id,type,code) VALUES(?,?,?,?) ON CONFLICT(facility_id,type,code) DO NOTHING", d.StreamID, p.FacilityID, d.Type, d.Code)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return errConflict
		}
		if e := tx.Create(&d).Error; e != nil {
			return e
		}
		return s.record(r, tx, p, "governance.document.create", "governance_document", d.ID)
	})
	if err != nil {
		resultError(w, err)
		return
	}
	respond(w, 201, map[string]any{"item": d})
}
func (s *Service) patchDocument(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var input struct {
		Version     int        `json:"version"`
		Title       *string    `json:"title"`
		Body        *string    `json:"body"`
		ContentType *string    `json:"content_type"`
		EffectiveAt *time.Time `json:"effective_at"`
	}
	if !decode(w, r, &input) {
		return
	}
	var d Document
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var e error
		d, e = s.scopedDoc(tx, p, r.PathValue("id"), true)
		if e != nil {
			return e
		}
		if d.Status != "draft" || d.Version != input.Version {
			return errConflict
		}
		if input.Title != nil {
			d.Title = strings.TrimSpace(*input.Title)
		}
		if input.Body != nil {
			d.Body = *input.Body
		}
		if input.ContentType != nil {
			d.ContentType = *input.ContentType
		}
		if input.EffectiveAt != nil {
			d.EffectiveAt = input.EffectiveAt.UTC()
		}
		if e = checkDocument(d); e != nil {
			return e
		}
		d.Version++
		d.LastEditedBy = p.ID
		d.UpdatedAt = s.now()
		if e = tx.Save(&d).Error; e != nil {
			return e
		}
		return s.record(r, tx, p, "governance.document.update", "governance_document", d.ID)
	})
	if err != nil {
		resultError(w, err)
		return
	}
	respond(w, 200, map[string]any{"item": d})
}
func (s *Service) transitionHTTP(w http.ResponseWriter, r *http.Request, action string) {
	var input struct {
		Version int `json:"version"`
	}
	if !decode(w, r, &input) {
		return
	}
	p, _ := identityapi.PrincipalFromContext(r.Context())
	d, err := s.transition(r, p, r.PathValue("id"), action, input.Version)
	if err != nil {
		resultError(w, err)
		return
	}
	respond(w, 200, map[string]any{"item": d})
}
func (s *Service) revise(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Version int     `json:"version"`
		Title   *string `json:"title"`
		Body    *string `json:"body"`
	}
	if !decode(w, r, &input) {
		return
	}
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var d Document
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		old, e := s.scopedDoc(tx, p, r.PathValue("id"), false)
		if e != nil {
			return e
		}
		if e = lockStream(tx, old); e != nil {
			return e
		}
		old, e = s.scopedDoc(tx, p, old.ID, true)
		if e != nil {
			return e
		}
		if old.Version != input.Version || (old.Status != "active" && old.Status != "retired") {
			return errConflict
		}
		var last int
		if e = tx.Model(&Document{}).Where("stream_id=?", old.StreamID).Select("COALESCE(max(revision),0)").Scan(&last).Error; e != nil {
			return e
		}
		var pending int64
		if e = tx.Model(&Document{}).Where("stream_id=? AND status IN ('draft','submitted','approved')", old.StreamID).Count(&pending).Error; e != nil {
			return e
		}
		if pending > 0 {
			return errConflict
		}
		d = old
		d.ID, e = audit.NewID()
		if e != nil {
			return e
		}
		d.Revision = last + 1
		d.Version = 1
		d.Status = "draft"
		d.CreatedBy = p.ID
		d.LastEditedBy = p.ID
		d.SubmittedBy = nil
		d.ReviewedBy = nil
		d.ReviewedAt = nil
		d.PublishedAt = nil
		d.RetiredAt = nil
		d.ContentHash = ""
		d.EffectiveAt = s.now()
		d.CreatedAt = s.now()
		d.UpdatedAt = s.now()
		if input.Title != nil {
			d.Title = strings.TrimSpace(*input.Title)
		}
		if input.Body != nil {
			d.Body = *input.Body
		}
		if e = checkDocument(d); e != nil {
			return e
		}
		if e = tx.Create(&d).Error; e != nil {
			return e
		}
		return s.record(r, tx, p, "governance.document.revise", "governance_document", d.ID)
	})
	if err != nil {
		resultError(w, err)
		return
	}
	respond(w, 201, map[string]any{"item": d})
}
func (s *Service) snapshot(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	d, err := s.scopedDoc(s.db.WithContext(r.Context()), p, r.PathValue("id"), false)
	if err != nil || d.PublishedAt == nil {
		resultError(w, gorm.ErrRecordNotFound)
		return
	}
	if d.ContentHash == "" || d.ContentHash != hashDocument(d) {
		fail(w, 503, "SNAPSHOT_INTEGRITY_FAILURE", "Bukti versi dokumen tidak sesuai.")
		return
	}
	// Lifecycle metadata (status/version/retired_at) may change. The consumer's
	// snapshot contains only the approved content projection covered by the hash.
	snapshot := map[string]any{
		"id": d.ID, "stream_id": d.StreamID, "type": d.Type, "code": d.Code,
		"title": d.Title, "body": d.Body, "content_type": d.ContentType,
		"revision": d.Revision, "effective_at": d.EffectiveAt, "content_hash": d.ContentHash,
	}
	respond(w, 200, map[string]any{"item": snapshot, "sha256": d.ContentHash, "immutable": true})
}

func (s *Service) listCases(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	q := s.db.WithContext(r.Context()).Where("facility_id=?", p.FacilityID)
	if p.Role != "admin" {
		q = q.Where("reported_by=?", p.ID)
	}
	if v := r.URL.Query().Get("status"); v != "" {
		q = q.Where("status=?", v)
	}
	if search := strings.TrimSpace(r.URL.Query().Get("q")); search != "" {
		if len(search) > 120 {
			resultError(w, errInvalid)
			return
		}
		q = q.Where("title ILIKE ?", "%"+search+"%")
	}
	limit, offset := pagination(r)
	items := []Case{}
	if err := q.Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&items).Error; err != nil {
		resultError(w, err)
		return
	}
	respond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
func (s *Service) createCase(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var input struct {
		Type        string    `json:"type"`
		Title       string    `json:"title"`
		Description string    `json:"description"`
		UnitID      string    `json:"unit_id"`
		OccurredAt  time.Time `json:"occurred_at"`
		Priority    string    `json:"priority"`
	}
	if !decode(w, r, &input) {
		return
	}
	if (input.Type != "incident" && input.Type != "complaint") || len(strings.TrimSpace(input.Title)) < 3 || len(input.Title) > 200 || len(strings.TrimSpace(input.Description)) < 5 || len(input.Description) > 10000 || !uuid.MatchString(input.UnitID) || input.OccurredAt.IsZero() || input.OccurredAt.After(s.now().Add(5*time.Minute)) || (input.Priority != "low" && input.Priority != "normal" && input.Priority != "high") {
		resultError(w, errInvalid)
		return
	}
	id, err := audit.NewID()
	if err != nil {
		resultError(w, err)
		return
	}
	c := Case{ID: id, FacilityID: p.FacilityID, UnitID: input.UnitID, Type: input.Type, Title: strings.TrimSpace(input.Title), Description: input.Description, Priority: input.Priority, OccurredAt: input.OccurredAt.UTC(), ReportedBy: p.ID, Status: "open", Version: 1, CreatedAt: s.now(), UpdatedAt: s.now()}
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if s.refs == nil || s.refs.ValidateUnit(r.Context(), tx, p.FacilityID, c.UnitID) != nil {
			return errInvalid
		}
		if e := tx.Create(&c).Error; e != nil {
			return e
		}
		return s.record(r, tx, p, "quality.case.report", "quality_case", c.ID)
	})
	if err != nil {
		resultError(w, err)
		return
	}
	respond(w, 201, map[string]any{"item": c})
}
func (s *Service) assignCase(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var input struct {
		Version    int    `json:"version"`
		AssignedTo string `json:"assigned_to"`
	}
	if !decode(w, r, &input) {
		return
	}
	if !uuid.MatchString(r.PathValue("id")) || !uuid.MatchString(input.AssignedTo) {
		resultError(w, errInvalid)
		return
	}
	var c Case
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=?", r.PathValue("id"), p.FacilityID).Take(&c).Error; e != nil {
			return e
		}
		if c.Version != input.Version || c.Status == "closed" {
			return errConflict
		}
		if s.refs == nil || s.refs.ValidateUser(r.Context(), tx, p.FacilityID, input.AssignedTo) != nil {
			return errInvalid
		}
		c.AssignedTo = &input.AssignedTo
		c.Status = "assigned"
		c.Version++
		c.UpdatedAt = s.now()
		if e := tx.Save(&c).Error; e != nil {
			return e
		}
		return s.record(r, tx, p, "quality.case.assign", "quality_case", c.ID)
	})
	if err != nil {
		resultError(w, err)
		return
	}
	respond(w, 200, map[string]any{"item": c})
}
func (s *Service) patchCase(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var input struct {
		Version int    `json:"version"`
		Status  string `json:"status"`
	}
	if !decode(w, r, &input) {
		return
	}
	if !uuid.MatchString(r.PathValue("id")) || (input.Status != "open" && input.Status != "closed") {
		resultError(w, errInvalid)
		return
	}
	var c Case
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=?", r.PathValue("id"), p.FacilityID).Take(&c).Error; e != nil {
			return e
		}
		if c.Version != input.Version {
			return errConflict
		}
		c.Status = input.Status
		c.Version++
		c.UpdatedAt = s.now()
		if e := tx.Save(&c).Error; e != nil {
			return e
		}
		return s.record(r, tx, p, "quality.case.status", "quality_case", c.ID)
	})
	if err != nil {
		resultError(w, err)
		return
	}
	respond(w, 200, map[string]any{"item": c})
}
