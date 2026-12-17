package finance

import (
	"database/sql"
	"encoding/json"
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

// Period dates are civil calendar dates in Asia/Jakarta, not instants.
type Period struct {
	ID              string     `json:"id"`
	FacilityID      string     `json:"facility_id"`
	Code            string     `json:"code"`
	Name            string     `json:"name"`
	StartDate       time.Time  `json:"-" gorm:"type:date"`
	EndDate         time.Time  `json:"-" gorm:"type:date"`
	Status          string     `json:"status"`
	Version         int64      `json:"version"`
	CreatedBy       string     `json:"created_by"`
	LastEditedBy    string     `json:"last_edited_by"`
	SubmittedBy     *string    `json:"submitted_by"`
	ReviewedBy      *string    `json:"reviewed_by"`
	ReviewedAt      *time.Time `json:"reviewed_at"`
	CancelledBy     *string    `json:"cancelled_by"`
	CancelledAt     *time.Time `json:"cancelled_at"`
	CancelReason    string     `json:"cancel_reason"`
	BookRequestedBy *string    `json:"book_requested_by"`
	BookRequestedAt *time.Time `json:"book_requested_at"`
	BookReason      string     `json:"book_reason"`
	BookHash        string     `json:"book_hash"`
	BookDecidedBy   *string    `json:"book_decided_by"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func (Period) TableName() string { return "finance.periods" }
func (p Period) MarshalJSON() ([]byte, error) {
	type periodAlias Period
	return json.Marshal(struct {
		periodAlias
		StartDate string `json:"start_date"`
		EndDate   string `json:"end_date"`
	}{periodAlias: periodAlias(p), StartDate: p.StartDate.Format("2006-01-02"), EndDate: p.EndDate.Format("2006-01-02")})
}

type PeriodHistory struct {
	ID         string          `json:"id"`
	PeriodID   string          `json:"period_id"`
	FacilityID string          `json:"facility_id"`
	Version    int64           `json:"version"`
	Action     string          `json:"action"`
	ActorID    string          `json:"actor_id"`
	Reason     string          `json:"reason"`
	Snapshot   json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	CreatedAt  time.Time       `json:"created_at"`
}

func (PeriodHistory) TableName() string { return "finance.period_history" }
func parseCivilDate(s string) (time.Time, error) {
	value, err := time.Parse("2006-01-02", s)
	if err != nil || value.Format("2006-01-02") != s || value.Year() < 1900 || value.Year() > 9998 {
		return time.Time{}, invalid("Tanggal harus YYYY-MM-DD antara tahun 1900 dan 9998.")
	}
	return value, nil
}
func validPeriod(p Period) bool {
	return accountCode.MatchString(p.Code) && utf8.RuneCountInString(p.Name) >= 2 && utf8.RuneCountInString(p.Name) <= 200 && !p.StartDate.IsZero() && !p.EndDate.IsZero() && !p.EndDate.Before(p.StartDate)
}
func periodAudit(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: "finance_period", ObjectID: id, RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
}
func (s *Service) recordPeriodMutation(r *http.Request, tx *gorm.DB, p identityapi.Principal, v Period, action, reason string) error {
	id, err := audit.NewID()
	if err != nil {
		return err
	}
	snapshot, err := json.Marshal(v)
	if err != nil {
		return err
	}
	h := PeriodHistory{ID: id, PeriodID: v.ID, FacilityID: v.FacilityID, Version: v.Version, Action: action, ActorID: p.ID, Reason: reason, Snapshot: snapshot, CreatedAt: s.now()}
	if err = tx.Create(&h).Error; err != nil {
		return err
	}
	return periodAudit(r, tx, p, "finance.period."+action, v.ID)
}
func (s *Service) listPeriods(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	limit, offset, e := page(r)
	if e != nil {
		failure(w, e)
		return
	}
	q := s.db.WithContext(r.Context()).Where("facility_id=?", p.FacilityID)
	if value := strings.TrimSpace(r.URL.Query().Get("q")); value != "" {
		if len(value) > 100 {
			failure(w, invalid("Pencarian terlalu panjang."))
			return
		}
		q = q.Where("(code ILIKE ? OR name ILIKE ?)", "%"+value+"%", "%"+value+"%")
	}
	if status := r.URL.Query().Get("status"); status == "reportable" {
		q = q.Where("status IN ('open','closed')")
	} else if status == "book-review" && p.HasPermission("finance.review") {
		q = q.Where("book_requested_by<>?", p.ID)
	} else if status != "" {
		if status != "draft" && status != "submitted" && status != "open" && status != "closed" && status != "cancelled" {
			failure(w, invalid("Status periode tidak valid."))
			return
		}
		q = q.Where("status=?", status)
	}
	rows := []Period{}
	if e = q.Order("start_date DESC,id").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		failure(w, e)
		return
	}
	if e = periodAudit(r, s.db, p, "finance.periods.read", ""); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
func (s *Service) getPeriod(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var v Period
	if e := s.db.WithContext(r.Context()).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&v).Error; e != nil {
		failure(w, e)
		return
	}
	if e := periodAudit(r, s.db, p, "finance.period.read", id); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": v})
}
func (s *Service) listPeriodHistory(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	limit, offset, e := page(r)
	if e != nil {
		failure(w, e)
		return
	}
	var v Period
	if e = s.db.WithContext(r.Context()).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&v).Error; e != nil {
		failure(w, e)
		return
	}
	rows := []PeriodHistory{}
	if e = s.db.WithContext(r.Context()).Where("period_id=? AND facility_id=?", id, p.FacilityID).Order("version DESC").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		failure(w, e)
		return
	}
	if e = periodAudit(r, s.db, p, "finance.period.history.read", id); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
func (s *Service) createPeriod(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in struct {
		Code      string `json:"code"`
		Name      string `json:"name"`
		StartDate string `json:"start_date"`
		EndDate   string `json:"end_date"`
	}
	if !decode(w, r, &in) {
		return
	}
	start, e := parseCivilDate(in.StartDate)
	if e != nil {
		failure(w, e)
		return
	}
	end, e := parseCivilDate(in.EndDate)
	if e != nil {
		failure(w, e)
		return
	}
	id, e := audit.NewID()
	if e != nil {
		failure(w, e)
		return
	}
	now := s.now()
	v := Period{ID: id, FacilityID: p.FacilityID, Code: strings.TrimSpace(in.Code), Name: strings.TrimSpace(in.Name), StartDate: start, EndDate: end, Status: "draft", Version: 1, CreatedBy: p.ID, LastEditedBy: p.ID, CreatedAt: now, UpdatedAt: now}
	if !validPeriod(v) {
		failure(w, invalid("Kode, nama dan rentang tanggal periode harus valid."))
		return
	}
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := tx.Create(&v).Error; e != nil {
			return e
		}
		return s.recordPeriodMutation(r, tx, p, v, "created", "")
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 201, map[string]any{"item": v})
}
func (s *Service) patchPeriod(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in struct {
		Version   int64   `json:"version"`
		Name      *string `json:"name"`
		StartDate *string `json:"start_date"`
		EndDate   *string `json:"end_date"`
	}
	if !decode(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	if in.Name == nil && in.StartDate == nil && in.EndDate == nil {
		failure(w, invalid("Isi perubahan periode."))
		return
	}
	var v Period
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&v).Error; e != nil {
			return e
		}
		if v.Status != "draft" || v.Version != in.Version {
			return conflict("Periode bukan draft atau versinya berubah.")
		}
		if in.Name != nil {
			v.Name = strings.TrimSpace(*in.Name)
		}
		if in.StartDate != nil {
			d, e := parseCivilDate(*in.StartDate)
			if e != nil {
				return e
			}
			v.StartDate = d
		}
		if in.EndDate != nil {
			d, e := parseCivilDate(*in.EndDate)
			if e != nil {
				return e
			}
			v.EndDate = d
		}
		if !validPeriod(v) {
			return invalid("Nama dan rentang tanggal periode harus valid.")
		}
		v.Version++
		v.LastEditedBy = p.ID
		v.UpdatedAt = s.now()
		if e := tx.Save(&v).Error; e != nil {
			return e
		}
		return s.recordPeriodMutation(r, tx, p, v, "updated", "")
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": v})
}
func (s *Service) periodAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		var in struct {
			Version int64  `json:"version"`
			Reason  string `json:"reason"`
		}
		if !decode(w, r, &in) {
			return
		}
		id := r.PathValue("id")
		if !finUUID.MatchString(id) {
			failure(w, gorm.ErrRecordNotFound)
			return
		}
		var v Period
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if action == "approve" {
				if err := lockCalendar(tx, p.FacilityID); err != nil {
					return err
				}
			}
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&v).Error; e != nil {
				return e
			}
			if v.Version != in.Version {
				return conflict("Versi periode berubah.")
			}
			now := s.now()
			independent := v.CreatedBy != p.ID && v.LastEditedBy != p.ID && (v.SubmittedBy == nil || *v.SubmittedBy != p.ID)
			switch action {
			case "submit":
				if v.Status != "draft" {
					return conflict("Periode harus draft.")
				}
				if in.Reason != "" {
					return invalid("Alasan tidak digunakan pada pengajuan.")
				}
				v.Status = "submitted"
				v.SubmittedBy = &p.ID
			case "approve":
				if v.Status != "submitted" {
					return conflict("Periode belum diajukan.")
				}
				if in.Reason != "" {
					return invalid("Alasan tidak digunakan pada persetujuan.")
				}
				if !independent {
					return forbidden("Reviewer harus berbeda dari pembuat, editor dan pengaju.")
				}
				var blocked bool
				if err := tx.Raw("SELECT EXISTS(SELECT 1 FROM finance.periods WHERE facility_id=? AND status='closed' AND end_date>=?::date)", p.FacilityID, v.StartDate.Format(time.DateOnly)).Scan(&blocked).Error; err != nil {
					return err
				}
				if blocked {
					return conflict("Ada periode tertutup pada atau setelah tanggal ini. Periksa urutan kalender.")
				}
				v.Status = "open"
				v.ReviewedBy = &p.ID
				v.ReviewedAt = &now
			case "return":
				if v.Status != "submitted" {
					return conflict("Periode belum diajukan.")
				}
				if !independent {
					return forbidden("Reviewer harus berbeda dari pembuat, editor dan pengaju.")
				}
				in.Reason = strings.TrimSpace(in.Reason)
				if utf8.RuneCountInString(in.Reason) < 10 || utf8.RuneCountInString(in.Reason) > 1000 {
					return invalid("Alasan pengembalian harus 10–1000 karakter.")
				}
				v.Status = "draft"
				v.SubmittedBy = nil
			case "cancel":
				if v.BookRequestedBy != nil {
					return conflict("Selesaikan permintaan tutup buku terlebih dahulu.")
				}
				if v.Status != "open" {
					return conflict("Hanya penetapan periode terbuka yang dapat dibatalkan.")
				}
				// The period row is already locked, as it is when a journal is created.
				var journalCount int64
				if err := tx.Model(&Journal{}).Where("facility_id=? AND period_id=? AND status NOT IN ?", p.FacilityID, v.ID, []string{"cancelled", "withdrawn"}).Count(&journalCount).Error; err != nil {
					return err
				}
				if journalCount > 0 {
					return conflict("Periode masih mempunyai jurnal yang belum dibatalkan.")
				}
				var reversalCount int64
				if err := tx.Table("finance.native_ledger_reversals").Where("facility_id=? AND period_id=?", p.FacilityID, v.ID).Count(&reversalCount).Error; err != nil {
					return err
				}
				if reversalCount > 0 {
					return conflict("Periode mempunyai pembalikan buku besar dan tidak dapat dibatalkan.")
				}
				if !independent {
					return forbidden("Reviewer harus berbeda dari pembuat, editor dan pengaju.")
				}
				in.Reason = strings.TrimSpace(in.Reason)
				if utf8.RuneCountInString(in.Reason) < 10 || utf8.RuneCountInString(in.Reason) > 1000 {
					return invalid("Alasan pembatalan harus 10–1000 karakter.")
				}
				v.Status = "cancelled"
				v.CancelledBy = &p.ID
				v.CancelledAt = &now
				v.CancelReason = in.Reason
			default:
				return invalid("Tindakan periode tidak dikenal.")
			}
			v.Version++
			v.UpdatedAt = now
			if e := tx.Save(&v).Error; e != nil {
				return e
			}
			return s.recordPeriodMutation(r, tx, p, v, action, in.Reason)
		}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if e != nil {
			failure(w, e)
			return
		}
		respond(w, 200, map[string]any{"item": v})
	}
}
