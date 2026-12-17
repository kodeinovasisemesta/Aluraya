package finance

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

// Each row follows one physical delivery. Invoice and payment amounts are
// invoice-wide, never allocations to sum across the receipts of a shared bill.
type procurementRow struct {
	RequisitionID     string          `json:"requisition_id,omitempty"`
	RequestNumber     string          `json:"request_number,omitempty"`
	CenterCode        string          `json:"center_code,omitempty"`
	Returns           json.RawMessage `json:"returns" gorm:"type:jsonb"`
	ReceiptID         string          `json:"receipt_id"`
	ReceiptNumber     string          `json:"receipt_number"`
	PoID              string          `json:"po_id"`
	PoNumber          string          `json:"po_number"`
	SupplierCode      string          `json:"supplier_code"`
	SupplierName      string          `json:"supplier_name"`
	ItemCode          string          `json:"item_code"`
	ItemName          string          `json:"item_name"`
	Kind              string          `json:"kind"`
	BatchCode         string          `json:"batch_code"`
	SerialNumber      string          `json:"serial_number,omitempty"`
	LocationCode      string          `json:"location_code"`
	Quantity          string          `json:"quantity"`
	UnitPrice         string          `json:"unit_price"`
	Amount            string          `json:"amount"`
	OccurredAt        time.Time       `json:"occurred_at"`
	RecognitionStatus string          `json:"recognition_status"`
	AssetCode         string          `json:"asset_code,omitempty"`
	ReceiptSourceID   string          `json:"receipt_source_id,omitempty"`
	ReceiptEntryID    string          `json:"receipt_entry_id,omitempty"`
	InvoiceID         string          `json:"invoice_id,omitempty"`
	InvoiceStatus     string          `json:"invoice_status,omitempty"`
	InvoiceReference  string          `json:"invoice_reference,omitempty"`
	InvoiceAmount     string          `json:"invoice_amount,omitempty"`
	Outstanding       string          `json:"outstanding,omitempty"`
	InvoiceSourceID   string          `json:"invoice_source_id,omitempty"`
	InvoiceEntryID    string          `json:"invoice_entry_id,omitempty"`
	Payments          json.RawMessage `json:"payments" gorm:"type:jsonb"`
}

// Page before expanding payments. The same source validity check is used by
// Kas & Bank. Matching evidence does not imply posting, or vice versa.
const procurementSQL = `WITH receipts AS (
 SELECT r.*,pr.id AS requisition_id,pr.request_number,c.code AS center_code
 FROM supply.procurement_receipts r
 JOIN supply.purchase_orders po ON po.id=r.po_id AND po.facility_id=r.facility_id
 LEFT JOIN supply.purchase_requisitions pr ON pr.id=po.requisition_id AND pr.facility_id=r.facility_id
 LEFT JOIN supply.purchase_budgets bu ON bu.id=pr.budget_id AND bu.facility_id=r.facility_id
 LEFT JOIN supply.cost_centers c ON c.id=bu.center_id AND c.facility_id=r.facility_id
 WHERE r.facility_id=?
 AND (?::uuid IS NULL OR r.receipt_id=?::uuid)
 AND (?='' OR strpos(lower(r.po_number),lower(?))>0 OR strpos(lower(r.receipt_number),lower(?))>0
    OR strpos(lower(r.supplier_name),lower(?))>0 OR strpos(lower(r.item_code),lower(?))>0
    OR strpos(lower(r.supplier_code),lower(?))>0 OR strpos(lower(r.serial_number),lower(?))>0
    OR strpos(lower(pr.request_number),lower(?))>0 OR strpos(lower(c.code),lower(?))>0
    OR EXISTS (SELECT FROM supply.purchase_returns t WHERE t.facility_id=r.facility_id
      AND t.receipt_id=r.receipt_id AND strpos(lower(t.reference),lower(?))>0))
 ORDER BY r.occurred_at DESC,r.receipt_id LIMIT ? OFFSET ?
)
SELECT r.requisition_id,r.request_number,r.center_code,coalesce(rt.items,'[]'::jsonb) AS returns,
 r.receipt_id,r.receipt_number,r.po_id,r.po_number,r.supplier_code,r.supplier_name,r.item_code,r.item_name,
 r.kind,r.batch_code,r.serial_number,r.location_code,r.quantity,r.unit_price,r.amount,r.occurred_at,
 coalesce(v.status,a.status,'pending') AS recognition_status,a.code AS asset_code,
 rs.id AS receipt_source_id,re.id AS receipt_entry_id,
 d.id AS invoice_id,d.status AS invoice_status,d.reference AS invoice_reference,d.amount AS invoice_amount,
 b.outstanding,fs.id AS invoice_source_id,fe.id AS invoice_entry_id,coalesce(p.items,'[]'::jsonb) AS payments
FROM receipts r
LEFT JOIN finance.inventory_valuations v ON r.kind='inventory' AND v.facility_id=r.facility_id AND v.movement_id=r.receipt_id
LEFT JOIN finance.fixed_asset_documents a ON r.kind='asset' AND a.facility_id=r.facility_id AND a.receipt_id=r.receipt_id AND a.status<>'returned'
LEFT JOIN finance.settlement_intents rs ON rs.facility_id=r.facility_id AND
 ((rs.kind='inventory_cost' AND rs.source_id=v.movement_id) OR (rs.kind='asset_opening' AND rs.source_id=a.id))
LEFT JOIN finance.native_ledger_entries re ON re.facility_id=r.facility_id AND re.source_kind='settlement' AND re.source_id=rs.id
LEFT JOIN finance.supplier_documents d ON d.facility_id=r.facility_id AND d.kind='supplier_invoice'
 AND d.status<>'returned' AND d.movement_ids @> ARRAY[r.receipt_id]
LEFT JOIN finance.supplier_balances b ON b.facility_id=d.facility_id AND b.id=d.id
LEFT JOIN finance.settlement_intents fs ON fs.facility_id=d.facility_id AND fs.kind='supplier_invoice' AND fs.source_id=d.id
LEFT JOIN finance.native_ledger_entries fe ON fe.facility_id=d.facility_id AND fe.source_kind='settlement' AND fe.source_id=fs.id
LEFT JOIN LATERAL (
 SELECT jsonb_agg(jsonb_build_object(
   'id',pay.id,'reference',pay.reference,'status',pay.status,'amount',pay.amount::text,
   'method',pay.credit_dimension,'statement_id',pay.statement_id,'account_code',cb.code,'cash_account_id',cb.id,
   'source_id',ps.id,'entry_id',pe.id,'matched',pay.status='approved' AND
     finance.supplier_payment_source_valid(pay.facility_id,ps.id,pay.cash_account_id)
 ) ORDER BY pay.created_at,pay.id) AS items
 FROM finance.supplier_documents pay
 JOIN finance.cash_bank_accounts cb ON cb.facility_id=pay.facility_id AND cb.id=pay.cash_account_id
 LEFT JOIN finance.settlement_intents ps ON ps.facility_id=pay.facility_id AND ps.kind='supplier_payment' AND ps.source_id=pay.id
 LEFT JOIN finance.native_ledger_entries pe ON pe.facility_id=pay.facility_id AND pe.source_kind='settlement' AND pe.source_id=ps.id
 WHERE pay.facility_id=d.facility_id AND pay.invoice_id=d.id AND pay.kind='supplier_payment' AND pay.status<>'returned'
) p ON true
LEFT JOIN LATERAL (
 SELECT jsonb_agg(jsonb_build_object(
   'id',t.id,'reference',t.reference,'receipt_id',t.receipt_id,'status',t.status,
   'quantity',t.quantity::text,'amount',t.amount::text,'movement_id',t.movement_id,
   'valuation_status',val.status,'valuation_source_id',vs.id,'valuation_entry_id',ve.id,
   'credit_reference',cd.reference,'credit_status',cd.status,'credit_source_id',cs.id,'credit_entry_id',ce.id
 ) ORDER BY t.created_at,t.id) AS items
 FROM supply.purchase_returns t
 LEFT JOIN finance.inventory_valuations val ON val.facility_id=t.facility_id AND val.movement_id=t.movement_id
 LEFT JOIN finance.settlement_intents vs ON vs.facility_id=t.facility_id AND vs.kind='inventory_cost' AND vs.source_id=t.movement_id
 LEFT JOIN finance.native_ledger_entries ve ON ve.facility_id=t.facility_id AND ve.source_kind='settlement' AND ve.source_id=vs.id
 LEFT JOIN finance.supplier_documents cd ON cd.facility_id=t.facility_id AND cd.return_id=t.id AND cd.status<>'returned'
 LEFT JOIN finance.settlement_intents cs ON cs.facility_id=t.facility_id AND cs.kind='supplier_credit' AND cs.source_id=cd.id
 LEFT JOIN finance.native_ledger_entries ce ON ce.facility_id=t.facility_id AND ce.source_kind='settlement' AND ce.source_id=cs.id
 WHERE t.facility_id=d.facility_id AND t.invoice_id=d.id AND t.status<>'returned'
) rt ON true
ORDER BY r.occurred_at DESC,r.receipt_id`

func (s *Service) listProcurement(w http.ResponseWriter, r *http.Request) {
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
	var receipt *string
	if id := query.Get("receipt_id"); id != "" {
		if !finUUID.MatchString(id) {
			failure(w, invalid("ID penerimaan tidak valid."))
			return
		}
		receipt = &id
	}
	rows := []procurementRow{}
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := tx.Raw(procurementSQL, p.FacilityID, receipt, receipt, search, search, search, search, search, search, search, search, search, search, limit+1, offset).Scan(&rows).Error; e != nil {
			return e
		}
		return supplierAudit(r, tx, p, "procurement", "")
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, 200, map[string]any{"items": rows[:min(limit, len(rows))], "limit": limit, "offset": offset, "has_more": len(rows) > limit})
}
