package emr

import (
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ClaimClinicalFacts exposes final source evidence for a financial case. It does
// not authorize arbitrary RME reads, expose drafts or change clinical coding.
func (s *Service) ClaimClinicalFacts(ctx context.Context, tx *gorm.DB, facility, encounterID string) (json.RawMessage, error) {
	if !emrTx(tx) || !emrUUID.MatchString(encounterID) || s.ports.Encounters == nil {
		return nil, emrInvalid("Bukti klinis klaim memerlukan transaksi owner dan konteks sah.")
	}
	enc, e := s.ports.Encounters.LookupEncounter(ctx, tx, facility, encounterID)
	if e != nil {
		return nil, e
	}
	docs := []Document{}
	if e = tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND encounter_id=? AND status='final'", facility, encounterID).Order("finalized_at,id").Limit(1001).Find(&docs).Error; e != nil {
		return nil, e
	}
	if len(docs) > 1000 {
		return nil, emrConflict("Bukti final melampaui batas pemeriksaan; rekonsiliasi kapasitas diperlukan.")
	}
	final := []map[string]any{}
	diagnoses := []map[string]any{}
	procedures := []map[string]any{}
	for _, d := range docs {
		if len(d.SHA256) != 64 {
			return nil, emrConflict("Dokumen final tidak mempunyai hash sah.")
		}
		final = append(final, map[string]any{"id": d.ID, "kind": d.Kind, "version": d.Version, "sha256": d.SHA256, "title": d.Title, "summary": d.Content.Summary, "occurred_at": d.OccurredAt, "addendum_of_id": d.AddendumOfID})
		for _, dx := range d.Content.Diagnoses {
			diagnoses = append(diagnoses, map[string]any{"code": dx.Code, "role": dx.Role, "snapshot": dx.Snapshot, "source_document_id": d.ID, "source_sha256": d.SHA256})
		}
	}
	var rows []struct {
		ID             string
		Code           string
		Kind           string
		Quantity       string
		SourceSnapshot json.RawMessage
		TaskID         string
		TaskVersion    int64
	}
	e = tx.Table("emr.orders o").Select("o.id,o.code,o.kind,o.quantity::text,o.source_snapshot,t.id AS task_id,t.version AS task_version").Joins("JOIN emr.order_tasks t ON t.order_id=o.id AND t.facility_id=o.facility_id").Where("o.facility_id=? AND o.encounter_id=? AND o.kind IN('procedure','consultation') AND o.status='submitted' AND t.status='completed'", facility, encounterID).Order("o.created_at,o.id").Limit(1001).Find(&rows).Error
	if e != nil {
		return nil, e
	}
	if len(rows) > 1000 {
		return nil, emrConflict("Bukti tindakan melampaui batas pemeriksaan; rekonsiliasi kapasitas diperlukan.")
	}
	for _, r := range rows {
		procedures = append(procedures, map[string]any{"id": r.ID, "code": r.Code, "kind": r.Kind, "quantity": r.Quantity, "source_snapshot": r.SourceSnapshot, "task_id": r.TaskID, "task_version": r.TaskVersion, "status": "completed"})
	}
	return json.Marshal(map[string]any{"encounter_id": enc.ID, "original_patient_id": enc.OriginalPatientID, "encounter_version": enc.Version, "administrative_status": enc.AdministrativeStatus, "final_documents": final, "diagnoses": diagnoses, "procedures": procedures})
}
