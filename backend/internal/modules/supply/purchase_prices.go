package supply

import (
	"time"

	"gorm.io/gorm"
)

// A price counts once its order is approved. An order cancelled before any
// delivery was never paid at that price, so it is left out; when only the rest
// of an order was cancelled the price stays.
const purchasedPrices = `WITH prices AS (
 SELECT l.id,l.item_id,l.unit_price,l.quantity,po.id AS po_id,po.po_number,po.approved_at,
  s.id AS supplier_id,s.code AS supplier_code,s.name AS supplier_name
 FROM supply.purchase_order_lines l
 JOIN supply.purchase_orders po ON po.id=l.po_id AND po.facility_id=l.facility_id
 JOIN supply.suppliers s ON s.id=po.supplier_id AND s.facility_id=po.facility_id
 WHERE l.facility_id=@facility AND po.approved_at IS NOT NULL AND (po.cancelled_at IS NULL OR EXISTS
  (SELECT 1 FROM supply.purchase_receipts r WHERE r.facility_id=l.facility_id AND r.line_id=l.id))
)`

const priceChange = `CASE WHEN previous_price>0 THEN round((unit_price-previous_price)*100/previous_price,2)::text END AS change_percent`

const priceSummarySQL = purchasedPrices + `, ranked AS (
 SELECT p.*, row_number() OVER w AS n, lead(unit_price) OVER w AS previous_price
 FROM prices p WINDOW w AS (PARTITION BY item_id ORDER BY approved_at DESC,id DESC)
), summary AS (
 SELECT item_id,count(*) AS order_count,count(DISTINCT supplier_id) AS supplier_count,min(unit_price)::text AS lowest_price,max(unit_price)::text AS highest_price
 FROM prices GROUP BY item_id
)
SELECT i.id AS item_id,i.code AS item_code,i.name AS item_name,i.base_unit,s.order_count,s.supplier_count,s.lowest_price,s.highest_price,
 r.unit_price::text AS last_price,r.previous_price::text,` + priceChange + `,r.po_id,r.po_number,r.supplier_code,r.supplier_name,r.approved_at
FROM summary s JOIN ranked r ON r.item_id=s.item_id AND r.n=1 JOIN supply.items i ON i.id=s.item_id AND i.facility_id=@facility
WHERE CAST(@search AS text)='' OR strpos(lower(concat_ws(' ',i.code,i.name)),lower(CAST(@search AS text)))>0
 OR EXISTS(SELECT 1 FROM prices p WHERE p.item_id=s.item_id AND strpos(lower(concat_ws(' ',p.supplier_code,p.supplier_name)),lower(CAST(@search AS text)))>0)
ORDER BY r.approved_at DESC,i.code,i.id LIMIT @limit OFFSET @offset`

const priceOrdersSQL = purchasedPrices + `, ranked AS (
 SELECT p.*, lead(unit_price) OVER (ORDER BY approved_at DESC,id DESC) AS previous_price FROM prices p WHERE item_id=@item
)
SELECT id,po_id,po_number,supplier_code,supplier_name,approved_at,quantity::text,unit_price::text,previous_price::text,` + priceChange + `
FROM ranked ORDER BY approved_at DESC,id DESC LIMIT @limit OFFSET @offset`

const priceSuppliersSQL = purchasedPrices + `
SELECT supplier_id,supplier_code,supplier_name,count(*) AS order_count,min(unit_price)::text AS lowest_price,max(unit_price)::text AS highest_price,
 (array_agg(unit_price ORDER BY approved_at DESC,id DESC))[1]::text AS last_price,max(approved_at) AS approved_at
FROM prices WHERE item_id=@item GROUP BY supplier_id,supplier_code,supplier_name
ORDER BY (array_agg(unit_price ORDER BY approved_at DESC,id DESC))[1],supplier_code LIMIT @limit OFFSET @offset`

type itemPrice struct {
	ItemID        string    `json:"item_id"`
	ItemCode      string    `json:"item_code"`
	ItemName      string    `json:"item_name"`
	BaseUnit      string    `json:"base_unit"`
	OrderCount    int64     `json:"order_count"`
	SupplierCount int64     `json:"supplier_count"`
	LastPrice     string    `json:"last_price"`
	PreviousPrice *string   `json:"previous_price"`
	ChangePercent *string   `json:"change_percent"`
	LowestPrice   string    `json:"lowest_price"`
	HighestPrice  string    `json:"highest_price"`
	PoID          string    `json:"po_id"`
	PoNumber      string    `json:"po_number"`
	SupplierCode  string    `json:"supplier_code"`
	SupplierName  string    `json:"supplier_name"`
	ApprovedAt    time.Time `json:"approved_at"`
}
type orderPrice struct {
	ID            string    `json:"id"`
	PoID          string    `json:"po_id"`
	PoNumber      string    `json:"po_number"`
	SupplierCode  string    `json:"supplier_code"`
	SupplierName  string    `json:"supplier_name"`
	ApprovedAt    time.Time `json:"approved_at"`
	Quantity      string    `json:"quantity"`
	UnitPrice     string    `json:"unit_price"`
	PreviousPrice *string   `json:"previous_price"`
	ChangePercent *string   `json:"change_percent"`
}
type supplierPrice struct {
	SupplierID   string    `json:"supplier_id"`
	SupplierCode string    `json:"supplier_code"`
	SupplierName string    `json:"supplier_name"`
	OrderCount   int64     `json:"order_count"`
	LastPrice    string    `json:"last_price"`
	LowestPrice  string    `json:"lowest_price"`
	HighestPrice string    `json:"highest_price"`
	ApprovedAt   time.Time `json:"approved_at"`
}

func priceList(tx *gorm.DB, facility, kind, item, search string, limit, offset int) (any, error) {
	args := map[string]any{"facility": facility, "item": item, "search": search, "limit": limit, "offset": offset}
	if kind == "purchase-prices" {
		if len(search) > 120 {
			return nil, invalid("Pencarian terlalu panjang.")
		}
		rows := []itemPrice{}
		err := tx.Raw(priceSummarySQL, args).Scan(&rows).Error
		return rows, err
	}
	if !uuidRE.MatchString(item) {
		return nil, invalid("Barang tidak valid.")
	}
	var found int64
	if err := tx.Model(&Item{}).Where("facility_id=? AND id=?", facility, item).Count(&found).Error; err != nil {
		return nil, err
	}
	if found == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	if kind == "purchase-prices/suppliers" {
		rows := []supplierPrice{}
		err := tx.Raw(priceSuppliersSQL, args).Scan(&rows).Error
		return rows, err
	}
	rows := []orderPrice{}
	err := tx.Raw(priceOrdersSQL, args).Scan(&rows).Error
	return rows, err
}
