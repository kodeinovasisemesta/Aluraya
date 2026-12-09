package finance

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type GLOwner struct {
	ID           string     `json:"id"`
	FacilityID   string     `json:"facility_id"`
	Mode         string     `json:"mode"`
	Reason       string     `json:"reason"`
	EvidenceRef  string     `json:"evidence_ref"`
	Status       string     `json:"status"`
	Version      int64      `json:"version"`
	CreatedBy    string     `json:"created_by"`
	LastEditedBy string     `json:"last_edited_by"`
	SubmittedBy  *string    `json:"submitted_by"`
	ReviewedBy   *string    `json:"reviewed_by"`
	ReviewedAt   *time.Time `json:"reviewed_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func (GLOwner) TableName() string { return "finance.gl_owner_decisions" }

type GLOwnerHistory struct {
	ID         string          `json:"id"`
	OwnerID    string          `json:"owner_id"`
	FacilityID string          `json:"facility_id"`
	Version    int64           `json:"version"`
	Action     string          `json:"action"`
	ActorID    string          `json:"actor_id"`
	Reason     string          `json:"reason"`
	Snapshot   json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	CreatedAt  time.Time       `json:"created_at"`
}

func (GLOwnerHistory) TableName() string { return "finance.gl_owner_history" }
func validOwner(v GLOwner) bool {
	return (v.Mode == "native" || v.Mode == "erp") && utf8.RuneCountInString(v.Reason) >= 10 && utf8.RuneCountInString(v.Reason) <= 1000 && utf8.RuneCountInString(v.EvidenceRef) >= 1 && utf8.RuneCountInString(v.EvidenceRef) <= 200
}
func ownerAudit(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "finance.gl_owner." + action, ObjectType: "finance_gl_owner", ObjectID: id, RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
}
func (s *Service) recordOwnerMutation(r *http.Request, tx *gorm.DB, p identityapi.Principal, v GLOwner, action, reason string) error {
	id, e := audit.NewID()
	if e != nil {
		return e
	}
	snap, e := json.Marshal(v)
	if e != nil {
		return e
	}
	h := GLOwnerHistory{ID: id, OwnerID: v.ID, FacilityID: v.FacilityID, Version: v.Version, Action: action, ActorID: p.ID, Reason: reason, Snapshot: snap, CreatedAt: s.now()}
	if e = tx.Create(&h).Error; e != nil {
		return e
	}
	return ownerAudit(r, tx, p, action, v.ID)
}
func (s *Service) getGLOwner(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var v GLOwner
	var result *GLOwner
	var bindingCount int64
	var checkedAt time.Time
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		e := tx.Where("facility_id=?", p.FacilityID).Take(&v).Error
		if e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		id := p.FacilityID
		if e == nil {
			result = &v
			id = v.ID
		}
		if err := tx.Table("finance.gl_owner_bindings").Where("facility_id = ?", p.FacilityID).Count(&bindingCount).Error; err != nil {
			return err
		}
		checkedAt = s.now()
		return ownerAudit(r, tx, p, "read", id)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": result, "guard": map[string]any{"locked": bindingCount > 0, "binding_count": bindingCount, "checked_at": checkedAt}})
}
func (s *Service) listGLOwnerHistory(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	limit, offset, e := page(r)
	if e != nil {
		failure(w, e)
		return
	}
	rows := []GLOwnerHistory{}
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := tx.Where("facility_id=?", p.FacilityID).Order("version DESC").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
			return e
		}
		return ownerAudit(r, tx, p, "history.read", p.FacilityID)
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
func (s *Service) createGLOwner(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in struct {
		Mode        string `json:"mode"`
		Reason      string `json:"reason"`
		EvidenceRef string `json:"evidence_ref"`
	}
	if !decode(w, r, &in) {
		return
	}
	id, e := audit.NewID()
	if e != nil {
		failure(w, e)
		return
	}
	now := s.now()
	v := GLOwner{ID: id, FacilityID: p.FacilityID, Mode: strings.TrimSpace(in.Mode), Reason: strings.TrimSpace(in.Reason), EvidenceRef: strings.TrimSpace(in.EvidenceRef), Status: "draft", Version: 1, CreatedBy: p.ID, LastEditedBy: p.ID, CreatedAt: now, UpdatedAt: now}
	if !validOwner(v) {
		failure(w, invalid("Pilih pemilik dan isi alasan 10–1000 serta referensi bukti 1–200 karakter."))
		return
	}
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := tx.Create(&v).Error; e != nil {
			return e
		}
		return s.recordOwnerMutation(r, tx, p, v, "created", "")
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 201, map[string]any{"item": v})
}
func (s *Service) patchGLOwner(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in struct {
		Version     int64   `json:"version"`
		Mode        *string `json:"mode"`
		Reason      *string `json:"reason"`
		EvidenceRef *string `json:"evidence_ref"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Mode == nil && in.Reason == nil && in.EvidenceRef == nil {
		failure(w, invalid("Isi perubahan keputusan."))
		return
	}
	var v GLOwner
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=?", p.FacilityID).Take(&v).Error; e != nil {
			return e
		}
		if v.Status != "draft" || v.Version != in.Version {
			return conflict("Keputusan bukan draft atau versinya berubah.")
		}
		if in.Mode != nil {
			v.Mode = strings.TrimSpace(*in.Mode)
		}
		if in.Reason != nil {
			v.Reason = strings.TrimSpace(*in.Reason)
		}
		if in.EvidenceRef != nil {
			v.EvidenceRef = strings.TrimSpace(*in.EvidenceRef)
		}
		if !validOwner(v) {
			return invalid("Pilih pemilik dan isi alasan 10–1000 serta referensi bukti 1–200 karakter.")
		}
		v.Version++
		v.LastEditedBy = p.ID
		v.UpdatedAt = s.now()
		if e := tx.Save(&v).Error; e != nil {
			return e
		}
		return s.recordOwnerMutation(r, tx, p, v, "updated", "")
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": v})
}
func (s *Service) glOwnerAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		var in struct {
			Version int64  `json:"version"`
			Reason  string `json:"reason"`
		}
		if !decode(w, r, &in) {
			return
		}
		in.Reason = strings.TrimSpace(in.Reason)
		var v GLOwner
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=?", p.FacilityID).Take(&v).Error; e != nil {
				return e
			}
			if v.Version != in.Version {
				return conflict("Versi keputusan berubah.")
			}
			now := s.now()
			independent := v.CreatedBy != p.ID && v.LastEditedBy != p.ID && (v.SubmittedBy == nil || *v.SubmittedBy != p.ID)
			switch action {
			case "submit":
				if v.Status != "draft" {
					return conflict("Keputusan harus draft.")
				}
				if in.Reason != "" {
					return invalid("Alasan tidak digunakan pada pengajuan.")
				}
				v.Status = "submitted"
				v.SubmittedBy = &p.ID
			case "approve":
				if v.Status != "submitted" {
					return conflict("Keputusan belum diajukan.")
				}
				if in.Reason != "" {
					return invalid("Alasan tidak digunakan pada persetujuan.")
				}
				if !independent {
					return forbidden("Reviewer harus berbeda dari pembuat, editor dan pengaju.")
				}
				v.Status = "approved"
				v.ReviewedBy = &p.ID
				v.ReviewedAt = &now
			case "return":
				if v.Status != "submitted" {
					return conflict("Keputusan belum diajukan.")
				}
				if !independent {
					return forbidden("Reviewer harus berbeda dari pembuat, editor dan pengaju.")
				}
				if utf8.RuneCountInString(in.Reason) < 10 || utf8.RuneCountInString(in.Reason) > 1000 {
					return invalid("Alasan pengembalian harus 10–1000 karakter.")
				}
				v.Status = "draft"
				v.SubmittedBy = nil
			case "reopen":
				if v.Status != "approved" {
					return conflict("Keputusan belum disetujui.")
				}
				if v.ReviewedBy == nil || *v.ReviewedBy == p.ID {
					return forbidden("Pembukaan ulang harus dilakukan petugas berbeda dari reviewer.")
				}
				if utf8.RuneCountInString(in.Reason) < 10 || utf8.RuneCountInString(in.Reason) > 1000 {
					return invalid("Alasan pembukaan ulang harus 10–1000 karakter.")
				}
				// The owner row is locked above. Future trusted binding writers must
				// lock this same row before recording the real posting/outbox effect.
				var bindingCount int64
				if e := tx.Table("finance.gl_owner_bindings").Where("facility_id = ? AND owner_id = ?", p.FacilityID, v.ID).Count(&bindingCount).Error; e != nil {
					return e
				}
				if bindingCount > 0 {
					return conflict("Keputusan memiliki ikatan pencatatan; buka kembali memerlukan rekonsiliasi dan prosedur perpindahan pemilik.")
				}
				v.Status = "draft"
				v.SubmittedBy = nil
				v.ReviewedBy = nil
				v.ReviewedAt = nil
				v.LastEditedBy = p.ID
			default:
				return invalid("Aksi tidak valid.")
			}
			v.Version++
			v.UpdatedAt = now
			if e := tx.Save(&v).Error; e != nil {
				return e
			}
			return s.recordOwnerMutation(r, tx, p, v, action, in.Reason)
		}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if e != nil {
			failure(w, e)
			return
		}
		respond(w, 200, map[string]any{"item": v})
	}
}
