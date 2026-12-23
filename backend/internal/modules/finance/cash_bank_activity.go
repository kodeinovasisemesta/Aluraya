package finance

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

// An active administrative link is evidence of attribution, not a posted cash movement or balance.
type cashBankActivityItem struct {
	BindingID      string    `json:"binding_id"`
	Kind           string    `json:"kind"`
	SettlementID   string    `json:"settlement_id"`
	PaymentID      *string   `json:"payment_id"`
	SourceID       string    `json:"source_id"`
	InvoiceID      *string   `json:"invoice_id"`
	PaymentKind    *string   `json:"payment_kind"`
	Amount         string    `json:"amount"`
	OccurredAt     time.Time `json:"occurred_at"`
	BoundAt        time.Time `json:"bound_at"`
	JournalID      *string   `json:"journal_id"`
	JournalStatus  *string   `json:"journal_status"`
	SourceValid    bool      `json:"-"`
	CutoffRelation *string   `json:"cutoff_relation"`
}

type cashBankActivityCutoff struct {
	ID       string    `json:"id"`
	CutoffAt time.Time `json:"cutoff_at"`
	Version  int64     `json:"version"`
}

func (s *Service) listCashBankActivity(w http.ResponseWriter, r *http.Request) {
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
	rows := []cashBankActivityItem{}
	var cutoff *cashBankActivityCutoff
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var cb CashBankAccount
		if e := tx.Where("id=? AND facility_id=?", id, p.FacilityID).Take(&cb).Error; e != nil {
			return e
		}
		if cb.Kind != "cash" && cb.Kind != "bank" {
			return conflict("Master kas atau bank tidak valid.")
		}
		var approved CashBankCutoff
		e := tx.Where("account_id=? AND facility_id=? AND status='approved'", id, p.FacilityID).Take(&approved).Error
		if e != nil && !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		if e == nil {
			cutoff = &cashBankActivityCutoff{ID: approved.ID, CutoffAt: approved.CutoffAt, Version: approved.Version}
		}
		// The UNION is evaluated in one repeatable-read snapshot, together with audit.
		if e := tx.Raw(`WITH links AS (
          SELECT id AS binding_id,settlement_id,created_at AS bound_at,'receipt'::text AS binding_kind
            FROM finance.cash_bank_receipt_bindings WHERE account_id=? AND facility_id=? AND status='active'
          UNION ALL
          SELECT id AS binding_id,settlement_id,created_at AS bound_at,'refund'::text AS binding_kind
            FROM finance.cash_bank_refund_bindings WHERE account_id=? AND facility_id=? AND status='active'
          UNION ALL
          SELECT p.id,si.id,t.reviewed_at,'bank_transfer'::text
            FROM finance.payer_remittances t
            JOIN revenue.billing_payments p ON p.facility_id=t.facility_id AND p.bank_transfer_id=t.id
            JOIN finance.settlement_intents si ON si.facility_id=t.facility_id AND si.payment_id=p.id AND si.kind='bank_receipt'
            WHERE t.account_id=? AND t.facility_id=? AND t.status='confirmed'
          UNION ALL
          SELECT t.id,si.id,t.reviewed_at,'payer_overpayment'::text
            FROM finance.payer_remittances t
            JOIN finance.settlement_intents si ON si.facility_id=t.facility_id AND si.source_id=t.id AND si.kind='payer_overpayment'
            WHERE t.account_id=? AND t.facility_id=? AND t.status='confirmed'
          UNION ALL
          SELECT d.id,si.id,d.reviewed_at,'payroll_payment'::text
            FROM finance.payroll_documents d
            JOIN finance.settlement_intents si ON si.facility_id=d.facility_id AND si.source_id=d.id AND si.kind=d.kind
            WHERE d.cash_account_id=? AND d.facility_id=? AND d.status='approved' AND d.kind='payroll_payment'
          UNION ALL
          SELECT d.id,si.id,d.reviewed_at,'supplier_payment'::text
            FROM finance.supplier_documents d
            JOIN finance.settlement_intents si ON si.facility_id=d.facility_id AND si.source_id=d.id AND si.kind=d.kind
            WHERE d.cash_account_id=? AND d.facility_id=? AND d.status='approved' AND d.kind='supplier_payment'
        )
        SELECT l.binding_id,si.kind,si.id AS settlement_id,si.payment_id,si.source_id,si.invoice_id,p.kind AS payment_kind,si.amount::text AS amount,si.occurred_at,l.bound_at,j.id AS journal_id,CASE WHEN rev.id IS NOT NULL THEN 'reversed' WHEN ent.id IS NOT NULL THEN 'posted' ELSE j.status END AS journal_status,
          CASE WHEN l.binding_kind='payroll_payment' THEN finance.payroll_payment_source_valid(si.facility_id,si.id,cb.id)
               WHEN l.binding_kind='payer_overpayment' THEN finance.payer_overpayment_source_valid(si.facility_id,si.id,cb.id)
               WHEN l.binding_kind='supplier_payment' THEN finance.supplier_payment_source_valid(si.facility_id,si.id,cb.id)
               WHEN l.binding_kind='bank_transfer' THEN finance.bank_transfer_source_valid(si.facility_id,si.id,ca.code) WHEN cb.kind='cash' AND l.binding_kind='receipt' THEN finance.cash_bank_receipt_source_valid(si.facility_id,si.id,ca.code) WHEN cb.kind='cash' THEN finance.cash_bank_refund_source_valid(si.facility_id,si.id,ca.code) WHEN l.binding_kind='receipt' THEN finance.bank_receipt_source_valid(si.facility_id,si.id,ca.code) ELSE finance.bank_refund_source_valid(si.facility_id,si.id,ca.code) END AS source_valid
        FROM links l JOIN finance.settlement_intents si ON si.id=l.settlement_id AND si.facility_id=?
        LEFT JOIN revenue.billing_payments p ON p.id=si.payment_id AND p.facility_id=si.facility_id
        JOIN finance.cash_bank_accounts cb ON cb.id=? AND cb.facility_id=si.facility_id
        JOIN finance.accounts ca ON ca.id=cb.coa_account_id AND ca.facility_id=cb.facility_id
        LEFT JOIN finance.journals j ON j.facility_id=si.facility_id AND j.source_kind='settlement' AND j.source_id=si.id AND j.status NOT IN ('cancelled','withdrawn')
 LEFT JOIN finance.native_ledger_entries ent ON ent.facility_id=si.facility_id AND ent.journal_id=j.id AND ent.source_kind='settlement' AND ent.source_id=si.id
 LEFT JOIN finance.native_ledger_reversals rev ON rev.facility_id=ent.facility_id AND rev.original_entry_id=ent.id
        ORDER BY si.occurred_at DESC,l.binding_id DESC LIMIT ? OFFSET ?`, id, p.FacilityID, id, p.FacilityID, id, p.FacilityID, id, p.FacilityID, id, p.FacilityID, id, p.FacilityID, p.FacilityID, id, limit, offset).Scan(&rows).Error; e != nil {
			return e
		}
		for i := range rows {
			if !rows[i].SourceValid {
				return conflict("Sumber kaitan tidak lagi cocok; periksa sebelum menggunakan daftar.")
			}
			if cutoff != nil {
				relation := "at_or_after"
				if rows[i].OccurredAt.Before(cutoff.CutoffAt) {
					relation = "before"
				}
				rows[i].CutoffRelation = &relation
			}
		}
		return receiptBindingAudit(r, tx, p, "finance.cash_bank_activity.list", id)
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset, "cutoff": cutoff})
}
