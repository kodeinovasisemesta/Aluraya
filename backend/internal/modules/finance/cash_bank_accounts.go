package finance

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CashBankAccount struct {
	ID              string     `json:"id"`
	FacilityID      string     `json:"facility_id"`
	Code            string     `json:"code"`
	Name            string     `json:"name"`
	Kind            string     `json:"kind"`
	COAAccountID    string     `json:"coa_account_id" gorm:"column:coa_account_id"`
	BankName        string     `json:"bank_name"`
	AccountLast4    string     `json:"account_last4"`
	OpeningAmount   string     `json:"opening_amount"`
	OpeningDate     string     `json:"opening_date"`
	OpeningEvidence string     `json:"opening_evidence"`
	Status          string     `json:"status"`
	Version         int64      `json:"version"`
	CreatedBy       string     `json:"created_by"`
	LastEditedBy    string     `json:"last_edited_by"`
	SubmittedBy     *string    `json:"submitted_by"`
	ReviewedBy      *string    `json:"reviewed_by"`
	ReviewedAt      *time.Time `json:"reviewed_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func (CashBankAccount) TableName() string { return "finance.cash_bank_accounts" }

type CashBankHistory struct {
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

func (CashBankHistory) TableName() string { return "finance.cash_bank_account_history" }

type cashBankCreateRequest struct {
	FacilityID  string
	ActorID     string
	RequestKey  string
	PayloadHash string
	AccountID   string
}

func (cashBankCreateRequest) TableName() string { return "finance.cash_bank_create_requests" }

type cashBankInput struct {
	Code            string `json:"code"`
	Name            string `json:"name"`
	Kind            string `json:"kind"`
	COAAccountID    string `json:"coa_account_id"`
	BankName        string `json:"bank_name"`
	AccountLast4    string `json:"account_last4"`
	OpeningAmount   string `json:"opening_amount"`
	OpeningDate     string `json:"opening_date"`
	OpeningEvidence string `json:"opening_evidence"`
	RequestKey      string `json:"request_key"`
}

var cashBankAmount = regexp.MustCompile(`^(0|[1-9][0-9]{0,13})(\.[0-9]{1,4})?$`)
var cashBankLast4 = regexp.MustCompile(`^[0-9]{4}$`)

func normalizeCashBank(a *CashBankAccount) error {
	a.Code = strings.TrimSpace(a.Code)
	a.Name = strings.TrimSpace(a.Name)
	a.BankName = strings.TrimSpace(a.BankName)
	a.AccountLast4 = strings.TrimSpace(a.AccountLast4)
	a.OpeningAmount = strings.TrimSpace(a.OpeningAmount)
	a.OpeningDate = strings.TrimSpace(a.OpeningDate)
	a.OpeningEvidence = strings.TrimSpace(a.OpeningEvidence)
	if !accountCode.MatchString(a.Code) || !journalText(a.Name, 2, 200) || !finUUID.MatchString(a.COAAccountID) || !cashBankAmount.MatchString(a.OpeningAmount) || !journalText(a.OpeningEvidence, 10, 1000) {
		return invalid("Kode, nama, COA, saldo awal atau bukti tidak valid.")
	}
	t, e := time.Parse("2006-01-02", a.OpeningDate)
	if e != nil || t.Year() < 1 || t.Format("2006-01-02") != a.OpeningDate {
		return invalid("Tanggal saldo awal harus YYYY-MM-DD dan tanggal kalender valid.")
	}
	if a.Kind == "cash" {
		if a.BankName != "" || a.AccountLast4 != "" {
			return invalid("Kas tidak menggunakan data bank.")
		}
	} else if a.Kind == "bank" {
		if utf8.RuneCountInString(a.BankName) < 2 || utf8.RuneCountInString(a.BankName) > 100 || !cashBankLast4.MatchString(a.AccountLast4) {
			return invalid("Isi nama bank dan empat digit terakhir rekening.")
		}
	} else {
		return invalid("Jenis kas atau bank tidak valid.")
	}
	parts := strings.Split(a.OpeningAmount, ".")
	frac := ""
	if len(parts) == 2 {
		frac = parts[1]
	}
	a.OpeningAmount = parts[0] + "." + frac + strings.Repeat("0", 4-len(frac))
	return nil
}
func cashBankAudit(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: "finance_cash_bank_account", ObjectID: id, RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
}
func (s *Service) cashBankHistory(r *http.Request, tx *gorm.DB, p identityapi.Principal, a CashBankAccount, action, reason string) error {
	id, e := audit.NewID()
	if e != nil {
		return e
	}
	snapshot, e := json.Marshal(a)
	if e != nil {
		return e
	}
	h := CashBankHistory{ID: id, AccountID: a.ID, FacilityID: a.FacilityID, Version: a.Version, Action: action, ActorID: p.ID, Reason: reason, Snapshot: snapshot, CreatedAt: s.now()}
	if e = tx.Create(&h).Error; e != nil {
		return e
	}
	return cashBankAudit(r, tx, p, "finance.cash_bank_account."+action, a.ID)
}
func (s *Service) listCashBankAccounts(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	limit, offset, e := page(r)
	if e != nil {
		failure(w, e)
		return
	}
	q := s.db.WithContext(r.Context()).Where("facility_id=?", p.FacilityID)
	if v := strings.TrimSpace(r.URL.Query().Get("q")); v != "" {
		if len(v) > 100 {
			failure(w, invalid("Pencarian terlalu panjang."))
			return
		}
		q = q.Where("(code ILIKE ? OR name ILIKE ?)", "%"+v+"%", "%"+v+"%")
	}
	if v := r.URL.Query().Get("status"); v != "" {
		if v != "draft" && v != "submitted" && v != "active" {
			failure(w, invalid("Status tidak valid."))
			return
		}
		q = q.Where("status=?", v)
	}
	rows := []CashBankAccount{}
	if e = q.Order("code,id").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		failure(w, e)
		return
	}
	if e = cashBankAudit(r, s.db, p, "finance.cash_bank_accounts.read", ""); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
func (s *Service) getCashBankAccount(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var a CashBankAccount
	if e := s.db.WithContext(r.Context()).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&a).Error; e != nil {
		failure(w, e)
		return
	}
	if e := cashBankAudit(r, s.db, p, "finance.cash_bank_account.read", id); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": a})
}
func (s *Service) listCashBankHistory(w http.ResponseWriter, r *http.Request) {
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
	var a CashBankAccount
	if e = s.db.WithContext(r.Context()).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&a).Error; e != nil {
		failure(w, e)
		return
	}
	rows := []CashBankHistory{}
	if e = s.db.WithContext(r.Context()).Where("account_id=? AND facility_id=?", id, p.FacilityID).Order("version DESC").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		failure(w, e)
		return
	}
	if e = cashBankAudit(r, s.db, p, "finance.cash_bank_account.history.read", id); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
func checkCashBankCOA(tx *gorm.DB, facility, id string) error {
	var a Account
	e := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("id=? AND facility_id=?", id, facility).Take(&a).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return invalid("Akun COA tidak ditemukan di fasilitas ini.")
	}
	if e != nil {
		return e
	}
	if a.Status != "active" || a.Category != "asset" || a.NormalBalance != "debit" {
		return conflict("COA harus aktif, kategori aset dan saldo normal debit.")
	}
	return nil
}
func (s *Service) createCashBankAccount(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in cashBankInput
	if !decode(w, r, &in) {
		return
	}
	if !finUUID.MatchString(in.RequestKey) {
		failure(w, invalid("Kunci permintaan harus UUID."))
		return
	}
	now := s.now()
	a := CashBankAccount{FacilityID: p.FacilityID, Code: in.Code, Name: in.Name, Kind: in.Kind, COAAccountID: strings.ToLower(in.COAAccountID), BankName: in.BankName, AccountLast4: in.AccountLast4, OpeningAmount: in.OpeningAmount, OpeningDate: in.OpeningDate, OpeningEvidence: in.OpeningEvidence, Status: "draft", Version: 1, CreatedBy: p.ID, LastEditedBy: p.ID, CreatedAt: now, UpdatedAt: now}
	if e := normalizeCashBank(&a); e != nil {
		failure(w, e)
		return
	}
	payload, _ := json.Marshal([]string{a.Code, a.Name, a.Kind, a.COAAccountID, a.BankName, a.AccountLast4, a.OpeningAmount, a.OpeningDate, a.OpeningEvidence})
	h := sha256.Sum256(payload)
	hash := hex.EncodeToString(h[:])
	replay := false
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", p.FacilityID+":"+p.ID+":"+strings.ToLower(in.RequestKey)).Error; e != nil {
			return e
		}
		var prev cashBankCreateRequest
		e := tx.Where("facility_id=? AND actor_id=? AND request_key=?", p.FacilityID, p.ID, in.RequestKey).Take(&prev).Error
		if e == nil {
			if prev.PayloadHash != hash {
				return conflict("Kunci permintaan sudah digunakan untuk data berbeda.")
			}
			replay = true
			if err := tx.Where("id=? AND facility_id=?", prev.AccountID, p.FacilityID).Take(&a).Error; err != nil {
				return err
			}
			return cashBankAudit(r, tx, p, "finance.cash_bank_account.create_replay", a.ID)
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		if e = checkCashBankCOA(tx, p.FacilityID, a.COAAccountID); e != nil {
			return e
		}
		a.ID, e = audit.NewID()
		if e != nil {
			return e
		}
		if e = tx.Create(&a).Error; e != nil {
			return e
		}
		if e = tx.Create(&cashBankCreateRequest{FacilityID: p.FacilityID, ActorID: p.ID, RequestKey: in.RequestKey, PayloadHash: hash, AccountID: a.ID}).Error; e != nil {
			return e
		}
		return s.cashBankHistory(r, tx, p, a, "created", "")
	})
	if e != nil {
		failure(w, e)
		return
	}
	status := 201
	if replay {
		status = 200
	}
	respond(w, status, map[string]any{"item": a})
}
func (s *Service) patchCashBankAccount(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in struct {
		Version         int64   `json:"version"`
		Name            *string `json:"name"`
		COAAccountID    *string `json:"coa_account_id"`
		BankName        *string `json:"bank_name"`
		AccountLast4    *string `json:"account_last4"`
		OpeningAmount   *string `json:"opening_amount"`
		OpeningDate     *string `json:"opening_date"`
		OpeningEvidence *string `json:"opening_evidence"`
	}
	if !decode(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	if in.Name == nil && in.COAAccountID == nil && in.BankName == nil && in.AccountLast4 == nil && in.OpeningAmount == nil && in.OpeningDate == nil && in.OpeningEvidence == nil {
		failure(w, invalid("Isi perubahan."))
		return
	}
	var a CashBankAccount
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&a).Error; e != nil {
			return e
		}
		if a.Status != "draft" || a.Version != in.Version {
			return conflict("Draft atau versi berubah.")
		}
		if in.Name != nil {
			a.Name = *in.Name
		}
		if in.COAAccountID != nil {
			a.COAAccountID = strings.ToLower(*in.COAAccountID)
		}
		if in.BankName != nil {
			a.BankName = *in.BankName
		}
		if in.AccountLast4 != nil {
			a.AccountLast4 = *in.AccountLast4
		}
		if in.OpeningAmount != nil {
			a.OpeningAmount = *in.OpeningAmount
		}
		if in.OpeningDate != nil {
			a.OpeningDate = *in.OpeningDate
		}
		if in.OpeningEvidence != nil {
			a.OpeningEvidence = *in.OpeningEvidence
		}
		if e := normalizeCashBank(&a); e != nil {
			return e
		}
		if e := checkCashBankCOA(tx, p.FacilityID, a.COAAccountID); e != nil {
			return e
		}
		a.Version++
		a.LastEditedBy = p.ID
		a.UpdatedAt = s.now()
		if e := tx.Save(&a).Error; e != nil {
			return e
		}
		return s.cashBankHistory(r, tx, p, a, "updated", "")
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": a})
}
func (s *Service) cashBankAction(action string) http.HandlerFunc {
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
		var a CashBankAccount
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&a).Error; e != nil {
				return e
			}
			if a.Version != in.Version {
				return conflict("Versi berubah.")
			}
			now := s.now()
			switch action {
			case "submit":
				if a.Status != "draft" {
					return conflict("Data harus draft.")
				}
				if in.Reason != "" {
					return invalid("Alasan tidak digunakan.")
				}
				if e := checkCashBankCOA(tx, p.FacilityID, a.COAAccountID); e != nil {
					return e
				}
				a.Status = "submitted"
				a.SubmittedBy = &p.ID
			case "approve", "return":
				if a.Status != "submitted" {
					return conflict("Data belum diajukan.")
				}
				if a.CreatedBy == p.ID || a.LastEditedBy == p.ID || (a.SubmittedBy != nil && *a.SubmittedBy == p.ID) {
					return forbidden("Reviewer harus berbeda dari pembuat, editor dan pengaju.")
				}
				if action == "approve" {
					if in.Reason != "" {
						return invalid("Alasan tidak digunakan.")
					}
					if e := checkCashBankCOA(tx, p.FacilityID, a.COAAccountID); e != nil {
						return e
					}
					a.Status = "active"
					a.ReviewedBy = &p.ID
					a.ReviewedAt = &now
				} else {
					in.Reason = strings.TrimSpace(in.Reason)
					if !journalText(in.Reason, 10, 1000) {
						return invalid("Alasan pengembalian harus 10–1000 karakter.")
					}
					a.Status = "draft"
					a.SubmittedBy = nil
				}
			default:
				return invalid("Tindakan tidak dikenal.")
			}
			a.Version++
			a.UpdatedAt = now
			if e := tx.Save(&a).Error; e != nil {
				return e
			}
			return s.cashBankHistory(r, tx, p, a, action, in.Reason)
		})
		if e != nil {
			failure(w, e)
			return
		}
		respond(w, 200, map[string]any{"item": a})
	}
}
