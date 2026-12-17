package finance

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

// Reporting foundation only: both entry and reversal are grouped by their own
// explicit period. Values are PostgreSQL numeric and are never converted to
// floating point or forced into numeric(20,4) aggregate bounds.
const ledgerMovementCTE = `WITH params AS (SELECT ?::uuid AS facility_id, ?::uuid AS period_id),
 period_scope AS (SELECT p.* FROM finance.periods p JOIN params z ON p.facility_id=z.facility_id AND p.id=z.period_id),` + validatedLedgerDocs

const validatedLedgerDocs = `
 source_scope AS (
  SELECT i.facility_id,'intent'::text source_kind,i.id source_id,i.source_key,i.source_type,i.source_id upstream_id,i.payload_hash,i.currency,i.total_dr,i.total_cr,i.lines,i.created_at recorded_at,NULL::timestamptz occurred_at FROM finance.posting_intents i JOIN params z ON i.facility_id=z.facility_id
  UNION ALL SELECT i.facility_id,'settlement'::text,i.id,i.source_key,i.kind,i.source_id,i.payload_hash,i.currency,i.total_dr,i.total_cr,i.lines,i.created_at,i.occurred_at FROM finance.settlement_intents i JOIN params z ON i.facility_id=z.facility_id
 ),
 needed_entry_ids AS (
  SELECT e.id FROM finance.native_ledger_entries e JOIN period_scope z ON e.facility_id=z.facility_id AND e.period_id=z.id
  UNION
  SELECT r.original_entry_id FROM finance.native_ledger_reversals r JOIN period_scope z ON r.facility_id=z.facility_id AND r.period_id=z.id
 ),
 all_entries AS (
  SELECT e.*, COALESCE(j.id IS NOT NULL AND b.id IS NOT NULL AND o.id IS NOT NULL AND src.source_id IS NOT NULL AND ep.id IS NOT NULL
   AND e.accounting_date BETWEEN ep.start_date AND ep.end_date AND j.status='approved' AND j.period_id=e.period_id AND j.source_kind=e.source_kind AND j.source_id=e.source_id
   AND j.accounting_date=e.accounting_date AND j.currency=e.currency AND j.total_dr=e.total_dr AND j.total_cr=e.total_cr AND j.lines=e.lines
   AND j.currency=src.currency AND j.total_dr=src.total_dr AND j.total_cr=src.total_cr
   AND jsonb_typeof(j.source_snapshot)='object'
   AND jsonb_typeof(j.source_snapshot->'kind')='string' AND jsonb_typeof(j.source_snapshot->'id')='string'
   AND jsonb_typeof(j.source_snapshot->'source_key')='string' AND jsonb_typeof(j.source_snapshot->'source_type')='string'
   AND jsonb_typeof(j.source_snapshot->'source_id')='string' AND jsonb_typeof(j.source_snapshot->'payload_hash')='string'
   AND jsonb_typeof(j.source_snapshot->'currency')='string' AND jsonb_typeof(j.source_snapshot->'status')='string'
   AND jsonb_typeof(j.source_snapshot->'total_dr')='string' AND jsonb_typeof(j.source_snapshot->'total_cr')='string'
   AND jsonb_typeof(j.source_snapshot->'lines')='array'
   AND j.source_recorded_at=src.recorded_at AND j.source_occurred_at IS NOT DISTINCT FROM src.occurred_at
   AND j.source_snapshot->>'kind'=src.source_kind AND j.source_snapshot->>'id'=src.source_id::text
   AND j.source_snapshot->>'source_key'=src.source_key AND j.source_snapshot->>'source_type'=src.source_type
   AND j.source_snapshot->>'source_id'=src.upstream_id::text AND j.source_snapshot->>'payload_hash'=src.payload_hash
   AND j.source_snapshot->>'currency'=src.currency AND j.source_snapshot->>'status'='native_pending' AND j.source_snapshot->>'total_dr'=src.total_dr::text
   AND j.source_snapshot->>'total_cr'=src.total_cr::text AND j.source_snapshot->'lines'=src.lines
   AND CASE WHEN jsonb_typeof(src.lines)='array' AND jsonb_typeof(j.lines)='array' THEN (
     WITH src_parts AS (
      SELECT x.value line,x.ordinality,
       CASE WHEN jsonb_typeof(x.value)='object' AND jsonb_typeof(x.value->'dr')='string' AND COALESCE(x.value->>'dr','') ~ '^[0-9]{1,20}[.][0-9]{4}$' THEN (x.value->>'dr')::numeric END dr,
       CASE WHEN jsonb_typeof(x.value)='object' AND jsonb_typeof(x.value->'cr')='string' AND COALESCE(x.value->>'cr','') ~ '^[0-9]{1,20}[.][0-9]{4}$' THEN (x.value->>'cr')::numeric END cr
      FROM jsonb_array_elements(src.lines) WITH ORDINALITY x(value,ordinality)
     )
     SELECT COALESCE(count(*)>0 AND count(*)<=100 AND bool_and(COALESCE(jsonb_typeof(line)='object'
         AND jsonb_typeof(line->'account_code')='string' AND COALESCE(line->>'account_code','') ~ '^[A-Za-z0-9_.-]{1,64}$'
         AND jsonb_typeof(line->'dimension')='string' AND dr IS NOT NULL AND cr IS NOT NULL
         AND dr>=0 AND cr>=0 AND NOT (dr>0 AND cr>0),false)),false)
       AND (SELECT jsonb_agg(jsonb_build_object('account_code',lower(line->>'account_code'),'dimension',line->>'dimension','dr',line->>'dr','cr',line->>'cr') ORDER BY ordinality)
        FROM src_parts WHERE dr>0 OR cr>0)
        IS NOT DISTINCT FROM
       (SELECT jsonb_agg(jsonb_build_object('account_code',lower(y.value->>'account_code'),'dimension',y.value->>'dimension','dr',y.value->>'dr','cr',y.value->>'cr') ORDER BY y.ordinality)
        FROM jsonb_array_elements(j.lines) WITH ORDINALITY y(value,ordinality))
     FROM src_parts
    ) ELSE false END
   AND CASE WHEN jsonb_typeof(j.source_snapshot->'recorded_at')='string'
       AND COALESCE(j.source_snapshot->>'recorded_at','') ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}([.][0-9]{1,9}){0,1}(Z|[+-][0-9]{2}:[0-9]{2})$'
       AND pg_input_is_valid(j.source_snapshot->>'recorded_at','timestamp with time zone')
     THEN (j.source_snapshot->>'recorded_at')::timestamptz = src.recorded_at ELSE false END
   AND CASE WHEN src.occurred_at IS NULL THEN j.source_snapshot->'occurred_at' = 'null'::jsonb
     WHEN jsonb_typeof(j.source_snapshot->'occurred_at')='string'
       AND COALESCE(j.source_snapshot->>'occurred_at','') ~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}([.][0-9]{1,9}){0,1}(Z|[+-][0-9]{2}:[0-9]{2})$'
       AND pg_input_is_valid(j.source_snapshot->>'occurred_at','timestamp with time zone')
     THEN (j.source_snapshot->>'occurred_at')::timestamptz = src.occurred_at ELSE false END
   AND b.owner_id=e.owner_id AND b.owner_version=e.owner_version AND b.mode='native' AND b.binding_kind='native_posting'
   AND b.source_kind=e.source_kind AND b.source_id=e.source_id AND o.id=e.owner_id AND o.version=e.owner_version AND o.mode='native' AND o.status='approved', false) refs_ok
  FROM finance.native_ledger_entries e JOIN params z ON e.facility_id=z.facility_id JOIN needed_entry_ids needed ON needed.id=e.id
  LEFT JOIN finance.journals j ON j.id=e.journal_id AND j.facility_id=e.facility_id
  LEFT JOIN finance.gl_owner_bindings b ON b.id=e.binding_id AND b.facility_id=e.facility_id
  LEFT JOIN finance.gl_owner_decisions o ON o.id=e.owner_id AND o.facility_id=e.facility_id
  LEFT JOIN finance.periods ep ON ep.id=e.period_id AND ep.facility_id=e.facility_id
  LEFT JOIN source_scope src ON src.facility_id=e.facility_id AND src.source_kind=e.source_kind AND src.source_id=e.source_id
 ),
 docs AS (
  SELECT 'entry'::text kind,e.id doc_id,e.id entry_id,NULL::uuid reversal_id,e.accounting_date,e.currency,e.total_dr,e.total_cr,e.lines,
    COALESCE(e.refs_ok AND e.accounting_date BETWEEN p.start_date AND p.end_date,false) refs_ok
  FROM all_entries e JOIN period_scope p ON p.id=e.period_id AND p.facility_id=e.facility_id
  UNION ALL
  SELECT 'reversal',r.id,r.original_entry_id,r.id,r.accounting_date,r.currency,r.total_dr,r.total_cr,r.lines,
    COALESCE(e.id IS NOT NULL AND e.refs_ok AND r.owner_id=e.owner_id AND r.owner_version=e.owner_version AND r.binding_id=e.binding_id
      AND r.currency=e.currency AND r.accounting_date>=e.accounting_date AND r.accounting_date BETWEEN p.start_date AND p.end_date
      AND r.total_dr=e.total_cr AND r.total_cr=e.total_dr
      AND r.lines = CASE WHEN jsonb_typeof(e.lines)='array' THEN (SELECT jsonb_agg(CASE WHEN jsonb_typeof(x.value)='object'
        THEN (x.value-'dr'-'cr') || jsonb_build_object('dr',x.value->'cr','cr',x.value->'dr') ELSE 'null'::jsonb END ORDER BY x.ordinality)
        FROM jsonb_array_elements(e.lines) WITH ORDINALITY AS x(value,ordinality)) ELSE NULL END, false) refs_ok
  FROM finance.native_ledger_reversals r JOIN period_scope p ON p.id=r.period_id AND p.facility_id=r.facility_id
  LEFT JOIN all_entries e ON e.id=r.original_entry_id AND e.facility_id=r.facility_id
 ),
 expanded AS (
  SELECT d.kind,d.doc_id,d.entry_id,d.reversal_id,d.accounting_date,x.ordinality::int line_number,x.value line
  FROM docs d CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(d.lines)='array' THEN d.lines ELSE '[]'::jsonb END) WITH ORDINALITY x(value,ordinality)
 ),
 typed AS (
  SELECT x.*, CASE WHEN jsonb_typeof(x.line)='object' AND COALESCE(x.line->>'account_id','') ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN (x.line->>'account_id')::uuid END account_id,
   CASE WHEN jsonb_typeof(x.line->'dr')='string' AND COALESCE(x.line->>'dr','') ~ '^[0-9]{1,20}[.][0-9]{4}$' THEN (x.line->>'dr')::numeric END dr,
   CASE WHEN jsonb_typeof(x.line->'cr')='string' AND COALESCE(x.line->>'cr','') ~ '^[0-9]{1,20}[.][0-9]{4}$' THEN (x.line->>'cr')::numeric END cr
  FROM expanded x
 ),
 lines AS (
  SELECT t.*, a.code account_code,a.name account_name,a.status account_status,
   COALESCE(jsonb_typeof(t.line)='object' AND jsonb_typeof(t.line->'account_code')='string' AND jsonb_typeof(t.line->'dimension')='string'
    AND t.account_id IS NOT NULL AND a.id IS NOT NULL AND a.code=t.line->>'account_code'
    AND t.dr IS NOT NULL AND t.cr IS NOT NULL AND t.dr>=0 AND t.cr>=0 AND ((t.dr>0 AND t.cr=0) OR (t.cr>0 AND t.dr=0)),false) line_ok
  FROM typed t CROSS JOIN params z LEFT JOIN finance.accounts a ON a.facility_id=z.facility_id AND a.id=t.account_id
 ),
 doc_validation AS (
  SELECT d.kind,d.doc_id, COALESCE(d.refs_ok AND d.currency='IDR' AND d.total_dr>0 AND d.total_dr=d.total_cr
    AND count(l.line)>0 AND count(l.line)<=100 AND bool_and(l.line_ok) AND sum(l.dr)=d.total_dr AND sum(l.cr)=d.total_cr,false) valid
  FROM docs d LEFT JOIN lines l ON l.kind=d.kind AND l.doc_id=d.doc_id
  GROUP BY d.kind,d.doc_id,d.refs_ok,d.currency,d.total_dr,d.total_cr
 )`

type movementPeriod struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Status    string `json:"status"`
}
type MovementCounts struct {
	Entries   int64 `json:"entries"`
	Reversals int64 `json:"reversals"`
}
type MovementAmounts struct {
	OriginalDR string `json:"original_dr"`
	OriginalCR string `json:"original_cr"`
	ReversalDR string `json:"reversal_dr"`
	ReversalCR string `json:"reversal_cr"`
	TotalDR    string `json:"total_dr"`
	TotalCR    string `json:"total_cr"`
}
type movementAccount struct {
	AccountID     string `json:"account_id"`
	AccountCode   string `json:"account_code"`
	AccountName   string `json:"account_name"`
	AccountStatus string `json:"account_status"`
	MovementAmounts
}
type movementLine struct {
	Kind           string    `json:"kind"`
	EntryID        string    `json:"entry_id"`
	ReversalID     *string   `json:"reversal_id"`
	AccountingDate time.Time `json:"-"`
	LineNumber     int       `json:"line_number"`
	Dimension      string    `json:"dimension"`
	DR             string    `json:"dr"`
	CR             string    `json:"cr"`
}
type movementLineView struct {
	Kind           string  `json:"kind"`
	EntryID        string  `json:"entry_id"`
	ReversalID     *string `json:"reversal_id"`
	AccountingDate string  `json:"accounting_date"`
	LineNumber     int     `json:"line_number"`
	Dimension      string  `json:"dimension"`
	DR             string  `json:"dr"`
	CR             string  `json:"cr"`
}

// movementScope establishes the repeatable-read snapshot and validates every
// document and account in the requested period before returning any amount.
func movementScope(tx *gorm.DB, facility, periodID string) (Period, time.Time, error) {
	var p Period
	var clock struct{ StartedAt time.Time }
	if err := tx.Raw("SELECT transaction_timestamp() AS started_at").Scan(&clock).Error; err != nil {
		return p, time.Time{}, err
	}
	if err := tx.Where("facility_id=? AND id=?", facility, periodID).Take(&p).Error; err != nil {
		return p, time.Time{}, err
	}
	var invalidCount int64
	if err := tx.Raw(ledgerMovementCTE+` SELECT count(*) FROM doc_validation WHERE NOT valid`, facility, periodID).Scan(&invalidCount).Error; err != nil {
		return p, time.Time{}, err
	}
	if invalidCount != 0 {
		return p, time.Time{}, conflict("Data ledger periode tidak lengkap atau tidak sesuai; periksa rekonsiliasi sebelum melihat mutasi.")
	}
	return p, clock.StartedAt.UTC(), nil
}
func movementParams(r *http.Request) (string, int, int, error) {
	periodID := strings.ToLower(r.URL.Query().Get("period_id"))
	if !finUUID.MatchString(periodID) {
		return "", 0, 0, invalid("Pilih periode akuntansi yang valid.")
	}
	limit, offset, err := page(r)
	if err != nil {
		return "", 0, 0, err
	}
	if r.URL.Query().Get("limit") == "" {
		limit = 20
	}
	return periodID, limit, offset, nil
}
func periodMovementView(p Period) movementPeriod {
	return movementPeriod{ID: p.ID, Code: p.Code, Name: p.Name, StartDate: p.StartDate.Format("2006-01-02"), EndDate: p.EndDate.Format("2006-01-02"), Status: p.Status}
}

const movementTotalsSQL = `SELECT count(*) FILTER (WHERE kind='entry') entries,count(*) FILTER (WHERE kind='reversal') reversals,
 COALESCE(sum(total_dr) FILTER (WHERE kind='entry'),0)::text original_dr,COALESCE(sum(total_cr) FILTER (WHERE kind='entry'),0)::text original_cr,
 COALESCE(sum(total_dr) FILTER (WHERE kind='reversal'),0)::text reversal_dr,COALESCE(sum(total_cr) FILTER (WHERE kind='reversal'),0)::text reversal_cr,
 COALESCE(sum(total_dr),0)::text total_dr,COALESCE(sum(total_cr),0)::text total_cr FROM docs`
const movementAccountSQL = `SELECT account_id,account_code,account_name,account_status,
 COALESCE(sum(dr) FILTER (WHERE kind='entry'),0)::text original_dr,COALESCE(sum(cr) FILTER (WHERE kind='entry'),0)::text original_cr,
 COALESCE(sum(dr) FILTER (WHERE kind='reversal'),0)::text reversal_dr,COALESCE(sum(cr) FILTER (WHERE kind='reversal'),0)::text reversal_cr,
 COALESCE(sum(dr),0)::text total_dr,COALESCE(sum(cr),0)::text total_cr
 FROM lines GROUP BY account_id,account_code,account_name,account_status ORDER BY account_code ASC,account_id ASC LIMIT ? OFFSET ?`

func (s *Service) listNativeLedgerMovements(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	periodID, limit, offset, err := movementParams(r)
	if err != nil {
		failure(w, err)
		return
	}
	var period Period
	var checkedAt time.Time
	var totals struct {
		MovementCounts
		MovementAmounts
	}
	rows := []movementAccount{}
	hasMore := false
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var e error
		period, checkedAt, e = movementScope(tx, p.FacilityID, periodID)
		if e != nil {
			return e
		}
		if e = tx.Raw(ledgerMovementCTE+movementTotalsSQL, p.FacilityID, periodID).Scan(&totals).Error; e != nil {
			return e
		}
		if e = tx.Raw(ledgerMovementCTE+movementAccountSQL, p.FacilityID, periodID, limit+1, offset).Scan(&rows).Error; e != nil {
			return e
		}
		hasMore = len(rows) > limit
		if hasMore {
			rows = rows[:limit]
		}
		return ledgerAudit(r, tx, p, "finance.native_ledger.movements.read", periodID)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, map[string]any{"item": map[string]any{"period": periodMovementView(period), "checked_at": checkedAt, "counts": totals.MovementCounts, "totals": totals.MovementAmounts, "accounts": rows, "limit": limit, "offset": offset, "has_more": hasMore}})
}
func (s *Service) getNativeLedgerAccountMovements(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	accountID := strings.ToLower(r.PathValue("accountID"))
	if !finUUID.MatchString(accountID) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	periodID, limit, offset, err := movementParams(r)
	if err != nil {
		failure(w, err)
		return
	}
	var checkedAt time.Time
	rows := []movementLine{}
	output := []movementLineView{}
	hasMore := false
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		_, when, e := movementScope(tx, p.FacilityID, periodID)
		if e != nil {
			return e
		}
		checkedAt = when
		var account Account
		if e = tx.Select("id").Where("facility_id=? AND id=?", p.FacilityID, accountID).Take(&account).Error; e != nil {
			return e
		}
		q := ledgerMovementCTE + ` SELECT kind,entry_id,reversal_id,accounting_date,line_number,line->>'dimension' dimension,dr::text dr,cr::text cr FROM lines WHERE account_id=?::uuid ORDER BY accounting_date ASC,kind ASC,entry_id ASC,reversal_id ASC NULLS FIRST,line_number ASC LIMIT ? OFFSET ?`
		if e = tx.Raw(q, p.FacilityID, periodID, accountID, limit+1, offset).Scan(&rows).Error; e != nil {
			return e
		}
		hasMore = len(rows) > limit
		if hasMore {
			rows = rows[:limit]
		}
		for _, v := range rows {
			output = append(output, movementLineView{Kind: v.Kind, EntryID: v.EntryID, ReversalID: v.ReversalID, AccountingDate: v.AccountingDate.Format("2006-01-02"), LineNumber: v.LineNumber, Dimension: v.Dimension, DR: v.DR, CR: v.CR})
		}
		return ledgerAudit(r, tx, p, "finance.native_ledger.movement.detail.read", accountID)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, map[string]any{"item": map[string]any{"period_id": periodID, "account_id": accountID, "checked_at": checkedAt, "movements": output, "limit": limit, "offset": offset, "has_more": hasMore}})
}
