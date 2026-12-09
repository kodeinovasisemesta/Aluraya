package supply

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	identityapi "aluraya/backend/internal/modules/identity/api"
	supplyapi "aluraya/backend/internal/modules/supply/api"
	"aluraya/backend/internal/platform/decimal"
	"gorm.io/gorm"
)

// Stock selection is an owner reference, not a reservation or a promise of stock.
// The consumer takes global locks before MPI; Reserve checks eligibility again.
func (s *Service) ListDispensingStock(ctx context.Context, tx *gorm.DB, facility, drugCode string, limit, offset int) ([]supplyapi.DispensingStock, error) {
	if !realTx(tx) || !text(drugCode, 1, 64) || limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, invalid("Referensi stok memerlukan transaksi/kode dan pagination sah.")
	}
	items := []supplyapi.DispensingStock{}
	err := tx.WithContext(ctx).Table("supply.balances AS bal").Select("bal.item_id,bal.batch_id,bal.location_id,bal.on_hand,bal.reserved,bal.version AS balance_version,i.code AS item_code,i.base_unit,i.dispense_unit,i.conversion_factor::text,i.source_snapshot,b.code AS batch_code,b.expires_on,b.status,b.version AS batch_version,l.code AS location_code").Joins("JOIN supply.items i ON i.id=bal.item_id AND i.facility_id=bal.facility_id").Joins("JOIN supply.batches b ON b.id=bal.batch_id AND b.facility_id=bal.facility_id").Joins("JOIN supply.locations l ON l.id=bal.location_id AND l.facility_id=bal.facility_id").Where("bal.facility_id=? AND i.kind='drug' AND lower(i.source_snapshot->>'code')=lower(?)", facility, strings.TrimSpace(drugCode)).Order("b.expires_on ASC NULLS LAST,b.code,l.code,bal.id").Limit(limit).Offset(offset).Scan(&items).Error
	if err != nil {
		return nil, err
	}
	for index := range items {
		v := &items[index]
		b, i, err := s.batch(ctx, tx, facility, v.BatchID)
		if err != nil {
			return nil, err
		}
		v.ExpiresOn = b.ExpiresOn
		v.Blocked = !s.eligible(b, i)
		if _, err = s.location(ctx, tx, facility, v.LocationID, true); err != nil {
			var p *problem
			if errors.As(err, &p) && p.Status == 409 {
				v.Blocked = true
			} else {
				return nil, err
			}
		}
		v.Available = decimal.MustParse("0")
		if !v.Blocked {
			v.Available, err = v.OnHand.Sub(v.Reserved)
			if err != nil {
				return nil, err
			}
		}
	}
	return items, nil
}
func (s *Service) RecallBatch(ctx context.Context, tx *gorm.DB, facility, actor, batchID string, wantVersion int64, reason, evidence, request string) (supplyapi.BatchReceipt, error) {
	var result supplyapi.BatchReceipt
	if err := s.lock(ctx, tx, facility, actor); err != nil {
		return result, err
	}
	v, _, err := s.batch(ctx, tx, facility, batchID)
	if err != nil {
		return result, err
	}
	if err = version(v.Version, wantVersion); err != nil {
		return result, err
	}
	if !text(reason, 10, 1000) || !text(evidence, 3, 500) {
		return result, invalid("Alasan/bukti recall wajib sah.")
	}
	if v.Status == "recalled" {
		return result, conflict("Batch sudah recalled; baca histori sumber.")
	}
	obj, err := s.batchStatus(ctx, tx, identityapi.Principal{ID: actor, FacilityID: facility}, v.ID, StateInput{Version: v.Version, Status: "recalled", Reason: reason, EvidenceRef: evidence}, request)
	if err != nil {
		return result, err
	}
	_ = obj
	if err = tx.Where("facility_id=? AND id=?", facility, v.ID).Take(&v).Error; err != nil {
		return result, err
	}
	return supplyapi.BatchReceipt{BatchID: v.ID, Status: v.Status, Version: v.Version}, nil
}
func (s *Service) DestroyStock(ctx context.Context, tx *gorm.DB, facility, actor string, in supplyapi.DestroyInput, request string) (supplyapi.Result, error) {
	var result supplyapi.Result
	if err := s.lock(ctx, tx, facility, actor); err != nil {
		return result, err
	}
	in.BatchID = strings.ToLower(in.BatchID)
	in.LocationID = strings.ToLower(in.LocationID)
	if !text(in.Reason, 10, 1000) || !text(in.EvidenceRef, 3, 500) {
		return result, invalid("Pemusnahan memerlukan alasan/bukti sumber.")
	}
	obj, replayed, err := s.source(ctx, tx, facility, "pharmacy.disposal", in.SourceKey, 1, "destroy", in.BatchID, in.LocationID, nil, in, func() (any, error) {
		b, i, err := s.batch(ctx, tx, facility, in.BatchID)
		if err != nil {
			return nil, err
		}
		if s.eligible(b, i) {
			return nil, conflict("Pemusnahan hanya untuk batch quarantine/recalled/expired atau item tidak aktif.")
		}
		if _, err = s.location(ctx, tx, facility, in.LocationID, false); err != nil {
			return nil, err
		}
		bal, err := s.balance(ctx, tx, facility, b, in.LocationID)
		if err != nil {
			return nil, err
		}
		if err = version(bal.Version, in.ExpectedVersion); err != nil {
			return nil, err
		}
		qty, err := quantity(in.BaseQuantity, false)
		if err != nil {
			return nil, err
		}
		if i.SerialTracked && qty.Cmp(decimal.MustParse("1")) != 0 {
			return nil, invalid("Pemusnahan serial harus satu unit utuh.")
		}
		next, err := bal.OnHand.Sub(qty)
		if err != nil {
			return nil, err
		}
		if err = s.saveBalance(ctx, tx, &bal, next, bal.Reserved); err != nil {
			return nil, err
		}
		delta, err := qty.Neg()
		if err != nil {
			return nil, err
		}
		m, err := s.movement(ctx, tx, identityapi.Principal{ID: actor, FacilityID: facility}, b, bal.LocationID, "destruction", id(), "pharmacy.disposal", in.SourceKey, 1, delta, in.EvidenceRef, in.Reason, s.now(), nil, nil, "destroy", request)
		if err != nil {
			return nil, err
		}
		return supplyapi.Result{MovementID: m.ID, BatchID: b.ID, LocationID: bal.LocationID, Version: bal.Version}, nil
	})
	if err != nil {
		return result, err
	}
	if err = json.Unmarshal(jsonValue(obj), &result); err != nil {
		return result, err
	}
	result.Replayed = replayed
	return result, nil
}
