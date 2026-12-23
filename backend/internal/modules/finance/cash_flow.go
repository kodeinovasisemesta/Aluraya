package finance

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

// Cash and bank are dimensions of approved source snapshots. Never join a
// posting to a list of bank accounts (one COA may serve several), receipts or
// statement lines. Administrative opening balances are not ledger transactions.
const cashFlowSQL = `WITH params AS (SELECT ?::uuid AS facility_id, ?::uuid AS period_id),
 target AS (SELECT p.* FROM finance.periods p JOIN params z ON p.facility_id=z.facility_id AND p.id=z.period_id),
 period_scope AS (SELECT p.* FROM finance.periods p JOIN target t ON p.facility_id=t.facility_id AND p.end_date<=t.end_date),` + validatedLedgerDocs + `,
 cash_lines AS (
    SELECT l.kind, l.doc_id, l.entry_id, l.reversal_id, l.accounting_date,
      e.source_kind, e.source_id, e.journal_id, s.source_type,
      CASE WHEN s.source_type='supplier_payment' THEN (
        SELECT CASE WHEN bool_and(coalesce(r->>'purchase_kind','inventory')='asset') THEN 'investing'
                    WHEN bool_or(r->>'purchase_kind'='asset') THEN 'unclassified'
                    ELSE 'operating' END
        FROM finance.settlement_intents si
        JOIN finance.supplier_documents pay ON pay.facility_id=si.facility_id AND pay.id=si.source_id
        JOIN finance.supplier_documents inv ON inv.facility_id=pay.facility_id AND inv.id=pay.invoice_id
        CROSS JOIN LATERAL jsonb_array_elements(inv.receipts) r
        WHERE si.facility_id=e.facility_id AND si.id=e.source_id AND si.kind='supplier_payment'
      ) END AS purchase_activity,
      l.dr, l.cr, l.account_code, l.line->>'dimension' AS dimension
    FROM lines l
    JOIN all_entries e ON e.id=l.entry_id
    JOIN source_scope s ON (s.facility_id,s.source_kind,s.source_id)=(e.facility_id,e.source_kind,e.source_id)
    WHERE l.line->>'dimension' IN ('cash','bank')
 ), diagnostics AS (
    SELECT (SELECT count(*) FROM doc_validation WHERE NOT valid) AS invalid_count,
       (SELECT count(*) FROM finance.journals j JOIN target t ON j.facility_id=t.facility_id
        WHERE j.accounting_date<=t.end_date AND j.status NOT IN ('cancelled','withdrawn')
        AND NOT EXISTS (SELECT FROM finance.native_ledger_entries e WHERE e.facility_id=j.facility_id AND e.journal_id=j.id)
        AND EXISTS (SELECT FROM jsonb_array_elements(j.lines) l WHERE l->>'dimension' IN ('cash','bank'))) AS unposted_journals
 )` + cashFlowRollup

// Net cash legs per document first so an internal transfer cannot inflate
// either side. A reversal uses its own posting date and its own swapped legs.
const cashFlowRollup = `,
 cash_documents AS (
    SELECT kind, doc_id, entry_id, reversal_id, accounting_date, source_kind, source_id, journal_id, source_type,
      max(purchase_activity) AS purchase_activity, sum(dr-cr) AS net, sum(dr)>0 AND sum(cr)>0 AS internal_legs,
      string_agg(DISTINCT account_code, ', ' ORDER BY account_code) AS account_codes
    FROM cash_lines
    GROUP BY kind,doc_id,entry_id,reversal_id,accounting_date,source_kind,source_id,journal_id,source_type
 ), movement AS (
    SELECT d.*,
       CASE WHEN source_kind='settlement' AND source_type='supplier_payment' THEN coalesce(purchase_activity,'unclassified')
         WHEN source_kind='settlement' AND source_type IN
         ('cash_receipt','digital_receipt','bank_receipt','deposit_receipt','refund','deposit_refund','provider_fee','payroll_payment','payer_overpayment')
         THEN 'operating' ELSE 'unclassified' END AS activity
    FROM cash_documents d CROSS JOIN target t
    WHERE accounting_date BETWEEN t.start_date AND t.end_date
 ), totals AS (
    SELECT coalesce((SELECT sum(d.net) FROM cash_documents d CROSS JOIN target t WHERE d.accounting_date<t.start_date),0.0000) AS opening,
       coalesce(sum(net) FILTER (WHERE net>0),0.0000) AS inflow,
       coalesce(sum(-net) FILTER (WHERE net<0),0.0000) AS outflow,
       coalesce(sum(net),0.0000) AS net,
       count(*) FILTER (WHERE activity='unclassified' AND net<>0) AS unclassified_count,
       count(*) FILTER (WHERE internal_legs AND net=0) AS transfer_count,
       count(*) FILTER (WHERE net<>0) AS document_count
    FROM movement
 ), breakdown AS (
    SELECT activity, source_type, count(*) AS document_count,
       coalesce(sum(net) FILTER (WHERE net>0),0.0000)::text AS inflow,
       coalesce(sum(-net) FILTER (WHERE net<0),0.0000)::text AS outflow,
       sum(net)::text AS net
    FROM movement WHERE net<>0 GROUP BY activity,source_type
 ), page_rows AS (
    SELECT accounting_date,kind,entry_id,reversal_id,source_kind,source_id,journal_id,source_type,account_codes,net::text
    FROM movement WHERE net<>0 ORDER BY accounting_date DESC,kind,entry_id LIMIT ? OFFSET ?
 )
 SELECT transaction_timestamp() AS checked_at,d.invalid_count,d.unposted_journals,
    t.document_count,t.transfer_count,t.unclassified_count,
    jsonb_build_object('opening',t.opening::text,'inflow',t.inflow::text,'outflow',t.outflow::text,
      'net',t.net::text,'closing',(t.opening+t.net)::text) AS totals,
    coalesce((SELECT jsonb_agg(b ORDER BY b.activity,b.source_type) FROM breakdown b),'[]'::jsonb) AS breakdown,
    coalesce((SELECT jsonb_agg(p ORDER BY p.accounting_date DESC,p.kind,p.entry_id) FROM page_rows p),'[]'::jsonb) AS documents
 FROM totals t CROSS JOIN diagnostics d`

type cashFlowReport struct {
	Period            movementPeriod  `json:"period" gorm:"-"`
	CheckedAt         time.Time       `json:"checked_at"`
	InvalidCount      int64           `json:"-"`
	UnpostedJournals  int64           `json:"unposted_journals"`
	DocumentCount     int64           `json:"document_count"`
	TransferCount     int64           `json:"transfer_count"`
	UnclassifiedCount int64           `json:"unclassified_count"`
	Totals            json.RawMessage `json:"totals" gorm:"type:jsonb"`
	Breakdown         json.RawMessage `json:"breakdown" gorm:"type:jsonb"`
	Documents         json.RawMessage `json:"documents" gorm:"type:jsonb"`
}

func (s *Service) cashFlow(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	periodID, limit, offset, err := movementParams(r)
	if err != nil {
		failure(w, err)
		return
	}
	var report cashFlowReport
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var period Period
		if e := tx.Where("facility_id=? AND id=?", p.FacilityID, periodID).Take(&period).Error; e != nil {
			return e
		}
		if period.Status != "open" && period.Status != "closed" {
			return conflict("Pilih periode terbuka atau sudah ditutup.")
		}
		if e := tx.Raw(cashFlowSQL, p.FacilityID, periodID, limit, offset).Scan(&report).Error; e != nil {
			return e
		}
		if report.InvalidCount != 0 {
			return conflict("Entri buku besar tidak sesuai dengan sumbernya. Periksa rekonsiliasi sebelum meninjau arus kas.")
		}
		report.Period = periodMovementView(period)
		return ledgerAudit(r, tx, p, "finance.cash_flow.read", periodID)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, http.StatusOK, map[string]any{"item": report})
}
