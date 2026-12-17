package finance

import (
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

type Account struct {
	ID            string     `json:"id"`
	FacilityID    string     `json:"facility_id"`
	Code          string     `json:"code"`
	Name          string     `json:"name"`
	Category      string     `json:"category"`
	NormalBalance string     `json:"normal_balance"`
	Status        string     `json:"status"`
	Version       int64      `json:"version"`
	CreatedBy     string     `json:"created_by"`
	LastEditedBy  string     `json:"last_edited_by"`
	SubmittedBy   *string    `json:"submitted_by"`
	ReviewedBy    *string    `json:"reviewed_by"`
	ReviewedAt    *time.Time `json:"reviewed_at"`
	RetiredBy     *string    `json:"retired_by"`
	RetiredAt     *time.Time `json:"retired_at"`
	RetireReason  string     `json:"retire_reason"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func (Account) TableName() string { return "finance.accounts" }

type AccountHistory struct {
	ID         string          `json:"id"`
	AccountID  string          `json:"account_id"`
	FacilityID string          `json:"facility_id"`
	Version    int64           `json:"version"`
	Action     string          `json:"action"`
	ActorID    string          `json:"actor_id"`
	Reason     string          `json:"reason"`
	Snapshot   json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	CreatedAt  time.Time       `json:"created_at"`
}

func (AccountHistory) TableName() string { return "finance.account_history" }

func validAccount(a Account) bool {
	return accountCode.MatchString(a.Code) && utf8.RuneCountInString(a.Name) >= 2 && utf8.RuneCountInString(a.Name) <= 200 &&
		(a.Category == "asset" || a.Category == "liability" || a.Category == "equity" || a.Category == "revenue" || a.Category == "expense") &&
		(a.NormalBalance == "debit" || a.NormalBalance == "credit")
}
func accountAudit(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: "finance_account", ObjectID: id, RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
}
func (s *Service) recordAccountMutation(r *http.Request, tx *gorm.DB, p identityapi.Principal, a Account, action, reason string) error {
	id, err := audit.NewID()
	if err != nil {
		return err
	}
	snapshot, err := json.Marshal(a)
	if err != nil {
		return err
	}
	history := AccountHistory{ID: id, AccountID: a.ID, FacilityID: a.FacilityID, Version: a.Version, Action: action, ActorID: p.ID, Reason: reason, Snapshot: snapshot, CreatedAt: s.now()}
	if err = tx.Create(&history).Error; err != nil {
		return err
	}
	return accountAudit(r, tx, p, "finance.account."+action, a.ID)
}
func (s *Service) listAccounts(w http.ResponseWriter, r *http.Request) {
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
	if status := r.URL.Query().Get("status"); status != "" {
		if status != "draft" && status != "submitted" && status != "active" && status != "retired" {
			failure(w, invalid("Status akun tidak valid."))
			return
		}
		q = q.Where("status=?", status)
	}
	if category := r.URL.Query().Get("category"); category != "" {
		switch category {
		case "asset", "liability", "equity", "revenue", "expense":
			q = q.Where("category=?", category)
		default:
			failure(w, invalid("Kategori akun tidak valid."))
			return
		}
	}
	rows := []Account{}
	if e = q.Order("code,id").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		failure(w, e)
		return
	}
	if e = accountAudit(r, s.db, p, "finance.accounts.read", ""); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
func (s *Service) getAccount(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var a Account
	if e := s.db.WithContext(r.Context()).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&a).Error; e != nil {
		failure(w, e)
		return
	}
	if e := accountAudit(r, s.db, p, "finance.account.read", a.ID); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": a})
}
func (s *Service) listAccountHistory(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	limit, offset, err := page(r)
	if err != nil {
		failure(w, err)
		return
	}
	var account Account
	if err = s.db.WithContext(r.Context()).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&account).Error; err != nil {
		failure(w, err)
		return
	}
	rows := []AccountHistory{}
	if err = s.db.WithContext(r.Context()).Where("account_id=? AND facility_id=?", id, p.FacilityID).Order("version DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		failure(w, err)
		return
	}
	if err = accountAudit(r, s.db, p, "finance.account.history.read", id); err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
func (s *Service) createAccount(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in struct {
		Code          string `json:"code"`
		Name          string `json:"name"`
		Category      string `json:"category"`
		NormalBalance string `json:"normal_balance"`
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
	a := Account{ID: id, FacilityID: p.FacilityID, Code: strings.TrimSpace(in.Code), Name: strings.TrimSpace(in.Name), Category: in.Category, NormalBalance: in.NormalBalance, Status: "draft", Version: 1, CreatedBy: p.ID, LastEditedBy: p.ID, CreatedAt: now, UpdatedAt: now}
	if !validAccount(a) {
		failure(w, invalid("Kode, nama, kategori dan saldo normal akun harus valid."))
		return
	}
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := tx.Create(&a).Error; e != nil {
			return e
		}
		return s.recordAccountMutation(r, tx, p, a, "created", "")
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 201, map[string]any{"item": a})
}
func (s *Service) patchAccount(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in struct {
		Version       int64   `json:"version"`
		Name          *string `json:"name"`
		Category      *string `json:"category"`
		NormalBalance *string `json:"normal_balance"`
	}
	if !decode(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	if in.Name == nil && in.Category == nil && in.NormalBalance == nil {
		failure(w, invalid("Isi perubahan akun."))
		return
	}
	var a Account
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&a).Error; e != nil {
			return e
		}
		if a.Status != "draft" || a.Version != in.Version {
			return conflict("Akun bukan draft atau versinya berubah.")
		}
		if in.Name != nil {
			a.Name = strings.TrimSpace(*in.Name)
		}
		if in.Category != nil {
			a.Category = *in.Category
		}
		if in.NormalBalance != nil {
			a.NormalBalance = *in.NormalBalance
		}
		if !validAccount(a) {
			return invalid("Nama, kategori dan saldo normal akun harus valid.")
		}
		a.Version++
		a.LastEditedBy = p.ID
		a.UpdatedAt = s.now()
		if e := tx.Save(&a).Error; e != nil {
			return e
		}
		return s.recordAccountMutation(r, tx, p, a, "updated", "")
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": a})
}
func (s *Service) accountAction(action string) http.HandlerFunc {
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
		var a Account
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&a).Error; e != nil {
				return e
			}
			if a.Version != in.Version {
				return conflict("Versi akun berubah.")
			}
			now := s.now()
			switch action {
			case "submit":
				if a.Status != "draft" {
					return conflict("Akun harus draft.")
				}
				if in.Reason != "" {
					return invalid("Alasan tidak digunakan pada pengajuan.")
				}
				a.Status = "submitted"
				a.SubmittedBy = &p.ID
			case "approve":
				if a.Status != "submitted" {
					return conflict("Akun belum diajukan.")
				}
				if in.Reason != "" {
					return invalid("Alasan tidak digunakan pada persetujuan.")
				}
				if a.CreatedBy == p.ID || a.LastEditedBy == p.ID || (a.SubmittedBy != nil && *a.SubmittedBy == p.ID) {
					return forbidden("Reviewer harus berbeda dari pembuat, editor dan pengaju.")
				}
				a.Status = "active"
				a.ReviewedBy = &p.ID
				a.ReviewedAt = &now
			case "return":
				if a.Status != "submitted" {
					return conflict("Akun belum diajukan.")
				}
				if a.CreatedBy == p.ID || a.LastEditedBy == p.ID || (a.SubmittedBy != nil && *a.SubmittedBy == p.ID) {
					return forbidden("Reviewer harus berbeda dari pembuat, editor dan pengaju.")
				}
				in.Reason = strings.TrimSpace(in.Reason)
				if utf8.RuneCountInString(in.Reason) < 10 || utf8.RuneCountInString(in.Reason) > 1000 {
					return invalid("Alasan pengembalian harus 10–1000 karakter.")
				}
				a.Status = "draft"
				a.SubmittedBy = nil
			case "retire":
				if a.Status != "active" {
					return conflict("Hanya akun aktif yang dapat dinonaktifkan.")
				}
				in.Reason = strings.TrimSpace(in.Reason)
				if utf8.RuneCountInString(in.Reason) < 10 || utf8.RuneCountInString(in.Reason) > 1000 {
					return invalid("Alasan penonaktifan harus 10–1000 karakter.")
				}
				a.Status = "retired"
				a.RetiredBy = &p.ID
				a.RetiredAt = &now
				a.RetireReason = in.Reason
			default:
				return invalid("Tindakan akun tidak dikenal.")
			}
			a.Version++
			a.UpdatedAt = now
			if e := tx.Save(&a).Error; e != nil {
				return e
			}
			return s.recordAccountMutation(r, tx, p, a, action, in.Reason)
		})
		if e != nil {
			failure(w, e)
			return
		}
		respond(w, 200, map[string]any{"item": a})
	}
}
