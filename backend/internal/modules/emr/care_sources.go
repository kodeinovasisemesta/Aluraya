package emr

import (
	emrapi "aluraya/backend/internal/modules/emr/api"
	"context"
	"encoding/json"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// LookupCareCritical is a trusted owner source, not clinical authorization.
// Care checks its current encounter/staff relationship before exposing it. Care
// nursing acknowledgment never changes the doctor's EMR acknowledgment.
func (s *Service) LookupCareCritical(ctx context.Context, tx *gorm.DB, facility, id string) (json.RawMessage, error) {
	if !emrTx(tx) || !emrUUID.MatchString(facility) || !emrUUID.MatchString(id) {
		return nil, emrInvalid("Sumber hasil kritis memerlukan transaksi dan ID sah.")
	}
	var item CriticalResult
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=?", facility, id).Take(&item).Error; err != nil {
		return nil, err
	}
	return json.Marshal(item)
}

// Includes fulfilled tasks: pharmacy fulfillment is the starting source for
// routine administration, so the pending-task prescription picker is unsuitable.
func (s *Service) ListCarePrescriptions(ctx context.Context, tx *gorm.DB, facility, encounter string, limit, offset int) ([]emrapi.PrescriptionOrder, error) {
	if !emrTx(tx) || !emrUUID.MatchString(facility) || !emrUUID.MatchString(encounter) || limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, emrInvalid("Sumber resep dan halaman harus sah.")
	}
	var rows []struct{ ID string }
	if err := tx.WithContext(ctx).Model(&Order{}).Select("id").Where("facility_id=? AND encounter_id=? AND kind='prescription' AND status='submitted'", facility, encounter).Order("requested_at,id").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, err
	}
	items := []emrapi.PrescriptionOrder{}
	for _, row := range rows {
		v, err := s.LookupPrescriptionOrder(ctx, tx, facility, row.ID)
		if err != nil {
			return nil, err
		}
		items = append(items, v)
	}
	return items, nil
}

// SnapshotCareOrders refuses an incomplete snapshot; it never silently omits an
// active instruction from a handover. This is source evidence, not a signoff.
func (s *Service) SnapshotCareOrders(ctx context.Context, tx *gorm.DB, facility, encounter string) (json.RawMessage, error) {
	if !emrTx(tx) || !emrUUID.MatchString(facility) || !emrUUID.MatchString(encounter) {
		return nil, emrInvalid("Sumber handover memerlukan transaksi dan UUID sah.")
	}
	var rows []Order
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND encounter_id=? AND status='submitted' AND (kind='prescription' OR EXISTS(SELECT 1 FROM emr.order_tasks ct WHERE ct.facility_id=emr.orders.facility_id AND ct.order_id=emr.orders.id AND ct.status NOT IN ('completed','cancelled'))) AND NOT EXISTS(SELECT 1 FROM emr.prescription_stops ps WHERE ps.facility_id=emr.orders.facility_id AND ps.order_id=emr.orders.id)", facility, encounter).Order("created_at,id").Limit(201).Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) > 200 {
		return nil, emrConflict("Instruksi aktif melebihi batas snapshot handover; rekonsiliasi scope sebelum melanjutkan.")
	}
	items := []map[string]any{}
	for _, v := range rows {
		var task Task
		if err := tx.WithContext(ctx).Where("facility_id=? AND order_id=?", facility, v.ID).Take(&task).Error; err != nil {
			return nil, err
		}
		instructionStatus, instructionVersion, stoppedAt, err := s.prescriptionInstruction(ctx, tx, facility, v)
		if err != nil {
			return nil, err
		}
		items = append(items, map[string]any{"id": v.ID, "kind": v.Kind, "code": v.Code, "quantity": v.Quantity, "instructions": v.Instructions, "prescription": v.Prescription, "status": v.Status, "version": v.Version, "requested_at": v.RequestedAt, "task": map[string]any{"id": task.ID, "status": task.Status, "version": task.Version}, "instruction_status": instructionStatus, "instruction_version": instructionVersion, "stopped_at": stoppedAt})
	}
	return json.Marshal(map[string]any{"items": items, "count": len(items), "complete": true, "source": "emr.orders", "scope": "active_prescriptions_and_outstanding_tasks", "limit": 200})
}

func (s *Service) ListCareCritical(ctx context.Context, tx *gorm.DB, facility, encounter string, limit, offset int) ([]json.RawMessage, error) {
	if !emrTx(tx) || !emrUUID.MatchString(facility) || !emrUUID.MatchString(encounter) || limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, emrInvalid("Sumber dan halaman hasil kritis wajib sah.")
	}
	var rows []struct{ ID string }
	if err := tx.WithContext(ctx).Model(&CriticalResult{}).Select("id").Where("facility_id=? AND encounter_id=?", facility, encounter).Order("received_at,id").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, err
	}
	items := []json.RawMessage{}
	for _, row := range rows {
		raw, err := s.LookupCareCritical(ctx, tx, facility, row.ID)
		if err != nil {
			return nil, err
		}
		items = append(items, raw)
	}
	return items, nil
}
