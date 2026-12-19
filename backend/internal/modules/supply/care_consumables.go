package supply

import (
	"context"
	"encoding/json"
	"strings"

	supplyapi "aluraya/backend/internal/modules/supply/api"
	"aluraya/backend/internal/platform/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Unit stock for nurses: consumable (BHP/alkes) balances held in locations of a
// warehouse whose current master parent is the patient's unit. Drugs stay with
// eMAR and pharmacy; this never lists them.
func (s *Service) ListUnitConsumableStock(ctx context.Context, tx *gorm.DB, facility, unitID string) ([]supplyapi.DispensingStock, error) {
	if !realTx(tx) || !uuidRE.MatchString(facility) || !uuidRE.MatchString(unitID) || s.ports.ResolveWarehouse == nil {
		return nil, invalid("Stok unit memerlukan transaksi, unit dan gudang yang sah.")
	}
	var candidates []struct{ BatchID, LocationID, WarehouseID string }
	err := tx.WithContext(ctx).Table("supply.balances AS bal").
		Select("bal.batch_id,bal.location_id,l.warehouse_id").
		Joins("JOIN supply.locations l ON l.facility_id=bal.facility_id AND l.id=bal.location_id AND l.active").
		Joins("JOIN supply.items i ON i.facility_id=bal.facility_id AND i.id=bal.item_id AND i.kind='consumable' AND i.active").
		Where("bal.facility_id=? AND bal.on_hand>bal.reserved", facility).
		Order("i.name,bal.batch_id,bal.location_id").Limit(201).Scan(&candidates).Error
	if err != nil {
		return nil, err
	}
	if len(candidates) > 200 {
		return nil, invalid("Terlalu banyak saldo BHP; rapikan lokasi stok unit.")
	}
	parents := map[string]bool{}
	items := []supplyapi.DispensingStock{}
	for _, c := range candidates {
		inUnit, seen := parents[c.WarehouseID]
		if !seen {
			raw, e := s.ports.ResolveWarehouse(ctx, tx, facility, c.WarehouseID)
			var w struct {
				ParentID string `json:"parent_id"`
			}
			inUnit = e == nil && json.Unmarshal(raw, &w) == nil && strings.EqualFold(w.ParentID, unitID)
			parents[c.WarehouseID] = inUnit
		}
		if !inUnit {
			continue
		}
		v, e := s.LookupConsumableStock(ctx, tx, facility, c.BatchID, c.LocationID)
		if e != nil {
			return nil, e
		}
		if !v.Blocked && v.Available.Sign() > 0 {
			items = append(items, v)
		}
	}
	return items, nil
}

// LookupConsumableStock reads one consumable balance, with the warehouse's
// current parent in the snapshot so Care can confirm it belongs to the unit.
func (s *Service) LookupConsumableStock(ctx context.Context, tx *gorm.DB, facility, batchID, locationID string) (supplyapi.DispensingStock, error) {
	var result supplyapi.DispensingStock
	if !realTx(tx) || !uuidRE.MatchString(facility) || !uuidRE.MatchString(batchID) || !uuidRE.MatchString(locationID) {
		return result, invalid("Sumber stok BHP wajib transaksi dan UUID sah.")
	}
	b, i, err := s.batch(ctx, tx, facility, batchID)
	if err != nil {
		return result, err
	}
	if i.Kind != "consumable" {
		return result, invalid("Stok unit perawat hanya untuk BHP/alkes.")
	}
	l, err := s.location(ctx, tx, facility, locationID, true)
	if err != nil {
		return result, err
	}
	warehouse, err := s.ports.ResolveWarehouse(ctx, tx, facility, l.WarehouseID)
	if err != nil {
		return result, conflict("Gudang sumber tidak aktif pada fasilitas ini.")
	}
	var bal Balance
	if err = tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND batch_id=? AND location_id=?", facility, b.ID, l.ID).Take(&bal).Error; err != nil {
		return result, err
	}
	snapshot, err := json.Marshal(map[string]any{"item": map[string]any{"id": i.ID, "code": i.Code, "name": i.Name, "version": i.Version}, "warehouse": json.RawMessage(warehouse), "location": map[string]any{"id": l.ID, "code": l.Code, "name": l.Name}})
	if err != nil {
		return result, err
	}
	result = supplyapi.DispensingStock{ItemID: i.ID, BatchID: b.ID, LocationID: l.ID, ItemCode: i.Code, ItemName: i.Name, BatchCode: b.Code, LocationCode: l.Code, BaseUnit: i.BaseUnit, DispenseUnit: i.DispenseUnit, ConversionFactor: i.ConversionFactor, SourceSnapshot: snapshot, OnHand: bal.OnHand, Reserved: bal.Reserved, ExpiresOn: b.ExpiresOn, Status: b.Status, Blocked: !s.eligible(b, i), BalanceVersion: bal.Version, BatchVersion: b.Version, Available: decimal.MustParse("0")}
	if !result.Blocked {
		result.Available, err = bal.OnHand.Sub(bal.Reserved)
	}
	return result, err
}

// LookupPricingConsumable resolves a tariff service code of kind "consumable"
// to the active Supply item with that code.
func (s *Service) LookupPricingConsumable(ctx context.Context, tx *gorm.DB, facility, code string) (Item, error) {
	var i Item
	if !realTx(tx) || !uuidRE.MatchString(facility) || !text(code, 1, 64) {
		return i, invalid("Kode BHP untuk tarif tidak sah.")
	}
	err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND kind='consumable' AND active AND lower(code)=lower(?)", facility, strings.TrimSpace(code)).Take(&i).Error
	return i, err
}
