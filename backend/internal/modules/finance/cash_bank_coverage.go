package finance

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

// Include supplier and payroll payments alongside receipts/refunds for this historical COA.
// Matching a COA does not establish the physical cash box or bank account.
const cashBankCoverageCTE = `WITH candidates AS (
 SELECT si.id AS settlement_id, si.kind, si.source_id, si.payment_id, si.invoice_id,
        si.amount, si.occurred_at,
        COALESCE(rb.account_id,tr.account_id,ot.account_id,fb.account_id,sd.cash_account_id,pd.cash_account_id) AS binding_account_id,
        p.kind AS payment_kind,
        CASE WHEN si.kind='payer_overpayment' THEN finance.payer_overpayment_source_valid(si.facility_id,si.id,ot.account_id)
             WHEN si.kind='payroll_payment' THEN finance.payroll_payment_source_valid(si.facility_id,si.id,pd.cash_account_id)
             WHEN si.kind='supplier_payment' THEN finance.supplier_payment_source_valid(si.facility_id,si.id,sd.cash_account_id)
             WHEN cb.kind='cash' AND si.kind IN ('cash_receipt','deposit_receipt') THEN finance.cash_bank_receipt_source_valid(si.facility_id,si.id,ca.code)
             WHEN cb.kind='cash' AND si.kind IN ('refund','deposit_refund') THEN finance.cash_bank_refund_source_valid(si.facility_id,si.id,ca.code)
             WHEN cb.kind='bank' AND si.kind='bank_receipt' THEN finance.bank_transfer_source_valid(si.facility_id,si.id,ca.code)
             WHEN cb.kind='bank' AND si.kind IN ('digital_receipt','deposit_receipt') THEN finance.bank_receipt_source_valid(si.facility_id,si.id,ca.code)
             WHEN cb.kind='bank' AND si.kind IN ('refund','deposit_refund') THEN finance.bank_refund_source_valid(si.facility_id,si.id,ca.code)
             ELSE false END AS source_valid,
        j.id AS journal_id,CASE WHEN rev.id IS NOT NULL THEN 'reversed' WHEN ent.id IS NOT NULL THEN 'posted' ELSE j.status END AS journal_status,
        CASE WHEN co.id IS NULL THEN 'unknown' WHEN si.occurred_at < co.cutoff_at THEN 'before' ELSE 'at_or_after' END AS cutoff_relation
 FROM finance.cash_bank_accounts cb
 JOIN finance.accounts ca ON ca.id=cb.coa_account_id AND ca.facility_id=cb.facility_id
 JOIN finance.settlement_intents si ON si.facility_id=cb.facility_id AND (
    (si.kind IN ('supplier_payment','payroll_payment') AND si.mapping_snapshot->>'credit_account_id'=ca.id::text
       AND si.mapping_snapshot->>'credit_dimension'=cb.kind)
    OR (cb.kind='bank' AND si.kind='payer_overpayment' AND si.mapping_snapshot->>'bank_coa_id'=ca.id::text)
    OR (cb.kind='cash' AND si.method='cash' AND si.mapping_snapshot->'cash'->>'cash_account'=ca.code)
    OR (cb.kind='bank' AND si.method IN ('digital','bank_transfer') AND si.mapping_snapshot->'cash'->>'bank_account'=ca.code)
 )
 LEFT JOIN finance.payroll_documents pd ON si.kind='payroll_payment' AND pd.kind=si.kind
    AND pd.facility_id=si.facility_id AND pd.id=si.source_id
 LEFT JOIN finance.supplier_documents sd ON si.kind='supplier_payment' AND sd.kind=si.kind
    AND sd.facility_id=si.facility_id AND sd.id=si.source_id
 LEFT JOIN revenue.billing_payments p ON p.id=si.payment_id AND p.facility_id=si.facility_id
 LEFT JOIN finance.payer_remittances tr ON si.kind='bank_receipt' AND tr.id=p.bank_transfer_id AND tr.facility_id=si.facility_id AND tr.status='confirmed'
 LEFT JOIN finance.payer_remittances ot ON si.kind='payer_overpayment' AND ot.id=si.source_id AND ot.facility_id=si.facility_id AND ot.status='confirmed'
 LEFT JOIN finance.cash_bank_receipt_bindings rb ON rb.facility_id=si.facility_id AND rb.settlement_id=si.id AND rb.status='active' AND si.kind IN ('cash_receipt','digital_receipt','deposit_receipt')
 LEFT JOIN finance.cash_bank_refund_bindings fb ON fb.facility_id=si.facility_id AND fb.settlement_id=si.id AND fb.status='active' AND si.kind IN ('refund','deposit_refund')
 LEFT JOIN finance.cash_bank_cutoffs co ON co.facility_id=cb.facility_id AND co.account_id=cb.id AND co.status='approved'
 LEFT JOIN finance.journals j ON j.facility_id=si.facility_id AND j.source_kind='settlement' AND j.source_id=si.id AND j.status NOT IN ('cancelled','withdrawn')
 LEFT JOIN finance.native_ledger_entries ent ON ent.facility_id=si.facility_id AND ent.journal_id=j.id AND ent.source_kind='settlement' AND ent.source_id=si.id
 LEFT JOIN finance.native_ledger_reversals rev ON rev.facility_id=ent.facility_id AND rev.original_entry_id=ent.id
 WHERE cb.id=? AND cb.facility_id=?
), classified AS (
 SELECT *,
 CASE WHEN kind NOT IN ('bank_receipt','cash_receipt','digital_receipt','deposit_receipt','refund','deposit_refund','supplier_payment','payroll_payment','payer_overpayment') THEN 'unsupported'
      WHEN source_valid IS NOT TRUE THEN 'source_inconsistent'
      WHEN binding_account_id IS NULL THEN 'unlinked'
      WHEN binding_account_id=?::uuid THEN 'linked_this'
      ELSE 'linked_other' END AS status
 FROM candidates
)`

// This view follows the supplied time of the transaction, not the posting
// date. A cutoff, an active attribution and an actual book entry are all required.
// A statement match is not a second receipt. Subtract a group fee only once,
// after posting the fee and every gross receipt in this same projection.
const linkedPositionSQL = `, attributed AS (
 SELECT * FROM classified WHERE status='linked_this' AND cutoff_relation='at_or_after'
), amounts AS (
 SELECT count(*) FILTER (WHERE journal_status='posted') AS posted,
  count(*) FILTER (WHERE journal_status='reversed') AS reversed,
  count(*) FILTER (WHERE journal_status IS NULL OR journal_status NOT IN ('posted','reversed')) AS waiting,
  coalesce(sum(amount) FILTER (WHERE journal_status='posted' AND kind IN ('bank_receipt','payer_overpayment','digital_receipt','cash_receipt','deposit_receipt')),0) AS receipts,
  coalesce(sum(amount) FILTER (WHERE journal_status='posted' AND kind IN ('refund','deposit_refund')),0) AS refunds,
  coalesce(sum(amount) FILTER (WHERE kind='payroll_payment'),0.0000) AS approved_payroll_payments,
  coalesce(sum(amount) FILTER (WHERE kind='payroll_payment' AND journal_status='posted'),0.0000) AS applied_payroll_payments,
  coalesce(sum(amount) FILTER (WHERE kind='supplier_payment'),0.0000) AS approved_supplier_payments,
  coalesce(sum(amount) FILTER (WHERE kind='supplier_payment' AND journal_status='posted'),0.0000) AS applied_supplier_payments
 FROM attributed
), openings AS (
 SELECT ?::numeric AS opening
), fees AS (
 SELECT coalesce(sum(g.fee_amount),0.0000) AS approved_fees,
  coalesce(sum(g.fee_amount) FILTER (WHERE
   EXISTS (SELECT 1 FROM finance.settlement_intents fee
     JOIN finance.native_ledger_entries e ON e.facility_id=fee.facility_id AND e.source_kind='settlement' AND e.source_id=fee.id
     JOIN finance.cash_bank_cutoffs c ON c.facility_id=fee.facility_id AND c.account_id=g.account_id AND c.status='approved'
     WHERE fee.facility_id=g.facility_id AND fee.source_id=g.id AND fee.kind='provider_fee' AND fee.status='native_pending'
       AND fee.amount=g.fee_amount AND fee.occurred_at>=c.cutoff_at
       AND NOT EXISTS (SELECT 1 FROM finance.native_ledger_reversals rev WHERE rev.facility_id=e.facility_id AND rev.original_entry_id=e.id))
   AND EXISTS (SELECT 1 FROM finance.bank_statement_group_members m WHERE m.group_id=g.id AND m.released_at IS NULL)
   AND NOT EXISTS (SELECT 1 FROM finance.bank_statement_group_members m
     LEFT JOIN finance.cash_bank_receipt_bindings rb ON rb.id=m.binding_id AND rb.facility_id=g.facility_id AND rb.account_id=g.account_id AND rb.status='active'
     LEFT JOIN attributed paid ON paid.settlement_id=rb.settlement_id AND paid.journal_status='posted' AND paid.amount=m.amount
     WHERE m.group_id=g.id AND m.released_at IS NULL AND paid.settlement_id IS NULL)
  ),0.0000) AS applied_fees
 FROM finance.bank_statement_groups g WHERE g.facility_id=? AND g.account_id=? AND g.status='approved' AND g.fee_amount>0
)
SELECT posted, reversed, waiting, receipts::text AS receipts, refunds::text AS refunds,
 opening::text AS opening, (opening + receipts - refunds - applied_fees - applied_supplier_payments - applied_payroll_payments)::text AS linked_balance,
 approved_payroll_payments::text AS approved_payroll_payments, applied_payroll_payments::text AS applied_payroll_payments,
 approved_supplier_payments::text AS approved_supplier_payments, applied_supplier_payments::text AS applied_supplier_payments,
 (SELECT count(*) FROM classified WHERE status='linked_this' AND cutoff_relation='before') AS before_cutoff,
 (SELECT count(*) FROM classified WHERE cutoff_relation='at_or_after' AND status='unlinked') AS unlinked,
 approved_fees::text AS approved_fees, applied_fees::text AS applied_fees
FROM amounts CROSS JOIN fees CROSS JOIN openings`

type linkedCashPosition struct {
	ApprovedPayrollPayments  string `json:"approved_payroll_payments"`
	AppliedPayrollPayments   string `json:"applied_payroll_payments"`
	Opening                  string `json:"opening"`
	Receipts                 string `json:"receipts"`
	Refunds                  string `json:"refunds"`
	LinkedBalance            string `json:"linked_balance"`
	Posted                   int64  `json:"posted"`
	Waiting                  int64  `json:"waiting"`
	Reversed                 int64  `json:"reversed"`
	BeforeCutoff             int64  `json:"before_cutoff"`
	Unlinked                 int64  `json:"unlinked"`
	AppliedFees              string `json:"applied_fees"`
	ApprovedFees             string `json:"approved_fees"`
	ApprovedSupplierPayments string `json:"approved_supplier_payments"`
	AppliedSupplierPayments  string `json:"applied_supplier_payments"`
}

type cashBankCoverageSummary struct {
	Total              int64 `json:"total"`
	Unlinked           int64 `json:"unlinked"`
	LinkedThis         int64 `json:"linked_this"`
	LinkedOther        int64 `json:"linked_other"`
	Unsupported        int64 `json:"unsupported"`
	SourceInconsistent int64 `json:"source_inconsistent"`
}
type cashBankCoverageItem struct {
	SettlementID     string    `json:"settlement_id"`
	Kind             string    `json:"kind"`
	PaymentKind      *string   `json:"payment_kind"`
	SourceID         string    `json:"source_id"`
	PaymentID        *string   `json:"payment_id"`
	InvoiceID        *string   `json:"invoice_id"`
	Amount           string    `json:"amount"`
	OccurredAt       time.Time `json:"occurred_at"`
	Status           string    `json:"status"`
	CutoffRelation   string    `json:"cutoff_relation"`
	BindingAccountID *string   `json:"binding_account_id"`
	JournalID        *string   `json:"journal_id"`
	JournalStatus    *string   `json:"journal_status"`
}

func (s *Service) cashBankCoverage(w http.ResponseWriter, r *http.Request) {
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
	status, relation := r.URL.Query().Get("status"), r.URL.Query().Get("cutoff_relation")
	validStatus := map[string]bool{"": true, "unlinked": true, "linked_this": true, "linked_other": true, "unsupported": true, "source_inconsistent": true}
	validRelation := map[string]bool{"": true, "before": true, "at_or_after": true, "unknown": true}
	if !validStatus[status] || !validRelation[relation] {
		failure(w, invalid("Filter cakupan tidak valid."))
		return
	}
	var summary cashBankCoverageSummary
	var position *linkedCashPosition
	rows := []cashBankCoverageItem{}
	var cutoff *cashBankActivityCutoff
	var checkedAt time.Time
	var coaStatus string
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var cb CashBankAccount
		if e := tx.Where("id=? AND facility_id=?", id, p.FacilityID).Take(&cb).Error; e != nil {
			return e
		}
		if (cb.Kind != "cash" && cb.Kind != "bank") || cb.Status != "active" {
			return conflict("Pilih master kas atau bank yang sudah disetujui.")
		}
		var coa Account
		if e := tx.Where("id=? AND facility_id=?", cb.COAAccountID, p.FacilityID).Take(&coa).Error; e != nil {
			return e
		}
		coaStatus = coa.Status
		var c CashBankCutoff
		e := tx.Where("account_id=? AND facility_id=? AND status='approved'", id, p.FacilityID).Take(&c).Error
		if e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		if e == nil {
			cutoff = &cashBankActivityCutoff{ID: c.ID, CutoffAt: c.CutoffAt, Version: c.Version}
		}
		if e := tx.Raw("SELECT transaction_timestamp()").Scan(&checkedAt).Error; e != nil {
			return e
		}
		sumQ := cashBankCoverageCTE + ` SELECT count(*) AS total, count(*) FILTER (WHERE status='unlinked') AS unlinked, count(*) FILTER (WHERE status='linked_this') AS linked_this, count(*) FILTER (WHERE status='linked_other') AS linked_other, count(*) FILTER (WHERE status='unsupported') AS unsupported, count(*) FILTER (WHERE status='source_inconsistent') AS source_inconsistent FROM classified`
		if e := tx.Raw(sumQ, id, p.FacilityID, id).Scan(&summary).Error; e != nil {
			return e
		}
		if cutoff != nil && !cutoff.CutoffAt.After(checkedAt) && coaStatus == "active" && summary.SourceInconsistent == 0 {
			position = &linkedCashPosition{}
			if err := tx.Raw(cashBankCoverageCTE+linkedPositionSQL, id, p.FacilityID, id, cb.OpeningAmount, p.FacilityID, id).Scan(position).Error; err != nil {
				return err
			}
		}
		listQ := cashBankCoverageCTE + ` SELECT settlement_id,kind,source_id,payment_id,invoice_id,payment_kind,amount::text AS amount,occurred_at,status,cutoff_relation,binding_account_id,journal_id,journal_status FROM classified WHERE (?='' OR status=?) AND (?='' OR cutoff_relation=?) ORDER BY occurred_at DESC,settlement_id DESC LIMIT ? OFFSET ?`
		if e := tx.Raw(listQ, id, p.FacilityID, id, status, status, relation, relation, limit+1, offset).Scan(&rows).Error; e != nil {
			return e
		}
		return receiptBindingAudit(r, tx, p, "finance.cash_bank_coverage.read", id)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	more := len(rows) > limit
	if more {
		rows = rows[:limit]
	}
	respond(w, http.StatusOK, map[string]any{"cutoff": cutoff, "summary": summary, "position": position, "items": rows, "checked_at": checkedAt.UTC(), "coa_status": coaStatus, "limit": limit, "offset": offset, "has_more": more})
}
