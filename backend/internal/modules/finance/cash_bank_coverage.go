package finance

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

// Reports cash or digital-method settlements matching the selected account historical COA.
// Matching a COA does not establish the physical cash box or bank account.
const cashBankCoverageCTE = `WITH candidates AS (
 SELECT si.id AS settlement_id, si.kind, si.source_id, si.payment_id, si.invoice_id,
        si.amount, si.occurred_at, rb.account_id AS receipt_account_id,
        fb.account_id AS refund_account_id,
        p.kind AS payment_kind,
        CASE WHEN cb.kind='cash' AND si.kind IN ('cash_receipt','deposit_receipt') THEN finance.cash_bank_receipt_source_valid(si.facility_id,si.id,ca.code)
             WHEN cb.kind='cash' AND si.kind IN ('refund','deposit_refund') THEN finance.cash_bank_refund_source_valid(si.facility_id,si.id,ca.code)
             WHEN cb.kind='bank' AND si.kind IN ('digital_receipt','deposit_receipt') THEN finance.bank_receipt_source_valid(si.facility_id,si.id,ca.code)
             WHEN cb.kind='bank' AND si.kind IN ('refund','deposit_refund') THEN finance.bank_refund_source_valid(si.facility_id,si.id,ca.code)
             ELSE false END AS source_valid,
        j.id AS journal_id,j.status AS journal_status,
        CASE WHEN co.id IS NULL THEN 'unknown' WHEN si.occurred_at < co.cutoff_at THEN 'before' ELSE 'at_or_after' END AS cutoff_relation
 FROM finance.cash_bank_accounts cb
 JOIN finance.accounts ca ON ca.id=cb.coa_account_id AND ca.facility_id=cb.facility_id
 JOIN finance.settlement_intents si ON si.facility_id=cb.facility_id AND si.method=(CASE WHEN cb.kind='cash' THEN 'cash' ELSE 'digital' END) AND (CASE WHEN cb.kind='cash' THEN si.mapping_snapshot->'cash'->>'cash_account' ELSE si.mapping_snapshot->'cash'->>'bank_account' END)=ca.code
 LEFT JOIN revenue.billing_payments p ON p.id=si.payment_id AND p.facility_id=si.facility_id
 LEFT JOIN finance.cash_bank_receipt_bindings rb ON rb.facility_id=si.facility_id AND rb.settlement_id=si.id AND rb.status='active' AND si.kind IN ('cash_receipt','digital_receipt','deposit_receipt')
 LEFT JOIN finance.cash_bank_refund_bindings fb ON fb.facility_id=si.facility_id AND fb.settlement_id=si.id AND fb.status='active' AND si.kind IN ('refund','deposit_refund')
 LEFT JOIN finance.cash_bank_cutoffs co ON co.facility_id=cb.facility_id AND co.account_id=cb.id AND co.status='approved'
 LEFT JOIN finance.journals j ON j.facility_id=si.facility_id AND j.source_kind='settlement' AND j.source_id=si.id AND j.status NOT IN ('cancelled','withdrawn')
 WHERE cb.id=? AND cb.facility_id=?
), classified AS (
 SELECT *, COALESCE(receipt_account_id,refund_account_id) AS binding_account_id,
 CASE WHEN kind NOT IN ('cash_receipt','digital_receipt','deposit_receipt','refund','deposit_refund') THEN 'unsupported'
      WHEN NOT source_valid THEN 'source_inconsistent'
      WHEN COALESCE(receipt_account_id,refund_account_id) IS NULL THEN 'unlinked'
      WHEN COALESCE(receipt_account_id,refund_account_id)=?::uuid THEN 'linked_this'
      ELSE 'linked_other' END AS status
 FROM candidates
)`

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
	respond(w, http.StatusOK, map[string]any{"cutoff": cutoff, "summary": summary, "items": rows, "checked_at": checkedAt.UTC(), "coa_status": coaStatus, "limit": limit, "offset": offset, "has_more": more})
}
