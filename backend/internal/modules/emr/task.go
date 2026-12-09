package emr

import (
	emrapi "aluraya/backend/internal/modules/emr/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

func sourceDomain(kind string) string {
	switch kind {
	case "lab":
		return "diagnostics.lab"
	case "radiology":
		return "diagnostics.radiology"
	case "prescription":
		return "pharmacy.dispensing"
	case "procedure":
		return "care.procedure"
	case "consultation":
		return "care.consultation"
	}
	return ""
}
func clinicalHash(v any) (string, error) {
	b, e := json.Marshal(v)
	if e != nil {
		return "", e
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}
func (s *Service) sourceTransaction(ctx context.Context, tx *gorm.DB, facility, actor string) error {
	if !emrTx(tx) || !emrUUID.MatchString(facility) || !emrUUID.MatchString(actor) {
		return emrInvalid("Recorder klinis memerlukan transaksi SQL dan actor/fasilitas yang sah.")
	}
	if e := tx.WithContext(ctx).Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?,0))`, "emr:"+strings.ToLower(facility)).Error; e != nil {
		return e
	}
	if e := identityapi.ValidateUser(ctx, tx, facility, actor); e != nil {
		return emrForbidden("Actor sumber tidak aktif dalam fasilitas.")
	}
	return nil
}

// RecordTaskTransition is an internal producer contract, not a way for a public
// client to assert that a clinical action or dispense really occurred. The future
// owner module validates its source and writes both source and receipt in tx.
func (s *Service) RecordTaskTransition(ctx context.Context, tx *gorm.DB, facility string, in emrapi.TaskTransition, actor, request string) (emrapi.TaskResult, error) {
	var result emrapi.TaskResult
	facility = strings.ToLower(facility)
	actor = strings.ToLower(actor)
	in.TaskID = strings.ToLower(in.TaskID)
	if e := s.sourceTransaction(ctx, tx, facility, actor); e != nil {
		return result, e
	}
	if !emrUUID.MatchString(in.TaskID) || !emrText(in.SourceKey, 1, 128) || in.SourceRevision < 1 || in.ExpectedVersion < 1 {
		return result, emrInvalid("Identitas/revisi sumber task wajib valid.")
	}
	hash, e := clinicalHash(in)
	if e != nil {
		return result, e
	}
	var receipt taskReceipt
	e = tx.Where("facility_id=? AND source_domain=? AND source_key=? AND source_revision=?", facility, in.SourceDomain, in.SourceKey, in.SourceRevision).Take(&receipt).Error
	if e == nil {
		if receipt.PayloadHash != hash {
			return result, emrConflict("Revisi sumber task dipakai dengan payload berbeda.")
		}
		if e = json.Unmarshal(receipt.Result, &result); e != nil {
			return result, e
		}
		result.Replayed = true
		return result, nil
	}
	if !errors.Is(e, gorm.ErrRecordNotFound) {
		return result, e
	}
	// A source work-item key remains bound to one task across all revisions.
	var priorBinding taskReceipt
	e = tx.Where("facility_id=? AND source_domain=? AND source_key=?", facility, in.SourceDomain, in.SourceKey).Order("source_revision DESC").Take(&priorBinding).Error
	if e == nil {
		var bound emrapi.TaskResult
		if e = json.Unmarshal(priorBinding.Result, &bound); e != nil {
			return result, e
		}
		if bound.TaskID != in.TaskID {
			return result, emrConflict("Kunci sumber task telah terikat pada task berbeda.")
		}
	} else if !errors.Is(e, gorm.ErrRecordNotFound) {
		return result, e
	}
	var item Task
	if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", facility, in.TaskID).Take(&item).Error; e != nil {
		return result, e
	}
	if in.SourceDomain != sourceDomain(item.Kind) {
		return result, emrForbidden("Domain sumber tidak sesuai jenis task.")
	}
	if e = emrVersion(item.Version, in.ExpectedVersion); e != nil {
		return result, e
	}
	if item.Status != "pending" && (item.SourceDomain != in.SourceDomain || item.SourceKey != in.SourceKey || in.SourceRevision <= item.SourceRevision) {
		return result, emrConflict("Binding sumber task tetap dan revisi harus meningkat.")
	}
	valid := (item.Status == "pending" && in.Status == "accepted") || (item.Status == "accepted" && (in.Status == "started" || in.Status == "cancelled")) || (item.Status == "started" && in.Status == "completed")
	if !valid {
		return result, emrConflict("Transisi task sumber tidak sesuai urutan atau sudah terminal.")
	}
	var order Order
	if e = tx.Where("facility_id=? AND id=? AND status='submitted'", facility, item.OrderID).Take(&order).Error; e != nil {
		return result, e
	}
	if s.ports.MPIReferences == nil {
		return result, emrInvalid("Pencatatan binding pasien belum tersedia.")
	}
	if e = s.ports.MPIReferences.RecordReferenceUse(ctx, tx, facility, order.OriginalPatientID, "emr", fmt.Sprintf("task:%s:%d", item.ID, item.Version+1)); e != nil {
		return result, e
	}
	item.Status = in.Status
	item.SourceDomain = in.SourceDomain
	item.SourceKey = in.SourceKey
	item.SourceRevision = in.SourceRevision
	item.Version++
	item.UpdatedAt = s.now()
	if e = tx.Save(&item).Error; e != nil {
		return result, e
	}
	result = emrapi.TaskResult{TaskID: item.ID, Version: item.Version, Status: item.Status}
	data, e := json.Marshal(result)
	if e != nil {
		return result, e
	}
	if e = tx.Create(&taskReceipt{FacilityID: facility, SourceDomain: in.SourceDomain, SourceKey: in.SourceKey, SourceRevision: in.SourceRevision, PayloadHash: hash, Result: data, CreatedAt: s.now()}).Error; e != nil {
		return result, e
	}
	p := identityapi.Principal{ID: actor, FacilityID: facility}
	if e = s.event(ctx, tx, p, "emr.task.source_transition", "emr_order_task", item.ID, request); e != nil {
		return result, e
	}
	_, e = s.emitEvent(ctx, tx, facility, "emr.task.source_transition.v1", fmt.Sprintf("task:%s:%d", item.ID, item.Version), map[string]any{"task_id": item.ID, "order_id": item.OrderID, "encounter_id": item.EncounterID, "task_version": item.Version, "status": item.Status})
	return result, e
}

// RecordCritical is called only by a future validated Diagnostics producer in
// its own SQL transaction. It never claims message delivery or physician read.
func (s *Service) RecordCritical(ctx context.Context, tx *gorm.DB, facility string, in emrapi.CriticalInput, actor, request string) (emrapi.CriticalReceipt, error) {
	var result emrapi.CriticalReceipt
	facility = strings.ToLower(facility)
	actor = strings.ToLower(actor)
	in.EncounterID = strings.ToLower(in.EncounterID)
	in.OrderID = strings.ToLower(in.OrderID)
	if e := s.sourceTransaction(ctx, tx, facility, actor); e != nil {
		return result, e
	}
	if !emrUUID.MatchString(in.EncounterID) || !emrUUID.MatchString(in.OrderID) || !emrText(in.SourceKey, 1, 128) || in.SourceRevision < 1 || !emrText(in.Summary, 1, 2000) || in.OccurredAt.IsZero() || in.OccurredAt.After(s.now().Add(5*time.Minute)) {
		return result, emrInvalid("Bukti sumber hasil kritis dan waktu kejadian wajib valid.")
	}
	hash, e := clinicalHash(in)
	if e != nil {
		return result, e
	}
	var old CriticalResult
	e = tx.Where("facility_id=? AND source_domain=? AND source_key=? AND source_revision=?", facility, in.SourceDomain, in.SourceKey, in.SourceRevision).Take(&old).Error
	if e == nil {
		if old.PayloadHash != hash {
			return result, emrConflict("Revisi hasil kritis dipakai dengan payload berbeda.")
		}
		return emrapi.CriticalReceipt{CriticalID: old.ID, ReceivedAt: old.ReceivedAt, Replayed: true}, nil
	}
	if !errors.Is(e, gorm.ErrRecordNotFound) {
		return result, e
	}
	var priorResult CriticalResult
	e = tx.Where("facility_id=? AND source_domain=? AND source_key=?", facility, in.SourceDomain, in.SourceKey).Order("source_revision DESC").Take(&priorResult).Error
	if e == nil {
		if priorResult.OrderID != in.OrderID || priorResult.EncounterID != in.EncounterID {
			return result, emrConflict("Kunci hasil kritis terikat pada order/kunjungan berbeda.")
		}
	} else if !errors.Is(e, gorm.ErrRecordNotFound) {
		return result, e
	}
	var order Order
	if e = tx.Where("facility_id=? AND id=? AND encounter_id=? AND status='submitted'", facility, in.OrderID, in.EncounterID).Take(&order).Error; e != nil {
		return result, e
	}
	if (order.Kind != "lab" && order.Kind != "radiology") || in.SourceDomain != sourceDomain(order.Kind) {
		return result, emrForbidden("Hasil kritis harus berasal dari domain penunjang sesuai order.")
	}
	var task Task
	if e = tx.Where("facility_id=? AND order_id=? AND source_domain=? AND status IN ?", facility, order.ID, in.SourceDomain, []string{"accepted", "started", "completed"}).Take(&task).Error; e != nil {
		return result, emrConflict("Task belum memiliki sumber penunjang yang diterima.")
	}
	id := emrID()
	if s.ports.MPIReferences == nil {
		return result, emrInvalid("Binding pasien wajib tersedia.")
	}
	if e = s.ports.MPIReferences.RecordReferenceUse(ctx, tx, facility, order.OriginalPatientID, "emr", "critical:"+id); e != nil {
		return result, e
	}
	now := s.now()
	item := CriticalResult{ID: id, FacilityID: facility, EncounterID: order.EncounterID, OrderID: order.ID, SourceDomain: in.SourceDomain, SourceKey: in.SourceKey, SourceRevision: in.SourceRevision, PayloadHash: hash, Summary: in.Summary, OccurredAt: in.OccurredAt, ReceivedAt: now, Status: "received", Version: 1, CreatedAt: now}
	if e = tx.Create(&item).Error; e != nil {
		return result, e
	}
	if e = tx.Create(&CriticalHistory{ID: emrID(), FacilityID: facility, CriticalID: id, Action: "received", ActorID: actor, OccurredAt: now}).Error; e != nil {
		return result, e
	}
	p := identityapi.Principal{ID: actor, FacilityID: facility}
	if e = s.event(ctx, tx, p, "emr.critical.received", "emr_critical", id, request); e != nil {
		return result, e
	}
	if _, e = s.emitEvent(ctx, tx, facility, "emr.critical.received.v1", "critical:"+id, map[string]any{"critical_id": id, "order_id": order.ID, "encounter_id": order.EncounterID, "critical_version": item.Version}); e != nil {
		return result, e
	}
	return emrapi.CriticalReceipt{CriticalID: id, ReceivedAt: now}, nil
}
func (s *Service) transitionCritical(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id, action string, in OrderMutation, request string) (CriticalResult, error) {
	var item CriticalResult
	if !emrUUID.MatchString(id) {
		return item, emrInvalid("ID hasil kritis tidak valid.")
	}
	if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&item).Error; e != nil {
		return item, e
	}
	if e := emrVersion(item.Version, in.Version); e != nil {
		return item, e
	}
	if item.EncounterID != in.EncounterID {
		return item, emrConflict("Konteks hasil kritis berbeda.")
	}
	if _, e := s.authorize(ctx, tx, p, item.EncounterID, &in.ContextInput, fmt.Sprintf("critical:%s:%d", id, item.Version+1)); e != nil {
		return item, e
	}
	if e := orderReason(in.Reason); e != nil {
		return item, e
	}
	now := s.now()
	switch action {
	case "acknowledge":
		if item.Status != "received" && item.Status != "escalated" {
			return item, emrConflict("Hasil kritis sudah di-acknowledge.")
		}
		item.Status = "acknowledged"
		item.AcknowledgedAt = &now
		item.AcknowledgedBy = &p.ID
	case "escalate":
		if item.Status != "received" {
			return item, emrConflict("Eskalasi telah dicatat atau hasil telah di-acknowledge.")
		}
		item.Status = "escalated"
		item.EscalatedAt = &now
		item.EscalatedBy = &p.ID
	default:
		return item, emrInvalid("Aksi hasil kritis tidak valid.")
	}
	item.Version++
	if e := tx.Save(&item).Error; e != nil {
		return item, e
	}
	if e := tx.Create(&CriticalHistory{ID: emrID(), FacilityID: p.FacilityID, CriticalID: item.ID, Action: action, Reason: in.Reason, ActorID: p.ID, OccurredAt: now}).Error; e != nil {
		return item, e
	}
	if e := s.event(ctx, tx, p, "emr.critical."+action, "emr_critical", item.ID, request); e != nil {
		return item, e
	}
	_, e := s.emitEvent(ctx, tx, p.FacilityID, "emr.critical."+action+".v1", fmt.Sprintf("critical:%s:%d", item.ID, item.Version), map[string]any{"critical_id": item.ID, "order_id": item.OrderID, "encounter_id": item.EncounterID, "critical_version": item.Version})
	return item, e
}
