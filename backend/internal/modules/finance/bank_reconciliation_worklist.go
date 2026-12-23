package finance

import (
	"database/sql"
	"net/http"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

// Internal attestations and links only. A linked line is not external bank verification.
const bankReconciliationWorklistCTE = `WITH statement_items AS (
 SELECT 'statement'::text AS item_type,
   CASE WHEN l.status='cancelled' THEN 'cancelled' WHEN l.status='voided' THEN 'voided'
     WHEN t.id IS NOT NULL THEN 'transfer_'||t.status
     WHEN pd.id IS NOT NULL THEN 'payroll_'||pd.status
     WHEN sd.id IS NOT NULL THEN 'supplier_'||sd.status
     WHEN g.id IS NOT NULL THEN 'group_'||g.status WHEN l.binding_kind='none' THEN 'statement_unmatched_'||l.status ELSE 'matched_'||l.status END AS status,
   l.id AS statement_id, COALESCE(l.receipt_binding_id,l.refund_binding_id) AS binding_id,g.id AS group_id,
   COALESCE(si.id,sp.id,ps.id) AS settlement_id,
   l.reference, l.booked_date, l.direction, l.amount::text AS amount, l.created_at AS recorded_at,
   CASE WHEN l.status IN ('cancelled','voided') THEN NULL
     WHEN pd.status='approved' THEN finance.payroll_payment_source_valid(l.facility_id,ps.id,l.account_id)
     WHEN sd.status='approved' THEN finance.supplier_payment_source_valid(l.facility_id,sp.id,l.account_id)
     WHEN t.status='confirmed' THEN (SELECT count(*)=jsonb_array_length(t.items)
       AND bool_and(finance.bank_transfer_source_valid(t.facility_id,ts.id,ca.code)) AND sum(ts.amount)=t.amount-t.overpayment
       AND (t.overpayment=0 OR EXISTS (SELECT FROM finance.settlement_intents os WHERE os.facility_id=t.facility_id AND os.source_id=t.id
         AND os.kind='payer_overpayment' AND finance.payer_overpayment_source_valid(t.facility_id,os.id,l.account_id)))
       FROM revenue.billing_payments tp JOIN finance.settlement_intents ts
        ON ts.payment_id=tp.id AND ts.facility_id=tp.facility_id AND ts.kind='bank_receipt'
       WHERE tp.facility_id=t.facility_id AND tp.bank_transfer_id=t.id)
     WHEN g.id IS NOT NULL THEN finance.bank_statement_group_valid(g.id) WHEN l.binding_kind='none' THEN NULL
     WHEN l.binding_kind='receipt' THEN COALESCE(l.direction='in' AND rb.status='active' AND rb.account_id=l.account_id AND si.amount=l.amount AND finance.bank_receipt_source_valid(l.facility_id,si.id,ca.code),false)
     WHEN l.binding_kind='refund' THEN COALESCE(l.direction='out' AND fb.status='active' AND fb.account_id=l.account_id AND si.amount=l.amount AND finance.bank_refund_source_valid(l.facility_id,si.id,ca.code),false)
     ELSE false END AS source_valid,
   l.id AS sort_id
 FROM finance.bank_statement_lines l
 JOIN finance.cash_bank_accounts cb ON cb.id=l.account_id AND cb.facility_id=l.facility_id
 JOIN finance.accounts ca ON ca.id=cb.coa_account_id AND ca.facility_id=cb.facility_id
 LEFT JOIN finance.payroll_documents pd ON pd.facility_id=l.facility_id AND pd.statement_id=l.id AND pd.status<>'returned'
 LEFT JOIN finance.settlement_intents ps ON ps.facility_id=pd.facility_id AND ps.source_id=pd.id AND ps.kind='payroll_payment'
 LEFT JOIN finance.supplier_documents sd ON sd.facility_id=l.facility_id AND sd.statement_id=l.id
    AND sd.kind='supplier_payment' AND sd.status IN ('submitted','approved')
 LEFT JOIN finance.settlement_intents sp ON sp.facility_id=sd.facility_id AND sp.source_id=sd.id AND sp.kind='supplier_payment'
 LEFT JOIN finance.payer_remittances t ON t.statement_id=l.id AND t.facility_id=l.facility_id AND t.status<>'rejected'
 LEFT JOIN finance.bank_statement_groups g ON g.statement_id=l.id AND g.facility_id=l.facility_id AND g.status IN ('draft','submitted','approved')
 LEFT JOIN finance.cash_bank_receipt_bindings rb ON rb.id=l.receipt_binding_id AND rb.facility_id=l.facility_id
 LEFT JOIN finance.cash_bank_refund_bindings fb ON fb.id=l.refund_binding_id AND fb.facility_id=l.facility_id
 LEFT JOIN finance.settlement_intents si ON si.id=COALESCE(rb.settlement_id,fb.settlement_id) AND si.facility_id=l.facility_id
 WHERE l.account_id=? AND l.facility_id=?
), unmatched_receipt AS (
 SELECT 'binding'::text AS item_type,'binding_unmatched'::text AS status,
   NULL::uuid AS statement_id,b.id AS binding_id,NULL::uuid AS group_id,si.id AS settlement_id,
   NULL::text AS reference,NULL::text AS booked_date,'in'::text AS direction,
   si.amount::text AS amount,b.created_at AS recorded_at,
   COALESCE(finance.bank_receipt_source_valid(b.facility_id,si.id,ca.code),false) AS source_valid,b.id AS sort_id
 FROM finance.cash_bank_receipt_bindings b
 JOIN finance.cash_bank_accounts cb ON cb.id=b.account_id AND cb.facility_id=b.facility_id
 JOIN finance.accounts ca ON ca.id=cb.coa_account_id AND ca.facility_id=cb.facility_id
 LEFT JOIN finance.settlement_intents si ON si.id=b.settlement_id AND si.facility_id=b.facility_id
 WHERE b.account_id=? AND b.facility_id=? AND b.status='active'
   AND NOT EXISTS (SELECT 1 FROM finance.bank_statement_lines l WHERE l.facility_id=b.facility_id AND l.receipt_binding_id=b.id AND l.status IN ('draft','submitted','approved'))
   AND NOT EXISTS (SELECT 1 FROM finance.bank_statement_group_members m WHERE m.facility_id=b.facility_id AND m.binding_kind='receipt' AND m.binding_id=b.id AND m.released_at IS NULL)
), unmatched_refund AS (
 SELECT 'binding'::text AS item_type,'binding_unmatched'::text AS status,
   NULL::uuid AS statement_id,b.id AS binding_id,NULL::uuid AS group_id,si.id AS settlement_id,
   NULL::text AS reference,NULL::text AS booked_date,'out'::text AS direction,
   si.amount::text AS amount,b.created_at AS recorded_at,
   COALESCE(finance.bank_refund_source_valid(b.facility_id,si.id,ca.code),false) AS source_valid,b.id AS sort_id
 FROM finance.cash_bank_refund_bindings b
 JOIN finance.cash_bank_accounts cb ON cb.id=b.account_id AND cb.facility_id=b.facility_id
 JOIN finance.accounts ca ON ca.id=cb.coa_account_id AND ca.facility_id=cb.facility_id
 LEFT JOIN finance.settlement_intents si ON si.id=b.settlement_id AND si.facility_id=b.facility_id
 WHERE b.account_id=? AND b.facility_id=? AND b.status='active'
   AND NOT EXISTS (SELECT 1 FROM finance.bank_statement_lines l WHERE l.facility_id=b.facility_id AND l.refund_binding_id=b.id AND l.status IN ('draft','submitted','approved'))
   AND NOT EXISTS (SELECT 1 FROM finance.bank_statement_group_members m WHERE m.facility_id=b.facility_id AND m.binding_kind='refund' AND m.binding_id=b.id AND m.released_at IS NULL)
), worklist AS (
 SELECT * FROM statement_items UNION ALL SELECT * FROM unmatched_receipt UNION ALL SELECT * FROM unmatched_refund
)`

type bankReconciliationSummary struct {
	PayrollSubmitted            int64 `json:"payroll_submitted"`
	PayrollApproved             int64 `json:"payroll_approved"`
	SupplierSubmitted           int64 `json:"supplier_submitted"`
	SupplierApproved            int64 `json:"supplier_approved"`
	TransferSubmitted           int64 `json:"transfer_submitted"`
	TransferConfirmed           int64 `json:"transfer_confirmed"`
	Total                       int64 `json:"total"`
	BindingUnmatched            int64 `json:"binding_unmatched"`
	StatementUnmatchedDraft     int64 `json:"statement_unmatched_draft"`
	StatementUnmatchedSubmitted int64 `json:"statement_unmatched_submitted"`
	StatementUnmatchedApproved  int64 `json:"statement_unmatched_approved"`
	MatchedDraft                int64 `json:"matched_draft"`
	MatchedSubmitted            int64 `json:"matched_submitted"`
	MatchedApproved             int64 `json:"matched_approved"`
	GroupDraft                  int64 `json:"group_draft"`
	GroupSubmitted              int64 `json:"group_submitted"`
	GroupApproved               int64 `json:"group_approved"`
	Cancelled                   int64 `json:"cancelled"`
	Voided                      int64 `json:"voided"`
	SourceInconsistent          int64 `json:"source_inconsistent"`
}

type bankReconciliationItem struct {
	ItemType     string    `json:"item_type"`
	Status       string    `json:"status"`
	StatementID  *string   `json:"statement_id"`
	BindingID    *string   `json:"binding_id"`
	GroupID      *string   `json:"group_id"`
	SettlementID *string   `json:"settlement_id"`
	Reference    *string   `json:"reference"`
	BookedDate   *string   `json:"booked_date"`
	Direction    string    `json:"direction"`
	Amount       *string   `json:"amount"`
	RecordedAt   time.Time `json:"recorded_at"`
	SourceValid  *bool     `json:"source_valid"`
}

func (s *Service) bankReconciliationWorklist(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	id := r.PathValue("id")
	limit, offset, err := page(r)
	if err != nil {
		failure(w, err)
		return
	}
	if !validCashBankPath(id) {
		failure(w, gorm.ErrRecordNotFound)
		return
	}
	status := r.URL.Query().Get("status")
	statement := r.URL.Query().Get("statement_id")
	if statement != "" && !finUUID.MatchString(statement) {
		failure(w, invalid("ID mutasi bank tidak valid."))
		return
	}
	valid := map[string]bool{"": true, "binding_unmatched": true, "statement_unmatched_draft": true, "statement_unmatched_submitted": true, "statement_unmatched_approved": true, "matched_draft": true, "matched_submitted": true, "matched_approved": true, "cancelled": true, "voided": true, "source_inconsistent": true, "group_draft": true, "group_submitted": true, "group_approved": true, "transfer_submitted": true, "transfer_confirmed": true, "payroll_submitted": true, "payroll_approved": true, "supplier_submitted": true, "supplier_approved": true}
	if !valid[status] {
		failure(w, invalid("Filter status rekonsiliasi tidak valid."))
		return
	}
	var summary bankReconciliationSummary
	var checkedAt time.Time
	rows := []bankReconciliationItem{}
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var account CashBankAccount
		if e := tx.Where("id=? AND facility_id=?", id, p.FacilityID).Take(&account).Error; e != nil {
			return e
		}
		if account.Kind != "bank" || account.Status != "active" {
			return conflict("Pilih rekening bank aktif.")
		}
		if e := tx.Raw("SELECT transaction_timestamp()").Scan(&checkedAt).Error; e != nil {
			return e
		}
		args := []any{id, p.FacilityID, id, p.FacilityID, id, p.FacilityID}
		q := bankReconciliationWorklistCTE + ` SELECT count(*) AS total, count(*) FILTER (WHERE status='binding_unmatched') AS binding_unmatched,
count(*) FILTER (WHERE status='statement_unmatched_draft') AS statement_unmatched_draft, count(*) FILTER (WHERE status='statement_unmatched_submitted') AS statement_unmatched_submitted,
count(*) FILTER (WHERE status='statement_unmatched_approved') AS statement_unmatched_approved, count(*) FILTER (WHERE status='matched_draft') AS matched_draft,
count(*) FILTER (WHERE status='matched_submitted') AS matched_submitted, count(*) FILTER (WHERE status='matched_approved') AS matched_approved,
count(*) FILTER (WHERE status='group_draft') AS group_draft, count(*) FILTER (WHERE status='group_submitted') AS group_submitted, count(*) FILTER (WHERE status='group_approved') AS group_approved,
count(*) FILTER (WHERE status='payroll_submitted') AS payroll_submitted, count(*) FILTER (WHERE status='payroll_approved') AS payroll_approved,
count(*) FILTER (WHERE status='supplier_submitted') AS supplier_submitted, count(*) FILTER (WHERE status='supplier_approved') AS supplier_approved,
count(*) FILTER (WHERE status='transfer_submitted') AS transfer_submitted, count(*) FILTER (WHERE status='transfer_confirmed') AS transfer_confirmed,
count(*) FILTER (WHERE status='cancelled') AS cancelled, count(*) FILTER (WHERE status='voided') AS voided,
count(*) FILTER (WHERE source_valid=false) AS source_inconsistent FROM worklist`
		if e := tx.Raw(q, args...).Scan(&summary).Error; e != nil {
			return e
		}
		q = bankReconciliationWorklistCTE + ` SELECT item_type,status,statement_id,binding_id,group_id,settlement_id,reference,booked_date,direction,amount,recorded_at,source_valid FROM worklist WHERE (?='' OR (?='source_inconsistent' AND source_valid=false) OR (?<>'source_inconsistent' AND status=?)) AND (?='' OR statement_id=nullif(?,'')::uuid) ORDER BY recorded_at DESC,sort_id DESC,item_type DESC,direction DESC LIMIT ? OFFSET ?`
		listArgs := append(args, status, status, status, status, statement, statement, limit+1, offset)
		if e := tx.Raw(q, listArgs...).Scan(&rows).Error; e != nil {
			return e
		}
		return receiptBindingAudit(r, tx, p, "finance.bank_reconciliation_worklist.read", id)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	more := len(rows) > limit
	if more {
		rows = rows[:limit]
	}
	respond(w, http.StatusOK, map[string]any{"checked_at": checkedAt.UTC(), "summary": summary, "items": rows, "limit": limit, "offset": offset, "has_more": more})
}
