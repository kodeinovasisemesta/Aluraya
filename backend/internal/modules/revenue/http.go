package revenue

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"
)

func (s *Service) RegisterRoutes(mux *http.ServeMux, access identityapi.Access) {
	add := func(method, path, permission string, h http.HandlerFunc) {
		mux.Handle(method+" /api/v1/revenue/"+path, access.Require(permission)(h))
	}
	add("GET", "guarantors", "revenue.read", s.guarantorsHTTP)
	add("GET", "guarantors/{id}", "revenue.read", s.getGuarantorHTTP)
	add("POST", "guarantors", "revenue.write", s.createGuarantorHTTP)
	add("PATCH", "guarantors/{id}", "revenue.write", s.patchGuarantorHTTP)
	for _, kind := range []string{"contracts", "tariffs", "packages"} {
		add("GET", kind, "revenue.read", s.listHTTP(kind))
		add("GET", kind+"/{id}", "revenue.read", s.getHTTP(kind))
		add("POST", kind, "revenue.write", s.saveHTTP(kind, false))
		add("PATCH", kind+"/{id}", "revenue.write", s.saveHTTP(kind, true))
		for _, action := range []string{"submit", "approve", "revise"} {
			permission := "revenue.write"
			if action == "approve" {
				permission = "revenue.review"
			}
			add("POST", kind+"/{id}/"+action, permission, s.transitionHTTP(kind, action))
		}
	}
	add("POST", "quotes", "revenue.quote", s.quoteHTTP)
	add("GET", "quotes/{id}", "revenue.read", s.getQuoteHTTP)
	s.RegisterChargeRoutes(mux, access)
}
func revRespond(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func revFailure(w http.ResponseWriter, err error) {
	var p *revenueProblem
	if errors.As(err, &p) {
		revRespond(w, p.Status, map[string]any{"error": map[string]string{"code": p.Code, "message": p.Message}})
		return
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		revRespond(w, 404, map[string]any{"error": map[string]string{"code": "REVENUE_NOT_FOUND", "message": "Master tidak ditemukan pada fasilitas ini."}})
		return
	}
	var state interface{ SQLState() string }
	if errors.As(err, &state) && (state.SQLState() == "23505" || state.SQLState() == "23503" || state.SQLState() == "23514") {
		revRespond(w, 409, map[string]any{"error": map[string]string{"code": "REVENUE_CONSTRAINT", "message": "Kode duplikat, referensi atau versi master tidak sesuai."}})
		return
	}
	revRespond(w, 503, map[string]any{"error": map[string]string{"code": "REVENUE_UNAVAILABLE", "message": "Layanan tarif belum tersedia."}})
}
func revDecode(w http.ResponseWriter, r *http.Request, v any) bool {
	media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || media != "application/json" {
		revFailure(w, &revenueProblem{415, "JSON_REQUIRED", "Gunakan JSON."})
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 96<<10)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || !errors.Is(d.Decode(new(any)), io.EOF) {
		revFailure(w, revInvalid("Isi JSON tidak valid; nominal harus berupa string desimal."))
		return false
	}
	return true
}
func revPrincipal(w http.ResponseWriter, r *http.Request) (identityapi.Principal, bool) {
	p, ok := identityapi.PrincipalFromContext(r.Context())
	if !ok {
		revFailure(w, &revenueProblem{401, "UNAUTHENTICATED", "Silakan masuk."})
	}
	return p, ok
}
func revPagination(r *http.Request) (int, int, error) {
	limit, offset := 50, 0
	for key, out := range map[string]*int{"limit": &limit, "offset": &offset} {
		if v := r.URL.Query().Get(key); v != "" {
			n, e := strconv.Atoi(v)
			if e != nil {
				return 0, 0, revInvalid("Pagination tidak valid.")
			}
			*out = n
		}
	}
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return 0, 0, revInvalid("Limit 1–100 dan offset 0–100000.")
	}
	return limit, offset, nil
}
func listQuery(s *Service, r *http.Request, facility string) (*gorm.DB, int, int, error) {
	limit, offset, e := revPagination(r)
	if e != nil {
		return nil, 0, 0, e
	}
	q := s.db.WithContext(r.Context()).Where("facility_id=?", facility)
	if search := strings.TrimSpace(r.URL.Query().Get("q")); search != "" {
		if len(search) > 100 {
			return nil, 0, 0, revInvalid("Pencarian terlalu panjang.")
		}
		q = q.Where("(name ILIKE ? OR code ILIKE ?)", "%"+search+"%", "%"+search+"%")
	}
	if status := r.URL.Query().Get("status"); status != "" {
		if status != "draft" && status != "submitted" && status != "active" && status != "retired" {
			return nil, 0, 0, revInvalid("Status tidak valid.")
		}
		q = q.Where("status=?", status)
	}
	return q.Order("created_at DESC,id").Limit(limit).Offset(offset), limit, offset, nil
}
func (s *Service) guarantorsHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := revPrincipal(w, r)
	if !ok {
		return
	}
	q, limit, offset, e := listQuery(s, r, p.FacilityID)
	if e != nil {
		revFailure(w, e)
		return
	}
	if r.URL.Query().Get("status") != "" {
		revFailure(w, revInvalid("Penjamin memakai active, bukan status review."))
		return
	}
	items := []Guarantor{}
	if e = q.Find(&items).Error; e != nil {
		revFailure(w, e)
		return
	}
	revRespond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
func (s *Service) getGuarantorHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := revPrincipal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !revUUID.MatchString(id) {
		revFailure(w, revInvalid("ID penjamin harus UUID."))
		return
	}
	var g Guarantor
	if e := s.db.WithContext(r.Context()).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&g).Error; e != nil {
		revFailure(w, e)
		return
	}
	revRespond(w, 200, map[string]any{"item": g})
}
func guarantorKind(v string) bool {
	return v == "bpjs" || v == "insurance" || v == "corporate" || v == "self_pay"
}
func (s *Service) createGuarantorHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := revPrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		Code   string `json:"code"`
		Name   string `json:"name"`
		Kind   string `json:"kind"`
		Active *bool  `json:"active"`
	}
	if !revDecode(w, r, &in) {
		return
	}
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	if !revCode.MatchString(in.Code) || !textOK(in.Name, 2, 200) || !guarantorKind(in.Kind) {
		revFailure(w, revInvalid("Kode, nama dan jenis penjamin wajib valid."))
		return
	}
	id, e := audit.NewID()
	if e != nil {
		revFailure(w, e)
		return
	}
	now := s.now()
	g := Guarantor{ID: id, FacilityID: p.FacilityID, Code: in.Code, Name: strings.TrimSpace(in.Name), Kind: in.Kind, Active: true, Version: 1, CreatedBy: p.ID, UpdatedBy: p.ID, CreatedAt: now, UpdatedAt: now}
	if in.Active != nil {
		g.Active = *in.Active
	}
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := tx.Create(&g).Error; e != nil {
			return e
		}
		return s.event(r.Context(), tx, p, "revenue.guarantor.created", "guarantor", id, httpserver.RequestID(r.Context()))
	})
	if e != nil {
		revFailure(w, e)
		return
	}
	revRespond(w, 201, map[string]any{"item": g})
}
func (s *Service) patchGuarantorHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := revPrincipal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !revUUID.MatchString(id) {
		revFailure(w, revInvalid("ID penjamin harus UUID."))
		return
	}
	var in struct {
		Version int64   `json:"version"`
		Name    *string `json:"name"`
		Kind    *string `json:"kind"`
		Active  *bool   `json:"active"`
	}
	if !revDecode(w, r, &in) {
		return
	}
	var g Guarantor
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&g).Error; e != nil {
			return e
		}
		if in.Version < 1 || in.Version != g.Version {
			return revConflict("Versi penjamin berubah.")
		}
		if in.Name != nil {
			if !textOK(*in.Name, 2, 200) {
				return revInvalid("Nama penjamin tidak valid.")
			}
			g.Name = strings.TrimSpace(*in.Name)
		}
		if in.Kind != nil {
			if !guarantorKind(*in.Kind) {
				return revInvalid("Jenis penjamin tidak valid.")
			}
			g.Kind = *in.Kind
		}
		if in.Active != nil {
			g.Active = *in.Active
		}
		g.Version++
		g.UpdatedBy = p.ID
		g.UpdatedAt = s.now()
		if e := tx.Save(&g).Error; e != nil {
			return e
		}
		return s.event(r.Context(), tx, p, "revenue.guarantor.updated", "guarantor", id, httpserver.RequestID(r.Context()))
	})
	if e != nil {
		revFailure(w, e)
		return
	}
	revRespond(w, 200, map[string]any{"item": g})
}
func (s *Service) listHTTP(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := revPrincipal(w, r)
		if !ok {
			return
		}
		q, limit, offset, e := listQuery(s, r, p.FacilityID)
		if e != nil {
			revFailure(w, e)
			return
		}
		var items any
		switch kind {
		case "contracts":
			v := []Contract{}
			e = q.Find(&v).Error
			for i := range v {
				v[i].dates()
			}
			items = v
		case "tariffs":
			v := []Tariff{}
			e = q.Find(&v).Error
			for i := range v {
				v[i].dates()
			}
			items = v
		case "packages":
			v := []Package{}
			e = q.Find(&v).Error
			for i := range v {
				v[i].dates()
			}
			items = v
		}
		if e != nil {
			revFailure(w, e)
			return
		}
		revRespond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
	}
}
func (s *Service) getHTTP(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := revPrincipal(w, r)
		if !ok {
			return
		}
		item, e := s.loadMaster(r.Context(), s.db, p.FacilityID, kind, r.PathValue("id"), false)
		if e != nil {
			revFailure(w, e)
			return
		}
		revRespond(w, 200, map[string]any{"item": item})
	}
}
func (s *Service) saveHTTP(kind string, patch bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := revPrincipal(w, r)
		if !ok {
			return
		}
		var in MasterInput
		if !revDecode(w, r, &in) {
			return
		}
		var item any
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "revenue-master:"+p.FacilityID).Error; e != nil {
				return e
			}
			value, e := s.validateInput(r.Context(), tx, p.FacilityID, kind, &in)
			if e != nil {
				return e
			}
			base := masterBase(value)
			now := s.now()
			action := "created"
			if patch {
				old, e := s.loadMaster(r.Context(), tx, p.FacilityID, kind, r.PathValue("id"), true)
				if e != nil {
					return e
				}
				oldBase := masterBase(old)
				if oldBase.Status != "draft" || in.Version < 1 || oldBase.Version != in.Version {
					return revConflict("Hanya draft versi terbaru dapat diedit.")
				}
				if !immutableKey(old, value) {
					return revInvalid("Kode dan kunci layanan/penjamin master tidak dapat diganti; buat lineage baru.")
				}
				content := *base
				*base = *oldBase
				base.Name = content.Name
				base.Currency = content.Currency
				base.EffectiveFrom = content.EffectiveFrom
				base.EffectiveUntil = content.EffectiveUntil
				base.Version++
				base.UpdatedBy = p.ID
				base.UpdatedAt = now
				if e = tx.Save(value).Error; e != nil {
					return e
				}
				action = "updated"
			} else {
				id, e := audit.NewID()
				if e != nil {
					return e
				}
				base.ID = id
				base.FacilityID = p.FacilityID
				base.LineageID = id
				base.Revision = 1
				base.Version = 1
				base.Status = "draft"
				base.CreatedBy = p.ID
				base.UpdatedBy = p.ID
				base.CreatedAt = now
				base.UpdatedAt = now
				if e = tx.Create(value).Error; e != nil {
					return e
				}
			}
			item = value
			return s.event(r.Context(), tx, p, "revenue."+kind+"."+action, kind, base.ID, httpserver.RequestID(r.Context()))
		})
		if e != nil {
			revFailure(w, e)
			return
		}
		status := 201
		if patch {
			status = 200
		}
		revRespond(w, status, map[string]any{"item": item})
	}
}
func (s *Service) transitionHTTP(kind, action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := revPrincipal(w, r)
		if !ok {
			return
		}
		var in struct {
			Version int64 `json:"version"`
		}
		if !revDecode(w, r, &in) {
			return
		}
		var item any
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "revenue-master:"+p.FacilityID).Error; e != nil {
				return e
			}
			v, e := s.loadMaster(r.Context(), tx, p.FacilityID, kind, r.PathValue("id"), true)
			if e != nil {
				return e
			}
			base := masterBase(v)
			if in.Version < 1 || base.Version != in.Version {
				return revConflict("Versi master berubah.")
			}
			now := s.now()
			switch action {
			case "submit":
				if base.Status != "draft" {
					return revConflict("Hanya draft dapat diajukan.")
				}
				base.Status = "submitted"
				base.SubmittedBy = &p.ID
				base.SubmittedAt = &now
				base.Version++
				base.UpdatedAt = now
				if e = tx.Save(v).Error; e != nil {
					return e
				}
			case "approve":
				if e = s.approveMaster(r.Context(), tx, p, kind, v, httpserver.RequestID(r.Context())); e != nil {
					return e
				}
			case "revise":
				if base.Status != "active" {
					return revConflict("Revisi dimulai dari versi aktif terbaru.")
				}
				var pending int64
				if e = tx.Table(table(kind)).Where("facility_id=? AND lineage_id=? AND status IN ('draft','submitted')", p.FacilityID, base.LineageID).Count(&pending).Error; e != nil {
					return e
				}
				if pending > 0 {
					return revConflict("Masih ada draft/review pada lineage ini.")
				}
				var max int
				if e = tx.Table(table(kind)).Select("COALESCE(MAX(revision),0)").Where("lineage_id=? AND facility_id=?", base.LineageID, p.FacilityID).Scan(&max).Error; e != nil {
					return e
				}
				id, e := audit.NewID()
				if e != nil {
					return e
				}
				base.ID = id
				base.Revision = max + 1
				base.Version = 1
				base.Status = "draft"
				base.SupersededFrom = nil
				base.CreatedBy = p.ID
				base.UpdatedBy = p.ID
				base.CreatedAt = now
				base.UpdatedAt = now
				base.SubmittedBy = nil
				base.SubmittedAt = nil
				base.ReviewedBy = nil
				base.ReviewedAt = nil
				if e = tx.Create(v).Error; e != nil {
					return e
				}
			}
			item = v
			return s.event(r.Context(), tx, p, "revenue."+kind+"."+action, kind, base.ID, httpserver.RequestID(r.Context()))
		})
		if e != nil {
			revFailure(w, e)
			return
		}
		status := 200
		if action == "revise" {
			status = 201
		}
		revRespond(w, status, map[string]any{"item": item})
	}
}
