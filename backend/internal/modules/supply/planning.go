package supply

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/decimal"
	"gorm.io/gorm"
)

type budgetInput struct {
	IdempotencyKey string `json:"idempotency_key"`
	CenterCode     string `json:"center_code"`
	CenterName     string `json:"center_name"`
	Year           int    `json:"year"`
	Ceiling        string `json:"ceiling"`
	EvidenceRef    string `json:"evidence_ref"`
}

type requisitionInput struct {
	ReorderRuleID  string `json:"reorder_rule_id"`
	ReorderVersion int64  `json:"reorder_version"`
	IdempotencyKey string `json:"idempotency_key"`
	RequestNumber  string `json:"request_number"`
	BudgetID       string `json:"budget_id"`
	ItemID         string `json:"item_id"`
	Kind           string `json:"kind"`
	Quantity       string `json:"quantity"`
	EstimatedPrice string `json:"estimated_price"`
	Reason         string `json:"reason"`
}

type quoteInput struct {
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
	SupplierID     string `json:"supplier_id"`
	UnitPrice      string `json:"unit_price"`
	EvidenceRef    string `json:"evidence_ref"`
}
type awardInput struct {
	purchaseDecision
	QuoteID string `json:"quote_id"`
}
type orderFromAward struct {
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
	PONumber       string `json:"po_number"`
	EvidenceRef    string `json:"evidence_ref"`
}

type budget struct {
	ID          string          `json:"id"`
	CenterCode  string          `json:"center_code"`
	CenterName  string          `json:"center_name"`
	Year        int             `json:"year"`
	Ceiling     decimal.Decimal `json:"ceiling"`
	Reserved    decimal.Decimal `json:"reserved"`
	Committed   decimal.Decimal `json:"committed"`
	Received    decimal.Decimal `json:"received"`
	Available   decimal.Decimal `json:"available"`
	EvidenceRef string          `json:"evidence_ref"`
}

type requisition struct {
	ReorderRuleID   string          `json:"reorder_rule_id,omitempty"`
	DestinationCode string          `json:"destination_code,omitempty"`
	ID              string          `json:"id"`
	Version         int64           `json:"version"`
	RequestNumber   string          `json:"request_number"`
	BudgetID        string          `json:"budget_id"`
	CenterCode      string          `json:"center_code"`
	CenterName      string          `json:"center_name"`
	Year            int             `json:"year"`
	ItemID          string          `json:"item_id"`
	ItemCode        string          `json:"item_code"`
	ItemName        string          `json:"item_name"`
	BaseUnit        string          `json:"base_unit"`
	Kind            string          `json:"kind"`
	Quantity        decimal.Decimal `json:"quantity"`
	EstimatedPrice  decimal.Decimal `json:"estimated_price"`
	EstimatedAmount decimal.Decimal `json:"estimated_amount"`
	Reason          string          `json:"reason"`
	CreatedAt       time.Time       `json:"created_at"`
	Mine            bool            `json:"mine"`
	CanReview       bool            `json:"can_review"`
	Status          string          `json:"status"`
	Quotes          json.RawMessage `json:"quotes" gorm:"type:jsonb"`
	QuoteCount      int             `json:"-"`
	AwardedQuoteID  string          `json:"awarded_quote_id,omitempty"`
	DecisionReason  string          `json:"decision_reason,omitempty"`
	POID            string          `json:"po_id,omitempty" gorm:"column:po_id"`
	PONumber        string          `json:"po_number,omitempty" gorm:"column:po_number"`
}

func budgetQuery(tx *gorm.DB, p identityapi.Principal) *gorm.DB {
	return tx.Table("supply.purchase_budget_summary").Where("facility_id=?", p.FacilityID)
}

func requisitionQuery(tx *gorm.DB, p identityapi.Principal) *gorm.DB {
	return tx.Table("supply.purchase_requisitions r").
		Joins("JOIN supply.purchase_budgets b ON b.id=r.budget_id").
		Joins("JOIN supply.cost_centers c ON c.id=b.center_id").
		Joins("JOIN supply.items i ON i.id=r.item_id").
		Joins("LEFT JOIN supply.purchase_orders po ON po.requisition_id=r.id").
		Joins("LEFT JOIN supply.reorder_rules rule ON rule.id=r.reorder_rule_id").
		Joins("LEFT JOIN supply.locations dest ON dest.id=rule.location_id").
		Joins(`CROSS JOIN LATERAL (
   SELECT count(*) AS n, coalesce(bool_or(q.created_by=?),false) AS contributed,
    coalesce(jsonb_agg(jsonb_build_object('id',q.id,'supplier_id',q.supplier_id,'supplier_code',s.code,
      'supplier_name',s.name,'unit_price',q.unit_price::text,'amount',(q.unit_price*r.quantity)::numeric(20,4)::text,
      'evidence_ref',q.evidence_ref,'created_at',q.created_at)
      ORDER BY q.unit_price,s.code),'[]') AS quotes
   FROM supply.purchase_quotes q JOIN supply.suppliers s ON s.id=q.supplier_id WHERE q.requisition_id=r.id
 ) bids`, p.ID).
		Select(`r.id,r.reorder_rule_id,dest.code AS destination_code,r.request_number,r.budget_id,c.code AS center_code,c.name AS center_name,b.year,
   r.item_id,i.code AS item_code,i.name AS item_name,i.base_unit,r.kind,r.quantity,r.estimated_price,r.estimated_amount,
   r.reason,r.created_at,r.created_by=? AS mine,
   (? AND r.created_by<>? AND NOT bids.contributed AND r.declined_at IS NULL AND po.id IS NULL) AS can_review,
   bids.n AS quote_count,bids.quotes,r.awarded_quote_id,coalesce(r.decline_reason,r.award_reason) AS decision_reason,
   po.id AS po_id,po.po_number,1+bids.n+num_nonnulls(r.awarded_at,r.declined_at,po.id) AS version,
   CASE WHEN r.declined_at IS NOT NULL THEN 'declined'
        WHEN po.cancelled_at IS NOT NULL THEN 'cancelled'
        WHEN po.id IS NOT NULL AND r.quantity=(SELECT sum(x.quantity) FROM supply.purchase_order_lines l
               JOIN supply.purchase_receipts x ON x.line_id=l.id WHERE l.po_id=po.id) THEN 'received'
        WHEN po.id IS NOT NULL THEN 'ordered'
        WHEN r.awarded_at IS NOT NULL THEN 'awarded' ELSE 'submitted' END AS status`,
			p.ID, p.HasPermission("supply.review") && p.HasPermission("supply.procurement.review"), p.ID).
		Where("r.facility_id=?", p.FacilityID)
}

func planningList(tx *gorm.DB, p identityapi.Principal, kind, search, filterID string, limit, offset int) (any, error) {
	if len(search) > 120 || (filterID != "" && !uuidRE.MatchString(filterID)) {
		return nil, invalid("Periksa panjang pencarian atau ID perencanaan.")
	}
	term := "%" + search + "%"
	if kind == "budgets" {
		q := budgetQuery(tx, p)
		if search != "" {
			q = q.Where("(center_code ILIKE ? OR center_name ILIKE ?)", term, term)
		}
		if filterID != "" {
			q = q.Where("id=?", filterID)
		}
		rows := []budget{}
		err := q.Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&rows).Error
		return rows, err
	}
	q := requisitionQuery(tx, p)
	if search != "" {
		q = q.Where("(r.request_number ILIKE ? OR c.code ILIKE ? OR i.code ILIKE ? OR po.po_number ILIKE ?)", term, term, term, term)
	}
	if filterID != "" {
		q = q.Where("r.id=?", filterID)
	}
	rows := []requisition{}
	err := q.Order("r.created_at DESC,r.id").Limit(limit).Offset(offset).Find(&rows).Error
	return rows, err
}

func planningYear(t time.Time) int { return t.In(time.FixedZone("Asia/Jakarta", 7*60*60)).Year() }

func (s *Service) createBudget(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in budgetInput, req string) (any, error) {
	code, name, evidence := strings.ToUpper(strings.TrimSpace(in.CenterCode)), strings.TrimSpace(in.CenterName), strings.TrimSpace(in.EvidenceRef)
	ceiling, err := decimal.Parse(in.Ceiling)
	now := s.now()
	if !codeRE.MatchString(code) || !purchaseText(name, 2, 120) || !purchaseText(evidence, 10, 200) || err != nil || ceiling.Sign() <= 0 || in.Year < planningYear(now) || in.Year > planningYear(now)+1 {
		return nil, invalid("Periksa kode dan nama pusat biaya, tahun berjalan atau berikutnya, pagu positif dan bukti 10–200 karakter.")
	}
	if err := tx.Exec(`INSERT INTO supply.cost_centers(id,facility_id,code,name,created_by,created_at)
   VALUES(?,?,?,?,?,?) ON CONFLICT (facility_id,code) DO NOTHING`, id(), p.FacilityID, code, name, p.ID, now).Error; err != nil {
		return nil, err
	}
	var center struct{ ID, Name string }
	if err := tx.Table("supply.cost_centers").Where("facility_id=? AND code=?", p.FacilityID, code).Take(&center).Error; err != nil {
		return nil, err
	}
	if center.Name != name {
		return nil, conflict("Kode pusat biaya sudah terdaftar dengan nama berbeda. Gunakan nama terdaftar.")
	}
	budgetID := id()
	if err := tx.Exec(`INSERT INTO supply.purchase_budgets(id,facility_id,center_id,year,ceiling,evidence_ref,created_by,created_at)
   VALUES(?,?,?,?,?,?,?,?)`, budgetID, p.FacilityID, center.ID, in.Year, ceiling, evidence, p.ID, now).Error; err != nil {
		return nil, err
	}
	var b budget
	if err := budgetQuery(tx, p).Where("id=?", budgetID).Take(&b).Error; err != nil {
		return nil, err
	}
	err = s.history(ctx, tx, p, "purchase_budget", b.ID, 1, "budget_created", b, "", evidence, req)
	return map[string]any{"item": b}, err
}

func (s *Service) createRequisition(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in requisitionInput, req string) (any, error) {
	number, reason := strings.ToUpper(strings.TrimSpace(in.RequestNumber)), strings.TrimSpace(in.Reason)
	qty, e1 := decimal.Parse(in.Quantity)
	price, e2 := decimal.Parse(in.EstimatedPrice)
	if !codeRE.MatchString(number) || !purchaseText(reason, 10, 200) || !uuidRE.MatchString(in.BudgetID) || e1 != nil || e2 != nil || (in.Kind != "inventory" && in.Kind != "asset") {
		return nil, invalid("Periksa nomor permintaan, alasan 10–200 karakter, anggaran, jenis barang, jumlah dan harga perkiraan.")
	}
	amount, err := purchaseAmount(qty, price)
	if err != nil {
		return nil, err
	}
	item, err := s.item(ctx, tx, p.FacilityID, in.ItemID)
	if err != nil {
		return nil, err
	}
	if !item.Active || item.SerialTracked && !qty.IsInteger() || in.Kind == "asset" && (!item.SerialTracked || item.Kind != "consumable") {
		return nil, invalid("Pilih barang aktif, jumlah bulat untuk barang berseri dan barang non-obat berseri untuk aset.")
	}
	if err = s.validateReorder(ctx, tx, p.FacilityID, in, qty); err != nil {
		return nil, err
	}
	var b budget
	if err := budgetQuery(tx, p).Where("id=?", in.BudgetID).Take(&b).Error; err != nil {
		return nil, err
	}
	now := s.now()
	if b.Year != planningYear(now) {
		return nil, conflict("Pilih anggaran tahun berjalan sesuai WIB.")
	}
	if b.Available.Cmp(amount) < 0 {
		return nil, conflict("Perkiraan biaya melebihi sisa anggaran pusat biaya.")
	}
	rid := id()
	if err := tx.Exec(`INSERT INTO supply.purchase_requisitions(id,facility_id,budget_id,request_number,item_id,kind,quantity,
   estimated_price,reason,created_by,created_at,reorder_rule_id) VALUES(?,?,?,?,?,?,?,?,?,?,?,NULLIF(?,'')::uuid)`,
		rid, p.FacilityID, b.ID, number, item.ID, in.Kind, qty, price, reason, p.ID, now, in.ReorderRuleID).Error; err != nil {
		return nil, err
	}
	return s.recordRequisition(ctx, tx, p, rid, "requisition_submitted", reason, "", req)
}

func (s *Service) recordRequisition(ctx context.Context, tx *gorm.DB, p identityapi.Principal, rid, action, reason, evidence, req string) (any, error) {
	var r requisition
	if err := requisitionQuery(tx, p).Where("r.id=?", rid).Take(&r).Error; err != nil {
		return nil, err
	}
	err := s.history(ctx, tx, p, "purchase_requisition", rid, r.Version, action, r, reason, evidence, req)
	return map[string]any{"item": r}, err
}

func (s *Service) pendingRequisition(tx *gorm.DB, p identityapi.Principal, rid string, v int64, decline bool) (requisition, error) {
	var r requisition
	if !uuidRE.MatchString(rid) {
		return r, invalid("ID permintaan tidak valid.")
	}
	if err := requisitionQuery(tx, p).Where("r.id=?", rid).Take(&r).Error; err != nil {
		return r, err
	}
	if err := version(r.Version, v); err != nil {
		return r, err
	}
	if r.Status != "submitted" && r.Status != "awarded" {
		return r, conflict("Permintaan sudah ditutup atau memiliki PO.")
	}
	if !decline && r.Year != planningYear(s.now()) {
		return r, conflict("Tahun anggaran sudah berlalu. Tolak permintaan dan ajukan pada anggaran berjalan.")
	}
	return r, nil
}

func (s *Service) quote(ctx context.Context, tx *gorm.DB, p identityapi.Principal, rid string, in quoteInput, req string) (any, error) {
	r, err := s.pendingRequisition(tx, p, rid, in.Version, false)
	if err != nil {
		return nil, err
	}
	if r.Status != "submitted" || r.QuoteCount >= 10 {
		return nil, conflict("Pemilihan sudah selesai atau jumlah penawaran sudah mencapai sepuluh.")
	}
	evidence := strings.TrimSpace(in.EvidenceRef)
	price, err := decimal.Parse(in.UnitPrice)
	if err != nil || !uuidRE.MatchString(in.SupplierID) || !purchaseText(evidence, 10, 200) {
		return nil, invalid("Periksa pemasok, harga satuan dan bukti penawaran 10–200 karakter.")
	}
	if _, err := purchaseAmount(r.Quantity, price); err != nil {
		return nil, err
	}
	if err := tx.Exec(`INSERT INTO supply.purchase_quotes(id,facility_id,requisition_id,supplier_id,unit_price,evidence_ref,created_by,created_at)
   VALUES(?,?,?,?,?,?,?,?)`, id(), p.FacilityID, rid, in.SupplierID, price, evidence, p.ID, s.now()).Error; err != nil {
		return nil, err
	}
	return s.recordRequisition(ctx, tx, p, rid, "quote_submitted", "", evidence, req)
}

func (s *Service) decideRequisition(ctx context.Context, tx *gorm.DB, p identityapi.Principal, rid string, in awardInput, decline bool, req string) (any, error) {
	reason := strings.TrimSpace(in.Reason)
	if !purchaseText(reason, 10, 200) {
		return nil, invalid("Masukkan alasan keputusan 10–200 karakter.")
	}
	r, err := s.pendingRequisition(tx, p, rid, in.Version, decline)
	if err != nil {
		return nil, err
	}
	if !r.CanReview {
		return nil, forbidden("Pemeriksa harus berbeda dari pembuat permintaan dan semua pencatat penawaran.")
	}
	action := "requisition_declined"
	if decline {
		err = tx.Exec(`UPDATE supply.purchase_requisitions SET declined_by=?,declined_at=?,decline_reason=? WHERE facility_id=? AND id=?`, p.ID, s.now(), reason, p.FacilityID, rid).Error
	} else {
		action = "quote_awarded"
		if r.Status != "submitted" || r.QuoteCount < 2 {
			return nil, conflict("Perlu permintaan terbuka dan minimal dua pemasok berbeda.")
		}
		if !uuidRE.MatchString(in.QuoteID) {
			return nil, invalid("Pilih penawaran pemasok.")
		}
		var q struct{ UnitPrice decimal.Decimal }
		if err := tx.Table("supply.purchase_quotes").Where("id=? AND requisition_id=? AND facility_id=?", in.QuoteID, rid, p.FacilityID).Take(&q).Error; err != nil {
			return nil, err
		}
		if q.UnitPrice.Cmp(r.EstimatedPrice) > 0 {
			return nil, conflict("Harga penawaran terpilih melebihi perkiraan yang dicadangkan.")
		}
		err = tx.Exec(`UPDATE supply.purchase_requisitions SET awarded_quote_id=?,awarded_by=?,awarded_at=?,award_reason=? WHERE facility_id=? AND id=?`, in.QuoteID, p.ID, s.now(), reason, p.FacilityID, rid).Error
	}
	if err != nil {
		return nil, err
	}
	return s.recordRequisition(ctx, tx, p, rid, action, reason, "", req)
}

// Conversion uses the original award and the same stock lock, idempotency
// record and transaction as submission. No commercial fields come from the UI.
func (s *Service) orderRequisition(ctx context.Context, tx *gorm.DB, p identityapi.Principal, rid string, in orderFromAward, req string) (any, error) {
	r, err := s.pendingRequisition(tx, p, rid, in.Version, false)
	if err != nil {
		return nil, err
	}
	if r.Status != "awarded" {
		return nil, conflict("Pilih penawaran pemenang terlebih dahulu.")
	}
	var q struct {
		SupplierID string
		UnitPrice  decimal.Decimal
	}
	if err := tx.Table("supply.purchase_quotes").Where("id=? AND requisition_id=? AND facility_id=?", r.AwardedQuoteID, rid, p.FacilityID).Take(&q).Error; err != nil {
		return nil, err
	}
	order, err := s.createPurchase(ctx, tx, p, purchaseInput{requisitionID: r.ID, PONumber: in.PONumber, EvidenceRef: in.EvidenceRef,
		SupplierID: q.SupplierID, Lines: []purchaseLineInput{{ItemID: r.ItemID, Kind: r.Kind, Quantity: r.Quantity.String(), UnitPrice: q.UnitPrice.String()}}}, req)
	if err != nil {
		return nil, err
	}
	_, err = s.recordRequisition(ctx, tx, p, rid, "requisition_ordered", "", strings.TrimSpace(in.EvidenceRef), req)
	return order, err
}
