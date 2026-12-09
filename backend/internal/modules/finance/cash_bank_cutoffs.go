package finance

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type CashBankCutoff struct {
	ID           string     `json:"id"`
	FacilityID   string     `json:"facility_id"`
	AccountID    string     `json:"account_id"`
	CutoffAt     time.Time  `json:"cutoff_at"`
	EvidenceRef  string     `json:"evidence_ref"`
	Status       string     `json:"status"`
	Version      int64      `json:"version"`
	CreatedBy    string     `json:"created_by"`
	LastEditedBy string     `json:"last_edited_by"`
	SubmittedBy  *string    `json:"submitted_by"`
	ReviewedBy   *string    `json:"reviewed_by"`
	ReviewedAt   *time.Time `json:"reviewed_at"`
	CancelReason string     `json:"cancel_reason"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func (CashBankCutoff) TableName() string { return "finance.cash_bank_cutoffs" }

type cashBankCutoffHistory struct {
	ID         string          `json:"id"`
	CutoffID   string          `json:"cutoff_id"`
	AccountID  string          `json:"account_id"`
	FacilityID string          `json:"facility_id"`
	Version    int64           `json:"version"`
	Action     string          `json:"action"`
	ActorID    string          `json:"actor_id"`
	Reason     string          `json:"reason"`
	Snapshot   json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	CreatedAt  time.Time       `json:"created_at"`
}

func (cashBankCutoffHistory) TableName() string { return "finance.cash_bank_cutoff_history" }

type cashBankCutoffRequest struct {
	FacilityID  string
	ActorID     string
	RequestKey  string
	PayloadHash string
	CutoffID    string
}

func (cashBankCutoffRequest) TableName() string { return "finance.cash_bank_cutoff_requests" }
func cutoffAudit(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "finance.cash_bank_cutoff." + action, ObjectType: "finance_cash_bank_cutoff", ObjectID: id, RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
}
func (s *Service) cutoffHistory(r *http.Request, tx *gorm.DB, p identityapi.Principal, c CashBankCutoff, action, reason string) error {
	id, e := audit.NewID()
	if e != nil {
		return e
	}
	snapshot, e := json.Marshal(c)
	if e != nil {
		return e
	}
	if e = tx.Create(&cashBankCutoffHistory{ID: id, CutoffID: c.ID, AccountID: c.AccountID, FacilityID: c.FacilityID, Version: c.Version, Action: action, ActorID: p.ID, Reason: reason, Snapshot: snapshot, CreatedAt: s.now()}).Error; e != nil {
		return e
	}
	return cutoffAudit(r, tx, p, action, c.ID)
}
func parseCashCutoff(raw string, cb CashBankAccount) (time.Time, error) {
	t, e := time.Parse(time.RFC3339Nano, strings.TrimSpace(raw))
	if e != nil || t.Year() < 1 || t.Nanosecond()%1000 != 0 {
		return time.Time{}, invalid("Waktu cutoff wajib RFC3339 dengan zona waktu dan maksimal presisi mikrodetik.")
	}
	if t.In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02") != cb.OpeningDate {
		return time.Time{}, invalid("Tanggal cutoff dalam WIB harus sama dengan tanggal saldo awal kas atau bank.")
	}
	return t.UTC(), nil
}
func cutoffAccount(tx *gorm.DB, facility, id string) (CashBankAccount, error) {
	var cb CashBankAccount
	e := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("id=? AND facility_id=?", id, facility).Take(&cb).Error
	if e != nil {
		return cb, e
	}
	if (cb.Kind != "cash" && cb.Kind != "bank") || cb.Status != "active" {
		return cb, conflict("Pilih master kas atau bank yang sudah disetujui.")
	}
	return cb, nil
}
func (s *Service) getCashBankCutoff(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var cb CashBankAccount
	if e := s.db.WithContext(r.Context()).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&cb).Error; e != nil {
		failure(w, e)
		return
	}
	var c CashBankCutoff
	e := s.db.WithContext(r.Context()).Where("account_id=? AND facility_id=? AND status<>'cancelled'", id, p.FacilityID).Take(&c).Error
	if e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
		failure(w, e)
		return
	}
	if e = cutoffAudit(r, s.db, p, "read", id); e != nil {
		failure(w, e)
		return
	}
	if c.ID == "" {
		respond(w, 200, map[string]any{"item": nil})
	} else {
		respond(w, 200, map[string]any{"item": c})
	}
}
func (s *Service) listCashBankCutoffHistory(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	limit, offset, e := page(r)
	if e != nil {
		failure(w, e)
		return
	}
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var cb CashBankAccount
	if e = s.db.WithContext(r.Context()).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&cb).Error; e != nil {
		failure(w, e)
		return
	}
	rows := []cashBankCutoffHistory{}
	if e = s.db.WithContext(r.Context()).Where("account_id=? AND facility_id=?", id, p.FacilityID).Order("created_at DESC,id DESC").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		failure(w, e)
		return
	}
	if e = cutoffAudit(r, s.db, p, "history", id); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
func (s *Service) createCashBankCutoff(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	var in struct {
		CutoffAt    string `json:"cutoff_at"`
		EvidenceRef string `json:"evidence_ref"`
		RequestKey  string `json:"request_key"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.EvidenceRef = strings.TrimSpace(in.EvidenceRef)
	in.RequestKey = strings.ToLower(in.RequestKey)
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	if !finUUID.MatchString(in.RequestKey) || !journalText(in.EvidenceRef, 10, 1000) {
		failure(w, invalid("Kunci permintaan dan bukti 10–1000 karakter wajib diisi."))
		return
	}
	var c CashBankCutoff
	replay := false
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := identityapi.ValidateUser(r.Context(), tx, p.FacilityID, p.ID); e != nil {
			return e
		}
		if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", p.FacilityID+":"+p.ID+":"+in.RequestKey).Error; e != nil {
			return e
		}
		cb, e := cutoffAccount(tx, p.FacilityID, id)
		if e != nil {
			return e
		}
		at, e := parseCashCutoff(in.CutoffAt, cb)
		if e != nil {
			return e
		}
		payload, _ := json.Marshal([]string{strings.ToLower(id), at.Format(time.RFC3339Nano), in.EvidenceRef})
		digest := sha256.Sum256(payload)
		hash := hex.EncodeToString(digest[:])
		var previous cashBankCutoffRequest
		e = tx.Where("facility_id=? AND actor_id=? AND request_key=?", p.FacilityID, p.ID, in.RequestKey).Take(&previous).Error
		if e == nil {
			if previous.PayloadHash != hash {
				return conflict("Kunci permintaan digunakan untuk data berbeda.")
			}
			if e = tx.Where("id=? AND facility_id=? AND account_id=?", previous.CutoffID, p.FacilityID, id).Take(&c).Error; e != nil {
				return e
			}
			replay = true
			return cutoffAudit(r, tx, p, "create_replay", c.ID)
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		var exists int64
		if e = tx.Model(&CashBankCutoff{}).Where("account_id=? AND facility_id=? AND status<>'cancelled'", id, p.FacilityID).Count(&exists).Error; e != nil {
			return e
		}
		if exists > 0 {
			return conflict("Sudah ada cutoff aktif atau dalam proses.")
		}
		uuid, e := audit.NewID()
		if e != nil {
			return e
		}
		now := s.now()
		c = CashBankCutoff{ID: uuid, FacilityID: p.FacilityID, AccountID: cb.ID, CutoffAt: at, EvidenceRef: in.EvidenceRef, Status: "draft", Version: 1, CreatedBy: p.ID, LastEditedBy: p.ID, CreatedAt: now, UpdatedAt: now}
		if e = tx.Create(&c).Error; e != nil {
			return e
		}
		if e = tx.Create(&cashBankCutoffRequest{FacilityID: p.FacilityID, ActorID: p.ID, RequestKey: in.RequestKey, PayloadHash: hash, CutoffID: c.ID}).Error; e != nil {
			return e
		}
		return s.cutoffHistory(r, tx, p, c, "created", "")
	})
	if e != nil {
		failure(w, e)
		return
	}
	status := 201
	if replay {
		status = 200
	}
	respond(w, status, map[string]any{"item": c})
}
func (s *Service) patchCashBankCutoff(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	var in struct {
		Version     int64  `json:"version"`
		CutoffAt    string `json:"cutoff_at"`
		EvidenceRef string `json:"evidence_ref"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	in.EvidenceRef = strings.TrimSpace(in.EvidenceRef)
	if !journalText(in.EvidenceRef, 10, 1000) {
		failure(w, invalid("Bukti 10–1000 karakter wajib diisi."))
		return
	}
	var c CashBankCutoff
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := identityapi.ValidateUser(r.Context(), tx, p.FacilityID, p.ID); e != nil {
			return e
		}
		cb, e := cutoffAccount(tx, p.FacilityID, id)
		if e != nil {
			return e
		}
		if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND facility_id=? AND status<>'cancelled'", id, p.FacilityID).Take(&c).Error; e != nil {
			return e
		}
		if c.Status != "draft" || c.Version != in.Version {
			return conflict("Draft atau versi berubah.")
		}
		at, e := parseCashCutoff(in.CutoffAt, cb)
		if e != nil {
			return e
		}
		c.CutoffAt = at
		c.EvidenceRef = in.EvidenceRef
		c.LastEditedBy = p.ID
		c.Version++
		c.UpdatedAt = s.now()
		if e = tx.Save(&c).Error; e != nil {
			return e
		}
		return s.cutoffHistory(r, tx, p, c, "updated", "")
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": c})
}
func (s *Service) cashBankCutoffAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		id := r.PathValue("id")
		var in struct {
			Version int64  `json:"version"`
			Reason  string `json:"reason"`
		}
		if !decode(w, r, &in) {
			return
		}
		if !finUUID.MatchString(id) {
			failure(w, gorm.ErrRecordNotFound)
			return
		}
		in.Reason = strings.TrimSpace(in.Reason)
		var c CashBankCutoff
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := identityapi.ValidateUser(r.Context(), tx, p.FacilityID, p.ID); e != nil {
				return e
			}
			cb, e := cutoffAccount(tx, p.FacilityID, id)
			if e != nil {
				return e
			}
			if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("account_id=? AND facility_id=? AND status<>'cancelled'", id, p.FacilityID).Take(&c).Error; e != nil {
				return e
			}
			if c.Version != in.Version {
				return conflict("Versi cutoff berubah.")
			}
			if _, e = parseCashCutoff(c.CutoffAt.Format(time.RFC3339Nano), cb); e != nil {
				return e
			}
			now := s.now()
			switch action {
			case "submit":
				if c.Status != "draft" {
					return conflict("Cutoff harus draft.")
				}
				if in.Reason != "" {
					return invalid("Alasan tidak digunakan.")
				}
				c.Status = "submitted"
				c.SubmittedBy = &p.ID
			case "approve", "return":
				if c.Status != "submitted" {
					return conflict("Cutoff belum diajukan.")
				}
				if c.CreatedBy == p.ID || c.LastEditedBy == p.ID || (c.SubmittedBy != nil && *c.SubmittedBy == p.ID) {
					return forbidden("Reviewer harus berbeda dari pembuat, editor dan pengaju.")
				}
				if action == "approve" {
					if in.Reason != "" {
						return invalid("Alasan tidak digunakan.")
					}
					c.Status = "approved"
					c.ReviewedBy = &p.ID
					c.ReviewedAt = &now
				} else {
					if !journalText(in.Reason, 10, 1000) {
						return invalid("Alasan pengembalian harus 10–1000 karakter.")
					}
					c.Status = "draft"
					c.SubmittedBy = nil
				}
			case "cancel":
				if c.Status != "draft" {
					return conflict("Hanya draft dapat dibatalkan.")
				}
				if !journalText(in.Reason, 10, 1000) {
					return invalid("Alasan pembatalan harus 10–1000 karakter.")
				}
				c.Status = "cancelled"
				c.CancelReason = in.Reason
			default:
				return invalid("Tindakan tidak dikenal.")
			}
			c.Version++
			c.UpdatedAt = now
			if e = tx.Save(&c).Error; e != nil {
				return e
			}
			return s.cutoffHistory(r, tx, p, c, action, in.Reason)
		})
		if e != nil {
			failure(w, e)
			return
		}
		respond(w, 200, map[string]any{"item": c})
	}
}
