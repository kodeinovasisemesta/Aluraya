package finance

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

type supplierDocument struct {
	ReturnID         string          `json:"return_id,omitempty"`
	ReturnReference  string          `json:"return_reference,omitempty"`
	ReturnReceiptID  string          `json:"return_receipt_id,omitempty"`
	ID               string          `json:"id"`
	Kind             string          `json:"kind"`
	Status           string          `json:"status"`
	Version          int64           `json:"version"`
	Amount           string          `json:"amount"`
	Reference        string          `json:"reference"`
	SupplierCode     string          `json:"supplier_code"`
	SupplierName     string          `json:"supplier_name"`
	InvoiceDate      string          `json:"invoice_date,omitempty"`
	DueDate          string          `json:"due_date,omitempty"`
	InvoiceID        string          `json:"invoice_id,omitempty"`
	InvoiceReference string          `json:"invoice_reference,omitempty"`
	MovementIDs      json.RawMessage `json:"movement_ids" gorm:"column:movement_ids;type:jsonb"`
	Receipts         json.RawMessage `json:"receipts" gorm:"type:jsonb"`
	PreviousAmount   string          `json:"previous_amount,omitempty"`
	CorrectedAmount  string          `json:"corrected_amount,omitempty"`
	CashAccountID    string          `json:"cash_account_id,omitempty"`
	CashAccountCode  string          `json:"cash_account_code,omitempty"`
	StatementID      string          `json:"statement_id,omitempty"`
	DebitAccount     string          `json:"debit_account"`
	CreditAccount    string          `json:"credit_account"`
	DebitDimension   string          `json:"debit_dimension"`
	CreditDimension  string          `json:"credit_dimension"`
	EvidenceRef      string          `json:"evidence_ref"`
	ReviewRef        string          `json:"review_ref,omitempty"`
	Mine             bool            `json:"mine"`
	OccurredAt       time.Time       `json:"occurred_at"`
	CreatedAt        time.Time       `json:"created_at"`
	ReviewedAt       *time.Time      `json:"reviewed_at,omitempty"`
	SettlementID     string          `json:"settlement_id,omitempty"`
	JournalStatus    string          `json:"journal_status,omitempty"`
	Outstanding      string          `json:"outstanding"`
	Available        string          `json:"available"`
}

type supplierReceipt struct {
	PoNumber         string    `json:"po_number,omitempty"`
	ReceiptNumber    string    `json:"receipt_number,omitempty"`
	SupplierCode     string    `json:"supplier_code,omitempty"`
	SupplierName     string    `json:"supplier_name,omitempty"`
	PurchaseKind     string    `json:"purchase_kind,omitempty"`
	UnitPrice        string    `json:"unit_price,omitempty"`
	MovementID       string    `json:"movement_id"`
	ItemCode         string    `json:"item_code"`
	ItemName         string    `json:"item_name"`
	BatchCode        string    `json:"batch_code"`
	LocationCode     string    `json:"location_code"`
	Delta            string    `json:"delta"`
	Amount           string    `json:"amount"`
	InventoryAccount string    `json:"inventory_account"`
	ClearingAccount  string    `json:"clearing_account"`
	OccurredAt       time.Time `json:"occurred_at"`
	CanCorrect       bool      `json:"can_correct"`
}

type supplierFund struct {
	CashAccountID string    `json:"cash_account_id"`
	Code          string    `json:"code"`
	Name          string    `json:"name"`
	Kind          string    `json:"kind"`
	COACode       string    `json:"coa_code" gorm:"column:coa_code"`
	CutoffAt      time.Time `json:"cutoff_at"`
	StatementID   string    `json:"statement_id,omitempty"`
	Reference     string    `json:"reference,omitempty"`
	BookedDate    string    `json:"booked_date,omitempty"`
	Amount        string    `json:"amount,omitempty"`
}

type supplierSummary struct {
	Credited       string `json:"credited"`
	Outstanding    string `json:"outstanding"`
	Overdue        string `json:"overdue"`
	Paid           string `json:"paid"`
	PostedPayable  string `json:"posted_payable"`
	Difference     string `json:"difference"`
	SubmittedCount int64  `json:"submitted_count"`
	UnpostedCount  int64  `json:"unposted_count"`
}

// Include only native ledger lines attributed to the originating liability.
// A reservation changes spendable balance, never the recognized liability.
const supplierSummarySQL = `WITH totals AS (
 SELECT coalesce(sum(b.outstanding),0.0000) AS outstanding,
   coalesce(sum(b.outstanding) FILTER (WHERE b.due_date<(now() AT TIME ZONE 'Asia/Jakarta')::date),0.0000) AS overdue,
   coalesce(sum(d.amount) FILTER (WHERE d.kind='supplier_payment' AND d.status='approved'),0.0000) AS paid,
   coalesce(sum(d.amount) FILTER (WHERE d.kind='supplier_credit' AND d.status='approved'),0.0000) AS credited,
   coalesce(sum(posted.net),0.0000) AS posted_payable,
   count(*) FILTER (WHERE d.status='submitted') AS submitted_count,
   count(*) FILTER (WHERE d.status='approved' AND e.id IS NULL) AS unposted_count
 FROM finance.supplier_documents d
 LEFT JOIN finance.supplier_balances b ON b.facility_id=d.facility_id AND b.id=d.id
 LEFT JOIN finance.settlement_intents s ON s.facility_id=d.facility_id AND s.kind=d.kind AND s.source_id=d.id
 LEFT JOIN finance.native_ledger_entries e ON e.facility_id=s.facility_id AND e.source_id=s.id AND e.source_kind='settlement'
 LEFT JOIN LATERAL (
   SELECT sum((line->>'cr')::numeric-(line->>'dr')::numeric) AS net
   FROM jsonb_array_elements(e.lines) line
   WHERE line->>'dimension'='supplier_payable' AND line->>'account_id'=
     (CASE d.kind WHEN 'supplier_invoice' THEN d.credit_account_id WHEN 'supplier_payment' THEN d.debit_account_id WHEN 'supplier_credit' THEN d.debit_account_id END)::text
 ) posted ON true
 WHERE d.facility_id=? AND d.status<>'returned'
) SELECT *,outstanding-posted_payable AS difference FROM totals`

func supplierRows(tx *gorm.DB, p identityapi.Principal) *gorm.DB {
	return tx.Table("finance.supplier_documents d").
		Select(`d.id,d.kind,d.status,d.version,d.amount,d.reference,d.supplier_code,d.supplier_name,d.invoice_date::text AS invoice_date,
    d.return_id,rt.reference AS return_reference,rt.receipt_id AS return_receipt_id,d.due_date::text AS due_date,d.invoice_id,inv.reference AS invoice_reference,to_jsonb(d.movement_ids) AS movement_ids,d.receipts,
    d.previous_amount,d.corrected_amount,d.cash_account_id,cb.code AS cash_account_code,d.statement_id,
    dr.code AS debit_account,cr.code AS credit_account,d.debit_dimension,d.credit_dimension,d.evidence_ref,d.review_ref,
    d.created_by=? AS mine,d.occurred_at,d.created_at,d.reviewed_at,s.id AS settlement_id,
    CASE WHEN e.id IS NOT NULL THEN 'posted' ELSE j.status END AS journal_status,
    coalesce(b.outstanding,0.0000) AS outstanding,coalesce(b.available,0.0000) AS available`, p.ID).
		Joins("JOIN finance.accounts dr ON dr.facility_id=d.facility_id AND dr.id=d.debit_account_id").
		Joins("JOIN finance.accounts cr ON cr.facility_id=d.facility_id AND cr.id=d.credit_account_id").
		Joins("LEFT JOIN supply.purchase_returns rt ON rt.facility_id=d.facility_id AND rt.id=d.return_id").
		Joins("LEFT JOIN finance.supplier_documents inv ON inv.facility_id=d.facility_id AND inv.id=d.invoice_id").
		Joins("LEFT JOIN finance.cash_bank_accounts cb ON cb.facility_id=d.facility_id AND cb.id=d.cash_account_id").
		Joins("LEFT JOIN finance.supplier_balances b ON b.facility_id=d.facility_id AND b.id=d.id").
		Joins("LEFT JOIN finance.settlement_intents s ON s.facility_id=d.facility_id AND s.source_id=d.id AND s.kind=d.kind").
		Joins("LEFT JOIN finance.journals j ON j.facility_id=s.facility_id AND j.source_id=s.id AND j.source_kind='settlement' AND j.status NOT IN ('withdrawn','cancelled')").
		Joins("LEFT JOIN finance.native_ledger_entries e ON e.facility_id=s.facility_id AND e.source_kind='settlement' AND e.source_id=s.id").
		Where("d.facility_id=?", p.FacilityID)
}

func supplierAudit(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, id string) error {
	return audit.Record(r.Context(), tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID,
		Action: "finance.supplier_document." + action, ObjectType: "finance_supplier_document", ObjectID: id,
		RequestID: httpserver.RequestID(r.Context()), Outcome: "success"})
}

func supplierPage[T any](q *gorm.DB, result map[string]any, limit, offset int) error {
	rows := []T{}
	if err := q.Limit(limit + 1).Offset(offset).Find(&rows).Error; err != nil {
		return err
	}
	result["has_more"] = len(rows) > limit
	result["items"] = rows[:min(len(rows), limit)]
	return nil
}

func (s *Service) listSupplierDocuments(view string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		limit, offset, err := page(r)
		if err != nil {
			failure(w, err)
			return
		}
		query := r.URL.Query()
		search := strings.TrimSpace(query.Get("q"))
		if utf8.RuneCountInString(search) > 120 || strings.ContainsRune(search, 0) {
			failure(w, invalid("Gunakan maksimal 120 karakter pencarian."))
			return
		}
		statementID := query.Get("statement_id")
		if statementID != "" && (view != "list" || !finUUID.MatchString(statementID)) {
			failure(w, invalid("ID mutasi bank tidak valid."))
			return
		}
		receiptID := query.Get("receipt_id")
		if receiptID != "" && (!finUUID.MatchString(receiptID) || view == "funds") {
			failure(w, invalid("ID penerimaan tidak valid."))
			return
		}
		result := map[string]any{"limit": limit, "offset": offset}
		err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			var listErr error
			switch view {
			case "receipts":
				q := tx.Table("finance.supplier_receipts").Where("facility_id=?", p.FacilityID)
				if receiptID != "" {
					q = q.Where("movement_id=?", receiptID)
				}
				if search != "" {
					q = q.Where("(strpos(lower(item_code),lower(?))>0 OR strpos(lower(batch_code),lower(?))>0 OR strpos(lower(po_number),lower(?))>0 OR strpos(lower(receipt_number),lower(?))>0 OR strpos(lower(supplier_name),lower(?))>0)", search, search, search, search, search)
				}
				listErr = supplierPage[supplierReceipt](q.Order("occurred_at DESC,movement_id"), result, limit, offset)
			case "returns":
				q := creditCandidates(tx, p.FacilityID, receiptID, search)
				listErr = supplierPage[creditCandidate](q, result, limit, offset)
			case "funds":
				q := tx.Table("finance.supplier_funds").Where("facility_id=?", p.FacilityID)
				if search != "" {
					q = q.Where("(strpos(lower(code),lower(?))>0 OR strpos(lower(reference),lower(?))>0)", search, search)
				}
				listErr = supplierPage[supplierFund](q.Order("code,booked_date DESC,statement_id"), result, limit, offset)
			default:
				q := supplierRows(tx, p)
				if statementID != "" {
					q = q.Where("d.statement_id=?", statementID)
				}
				if receiptID != "" {
					q = q.Where("(?=ANY(d.movement_ids) OR ?=ANY(inv.movement_ids))", receiptID, receiptID)
				}
				if invoiceID := query.Get("invoice_id"); invoiceID != "" {
					if !finUUID.MatchString(invoiceID) {
						return invalid("ID faktur pemasok tidak valid.")
					}
					q = q.Where("d.invoice_id=?", invoiceID)
				}
				switch kind := query.Get("kind"); kind {
				case "", "all":
				case "supplier_invoice", "supplier_payment", "price_correction", "supplier_credit":
					q = q.Where("d.kind=?", kind)
				default:
					return invalid("Jenis dokumen tidak dikenal.")
				}
				switch status := query.Get("status"); status {
				case "", "all":
				case "submitted", "approved", "returned":
					q = q.Where("d.status=?", status)
				case "open":
					q = q.Where("b.outstanding>0")
				case "overdue":
					q = q.Where("b.outstanding>0 AND b.due_date<(now() AT TIME ZONE 'Asia/Jakarta')::date")
				case "unposted":
					q = q.Where("d.status='approved' AND e.id IS NULL")
				default:
					return invalid("Status dokumen tidak dikenal.")
				}
				if search != "" {
					q = q.Where(`(strpos(lower(d.supplier_code),lower(?))>0 OR strpos(lower(d.supplier_name),lower(?))>0
     OR strpos(lower(d.reference),lower(?))>0 OR strpos(lower(inv.reference),lower(?))>0 OR strpos(lower(rt.reference),lower(?))>0)`, search, search, search, search, search)
				}
				var summary supplierSummary
				if e := tx.Raw(supplierSummarySQL, p.FacilityID).Scan(&summary).Error; e != nil {
					return e
				}
				result["summary"] = summary
				listErr = supplierPage[supplierDocument](q.Order("d.created_at DESC,d.id DESC"), result, limit, offset)
			}
			if listErr != nil {
				return listErr
			}
			return supplierAudit(r, tx, p, view, "")
		}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
		if err != nil {
			failure(w, err)
			return
		}
		respond(w, http.StatusOK, result)
	}
}
