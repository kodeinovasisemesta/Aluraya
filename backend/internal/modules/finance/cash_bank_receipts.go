package finance

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"net/http"
	"strings"
	"time"
)

type CashBankReceiptBinding struct {
	ID           string     `json:"id"`
	FacilityID   string     `json:"facility_id"`
	AccountID    string     `json:"account_id"`
	SettlementID string     `json:"settlement_id"`
	Status       string     `json:"status"`
	Version      int64      `json:"version"`
	EvidenceRef  string     `json:"evidence_ref"`
	CreatedBy    string     `json:"created_by"`
	CreatedAt    time.Time  `json:"created_at"`
	CancelledBy  *string    `json:"cancelled_by"`
	CancelledAt  *time.Time `json:"cancelled_at"`
	CancelReason string     `json:"cancel_reason"`
}

func (CashBankReceiptBinding) TableName() string { return "finance.cash_bank_receipt_bindings" }

type cashBankBindingRequest struct {
	FacilityID  string
	ActorID     string
	RequestKey  string
	PayloadHash string
	BindingID   string
}

func (cashBankBindingRequest) TableName() string { return "finance.cash_bank_binding_requests" }

type cashBankReceiptCandidate struct {
	SettlementID     string    `json:"settlement_id"`
	PaymentID        string    `json:"payment_id"`
	ReceiptID        string    `json:"receipt_id"`
	InvoiceID        *string   `json:"invoice_id"`
	PaymentKind      string    `json:"payment_kind"`
	Kind             string    `json:"kind"`
	Amount           string    `json:"amount"`
	OccurredAt       time.Time `json:"occurred_at"`
	JournalID        *string   `json:"journal_id"`
	JournalStatus    *string   `json:"journal_status"`
	BindingID        *string   `json:"binding_id"`
	BindingStatus    *string   `json:"binding_status"`
	BindingAccountID *string   `json:"binding_account_id"`
	BindingVersion   *int64    `json:"binding_version"`
	BindingCreatedBy *string   `json:"binding_created_by"`
	RefundExists     bool      `json:"refund_exists"`
}

func receiptBindingAudit(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: "finance_cash_bank_receipt_binding", ObjectID: id, RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
}
func validCashBankPath(id string) bool { return finUUID.MatchString(id) }
func (s *Service) listCashBankReceipts(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	accountID := r.PathValue("id")
	limit, offset, e := page(r)
	if e != nil {
		failure(w, e)
		return
	}
	if !validCashBankPath(accountID) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var cb CashBankAccount
	if e = s.db.WithContext(r.Context()).Where("id=? AND facility_id=?", accountID, p.FacilityID).Take(&cb).Error; e != nil {
		failure(w, e)
		return
	}
	rows := []cashBankReceiptCandidate{}
	// Only confirmed owner receipts agreeing with the immutable accounting source are candidates.
	e = s.db.WithContext(r.Context()).Raw(`SELECT si.id AS settlement_id,si.payment_id,rc.id AS receipt_id,si.invoice_id,p.kind AS payment_kind,si.kind,si.amount::text AS amount,si.occurred_at,
 j.id AS journal_id,j.status AS journal_status,b.id AS binding_id,b.status AS binding_status,b.account_id AS binding_account_id,b.version AS binding_version,b.created_by AS binding_created_by,
 EXISTS(SELECT 1 FROM finance.settlement_intents rf WHERE rf.facility_id=si.facility_id AND rf.payment_id=si.payment_id AND rf.kind IN ('refund','deposit_refund')) AS refund_exists
 FROM finance.cash_bank_accounts cb JOIN finance.accounts ca ON ca.id=cb.coa_account_id AND ca.facility_id=cb.facility_id
 JOIN finance.settlement_intents si ON si.facility_id=cb.facility_id AND (CASE WHEN cb.kind='cash' THEN si.mapping_snapshot->'cash'->>'cash_account' ELSE si.mapping_snapshot->'cash'->>'bank_account' END)=ca.code
 JOIN revenue.billing_payments p ON p.id=si.payment_id AND p.facility_id=si.facility_id
 JOIN revenue.billing_receipts rc ON rc.payment_id=p.id AND rc.facility_id=p.facility_id
 LEFT JOIN finance.cash_bank_receipt_bindings b ON b.facility_id=si.facility_id AND b.settlement_id=si.id AND b.status='active'
 LEFT JOIN finance.journals j ON j.facility_id=si.facility_id AND j.source_kind='settlement' AND j.source_id=si.id AND j.status NOT IN ('cancelled','withdrawn')
 WHERE cb.id=? AND cb.facility_id=? AND ((cb.kind='cash' AND finance.cash_bank_receipt_source_valid(si.facility_id,si.id,ca.code)) OR (cb.kind='bank' AND finance.bank_receipt_source_valid(si.facility_id,si.id,ca.code)))
 ORDER BY si.created_at DESC,si.id LIMIT ? OFFSET ?`, accountID, p.FacilityID, limit, offset).Scan(&rows).Error
	if e != nil {
		failure(w, e)
		return
	}
	if e = receiptBindingAudit(r, s.db, p, "finance.cash_bank_receipt.list", accountID); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
func (s *Service) listCashBankBindings(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	limit, offset, e := page(r)
	if e != nil {
		failure(w, e)
		return
	}
	if !validCashBankPath(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var cb CashBankAccount
	if e = s.db.WithContext(r.Context()).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&cb).Error; e != nil {
		failure(w, e)
		return
	}
	rows := []CashBankReceiptBinding{}
	if e = s.db.WithContext(r.Context()).Where("account_id=? AND facility_id=?", id, p.FacilityID).Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		failure(w, e)
		return
	}
	if e = receiptBindingAudit(r, s.db, p, "finance.cash_bank_receipt.history", id); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
func (s *Service) bindCashBankReceipt(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	accountID, settlementID := r.PathValue("id"), r.PathValue("settlement_id")
	var in struct {
		RequestKey  string `json:"request_key"`
		EvidenceRef string `json:"evidence_ref"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.EvidenceRef = strings.TrimSpace(in.EvidenceRef)
	in.RequestKey = strings.ToLower(in.RequestKey)
	if !validCashBankPath(accountID) || !validCashBankPath(settlementID) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	if !finUUID.MatchString(in.RequestKey) || !journalText(in.EvidenceRef, 10, 1000) {
		failure(w, invalid("Kunci permintaan dan referensi bukti 10–1000 karakter wajib diisi."))
		return
	}
	payload, _ := json.Marshal([]string{strings.ToLower(accountID), strings.ToLower(settlementID), in.EvidenceRef})
	h := sha256.Sum256(payload)
	hash := hex.EncodeToString(h[:])
	var b CashBankReceiptBinding
	replay := false
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := identityapi.ValidateUser(r.Context(), tx, p.FacilityID, p.ID); e != nil {
			return e
		}
		if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", p.FacilityID+":"+p.ID+":"+in.RequestKey).Error; e != nil {
			return e
		}
		var prev cashBankBindingRequest
		e := tx.Where("facility_id=? AND actor_id=? AND request_key=?", p.FacilityID, p.ID, in.RequestKey).Take(&prev).Error
		if e == nil {
			if prev.PayloadHash != hash {
				return conflict("Kunci permintaan telah digunakan untuk data berbeda.")
			}
			replay = true
			if e = tx.Where("id=? AND facility_id=?", prev.BindingID, p.FacilityID).Take(&b).Error; e != nil {
				return e
			}
			return receiptBindingAudit(r, tx, p, "finance.cash_bank_receipt.bind_replay", b.ID)
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		var cb CashBankAccount
		if e = tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("id=? AND facility_id=?", accountID, p.FacilityID).Take(&cb).Error; e != nil {
			return e
		}
		if cb.Status != "active" || (cb.Kind != "cash" && cb.Kind != "bank") {
			return conflict("Pilih master kas atau bank yang aktif.")
		}
		if e = checkCashBankCOA(tx, p.FacilityID, cb.COAAccountID); e != nil {
			return e
		}
		var si SettlementIntent
		if e = tx.Where("id=? AND facility_id=?", settlementID, p.FacilityID).Take(&si).Error; e != nil {
			return e
		}
		if !((cb.Kind == "cash" && si.Method == "cash" && (si.Kind == "cash_receipt" || si.Kind == "deposit_receipt")) || (cb.Kind == "bank" && si.Method == "digital" && (si.Kind == "digital_receipt" || si.Kind == "deposit_receipt"))) {
			return conflict("Jenis penerimaan dan metode tidak cocok dengan kas atau bank.")
		}
		id, e := audit.NewID()
		if e != nil {
			return e
		}
		b = CashBankReceiptBinding{ID: id, FacilityID: p.FacilityID, AccountID: cb.ID, SettlementID: si.ID, Status: "active", Version: 1, EvidenceRef: in.EvidenceRef, CreatedBy: p.ID, CreatedAt: s.now()}
		if e = tx.Create(&b).Error; e != nil {
			// The database arbitrates concurrent requests and rechecks the source.
			var state interface{ SQLState() string }
			if errors.As(e, &state) {
				switch state.SQLState() {
				case "23505":
					return conflict("Penerimaan sudah memiliki ikatan aktif; perbarui daftar untuk memeriksa.")
				case "23514", "23503":
					return conflict("Kas, COA, kuitansi atau sumber penerimaan tidak lagi cocok; periksa ulang.")
				}
			}
			return e
		}
		if e = tx.Create(&cashBankBindingRequest{FacilityID: p.FacilityID, ActorID: p.ID, RequestKey: in.RequestKey, PayloadHash: hash, BindingID: b.ID}).Error; e != nil {
			return e
		}
		return receiptBindingAudit(r, tx, p, "finance.cash_bank_receipt.bound", b.ID)
	})
	if e != nil {
		failure(w, e)
		return
	}
	status := 201
	if replay {
		status = 200
	}
	respond(w, status, map[string]any{"item": b})
}
func (s *Service) cancelCashBankReceiptBinding(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	accountID, id := r.PathValue("id"), r.PathValue("binding_id")
	var in struct {
		Version int64  `json:"version"`
		Reason  string `json:"reason"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if !validCashBankPath(accountID) || !validCashBankPath(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	if !journalText(in.Reason, 10, 1000) {
		failure(w, invalid("Alasan pembatalan harus 10–1000 karakter."))
		return
	}
	var b CashBankReceiptBinding
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := identityapi.ValidateUser(r.Context(), tx, p.FacilityID, p.ID); e != nil {
			return e
		}
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=? AND account_id=?", id, p.FacilityID, accountID).Take(&b).Error; e != nil {
			return e
		}
		if b.Status != "active" || b.Version != in.Version {
			return conflict("Ikatan atau versi berubah.")
		}
		if b.CreatedBy == p.ID {
			return forbidden("Pembatalan memerlukan reviewer berbeda dari pembuat.")
		}
		now := s.now()
		b.Status = "cancelled"
		b.Version++
		b.CancelledBy = &p.ID
		b.CancelledAt = &now
		b.CancelReason = in.Reason
		if e := tx.Save(&b).Error; e != nil {
			var state interface{ SQLState() string }
			if errors.As(e, &state) && state.SQLState() == "23503" {
				return conflict("Kaitan masih digunakan pada baris rekening koran yang aktif; batalkan draft atau cabut persetujuan baris terlebih dahulu.")
			}
			return e
		}
		return receiptBindingAudit(r, tx, p, "finance.cash_bank_receipt.cancelled", b.ID)
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": b})
}
