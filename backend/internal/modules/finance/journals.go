package finance

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Journal is reviewable preparation only, never a posted GL entry.
type Journal struct {
	LedgerEntryID          *string         `json:"ledger_entry_id,omitempty" gorm:"->;-:migration"`
	ReversalID             *string         `json:"reversal_id,omitempty" gorm:"->;-:migration"`
	ID                     string          `json:"id"`
	FacilityID             string          `json:"facility_id"`
	SourceKind             string          `json:"source_kind"`
	SourceID               string          `json:"source_id"`
	PeriodID               string          `json:"period_id"`
	AccountingDate         time.Time       `json:"-" gorm:"type:date"`
	SourceRecordedAt       time.Time       `json:"source_recorded_at"`
	SourceOccurredAt       *time.Time      `json:"source_occurred_at"`
	SourceSnapshot         json.RawMessage `json:"source_snapshot" gorm:"type:jsonb"`
	PeriodSnapshot         json.RawMessage `json:"period_snapshot" gorm:"type:jsonb"`
	Lines                  json.RawMessage `json:"lines" gorm:"type:jsonb"`
	Currency               string          `json:"currency"`
	TotalDR                string          `json:"total_dr" gorm:"type:numeric(20,4)"`
	TotalCR                string          `json:"total_cr" gorm:"type:numeric(20,4)"`
	Status                 string          `json:"status"`
	Version                int64           `json:"version"`
	Reason                 string          `json:"reason"`
	EvidenceRef            string          `json:"evidence_ref"`
	CreatedBy              string          `json:"created_by"`
	LastEditedBy           string          `json:"last_edited_by"`
	SubmittedBy            *string         `json:"submitted_by"`
	ReviewedBy             *string         `json:"reviewed_by"`
	ReviewedAt             *time.Time      `json:"reviewed_at"`
	CancelledBy            *string         `json:"cancelled_by"`
	CancelledAt            *time.Time      `json:"cancelled_at"`
	CancelReason           string          `json:"cancel_reason"`
	WithdrawalRequestedBy  *string         `json:"withdrawal_requested_by"`
	WithdrawalRequestedAt  *time.Time      `json:"withdrawal_requested_at"`
	WithdrawalReason       string          `json:"withdrawal_reason"`
	WithdrawalReviewedBy   *string         `json:"withdrawal_reviewed_by"`
	WithdrawalReviewedAt   *time.Time      `json:"withdrawal_reviewed_at"`
	WithdrawalReviewReason string          `json:"withdrawal_review_reason"`
	CreatedAt              time.Time       `json:"created_at"`
	UpdatedAt              time.Time       `json:"updated_at"`
}

func (Journal) TableName() string { return "finance.journals" }
func (v Journal) MarshalJSON() ([]byte, error) {
	type alias Journal
	return json.Marshal(struct {
		alias
		AccountingDate string `json:"accounting_date"`
	}{alias: alias(v), AccountingDate: v.AccountingDate.Format("2006-01-02")})
}

type JournalHistory struct {
	ID         string          `json:"id"`
	JournalID  string          `json:"journal_id"`
	FacilityID string          `json:"facility_id"`
	Version    int64           `json:"version"`
	Action     string          `json:"action"`
	ActorID    string          `json:"actor_id"`
	Reason     string          `json:"reason"`
	Snapshot   json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	CreatedAt  time.Time       `json:"created_at"`
}

func (JournalHistory) TableName() string { return "finance.journal_history" }

type journalCreateRequest struct {
	FacilityID  string
	ActorID     string
	RequestKey  string
	PayloadHash string
	JournalID   string
	CreatedAt   time.Time
}

func (journalCreateRequest) TableName() string { return "finance.journal_create_requests" }

type journalLine struct {
	AccountID       string `json:"account_id"`
	AccountCode     string `json:"account_code"`
	AccountName     string `json:"account_name"`
	AccountCategory string `json:"account_category"`
	NormalBalance   string `json:"normal_balance"`
	AccountVersion  int64  `json:"account_version"`
	Dimension       string `json:"dimension"`
	DR              string `json:"dr"`
	CR              string `json:"cr"`
}
type journalSource struct {
	Kind        string          `json:"kind"`
	ID          string          `json:"id"`
	SourceKey   string          `json:"source_key"`
	SourceType  string          `json:"source_type"`
	SourceID    string          `json:"source_id"`
	PayloadHash string          `json:"payload_hash"`
	Status      string          `json:"status"`
	Currency    string          `json:"currency"`
	TotalDR     string          `json:"total_dr"`
	TotalCR     string          `json:"total_cr"`
	Lines       json.RawMessage `json:"lines"`
	RecordedAt  time.Time       `json:"recorded_at"`
	OccurredAt  *time.Time      `json:"occurred_at"`
}

func journalText(v string, min, max int) bool {
	n := utf8.RuneCountInString(strings.TrimSpace(v))
	return n >= min && n <= max
}
func journalAudit(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: "finance_journal", ObjectID: id, RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
}
func (s *Service) recordJournal(r *http.Request, tx *gorm.DB, p identityapi.Principal, v Journal, action, reason string) error {
	id, e := audit.NewID()
	if e != nil {
		return e
	}
	snap, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if e = tx.Create(&JournalHistory{ID: id, JournalID: v.ID, FacilityID: v.FacilityID, Version: v.Version, Action: action, ActorID: p.ID, Reason: reason, Snapshot: snap, CreatedAt: s.now()}).Error; e != nil {
		return e
	}
	return journalAudit(r, tx, p, "finance.journal."+action, v.ID)
}
func journalPeriod(tx *gorm.DB, facility, id string, date time.Time) (Period, error) {
	var period Period
	if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", facility, id).Take(&period).Error; e != nil {
		return period, e
	}
	if period.Status != "open" {
		return period, conflict("Periode akuntansi belum terbuka.")
	}
	if date.Before(period.StartDate) || date.After(period.EndDate) {
		return period, invalid("Tanggal akuntansi harus berada dalam periode yang dipilih.")
	}
	return period, nil
}
func journalLoadSource(tx *gorm.DB, facility, kind, id string) (journalSource, error) {
	out := journalSource{Kind: kind, ID: id}
	switch kind {
	case "intent":
		var v Intent
		if e := tx.Where("facility_id=? AND id=?", facility, id).Take(&v).Error; e != nil {
			return out, e
		}
		out.SourceKey = v.SourceKey
		out.SourceType = v.SourceType
		out.SourceID = v.SourceID
		out.PayloadHash = v.PayloadHash
		out.Status = v.Status
		out.Currency = v.Currency
		out.TotalDR = v.TotalDR
		out.TotalCR = v.TotalCR
		out.Lines = v.Lines
		out.RecordedAt = v.CreatedAt
	case "settlement":
		var v SettlementIntent
		if e := tx.Where("facility_id=? AND id=?", facility, id).Take(&v).Error; e != nil {
			return out, e
		}
		out.SourceKey = v.SourceKey
		out.SourceType = v.Kind
		out.SourceID = v.SourceID
		out.PayloadHash = v.PayloadHash
		out.Status = v.Status
		out.Currency = v.Currency
		out.TotalDR = v.TotalDR
		out.TotalCR = v.TotalCR
		out.Lines = v.Lines
		out.RecordedAt = v.CreatedAt
		out.OccurredAt = &v.OccurredAt
	default:
		return out, invalid("Jenis sumber jurnal tidak valid.")
	}
	if out.Status != "native_pending" || out.Currency != "IDR" {
		return out, conflict("Sumber intent belum tersedia untuk jurnal draft.")
	}
	return out, nil
}
func journalSourceLines(src journalSource) ([]Line, error) {
	var input []Line
	if len(src.Lines) > 65536 || json.Unmarshal(src.Lines, &input) != nil || len(input) == 0 || len(input) > 100 {
		return nil, conflict("Baris sumber Finance tidak valid.")
	}
	expectedDR, e := decimal.Parse(src.TotalDR)
	if e != nil {
		return nil, conflict("Debit sumber tidak valid.")
	}
	expectedCR, e := decimal.Parse(src.TotalCR)
	if e != nil {
		return nil, conflict("Kredit sumber tidak valid.")
	}
	if expectedDR.Sign() <= 0 || expectedDR.Cmp(expectedCR) != 0 {
		return nil, invalid("Sumber jurnal harus bernilai positif dan seimbang.")
	}
	sumDR, sumCR := decimal.MustParse("0"), decimal.MustParse("0")
	result := make([]Line, 0, len(input))
	for _, line := range input {
		dr, e := decimal.Parse(line.DR)
		if e != nil {
			return nil, conflict("Debit baris sumber tidak valid.")
		}
		cr, e := decimal.Parse(line.CR)
		if e != nil {
			return nil, conflict("Kredit baris sumber tidak valid.")
		}
		if dr.Sign() < 0 || cr.Sign() < 0 || (dr.Sign() > 0 && cr.Sign() > 0) || !accountCode.MatchString(line.AccountCode) {
			return nil, conflict("Baris sumber Finance tidak valid.")
		}
		sumDR, e = sumDR.Add(dr)
		if e != nil {
			return nil, conflict("Total debit melampaui batas.")
		}
		sumCR, e = sumCR.Add(cr)
		if e != nil {
			return nil, conflict("Total kredit melampaui batas.")
		}
		if dr.IsZero() && cr.IsZero() {
			continue
		}
		line.DR = dr.String()
		line.CR = cr.String()
		result = append(result, line)
	}
	if sumDR.Cmp(expectedDR) != 0 || sumCR.Cmp(expectedCR) != 0 || len(result) == 0 {
		return nil, conflict("Baris sumber tidak sesuai total seimbang.")
	}
	return result, nil
}
func journalSnapshotLines(tx *gorm.DB, facility string, src journalSource) ([]journalLine, error) {
	raw, e := journalSourceLines(src)
	if e != nil {
		return nil, e
	}
	codes := make([]string, 0, len(raw))
	seen := map[string]bool{}
	for _, v := range raw {
		k := strings.ToLower(v.AccountCode)
		if !seen[k] {
			seen[k] = true
			codes = append(codes, k)
		}
	}
	sort.Strings(codes)
	var accounts []Account
	if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND lower(code) IN ?", facility, codes).Order("lower(code),id").Find(&accounts).Error; e != nil {
		return nil, e
	}
	byCode := map[string]Account{}
	for _, a := range accounts {
		byCode[strings.ToLower(a.Code)] = a
	}
	lines := make([]journalLine, 0, len(raw))
	for _, v := range raw {
		a, ok := byCode[strings.ToLower(v.AccountCode)]
		if !ok || a.Status != "active" {
			return nil, conflict("Akun COA sumber belum ada atau tidak aktif; periksa mapping dan COA.")
		}
		if issue := accountDimensionIssue(v.Dimension, a.Category, a.NormalBalance); issue != "" {
			return nil, conflict("Akun " + a.Code + ". " + issue)
		}
		lines = append(lines, journalLine{AccountID: a.ID, AccountCode: a.Code, AccountName: a.Name, AccountCategory: a.Category, NormalBalance: a.NormalBalance, AccountVersion: a.Version, Dimension: v.Dimension, DR: v.DR, CR: v.CR})
	}
	return lines, nil
}
func journalValidateCurrent(tx *gorm.DB, v Journal) error {
	if _, e := journalPeriod(tx, v.FacilityID, v.PeriodID, v.AccountingDate); e != nil {
		return e
	}
	src, e := journalLoadSource(tx, v.FacilityID, v.SourceKind, v.SourceID)
	if e != nil {
		return e
	}
	var old journalSource
	if json.Unmarshal(v.SourceSnapshot, &old) != nil {
		return conflict("Snapshot sumber jurnal tidak valid.")
	}
	a, e := digest(old)
	if e != nil {
		return e
	}
	b, e := digest(src)
	if e != nil {
		return e
	}
	if a != b {
		return conflict("Sumber jurnal berubah; tinjau ulang.")
	}
	fresh, e := journalSnapshotLines(tx, v.FacilityID, src)
	if e != nil {
		return e
	}
	var oldLines []journalLine
	if json.Unmarshal(v.Lines, &oldLines) != nil {
		return conflict("Snapshot akun jurnal tidak valid.")
	}
	a, e = digest(oldLines)
	if e != nil {
		return e
	}
	b, e = digest(fresh)
	if e != nil {
		return e
	}
	if a != b {
		return conflict("Akun COA sumber berubah; tinjau ulang.")
	}
	return nil
}

// Keep review status immutable and expose posted/reversed evidence separately.
func journalWithPosting(db *gorm.DB) *gorm.DB {
	return db.Model(&Journal{}).Select(`finance.journals.*,
 (SELECT e.id FROM finance.native_ledger_entries e WHERE e.facility_id=finance.journals.facility_id AND e.journal_id=finance.journals.id) AS ledger_entry_id,
 (SELECT r.id FROM finance.native_ledger_entries e JOIN finance.native_ledger_reversals r ON r.original_entry_id=e.id AND r.facility_id=e.facility_id WHERE e.facility_id=finance.journals.facility_id AND e.journal_id=finance.journals.id) AS reversal_id`)
}
func (s *Service) listJournals(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	limit, offset, e := page(r)
	if e != nil {
		failure(w, e)
		return
	}
	q := journalWithPosting(s.db.WithContext(r.Context())).Where("facility_id=?", p.FacilityID)
	if st := r.URL.Query().Get("status"); st != "" {
		if st != "draft" && st != "submitted" && st != "approved" && st != "cancelled" && st != "withdraw_pending" && st != "withdrawn" {
			failure(w, invalid("Status jurnal tidak valid."))
			return
		}
		q = q.Where("status=?", st)
	}
	if kind := r.URL.Query().Get("source_kind"); kind != "" {
		if kind != "intent" && kind != "settlement" {
			failure(w, invalid("Jenis sumber jurnal tidak valid."))
			return
		}
		q = q.Where("source_kind=?", kind)
	}
	if id := r.URL.Query().Get("source_id"); id != "" {
		if !finUUID.MatchString(id) {
			failure(w, invalid("ID sumber tidak valid."))
			return
		}
		q = q.Where("source_id=?", id)
	}
	rows := []Journal{}
	if e = q.Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		failure(w, e)
		return
	}
	if e = journalAudit(r, s.db, p, "finance.journals.read", ""); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}
func (s *Service) getJournal(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var v Journal
	if e := journalWithPosting(s.db.WithContext(r.Context())).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
		failure(w, e)
		return
	}
	if e := journalAudit(r, s.db, p, "finance.journal.read", v.ID); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": v})
}
func (s *Service) listJournalHistory(w http.ResponseWriter, r *http.Request) {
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
	var v Journal
	if e = s.db.WithContext(r.Context()).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
		failure(w, e)
		return
	}
	rows := []JournalHistory{}
	if e = s.db.WithContext(r.Context()).Where("facility_id=? AND journal_id=?", p.FacilityID, id).Order("version DESC").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		failure(w, e)
		return
	}
	if e = journalAudit(r, s.db, p, "finance.journal.history.read", v.ID); e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset})
}

type journalCreateInput struct {
	SourceKind     string `json:"source_kind"`
	SourceID       string `json:"source_id"`
	PeriodID       string `json:"period_id"`
	AccountingDate string `json:"accounting_date"`
	Reason         string `json:"reason"`
	EvidenceRef    string `json:"evidence_ref"`
	IdempotencyKey string `json:"idempotency_key"`
}

func (s *Service) createJournal(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in journalCreateInput
	if !decode(w, r, &in) {
		return
	}
	in.SourceID = strings.ToLower(in.SourceID)
	in.PeriodID = strings.ToLower(in.PeriodID)
	in.IdempotencyKey = strings.ToLower(in.IdempotencyKey)
	in.Reason = strings.TrimSpace(in.Reason)
	in.EvidenceRef = strings.TrimSpace(in.EvidenceRef)
	date, e := parseCivilDate(in.AccountingDate)
	if e != nil {
		failure(w, e)
		return
	}
	if (in.SourceKind != "intent" && in.SourceKind != "settlement") || !finUUID.MatchString(in.SourceID) || !finUUID.MatchString(in.PeriodID) || !finUUID.MatchString(in.IdempotencyKey) || !journalText(in.Reason, 10, 1000) || !journalText(in.EvidenceRef, 3, 500) {
		failure(w, invalid("Sumber, periode, kunci, alasan dan bukti jurnal harus valid."))
		return
	}
	hash, e := digest(in)
	if e != nil {
		failure(w, e)
		return
	}
	var v Journal
	created := false
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		// Serialize create and period cancellation, including idempotent retries.
		var period Period
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, in.PeriodID).Take(&period).Error; err != nil {
			return err
		}
		var prior journalCreateRequest
		err := tx.Where("facility_id=? AND actor_id=? AND request_key=?", p.FacilityID, p.ID, in.IdempotencyKey).Take(&prior).Error
		if err == nil {
			if prior.PayloadHash != hash {
				return conflict("Kunci jurnal telah digunakan untuk isi lain.")
			}
			return tx.Where("facility_id=? AND id=?", p.FacilityID, prior.JournalID).Take(&v).Error
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if period.Status != "open" {
			return conflict("Periode akuntansi belum terbuka.")
		}
		if date.Before(period.StartDate) || date.After(period.EndDate) {
			return invalid("Tanggal akuntansi harus berada dalam periode yang dipilih.")
		}
		src, err := journalLoadSource(tx, p.FacilityID, in.SourceKind, in.SourceID)
		if err != nil {
			return err
		}
		lines, err := journalSnapshotLines(tx, p.FacilityID, src)
		if err != nil {
			return err
		}
		srcJSON, err := json.Marshal(src)
		if err != nil {
			return err
		}
		periodJSON, err := json.Marshal(period)
		if err != nil {
			return err
		}
		lineJSON, err := json.Marshal(lines)
		if err != nil {
			return err
		}
		id, err := audit.NewID()
		if err != nil {
			return err
		}
		now := s.now()
		v = Journal{ID: id, FacilityID: p.FacilityID, SourceKind: in.SourceKind, SourceID: in.SourceID, PeriodID: in.PeriodID, AccountingDate: date, SourceRecordedAt: src.RecordedAt, SourceOccurredAt: src.OccurredAt, SourceSnapshot: srcJSON, PeriodSnapshot: periodJSON, Lines: lineJSON, Currency: src.Currency, TotalDR: src.TotalDR, TotalCR: src.TotalCR, Status: "draft", Version: 1, Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedBy: p.ID, LastEditedBy: p.ID, CreatedAt: now, UpdatedAt: now}
		if err = tx.Create(&v).Error; err != nil {
			return err
		}
		if err = tx.Create(&journalCreateRequest{FacilityID: p.FacilityID, ActorID: p.ID, RequestKey: in.IdempotencyKey, PayloadHash: hash, JournalID: v.ID, CreatedAt: now}).Error; err != nil {
			return err
		}
		if err = s.recordJournal(r, tx, p, v, "created", ""); err != nil {
			return err
		}
		created = true
		return nil
	})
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

// Lock period before journal for all write operations. Period cancellation uses
// the same order, so a draft cannot race the period into a cancelled state.
func journalLockForWrite(tx *gorm.DB, facility, id string) (Journal, Period, error) {
	var ref Journal
	if e := tx.Select("id,period_id,facility_id").Where("facility_id=? AND id=?", facility, id).Take(&ref).Error; e != nil {
		return Journal{}, Period{}, e
	}
	var period Period
	if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", facility, ref.PeriodID).Take(&period).Error; e != nil {
		return Journal{}, Period{}, e
	}
	var current Journal
	if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", facility, id).Take(&current).Error; e != nil {
		return Journal{}, Period{}, e
	}
	if current.PeriodID != period.ID {
		return Journal{}, Period{}, conflict("Periode jurnal berubah.")
	}
	return current, period, nil
}
func (s *Service) patchJournal(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var in struct {
		Version        int64   `json:"version"`
		AccountingDate *string `json:"accounting_date"`
		Reason         *string `json:"reason"`
		EvidenceRef    *string `json:"evidence_ref"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.AccountingDate == nil && in.Reason == nil && in.EvidenceRef == nil {
		failure(w, invalid("Isi perubahan jurnal."))
		return
	}
	var v Journal
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var period Period
		var err error
		v, period, err = journalLockForWrite(tx, p.FacilityID, id)
		if err != nil {
			return err
		}
		if v.Status != "draft" || v.Version != in.Version {
			return conflict("Jurnal bukan draft atau versinya berubah.")
		}
		if in.AccountingDate != nil {
			date, err := parseCivilDate(*in.AccountingDate)
			if err != nil {
				return err
			}
			v.AccountingDate = date
		}
		if period.Status != "open" {
			return conflict("Periode akuntansi belum terbuka.")
		}
		if v.AccountingDate.Before(period.StartDate) || v.AccountingDate.After(period.EndDate) {
			return invalid("Tanggal akuntansi harus berada dalam periode yang dipilih.")
		}
		if in.Reason != nil {
			v.Reason = strings.TrimSpace(*in.Reason)
		}
		if in.EvidenceRef != nil {
			v.EvidenceRef = strings.TrimSpace(*in.EvidenceRef)
		}
		if !journalText(v.Reason, 10, 1000) || !journalText(v.EvidenceRef, 3, 500) {
			return invalid("Alasan dan bukti jurnal harus valid.")
		}
		v.Version++
		v.LastEditedBy = p.ID
		v.UpdatedAt = s.now()
		if err = tx.Save(&v).Error; err != nil {
			return err
		}
		return s.recordJournal(r, tx, p, v, "updated", "")
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": v})
}
func (s *Service) journalAction(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		id := r.PathValue("id")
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
		var v Journal
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			var err error
			v, _, err = journalLockForWrite(tx, p.FacilityID, id)
			if err != nil {
				return err
			}
			if v.Version != in.Version {
				return conflict("Versi jurnal berubah.")
			}
			now := s.now()
			independent := v.CreatedBy != p.ID && v.LastEditedBy != p.ID && (v.SubmittedBy == nil || *v.SubmittedBy != p.ID)
			switch action {
			case "submit":
				if v.Status != "draft" {
					return conflict("Jurnal harus draft.")
				}
				if in.Reason != "" {
					return invalid("Alasan tidak digunakan pada pengajuan.")
				}
				if err = journalValidateCurrent(tx, v); err != nil {
					return err
				}
				v.Status = "submitted"
				v.SubmittedBy = &p.ID
			case "approve":
				if v.Status != "submitted" {
					return conflict("Jurnal belum diajukan.")
				}
				if !independent {
					return forbidden("Reviewer harus berbeda dari pembuat, editor dan pengaju.")
				}
				if in.Reason != "" {
					return invalid("Alasan tidak digunakan pada persetujuan.")
				}
				if err = journalValidateCurrent(tx, v); err != nil {
					return err
				}
				v.Status = "approved"
				v.ReviewedBy = &p.ID
				v.ReviewedAt = &now
			case "return":
				if v.Status != "submitted" {
					return conflict("Jurnal belum diajukan.")
				}
				if !independent {
					return forbidden("Reviewer harus berbeda dari pembuat, editor dan pengaju.")
				}
				in.Reason = strings.TrimSpace(in.Reason)
				if !journalText(in.Reason, 10, 1000) {
					return invalid("Alasan pengembalian harus 10–1000 karakter.")
				}
				v.Status = "draft"
				v.SubmittedBy = nil
			case "cancel":
				if v.Status != "draft" {
					return conflict("Hanya jurnal draft yang dapat dibatalkan.")
				}
				in.Reason = strings.TrimSpace(in.Reason)
				if !journalText(in.Reason, 10, 1000) {
					return invalid("Alasan pembatalan harus 10–1000 karakter.")
				}
				v.Status = "cancelled"
				v.CancelledBy = &p.ID
				v.CancelledAt = &now
				v.CancelReason = in.Reason
			case "withdraw-request":
				if v.Status != "approved" {
					return conflict("Hanya jurnal yang telah disetujui dapat diusulkan untuk ditarik.")
				}
				var ledgerCount int64
				if err = tx.Table("finance.native_ledger_entries").Where("facility_id = ? AND journal_id = ?", p.FacilityID, v.ID).Count(&ledgerCount).Error; err != nil {
					return err
				}
				if ledgerCount > 0 {
					return conflict("Jurnal memiliki catatan buku besar; penarikan persiapan tidak tersedia.")
				}
				in.Reason = strings.TrimSpace(in.Reason)
				if !journalText(in.Reason, 10, 1000) {
					return invalid("Alasan penarikan harus 10–1000 karakter.")
				}
				v.Status = "withdraw_pending"
				v.WithdrawalRequestedBy = &p.ID
				v.WithdrawalRequestedAt = &now
				v.WithdrawalReason = in.Reason
			case "withdraw-approve", "withdraw-reject":
				if v.Status != "withdraw_pending" {
					return conflict("Tidak ada usulan penarikan yang menunggu pemeriksaan.")
				}
				if v.WithdrawalRequestedBy == nil || *v.WithdrawalRequestedBy == p.ID {
					return forbidden("Reviewer penarikan harus berbeda dari pengusul.")
				}
				in.Reason = strings.TrimSpace(in.Reason)
				if !journalText(in.Reason, 10, 1000) {
					return invalid("Alasan pemeriksaan harus 10–1000 karakter.")
				}
				if action == "withdraw-approve" {
					v.Status = "withdrawn"
					v.WithdrawalReviewedBy = &p.ID
					v.WithdrawalReviewedAt = &now
					v.WithdrawalReviewReason = in.Reason
				} else {
					v.Status = "approved"
					v.WithdrawalRequestedBy = nil
					v.WithdrawalRequestedAt = nil
					v.WithdrawalReason = ""
					v.WithdrawalReviewedBy = nil
					v.WithdrawalReviewedAt = nil
					v.WithdrawalReviewReason = ""
				}
			default:
				return invalid("Tindakan jurnal tidak dikenal.")
			}
			v.Version++
			v.UpdatedAt = now
			if err = tx.Save(&v).Error; err != nil {
				return err
			}
			return s.recordJournal(r, tx, p, v, strings.ReplaceAll(action, "-", "_"), in.Reason)
		}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if e != nil {
			failure(w, e)
			return
		}
		respond(w, 200, map[string]any{"item": v})
	}
}
