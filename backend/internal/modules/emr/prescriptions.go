package emr

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"strconv"

	emrapi "aluraya/backend/internal/modules/emr/api"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) LookupPrescriptionOrder(ctx context.Context, tx *gorm.DB, facility, id string) (emrapi.PrescriptionOrder, error) {
	var result emrapi.PrescriptionOrder
	if !emrTx(tx) || !emrUUID.MatchString(id) || s.ports.Encounters == nil || s.ports.MPIIdentitySnapshots == nil {
		return result, emrInvalid("Sumber resep memerlukan transaksi owner dan ID sah.")
	}
	var order Order
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=? AND kind='prescription'", facility, id).Take(&order).Error; err != nil {
		return result, err
	}
	var task Task
	if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND order_id=?", facility, order.ID).Take(&task).Error; err != nil {
		return result, err
	}
	enc, err := s.ports.Encounters.LookupEncounter(ctx, tx, facility, order.EncounterID)
	if err != nil {
		return result, err
	}
	patient, err := s.ports.MPIIdentitySnapshots.SnapshotReference(ctx, tx, facility, order.OriginalPatientID)
	if err != nil {
		return result, err
	}
	raw, err := json.Marshal(patient)
	if err != nil {
		return result, err
	}
	rx, err := json.Marshal(order.Prescription)
	if err != nil {
		return result, err
	}
	result.DiagnosticOrder = emrapi.DiagnosticOrder{BaseTariffEligible: enc.BaseTariffEligible, ID: order.ID, EncounterID: order.EncounterID, OriginalPatientID: order.OriginalPatientID, CanonicalPatientID: patient.Canonical.ID, Kind: order.Kind, Code: order.Code, Quantity: order.Quantity, Priority: order.Priority, Instructions: order.Instructions, RequestedAt: order.RequestedAt, Status: order.Status, Version: order.Version, EncounterVersion: enc.Version, AdministrativeStatus: enc.AdministrativeStatus, PatientVersion: patient.Resolution.Version, PatientSnapshot: raw, SourceSnapshot: order.SourceSnapshot, Task: emrapi.DiagnosticTask{ID: task.ID, Status: task.Status, Version: task.Version}}
	result.Prescription = rx
	result.CreatedBy = order.CreatedBy
	result.InstructionStatus, result.InstructionVersion, result.StoppedAt, err = s.prescriptionInstruction(ctx, tx, facility, order)
	if err != nil {
		return result, err
	}
	result.PrescriberUserID = enc.DoctorUserID
	result.AllergySnapshot = order.AllergySnapshot
	safety, previous, err := s.safetyEvidence(ctx, tx, ClinicalContext{Encounter: enc, Patient: patient})
	if err != nil {
		return result, err
	}
	result.CurrentSafety, err = json.Marshal(safety)
	if err != nil {
		return result, err
	}
	result.PreviousSafety = []json.RawMessage{}
	for _, v := range previous {
		raw, err := json.Marshal(v)
		if err != nil {
			return result, err
		}
		result.PreviousSafety = append(result.PreviousSafety, raw)
	}
	result.RetainedSafety, err = s.retainedPrescriptionSafety(ctx, tx, facility, order.OriginalPatientID)
	if err != nil {
		return result, err
	}
	return result, nil
}

// The ten visible previous reviews are a presentation window, never the scope
// of clinical safety checks. Preserve positive evidence even if a review was
// overwritten on the same encounter or has fallen outside that window. Hash
// every owner current/history snapshot in stable order while streaming rows;
// callers receive only a fixed-size summary rather than unbounded patient data.
func (s *Service) retainedPrescriptionSafety(ctx context.Context, tx *gorm.DB, facility, patientID string) (emrapi.RetainedSafetyEvidence, error) {
	var result emrapi.RetainedSafetyEvidence
	if !emrTx(tx) || !emrUUID.MatchString(facility) || !emrUUID.MatchString(patientID) || s.ports.MPIReferenceGroups == nil {
		return result, emrInvalid("Bukti keselamatan resep memerlukan transaksi owner dan grup identitas sah.")
	}
	ids, err := s.ports.MPIReferenceGroups.ResolveReferenceIDs(ctx, tx, facility, patientID)
	if err != nil {
		return result, err
	}
	rows, err := tx.WithContext(ctx).Raw(`WITH selected AS (
		SELECT * FROM emr.safety_reviews
		WHERE facility_id=? AND (original_patient_id IN ? OR canonical_patient_id IN ?)
	)
	SELECT 'current' AS source, r.id::text AS id, r.version,
	       to_jsonb(r)::text AS snapshot, r.allergy_status='present' AS positive
	FROM selected r
	UNION ALL
	SELECT 'history' AS source, h.id::text AS id, h.version,
	       h.snapshot::text AS snapshot, COALESCE(h.snapshot->>'allergy_status','')='present' AS positive
	FROM emr.safety_history h
	JOIN selected r ON r.id=h.review_id AND r.facility_id=h.facility_id
	ORDER BY source,id`, facility, ids, ids).Rows()
	if err != nil {
		return result, err
	}
	defer rows.Close()
	hash := sha256.New()
	_, _ = hash.Write([]byte("aluraya.emr.retained-safety.v1"))
	for rows.Next() {
		var source, id, snapshot string
		var version int64
		var positive bool
		if err = rows.Scan(&source, &id, &version, &snapshot, &positive); err != nil {
			return result, err
		}
		for _, part := range []string{source, id, strconv.FormatInt(version, 10), snapshot} {
			var length [8]byte
			binary.BigEndian.PutUint64(length[:], uint64(len(part)))
			_, _ = hash.Write(length[:])
			_, _ = hash.Write([]byte(part))
		}
		if source == "history" {
			result.HistoryCount++
		}
		result.PositiveHistory = result.PositiveHistory || positive
	}
	if err = rows.Err(); err != nil {
		return result, err
	}
	result.EvidenceHash = hex.EncodeToString(hash.Sum(nil))
	return result, nil
}
func (s *Service) ListPrescriptionOrders(ctx context.Context, tx *gorm.DB, facility string, limit, offset int) ([]emrapi.PrescriptionOrder, error) {
	if !emrTx(tx) || limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, emrInvalid("Referensi resep/pagination tidak sah.")
	}
	var rows []struct{ ID string }
	if err := tx.WithContext(ctx).Table("emr.orders o").Select("o.id").Joins("JOIN emr.order_tasks t ON t.order_id=o.id AND t.facility_id=o.facility_id").Where("o.facility_id=? AND o.kind='prescription' AND o.status='submitted' AND t.status='pending'", facility).Order("o.created_at,o.id").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, err
	}
	items := []emrapi.PrescriptionOrder{}
	for _, row := range rows {
		v, err := s.LookupPrescriptionOrder(ctx, tx, facility, row.ID)
		if err != nil {
			return nil, err
		}
		if v.Status == "submitted" && v.Task.Status == "pending" && v.AdministrativeStatus != "cancelled" {
			items = append(items, v)
		}
	}
	return items, nil
}
func (s *Service) AuthorizePrescriptionDoctor(ctx context.Context, tx *gorm.DB, facility, actor, encounter string) error {
	return s.AuthorizeDiagnosticViewer(ctx, tx, facility, actor, encounter)
}
