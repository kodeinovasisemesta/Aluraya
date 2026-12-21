package emr

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	emrapi "aluraya/backend/internal/modules/emr/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Service) LookupDiagnosticOrder(ctx context.Context, tx *gorm.DB, facility, orderID string) (emrapi.DiagnosticOrder, error) {
	var result emrapi.DiagnosticOrder
	if !emrTx(tx) || !emrUUID.MatchString(orderID) || s.ports.Encounters == nil || s.ports.MPIIdentitySnapshots == nil {
		return result, emrInvalid("Referensi order penunjang memerlukan transaksi owner dan ID sah.")
	}
	var order Order
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=? AND kind IN ('lab','radiology')", facility, orderID).Take(&order).Error; err != nil {
		return result, err
	}
	var task Task
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND order_id=?", facility, order.ID).Take(&task).Error; err != nil {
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
	return emrapi.DiagnosticOrder{BaseTariffEligible: enc.BaseTariffEligible, ID: order.ID, EncounterID: order.EncounterID, OriginalPatientID: order.OriginalPatientID, CanonicalPatientID: patient.Canonical.ID, Kind: order.Kind, Code: order.Code, Quantity: order.Quantity, Priority: order.Priority, Instructions: order.Instructions, RequestedAt: order.RequestedAt, Status: order.Status, Version: order.Version, EncounterVersion: enc.Version, AdministrativeStatus: enc.AdministrativeStatus, PatientVersion: patient.Resolution.Version, PatientSnapshot: raw, SourceSnapshot: order.SourceSnapshot, Task: emrapi.DiagnosticTask{ID: task.ID, Status: task.Status, Version: task.Version}}, nil
}
func (s *Service) ListDiagnosticOrders(ctx context.Context, tx *gorm.DB, facility, kind string, limit, offset int) ([]emrapi.DiagnosticOrder, error) {
	items := []emrapi.DiagnosticOrder{}
	if !emrTx(tx) || (kind != "lab" && kind != "radiology") || limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, emrInvalid("Jenis penunjang dan pagination tidak sah.")
	}
	var rows []struct{ ID string }
	if err := tx.WithContext(ctx).Table("emr.orders AS o").Select("o.id").Joins("JOIN emr.order_tasks AS t ON t.order_id=o.id AND t.facility_id=o.facility_id").Where("o.facility_id=? AND o.kind=? AND o.status='submitted' AND t.status='pending'", facility, kind).Order("o.created_at,o.id").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		item, err := s.LookupDiagnosticOrder(ctx, tx, facility, row.ID)
		if err != nil {
			return nil, err
		}
		if item.Status == "submitted" && item.Task.Status == "pending" && item.AdministrativeStatus != "cancelled" {
			items = append(items, item)
		}
	}
	return items, nil
}

type diagnosticResult struct {
	ID             string          `json:"id"`
	FacilityID     string          `json:"-"`
	OrderID        string          `json:"order_id"`
	EncounterID    string          `json:"encounter_id"`
	SourceDomain   string          `json:"source_domain"`
	SourceKey      string          `json:"source_key"`
	SourceRevision int64           `json:"source_revision"`
	PayloadHash    string          `json:"sha256"`
	Payload        json.RawMessage `json:"publication" gorm:"type:jsonb"`
	ActorID        string          `json:"actor_id"`
	ReceivedAt     time.Time       `json:"received_at"`
}

func (diagnosticResult) TableName() string { return "emr.diagnostic_results" }
func (s *Service) RecordDiagnosticResult(ctx context.Context, tx *gorm.DB, facility string, in emrapi.DiagnosticResultInput, actor, request string) (emrapi.DiagnosticResultReceipt, error) {
	var result emrapi.DiagnosticResultReceipt
	facility, actor, in.OrderID = strings.ToLower(facility), strings.ToLower(actor), strings.ToLower(in.OrderID)
	if err := s.sourceTransaction(ctx, tx, facility, actor); err != nil {
		return result, err
	}
	if !emrUUID.MatchString(in.OrderID) || !emrUUID.MatchString(in.SourceKey) || in.SourceRevision < 1 || len(in.Payload) == 0 || len(in.Payload) > 96<<10 {
		return result, emrInvalid("Sumber/revisi hasil rilis tidak sah.")
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(in.Payload, &payload); err != nil || payload == nil {
		return result, emrInvalid("Publikasi hasil harus objek JSON.")
	}
	var envelope struct {
		CaseID      string          `json:"case_id"`
		OrderID     string          `json:"order_id"`
		EncounterID string          `json:"encounter_id"`
		Kind        string          `json:"kind"`
		Revision    int64           `json:"revision"`
		Content     json.RawMessage `json:"content"`
		SHA256      string          `json:"sha256"`
		ReleasedAt  time.Time       `json:"released_at"`
	}
	if err := json.Unmarshal(in.Payload, &envelope); err != nil || envelope.CaseID != in.SourceKey || envelope.OrderID != in.OrderID || envelope.Revision != in.SourceRevision || envelope.ReleasedAt.IsZero() || envelope.ReleasedAt.After(s.now().Add(5*time.Minute)) || !emrUUID.MatchString(envelope.EncounterID) {
		return result, emrInvalid("Publikasi harus membawa sumber, revisi dan waktu rilis yang sesuai.")
	}
	content, err := canonicalEvidence(envelope.Content)
	if err != nil {
		return result, err
	}
	contentHash := sha256.Sum256(content)
	if envelope.SHA256 != hex.EncodeToString(contentHash[:]) {
		return result, emrConflict("Hash isi hasil tidak cocok dengan publikasi rilis.")
	}
	// Canonical object order is stable across JSONB round-trips. Clinical values
	// are strings, and raw JSON numbers are preserved by the shared canonicalizer.
	canonical, err := canonicalEvidence(in.Payload)
	if err != nil {
		return result, err
	}
	hashBytes := sha256.Sum256(canonical)
	hash := hex.EncodeToString(hashBytes[:])
	var old diagnosticResult
	err = tx.Where("facility_id=? AND source_domain=? AND source_key=? AND source_revision=?", facility, in.SourceDomain, in.SourceKey, in.SourceRevision).Take(&old).Error
	if err == nil {
		if old.OrderID != in.OrderID || old.PayloadHash != hash {
			return result, emrConflict("Revisi sumber hasil sudah digunakan berbeda.")
		}
		if err = s.event(ctx, tx, identityapi.Principal{ID: actor, FacilityID: facility}, "emr.diagnostic_result.replayed", "emr_diagnostic_result", old.ID, request); err != nil {
			return result, err
		}
		return emrapi.DiagnosticResultReceipt{ID: old.ID, SHA256: old.PayloadHash, ReceivedAt: old.ReceivedAt, Replayed: true}, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return result, err
	}
	var prior diagnosticResult
	err = tx.Where("facility_id=? AND source_domain=? AND source_key=?", facility, in.SourceDomain, in.SourceKey).Order("source_revision DESC").Take(&prior).Error
	if err == nil && (prior.OrderID != in.OrderID || in.SourceRevision <= prior.SourceRevision) {
		return result, emrConflict("Binding hasil harus tetap dan revisi meningkat.")
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return result, err
	}
	var order Order
	if err = tx.Where("facility_id=? AND id=? AND status='submitted' AND kind IN ('lab','radiology')", facility, in.OrderID).Take(&order).Error; err != nil {
		return result, err
	}
	if in.SourceDomain != sourceDomain(order.Kind) {
		return result, emrForbidden("Domain hasil tidak cocok dengan order.")
	}
	if envelope.EncounterID != order.EncounterID || envelope.Kind != order.Kind {
		return result, emrConflict("Konteks publikasi tidak cocok dengan order.")
	}
	var task Task
	if err = tx.Where("facility_id=? AND order_id=? AND status IN ('started','completed') AND source_domain=? AND source_key=?", facility, order.ID, in.SourceDomain, in.SourceKey).Take(&task).Error; err != nil {
		return result, emrConflict("Hasil belum mempunyai pelaksanaan sumber penunjang yang sah.")
	}
	if s.ports.MPIReferences == nil {
		return result, emrInvalid("Binding pasien tidak tersedia.")
	}
	id := emrID()
	if err = s.ports.MPIReferences.RecordReferenceUse(ctx, tx, facility, order.OriginalPatientID, "emr", fmt.Sprintf("diagnostic:%s:%d", id, in.SourceRevision)); err != nil {
		return result, err
	}
	v := diagnosticResult{ID: id, FacilityID: facility, OrderID: order.ID, EncounterID: order.EncounterID, SourceDomain: in.SourceDomain, SourceKey: in.SourceKey, SourceRevision: in.SourceRevision, PayloadHash: hash, Payload: canonical, ActorID: actor, ReceivedAt: s.now()}
	if err = tx.Create(&v).Error; err != nil {
		return result, err
	}
	if err = s.event(ctx, tx, identityapi.Principal{ID: actor, FacilityID: facility}, "emr.diagnostic_result.received", "emr_diagnostic_result", v.ID, request); err != nil {
		return result, err
	}
	if _, err = s.emitEvent(ctx, tx, facility, "emr.diagnostic_result.received.v1", "diagnostic:"+v.ID, map[string]any{"order_id": order.ID, "encounter_id": order.EncounterID, "revision": in.SourceRevision, "sha256": hash}); err != nil {
		return result, err
	}
	return emrapi.DiagnosticResultReceipt{ID: v.ID, SHA256: hash, ReceivedAt: v.ReceivedAt}, nil
}
func (s *Service) AuthorizeDiagnosticViewer(ctx context.Context, tx *gorm.DB, facility, actor, encounter string) error {
	if !emrTx(tx) {
		return emrInvalid("Akses viewer memerlukan transaksi aktif.")
	}
	user, err := identityapi.LookupUser(ctx, tx, facility, actor)
	if err != nil || !user.Active {
		return emrForbidden("Akun viewer tidak aktif.")
	}
	_, err = s.authorize(ctx, tx, identityapi.Principal{ID: actor, FacilityID: facility, Role: user.Role}, encounter, nil, "")
	return err
}
func (s *Service) listDiagnosticResultsHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, err := emrPage(r)
	if err != nil {
		emrFailure(w, err)
		return
	}
	items := []diagnosticResult{}
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if _, err := s.authorize(teamRead(r.Context()), tx, p, r.PathValue("id"), nil, ""); err != nil {
			return err
		}
		if err := tx.Where("facility_id=? AND encounter_id=?", p.FacilityID, r.PathValue("id")).Order("received_at DESC,id").Limit(limit).Offset(offset).Find(&items).Error; err != nil {
			return err
		}
		return s.event(r.Context(), tx, p, "emr.diagnostic_result.read", "encounter", r.PathValue("id"), "")
	})
	if err != nil {
		emrFailure(w, err)
		return
	}
	emrRespond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
