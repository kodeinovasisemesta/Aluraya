package finance

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

// Opening is the cumulative net of earlier posted periods. Administrative cash
// openings and statement matches must never get counted as additional postings.
const trialBalanceSQL = `WITH params AS (SELECT ?::uuid AS facility_id, ?::uuid AS period_id),
 target AS (SELECT t.* FROM finance.periods t JOIN params z ON t.id=z.period_id AND t.facility_id=z.facility_id),
 period_scope AS (SELECT p.* FROM finance.periods p JOIN target t ON p.facility_id=t.facility_id AND p.end_date<=t.end_date),` + validatedLedgerDocs + `,
 movement AS (
 SELECT l.account_id, l.account_code, l.account_name, a.category,
  coalesce(sum(l.dr-l.cr) FILTER(WHERE l.accounting_date<t.start_date),0) AS opening,
  coalesce(sum(l.dr) FILTER(WHERE l.accounting_date>=t.start_date),0) AS dr,
  coalesce(sum(l.cr) FILTER(WHERE l.accounting_date>=t.start_date),0) AS cr
 FROM lines l CROSS JOIN target t JOIN finance.accounts a ON a.id=l.account_id AND a.facility_id=t.facility_id
 GROUP BY l.account_id,l.account_code,l.account_name,a.category
 ), balances AS (
 SELECT *,opening+dr-cr AS closing FROM movement
 ), totals AS (
 SELECT count(*) AS account_count,
 coalesce(sum(greatest(opening,0)),0)::text AS opening_dr,coalesce(sum(greatest(-opening,0)),0)::text AS opening_cr,
 coalesce(sum(dr),0)::text AS total_dr, coalesce(sum(cr),0)::text AS total_cr,
 coalesce(sum(greatest(closing,0)),0)::text AS closing_dr,coalesce(sum(greatest(-closing,0)),0)::text AS closing_cr,
 coalesce(sum(dr-cr) FILTER(WHERE category='expense'),0)::text AS expense,
 coalesce(sum(cr-dr) FILTER(WHERE category='revenue'),0)::text AS revenue,
 coalesce(sum(cr-dr) FILTER(WHERE category IN ('revenue','expense')),0)::text AS net_income,
 coalesce(sum(closing) FILTER(WHERE category='asset'),0)::text AS assets,
 coalesce(sum(-closing) FILTER(WHERE category='liability'),0)::text AS liabilities,
 coalesce(sum(-closing) FILTER(WHERE category='equity'),0)::text AS equity,
 coalesce(sum(-closing) FILTER(WHERE category IN ('revenue','expense')),0)::text AS unclosed_income,
 coalesce(sum(opening),0)=0 AND coalesce(sum(dr-cr),0)=0 AND coalesce(sum(closing),0)=0 AS balanced
 FROM balances
 ), page_rows AS (
 SELECT account_id,account_code,account_name,category,
 greatest(opening,0)::text opening_dr,greatest(-opening,0)::text opening_cr,
 dr::text total_dr,cr::text total_cr,greatest(closing,0)::text closing_dr,greatest(-closing,0)::text closing_cr
 FROM balances ORDER BY account_code,account_id LIMIT ? OFFSET ?
 )
 SELECT (SELECT count(*) FROM doc_validation WHERE NOT valid) AS invalid_count,
 (SELECT count(*) FROM docs) AS document_count,
 (SELECT count(*) FROM finance.journals j JOIN target t ON t.facility_id=j.facility_id
   WHERE j.accounting_date<=t.end_date AND j.status NOT IN ('cancelled','withdrawn') AND NOT EXISTS
   (SELECT 1 FROM finance.native_ledger_entries e WHERE e.facility_id=j.facility_id AND e.journal_id=j.id)) AS unposted_journals,
 totals.balanced,totals.account_count,to_jsonb(totals) AS totals,
 coalesce((SELECT jsonb_agg(p ORDER BY p.account_code,p.account_id) FROM page_rows p),'[]'::jsonb) AS accounts
 FROM totals`

type balanceReport struct {
	Period           movementPeriod  `json:"period" gorm:"-"`
	CheckedAt        time.Time       `json:"checked_at"`
	InvalidCount     int64           `json:"-"`
	Balanced         bool            `json:"balanced"`
	AccountCount     int64           `json:"account_count"`
	DocumentCount    int64           `json:"document_count"`
	UnpostedJournals int64           `json:"unposted_journals"`
	Totals           json.RawMessage `json:"totals" gorm:"type:jsonb"`
	Accounts         json.RawMessage `json:"accounts" gorm:"type:jsonb"`
}

func readTrialBalance(tx *gorm.DB, facility, periodID string, limit, offset int) (balanceReport, error) {
	var out balanceReport
	var period Period
	if err := tx.Where("id=? AND facility_id=?", periodID, facility).Take(&period).Error; err != nil {
		return out, err
	}
	if period.Status != "open" && period.Status != "closed" {
		return out, conflict("Pilih periode akuntansi yang telah dibuka.")
	}
	if err := tx.Raw(trialBalanceSQL, facility, periodID, limit, offset).Scan(&out).Error; err != nil {
		return out, err
	}
	if out.InvalidCount != 0 || !out.Balanced {
		return balanceReport{}, conflict("Ada entri yang tidak cocok dengan sumber atau tidak seimbang. Periksa rekonsiliasi buku besar.")
	}
	out.Period = periodMovementView(period)
	if err := tx.Raw("SELECT transaction_timestamp()").Row().Scan(&out.CheckedAt); err != nil {
		return balanceReport{}, err
	}
	return out, nil
}
func (s *Service) trialBalance(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	periodID, limit, offset, err := movementParams(r)
	if err != nil {
		failure(w, err)
		return
	}
	var report balanceReport
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var e error
		report, e = readTrialBalance(tx, p.FacilityID, periodID, limit, offset)
		if e != nil {
			return e
		}
		return ledgerAudit(r, tx, p, "finance.trial_balance.read", periodID)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, map[string]any{"item": report})
}
