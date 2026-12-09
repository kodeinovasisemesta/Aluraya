package api

import (
	"context"
	"encoding/json"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Supply locations refer to the Master-owned warehouse. The shared locks are
// held by the caller transaction so deactivation cannot race a stock commit.
func supplyWarehouseQuery(ctx context.Context, tx *gorm.DB, facility string) (*gorm.DB, error) {
	if err := pricingTransaction(tx); err != nil {
		return nil, err
	}
	return tx.WithContext(ctx).Table("master.organization_nodes AS warehouse").
		Joins("JOIN master.organization_nodes AS parent ON parent.id=warehouse.parent_id AND parent.facility_id=warehouse.facility_id").
		Joins("JOIN master.organization_nodes AS facility ON facility.id=warehouse.facility_id AND facility.kind='facility' AND facility.active=true").
		Clauses(clause.Locking{Strength: "SHARE"}).
		Where("warehouse.facility_id=? AND warehouse.kind='warehouse' AND warehouse.active=true AND parent.kind IN ('facility','unit') AND parent.active=true", facility).
		Select("jsonb_build_object('id',warehouse.id,'kind',warehouse.kind,'code',warehouse.code,'name',warehouse.name,'version',warehouse.version,'parent_id',warehouse.parent_id) AS snapshot"), nil
}

func LookupSupplyWarehouse(ctx context.Context, tx *gorm.DB, facility, warehouseID string) (json.RawMessage, error) {
	query, err := supplyWarehouseQuery(ctx, tx, facility)
	if err != nil {
		return nil, err
	}
	if !clinicalUUID.MatchString(warehouseID) {
		return nil, gorm.ErrRecordNotFound
	}
	var row struct{ Snapshot json.RawMessage }
	err = query.Where("warehouse.id=?", warehouseID).Take(&row).Error
	return row.Snapshot, err
}

func ListSupplyWarehouses(ctx context.Context, tx *gorm.DB, facility string, limit, offset int) ([]json.RawMessage, error) {
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, gorm.ErrInvalidData
	}
	query, err := supplyWarehouseQuery(ctx, tx, facility)
	if err != nil {
		return nil, err
	}
	var rows []struct{ Snapshot json.RawMessage }
	if err = query.Order("warehouse.code,warehouse.id").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, err
	}
	items := make([]json.RawMessage, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.Snapshot)
	}
	return items, nil
}
