package revenue

import (
	"database/sql"
	"net/http"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

// draftVoidQueueRow intentionally contains no patient identifiers or clinical
// snapshots. It is a worklist hint, never a substitute for the review guard.
type draftVoidQueueRow struct {
	ID               string    `json:"id"`
	InvoiceID        string    `json:"invoice_id"`
	Kind             string    `json:"kind"`
	Status           string    `json:"status"`
	Version          int64     `json:"version"`
	CreatedBy        string    `json:"created_by"`
	CreatedAt        time.Time `json:"created_at"`
	Reason           string    `json:"reason"`
	EvidenceRef      string    `json:"evidence_ref"`
	PatientAmount    string    `json:"patient_amount"`
	PayerAmount      string    `json:"payer_amount"`
	PharmacyReturnID *string   `json:"pharmacy_return_id"`
	InvoiceNumber    string    `json:"invoice_number"`
	InvoiceStatus    string    `json:"invoice_status"`
	InvoiceCreator   string    `json:"-"`
	NeverIssued      bool      `json:"-"`
	HasLines         bool      `json:"-"`
	HasNonDirect     bool      `json:"-"`
	Reviewability    string    `json:"reviewability" gorm:"-"`
	ReviewMessage    string    `json:"review_message" gorm:"-"`
}

func classifyDraftVoid(row *draftVoidQueueRow, actor string) {
	switch {
	case row.InvoiceStatus != "draft" || !row.NeverIssued:
		row.Reviewability = "not_draft"
		row.ReviewMessage = "Invoice tidak lagi draft atau pernah diterbitkan; teruskan kepada petugas koreksi Billing berwenang."
	case !row.HasLines || row.HasNonDirect || row.PharmacyReturnID != nil:
		row.Reviewability = "non_direct"
		row.ReviewMessage = "Invoice paket atau sumber belum lengkap; teruskan kepada petugas koreksi Billing berwenang."
	case row.CreatedBy == actor:
		row.Reviewability = "self_request"
		row.ReviewMessage = "Pengaju tidak dapat meninjau permintaannya sendiri."
	case row.InvoiceCreator == actor:
		row.Reviewability = "self_creator"
		row.ReviewMessage = "Pembuat invoice tidak dapat meninjau pembatalannya sendiri."
	default:
		row.Reviewability = "ready"
		row.ReviewMessage = "Periksa identitas, sumber dan bukti terkini sebelum memutuskan."
	}
}

// listDraftVoidQueue returns pending voids, including cases outside this
// reviewer's authority, so legacy exceptions can be handed to another owner.
// Pagination is applied before classification and no total is inferred.
func (s *BillingService) listDraftVoidQueue(w http.ResponseWriter, r *http.Request) {
	p, ok := bPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, err := chargePage(r)
	if err != nil {
		bFailure(w, err)
		return
	}
	rows := []draftVoidQueueRow{}
	hasMore := false
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		ctx := r.Context()
		if err := identityapi.ValidateUser(ctx, tx, p.FacilityID, p.ID); err != nil {
			return bForbidden("Akun petugas tidak aktif pada fasilitas ini.")
		}
		// EXISTS checks match draftVoidReviewScope, and operate on only the
		// bounded page of rows. Billing's existing pending-void facility index
		// restricts the parent relation before ordering and paging.
		err := tx.Raw(`
			WITH pending AS MATERIALIZED (
			    SELECT id, facility_id, invoice_id, kind, status, version, created_by,
			           created_at, reason, evidence_ref, patient_amount, payer_amount, pharmacy_return_id
			    FROM revenue.billing_adjustments
			    WHERE facility_id = ? AND kind = 'void' AND status = 'pending'
			    ORDER BY created_at DESC, id DESC
			    LIMIT ? OFFSET ?
			)
			SELECT a.id, a.invoice_id, a.kind, a.status, a.version, a.created_by,
			       a.created_at, a.reason, a.evidence_ref,
			       a.patient_amount::text AS patient_amount, a.payer_amount::text AS payer_amount,
			       a.pharmacy_return_id, i.number AS invoice_number, i.status AS invoice_status,
			       i.created_by AS invoice_creator, (i.issued_at IS NULL) AS never_issued,
			       EXISTS (SELECT 1 FROM revenue.billing_invoice_lines l
			               WHERE l.facility_id = a.facility_id AND l.invoice_id = a.invoice_id) AS has_lines,
			       EXISTS (SELECT 1 FROM revenue.billing_invoice_lines l
			               WHERE l.facility_id = a.facility_id AND l.invoice_id = a.invoice_id
			                 AND (l.kind <> 'charge' OR l.charge_id IS NULL OR l.package_group_id IS NOT NULL)) AS has_non_direct
			FROM pending a
			JOIN revenue.billing_invoices i ON i.id = a.invoice_id AND i.facility_id = a.facility_id
			ORDER BY a.created_at DESC, a.id DESC`, p.FacilityID, limit+1, offset).Scan(&rows).Error
		if err != nil {
			return err
		}
		if len(rows) > limit {
			hasMore = true
			rows = rows[:limit]
		}
		for i := range rows {
			classifyDraftVoid(&rows[i], p.ID)
		}
		return s.event(ctx, tx, p, "draft_void_queue_read", "draft_void_queue", "", 0, nil, httpserver.RequestID(ctx))
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		bFailure(w, err)
		return
	}
	revRespond(w, http.StatusOK, map[string]any{"items": rows, "limit": limit, "offset": offset, "has_more": hasMore})
}
