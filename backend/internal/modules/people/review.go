package people

import (
	"net/http"
	"strings"

	"gorm.io/gorm"
)

func (s *Service) transition(kind, action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := principal(w, r)
		if !ok {
			return
		}
		id := r.PathValue("id")
		if !uuid.MatchString(id) {
			failure(w, invalid("ID tidak valid."))
			return
		}
		var in struct {
			Version int64  `json:"version"`
			Reason  string `json:"reason"`
		}
		if !decode(w, r, &in) {
			return
		}
		if len(in.Reason) > 500 {
			failure(w, invalid("Catatan terlalu panjang."))
			return
		}
		in.Reason = strings.TrimSpace(in.Reason)
		if action == "revoke" && !text(in.Reason, 10, 500) {
			failure(w, invalid("Alasan pencabutan minimal 10 karakter."))
			return
		}
		var item any
		err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			var review *Review
			var credential Credential
			var privilege Privilege
			if kind == "credentials" {
				if e := s.loadForUpdate(tx, kind, p.FacilityID, id, &credential, &credential.Review); e != nil {
					return e
				}
				review = &credential.Review
				item = &credential
			} else {
				if e := s.loadForUpdate(tx, kind, p.FacilityID, id, &privilege, &privilege.Review); e != nil {
					return e
				}
				review = &privilege.Review
				item = &privilege
			}
			if e := checkVersion(review.Version, in.Version); e != nil {
				return e
			}
			now := s.now()
			updates := map[string]any{"version": review.Version + 1, "updated_at": now}
			switch action {
			case "submit":
				if review.Status != "draft" {
					return conflict("Hanya draft yang dapat diajukan.")
				}
				review.Status = "submitted"
				review.SubmittedBy = &p.ID
				updates["status"] = review.Status
				updates["submitted_by"] = p.ID
			case "approve":
				if review.Status != "submitted" {
					return conflict("Data harus diajukan sebelum disetujui.")
				}
				if review.CreatedBy == p.ID || review.PreparedBy == p.ID || (review.SubmittedBy != nil && *review.SubmittedBy == p.ID) {
					return &problem{403, "SEPARATE_REVIEWER_REQUIRED", "Persetujuan harus oleh petugas yang berbeda dari pembuat, pengubah dan pengaju."}
				}
				staff, e := s.lockStaff(r.Context(), tx, p.FacilityID, review.StaffID)
				if e != nil {
					return e
				}
				if !staff.Active {
					return conflict("Staf tidak aktif.")
				}
				if kind == "privileges" {
					if e = s.validateGrant(r.Context(), tx, privilege, now); e != nil {
						return e
					}
				}
				review.Status = "approved"
				review.ReviewedBy = &p.ID
				review.ReviewedAt = &now
				review.ReviewNote = in.Reason
				updates["status"] = review.Status
				updates["reviewed_by"] = p.ID
				updates["reviewed_at"] = now
				updates["review_note"] = in.Reason
			case "revoke":
				if review.Status == "revoked" {
					return conflict("Data sudah dicabut.")
				}
				review.Status = "revoked"
				review.RevokedBy = &p.ID
				review.RevokedAt = &now
				review.ReviewNote = in.Reason
				updates["status"] = review.Status
				updates["revoked_by"] = p.ID
				updates["revoked_at"] = now
				updates["review_note"] = in.Reason
			}
			review.Version++
			review.UpdatedAt = now
			if e := tx.Table(table(kind)).Where("id = ? AND facility_id = ?", id, p.FacilityID).Updates(updates).Error; e != nil {
				return e
			}
			return s.event(r, tx, p, "people."+kind+"."+action, kind, id)
		})
		if err != nil {
			failure(w, err)
			return
		}
		response(w, 200, map[string]any{"item": item})
	}
}
func (s *Service) handleCheck(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	if facility := r.URL.Query().Get("facility_id"); facility != "" && facility != p.FacilityID {
		failure(w, &problem{403, "OUTSIDE_FACILITY", "Fasilitas di luar scope akun."})
		return
	}
	if user := r.URL.Query().Get("user_id"); user != "" && user != p.ID {
		failure(w, &problem{403, "SELF_CHECK_ONLY", "Pemeriksaan privilege hanya untuk akun sendiri."})
		return
	}
	result, err := s.Check(r.Context(), p.ID, p.FacilityID, r.URL.Query().Get("unit_id"), strings.TrimSpace(r.URL.Query().Get("action_code")))
	if err != nil {
		failure(w, err)
		return
	}
	response(w, 200, result)
}
