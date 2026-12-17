package finance

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type BankStatementGroup struct {
	ID             string     `json:"id"`
	FacilityID     string     `json:"facility_id"`
	AccountID      string     `json:"account_id"`
	StatementID    string     `json:"statement_id"`
	BindingKind    string     `json:"binding_kind"`
	FeeAmount      string     `json:"fee_amount"`
	FeeAccountID   *string    `json:"fee_account_id"`
	FeeAccountCode string     `json:"fee_account_code"`
	FeeEvidenceRef string     `json:"fee_evidence_ref"`
	Status         string     `json:"status"`
	Version        int64      `json:"version"`
	CreatedBy      string     `json:"created_by"`
	LastEditedBy   string     `json:"last_edited_by"`
	SubmittedBy    *string    `json:"submitted_by"`
	ReviewedBy     *string    `json:"reviewed_by"`
	ReviewedAt     *time.Time `json:"reviewed_at"`
	VoidedBy       *string    `json:"voided_by"`
	VoidedAt       *time.Time `json:"voided_at"`
	DecisionReason string     `json:"decision_reason"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func (BankStatementGroup) TableName() string { return "finance.bank_statement_groups" }

type bankGroupMember struct {
	GroupID          string     `json:"group_id"`
	FacilityID       string     `json:"-"`
	AccountID        string     `json:"-"`
	BindingKind      string     `json:"binding_kind"`
	BindingID        string     `json:"binding_id"`
	ReceiptBindingID *string    `json:"-"`
	RefundBindingID  *string    `json:"-"`
	Amount           string     `json:"amount"`
	ReleasedAt       *time.Time `json:"released_at"`
}

func (bankGroupMember) TableName() string { return "finance.bank_statement_group_members" }

type bankGroupRequest struct {
	FacilityID  string
	ActorID     string
	RequestKey  string
	PayloadHash string
	GroupID     string
}

func (bankGroupRequest) TableName() string { return "finance.bank_statement_group_requests" }

type bankGroupHistory struct {
	ID         string          `json:"id"`
	GroupID    string          `json:"group_id"`
	FacilityID string          `json:"-"`
	Version    int64           `json:"version"`
	Action     string          `json:"action"`
	ActorID    string          `json:"actor_id"`
	Reason     string          `json:"reason"`
	Snapshot   json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	CreatedAt  time.Time       `json:"created_at"`
}

func (bankGroupHistory) TableName() string { return "finance.bank_statement_group_history" }
func groupIDs(r *http.Request) (string, string, string) {
	return r.PathValue("id"), r.PathValue("line_id"), r.PathValue("group_id")
}
func groupAudit(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "finance.bank_statement_group." + action, ObjectType: "finance_bank_statement_group", ObjectID: id, RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
}
func (s *Service) groupHistory(r *http.Request, tx *gorm.DB, p identityapi.Principal, g BankStatementGroup, action, reason string) error {
	id, e := audit.NewID()
	if e != nil {
		return e
	}
	data, e := json.Marshal(g)
	if e != nil {
		return e
	}
	if e = tx.Create(&bankGroupHistory{ID: id, GroupID: g.ID, FacilityID: g.FacilityID, Version: g.Version, Action: action, ActorID: p.ID, Reason: reason, Snapshot: data, CreatedAt: s.now()}).Error; e != nil {
		return e
	}
	return groupAudit(r, tx, p, action, g.ID)
}
func groupSourceAmount(tx *gorm.DB, facility, account, kind, binding string) (string, error) {
	var row struct{ Amount string }
	q := "SELECT si.amount::text AS amount FROM finance.cash_bank_receipt_bindings b JOIN finance.settlement_intents si ON si.id=b.settlement_id AND si.facility_id=b.facility_id WHERE b.facility_id=? AND b.account_id=? AND b.id=? AND b.status='active'"
	if kind == "refund" {
		q = "SELECT si.amount::text AS amount FROM finance.cash_bank_refund_bindings b JOIN finance.settlement_intents si ON si.id=b.settlement_id AND si.facility_id=b.facility_id WHERE b.facility_id=? AND b.account_id=? AND b.id=? AND b.status='active'"
	}
	if e := tx.Raw(q, facility, account, binding).Scan(&row).Error; e != nil {
		return "", e
	}
	if row.Amount == "" {
		return "", conflict("Kaitan sumber tidak aktif atau tidak ditemukan.")
	}
	return row.Amount, nil
}
func validGroup(tx *gorm.DB, id string) error {
	var ok bool
	if e := tx.Raw("SELECT finance.bank_statement_group_valid(?)", id).Scan(&ok).Error; e != nil {
		return e
	}
	if !ok {
		return conflict("Jumlah grup dan bukti atau sumber tidak cocok.")
	}
	return nil
}
func (s *Service) createBankStatementGroup(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	account, line, _ := groupIDs(r)
	var in struct {
		BindingKind    string   `json:"binding_kind"`
		BindingIDs     []string `json:"binding_ids"`
		RequestKey     string   `json:"request_key"`
		FeeAmount      string   `json:"fee_amount"`
		FeeAccountID   string   `json:"fee_account_id"`
		FeeEvidenceRef string   `json:"fee_evidence_ref"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.RequestKey = strings.ToLower(in.RequestKey)
	if !finUUID.MatchString(account) || !finUUID.MatchString(line) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	if !finUUID.MatchString(in.RequestKey) || (in.BindingKind != "receipt" && in.BindingKind != "refund") || len(in.BindingIDs) < 2 || len(in.BindingIDs) > 50 {
		failure(w, invalid("Pilih 2–50 sumber sejenis dan kunci permintaan yang valid."))
		return
	}
	for i := range in.BindingIDs {
		in.BindingIDs[i] = strings.ToLower(in.BindingIDs[i])
		if !finUUID.MatchString(in.BindingIDs[i]) {
			failure(w, invalid("ID sumber tidak valid."))
			return
		}
	}
	sort.Strings(in.BindingIDs)
	for i := 1; i < len(in.BindingIDs); i++ {
		if in.BindingIDs[i] == in.BindingIDs[i-1] {
			failure(w, invalid("Sumber tidak boleh berulang."))
			return
		}
	}
	in.FeeAmount = strings.TrimSpace(in.FeeAmount)
	in.FeeAccountID = strings.ToLower(strings.TrimSpace(in.FeeAccountID))
	in.FeeEvidenceRef = strings.TrimSpace(in.FeeEvidenceRef)
	if in.FeeAmount == "" {
		in.FeeAmount = "0"
	}
	if !statementAmountPattern.MatchString(in.FeeAmount) {
		failure(w, invalid("Nominal biaya tidak valid."))
		return
	}
	parts := strings.Split(in.FeeAmount, ".")
	frac := ""
	if len(parts) == 2 {
		frac = parts[1]
	}
	in.FeeAmount = parts[0] + "." + frac + strings.Repeat("0", 4-len(frac))
	hasFee := in.FeeAmount != "0.0000"
	if hasFee {
		if in.BindingKind != "receipt" || !finUUID.MatchString(in.FeeAccountID) || !journalText(in.FeeEvidenceRef, 10, 1000) {
			failure(w, invalid("Biaya hanya untuk penerimaan dan memerlukan akun biaya serta bukti 10–1000 karakter."))
			return
		}
	} else if in.FeeAccountID != "" || in.FeeEvidenceRef != "" {
		failure(w, invalid("Akun dan bukti biaya hanya digunakan jika biaya lebih besar dari nol."))
		return
	}
	requestPayload := []any{strings.ToLower(account), strings.ToLower(line), in.BindingKind, in.BindingIDs}
	if hasFee {
		requestPayload = append(requestPayload, in.FeeAmount, in.FeeAccountID, in.FeeEvidenceRef)
	}
	payload, _ := json.Marshal(requestPayload)
	h := sha256.Sum256(payload)
	hash := hex.EncodeToString(h[:])
	var g BankStatementGroup
	replay := false
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := identityapi.ValidateUser(r.Context(), tx, p.FacilityID, p.ID); e != nil {
			return e
		}
		if e := tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", p.FacilityID+":"+p.ID+":"+in.RequestKey).Error; e != nil {
			return e
		}
		var prev bankGroupRequest
		e := tx.Where("facility_id=? AND actor_id=? AND request_key=?", p.FacilityID, p.ID, in.RequestKey).Take(&prev).Error
		if e == nil {
			if prev.PayloadHash != hash {
				return conflict("Kunci permintaan dipakai untuk data berbeda.")
			}
			if e = tx.Where("id=? AND account_id=? AND statement_id=? AND facility_id=?", prev.GroupID, account, line, p.FacilityID).Take(&g).Error; e != nil {
				return e
			}
			replay = true
			return groupAudit(r, tx, p, "create_replay", g.ID)
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		if _, e = statementBank(tx, p.FacilityID, account); e != nil {
			return e
		}
		var v BankStatementLine
		if e = tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("id=? AND account_id=? AND facility_id=?", line, account, p.FacilityID).Take(&v).Error; e != nil {
			return e
		}
		if v.Status != "approved" || v.BindingKind != "none" || (in.BindingKind == "receipt" && v.Direction != "in") || (in.BindingKind == "refund" && v.Direction != "out") {
			return conflict("Bukti harus disetujui, belum dicocokkan dan arahnya sesuai.")
		}
		id, e := audit.NewID()
		if e != nil {
			return e
		}
		now := s.now()
		g = BankStatementGroup{ID: id, FacilityID: p.FacilityID, AccountID: account, StatementID: line, BindingKind: in.BindingKind, FeeAmount: in.FeeAmount, Status: "draft", Version: 1, CreatedBy: p.ID, LastEditedBy: p.ID, CreatedAt: now, UpdatedAt: now}
		if hasFee {
			var fee Account
			if e := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("id=? AND facility_id=?", in.FeeAccountID, p.FacilityID).Take(&fee).Error; e != nil {
				if errors.Is(e, gorm.ErrRecordNotFound) {
					return invalid("Akun biaya tidak ditemukan di fasilitas ini.")
				}
				return e
			}
			if fee.Status != "active" || fee.Category != "expense" || fee.NormalBalance != "debit" {
				return conflict("Akun biaya harus aktif, jenis beban dan saldo normal debit.")
			}
			g.FeeAccountID = &fee.ID
			g.FeeAccountCode = fee.Code
			g.FeeEvidenceRef = in.FeeEvidenceRef
		}
		if e = tx.Create(&g).Error; e != nil {
			return e
		}
		for _, bid := range in.BindingIDs {
			amount, e := groupSourceAmount(tx, p.FacilityID, account, in.BindingKind, bid)
			if e != nil {
				return e
			}
			m := bankGroupMember{GroupID: g.ID, FacilityID: p.FacilityID, AccountID: account, BindingKind: in.BindingKind, BindingID: bid, Amount: amount}
			if in.BindingKind == "receipt" {
				m.ReceiptBindingID = &bid
			} else {
				m.RefundBindingID = &bid
			}
			if e = tx.Create(&m).Error; e != nil {
				return e
			}
		}
		if e = validGroup(tx, g.ID); e != nil {
			return e
		}
		if e = tx.Create(&bankGroupRequest{FacilityID: p.FacilityID, ActorID: p.ID, RequestKey: in.RequestKey, PayloadHash: hash, GroupID: g.ID}).Error; e != nil {
			return e
		}
		return s.groupHistory(r, tx, p, g, "created", "")
	})
	if e != nil {
		failure(w, e)
		return
	}
	code := 201
	if replay {
		code = 200
	}
	respond(w, code, map[string]any{"item": g})
}
func (s *Service) listBankStatementGroups(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	account, line, _ := groupIDs(r)
	limit, offset, e := page(r)
	if e != nil {
		failure(w, e)
		return
	}
	if !finUUID.MatchString(account) || !finUUID.MatchString(line) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var v BankStatementLine
	if e = s.db.WithContext(r.Context()).Where("id=? AND account_id=? AND facility_id=?", line, account, p.FacilityID).Take(&v).Error; e != nil {
		failure(w, e)
		return
	}
	rows := []BankStatementGroup{}
	if e = s.db.WithContext(r.Context()).Where("statement_id=? AND account_id=? AND facility_id=?", line, account, p.FacilityID).Order("created_at DESC,id DESC").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		failure(w, e)
		return
	}
	if e = groupAudit(r, s.db, p, "list", line); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
func (s *Service) getBankStatementGroup(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	account, line, id := groupIDs(r)
	if !finUUID.MatchString(account) || !finUUID.MatchString(line) || !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var g BankStatementGroup
	if e := s.db.WithContext(r.Context()).Where("id=? AND statement_id=? AND account_id=? AND facility_id=?", id, line, account, p.FacilityID).Take(&g).Error; e != nil {
		failure(w, e)
		return
	}
	members := []bankGroupMember{}
	if e := s.db.WithContext(r.Context()).Where("group_id=? AND facility_id=?", id, p.FacilityID).Order("binding_id").Find(&members).Error; e != nil {
		failure(w, e)
		return
	}
	var fee *bankGroupFeeSource
	if g.FeeAccountID != nil && (g.Status == "approved" || g.Status == "voided") {
		var e error
		fee, e = groupFeeSource(s.db.WithContext(r.Context()), p.FacilityID, id)
		if e != nil {
			failure(w, e)
			return
		}
	}
	if e := groupAudit(r, s.db, p, "read", id); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": g, "members": members, "fee_source": fee})
}
func (s *Service) listBankGroupHistory(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	account, line, id := groupIDs(r)
	limit, offset, e := page(r)
	if e != nil {
		failure(w, e)
		return
	}
	if !finUUID.MatchString(account) || !finUUID.MatchString(line) || !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var g BankStatementGroup
	if e = s.db.WithContext(r.Context()).Where("id=? AND statement_id=? AND account_id=? AND facility_id=?", id, line, account, p.FacilityID).Take(&g).Error; e != nil {
		failure(w, e)
		return
	}
	rows := []bankGroupHistory{}
	if e = s.db.WithContext(r.Context()).Where("group_id=? AND facility_id=?", id, p.FacilityID).Order("version DESC").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		failure(w, e)
		return
	}
	if e = groupAudit(r, s.db, p, "history", id); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
func (s *Service) bankStatementGroupAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		account, line, id := groupIDs(r)
		var in struct {
			Version int64  `json:"version"`
			Reason  string `json:"reason"`
		}
		if !decode(w, r, &in) {
			return
		}
		if !finUUID.MatchString(account) || !finUUID.MatchString(line) || !finUUID.MatchString(id) {
			failure(w, gorm.ErrRecordNotFound)
			return
		}
		in.Reason = strings.TrimSpace(in.Reason)
		var g BankStatementGroup
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := identityapi.ValidateUser(r.Context(), tx, p.FacilityID, p.ID); e != nil {
				return e
			}
			if _, e := statementBank(tx, p.FacilityID, account); e != nil {
				return e
			}
			if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND statement_id=? AND account_id=? AND facility_id=?", id, line, account, p.FacilityID).Take(&g).Error; e != nil {
				return e
			}
			if g.Version != in.Version {
				return conflict("Versi grup berubah.")
			}
			now := s.now()
			switch action {
			case "submit":
				if g.Status != "draft" || in.Reason != "" {
					return conflict("Draft diperlukan dan alasan tidak digunakan.")
				}
				if e := validGroup(tx, g.ID); e != nil {
					return e
				}
				g.Status = "submitted"
				g.SubmittedBy = &p.ID
			case "approve", "return":
				if g.Status != "submitted" {
					return conflict("Grup belum diajukan.")
				}
				if g.CreatedBy == p.ID || g.LastEditedBy == p.ID || (g.SubmittedBy != nil && *g.SubmittedBy == p.ID) {
					return forbidden("Reviewer harus berbeda dari pembuat dan pengaju.")
				}
				if action == "approve" {
					if in.Reason != "" {
						return invalid("Alasan tidak digunakan.")
					}
					if e := validGroup(tx, g.ID); e != nil {
						return e
					}
					g.Status = "approved"
					g.ReviewedBy = &p.ID
					g.ReviewedAt = &now
				} else {
					if !journalText(in.Reason, 10, 1000) {
						return invalid("Alasan pengembalian harus 10–1000 karakter.")
					}
					g.Status = "draft"
					g.SubmittedBy = nil
				}
			case "cancel":
				if g.Status != "draft" {
					return conflict("Hanya draft dapat dibatalkan.")
				}
				if !journalText(in.Reason, 10, 1000) {
					return invalid("Alasan pembatalan harus 10–1000 karakter.")
				}
				g.Status = "cancelled"
				g.DecisionReason = in.Reason
			case "void":
				if g.Status != "approved" {
					return conflict("Hanya grup disetujui dapat dicabut.")
				}
				if g.CreatedBy == p.ID || g.LastEditedBy == p.ID || (g.SubmittedBy != nil && *g.SubmittedBy == p.ID) || (g.ReviewedBy != nil && *g.ReviewedBy == p.ID) {
					return forbidden("Pencabutan memerlukan reviewer independen.")
				}
				if !journalText(in.Reason, 10, 1000) {
					return invalid("Alasan pencabutan harus 10–1000 karakter.")
				}
				g.Status = "voided"
				g.VoidedBy = &p.ID
				g.VoidedAt = &now
				g.DecisionReason = in.Reason
			default:
				return invalid("Tindakan tidak dikenal.")
			}
			g.Version++
			g.UpdatedAt = now
			if e := tx.Save(&g).Error; e != nil {
				return e
			}
			return s.groupHistory(r, tx, p, g, action, in.Reason)
		})
		if e != nil {
			failure(w, e)
			return
		}
		respond(w, 200, map[string]any{"item": g})
	}
}
