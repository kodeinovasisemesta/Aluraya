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

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const statementWithTransfer = `bank_statement_lines.*,
 (SELECT t.status FROM finance.payer_remittances t WHERE t.facility_id=bank_statement_lines.facility_id
 AND t.statement_id=bank_statement_lines.id AND t.status<>'rejected') AS transfer_status,
 (SELECT d.status FROM finance.supplier_documents d WHERE d.facility_id=bank_statement_lines.facility_id
 AND d.statement_id=bank_statement_lines.id AND d.kind='supplier_payment' AND d.status<>'returned') AS supplier_status,
 (SELECT d.status FROM finance.payroll_documents d WHERE d.facility_id=bank_statement_lines.facility_id
 AND d.statement_id=bank_statement_lines.id AND d.status<>'returned') AS payroll_status`

type BankStatementLine struct {
	PayrollStatus    string     `json:"payroll_status,omitempty" gorm:"->;-:migration"`
	SupplierStatus   string     `json:"supplier_status,omitempty" gorm:"->;-:migration"`
	TransferStatus   string     `json:"transfer_status,omitempty" gorm:"->;-:migration"`
	ID               string     `json:"id"`
	FacilityID       string     `json:"facility_id"`
	AccountID        string     `json:"account_id"`
	Reference        string     `json:"reference"`
	BookedDate       string     `json:"booked_date"`
	Direction        string     `json:"direction"`
	Amount           string     `json:"amount"`
	EvidenceRef      string     `json:"evidence_ref"`
	BindingKind      string     `json:"binding_kind"`
	ReceiptBindingID *string    `json:"-"`
	RefundBindingID  *string    `json:"-"`
	BindingID        *string    `json:"binding_id" gorm:"-"`
	Status           string     `json:"status"`
	Version          int64      `json:"version"`
	CreatedBy        string     `json:"created_by"`
	LastEditedBy     string     `json:"last_edited_by"`
	SubmittedBy      *string    `json:"submitted_by"`
	ReviewedBy       *string    `json:"reviewed_by"`
	ReviewedAt       *time.Time `json:"reviewed_at"`
	VoidedBy         *string    `json:"voided_by"`
	VoidedAt         *time.Time `json:"voided_at"`
	DecisionReason   string     `json:"decision_reason"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

func (BankStatementLine) TableName() string { return "finance.bank_statement_lines" }
func (v *BankStatementLine) fillBinding() {
	if v.BindingKind == "receipt" {
		v.BindingID = v.ReceiptBindingID
	} else if v.BindingKind == "refund" {
		v.BindingID = v.RefundBindingID
	} else {
		v.BindingID = nil
	}
}

type bankStatementHistory struct {
	ID         string          `json:"id"`
	LineID     string          `json:"line_id"`
	AccountID  string          `json:"account_id"`
	FacilityID string          `json:"facility_id"`
	Version    int64           `json:"version"`
	Action     string          `json:"action"`
	ActorID    string          `json:"actor_id"`
	Reason     string          `json:"reason"`
	Snapshot   json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	CreatedAt  time.Time       `json:"created_at"`
}

func (bankStatementHistory) TableName() string { return "finance.bank_statement_line_history" }

type bankStatementRequest struct {
	FacilityID  string
	ActorID     string
	RequestKey  string
	PayloadHash string
	LineID      string
}

func (bankStatementRequest) TableName() string { return "finance.bank_statement_line_requests" }

type bankStatementInput struct {
	Reference   string `json:"reference"`
	BookedDate  string `json:"booked_date"`
	Direction   string `json:"direction"`
	Amount      string `json:"amount"`
	EvidenceRef string `json:"evidence_ref"`
	BindingKind string `json:"binding_kind"`
	BindingID   string `json:"binding_id"`
	RequestKey  string `json:"request_key"`
	Version     int64  `json:"version"`
}

var statementAmountPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,15})(\.[0-9]{1,4})?$`)

func normalizeStatement(v *BankStatementLine, in bankStatementInput) error {
	v.Reference = strings.TrimSpace(in.Reference)
	v.BookedDate = strings.TrimSpace(in.BookedDate)
	v.Direction = strings.TrimSpace(in.Direction)
	v.Amount = strings.TrimSpace(in.Amount)
	v.EvidenceRef = strings.TrimSpace(in.EvidenceRef)
	v.BindingKind = strings.TrimSpace(in.BindingKind)
	if !accountCode.MatchString(v.Reference) || !journalText(v.EvidenceRef, 10, 1000) || !statementAmountPattern.MatchString(v.Amount) || (v.Direction != "in" && v.Direction != "out") {
		return invalid("Kode referensi, nominal, arah atau bukti tidak valid.")
	}
	t, e := time.Parse("2006-01-02", v.BookedDate)
	if e != nil || t.Format("2006-01-02") != v.BookedDate {
		return invalid("Tanggal buku harus tanggal kalender valid YYYY-MM-DD.")
	}
	parts := strings.Split(v.Amount, ".")
	frac := ""
	if len(parts) == 2 {
		frac = parts[1]
	}
	v.Amount = parts[0] + "." + frac + strings.Repeat("0", 4-len(frac))
	if v.Amount == "0.0000" {
		return invalid("Nominal harus lebih besar dari nol.")
	}
	v.ReceiptBindingID = nil
	v.RefundBindingID = nil
	binding := strings.ToLower(strings.TrimSpace(in.BindingID))
	switch v.BindingKind {
	case "none":
		if binding != "" {
			return invalid("Kaitan harus kosong.")
		}
	case "receipt":
		if v.Direction != "in" || !finUUID.MatchString(binding) {
			return invalid("Penerimaan memerlukan kaitan dan arah masuk.")
		}
		v.ReceiptBindingID = &binding
	case "refund":
		if v.Direction != "out" || !finUUID.MatchString(binding) {
			return invalid("Refund memerlukan kaitan dan arah keluar.")
		}
		v.RefundBindingID = &binding
	default:
		return invalid("Jenis kaitan tidak valid.")
	}
	v.fillBinding()
	return nil
}
func statementAudit(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "finance.bank_statement." + action, ObjectType: "finance_bank_statement_line", ObjectID: id, RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
}
func (s *Service) statementHistory(r *http.Request, tx *gorm.DB, p identityapi.Principal, v BankStatementLine, action, reason string) error {
	id, e := audit.NewID()
	if e != nil {
		return e
	}
	v.fillBinding()
	snap, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if e = tx.Create(&bankStatementHistory{ID: id, LineID: v.ID, AccountID: v.AccountID, FacilityID: v.FacilityID, Version: v.Version, Action: action, ActorID: p.ID, Reason: reason, Snapshot: snap, CreatedAt: s.now()}).Error; e != nil {
		return e
	}
	return statementAudit(r, tx, p, action, v.ID)
}
func statementBank(tx *gorm.DB, facility, id string) (CashBankAccount, error) {
	var cb CashBankAccount
	e := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("id=? AND facility_id=?", id, facility).Take(&cb).Error
	if e != nil {
		return cb, e
	}
	if cb.Kind != "bank" || cb.Status != "active" {
		return cb, conflict("Pilih rekening bank yang sudah disetujui.")
	}
	return cb, nil
}
func statementIDs(r *http.Request) (string, string) { return r.PathValue("id"), r.PathValue("line_id") }
func (s *Service) listBankStatementLines(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id, _ := statementIDs(r)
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
	if cb.Kind != "bank" {
		failure(w, conflict("Rekening bank diperlukan."))
		return
	}
	rows := []BankStatementLine{}
	if e = s.db.WithContext(r.Context()).Select(statementWithTransfer).Where("account_id=? AND facility_id=?", id, p.FacilityID).Order("created_at DESC,id DESC").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		failure(w, e)
		return
	}
	for i := range rows {
		rows[i].fillBinding()
	}
	if e = statementAudit(r, s.db, p, "list", id); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
func (s *Service) getBankStatementLine(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	account, id := statementIDs(r)
	if !finUUID.MatchString(account) || !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var v BankStatementLine
	if e := s.db.WithContext(r.Context()).Select(statementWithTransfer).Where("id=? AND account_id=? AND facility_id=?", id, account, p.FacilityID).Take(&v).Error; e != nil {
		failure(w, e)
		return
	}
	v.fillBinding()
	if e := statementAudit(r, s.db, p, "read", id); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": v})
}
func (s *Service) listBankStatementHistory(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	account, id := statementIDs(r)
	limit, offset, e := page(r)
	if e != nil {
		failure(w, e)
		return
	}
	if !finUUID.MatchString(account) || !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var v BankStatementLine
	if e = s.db.WithContext(r.Context()).Where("id=? AND account_id=? AND facility_id=?", id, account, p.FacilityID).Take(&v).Error; e != nil {
		failure(w, e)
		return
	}
	rows := []bankStatementHistory{}
	if e = s.db.WithContext(r.Context()).Where("line_id=? AND account_id=? AND facility_id=?", id, account, p.FacilityID).Order("version DESC").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		failure(w, e)
		return
	}
	if e = statementAudit(r, s.db, p, "history", id); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
func (s *Service) createBankStatementLine(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	account, _ := statementIDs(r)
	var in bankStatementInput
	if !decode(w, r, &in) {
		return
	}
	in.RequestKey = strings.ToLower(in.RequestKey)
	if !finUUID.MatchString(account) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	if !finUUID.MatchString(in.RequestKey) {
		failure(w, invalid("Kunci permintaan harus UUID."))
		return
	}
	var v BankStatementLine
	if e := normalizeStatement(&v, in); e != nil {
		failure(w, e)
		return
	}
	var replay bool
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := identityapi.ValidateUser(r.Context(), tx, p.FacilityID, p.ID); e != nil {
			return e
		}
		if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", p.FacilityID+":"+p.ID+":"+in.RequestKey).Error; e != nil {
			return e
		}
		if _, e := statementBank(tx, p.FacilityID, account); e != nil {
			return e
		}
		v.fillBinding()
		payload, _ := json.Marshal([]any{strings.ToLower(account), v.Reference, v.BookedDate, v.Direction, v.Amount, v.EvidenceRef, v.BindingKind, v.BindingID})
		digest := sha256.Sum256(payload)
		hash := hex.EncodeToString(digest[:])
		var prev bankStatementRequest
		e := tx.Where("facility_id=? AND actor_id=? AND request_key=?", p.FacilityID, p.ID, in.RequestKey).Take(&prev).Error
		if e == nil {
			if prev.PayloadHash != hash {
				return conflict("Kunci permintaan dipakai untuk data berbeda.")
			}
			if e = tx.Where("id=? AND account_id=? AND facility_id=?", prev.LineID, account, p.FacilityID).Take(&v).Error; e != nil {
				return e
			}
			replay = true
			return statementAudit(r, tx, p, "create_replay", v.ID)
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		v.ID, e = audit.NewID()
		if e != nil {
			return e
		}
		now := s.now()
		v.AccountID = account
		v.FacilityID = p.FacilityID
		v.CreatedBy = p.ID
		v.LastEditedBy = p.ID
		v.Status = "draft"
		v.Version = 1
		v.CreatedAt = now
		v.UpdatedAt = now
		if e = tx.Create(&v).Error; e != nil {
			return e
		}
		if e = tx.Create(&bankStatementRequest{FacilityID: p.FacilityID, ActorID: p.ID, RequestKey: in.RequestKey, PayloadHash: hash, LineID: v.ID}).Error; e != nil {
			return e
		}
		return s.statementHistory(r, tx, p, v, "created", "")
	})
	if e != nil {
		failure(w, e)
		return
	}
	v.fillBinding()
	status := 201
	if replay {
		status = 200
	}
	respond(w, status, map[string]any{"item": v})
}
func (s *Service) patchBankStatementLine(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	account, id := statementIDs(r)
	var in bankStatementInput
	if !decode(w, r, &in) {
		return
	}
	if !finUUID.MatchString(account) || !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var v BankStatementLine
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := identityapi.ValidateUser(r.Context(), tx, p.FacilityID, p.ID); e != nil {
			return e
		}
		if _, e := statementBank(tx, p.FacilityID, account); e != nil {
			return e
		}
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND account_id=? AND facility_id=?", id, account, p.FacilityID).Take(&v).Error; e != nil {
			return e
		}
		if v.Status != "draft" || v.Version != in.Version {
			return conflict("Draft atau versi berubah.")
		}
		if in.Reference != v.Reference {
			return conflict("Referensi tidak dapat diubah.")
		}
		if e := normalizeStatement(&v, in); e != nil {
			return e
		}
		v.Version++
		v.LastEditedBy = p.ID
		v.UpdatedAt = s.now()
		if e := tx.Save(&v).Error; e != nil {
			return e
		}
		return s.statementHistory(r, tx, p, v, "updated", "")
	})
	if e != nil {
		failure(w, e)
		return
	}
	v.fillBinding()
	respond(w, 200, map[string]any{"item": v})
}
func (s *Service) bankStatementAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		account, id := statementIDs(r)
		var in struct {
			Version int64  `json:"version"`
			Reason  string `json:"reason"`
		}
		if !decode(w, r, &in) {
			return
		}
		if !finUUID.MatchString(account) || !finUUID.MatchString(id) {
			failure(w, gorm.ErrRecordNotFound)
			return
		}
		in.Reason = strings.TrimSpace(in.Reason)
		var v BankStatementLine
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := identityapi.ValidateUser(r.Context(), tx, p.FacilityID, p.ID); e != nil {
				return e
			}
			if _, e := statementBank(tx, p.FacilityID, account); e != nil {
				return e
			}
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND account_id=? AND facility_id=?", id, account, p.FacilityID).Take(&v).Error; e != nil {
				return e
			}
			if v.Version != in.Version {
				return conflict("Versi berubah.")
			}
			now := s.now()
			switch action {
			case "submit":
				if v.Status != "draft" || in.Reason != "" {
					return conflict("Draft diperlukan dan alasan tidak digunakan.")
				}
				v.Status = "submitted"
				v.SubmittedBy = &p.ID
			case "approve", "return":
				if v.Status != "submitted" {
					return conflict("Baris belum diajukan.")
				}
				if v.CreatedBy == p.ID || v.LastEditedBy == p.ID || (v.SubmittedBy != nil && *v.SubmittedBy == p.ID) {
					return forbidden("Reviewer harus berbeda dari pembuat, editor dan pengaju.")
				}
				if action == "approve" {
					if in.Reason != "" {
						return invalid("Alasan tidak digunakan.")
					}
					v.Status = "approved"
					v.ReviewedBy = &p.ID
					v.ReviewedAt = &now
				} else {
					if !journalText(in.Reason, 10, 1000) {
						return invalid("Alasan pengembalian harus 10–1000 karakter.")
					}
					v.Status = "draft"
					v.SubmittedBy = nil
				}
			case "cancel":
				if v.Status != "draft" {
					return conflict("Hanya draft dapat dibatalkan.")
				}
				if !journalText(in.Reason, 10, 1000) {
					return invalid("Alasan pembatalan harus 10–1000 karakter.")
				}
				v.Status = "cancelled"
				v.DecisionReason = in.Reason
			case "void":
				if v.Status != "approved" {
					return conflict("Hanya baris disetujui dapat dicabut.")
				}
				if v.CreatedBy == p.ID || v.LastEditedBy == p.ID || (v.SubmittedBy != nil && *v.SubmittedBy == p.ID) || (v.ReviewedBy != nil && *v.ReviewedBy == p.ID) {
					return forbidden("Pencabutan memerlukan reviewer independen.")
				}
				if !journalText(in.Reason, 10, 1000) {
					return invalid("Alasan pencabutan harus 10–1000 karakter.")
				}
				v.Status = "voided"
				v.VoidedBy = &p.ID
				v.VoidedAt = &now
				v.DecisionReason = in.Reason
			default:
				return invalid("Tindakan tidak dikenal.")
			}
			v.Version++
			v.UpdatedAt = now
			if e := tx.Save(&v).Error; e != nil {
				return e
			}
			return s.statementHistory(r, tx, p, v, action, in.Reason)
		})
		if e != nil {
			var state interface{ SQLState() string }
			if action == "void" && errors.As(e, &state) && state.SQLState() == "23503" {
				e = conflict("Bukti masih digunakan. Periksa grup aktif, transfer penjamin atau pembayaran pemasok yang terkait.")
			}
			failure(w, e)
			return
		}
		v.fillBinding()
		respond(w, 200, map[string]any{"item": v})
	}
}
