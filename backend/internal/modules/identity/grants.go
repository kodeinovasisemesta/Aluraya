package identity

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Grant struct {
	ID           string     `json:"id"`
	UserID       string     `json:"user_id"`
	FacilityID   string     `json:"facility_id"`
	UnitID       string     `json:"unit_id"`
	PatientID    string     `json:"patient_id"`
	Reason       string     `json:"reason"`
	ExpiresAt    time.Time  `json:"expires_at"`
	CreatedAt    time.Time  `json:"created_at"`
	RevokedAt    *time.Time `json:"revoked_at,omitempty"`
	ReviewStatus string     `json:"review_status"`
	ReviewerID   *string    `json:"reviewer_id,omitempty"`
	ReviewedAt   *time.Time `json:"reviewed_at,omitempty"`
	ReviewNote   string     `json:"review_note"`
}

func (Grant) TableName() string { return "iam.break_glass_grants" }

func (s *Service) handleCreateGrant(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	var body struct {
		PatientID string `json:"patient_id"`
		UnitID    string `json:"unit_id"`
		Reason    string `json:"reason"`
		Duration  int    `json:"duration_minutes"`
	}
	if !decode(w, r, &body) {
		return
	}
	body.Reason = strings.TrimSpace(body.Reason)
	if body.Duration == 0 {
		body.Duration = 15
	}
	if !validID(body.PatientID) || !validID(body.UnitID) || len(body.Reason) < 10 || len(body.Reason) > 500 || body.Duration < 1 || body.Duration > 60 {
		failure(w, r, 422, "INVALID_GRANT", "Pasien/unit harus UUID, alasan 10–500 karakter, dan durasi 1–60 menit.")
		return
	}
	id, err := audit.NewID()
	if err != nil {
		failure(w, r, 503, "GRANT_FAILED", "Akses darurat belum dapat dicatat.")
		return
	}
	g := Grant{ID: id, UserID: p.ID, FacilityID: p.FacilityID, UnitID: body.UnitID, PatientID: body.PatientID, Reason: body.Reason, ExpiresAt: s.now().Add(time.Duration(body.Duration) * time.Minute), CreatedAt: s.now(), ReviewStatus: "pending"}
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&g).Error; err != nil {
			return err
		}
		return s.event(r.Context(), tx, p, "break_glass.request", "break_glass", id, "success", httpserver.RequestID(r.Context()))
	})
	if err != nil {
		failure(w, r, 503, "GRANT_FAILED", "Akses darurat belum dapat dicatat.")
		return
	}
	respond(w, 201, map[string]any{"grant": g, "scope_notice": "Hanya scope baca pasien; tidak menambah privilege klinis. ID pasien harus diselesaikan melalui MPI sebelum layanan klinis diaktifkan."})
}
func (s *Service) handleGrants(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	query := s.db.WithContext(r.Context()).Where("facility_id = ?", p.FacilityID)
	if !hasPermission(p, "break_glass.review") {
		query = query.Where("user_id = ?", p.ID)
	}
	var grants []Grant
	if err := query.Order("created_at DESC,id").Limit(100).Find(&grants).Error; err != nil {
		failure(w, r, 503, "GRANTS_UNAVAILABLE", "Daftar akses darurat belum tersedia.")
		return
	}
	if grants == nil {
		grants = []Grant{}
	}
	respond(w, 200, map[string]any{"grants": grants})
}

var errGrantReview = errors.New("grant review conflict")

func (s *Service) handleReviewGrant(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	var body struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}
	if !decode(w, r, &body) {
		return
	}
	body.Note = strings.TrimSpace(body.Note)
	if !validID(id) || (body.Decision != "accepted" && body.Decision != "rejected") || len(body.Note) < 5 || len(body.Note) > 500 {
		failure(w, r, 422, "INVALID_REVIEW", "ID, keputusan, dan catatan review 5–500 karakter wajib valid.")
		return
	}
	var grant Grant
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&grant, "id = ? AND facility_id = ?", id, p.FacilityID).Error; err != nil {
			return err
		}
		if grant.UserID == p.ID || grant.ReviewStatus != "pending" {
			return errGrantReview
		}
		now := s.now()
		changes := map[string]any{"review_status": body.Decision, "reviewer_id": p.ID, "reviewed_at": now, "review_note": body.Note}
		if body.Decision == "rejected" {
			changes["revoked_at"] = now
		}
		if err := tx.Model(&grant).Updates(changes).Error; err != nil {
			return err
		}
		if err := tx.First(&grant, "id = ?", id).Error; err != nil {
			return err
		}
		return s.event(r.Context(), tx, p, "break_glass.review", "break_glass", id, "success", httpserver.RequestID(r.Context()))
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		failure(w, r, 404, "GRANT_NOT_FOUND", "Akses darurat tidak ditemukan.")
		return
	}
	if errors.Is(err, errGrantReview) {
		failure(w, r, 409, "REVIEW_CONFLICT", "Akses sudah direview atau tidak boleh direview sendiri.")
		return
	}
	if err != nil {
		failure(w, r, 503, "REVIEW_FAILED", "Review belum dapat disimpan.")
		return
	}
	respond(w, 200, map[string]any{"grant": grant})
}
