package finance

import (
	"database/sql"
	"net/http"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

// Both queries below use the same repeatable-read snapshot.  The unique active
// source index on finance.journals makes the join one-to-one; historical
// cancelled/withdrawn journals deliberately do not bind the source.
const sourceJournalQueueCTE = `WITH sources AS (
 SELECT facility_id, 'intent'::text AS source_kind, id AS source_id, created_at AS source_created_at
 FROM finance.posting_intents WHERE facility_id = ? AND status = 'native_pending'
 UNION ALL
 SELECT facility_id, 'settlement'::text AS source_kind, id AS source_id, created_at AS source_created_at
 FROM finance.settlement_intents WHERE facility_id = ? AND status = 'native_pending'
), linked AS (
 SELECT s.source_kind, s.source_id, s.source_created_at,
 j.id AS journal_id, CASE WHEN r.id IS NOT NULL THEN 'reversed' WHEN e.id IS NOT NULL THEN 'posted' ELSE j.status END AS journal_status, j.version AS journal_version,
 j.accounting_date AS journal_accounting_date, j.period_id AS journal_period_id
 FROM sources s LEFT JOIN finance.journals j ON j.facility_id = s.facility_id
 AND j.source_kind = s.source_kind AND j.source_id = s.source_id
 AND j.status NOT IN ('cancelled','withdrawn')
 LEFT JOIN finance.native_ledger_entries e ON e.facility_id=s.facility_id AND e.journal_id=j.id
 LEFT JOIN finance.native_ledger_reversals r ON r.facility_id=e.facility_id AND r.original_entry_id=e.id
)`

type sourceJournalCounts struct {
	None            int64 `json:"none"`
	Draft           int64 `json:"draft"`
	Submitted       int64 `json:"submitted"`
	Approved        int64 `json:"approved"`
	WithdrawPending int64 `json:"withdraw_pending"`
	Posted          int64 `json:"posted"`
	Reversed        int64 `json:"reversed"`
	Unknown         int64 `json:"-"`
}
type sourceJournalQueueRow struct {
	SourceKind            string
	SourceID              string
	SourceCreatedAt       time.Time
	JournalID             *string
	JournalStatus         *string
	JournalVersion        *int64
	JournalAccountingDate *time.Time
	JournalPeriodID       *string
}
type sourceJournalQueueItem struct {
	SourceKind      string                `json:"source_kind"`
	SourceID        string                `json:"source_id"`
	SourceCreatedAt time.Time             `json:"source_created_at"`
	Journal         *sourceJournalSummary `json:"journal"`
}
type sourceJournalQueueResult struct {
	CheckedAt time.Time                `json:"checked_at"`
	Counts    sourceJournalCounts      `json:"counts"`
	Items     []sourceJournalQueueItem `json:"items"`
	Limit     int                      `json:"limit"`
	Offset    int                      `json:"offset"`
	HasMore   bool                     `json:"has_more"`
}

func (s *Service) sourceJournalQueue(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	limit, offset, err := page(r)
	if err != nil {
		failure(w, err)
		return
	}
	if r.URL.Query().Get("limit") == "" {
		limit = 20
	}
	kind, status := r.URL.Query().Get("kind"), r.URL.Query().Get("status")
	if kind == "" {
		kind = "all"
	}
	if status == "" {
		status = "all"
	}
	if kind != "all" && kind != "intent" && kind != "settlement" {
		failure(w, invalid("Jenis sumber tidak valid."))
		return
	}
	if status != "all" && status != "none" && status != "draft" && status != "submitted" && status != "approved" && status != "withdraw_pending" && status != "posted" && status != "reversed" {
		failure(w, invalid("Status jurnal tidak valid."))
		return
	}
	result := sourceJournalQueueResult{Items: []sourceJournalQueueItem{}, Limit: limit, Offset: offset}
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		countQuery := sourceJournalQueueCTE + ` SELECT
   count(*) FILTER (WHERE journal_id IS NULL) AS none,
   count(*) FILTER (WHERE journal_status = 'draft') AS draft,
   count(*) FILTER (WHERE journal_status = 'submitted') AS submitted,
   count(*) FILTER (WHERE journal_status = 'approved') AS approved,
   count(*) FILTER (WHERE journal_status = 'withdraw_pending') AS withdraw_pending,
   count(*) FILTER (WHERE journal_status = 'posted') AS posted,
   count(*) FILTER (WHERE journal_status = 'reversed') AS reversed,
   count(*) FILTER (WHERE journal_id IS NOT NULL AND journal_status NOT IN ('draft','submitted','approved','withdraw_pending','posted','reversed')) AS unknown
   FROM linked`
		if err := tx.Raw(countQuery, p.FacilityID, p.FacilityID).Scan(&result.Counts).Error; err != nil {
			return err
		}
		if result.Counts.Unknown != 0 {
			return conflict("Status jurnal sumber perlu direkonsiliasi.")
		}
		var rows []sourceJournalQueueRow
		listQuery := sourceJournalQueueCTE + ` SELECT * FROM linked
   WHERE (? = 'all' OR source_kind = ?)
   AND (? = 'all' OR (? = 'none' AND journal_id IS NULL) OR journal_status = ?)
   ORDER BY source_created_at DESC, source_kind ASC, source_id ASC LIMIT ? OFFSET ?`
		if err := tx.Raw(listQuery, p.FacilityID, p.FacilityID, kind, kind, status, status, status, limit+1, offset).Scan(&rows).Error; err != nil {
			return err
		}
		result.HasMore = len(rows) > limit
		if result.HasMore {
			rows = rows[:limit]
		}
		for _, row := range rows {
			item := sourceJournalQueueItem{SourceKind: row.SourceKind, SourceID: row.SourceID, SourceCreatedAt: row.SourceCreatedAt}
			if row.JournalID != nil {
				if row.JournalStatus == nil || row.JournalVersion == nil || row.JournalAccountingDate == nil || row.JournalPeriodID == nil {
					return conflict("Data jurnal sumber perlu direkonsiliasi.")
				}
				item.Journal = &sourceJournalSummary{ID: *row.JournalID, Status: *row.JournalStatus, Version: *row.JournalVersion, AccountingDate: row.JournalAccountingDate.Format("2006-01-02"), PeriodID: *row.JournalPeriodID}
			}
			result.Items = append(result.Items, item)
		}
		result.CheckedAt = s.now()
		return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: "finance.source_journal_queue.read", ObjectType: "finance_source_journal_queue", ObjectID: p.FacilityID, RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, http.StatusOK, map[string]any{"item": result})
}
