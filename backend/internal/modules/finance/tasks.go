package finance

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/worklist"
	"gorm.io/gorm"
)

// Reuse the reconciliation projection so reversed and posted journals are
// never considered open on account of their source's native_pending flag.
func JournalTasks(tx *gorm.DB, p identityapi.Principal, list *worklist.List) error {
	makeDraft, review, post := p.HasPermission("finance.write"), p.HasPermission("finance.review"), p.HasPermission("finance.post")
	if !p.HasPermission("finance.read") || !(makeDraft || review || post) {
		return nil
	}
	if p.MFAEnabled && p.MFAAuthenticated && (makeDraft || review) {
		if err := list.Collect(tx, `SELECT CASE WHEN q.status IN ('accrual_due','payment_due') THEN 'payroll_finance_prepare' ELSE 'payroll_finance_review' END AS key,
      q.approved_at AS updated_at,q.id::text AS target_id
    FROM finance.payroll_queue q WHERE q.facility_id=? AND ?::uuid NOT IN (q.created_by,q.approved_by)
    AND ((? AND q.status IN ('accrual_due','payment_due')) OR
         (? AND q.status IN ('accrual_submitted','payment_submitted') AND q.submitted_by<>?))`,
			p.FacilityID, p.ID, makeDraft, review, p.ID); err != nil {
			return err
		}
	}
	if err := list.Collect(tx, sourceJournalQueueCTE+`
        SELECT CASE WHEN l.journal_id IS NULL THEN 'journal_prepare'
            WHEN l.journal_status='submitted' THEN 'journal_review' ELSE 'journal_post' END AS key,
            coalesce(j.updated_at,l.source_created_at) AS updated_at,'' AS target_id
        FROM linked l LEFT JOIN finance.journals j ON j.facility_id=? AND j.id=l.journal_id
        WHERE (? AND l.journal_id IS NULL)
        OR (? AND l.journal_status='submitted' AND j.created_by<>? AND j.last_edited_by<>? AND j.submitted_by IS DISTINCT FROM ?)
        OR (? AND l.journal_status='approved')`, p.FacilityID, p.FacilityID, p.FacilityID, makeDraft, review, p.ID, p.ID, p.ID, post); err != nil {
		return err
	}
	if makeDraft || review {
		if err := list.Collect(tx, `SELECT CASE WHEN v.status='submitted' THEN 'stock_cost_review' ELSE 'stock_cost_prepare' END AS key,
            coalesce(v.reviewed_at,v.submitted_at,v.occurred_at) AS updated_at,v.movement_id::text AS target_id
          FROM finance.inventory_valuation_worklist v
          WHERE v.facility_id=? AND v.source_domain IN ('supply.count','supply.disposal')
            AND ((? AND v.status IN ('pending','returned')) OR (? AND v.status='submitted' AND v.submitted_by<>?))`,
			p.FacilityID, makeDraft, review, p.ID); err != nil {
			return err
		}
	}
	if review {
		if err := list.Collect(tx, `
          SELECT 'book_review' AS key, book_requested_at AS updated_at,'' AS target_id
          FROM finance.periods WHERE facility_id=? AND book_requested_by<>?
          UNION ALL SELECT 'asset_review',created_at,'' FROM finance.fixed_asset_documents
          WHERE facility_id=? AND status='submitted' AND created_by<>?
          UNION ALL SELECT 'supplier_review',created_at,'' FROM finance.supplier_documents
          WHERE facility_id=? AND status='submitted' AND created_by<>?`,
			p.FacilityID, p.ID, p.FacilityID, p.ID, p.FacilityID, p.ID); err != nil {
			return err
		}
	}
	if makeDraft {
		return list.Collect(tx, `SELECT 'depreciation_due' AS key,
          next_due::timestamp AT TIME ZONE 'Asia/Jakarta' AS updated_at, '' AS target_id
          FROM finance.fixed_asset_schedule WHERE facility_id=? AND
          next_due <= (transaction_timestamp() AT TIME ZONE 'Asia/Jakarta')::date`, p.FacilityID)
	}
	return nil
}
