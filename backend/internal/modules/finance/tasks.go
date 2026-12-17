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
