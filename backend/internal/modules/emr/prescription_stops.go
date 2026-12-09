package emr

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/httpserver"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"net/http"
	"time"
)

type PrescriptionStop struct {
	ID                string          `json:"id"`
	FacilityID        string          `json:"-"`
	OrderID           string          `json:"order_id"`
	EncounterID       string          `json:"encounter_id"`
	OriginalPatientID string          `json:"original_patient_id"`
	OrderVersion      int64           `json:"order_version"`
	Version           int64           `json:"version"`
	StoppedAt         time.Time       `json:"stopped_at"`
	RecordedAt        time.Time       `json:"recorded_at"`
	StoppedBy         string          `json:"stopped_by"`
	Reason            string          `json:"reason"`
	EvidenceRef       string          `json:"evidence_ref"`
	SourceSnapshot    json.RawMessage `json:"source_snapshot" gorm:"type:jsonb"`
	SHA256            string          `json:"sha256"`
}

func (PrescriptionStop) TableName() string { return "emr.prescription_stops" }

// prescriptionStopHash survives the timestamptz/jsonb storage round trip.
// The recorded digest is excluded, timestamps use PostgreSQL precision in UTC,
// and nested JSON object keys are sorted without converting numbers to float64.
func prescriptionStopHash(v PrescriptionStop) (string, error) {
	v.SHA256 = ""
	v.StoppedAt = v.StoppedAt.UTC().Truncate(time.Microsecond)
	v.RecordedAt = v.RecordedAt.UTC().Truncate(time.Microsecond)
	b, e := json.Marshal(v)
	if e != nil {
		return "", e
	}
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.UseNumber()
	var normalized any
	if e = decoder.Decode(&normalized); e != nil {
		return "", e
	}
	b, e = json.Marshal(normalized)
	if e != nil {
		return "", e
	}
	digest := sha256.Sum256(b)
	return hex.EncodeToString(digest[:]), nil
}

type PrescriptionStopInput struct {
	ActionInput
	EvidenceRef string `json:"evidence_ref"`
}

func (s *Service) prescriptionInstruction(ctx context.Context, tx *gorm.DB, facility string, order Order) (string, int64, *time.Time, error) {
	var stop PrescriptionStop
	err := tx.WithContext(ctx).Where("facility_id=? AND order_id=?", facility, order.ID).Take(&stop).Error
	if err == nil {
		return "stopped", order.Version + stop.Version, &stop.StoppedAt, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return "", 0, nil, err
	}
	if order.Status != "submitted" {
		return "inactive", order.Version, nil, nil
	}
	return "active", order.Version, nil, nil
}

func (s *Service) stopPrescription(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in PrescriptionStopInput, request string) (any, error) {
	var order Order
	if !emrUUID.MatchString(id) {
		return nil, emrInvalid("ID resep wajib UUID.")
	}
	if e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&order).Error; e != nil {
		return nil, e
	}
	if order.Kind != "prescription" || order.Status != "submitted" || order.EncounterID != in.EncounterID {
		return nil, emrConflict("Penghentian hanya terhadap instruksi resep submitted pada kunjungan yang sama.")
	}
	if e := emrVersion(order.Version, in.Version); e != nil {
		return nil, e
	}
	if _, e := s.authorize(ctx, tx, p, order.EncounterID, &in.ContextInput, "prescription-stop:"+order.ID); e != nil {
		return nil, e
	}
	if e := orderReason(in.Reason); e != nil {
		return nil, e
	}
	if !emrText(in.EvidenceRef, 8, 500) {
		return nil, emrInvalid("Referensi bukti penghentian wajib8–500 karakter.")
	}
	status, _, _, e := s.prescriptionInstruction(ctx, tx, p.FacilityID, order)
	if e != nil {
		return nil, e
	}
	if status != "active" {
		return nil, emrConflict("Instruksi telah dihentikan; sumber historis tetap tersedia.")
	}
	now := s.now().UTC().Truncate(time.Microsecond)
	source, e := json.Marshal(order)
	if e != nil {
		return nil, e
	}
	v := PrescriptionStop{ID: emrID(), FacilityID: p.FacilityID, OrderID: order.ID, EncounterID: order.EncounterID, OriginalPatientID: order.OriginalPatientID, OrderVersion: order.Version, Version: 1, StoppedAt: now, RecordedAt: now, StoppedBy: p.ID, Reason: in.Reason, EvidenceRef: in.EvidenceRef, SourceSnapshot: source}
	digest, e := prescriptionStopHash(v)
	if e != nil {
		return nil, e
	}
	v.SHA256 = digest
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	if e = s.event(ctx, tx, p, "emr.prescription.stopped", "emr_prescription", order.ID, request); e != nil {
		return nil, e
	}
	if _, e = s.emitEvent(ctx, tx, p.FacilityID, "emr.prescription.stopped.v1", "stop:"+v.ID, map[string]any{"order_id": order.ID, "encounter_id": order.EncounterID, "instruction_version": order.Version + 1, "stop_id": v.ID}); e != nil {
		return nil, e
	}
	return map[string]any{"item": v, "instruction_status": "stopped"}, nil
}
func (s *Service) stopPrescriptionHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	var in PrescriptionStopInput
	if !emrDecode(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	if _, e := s.readOrder(r.Context(), p, id); e != nil {
		emrFailure(w, e)
		return
	}
	s.mutationHTTP(w, r, p, "prescription."+id+".stop", in.IdempotencyKey, in, 201, func(tx *gorm.DB) (any, error) {
		return s.stopPrescription(r.Context(), tx, p, id, in, httpserver.RequestID(r.Context()))
	})
}
