package finance

import (
	"context"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	"gorm.io/gorm"
)

// VisitFinance accepts only owner-projected IDs. A native_pending source can
// already be posted or reversed. Use the same precedence as reconciliation.
func (s *Service) VisitFinance(ctx context.Context, tx *gorm.DB, facility string, intentIDs, invoiceIDs []string) (*frontdeskapi.VisitFinance, error) {
	result := &frontdeskapi.VisitFinance{Sources: []frontdeskapi.VisitJournalSource{}}
	if len(intentIDs) == 0 && len(invoiceIDs) == 0 {
		return result, nil
	}
	var rows []struct {
		frontdeskapi.VisitJournalSource `gorm:"embedded"`
		IsReceipt, IsLinked             bool
	}
	err := tx.WithContext(ctx).Raw(`WITH sources AS (
		SELECT facility_id,'intent'::text AS source_kind,id AS source_id,created_at,
			false AS is_receipt,false AS is_linked
		FROM finance.posting_intents WHERE facility_id=? AND id IN ? AND status='native_pending'
		UNION ALL
		SELECT si.facility_id,'settlement'::text,si.id,si.created_at,
			rc.id IS NOT NULL, (rb.id IS NOT NULL OR tr.id IS NOT NULL)
		FROM finance.settlement_intents si
		LEFT JOIN revenue.billing_payments p ON p.facility_id=si.facility_id AND p.id=si.payment_id AND p.invoice_id=si.invoice_id
			AND p.kind='invoice' AND p.status='confirmed' AND si.kind IN ('cash_receipt','digital_receipt','bank_receipt')
		LEFT JOIN revenue.billing_receipts rc ON rc.facility_id=p.facility_id AND rc.payment_id=p.id
		LEFT JOIN finance.cash_bank_receipt_bindings rb ON rb.facility_id=si.facility_id AND rb.settlement_id=si.id AND rb.status='active'
		LEFT JOIN finance.payer_remittances tr ON si.kind='bank_receipt' AND tr.id=p.bank_transfer_id AND tr.facility_id=si.facility_id AND tr.status='confirmed'
		WHERE si.facility_id=? AND si.invoice_id IN ? AND si.status='native_pending'
	)
	SELECT s.source_kind,s.source_id,s.is_receipt,s.is_linked,j.id AS journal_id,e.id AS entry_id,r.id AS reversal_id,
		e.total_dr::text AS total_dr,e.total_cr::text AS total_cr,
		CASE WHEN r.id IS NOT NULL THEN 'reversed' WHEN e.id IS NOT NULL THEN 'posted' ELSE COALESCE(j.status,'none') END AS status
	FROM sources s
	LEFT JOIN finance.journals j ON j.facility_id=s.facility_id AND j.source_kind=s.source_kind AND j.source_id=s.source_id
		AND j.status NOT IN ('cancelled','withdrawn')
	LEFT JOIN finance.native_ledger_entries e ON e.facility_id=j.facility_id AND e.journal_id=j.id AND e.source_kind=s.source_kind AND e.source_id=s.source_id
	LEFT JOIN finance.native_ledger_reversals r ON r.facility_id=e.facility_id AND r.original_entry_id=e.id
	ORDER BY s.created_at,s.source_kind,s.source_id`, facility, intentIDs, facility, invoiceIDs).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result.Sources = append(result.Sources, row.VisitJournalSource)
		if row.IsReceipt {
			result.CashTotal++
			if row.IsLinked {
				result.CashLinked++
			}
		}
	}
	return result, nil
}
