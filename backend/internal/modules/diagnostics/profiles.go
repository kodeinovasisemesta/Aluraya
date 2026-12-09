package diagnostics

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"context"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
)

type ProfileInput struct {
	IdempotencyKey       string `json:"idempotency_key"`
	Code                 string `json:"code"`
	Name                 string `json:"name"`
	Kind                 string `json:"kind"`
	ExaminationCode      string `json:"examination_code"`
	UnitID               string `json:"unit_id"`
	ValidationActionCode string `json:"validation_action_code"`
	SpecimenType         string `json:"specimen_type"`
	Method               string `json:"method"`
	ResultUnit           string `json:"result_unit"`
	ReferenceRange       string `json:"reference_range"`
}
type VersionInput struct {
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
}

func (s *Service) createProfile(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in ProfileInput, req string) (any, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	if !codeRE.MatchString(in.Code) || !text(in.Name, 2, 200) || (in.Kind != "lab" && in.Kind != "radiology") || !codeRE.MatchString(in.ExaminationCode) || !uuidRE.MatchString(in.UnitID) || !codeRE.MatchString(in.ValidationActionCode) || !text(in.Method, 1, 200) || len(in.SpecimenType) > 100 || len(in.ResultUnit) > 100 || len(in.ReferenceRange) > 1000 {
		return nil, invalid("Kode/nama, jenis, pemeriksaan, unit, action validator dan metode wajib valid.")
	}
	if in.Kind == "lab" && (!text(in.SpecimenType, 1, 100) || !text(in.ResultUnit, 1, 100) || !text(in.ReferenceRange, 1, 1000)) {
		return nil, invalid("Profil lab memerlukan spesimen, satuan dan rujukan eksplisit; jangan menebak rentang normal.")
	}
	if in.Kind == "radiology" && in.SpecimenType != "" {
		return nil, invalid("Radiologi tidak memakai spesimen lab.")
	}
	if s.ports.ResolveCatalog == nil {
		return nil, invalid("Resolver katalog belum tersedia.")
	}
	exam, e := s.ports.ResolveCatalog(ctx, tx, p.FacilityID, "examination", in.ExaminationCode, s.now())
	if e != nil {
		return nil, invalid("Pemeriksaan aktif tidak tersedia.")
	}
	unit, e := s.ports.ResolveCatalog(ctx, tx, p.FacilityID, "unit", in.UnitID, s.now())
	if e != nil {
		return nil, invalid("Unit pelayanan aktif tidak tersedia.")
	}
	action, e := s.ports.ResolveCatalog(ctx, tx, p.FacilityID, "procedure", in.ValidationActionCode, s.now())
	if e != nil {
		return nil, invalid("Action validasi aktif tidak tersedia.")
	}
	v := Profile{ID: newID(), FacilityID: p.FacilityID, Code: in.Code, Name: in.Name, Kind: in.Kind, ExaminationCode: in.ExaminationCode, UnitID: strings.ToLower(in.UnitID), ValidationActionCode: in.ValidationActionCode, SpecimenType: in.SpecimenType, Method: in.Method, ResultUnit: in.ResultUnit, ReferenceRange: in.ReferenceRange, Status: "draft", Version: 1, SourceSnapshot: exam, UnitSnapshot: unit, ActionSnapshot: action, CreatedBy: p.ID, CreatedAt: s.now(), UpdatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, nil, "profile", v.ID, v.Version, "profile_created", v, "", "", req)
	return map[string]any{"item": v}, e
}
func (s *Service) transitionProfile(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id, action string, in VersionInput, req string) (any, error) {
	var v Profile
	if !uuidRE.MatchString(id) {
		return nil, invalid("ID profil tidak valid.")
	}
	if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
		return nil, e
	}
	if e := checkVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	if action == "submit" {
		if v.Status != "draft" || v.CreatedBy != p.ID {
			return nil, conflict("Hanya pembuat dapat mengajukan draft profil.")
		}
		v.Status = "submitted"
	} else {
		if v.Status != "submitted" {
			return nil, conflict("Profil belum diajukan atau sudah aktif.")
		}
		if v.CreatedBy == p.ID {
			return nil, forbidden("Approval profil memerlukan reviewer berbeda.")
		}
		for _, ref := range []struct{ kind, code string }{{"examination", v.ExaminationCode}, {"unit", v.UnitID}, {"procedure", v.ValidationActionCode}} {
			if _, e := s.ports.ResolveCatalog(ctx, tx, p.FacilityID, ref.kind, ref.code, s.now()); e != nil {
				return nil, conflict("Referensi profil tidak lagi aktif.")
			}
		}
		v.Status = "active"
		v.ReviewedBy = &p.ID
	}
	v.Version++
	v.UpdatedAt = s.now()
	if e := tx.Save(&v).Error; e != nil {
		return nil, e
	}
	e := s.history(ctx, tx, p, nil, "profile", v.ID, v.Version, "profile_"+action, v, "", "", req)
	return map[string]any{"item": v}, e
}
