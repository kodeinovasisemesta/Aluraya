package supply

import (
	"net/http"
	"strings"

	"aluraya/backend/internal/platform/decimal"
	"gorm.io/gorm"
)

type StockControlInfo struct {
	ItemID       string           `json:"item_id"`
	ItemKind     string           `json:"item_kind"`
	ItemName     string           `json:"item_name"`
	ItemCode     string           `json:"item_code"`
	BatchCode    string           `json:"batch_code"`
	SerialNumber string           `json:"serial_number"`
	ExpiresOn    *string          `json:"expires_on"`
	BatchStatus  string           `json:"batch_status"`
	BaseUnit     string           `json:"base_unit"`
	LocationCode string           `json:"location_code"`
	Stale        bool             `json:"stale"`
	Delta        *decimal.Decimal `json:"delta"`
}

func stockControlList(tx *gorm.DB, r *http.Request, facility, kind string, limit, offset int) (any, error) {
	if strings.HasSuffix(kind, "/history") {
		key := r.PathValue("id")
		if !uuidRE.MatchString(key) {
			return nil, invalid("ID dokumen tidak valid.")
		}
		rows := []History{}
		err := tx.Where("facility_id=? AND object_type=? AND object_id=?", facility, strings.TrimSuffix(kind, "s/history"), key).Order("version DESC").Limit(limit).Offset(offset).Find(&rows).Error
		return rows, err
	}
	const columns = `d.*, b.item_id, b.code AS batch_code,b.status AS batch_status, b.serial_number,b.expires_on::text AS expires_on,
 i.kind AS item_kind,i.code AS item_code,i.name AS item_name,i.base_unit,l.code AS location_code,
 (d.status IN ('cutoff','pending') AND (bal.version IS DISTINCT FROM d.balance_version OR b.version IS DISTINCT FROM d.batch_version)) AS stale,`
	// Only the two fixed table names below are used in this query.
	table, delta := "supply.counts AS d", "d.counted_quantity-d.expected_quantity AS delta"
	if kind == "disposals" {
		table, delta = "supply.disposals AS d", "-d.base_quantity AS delta"
	}
	q := tx.Table(table).Select(columns+delta).
		Joins("JOIN supply.batches b ON b.id=d.batch_id AND b.facility_id=d.facility_id").
		Joins("JOIN supply.locations l ON l.id=d.location_id AND l.facility_id=d.facility_id").
		Joins("JOIN supply.items i ON i.id=b.item_id AND i.facility_id=d.facility_id").
		Joins("LEFT JOIN supply.balances bal ON bal.facility_id=d.facility_id AND bal.batch_id=d.batch_id AND bal.location_id=d.location_id").
		Where("d.facility_id=?", facility).Order("d.created_at DESC,d.id").Limit(limit).Offset(offset)
	args := r.URL.Query()
	for _, key := range []string{"id", "batch_id", "location_id"} {
		if v := args.Get(key); v != "" {
			if !uuidRE.MatchString(v) {
				return nil, invalid("Filter dokumen tidak valid.")
			}
			q = q.Where("d."+key+"=?", v)
		}
	}
	if st := args.Get("status"); st != "" && st != "all" {
		switch st {
		case "cutoff", "pending", "approved", "cancelled", "rejected":
			q = q.Where("d.status=?", st)
		default:
			return nil, invalid("Status dokumen tidak dikenal.")
		}
	}
	if search := strings.TrimSpace(args.Get("q")); search != "" {
		if len(search) > 100 {
			return nil, invalid("Pencarian maksimal 100 karakter.")
		}
		fields := "b.code,b.serial_number,l.code,i.code,i.name,d.evidence_ref"
		if kind == "disposals" {
			fields += ",d.document_number"
		}
		q = q.Where("strpos(lower(concat_ws(' ',"+fields+")),lower(?))>0", search)
	}
	if kind == "counts" {
		rows := []struct {
			Count
			StockControlInfo
		}{}
		e := q.Scan(&rows).Error
		return rows, e
	}
	rows := []struct {
		Disposal
		StockControlInfo
	}{}
	e := q.Scan(&rows).Error
	return rows, e
}

type batchImpact struct {
	OnHand             string `json:"on_hand"`
	Reserved           string `json:"reserved"`
	InTransit          string `json:"in_transit"`
	Issued             string `json:"issued"`
	Destroyed          string `json:"destroyed"`
	ActiveReservations int64  `json:"active_reservations"`
	LocationCount      int64  `json:"location_count"`
}

// Aggregate each ledger separately to avoid a cross product across multiple
// locations and transfers. Never expose the patient behind a reservation.
func stockImpact(db *gorm.DB, b Batch) (batchImpact, error) {
	var v batchImpact
	e := db.Raw(`WITH batch AS (SELECT ?::uuid AS facility_id,?::uuid AS batch_id)
 SELECT coalesce(sum(bal.on_hand),0.0000)::text AS on_hand,
 coalesce(sum(bal.reserved),0.0000)::text AS reserved,
 count(*) FILTER(WHERE bal.on_hand>0) AS location_count,
 (SELECT coalesce(sum(t.base_quantity),0.0000)::text FROM supply.transfer_register t JOIN batch USING(facility_id,batch_id) WHERE t.status='in_transit') AS in_transit,
 (SELECT count(*) FROM supply.reservations r JOIN batch USING(facility_id,batch_id) WHERE r.status='active') AS active_reservations,
 (SELECT coalesce(-sum(m.delta),0.0000)::text FROM supply.movements m JOIN batch USING(facility_id,batch_id) WHERE m.kind='issue') AS issued,
 (SELECT coalesce(-sum(m.delta),0.0000)::text FROM supply.movements m JOIN batch USING(facility_id,batch_id) WHERE m.kind='destruction') AS destroyed
 FROM supply.balances bal JOIN batch USING(facility_id,batch_id)`, b.FacilityID, b.ID).Scan(&v).Error
	return v, e
}
