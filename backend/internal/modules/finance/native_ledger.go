package finance

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

// Read-only ledger foundation. No posting writer or posting endpoint exists.
type nativeLedgerRow struct {
	ID             string          `json:"id"`
	JournalID      string          `json:"journal_id"`
	SourceKind     string          `json:"source_kind"`
	SourceID       string          `json:"source_id"`
	AccountingDate time.Time       `json:"-"`
	Currency       string          `json:"currency"`
	TotalDR        string          `json:"total_dr"`
	TotalCR        string          `json:"total_cr"`
	Lines          json.RawMessage `json:"-" gorm:"type:jsonb"`
	CreatedAt      time.Time       `json:"created_at"`
}

func (nativeLedgerRow) TableName() string { return "finance.native_ledger_entries" }

type nativeLedgerView struct {
	ID             string          `json:"id"`
	JournalID      string          `json:"journal_id"`
	SourceKind     string          `json:"source_kind"`
	SourceID       string          `json:"source_id"`
	AccountingDate string          `json:"accounting_date"`
	Currency       string          `json:"currency"`
	TotalDR        string          `json:"total_dr"`
	TotalCR        string          `json:"total_cr"`
	Lines          json.RawMessage `json:"lines,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
}

func ledgerView(r nativeLedgerRow, includeLines bool) nativeLedgerView {
	v := nativeLedgerView{ID: r.ID, JournalID: r.JournalID, SourceKind: r.SourceKind, SourceID: r.SourceID, AccountingDate: r.AccountingDate.Format("2006-01-02"), Currency: r.Currency, TotalDR: r.TotalDR, TotalCR: r.TotalCR, CreatedAt: r.CreatedAt}
	if includeLines {
		v.Lines = r.Lines
	}
	return v
}
func ledgerAudit(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: "finance_native_ledger", ObjectID: id, RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
}
func (s *Service) listNativeLedger(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	limit, offset, e := page(r)
	if e != nil {
		failure(w, e)
		return
	}
	if r.URL.Query().Get("limit") == "" {
		limit = 20
	}
	items := []nativeLedgerView{}
	hasMore := false
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var rows []nativeLedgerRow
		if err := tx.Select("id", "journal_id", "source_kind", "source_id", "accounting_date", "currency", "total_dr", "total_cr", "created_at").Where("facility_id=?", p.FacilityID).Order("created_at DESC,id ASC").Limit(limit + 1).Offset(offset).Find(&rows).Error; err != nil {
			return err
		}
		hasMore = len(rows) > limit
		if hasMore {
			rows = rows[:limit]
		}
		for _, row := range rows {
			items = append(items, ledgerView(row, false))
		}
		return ledgerAudit(r, tx, p, "finance.native_ledger.list.read", p.FacilityID)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset, "has_more": hasMore})
}
func (s *Service) getNativeLedger(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	if !finUUID.MatchString(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	var row nativeLedgerRow
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&row).Error; err != nil {
			return err
		}
		return ledgerAudit(r, tx, p, "finance.native_ledger.detail.read", id)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, map[string]any{"item": ledgerView(row, true)})
}
