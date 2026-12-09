package finance

import (
	"database/sql"
	"net/http"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

// Facility reconciliation is a structural triage of stored Finance records.
// It is not a completeness assertion, a financial balance or ERP reconciliation.
// Sources are joined independent of current workflow status for orphan checks;
// native_pending is used only to scope the preparation progress counters.
const facilityLedgerReconciliationCTE = `WITH params AS (SELECT ?::uuid AS facility_id),
 all_sources AS (
  SELECT i.facility_id,'intent'::text source_kind,i.id source_id,i.status,i.created_at FROM finance.posting_intents i JOIN params p ON p.facility_id=i.facility_id
  UNION ALL
  SELECT i.facility_id,'settlement'::text source_kind,i.id source_id,i.status,i.created_at FROM finance.settlement_intents i JOIN params p ON p.facility_id=i.facility_id
 ),
 sources AS (SELECT * FROM all_sources WHERE status='native_pending'),
 journals AS (SELECT j.* FROM finance.journals j JOIN params p ON p.facility_id=j.facility_id),
 entries AS (SELECT e.* FROM finance.native_ledger_entries e JOIN params p ON p.facility_id=e.facility_id),
 bindings AS (SELECT b.* FROM finance.gl_owner_bindings b JOIN params p ON p.facility_id=b.facility_id WHERE b.binding_kind='native_posting'),
 reversals AS (SELECT r.* FROM finance.native_ledger_reversals r JOIN params p ON p.facility_id=r.facility_id),
 source_progress AS (
  SELECT s.source_kind,s.source_id,j.status journal_status,e.id entry_id,r.id reversal_id
  FROM sources s
  LEFT JOIN journals j ON j.facility_id=s.facility_id AND j.source_kind=s.source_kind AND j.source_id=s.source_id AND j.status NOT IN ('cancelled','withdrawn')
  LEFT JOIN entries e ON e.facility_id=s.facility_id AND e.source_kind=s.source_kind AND e.source_id=s.source_id
  LEFT JOIN reversals r ON r.facility_id=e.facility_id AND r.original_entry_id=e.id
 ),
 exceptions AS (
  SELECT 'journal_source_missing'::text code,'journal'::text entity_kind,j.id entity_id,j.source_kind,j.source_id,j.id journal_id,NULL::uuid entry_id,j.created_at
  FROM journals j LEFT JOIN all_sources s ON s.facility_id=j.facility_id AND s.source_kind=j.source_kind AND s.source_id=j.source_id WHERE s.source_id IS NULL
  UNION ALL
  SELECT 'entry_journal_mismatch','entry',e.id,e.source_kind,e.source_id,e.journal_id,e.id,e.created_at
  FROM entries e LEFT JOIN journals j ON j.facility_id=e.facility_id AND j.id=e.journal_id
  WHERE j.id IS NULL OR j.status<>'approved' OR j.source_kind IS DISTINCT FROM e.source_kind OR j.source_id IS DISTINCT FROM e.source_id OR j.period_id IS DISTINCT FROM e.period_id OR j.accounting_date IS DISTINCT FROM e.accounting_date OR j.currency IS DISTINCT FROM e.currency OR j.total_dr IS DISTINCT FROM e.total_dr OR j.total_cr IS DISTINCT FROM e.total_cr OR j.lines IS DISTINCT FROM e.lines
  UNION ALL
  SELECT 'entry_source_missing','entry',e.id,e.source_kind,e.source_id,e.journal_id,e.id,e.created_at
  FROM entries e LEFT JOIN all_sources s ON s.facility_id=e.facility_id AND s.source_kind=e.source_kind AND s.source_id=e.source_id WHERE s.source_id IS NULL
  UNION ALL
  SELECT 'entry_binding_mismatch','entry',e.id,e.source_kind,e.source_id,e.journal_id,e.id,e.created_at
  FROM entries e LEFT JOIN bindings b ON b.facility_id=e.facility_id AND b.id=e.binding_id
  LEFT JOIN finance.gl_owner_decisions o ON o.facility_id=e.facility_id AND o.id=e.owner_id
  WHERE b.id IS NULL OR o.id IS NULL OR b.owner_id IS DISTINCT FROM e.owner_id OR b.owner_version IS DISTINCT FROM e.owner_version OR b.mode IS DISTINCT FROM 'native' OR b.binding_kind IS DISTINCT FROM 'native_posting' OR b.source_kind IS DISTINCT FROM e.source_kind OR b.source_id IS DISTINCT FROM e.source_id OR o.version IS DISTINCT FROM e.owner_version OR o.mode IS DISTINCT FROM 'native' OR o.status IS DISTINCT FROM 'approved'
  UNION ALL
  SELECT 'entry_period_mismatch','entry',e.id,e.source_kind,e.source_id,e.journal_id,e.id,e.created_at
  FROM entries e LEFT JOIN finance.periods p ON p.facility_id=e.facility_id AND p.id=e.period_id
  WHERE p.id IS NULL OR e.accounting_date<p.start_date OR e.accounting_date>p.end_date
  UNION ALL
  SELECT 'binding_entry_missing','binding',b.id,b.source_kind,b.source_id,NULL::uuid,NULL::uuid,b.created_at
  FROM bindings b LEFT JOIN entries e ON e.facility_id=b.facility_id AND e.binding_id=b.id WHERE e.id IS NULL
  UNION ALL
  SELECT 'reversal_entry_mismatch','reversal',r.id,e.source_kind,e.source_id,e.journal_id,r.original_entry_id,r.created_at
  FROM reversals r LEFT JOIN entries e ON e.facility_id=r.facility_id AND e.id=r.original_entry_id
  WHERE e.id IS NULL OR r.owner_id IS DISTINCT FROM e.owner_id OR r.owner_version IS DISTINCT FROM e.owner_version OR r.binding_id IS DISTINCT FROM e.binding_id OR r.currency IS DISTINCT FROM e.currency OR r.accounting_date<e.accounting_date OR r.total_dr IS DISTINCT FROM e.total_cr OR r.total_cr IS DISTINCT FROM e.total_dr OR r.lines IS DISTINCT FROM CASE WHEN jsonb_typeof(e.lines)='array' THEN (SELECT jsonb_agg(CASE WHEN jsonb_typeof(x.value)='object' THEN (x.value - 'dr' - 'cr') || jsonb_build_object('dr',x.value->'cr','cr',x.value->'dr') ELSE 'null'::jsonb END ORDER BY x.ordinality) FROM jsonb_array_elements(e.lines) WITH ORDINALITY AS x(value,ordinality)) ELSE NULL END
  UNION ALL
  SELECT 'reversal_period_mismatch','reversal',r.id,e.source_kind,e.source_id,e.journal_id,r.original_entry_id,r.created_at
  FROM reversals r LEFT JOIN entries e ON e.facility_id=r.facility_id AND e.id=r.original_entry_id
  LEFT JOIN finance.periods p ON p.facility_id=r.facility_id AND p.id=r.period_id
  WHERE p.id IS NULL OR r.accounting_date<p.start_date OR r.accounting_date>p.end_date
 )`

type facilityLedgerProgress struct {
	SourcesTotal         int64 `json:"sources_total"`
	NoJournal            int64 `json:"no_journal"`
	Draft                int64 `json:"draft"`
	Submitted            int64 `json:"submitted"`
	ApprovedWithoutEntry int64 `json:"approved_without_entry"`
	WithdrawPending      int64 `json:"withdraw_pending"`
	WithEntry            int64 `json:"with_entry"`
	ReversedSubset       int64 `json:"reversed_subset"`
	Unknown              int64 `json:"-"`
}
type facilityLedgerException struct {
	Code       string    `json:"code"`
	EntityKind string    `json:"entity_kind"`
	EntityID   string    `json:"entity_id"`
	SourceKind *string   `json:"source_kind,omitempty"`
	SourceID   *string   `json:"source_id,omitempty"`
	JournalID  *string   `json:"journal_id,omitempty"`
	EntryID    *string   `json:"entry_id,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}
type facilityLedgerReconciliation struct {
	CheckedAt       time.Time                 `json:"checked_at"`
	Progress        facilityLedgerProgress    `json:"progress"`
	ExceptionsTotal int64                     `json:"exceptions_total"`
	Exceptions      []facilityLedgerException `json:"exceptions"`
	Limit           int                       `json:"limit"`
	Offset          int                       `json:"offset"`
	HasMore         bool                      `json:"has_more"`
}

var facilityLedgerExceptionCodes = map[string]bool{
	"journal_source_missing": true, "entry_journal_mismatch": true, "entry_source_missing": true,
	"entry_binding_mismatch": true, "entry_period_mismatch": true, "binding_entry_missing": true,
	"reversal_entry_mismatch": true, "reversal_period_mismatch": true,
}

func (s *Service) facilityLedgerReconciliation(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	limit, offset, err := page(r)
	if err != nil {
		failure(w, err)
		return
	}
	if r.URL.Query().Get("limit") == "" {
		limit = 20
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		code = "all"
	}
	if code != "all" && !facilityLedgerExceptionCodes[code] {
		failure(w, invalid("Jenis temuan tidak valid."))
		return
	}
	result := facilityLedgerReconciliation{Exceptions: []facilityLedgerException{}, Limit: limit, Offset: offset}
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var clock struct{ StartedAt time.Time }
		if err := tx.Raw("SELECT transaction_timestamp() AS started_at").Scan(&clock).Error; err != nil {
			return err
		}
		result.CheckedAt = clock.StartedAt.UTC()
		progressQuery := facilityLedgerReconciliationCTE + ` SELECT count(*) sources_total,
   count(*) FILTER (WHERE entry_id IS NULL AND journal_status IS NULL) no_journal,
   count(*) FILTER (WHERE entry_id IS NULL AND journal_status='draft') draft,
   count(*) FILTER (WHERE entry_id IS NULL AND journal_status='submitted') submitted,
   count(*) FILTER (WHERE entry_id IS NULL AND journal_status='approved') approved_without_entry,
   count(*) FILTER (WHERE entry_id IS NULL AND journal_status='withdraw_pending') withdraw_pending,
   count(*) FILTER (WHERE entry_id IS NOT NULL) with_entry,
   count(*) FILTER (WHERE entry_id IS NOT NULL AND reversal_id IS NOT NULL) reversed_subset,
   count(*) FILTER (WHERE entry_id IS NULL AND journal_status IS NOT NULL AND journal_status NOT IN ('draft','submitted','approved','withdraw_pending')) unknown
 FROM source_progress`
		if err := tx.Raw(progressQuery, p.FacilityID).Scan(&result.Progress).Error; err != nil {
			return err
		}
		if result.Progress.Unknown > 0 {
			return conflict("Status sumber perlu direkonsiliasi.")
		}
		if err := tx.Raw(facilityLedgerReconciliationCTE+` SELECT count(*) FROM exceptions`, p.FacilityID).Scan(&result.ExceptionsTotal).Error; err != nil {
			return err
		}
		var rows []facilityLedgerException
		query := facilityLedgerReconciliationCTE + ` SELECT * FROM exceptions WHERE (?='all' OR code=?) ORDER BY created_at DESC,code ASC,entity_kind ASC,entity_id ASC LIMIT ? OFFSET ?`
		if err := tx.Raw(query, p.FacilityID, code, code, limit+1, offset).Scan(&rows).Error; err != nil {
			return err
		}
		result.HasMore = len(rows) > limit
		if result.HasMore {
			rows = rows[:limit]
		}
		result.Exceptions = append(result.Exceptions, rows...)
		return ledgerAudit(r, tx, p, "finance.ledger_reconciliation.read", p.FacilityID)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, http.StatusOK, map[string]any{"item": result})
}
