package master

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CatalogEntry struct {
	ID            string          `json:"id"`
	LineageID     string          `json:"lineage_id"`
	FacilityID    string          `json:"facility_id"`
	Kind          string          `json:"kind"`
	Code          string          `json:"code"`
	Name          string          `json:"name"`
	CodeSystem    string          `json:"code_system"`
	CodeVersion   string          `json:"code_version"`
	EffectiveFrom string          `json:"effective_from" gorm:"type:date"`
	EffectiveTo   *string         `json:"effective_to" gorm:"type:date"`
	Mapping       json.RawMessage `json:"mapping" gorm:"type:jsonb"`
	Revision      int             `json:"revision"`
	Version       int             `json:"version"`
	Status        string          `json:"status"`
	CreatedBy     string          `json:"created_by"`
	ReviewedBy    *string         `json:"reviewed_by"`
	UpdatedBy     *string         `json:"updated_by"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

func (CatalogEntry) TableName() string { return "master.catalog_entries" }

type CatalogInput struct {
	Version       int             `json:"version"`
	Kind          string          `json:"kind"`
	Code          string          `json:"code"`
	Name          string          `json:"name"`
	CodeSystem    string          `json:"code_system"`
	CodeVersion   string          `json:"code_version"`
	EffectiveFrom string          `json:"effective_from"`
	EffectiveTo   *string         `json:"effective_to"`
	Mapping       json.RawMessage `json:"mapping"`
}

func dateOK(from string, to *string) bool {
	a, e := time.Parse("2006-01-02", from)
	if e != nil {
		return false
	}
	if to != nil {
		b, e := time.Parse("2006-01-02", *to)
		if e != nil || b.Before(a) {
			return false
		}
	}
	return true
}
func (in *CatalogInput) valid() bool {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if len(in.Mapping) == 0 {
		in.Mapping = json.RawMessage(`{}`)
	}
	return (in.Kind == "diagnosis" || in.Kind == "procedure" || in.Kind == "examination" || in.Kind == "unit" || in.Kind == "complaint") && code.MatchString(in.Code) && textOK(in.Name, 2, 200) && textOK(in.CodeSystem, 2, 120) && textOK(in.CodeVersion, 1, 64) && dateOK(in.EffectiveFrom, in.EffectiveTo) && object(in.Mapping)
}
func (e *CatalogEntry) dates() {
	if len(e.EffectiveFrom) > 10 {
		e.EffectiveFrom = e.EffectiveFrom[:10]
	}
	if e.EffectiveTo != nil && len(*e.EffectiveTo) > 10 {
		v := (*e.EffectiveTo)[:10]
		e.EffectiveTo = &v
	}
}
func (s *Service) catalogRoutes(mux *http.ServeMux, auth identityapi.Access) {
	mux.Handle("GET /api/v1/master/catalogs", auth.Require("catalog.read")(http.HandlerFunc(s.listCatalog)))
	mux.Handle("POST /api/v1/master/catalogs", auth.Require("catalog.write")(http.HandlerFunc(s.createCatalog)))
	mux.Handle("PATCH /api/v1/master/catalogs/{id}", auth.Require("catalog.write")(http.HandlerFunc(s.updateCatalog)))
	mux.Handle("POST /api/v1/master/catalogs/{id}/submit", auth.Require("catalog.write")(http.HandlerFunc(s.catalogTransition("submit"))))
	mux.Handle("POST /api/v1/master/catalogs/{id}/approve", auth.Require("catalog.review")(http.HandlerFunc(s.catalogTransition("approve"))))
	mux.Handle("POST /api/v1/master/catalogs/{id}/revise", auth.Require("catalog.write")(http.HandlerFunc(s.catalogTransition("revise"))))
}
func (s *Service) listCatalog(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	limit, offset, err := pagination(r)
	if err != nil {
		fail(w, err)
		return
	}
	items := []CatalogEntry{}
	q := s.db.WithContext(r.Context()).Where("facility_id=?", p.FacilityID)
	if kind := r.URL.Query().Get("kind"); kind != "" {
		q = q.Where("kind=?", kind)
	}
	if search := strings.TrimSpace(r.URL.Query().Get("q")); search != "" {
		if len(search) > 100 {
			fail(w, invalid)
			return
		}
		q = q.Where("(name ILIKE ? OR code ILIKE ?)", "%"+search+"%", "%"+search+"%")
	}
	if err := q.Order("kind,code,revision DESC").Limit(limit).Offset(offset).Find(&items).Error; err != nil {
		fail(w, err)
		return
	}
	for i := range items {
		items[i].dates()
	}
	respond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
func (s *Service) createCatalog(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in CatalogInput
	if !decode(w, r, &in) {
		return
	}
	if !in.valid() {
		fail(w, invalid)
		return
	}
	id, err := audit.NewID()
	if err != nil {
		fail(w, err)
		return
	}
	now := time.Now().UTC()
	e := CatalogEntry{ID: id, LineageID: id, FacilityID: p.FacilityID, Kind: in.Kind, Code: in.Code, Name: in.Name, CodeSystem: in.CodeSystem, CodeVersion: in.CodeVersion, EffectiveFrom: in.EffectiveFrom, EffectiveTo: in.EffectiveTo, Mapping: in.Mapping, Revision: 1, Version: 1, Status: "draft", CreatedBy: p.ID, UpdatedBy: &p.ID, CreatedAt: now, UpdatedAt: now}
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&e).Error; err != nil {
			return err
		}
		return event(r.Context(), tx, p, "master.catalog.created", "catalog", id, httpserver.RequestID(r.Context()))
	})
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, 201, map[string]any{"item": e})
}
func (s *Service) updateCatalog(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	if !uuid.MatchString(id) {
		fail(w, gorm.ErrRecordNotFound)
		return
	}
	var in CatalogInput
	if !decode(w, r, &in) {
		return
	}
	if !in.valid() || in.Version < 1 {
		fail(w, invalid)
		return
	}
	var e CatalogEntry
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&e).Error; err != nil {
			return err
		}
		if e.Status != "draft" || e.Version != in.Version || e.Code != in.Code || e.Kind != in.Kind {
			return conflict
		}
		e.Name = in.Name
		e.CodeSystem = in.CodeSystem
		e.CodeVersion = in.CodeVersion
		e.EffectiveFrom = in.EffectiveFrom
		e.EffectiveTo = in.EffectiveTo
		e.Mapping = in.Mapping
		e.UpdatedBy = &p.ID
		e.Version++
		e.UpdatedAt = time.Now().UTC()
		if err := tx.Save(&e).Error; err != nil {
			return err
		}
		return event(r.Context(), tx, p, "master.catalog.updated", "catalog", id, httpserver.RequestID(r.Context()))
	})
	if err != nil {
		fail(w, err)
		return
	}
	e.dates()
	respond(w, 200, map[string]any{"item": e})
}
func (s *Service) catalogTransition(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		id := r.PathValue("id")
		if !uuid.MatchString(id) {
			fail(w, gorm.ErrRecordNotFound)
			return
		}
		var in struct {
			Version int `json:"version"`
		}
		if !decode(w, r, &in) {
			return
		}
		if in.Version < 1 {
			fail(w, invalid)
			return
		}
		var e CatalogEntry
		status := 200
		err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "catalog:"+p.FacilityID).Error; err != nil {
				return err
			}
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&e).Error; err != nil {
				return err
			}
			if e.Version != in.Version {
				return conflict
			}
			switch action {
			case "submit":
				if e.Status != "draft" {
					return conflict
				}
				e.Status = "review"
			case "approve":
				if e.Status != "review" {
					return conflict
				}
				if e.CreatedBy == p.ID || (e.UpdatedBy != nil && *e.UpdatedBy == p.ID) {
					return selfReview
				}
				e.dates()
				today := time.Now().In(time.FixedZone("Asia/Jakarta", 7*60*60)).Format("2006-01-02")
				if e.EffectiveFrom > today || (e.EffectiveTo != nil && *e.EffectiveTo < today) {
					return invalid
				}
				if err := tx.Model(&CatalogEntry{}).Where("lineage_id=? AND status='active'", e.LineageID).Updates(map[string]any{"status": "retired", "version": gorm.Expr("version+1"), "updated_at": time.Now().UTC()}).Error; err != nil {
					return err
				}
				e.Status = "active"
				e.ReviewedBy = &p.ID
			case "revise":
				if e.Status != "active" {
					return conflict
				}
				var max int
				if err := tx.Model(&CatalogEntry{}).Select("COALESCE(MAX(revision),0)").Where("lineage_id=?", e.LineageID).Scan(&max).Error; err != nil {
					return err
				}
				var pending int64
				if err := tx.Model(&CatalogEntry{}).Where("lineage_id=? AND status IN ('draft','review')", e.LineageID).Count(&pending).Error; err != nil {
					return err
				}
				if pending > 0 {
					return conflict
				}
				newID, err := audit.NewID()
				if err != nil {
					return err
				}
				e.dates()
				e.ID = newID
				e.Revision = max + 1
				e.Version = 1
				e.Status = "draft"
				e.CreatedBy = p.ID
				e.UpdatedBy = &p.ID
				e.ReviewedBy = nil
				e.CreatedAt = time.Now().UTC()
				e.UpdatedAt = e.CreatedAt
				if err := tx.Create(&e).Error; err != nil {
					return err
				}
				status = 201
				return event(r.Context(), tx, p, "master.catalog.revised", "catalog", e.ID, httpserver.RequestID(r.Context()))
			default:
				return invalid
			}
			e.Version++
			e.UpdatedAt = time.Now().UTC()
			if err := tx.Save(&e).Error; err != nil {
				return err
			}
			return event(r.Context(), tx, p, "master.catalog."+action, "catalog", e.ID, httpserver.RequestID(r.Context()))
		})
		if err != nil {
			fail(w, err)
			return
		}
		e.dates()
		respond(w, status, map[string]any{"item": e})
	}
}
