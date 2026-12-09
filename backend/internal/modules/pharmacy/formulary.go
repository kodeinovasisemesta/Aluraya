package pharmacy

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

type FormularyEntry struct {
	ID               string          `json:"id"`
	LineageID        string          `json:"lineage_id"`
	FacilityID       string          `json:"facility_id"`
	Code             string          `json:"code"`
	Name             string          `json:"name"`
	DosageForm       string          `json:"dosage_form"`
	Strength         string          `json:"strength"`
	BaseUnit         string          `json:"base_unit"`
	DispenseUnit     string          `json:"dispense_unit"`
	ConversionFactor string          `json:"conversion_factor" gorm:"type:numeric(20,6)"`
	ControlClass     string          `json:"control_class"`
	CodeSystem       string          `json:"code_system"`
	CodeVersion      string          `json:"code_version"`
	EffectiveFrom    string          `json:"effective_from" gorm:"type:date"`
	EffectiveTo      *string         `json:"effective_to" gorm:"type:date"`
	Mapping          json.RawMessage `json:"mapping" gorm:"type:jsonb"`
	Revision         int             `json:"revision"`
	Version          int             `json:"version"`
	Status           string          `json:"status"`
	CreatedBy        string          `json:"created_by"`
	ReviewedBy       *string         `json:"reviewed_by"`
	UpdatedBy        *string         `json:"updated_by"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

func (FormularyEntry) TableName() string { return "pharmacy.formulary" }

type FormularyInput struct {
	Version          int             `json:"version"`
	Code             string          `json:"code"`
	Name             string          `json:"name"`
	CodeSystem       string          `json:"code_system"`
	CodeVersion      string          `json:"code_version"`
	DosageForm       string          `json:"dosage_form"`
	Strength         string          `json:"strength"`
	BaseUnit         string          `json:"base_unit"`
	DispenseUnit     string          `json:"dispense_unit"`
	ConversionFactor string          `json:"conversion_factor"`
	ControlClass     string          `json:"control_class"`
	EffectiveFrom    string          `json:"effective_from"`
	EffectiveTo      *string         `json:"effective_to"`
	Mapping          json.RawMessage `json:"mapping"`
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
func (in *FormularyInput) valid() bool {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if len(in.Mapping) == 0 {
		in.Mapping = json.RawMessage(`{}`)
	}
	if in.ControlClass == "" {
		in.ControlClass = "regular"
	}
	return (in.ControlClass == "regular" || in.ControlClass == "narcotic" || in.ControlClass == "psychotropic" || in.ControlClass == "high_alert") && code.MatchString(in.Code) && textOK(in.Name, 2, 200) && textOK(in.CodeSystem, 2, 120) && textOK(in.CodeVersion, 1, 64) && dateOK(in.EffectiveFrom, in.EffectiveTo) && object(in.Mapping) && textOK(in.DosageForm, 1, 80) && textOK(in.Strength, 1, 80) && textOK(in.BaseUnit, 1, 40) && textOK(in.DispenseUnit, 1, 40) && positiveDecimal(in.ConversionFactor)
}
func (e *FormularyEntry) dates() {
	if len(e.EffectiveFrom) > 10 {
		e.EffectiveFrom = e.EffectiveFrom[:10]
	}
	if e.EffectiveTo != nil && len(*e.EffectiveTo) > 10 {
		v := (*e.EffectiveTo)[:10]
		e.EffectiveTo = &v
	}
}
func (s *Service) formularyRoutes(mux *http.ServeMux, auth identityapi.Access) {
	mux.Handle("GET /api/v1/pharmacy/formulary", auth.Require("pharmacy.read")(http.HandlerFunc(s.listFormulary)))
	mux.Handle("POST /api/v1/pharmacy/formulary", auth.Require("pharmacy.write")(http.HandlerFunc(s.createFormulary)))
	mux.Handle("PATCH /api/v1/pharmacy/formulary/{id}", auth.Require("pharmacy.write")(http.HandlerFunc(s.updateFormulary)))
	mux.Handle("POST /api/v1/pharmacy/formulary/{id}/submit", auth.Require("pharmacy.write")(http.HandlerFunc(s.formularyTransition("submit"))))
	mux.Handle("POST /api/v1/pharmacy/formulary/{id}/approve", auth.Require("pharmacy.review")(http.HandlerFunc(s.formularyTransition("approve"))))
	mux.Handle("POST /api/v1/pharmacy/formulary/{id}/revise", auth.Require("pharmacy.write")(http.HandlerFunc(s.formularyTransition("revise"))))
}
func (s *Service) listFormulary(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	limit, offset, err := pagination(r)
	if err != nil {
		fail(w, err)
		return
	}
	items := []FormularyEntry{}
	q := s.db.WithContext(r.Context()).Where("facility_id=?", p.FacilityID)
	if search := strings.TrimSpace(r.URL.Query().Get("q")); search != "" {
		if len(search) > 100 {
			fail(w, invalid)
			return
		}
		q = q.Where("(name ILIKE ? OR code ILIKE ?)", "%"+search+"%", "%"+search+"%")
	}
	if err := q.Order("code,revision DESC").Limit(limit).Offset(offset).Find(&items).Error; err != nil {
		fail(w, err)
		return
	}
	for i := range items {
		items[i].dates()
	}
	respond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
func (s *Service) createFormulary(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in FormularyInput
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
	e := FormularyEntry{ID: id, LineageID: id, FacilityID: p.FacilityID, Code: in.Code, Name: in.Name, DosageForm: in.DosageForm, Strength: in.Strength, BaseUnit: in.BaseUnit, DispenseUnit: in.DispenseUnit, ConversionFactor: in.ConversionFactor, ControlClass: in.ControlClass, CodeSystem: in.CodeSystem, CodeVersion: in.CodeVersion, EffectiveFrom: in.EffectiveFrom, EffectiveTo: in.EffectiveTo, Mapping: in.Mapping, Revision: 1, Version: 1, Status: "draft", CreatedBy: p.ID, UpdatedBy: &p.ID, CreatedAt: now, UpdatedAt: now}
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&e).Error; err != nil {
			return err
		}
		return event(r.Context(), tx, p, "pharmacy.formulary.created", "formulary", id, httpserver.RequestID(r.Context()))
	})
	if err != nil {
		fail(w, err)
		return
	}
	respond(w, 201, map[string]any{"item": e})
}
func (s *Service) updateFormulary(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	if !uuid.MatchString(id) {
		fail(w, gorm.ErrRecordNotFound)
		return
	}
	var in FormularyInput
	if !decode(w, r, &in) {
		return
	}
	if !in.valid() || in.Version < 1 {
		fail(w, invalid)
		return
	}
	var e FormularyEntry
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&e).Error; err != nil {
			return err
		}
		if e.Status != "draft" || e.Version != in.Version || e.Code != in.Code {
			return conflict
		}
		e.Name = in.Name
		e.DosageForm = in.DosageForm
		e.Strength = in.Strength
		e.BaseUnit = in.BaseUnit
		e.DispenseUnit = in.DispenseUnit
		e.ConversionFactor = in.ConversionFactor
		e.ControlClass = in.ControlClass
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
		return event(r.Context(), tx, p, "pharmacy.formulary.updated", "formulary", id, httpserver.RequestID(r.Context()))
	})
	if err != nil {
		fail(w, err)
		return
	}
	e.dates()
	respond(w, 200, map[string]any{"item": e})
}
func (s *Service) formularyTransition(action string) http.HandlerFunc {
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
		var e FormularyEntry
		status := 200
		err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "formulary:"+p.FacilityID).Error; err != nil {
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
				if err := tx.Model(&FormularyEntry{}).Where("lineage_id=? AND status='active'", e.LineageID).Updates(map[string]any{"status": "retired", "version": gorm.Expr("version+1"), "updated_at": time.Now().UTC()}).Error; err != nil {
					return err
				}
				e.Status = "active"
				e.ReviewedBy = &p.ID
			case "revise":
				if e.Status != "active" {
					return conflict
				}
				var max int
				if err := tx.Model(&FormularyEntry{}).Select("COALESCE(MAX(revision),0)").Where("lineage_id=?", e.LineageID).Scan(&max).Error; err != nil {
					return err
				}
				var pending int64
				if err := tx.Model(&FormularyEntry{}).Where("lineage_id=? AND status IN ('draft','review')", e.LineageID).Count(&pending).Error; err != nil {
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
				return event(r.Context(), tx, p, "pharmacy.formulary.revised", "formulary", e.ID, httpserver.RequestID(r.Context()))
			default:
				return invalid
			}
			e.Version++
			e.UpdatedAt = time.Now().UTC()
			if err := tx.Save(&e).Error; err != nil {
				return err
			}
			return event(r.Context(), tx, p, "pharmacy.formulary."+action, "formulary", e.ID, httpserver.RequestID(r.Context()))
		})
		if err != nil {
			fail(w, err)
			return
		}
		e.dates()
		respond(w, status, map[string]any{"item": e})
	}
}
