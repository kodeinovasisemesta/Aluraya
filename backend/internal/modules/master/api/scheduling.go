package api

import (
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

// LookupSchedulingUnit exposes only the active unit identity to Frontdesk.
// It shares the caller transaction so deactivation cannot race a commit.
func LookupSchedulingUnit(ctx context.Context, tx *gorm.DB, facilityID, unitID string) (PricingReference, error) {
	if err := pricingTransaction(tx); err != nil {
		return PricingReference{}, err
	}
	return lookupPricingNode(ctx, tx, facilityID, "unit", "id", unitID)
}

// LookupSchedulingAction requires a currently active clinical revision covering
// the entire interval, unlike historical selling-price reference resolution.
func LookupSchedulingAction(ctx context.Context, tx *gorm.DB, facilityID, code string, start, end time.Time) (PricingReference, error) {
	if err := pricingTransaction(tx); err != nil {
		return PricingReference{}, err
	}
	if start.IsZero() || !end.After(start) {
		return PricingReference{}, gorm.ErrRecordNotFound
	}
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("Asia/Jakarta", 7*60*60)
	}
	var row struct {
		ID, Code, Name string
		Version        int64
	}
	err = tx.WithContext(ctx).Table("master.catalog_entries").Clauses(clause.Locking{Strength: "SHARE"}).Select("id,code,name,version").Where("facility_id=? AND kind='procedure' AND lower(code)=lower(?) AND status='active' AND effective_from<=?::date AND (effective_to IS NULL OR effective_to>=?::date)", facilityID, code, start.In(loc).Format("2006-01-02"), end.Add(-time.Nanosecond).In(loc).Format("2006-01-02")).Order("revision DESC,id").Take(&row).Error
	if err != nil {
		return PricingReference{}, err
	}
	snapshot, err := json.Marshal(map[string]any{"id": row.ID, "code": row.Code, "name": row.Name, "version": row.Version})
	return PricingReference{ID: row.ID, Kind: "procedure", Code: row.Code, Name: row.Name, Version: row.Version, Snapshot: snapshot}, err
}
