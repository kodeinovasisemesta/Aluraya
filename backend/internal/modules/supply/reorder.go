package supply

import (
	"context"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/decimal"
	"gorm.io/gorm"
)

type reorderInput struct {
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
	ItemID         string `json:"item_id"`
	LocationID     string `json:"location_id"`
	Minimum        string `json:"minimum"`
	Target         string `json:"target"`
	Active         *bool  `json:"active"`
	EvidenceRef    string `json:"evidence_ref"`
}

type reorderRule struct {
	ID            string          `json:"id"`
	Version       int64           `json:"version"`
	ItemID        string          `json:"item_id"`
	ItemCode      string          `json:"item_code"`
	ItemName      string          `json:"item_name"`
	BaseUnit      string          `json:"base_unit"`
	SerialTracked bool            `json:"serial_tracked"`
	LocationID    string          `json:"location_id"`
	LocationCode  string          `json:"location_code"`
	LocationName  string          `json:"location_name"`
	Active        bool            `json:"active"`
	Enabled       bool            `json:"enabled"`
	Minimum       decimal.Decimal `json:"minimum"`
	Target        decimal.Decimal `json:"target"`
	Available     string          `json:"available"`
	Excluded      string          `json:"excluded"`
	InTransit     string          `json:"in_transit"`
	Outstanding   string          `json:"outstanding"`
	Projected     string          `json:"projected"`
	Suggested     decimal.Decimal `json:"suggested"`
	EvidenceRef   string          `json:"evidence_ref"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

func reorderQuery(tx *gorm.DB, facility string) *gorm.DB {
	return tx.Table("supply.reorder_queue").Where("facility_id=?", facility)
}

func reorderList(tx *gorm.DB, p identityapi.Principal, term, status, rule string, limit, offset int) ([]reorderRule, error) {
	if !p.HasPermission("supply.review") && !p.HasPermission("supply.write") {
		return nil, forbidden("Izin petugas atau pemeriksa stok diperlukan.")
	}
	if len(term) > 120 || strings.ContainsRune(term, 0) || rule != "" && !uuidRE.MatchString(rule) {
		return nil, invalid("Periksa kode aturan atau pencarian stok.")
	}
	q := reorderQuery(tx, p.FacilityID)
	if rule != "" {
		q = q.Where("id=?", rule)
	}
	if term != "" {
		q = q.Where("strpos(lower(concat_ws(' ',item_code,item_name,location_code,location_name)),lower(?))>0", term)
	}
	switch status {
	case "", "all":
	case "low":
		q = q.Where("suggested>0")
	case "incoming":
		q = q.Where("in_transit+outstanding>0")
	case "inactive":
		q = q.Where("NOT enabled")
	default:
		return nil, invalid("Filter stok minimum tidak dikenal.")
	}
	rows := []reorderRule{}
	err := q.Order("(suggested>0) DESC,enabled DESC,item_code,location_code,id").Limit(limit).Offset(offset).Find(&rows).Error
	return rows, err
}

func (s *Service) saveReorder(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in reorderInput, req string) (any, error) {
	minimum, e1 := quantity(in.Minimum, true)
	target, e2 := quantity(in.Target, false)
	evidence := strings.TrimSpace(in.EvidenceRef)
	if e1 != nil || e2 != nil || in.Active == nil || target.Cmp(minimum) <= 0 || !purchaseText(evidence, 10, 200) {
		return nil, invalid("Isi minimum nol atau lebih, target yang lebih besar, status dan bukti 10–200 karakter.")
	}
	item, err := s.item(ctx, tx, p.FacilityID, in.ItemID)
	if err != nil {
		return nil, err
	}
	if *in.Active && !item.Active {
		return nil, conflict("Barang tidak aktif.")
	}
	if item.SerialTracked && (!minimum.IsInteger() || !target.IsInteger()) {
		return nil, invalid("Batas barang berseri harus bulat.")
	}
	loc, err := s.location(ctx, tx, p.FacilityID, in.LocationID, *in.Active)
	if err != nil {
		return nil, err
	}
	q := reorderQuery(tx, p.FacilityID).Where("item_id=? AND location_id=?", item.ID, loc.ID)
	var found []reorderRule
	if err = q.Find(&found).Error; err != nil {
		return nil, err
	}
	ruleID, action := id(), "reorder_created"
	if len(found) == 0 {
		if in.Version != 0 || !*in.Active {
			return nil, conflict("Buat aturan aktif dengan versi awal nol.")
		}
		err = tx.Exec(`INSERT INTO supply.reorder_rules(id,facility_id,item_id,location_id,minimum,target,active,version,evidence_ref,updated_by,updated_at)
    VALUES(?,?,?,?,?,?,true,1,?,?,?)`, ruleID, p.FacilityID, item.ID, loc.ID, minimum, target, evidence, p.ID, s.now()).Error
	} else {
		ruleID, action = found[0].ID, "reorder_updated"
		if in.Version == 0 {
			return nil, conflict("Aturan sudah ada untuk barang dan lokasi ini. Ubah aturan yang ada.")
		}
		if err = version(found[0].Version, in.Version); err != nil {
			return nil, err
		}
		result := tx.Exec(`UPDATE supply.reorder_rules SET minimum=?,target=?,active=?,version=version+1,evidence_ref=?,updated_by=?,updated_at=?
    WHERE facility_id=? AND id=? AND version=?`, minimum, target, *in.Active, evidence, p.ID, s.now(), p.FacilityID, ruleID, in.Version)
		if result.Error != nil {
			return nil, result.Error
		}
		if result.RowsAffected != 1 {
			return nil, conflict("Aturan berubah. Muat ulang terlebih dahulu.")
		}
	}
	if err != nil {
		return nil, err
	}
	var row reorderRule
	if err = reorderQuery(tx, p.FacilityID).Where("id=?", ruleID).Take(&row).Error; err != nil {
		return nil, err
	}
	err = s.history(ctx, tx, p, "reorder_rule", ruleID, row.Version, action, row, "", evidence, req)
	return map[string]any{"item": row}, err
}

// The caller holds the facility inventory lock. Validate the exact proposal
// again before reserving funds via the normal purchasing workflow.
func (s *Service) validateReorder(ctx context.Context, tx *gorm.DB, facility string, in requisitionInput, qty decimal.Decimal) error {
	if in.ReorderRuleID == "" && in.ReorderVersion == 0 {
		return nil
	}
	if !uuidRE.MatchString(in.ReorderRuleID) || in.Kind != "inventory" {
		return invalid("Referensi stok minimum hanya berlaku untuk pembelian persediaan.")
	}
	var row reorderRule
	if err := reorderQuery(tx, facility).Where("id=? AND item_id=?", in.ReorderRuleID, in.ItemID).Take(&row).Error; err != nil {
		return err
	}
	if err := version(row.Version, in.ReorderVersion); err != nil {
		return err
	}
	if row.Suggested.Sign() <= 0 || row.Suggested.Cmp(qty) != 0 {
		return conflict("Kebutuhan sudah berubah. Muat ulang stok minimum sebelum mengajukan.")
	}
	_, err := s.location(ctx, tx, facility, row.LocationID, true)
	return err
}
