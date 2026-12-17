package supply

import (
	"context"
	"encoding/json"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/decimal"
	"gorm.io/gorm"
)

type supplierInput struct {
	IdempotencyKey string `json:"idempotency_key"`
	Code           string `json:"code"`
	Name           string `json:"name"`
	EvidenceRef    string `json:"evidence_ref"`
}

type purchaseInput struct {
	IdempotencyKey string              `json:"idempotency_key"`
	SupplierID     string              `json:"supplier_id"`
	PONumber       string              `json:"po_number"`
	EvidenceRef    string              `json:"evidence_ref"`
	Lines          []purchaseLineInput `json:"lines"`
	requisitionID  string              // assigned by the server only when converting an award
}

type purchaseLineInput struct {
	ItemID    string `json:"item_id"`
	Kind      string `json:"kind"`
	Quantity  string `json:"quantity"`
	UnitPrice string `json:"unit_price"`
}

type purchaseDecision struct {
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
	Reason         string `json:"reason"`
}

type purchaseDelivery struct {
	IdempotencyKey string    `json:"idempotency_key"`
	Version        int64     `json:"version"`
	LineID         string    `json:"line_id"`
	BatchID        string    `json:"batch_id"`
	LocationID     string    `json:"location_id"`
	Quantity       string    `json:"quantity"`
	ReceiptNumber  string    `json:"receipt_number"`
	EvidenceRef    string    `json:"evidence_ref"`
	OccurredAt     time.Time `json:"occurred_at"`
}

type supplier struct {
	ID          string    `json:"id"`
	FacilityID  string    `json:"-"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	EvidenceRef string    `json:"evidence_ref"`
	CreatedBy   string    `json:"-"`
	CreatedAt   time.Time `json:"created_at"`
}

func (supplier) TableName() string { return "supply.suppliers" }

type purchaseOrder struct {
	DestinationID      string          `json:"destination_id,omitempty"`
	DestinationCode    string          `json:"destination_code,omitempty"`
	RequisitionID      string          `json:"requisition_id,omitempty"`
	RequestNumber      string          `json:"request_number,omitempty"`
	CenterCode         string          `json:"center_code,omitempty"`
	ID                 string          `json:"id"`
	Version            int64           `json:"version"`
	PONumber           string          `json:"po_number" gorm:"column:po_number"`
	Status             string          `json:"status"`
	SupplierID         string          `json:"supplier_id"`
	SupplierCode       string          `json:"supplier_code"`
	SupplierName       string          `json:"supplier_name"`
	EvidenceRef        string          `json:"evidence_ref"`
	CreatedBy          string          `json:"created_by"`
	CreatedAt          time.Time       `json:"created_at"`
	Mine               bool            `json:"mine"`
	ApprovedAt         *time.Time      `json:"approved_at,omitempty"`
	ApprovalReason     string          `json:"approval_reason,omitempty"`
	CancelledAt        *time.Time      `json:"cancelled_at,omitempty"`
	CancellationReason string          `json:"cancellation_reason,omitempty"`
	Total              decimal.Decimal `json:"total"`
	Lines              json.RawMessage `json:"lines" gorm:"type:jsonb"`
	PendingReturns     int64           `json:"pending_returns"`
	Receipts           json.RawMessage `json:"receipts" gorm:"type:jsonb"`
}

// Compute status and version from immutable deliveries and one-way decisions.
// A single snapshot covers header, line totals and receipt links for the list.
func orderQuery(tx *gorm.DB, p identityapi.Principal) *gorm.DB {
	return tx.Table("supply.purchase_orders AS po").
		Joins("JOIN supply.suppliers s ON s.id=po.supplier_id AND s.facility_id=po.facility_id").
		Joins("LEFT JOIN supply.purchase_requisitions pr ON pr.id=po.requisition_id").
		Joins("LEFT JOIN supply.reorder_rules rule ON rule.id=pr.reorder_rule_id").
		Joins("LEFT JOIN supply.locations dest ON dest.id=rule.location_id").
		Joins("LEFT JOIN supply.purchase_budgets b ON b.id=pr.budget_id").
		Joins("LEFT JOIN supply.cost_centers c ON c.id=b.center_id").
		Joins(`CROSS JOIN LATERAL (
 SELECT sum(l.amount) AS total, bool_and(l.quantity=r.received) AS complete,
        jsonb_agg(jsonb_build_object('id',l.id,'item_id',l.item_id,'item_code',i.code,'item_name',l.item_name,
           'base_unit',i.base_unit,'serial_tracked',i.serial_tracked,'kind',l.kind,'quantity',l.quantity::text,
           'unit_price',l.unit_price::text,'amount',l.amount::text,'received',r.received::text,
           'remaining',(CASE WHEN po.cancelled_at IS NULL THEN l.quantity-r.received ELSE 0.0000 END)::text,
           'cancelled',(CASE WHEN po.cancelled_at IS NOT NULL THEN l.quantity-r.received ELSE 0.0000 END)::text)
           ORDER BY l.line_number) AS lines
 FROM supply.purchase_order_lines l JOIN supply.items i ON i.id=l.item_id AND i.facility_id=l.facility_id
 CROSS JOIN LATERAL (
    SELECT coalesce(sum(q.quantity),0.0000) AS received FROM supply.purchase_receipts q WHERE q.line_id=l.id
 ) r WHERE l.po_id=po.id AND l.facility_id=po.facility_id
) details`).
		Joins(`CROSS JOIN LATERAL (
 SELECT count(*) AS n, coalesce(sum(ret.pending),0) AS pending_returns,
   coalesce(jsonb_agg(jsonb_build_object('receipt_id',v.receipt_id,'line_id',v.line_id,
  'receipt_number',v.receipt_number,'kind',v.kind,'item_code',v.item_code,'batch_code',v.batch_code,
  'serial_number',v.serial_number,'location_code',v.location_code,'quantity',v.quantity::text,
  'return_payable_open',v.kind='inventory' AND EXISTS (
    SELECT FROM finance.supplier_documents d
    JOIN finance.supplier_balances b ON b.facility_id=d.facility_id AND b.id=d.id
    WHERE d.facility_id=v.facility_id AND d.kind='supplier_invoice' AND d.status='approved'
      AND d.movement_ids @> ARRAY[v.receipt_id] AND b.available>0),
  'return_remaining',(CASE WHEN v.kind='inventory' THEN v.quantity-ret.used ELSE 0.0000 END)::text,
  'amount',v.amount::text,'evidence_ref',v.evidence_ref,'occurred_at',v.occurred_at)
  ORDER BY v.occurred_at DESC,v.receipt_id),'[]') AS receipts
 FROM supply.procurement_receipts v
 CROSS JOIN LATERAL (
   SELECT count(*) FILTER(WHERE r.status='submitted') AS pending, coalesce(sum(r.quantity),0.0000) AS used
   FROM supply.purchase_returns r WHERE r.facility_id=v.facility_id AND r.receipt_id=v.receipt_id AND r.status<>'returned'
 ) ret WHERE v.po_id=po.id AND v.facility_id=po.facility_id
) deliveries`).
		Select(`po.id,dest.id AS destination_id,dest.code AS destination_code,po.requisition_id,pr.request_number,c.code AS center_code,po.po_number,po.supplier_id,s.code AS supplier_code,s.name AS supplier_name,
 po.evidence_ref,po.created_by,po.created_at,po.created_by=? AS mine,po.approved_at,po.approval_reason,
 po.cancelled_at,po.cancellation_reason,details.total,details.lines,deliveries.receipts,deliveries.pending_returns,
 1+num_nonnulls(po.approved_at,po.cancelled_at)+deliveries.n AS version,
 CASE WHEN po.cancelled_at IS NOT NULL THEN 'cancelled'
      WHEN po.approved_at IS NULL THEN 'submitted'
      WHEN details.complete THEN 'received'
      WHEN deliveries.n>0 THEN 'partial' ELSE 'approved' END AS status`, p.ID).
		Where("po.facility_id=?", p.FacilityID)
}

func purchaseList(tx *gorm.DB, p identityapi.Principal, search, status, poID string, limit, offset int) ([]purchaseOrder, error) {
	q := orderQuery(tx, p)
	if poID != "" {
		if !uuidRE.MatchString(poID) {
			return nil, invalid("ID pesanan tidak valid.")
		}
		q = q.Where("po.id=?", poID)
	}
	if search != "" {
		term := "%" + search + "%"
		q = q.Where("(po.po_number ILIKE ? OR s.code ILIKE ? OR s.name ILIKE ?)", term, term, term)
	}
	list := tx.Table("(?) AS purchases", q)
	if status != "" {
		switch status {
		case "pending_returns":
			list = list.Where("pending_returns>0")
		case "submitted", "approved", "partial", "received", "cancelled":
			list = list.Where("status=?", status)
		default:
			return nil, invalid("Status pesanan tidak valid.")
		}
	}
	rows := []purchaseOrder{}
	err := list.Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&rows).Error
	return rows, err
}

func orderByID(tx *gorm.DB, p identityapi.Principal, poID string) (purchaseOrder, error) {
	var row purchaseOrder
	if !uuidRE.MatchString(poID) {
		return row, invalid("ID pesanan tidak valid.")
	}
	err := orderQuery(tx, p).Where("po.id=?", poID).Take(&row).Error
	return row, err
}

func purchaseText(v string, min, max int) bool {
	n := utf8.RuneCountInString(v)
	return n >= min && n <= max && !strings.ContainsAny(v, "\x00\r\n")
}

func (s *Service) createSupplier(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in supplierInput, req string) (any, error) {
	row := supplier{ID: id(), FacilityID: p.FacilityID, Code: strings.ToUpper(strings.TrimSpace(in.Code)),
		Name: strings.TrimSpace(in.Name), EvidenceRef: strings.TrimSpace(in.EvidenceRef), CreatedBy: p.ID, CreatedAt: s.now()}
	if !codeRE.MatchString(row.Code) || !purchaseText(row.Name, 2, 120) || !purchaseText(row.EvidenceRef, 10, 200) {
		return nil, invalid("Periksa kode, nama pemasok dan referensi bukti 10–200 karakter.")
	}
	if err := tx.Create(&row).Error; err != nil {
		return nil, err
	}
	err := s.history(ctx, tx, p, "supplier", row.ID, 1, "supplier_created", row, "", row.EvidenceRef, req)
	return map[string]any{"item": row}, err
}

// Reject sub-unit rounding instead of allowing the sum of partial deliveries
// to drift from the amount approved for the complete line.
func purchaseAmount(qty, price decimal.Decimal) (decimal.Decimal, error) {
	amount, err := qty.Mul(price)
	if err != nil || qty.Sign() <= 0 || price.Sign() <= 0 || amount.IsZero() {
		return decimal.Decimal{}, invalid("Kuantitas, harga dan nilai penerimaan harus positif dalam batas numeric(20,4).")
	}
	q, _ := new(big.Rat).SetString(qty.String())
	u, _ := new(big.Rat).SetString(price.String())
	a, _ := new(big.Rat).SetString(amount.String())
	if q.Mul(q, u).Cmp(a) != 0 {
		return decimal.Decimal{}, invalid("Nilai kuantitas dikali harga tidak boleh melebihi empat angka pecahan.")
	}
	return amount, nil
}

func (s *Service) createPurchase(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in purchaseInput, req string) (any, error) {
	in.PONumber = strings.ToUpper(strings.TrimSpace(in.PONumber))
	in.EvidenceRef = strings.TrimSpace(in.EvidenceRef)
	if !uuidRE.MatchString(in.SupplierID) || !codeRE.MatchString(in.PONumber) || !purchaseText(in.EvidenceRef, 10, 200) || len(in.Lines) < 1 || len(in.Lines) > 50 {
		return nil, invalid("Pilih pemasok, nomor PO, bukti 10–200 karakter serta 1–50 baris barang.")
	}
	var vendor supplier
	if err := tx.Where("facility_id=? AND id=?", p.FacilityID, in.SupplierID).Take(&vendor).Error; err != nil {
		return nil, err
	}
	poID := id()
	if err := tx.Exec(`INSERT INTO supply.purchase_orders(id,facility_id,supplier_id,po_number,evidence_ref,created_by,created_at,requisition_id)
 VALUES(?,?,?,?,?,?,?,nullif(?,'')::uuid)`, poID, p.FacilityID, vendor.ID, in.PONumber, in.EvidenceRef, p.ID, s.now(), in.requisitionID).Error; err != nil {
		return nil, err
	}
	var total decimal.Decimal
	seen := map[string]bool{}
	for index, line := range in.Lines {
		item, err := s.item(ctx, tx, p.FacilityID, line.ItemID)
		if err != nil {
			return nil, err
		}
		qty, e1 := decimal.Parse(line.Quantity)
		price, e2 := decimal.Parse(line.UnitPrice)
		if !item.Active || seen[item.ID] || e1 != nil || e2 != nil || (line.Kind != "inventory" && line.Kind != "asset") {
			return nil, invalid("Pilih barang aktif yang berbeda, jenis pengadaan, kuantitas dan harga satuan desimal.")
		}
		if line.Kind == "asset" && (!item.SerialTracked || item.Kind != "consumable") || item.SerialTracked && !qty.IsInteger() {
			return nil, invalid("Aset memerlukan barang non-obat dengan pelacakan serial. Barang berseri dipesan dalam satuan utuh.")
		}
		amount, err := purchaseAmount(qty, price)
		if err != nil {
			return nil, err
		}
		if total, err = total.Add(amount); err != nil {
			return nil, invalid("Total pesanan terlalu besar.")
		}
		if err := tx.Exec(`INSERT INTO supply.purchase_order_lines(id,facility_id,po_id,line_number,item_id,item_name,kind,quantity,unit_price)
 VALUES(?,?,?,?,?,?,?,?,?)`, id(), p.FacilityID, poID, index+1, item.ID, item.Name, line.Kind, qty, price).Error; err != nil {
			return nil, err
		}
		seen[item.ID] = true
	}
	order, err := orderByID(tx, p, poID)
	if err != nil {
		return nil, err
	}
	err = s.history(ctx, tx, p, "purchase_order", order.ID, order.Version, "purchase_submitted", order, "", order.EvidenceRef, req)
	return map[string]any{"item": order}, err
}

func (s *Service) decidePurchase(ctx context.Context, tx *gorm.DB, p identityapi.Principal, poID string, in purchaseDecision, cancel bool, req string) (any, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	if !purchaseText(in.Reason, 10, 200) {
		return nil, invalid("Masukkan alasan keputusan 10–200 karakter.")
	}
	order, err := orderByID(tx, p, poID)
	if err != nil {
		return nil, err
	}
	if order.Mine {
		return nil, forbidden("Pemeriksa PO harus berbeda dari pembuat.")
	}
	if err := version(order.Version, in.Version); err != nil {
		return nil, err
	}
	action := "purchase_approved"
	if cancel {
		if order.Status == "received" || order.Status == "cancelled" {
			return nil, conflict("Pesanan sudah ditutup.")
		}
		action = "purchase_cancelled"
		err = tx.Exec(`UPDATE supply.purchase_orders SET cancelled_by=?,cancelled_at=?,cancellation_reason=?
 WHERE facility_id=? AND id=?`, p.ID, s.now(), in.Reason, p.FacilityID, poID).Error
	} else {
		if order.Status != "submitted" {
			return nil, conflict("Hanya PO yang diajukan dapat disetujui.")
		}
		err = tx.Exec(`UPDATE supply.purchase_orders SET approved_by=?,approved_at=?,approval_reason=?
 WHERE facility_id=? AND id=?`, p.ID, s.now(), in.Reason, p.FacilityID, poID).Error
	}
	if err != nil {
		return nil, err
	}
	order, err = orderByID(tx, p, poID)
	if err != nil {
		return nil, err
	}
	err = s.history(ctx, tx, p, "purchase_order", poID, order.Version, action, order, in.Reason, order.EvidenceRef, req)
	return map[string]any{"item": order}, err
}

// The facility inventory lock held by operation covers this entire operation:
// order checks, the existing stock owner, the accepted delivery and its audit.
func (s *Service) receivePurchase(ctx context.Context, tx *gorm.DB, p identityapi.Principal, poID string, in purchaseDelivery, req string) (any, error) {
	in.LineID = strings.ToLower(in.LineID)
	in.BatchID = strings.ToLower(in.BatchID)
	in.LocationID = strings.ToLower(in.LocationID)
	in.ReceiptNumber = strings.ToUpper(strings.TrimSpace(in.ReceiptNumber))
	in.EvidenceRef = strings.TrimSpace(in.EvidenceRef)
	if !uuidRE.MatchString(in.LineID) || !uuidRE.MatchString(in.BatchID) || !uuidRE.MatchString(in.LocationID) ||
		!codeRE.MatchString(in.ReceiptNumber) || !purchaseText(in.EvidenceRef, 10, 200) || in.OccurredAt.IsZero() || in.OccurredAt.After(s.now()) {
		return nil, invalid("Lengkapi baris, batch, lokasi, nomor penerimaan, bukti dan waktu yang tidak melewati saat ini.")
	}
	order, err := orderByID(tx, p, poID)
	if err != nil {
		return nil, err
	}
	if err := version(order.Version, in.Version); err != nil {
		return nil, err
	}
	if order.ApprovedAt == nil || (order.Status != "approved" && order.Status != "partial") {
		return nil, conflict("Penerimaan memerlukan PO disetujui yang masih memiliki sisa.")
	}
	if order.DestinationID != "" && order.DestinationID != in.LocationID {
		return nil, conflict("Penerimaan pengisian stok harus di lokasi tujuan " + order.DestinationCode + ".")
	}
	if day(in.OccurredAt) < day(*order.ApprovedAt) {
		return nil, invalid("Tanggal penerimaan mendahului hari persetujuan PO dalam WIB.")
	}
	var line struct {
		ItemID, Kind         string
		Remaining, UnitPrice decimal.Decimal
	}
	err = tx.Table("supply.purchase_order_lines AS l").Select(`l.item_id,l.kind,l.unit_price,
 l.quantity-(SELECT coalesce(sum(r.quantity),0) FROM supply.purchase_receipts r WHERE r.line_id=l.id) AS remaining`).
		Where("l.facility_id=? AND l.po_id=? AND l.id=?", p.FacilityID, poID, in.LineID).Take(&line).Error
	if err != nil {
		return nil, err
	}
	qty, err := quantity(in.Quantity, false)
	if err != nil {
		return nil, err
	}
	if qty.Cmp(line.Remaining) > 0 {
		return nil, conflict("Jumlah melebihi sisa pada baris PO.")
	}
	if _, err := purchaseAmount(qty, line.UnitPrice); err != nil {
		return nil, err
	}
	batch, item, err := s.batch(ctx, tx, p.FacilityID, in.BatchID)
	if err != nil {
		return nil, err
	}
	if item.ID != line.ItemID || !s.eligible(batch, item) {
		return nil, conflict("Pilih batch yang sesuai, sudah dirilis, aktif dan belum kedaluwarsa.")
	}
	if item.SerialTracked && qty.Cmp(decimal.MustParse("1")) != 0 {
		return nil, invalid("Terima satu unit per nomor serial.")
	}
	receiptID := id()
	var movementID *string
	reason := "Penerimaan PO " + order.PONumber + " / " + in.ReceiptNumber
	if line.Kind == "inventory" {
		// The caller never supplies a movement, source key or purchase amount.
		out, err := s.receive(ctx, tx, p, ReceiptInput{Kind: "receipt", SourceKey: id(), BatchID: in.BatchID,
			LocationID: in.LocationID, BaseQuantity: qty.String(), EvidenceRef: in.EvidenceRef, OccurredAt: in.OccurredAt,
			Reason: reason}, "supply.purchase", req)
		if err != nil {
			return nil, err
		}
		stock, ok := out.(receiptOutput)
		if !ok {
			return nil, conflict("Mutasi stok untuk penerimaan ini sudah ada.")
		}
		receiptID = stock.Movement.ID
		movementID = &receiptID
	} else {
		if _, err := s.location(ctx, tx, p.FacilityID, in.LocationID, true); err != nil {
			return nil, err
		}
	}
	err = tx.Exec(`INSERT INTO supply.purchase_receipts(id,facility_id,line_id,batch_id,location_id,movement_id,
 receipt_number,quantity,evidence_ref,occurred_at,created_by,created_at)
 VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, receiptID, p.FacilityID, in.LineID, in.BatchID, in.LocationID, movementID,
		in.ReceiptNumber, qty, in.EvidenceRef, in.OccurredAt, p.ID, s.now()).Error
	if err != nil {
		return nil, err
	}
	order, err = orderByID(tx, p, poID)
	if err != nil {
		return nil, err
	}
	err = s.history(ctx, tx, p, "purchase_order", poID, order.Version, "purchase_received",
		map[string]any{"status": order.Status, "receipt_id": receiptID, "line_id": in.LineID, "quantity": qty},
		reason, in.EvidenceRef, req)
	return map[string]any{"item": order}, err
}
