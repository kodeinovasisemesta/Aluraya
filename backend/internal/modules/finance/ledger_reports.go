package finance

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

// maxReportRows lets one request hold a whole printed report. The caller is
// told when more rows exist, so a cut report is never printed as complete.
const maxReportRows = 1000

// Both reports read every posted document up to the end of the period: an
// account needs its earlier movements for the opening balance.
const ledgerReportScope = `WITH params AS (SELECT ?::uuid AS facility_id, ?::uuid AS period_id),
 target AS (SELECT t.* FROM finance.periods t JOIN params z ON t.id=z.period_id AND t.facility_id=z.facility_id),
 period_scope AS (SELECT p.* FROM finance.periods p JOIN target t ON p.facility_id=t.facility_id AND p.end_date<=t.end_date),` + validatedLedgerDocs + `,
 report_check AS (SELECT (SELECT count(*) FROM doc_validation WHERE NOT valid) AS invalid_count,
  (SELECT count(*) FROM finance.journals j JOIN target t ON t.facility_id=j.facility_id
   WHERE j.accounting_date<=t.end_date AND j.status NOT IN ('cancelled','withdrawn') AND NOT EXISTS
   (SELECT 1 FROM finance.native_ledger_entries e WHERE e.facility_id=j.facility_id AND e.journal_id=j.id)) AS unposted_journals)`

// The running balance is computed over the whole period before the page is
// cut. It is kept as debit minus credit; the account's normal side decides the
// sign shown to the reader.
const accountLedgerSQL = ledgerReportScope + `,
 account_lines AS (
  SELECT l.kind,l.entry_id,l.reversal_id,l.accounting_date,l.line_number,l.dr,l.cr,e.journal_id,s.source_type
  FROM lines l JOIN all_entries e ON e.id=l.entry_id
  JOIN source_scope s ON (s.facility_id,s.source_kind,s.source_id)=(e.facility_id,e.source_kind,e.source_id)
  WHERE l.account_id=?::uuid
 ), side AS (SELECT CASE WHEN normal_balance='credit' THEN -1 ELSE 1 END AS sign FROM finance.accounts a JOIN params z ON a.facility_id=z.facility_id WHERE a.id=?::uuid),
 opening AS (SELECT coalesce(sum(l.dr-l.cr),0.0000) AS amount FROM account_lines l CROSS JOIN target t WHERE l.accounting_date<t.start_date),
 current_lines AS (
  SELECT l.*, (o.amount+sum(l.dr-l.cr) OVER (ORDER BY l.accounting_date,l.kind,l.entry_id,l.reversal_id NULLS FIRST,l.line_number))*side.sign AS balance
  FROM account_lines l CROSS JOIN target t CROSS JOIN opening o CROSS JOIN side WHERE l.accounting_date>=t.start_date
 ), totals AS (SELECT count(*) AS line_count, coalesce(sum(dr),0.0000) AS dr, coalesce(sum(cr),0.0000) AS cr FROM current_lines),
 page_rows AS (
  SELECT accounting_date,kind,entry_id,reversal_id,line_number,journal_id,source_type,dr::text,cr::text,balance::text
  FROM current_lines ORDER BY accounting_date,kind,entry_id,reversal_id NULLS FIRST,line_number LIMIT ? OFFSET ?
 )
 SELECT transaction_timestamp() AS checked_at,c.invalid_count,c.unposted_journals,t.line_count AS row_count,
  jsonb_build_object('opening',(o.amount*side.sign)::text,'total_dr',t.dr::text,'total_cr',t.cr::text,'closing',((o.amount+t.dr-t.cr)*side.sign)::text) AS totals,
  coalesce((SELECT jsonb_agg(p ORDER BY p.accounting_date,p.kind,p.entry_id,p.reversal_id NULLS FIRST,p.line_number) FROM page_rows p),'[]'::jsonb) AS rows
 FROM report_check c CROSS JOIN totals t CROSS JOIN opening o CROSS JOIN side`

const journalReportSQL = ledgerReportScope + `,
 period_docs AS (
  SELECT d.kind,d.doc_id,d.entry_id,d.reversal_id,d.accounting_date,d.total_dr,d.total_cr,e.journal_id,s.source_type
  FROM docs d CROSS JOIN target t JOIN all_entries e ON e.id=d.entry_id
  JOIN source_scope s ON (s.facility_id,s.source_kind,s.source_id)=(e.facility_id,e.source_kind,e.source_id)
  WHERE d.accounting_date>=t.start_date
 ), totals AS (SELECT count(*) AS doc_count, coalesce(sum(total_dr),0.0000) AS dr, coalesce(sum(total_cr),0.0000) AS cr FROM period_docs),
 page_rows AS (
  SELECT d.accounting_date,d.kind,d.entry_id,d.reversal_id,d.journal_id,d.source_type,d.total_dr::text,d.total_cr::text,
   (SELECT jsonb_agg(jsonb_build_object('line_number',l.line_number,'account_code',l.account_code,'account_name',l.account_name,'dr',l.dr::text,'cr',l.cr::text) ORDER BY l.line_number)
    FROM lines l WHERE l.kind=d.kind AND l.doc_id=d.doc_id) AS lines
  FROM period_docs d ORDER BY d.accounting_date,d.kind,d.doc_id LIMIT ? OFFSET ?
 )
 SELECT transaction_timestamp() AS checked_at,c.invalid_count,c.unposted_journals,t.doc_count AS row_count,
  jsonb_build_object('total_dr',t.dr::text,'total_cr',t.cr::text) AS totals,
  coalesce((SELECT jsonb_agg(p ORDER BY p.accounting_date,p.kind,p.entry_id,p.reversal_id NULLS FIRST) FROM page_rows p),'[]'::jsonb) AS rows
 FROM report_check c CROSS JOIN totals t`

type ledgerReportAccount struct {
	ID            string `json:"id"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	Category      string `json:"category"`
	NormalBalance string `json:"normal_balance"`
}
type ledgerReport struct {
	Period           movementPeriod       `json:"period" gorm:"-"`
	Account          *ledgerReportAccount `json:"account,omitempty" gorm:"-"`
	CheckedAt        time.Time            `json:"checked_at"`
	InvalidCount     int64                `json:"-"`
	UnpostedJournals int64                `json:"unposted_journals"`
	RowCount         int64                `json:"row_count"`
	Totals           json.RawMessage      `json:"totals" gorm:"type:jsonb"`
	Rows             json.RawMessage      `json:"rows" gorm:"type:jsonb"`
	Limit            int                  `json:"limit" gorm:"-"`
	Offset           int                  `json:"offset" gorm:"-"`
}

// reportParams accepts a printable part: ?all=true reads maxReportRows from the offset.
func reportParams(r *http.Request) (string, int, int, error) {
	periodID, limit, offset, err := movementParams(r)
	if err == nil && r.URL.Query().Get("all") == "true" {
		limit = maxReportRows
	}
	return periodID, limit, offset, err
}

func (s *Service) ledgerReport(w http.ResponseWriter, r *http.Request, action string, read func(tx *gorm.DB, facility, periodID string, limit, offset int, out *ledgerReport) error) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	periodID, limit, offset, err := reportParams(r)
	if err != nil {
		failure(w, err)
		return
	}
	var report ledgerReport
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var period Period
		if e := tx.Where("facility_id=? AND id=?", p.FacilityID, periodID).Take(&period).Error; e != nil {
			return e
		}
		if period.Status != "open" && period.Status != "closed" {
			return conflict("Pilih periode akuntansi yang telah dibuka.")
		}
		if e := read(tx, p.FacilityID, periodID, limit, offset, &report); e != nil {
			return e
		}
		if report.InvalidCount != 0 {
			return conflict("Entri buku besar tidak sesuai dengan sumbernya. Periksa rekonsiliasi sebelum membuka laporan ini.")
		}
		report.Period, report.Limit, report.Offset = periodMovementView(period), limit, offset
		return ledgerAudit(r, tx, p, action, periodID)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, http.StatusOK, map[string]any{"item": report})
}

func (s *Service) accountLedger(w http.ResponseWriter, r *http.Request) {
	accountID := strings.ToLower(r.URL.Query().Get("account_id"))
	if !finUUID.MatchString(accountID) {
		failure(w, invalid("Pilih akun yang valid."))
		return
	}
	s.ledgerReport(w, r, "finance.account_ledger.read", func(tx *gorm.DB, facility, periodID string, limit, offset int, out *ledgerReport) error {
		var a Account
		if e := tx.Where("facility_id=? AND id=?", facility, accountID).Take(&a).Error; e != nil {
			return e
		}
		if e := tx.Raw(accountLedgerSQL, facility, periodID, accountID, accountID, limit, offset).Scan(out).Error; e != nil {
			return e
		}
		out.Account = &ledgerReportAccount{ID: a.ID, Code: a.Code, Name: a.Name, Category: a.Category, NormalBalance: a.NormalBalance}
		return nil
	})
}

func (s *Service) journalReport(w http.ResponseWriter, r *http.Request) {
	s.ledgerReport(w, r, "finance.journal_report.read", func(tx *gorm.DB, facility, periodID string, limit, offset int, out *ledgerReport) error {
		return tx.Raw(journalReportSQL, facility, periodID, limit, offset).Scan(out).Error
	})
}
