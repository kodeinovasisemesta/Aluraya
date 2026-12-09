package pharmacy

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	pharmacyapi "aluraya/backend/internal/modules/pharmacy/api"
	supplyapi "aluraya/backend/internal/modules/supply/api"
	amount "aluraya/backend/internal/platform/decimal"
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type ReturnInput struct {
	CaseActionInput
	LineID     string    `json:"line_id"`
	Quantity   string    `json:"quantity"`
	ReturnedAt time.Time `json:"returned_at"`
}

func (s *DispensingService) returnStock(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ReturnInput, req string) (any, error) {
	c, _, e := s.authorizeCase(ctx, tx, p, id, &in.RxContext)
	if e != nil {
		return nil, e
	}
	if e = dVersion(c.Version, in.Version); e != nil {
		return nil, e
	}
	if _, e = s.pharmacist(ctx, tx, p, c, in.PharmacistStaffID); e != nil {
		return nil, e
	}
	if e = dEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if !uuid.MatchString(in.LineID) || in.ReturnedAt.IsZero() || in.ReturnedAt.After(s.now()) {
		return nil, dInvalid("Baris dan waktu retur aktual wajib sah.")
	}
	var line RxLine
	if e = tx.Where("facility_id=? AND case_id=? AND id=? AND issue_movement_id IS NOT NULL", p.FacilityID, c.ID, in.LineID).Take(&line).Error; e != nil {
		return nil, e
	}
	prep, e := s.preparation(ctx, tx, p.FacilityID, line.PreparationID)
	if e != nil {
		return nil, e
	}
	if prep.Status != "committed" || prep.HandedAt == nil || in.ReturnedAt.Before(*prep.HandedAt) {
		return nil, dConflict("Retur hanya terhadap penyerahan committed, setelah waktu serah.")
	}
	qty, e := dQuantity(in.Quantity, false)
	if e != nil {
		return nil, e
	}
	var prior amount.Decimal
	if e = tx.Model(&RxReturn{}).Select("COALESCE(sum(quantity),0)::numeric(20,4)").Where("facility_id=? AND line_id=?", p.FacilityID, line.ID).Scan(&prior).Error; e != nil {
		return nil, e
	}
	sum, e := prior.Add(qty)
	if e != nil || sum.Cmp(line.Quantity) > 0 {
		return nil, dConflict("Retur kumulatif melebihi jumlah yang diserahkan.")
	}
	if s.ports.CareUsedQuantity != nil {
		usedText, err := s.ports.CareUsedQuantity(ctx, tx, p.FacilityID, prep.ID)
		if err != nil {
			return nil, err
		}
		used, err := amount.Parse(usedText)
		if err != nil || used.Sign() < 0 {
			return nil, dConflict("Bukti pemberian memerlukan rekonsiliasi.")
		}
		var sourcePlan PrescriptionPlan
		if err = json.Unmarshal(prep.PlanSnapshot, &sourcePlan); err != nil {
			return nil, err
		}
		if len(sourcePlan.Components) > 0 && used.Sign() > 0 {
			return nil, dConflict("Racikan sudah mempunyai pemberian aktual; retur bahan memerlukan rekonsiliasi.")
		}
		if len(sourcePlan.Components) == 0 {
			total, err := sum.Add(used)
			if err != nil || total.Cmp(line.Quantity) > 0 {
				return nil, dConflict("Retur melebihi sisa obat setelah pemberian aktual.")
			}
		}
	}
	base, e := pharmacyBaseQuantity(qty.String(), stringField(line.SourceSnapshot, "conversion_factor"))
	if e != nil {
		return nil, e
	}
	if s.ports.Inventory == nil {
		return nil, dInvalid("Recorder Supply belum tersedia.")
	}
	v := RxReturn{ID: dID(), FacilityID: p.FacilityID, CaseID: c.ID, LineID: line.ID, Quantity: qty, BaseQuantity: base, FinancialStatus: "pending_review", ChargeSnapshot: line.ChargeSnapshot, Reason: in.Reason, EvidenceRef: in.EvidenceRef, ReturnedAt: in.ReturnedAt, CreatedBy: p.ID, CreatedAt: s.now()}
	r, e := s.ports.Inventory.Return(ctx, tx, p.FacilityID, p.ID, supplyapi.Command{SourceDomain: "pharmacy.dispensing", SourceKey: v.ID, SourceRevision: 1, IssueMovementID: *line.IssueMovementID, LocationID: line.LocationID, BatchID: line.BatchID, BaseQuantity: base.String(), Reason: in.Reason, EvidenceRef: in.EvidenceRef}, req)
	if e != nil {
		return nil, e
	}
	v.MovementID = r.MovementID
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	var plan PrescriptionPlan
	_ = json.Unmarshal(prep.PlanSnapshot, &plan)
	if len(plan.Components) == 0 {
		c.ReturnedQuantity, e = c.ReturnedQuantity.Add(qty)
		if e != nil {
			return nil, e
		}
	}
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "return", v.ID, 1); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "return", v.ID, 1, "return_recorded", v, in.Reason, in.EvidenceRef, req)
	return map[string]any{"item": v, "case": c}, e
}
func stringField(raw json.RawMessage, key string) string { v, _ := drugOf(raw)[key].(string); return v }

type MedicationInput struct {
	Code         string `json:"code"`
	Name         string `json:"name"`
	Instructions string `json:"instructions"`
	Action       string `json:"action"`
	SourceRef    string `json:"source_ref"`
}
type ReconciliationInput struct {
	CaseActionInput
	Event       string            `json:"event"`
	Medications []MedicationInput `json:"medications"`
}

func (s *DispensingService) reconcile(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ReconciliationInput, req string) (any, error) {
	c, _, e := s.authorizeCase(ctx, tx, p, id, &in.RxContext)
	if e != nil {
		return nil, e
	}
	if e = dVersion(c.Version, in.Version); e != nil {
		return nil, e
	}
	if _, e = s.pharmacist(ctx, tx, p, c, in.PharmacistStaffID); e != nil {
		return nil, e
	}
	if e = dEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if (in.Event != "admission" && in.Event != "transfer" && in.Event != "discharge") || len(in.Medications) < 1 || len(in.Medications) > 100 {
		return nil, dInvalid("Event dan daftar rekonsiliasi wajib eksplisit.")
	}
	for _, m := range in.Medications {
		if !textOK(m.Name, 2, 200) || !textOK(m.Instructions, 1, 2000) || !textOK(m.SourceRef, 3, 500) || (m.Action != "continue" && m.Action != "hold" && m.Action != "stop" && m.Action != "changed") {
			return nil, dInvalid("Nama, instruksi, sumber dan keputusan rekonsiliasi wajib dicatat.")
		}
		if m.Code != "" {
			if s.ports.ResolveDrug == nil {
				return nil, dInvalid("Owner obat belum tersedia.")
			}
			if _, e = s.ports.ResolveDrug(ctx, tx, p.FacilityID, m.Code, s.now()); e != nil {
				return nil, dInvalid("Kode rekonsiliasi tidak aktif.")
			}
		}
	}
	v := RxReconciliation{ID: dID(), FacilityID: p.FacilityID, CaseID: c.ID, Event: in.Event, Medications: dRaw(in.Medications), Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedBy: p.ID, CreatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "reconciliation", v.ID, 1); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "reconciliation", v.ID, 1, "reconciliation_recorded", v, in.Reason, in.EvidenceRef, req)
	return map[string]any{"item": v}, e
}

type AdverseReactionInput struct {
	CaseActionInput
	Summary     string    `json:"summary"`
	Description string    `json:"description"`
	Severity    string    `json:"severity"`
	OccurredAt  time.Time `json:"occurred_at"`
}

func (s *DispensingService) adverse(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in AdverseReactionInput, req string) (any, error) {
	c, _, e := s.authorizeCase(ctx, tx, p, id, &in.RxContext)
	if e != nil {
		return nil, e
	}
	if e = dVersion(c.Version, in.Version); e != nil {
		return nil, e
	}
	if _, e = s.pharmacist(ctx, tx, p, c, in.PharmacistStaffID); e != nil {
		return nil, e
	}
	if e = dEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if !textOK(in.Summary, 3, 200) || !textOK(in.Description, 10, 4000) || (in.Severity != "low" && in.Severity != "moderate" && in.Severity != "high" && in.Severity != "critical") || in.OccurredAt.IsZero() || in.OccurredAt.After(s.now()) || s.ports.ReportAdverse == nil {
		return nil, dInvalid("Dugaan efek samping memerlukan uraian/sumber/waktu serta recorder Quality.")
	}
	v := RxAdverseReport{ID: dID(), FacilityID: p.FacilityID, CaseID: c.ID, Summary: in.Summary, Description: in.Description, Severity: in.Severity, EvidenceRef: in.EvidenceRef, OccurredAt: in.OccurredAt, CreatedBy: p.ID, CreatedAt: s.now()}
	source, e := s.ports.ReportAdverse(ctx, tx, p.FacilityID, pharmacyapi.AdverseInput{SourceKey: v.ID, PatientID: c.OriginalPatientID, EncounterID: c.EncounterID, Summary: in.Summary, Description: in.Description, Severity: in.Severity, EvidenceRef: in.EvidenceRef, OccurredAt: in.OccurredAt}, p.ID, req)
	if e != nil {
		return nil, e
	}
	v.QualitySnapshot = source
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "adverse", v.ID, 1); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "adverse", v.ID, 1, "adverse_reported", v, in.Reason, in.EvidenceRef, req)
	return map[string]any{"item": v}, e
}

type RecallInput struct {
	IdempotencyKey    string `json:"idempotency_key"`
	PolicyID          string `json:"policy_id"`
	PharmacistStaffID string `json:"pharmacist_staff_id"`
	BatchID           string `json:"batch_id"`
	Version           int64  `json:"version"`
	Reason            string `json:"reason"`
	EvidenceRef       string `json:"evidence_ref"`
}

func (s *DispensingService) recall(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in RecallInput, req string) (any, error) {
	policy, e := s.policy(ctx, tx, p.FacilityID, in.PolicyID, true)
	if e != nil {
		return nil, e
	}
	if _, e = s.pharmacist(ctx, tx, p, RxCase{PolicySnapshot: dRaw(policy)}, in.PharmacistStaffID); e != nil {
		return nil, e
	}
	if e = dEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if !uuid.MatchString(in.BatchID) || in.Version < 1 || s.ports.RecallBatch == nil {
		return nil, dInvalid("Batch, versi dan recorder recall wajib tersedia.")
	}
	source, e := s.ports.RecallBatch(ctx, tx, p.FacilityID, pharmacyapi.BatchActionInput{BatchID: in.BatchID, Version: in.Version, Reason: in.Reason, EvidenceRef: in.EvidenceRef}, p.ID, req)
	if e != nil {
		return nil, e
	}
	v := RxRecall{ID: dID(), FacilityID: p.FacilityID, BatchID: in.BatchID, Reason: in.Reason, EvidenceRef: in.EvidenceRef, SourceSnapshot: source, CreatedBy: p.ID, CreatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, nil, "recall", v.ID, 1, "batch_recalled", v, in.Reason, in.EvidenceRef, req)
	return map[string]any{"item": v}, e
}

type DisposalInput struct {
	RecallInput
	LocationID     string `json:"location_id"`
	BaseQuantity   string `json:"base_quantity"`
	BalanceVersion int64  `json:"balance_version"`
	WitnessRef     string `json:"witness_ref"`
}
type DisposalApprovalInput struct {
	VersionInput
	PharmacistStaffID string `json:"pharmacist_staff_id"`
	Reason            string `json:"reason"`
	EvidenceRef       string `json:"evidence_ref"`
	WitnessRef        string `json:"witness_ref"`
}

func (s *DispensingService) createDisposal(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in DisposalInput, req string) (any, error) {
	policy, e := s.policy(ctx, tx, p.FacilityID, in.PolicyID, true)
	if e != nil {
		return nil, e
	}
	if _, e = s.pharmacist(ctx, tx, p, RxCase{PolicySnapshot: dRaw(policy)}, in.PharmacistStaffID); e != nil {
		return nil, e
	}
	if e = dEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	qty, e := dQuantity(in.BaseQuantity, false)
	if e != nil {
		return nil, e
	}
	if !uuid.MatchString(in.BatchID) || !uuid.MatchString(in.LocationID) || in.BalanceVersion < 1 || !textOK(in.WitnessRef, 3, 500) {
		return nil, dInvalid("Identitas stok, versi saldo dan bukti saksi wajib sah.")
	}
	v := RxDisposal{ID: dID(), FacilityID: p.FacilityID, PolicyID: policy.ID, PolicySnapshot: dRaw(policy), BatchID: in.BatchID, LocationID: in.LocationID, BaseQuantity: qty, BalanceVersion: in.BalanceVersion, Status: "pending", Version: 1, Reason: in.Reason, EvidenceRef: in.EvidenceRef, WitnessRef: in.WitnessRef, SourceSnapshot: dRaw(map[string]any{}), CreatedBy: p.ID, CreatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, nil, "disposal", v.ID, v.Version, "disposal_requested", v, in.Reason, in.EvidenceRef, req)
	return map[string]any{"item": v}, e
}
func (s *DispensingService) approveDisposal(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in DisposalApprovalInput, req string) (any, error) {
	var v RxDisposal
	if !uuid.MatchString(id) {
		return nil, dInvalid("ID pemusnahan tidak sah.")
	}
	if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
		return nil, e
	}
	if e := dVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	if v.CreatedBy == p.ID {
		return nil, dForbidden("Pemusnahan memerlukan reviewer apoteker berbeda.")
	}
	if v.Status != "pending" {
		return nil, dConflict("Pemusnahan sudah diproses.")
	}
	if _, e := s.pharmacist(ctx, tx, p, RxCase{PolicySnapshot: v.PolicySnapshot}, in.PharmacistStaffID); e != nil {
		return nil, e
	}
	if e := dEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if !textOK(in.WitnessRef, 3, 500) || s.ports.DestroyStock == nil {
		return nil, dInvalid("Bukti saksi dan recorder pemusnahan wajib tersedia.")
	}
	source, e := s.ports.DestroyStock(ctx, tx, p.FacilityID, pharmacyapi.DestroyInput{SourceKey: v.ID, BatchID: v.BatchID, LocationID: v.LocationID, BaseQuantity: v.BaseQuantity.String(), ExpectedVersion: v.BalanceVersion, Reason: in.Reason, EvidenceRef: in.EvidenceRef}, p.ID, req)
	if e != nil {
		return nil, e
	}
	now := s.now()
	v.SourceSnapshot = source
	v.Status = "approved"
	v.Version++
	v.ApprovedBy = &p.ID
	v.ApprovedAt = &now
	if e = tx.Save(&v).Error; e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, nil, "disposal", v.ID, v.Version, "disposal_approved", map[string]any{"disposal": v, "approval_reason": in.Reason, "approval_evidence": in.EvidenceRef, "approval_witness": in.WitnessRef}, in.Reason, in.EvidenceRef, req)
	return map[string]any{"item": v}, e
}
