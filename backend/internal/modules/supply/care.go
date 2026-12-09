package supply

import (
	supplyapi "aluraya/backend/internal/modules/supply/api"
	"aluraya/backend/internal/platform/decimal"
	"context"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Exact source lookup does not depend on the first page of a drug stock picker.
// Issue rechecks eligibility/version and performs the actual stock mutation.
func (s *Service) LookupCareStock(ctx context.Context, tx *gorm.DB, facility, batchID, locationID string) (supplyapi.DispensingStock, error) {
	var result supplyapi.DispensingStock
	if !realTx(tx) || !uuidRE.MatchString(facility) || !uuidRE.MatchString(batchID) || !uuidRE.MatchString(locationID) {
		return result, invalid("Sumber stok Care wajib transaksi dan UUID sah.")
	}
	b, i, err := s.batch(ctx, tx, facility, batchID)
	if err != nil {
		return result, err
	}
	if i.Kind != "drug" {
		return result, invalid("Floor stock obat harus merujuk item obat.")
	}
	l, err := s.location(ctx, tx, facility, locationID, true)
	if err != nil {
		return result, err
	}
	var bal Balance
	if err = tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND batch_id=? AND location_id=?", facility, b.ID, l.ID).Take(&bal).Error; err != nil {
		return result, err
	}
	result = supplyapi.DispensingStock{ItemID: i.ID, BatchID: b.ID, LocationID: l.ID, ItemCode: i.Code, BatchCode: b.Code, LocationCode: l.Code, BaseUnit: i.BaseUnit, DispenseUnit: i.DispenseUnit, ConversionFactor: i.ConversionFactor, SourceSnapshot: i.SourceSnapshot, OnHand: bal.OnHand, Reserved: bal.Reserved, ExpiresOn: b.ExpiresOn, Status: b.Status, Blocked: !s.eligible(b, i), BalanceVersion: bal.Version, BatchVersion: b.Version, Available: decimal.MustParse("0")}
	if !result.Blocked {
		result.Available, err = bal.OnHand.Sub(bal.Reserved)
	}
	return result, err
}
