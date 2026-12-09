package people

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) patch(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		id := r.PathValue("id")
		if !uuid.MatchString(id) {
			failure(w, invalid("ID data harus UUID."))
			return
		}
		var item any
		var err error
		now := s.now()
		switch kind {
		case "staff":
			var in struct {
				Version    int64           `json:"version"`
				Name       *string         `json:"name"`
				Profession *string         `json:"profession"`
				UserID     json.RawMessage `json:"user_id"`
				Active     *bool           `json:"active"`
			}
			if !decode(w, r, &in) {
				return
			}
			err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
				v, e := s.lockStaff(r.Context(), tx, p.FacilityID, id)
				if e != nil {
					return e
				}
				if e = checkVersion(v.Version, in.Version); e != nil {
					return e
				}
				if in.Name != nil {
					if !text(*in.Name, 2, 160) {
						return invalid("Nama staf tidak valid.")
					}
					v.Name = strings.TrimSpace(*in.Name)
				}
				if in.Profession != nil {
					if !professionValid(*in.Profession) {
						return invalid("Profesi tidak valid.")
					}
					v.Profession = *in.Profession
				}
				if len(in.UserID) > 0 {
					var uid *string
					if e = json.Unmarshal(in.UserID, &uid); e != nil {
						return invalid("Akun staf tidak valid.")
					}
					if e = s.linkedUser(r.Context(), tx, p.FacilityID, uid); e != nil {
						return e
					}
					v.UserID = uid
				}
				if in.Active != nil {
					v.Active = *in.Active
				}
				v.Version++
				v.UpdatedBy = p.ID
				v.UpdatedAt = now
				if e = tx.Model(&Staff{}).Where("id = ? AND facility_id = ?", id, p.FacilityID).Select("name", "profession", "user_id", "active", "version", "updated_by", "updated_at").Updates(&v).Error; e != nil {
					return e
				}
				item = v
				return s.event(r, tx, p, "people.staff.updated", "staff", id)
			})
		case "assignments":
			var in struct {
				Version        int64           `json:"version"`
				EffectiveFrom  *time.Time      `json:"effective_from"`
				EffectiveUntil json.RawMessage `json:"effective_until"`
				Active         *bool           `json:"active"`
			}
			if !decode(w, r, &in) {
				return
			}
			err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
				var v Assignment
				if e := tx.Where("id = ? AND facility_id = ?", id, p.FacilityID).Take(&v).Error; e != nil {
					return e
				}
				if _, e := s.lockStaff(r.Context(), tx, p.FacilityID, v.StaffID); e != nil {
					return e
				}
				if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND facility_id = ?", id, p.FacilityID).Take(&v).Error; e != nil {
					return e
				}
				if e := checkVersion(v.Version, in.Version); e != nil {
					return e
				}
				if in.EffectiveFrom != nil {
					v.EffectiveFrom = *in.EffectiveFrom
				}
				if len(in.EffectiveUntil) > 0 {
					if json.Unmarshal(in.EffectiveUntil, &v.EffectiveUntil) != nil {
						return invalid("Akhir penugasan tidak valid.")
					}
				}
				if !period(v.EffectiveFrom, v.EffectiveUntil) {
					return invalid("Masa penugasan tidak valid.")
				}
				if in.Active != nil {
					v.Active = *in.Active
				}
				if v.Active {
					if e := s.requireUnit(r.Context(), tx, p.FacilityID, v.UnitID); e != nil {
						return e
					}
				}
				v.Version++
				v.UpdatedBy = p.ID
				v.UpdatedAt = now
				if e := tx.Model(&Assignment{}).Where("id = ? AND facility_id = ?", id, p.FacilityID).Select("effective_from", "effective_until", "active", "version", "updated_by", "updated_at").Updates(&v).Error; e != nil {
					return e
				}
				item = v
				return s.event(r, tx, p, "people.assignment.updated", "assignment", id)
			})
		case "credentials":
			var in struct {
				Version      int64      `json:"version"`
				DocumentType *string    `json:"document_type"`
				Number       *string    `json:"number"`
				Issuer       *string    `json:"issuer"`
				ValidFrom    *time.Time `json:"valid_from"`
				ValidUntil   *time.Time `json:"valid_until"`
			}
			if !decode(w, r, &in) {
				return
			}
			err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
				var v Credential
				if e := s.loadForUpdate(tx, kind, p.FacilityID, id, &v, &v.Review); e != nil {
					return e
				}
				if e := checkVersion(v.Version, in.Version); e != nil {
					return e
				}
				if v.Status != "draft" {
					return conflict("Credential yang sudah diajukan tidak dapat ditimpa. Buat versi baru atau cabut.")
				}
				if in.DocumentType != nil {
					v.DocumentType = strings.TrimSpace(*in.DocumentType)
				}
				if in.Number != nil {
					v.Number = strings.TrimSpace(*in.Number)
				}
				if in.Issuer != nil {
					v.Issuer = strings.TrimSpace(*in.Issuer)
				}
				if in.ValidFrom != nil {
					v.ValidFrom = *in.ValidFrom
				}
				if in.ValidUntil != nil {
					v.ValidUntil = *in.ValidUntil
				}
				if !text(v.DocumentType, 2, 80) || !text(v.Number, 2, 120) || !text(v.Issuer, 2, 160) || !period(v.ValidFrom, &v.ValidUntil) {
					return invalid("Credential dan masa berlaku tidak valid.")
				}
				v.Version++
				v.PreparedBy = p.ID
				v.UpdatedAt = now
				if e := tx.Model(&Credential{}).Where("id = ? AND facility_id = ?", id, p.FacilityID).Select("document_type", "number", "issuer", "valid_from", "valid_until", "version", "prepared_by", "updated_at").Updates(&v).Error; e != nil {
					return e
				}
				item = v
				return s.event(r, tx, p, "people.credential.updated", "credential", id)
			})
		case "privileges":
			var in struct {
				Version        int64      `json:"version"`
				CredentialID   *string    `json:"credential_id"`
				UnitID         *string    `json:"unit_id"`
				ActionCode     *string    `json:"action_code"`
				EffectiveFrom  *time.Time `json:"effective_from"`
				EffectiveUntil *time.Time `json:"effective_until"`
			}
			if !decode(w, r, &in) {
				return
			}
			err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
				var v Privilege
				if e := s.loadForUpdate(tx, kind, p.FacilityID, id, &v, &v.Review); e != nil {
					return e
				}
				if e := checkVersion(v.Version, in.Version); e != nil {
					return e
				}
				if v.Status != "draft" {
					return conflict("Privilege yang sudah diajukan tidak dapat ditimpa. Buat versi baru atau cabut.")
				}
				if in.CredentialID != nil {
					v.CredentialID = *in.CredentialID
				}
				if in.UnitID != nil {
					v.UnitID = *in.UnitID
				}
				if in.ActionCode != nil {
					v.ActionCode = strings.TrimSpace(*in.ActionCode)
				}
				if in.EffectiveFrom != nil {
					v.EffectiveFrom = *in.EffectiveFrom
				}
				if in.EffectiveUntil != nil {
					v.EffectiveUntil = *in.EffectiveUntil
				}
				if !period(v.EffectiveFrom, &v.EffectiveUntil) || !uuid.MatchString(v.CredentialID) || !codePattern.MatchString(v.ActionCode) {
					return invalid("Privilege tidak valid.")
				}
				if e := s.requireUnit(r.Context(), tx, p.FacilityID, v.UnitID); e != nil {
					return e
				}
				if e := s.requireAction(r.Context(), tx, p.FacilityID, v.ActionCode); e != nil {
					return e
				}
				var count int64
				if e := tx.Model(&Credential{}).Where("id = ? AND facility_id = ? AND staff_id = ?", v.CredentialID, p.FacilityID, v.StaffID).Count(&count).Error; e != nil {
					return e
				}
				if count != 1 {
					return invalid("Credential tidak sesuai staf.")
				}
				v.Version++
				v.PreparedBy = p.ID
				v.UpdatedAt = now
				if e := tx.Model(&Privilege{}).Where("id = ? AND facility_id = ?", id, p.FacilityID).Select("credential_id", "unit_id", "action_code", "effective_from", "effective_until", "version", "prepared_by", "updated_at").Updates(&v).Error; e != nil {
					return e
				}
				item = v
				return s.event(r, tx, p, "people.privilege.updated", "privilege", id)
			})
		}
		if err != nil {
			failure(w, err)
			return
		}
		response(w, 200, map[string]any{"item": item})
	}
}

func (s *Service) loadForUpdate(tx *gorm.DB, kind, facility, id string, value any, review *Review) error {
	if e := tx.Table(table(kind)).Where("id = ? AND facility_id = ?", id, facility).Take(value).Error; e != nil {
		return e
	}
	if _, e := s.lockStaff(tx.Statement.Context, tx, facility, review.StaffID); e != nil {
		return e
	}
	return tx.Table(table(kind)).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND facility_id = ?", id, facility).Take(value).Error
}
