package finance

import (
	"database/sql"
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

// ReversalProposal records review of a possible reversal, never its execution.
type ReversalProposal struct {
	ID             string          `json:"id"`
	FacilityID     string          `json:"facility_id"`
	EntryID        string          `json:"entry_id"`
	PeriodID       string          `json:"period_id"`
	AccountingDate time.Time       `json:"-" gorm:"type:date"`
	Reason         string          `json:"reason"`
	EvidenceRef    string          `json:"evidence_ref"`
	Status         string          `json:"status"`
	Version        int64           `json:"version"`
	EntrySnapshot  json.RawMessage `json:"entry_snapshot" gorm:"type:jsonb"`
	PeriodSnapshot json.RawMessage `json:"period_snapshot" gorm:"type:jsonb"`
	CreatedBy      string          `json:"created_by"`
	LastEditedBy   string          `json:"last_edited_by"`
	SubmittedBy    *string         `json:"submitted_by"`
	ReviewedBy     *string         `json:"reviewed_by"`
	ReviewedAt     *time.Time      `json:"reviewed_at"`
	CancelledBy    *string         `json:"cancelled_by"`
	CancelledAt    *time.Time      `json:"cancelled_at"`
	CancelReason   string          `json:"cancel_reason"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

func (ReversalProposal) TableName() string { return "finance.reversal_proposals" }
func (v ReversalProposal) MarshalJSON() ([]byte, error) {
	type alias ReversalProposal
	return json.Marshal(struct {
		alias
		AccountingDate string `json:"accounting_date"`
	}{alias(v), v.AccountingDate.Format("2006-01-02")})
}

type reversalProposalHistory struct {
	ID         string          `json:"id"`
	ProposalID string          `json:"proposal_id"`
	FacilityID string          `json:"facility_id"`
	Version    int64           `json:"version"`
	Action     string          `json:"action"`
	ActorID    string          `json:"actor_id"`
	Reason     string          `json:"reason"`
	Snapshot   json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	CreatedAt  time.Time       `json:"created_at"`
}

func (reversalProposalHistory) TableName() string { return "finance.reversal_proposal_history" }

type reversalProposalCreateRequest struct {
	FacilityID, ActorID, RequestKey, PayloadHash, ProposalID string
	CreatedAt                                                time.Time
}

func (reversalProposalCreateRequest) TableName() string {
	return "finance.reversal_proposal_create_requests"
}
func proposalAudit(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "finance.reversal_proposal." + action, ObjectType: "finance_reversal_proposal", ObjectID: id, RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
}
func (s *Service) recordProposal(r *http.Request, tx *gorm.DB, p identityapi.Principal, v ReversalProposal, action, reason string) error {
	id, e := audit.NewID()
	if e != nil {
		return e
	}
	snapshot, e := json.Marshal(v)
	if e != nil {
		return e
	}
	h := reversalProposalHistory{ID: id, ProposalID: v.ID, FacilityID: v.FacilityID, Version: v.Version, Action: action, ActorID: p.ID, Reason: reason, Snapshot: snapshot, CreatedAt: s.now()}
	if e = tx.Create(&h).Error; e != nil {
		return e
	}
	return proposalAudit(r, tx, p, action, v.ID)
}
func proposalEntrySnapshot(e nativePostingEntry) (json.RawMessage, error) {
	return json.Marshal(struct {
		ID             string          `json:"id"`
		OwnerID        string          `json:"owner_id"`
		OwnerVersion   int64           `json:"owner_version"`
		BindingID      string          `json:"binding_id"`
		JournalID      string          `json:"journal_id"`
		SourceKind     string          `json:"source_kind"`
		SourceID       string          `json:"source_id"`
		PeriodID       string          `json:"period_id"`
		AccountingDate string          `json:"accounting_date"`
		Currency       string          `json:"currency"`
		TotalDR        string          `json:"total_dr"`
		TotalCR        string          `json:"total_cr"`
		Lines          json.RawMessage `json:"lines"`
	}{e.ID, e.OwnerID, e.OwnerVersion, e.BindingID, e.JournalID, e.SourceKind, e.SourceID, e.PeriodID, e.AccountingDate.Format("2006-01-02"), e.Currency, e.TotalDR, e.TotalCR, e.Lines})
}
func proposalOwner(tx *gorm.DB, facility string) (GLOwner, error) {
	var o GLOwner
	e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=?", facility).Take(&o).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return o, conflict("Pemilik buku besar native belum ditetapkan.")
	}
	if e != nil {
		return o, e
	}
	if o.Status != "approved" || o.Mode != "native" {
		return o, conflict("Pemilik buku besar native belum disetujui.")
	}
	return o, nil
}
func proposalEntry(tx *gorm.DB, facility, id string, owner GLOwner) (nativePostingEntry, error) {
	var e nativePostingEntry
	err := tx.Where("facility_id=? AND id=?", facility, id).Take(&e).Error
	if err != nil {
		return e, err
	}
	if e.OwnerID != owner.ID || e.OwnerVersion != owner.Version {
		return e, conflict("Pemilik entri tidak sesuai.")
	}
	var n int64
	if err = tx.Table("finance.native_ledger_reversals").Where("facility_id=? AND original_entry_id=?", facility, id).Count(&n).Error; err != nil {
		return e, err
	}
	if n != 0 {
		return e, conflict("Entri sudah memiliki pembalikan.")
	}
	var corrected bool
	if err = tx.Raw("SELECT finance.ledger_correction_conflict(?,?,?,true)", facility, e.SourceKind, e.SourceID).Scan(&corrected).Error; err != nil {
		return e, err
	}
	if corrected {
		return e, conflict("Sudah ada koreksi dari Billing. Periksa jurnal koreksi sumber agar pembalikan tidak tercatat dua kali.")
	}
	return e, nil
}
func proposalPeriod(tx *gorm.DB, facility, id string) (Period, error) {
	var p Period
	e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", facility, id).Take(&p).Error
	return p, e
}
func proposalCurrent(p Period, e nativePostingEntry, date time.Time) error {
	if p.Status != "open" {
		return conflict("Periode pembalikan belum terbuka.")
	}
	if date.Before(p.StartDate) || date.After(p.EndDate) || date.Before(e.AccountingDate) {
		return invalid("Tanggal pembalikan harus dalam periode dan tidak sebelum entri asal.")
	}
	return nil
}
func proposalAccounts(tx *gorm.DB, facility string, e nativePostingEntry) error {
	var lines []journalLine
	if json.Unmarshal(e.Lines, &lines) != nil || len(lines) == 0 || len(lines) > 100 {
		return conflict("Baris entri tidak valid.")
	}
	ids := make([]string, 0, len(lines))
	for _, l := range lines {
		if !finUUID.MatchString(l.AccountID) {
			return conflict("Akun entri tidak valid.")
		}
		ids = append(ids, l.AccountID)
	}
	var accounts []Account
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id IN ?", facility, ids).Order("lower(code),id").Find(&accounts).Error; err != nil {
		return err
	}
	active := map[string]bool{}
	for _, a := range accounts {
		active[a.ID] = a.Status == "active"
	}
	for _, id := range ids {
		if !active[id] {
			return conflict("Akun pembalikan tidak aktif; diperlukan keputusan Finance.")
		}
	}
	return nil
}
func (s *Service) listReversalProposals(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	limit, offset, e := page(r)
	if e != nil {
		failure(w, e)
		return
	}
	if r.URL.Query().Get("limit") == "" {
		limit = 20
	}
	status := r.URL.Query().Get("status")
	if status == "all" {
		status = ""
	}
	entry := strings.ToLower(r.URL.Query().Get("entry_id"))
	if status != "" && status != "draft" && status != "submitted" && status != "approved" && status != "cancelled" {
		failure(w, invalid("Status usulan tidak valid."))
		return
	}
	if entry != "" && !finUUID.MatchString(entry) {
		failure(w, invalid("ID entri tidak valid."))
		return
	}
	rows := []ReversalProposal{}
	hasMore := false
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		q := tx.Where("facility_id=?", p.FacilityID)
		if status != "" {
			q = q.Where("status=?", status)
		}
		if entry != "" {
			q = q.Where("entry_id=?", entry)
		}
		if err := q.Order("created_at DESC,id ASC").Limit(limit + 1).Offset(offset).Find(&rows).Error; err != nil {
			return err
		}
		hasMore = len(rows) > limit
		if hasMore {
			rows = rows[:limit]
		}
		return proposalAudit(r, tx, p, "list.read", p.FacilityID)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset, "has_more": hasMore})
}
func (s *Service) getReversalProposal(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := strings.ToLower(r.PathValue("id"))
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var v ReversalProposal
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; err != nil {
			return err
		}
		return proposalAudit(r, tx, p, "read", id)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": v})
}
func (s *Service) listReversalProposalHistory(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := strings.ToLower(r.PathValue("id"))
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	limit, offset, e := page(r)
	if e != nil {
		failure(w, e)
		return
	}
	rows := []reversalProposalHistory{}
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var v ReversalProposal
		if err := tx.Select("id").Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; err != nil {
			return err
		}
		if err := tx.Where("facility_id=? AND proposal_id=?", p.FacilityID, id).Order("version DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
			return err
		}
		return proposalAudit(r, tx, p, "history.read", id)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}

type proposalCreateInput struct {
	EntryID        string `json:"entry_id"`
	PeriodID       string `json:"period_id"`
	AccountingDate string `json:"accounting_date"`
	Reason         string `json:"reason"`
	EvidenceRef    string `json:"evidence_ref"`
	IdempotencyKey string `json:"idempotency_key"`
}

func (s *Service) createReversalProposal(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in proposalCreateInput
	if !decode(w, r, &in) {
		return
	}
	in.EntryID = strings.ToLower(in.EntryID)
	in.PeriodID = strings.ToLower(in.PeriodID)
	in.IdempotencyKey = strings.ToLower(in.IdempotencyKey)
	in.Reason = strings.TrimSpace(in.Reason)
	in.EvidenceRef = strings.TrimSpace(in.EvidenceRef)
	date, e := parseCivilDate(in.AccountingDate)
	if e != nil {
		failure(w, e)
		return
	}
	if !finUUID.MatchString(in.EntryID) || !finUUID.MatchString(in.PeriodID) || !finUUID.MatchString(in.IdempotencyKey) || !journalText(in.Reason, 10, 1000) || !journalText(in.EvidenceRef, 3, 500) {
		failure(w, invalid("Entri, periode, kunci, alasan dan bukti usulan harus valid."))
		return
	}
	hash, e := digest(in)
	if e != nil {
		failure(w, e)
		return
	}
	var v ReversalProposal
	created := false
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		owner, err := proposalOwner(tx, p.FacilityID)
		if err != nil {
			return err
		}
		var prior reversalProposalCreateRequest
		err = tx.Where("facility_id=? AND actor_id=? AND request_key=?", p.FacilityID, p.ID, in.IdempotencyKey).Take(&prior).Error
		if err == nil {
			if prior.PayloadHash != hash {
				return conflict("Kunci usulan telah digunakan untuk isi lain.")
			}
			if err = tx.Where("facility_id=? AND id=?", p.FacilityID, prior.ProposalID).Take(&v).Error; err != nil {
				return err
			}
			return proposalAudit(r, tx, p, "create.replay", v.ID)
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		entry, err := proposalEntry(tx, p.FacilityID, in.EntryID, owner)
		if err != nil {
			return err
		}
		period, err := proposalPeriod(tx, p.FacilityID, in.PeriodID)
		if err != nil {
			return err
		}
		if err = proposalCurrent(period, entry, date); err != nil {
			return err
		}
		snapshot, err := proposalEntrySnapshot(entry)
		if err != nil {
			return err
		}
		periodSnapshot, err := json.Marshal(period)
		if err != nil {
			return err
		}
		id, err := audit.NewID()
		if err != nil {
			return err
		}
		now := s.now()
		v = ReversalProposal{ID: id, FacilityID: p.FacilityID, EntryID: entry.ID, PeriodID: period.ID, AccountingDate: date, Reason: in.Reason, EvidenceRef: in.EvidenceRef, Status: "draft", Version: 1, EntrySnapshot: snapshot, PeriodSnapshot: periodSnapshot, CreatedBy: p.ID, LastEditedBy: p.ID, CreatedAt: now, UpdatedAt: now}
		if err = tx.Create(&v).Error; err != nil {
			return err
		}
		if err = tx.Create(&reversalProposalCreateRequest{FacilityID: p.FacilityID, ActorID: p.ID, RequestKey: in.IdempotencyKey, PayloadHash: hash, ProposalID: v.ID, CreatedAt: now}).Error; err != nil {
			return err
		}
		if err = s.recordProposal(r, tx, p, v, "created", ""); err != nil {
			return err
		}
		created = true
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		failure(w, e)
		return
	}
	status := 200
	if created {
		status = 201
	}
	respond(w, status, map[string]any{"item": v})
}

type proposalPatchInput struct {
	Version        int64   `json:"version"`
	PeriodID       *string `json:"period_id"`
	AccountingDate *string `json:"accounting_date"`
	Reason         *string `json:"reason"`
	EvidenceRef    *string `json:"evidence_ref"`
}

func (s *Service) patchReversalProposal(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := strings.ToLower(r.PathValue("id"))
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var in proposalPatchInput
	if !decode(w, r, &in) {
		return
	}
	if in.PeriodID == nil && in.AccountingDate == nil && in.Reason == nil && in.EvidenceRef == nil {
		failure(w, invalid("Isi perubahan usulan."))
		return
	}
	var v ReversalProposal
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		owner, err := proposalOwner(tx, p.FacilityID)
		if err != nil {
			return err
		}
		var ref ReversalProposal
		if err = tx.Select("id,period_id,entry_id").Where("facility_id=? AND id=?", p.FacilityID, id).Take(&ref).Error; err != nil {
			return err
		}
		target := ref.PeriodID
		if in.PeriodID != nil {
			target = strings.ToLower(*in.PeriodID)
			if !finUUID.MatchString(target) {
				return invalid("Periode tidak valid.")
			}
		}
		entry, err := proposalEntry(tx, p.FacilityID, ref.EntryID, owner)
		if err != nil {
			return err
		}
		period, err := proposalPeriod(tx, p.FacilityID, target)
		if err != nil {
			return err
		}
		if err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; err != nil {
			return err
		}
		if v.Status != "draft" || v.Version != in.Version {
			return conflict("Usulan bukan draft atau versinya berubah.")
		}
		date := v.AccountingDate
		if in.AccountingDate != nil {
			date, err = parseCivilDate(*in.AccountingDate)
			if err != nil {
				return err
			}
		}
		if err = proposalCurrent(period, entry, date); err != nil {
			return err
		}
		if in.Reason != nil {
			v.Reason = strings.TrimSpace(*in.Reason)
		}
		if in.EvidenceRef != nil {
			v.EvidenceRef = strings.TrimSpace(*in.EvidenceRef)
		}
		if !journalText(v.Reason, 10, 1000) || !journalText(v.EvidenceRef, 3, 500) {
			return invalid("Alasan dan bukti usulan tidak valid.")
		}
		v.PeriodID = period.ID
		v.AccountingDate = date
		v.PeriodSnapshot, err = json.Marshal(period)
		if err != nil {
			return err
		}
		v.Version++
		v.LastEditedBy = p.ID
		v.UpdatedAt = s.now()
		if err = tx.Save(&v).Error; err != nil {
			return err
		}
		return s.recordProposal(r, tx, p, v, "updated", "")
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": v})
}
func (s *Service) reversalProposalAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		id := strings.ToLower(r.PathValue("id"))
		if !finUUID.MatchString(id) {
			failure(w, gorm.ErrRecordNotFound)
			return
		}
		var in struct {
			Version int64  `json:"version"`
			Reason  string `json:"reason"`
		}
		if !decode(w, r, &in) {
			return
		}
		in.Reason = strings.TrimSpace(in.Reason)
		var v ReversalProposal
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			owner, err := proposalOwner(tx, p.FacilityID)
			if err != nil {
				return err
			}
			var ref ReversalProposal
			if err = tx.Select("id,period_id,entry_id").Where("facility_id=? AND id=?", p.FacilityID, id).Take(&ref).Error; err != nil {
				return err
			}
			entry, err := proposalEntry(tx, p.FacilityID, ref.EntryID, owner)
			if err != nil {
				return err
			}
			period, err := proposalPeriod(tx, p.FacilityID, ref.PeriodID)
			if err != nil {
				return err
			}
			if err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; err != nil {
				return err
			}
			if v.Version != in.Version {
				return conflict("Versi usulan berubah.")
			}
			independent := v.CreatedBy != p.ID && v.LastEditedBy != p.ID && (v.SubmittedBy == nil || *v.SubmittedBy != p.ID)
			now := s.now()
			switch action {
			case "submit":
				if v.Status != "draft" {
					return conflict("Usulan harus draft.")
				}
				if in.Reason != "" {
					return invalid("Alasan tidak digunakan pada pengajuan.")
				}
				if err = proposalCurrent(period, entry, v.AccountingDate); err != nil {
					return err
				}
				if err = proposalAccounts(tx, p.FacilityID, entry); err != nil {
					return err
				}
				v.Status = "submitted"
				v.SubmittedBy = &p.ID
			case "approve":
				if v.Status != "submitted" {
					return conflict("Usulan belum diajukan.")
				}
				if in.Reason != "" {
					return invalid("Alasan tidak digunakan pada persetujuan.")
				}
				if !independent {
					return forbidden("Reviewer harus berbeda dari pembuat, editor dan pengaju.")
				}
				if err = proposalCurrent(period, entry, v.AccountingDate); err != nil {
					return err
				}
				if err = proposalAccounts(tx, p.FacilityID, entry); err != nil {
					return err
				}
				v.Status = "approved"
				v.ReviewedBy = &p.ID
				v.ReviewedAt = &now
			case "return":
				if v.Status != "submitted" {
					return conflict("Usulan belum diajukan.")
				}
				if !independent {
					return forbidden("Reviewer harus berbeda dari pembuat, editor dan pengaju.")
				}
				if !journalText(in.Reason, 10, 1000) {
					return invalid("Alasan pengembalian harus 10–1000 karakter.")
				}
				v.Status = "draft"
				v.SubmittedBy = nil
			case "reopen":
				if v.Status != "approved" {
					return conflict("Usulan belum disetujui.")
				}
				if !journalText(in.Reason, 10, 1000) {
					return invalid("Alasan pembukaan ulang harus 10–1000 karakter.")
				}
				v.Status = "draft"
				v.SubmittedBy = nil
				v.ReviewedBy = nil
				v.ReviewedAt = nil
				v.LastEditedBy = p.ID
			case "cancel":
				if v.Status != "draft" {
					return conflict("Hanya draft dapat dibatalkan.")
				}
				if !journalText(in.Reason, 10, 1000) {
					return invalid("Alasan pembatalan harus 10–1000 karakter.")
				}
				v.Status = "cancelled"
				v.CancelledBy = &p.ID
				v.CancelledAt = &now
				v.CancelReason = in.Reason
			default:
				return invalid("Aksi usulan tidak valid.")
			}
			v.Version++
			v.UpdatedAt = now
			if err = tx.Save(&v).Error; err != nil {
				return err
			}
			return s.recordProposal(r, tx, p, v, action, in.Reason)
		}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if e != nil {
			failure(w, e)
			return
		}
		respond(w, 200, map[string]any{"item": v})
	}
}
