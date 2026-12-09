package pharmacy

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	amount "aluraya/backend/internal/platform/decimal"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
)

type PolicyInput struct {
	IdempotencyKey   string `json:"idempotency_key"`
	Code             string `json:"code"`
	Name             string `json:"name"`
	UnitID           string `json:"unit_id"`
	ActionCode       string `json:"action_code"`
	SafetyTemplateID string `json:"safety_template_id"`
}
type VersionInput struct {
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
}

func (s *DispensingService) createPolicy(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in PolicyInput, req string) (any, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	if !code.MatchString(in.Code) || !textOK(in.Name, 2, 200) || !uuid.MatchString(in.UnitID) || !code.MatchString(in.ActionCode) || !uuid.MatchString(in.SafetyTemplateID) || s.ports.ResolveCatalog == nil || s.ports.ResolveTemplate == nil {
		return nil, dInvalid("Kode/nama/unit/action/template kebijakan wajib sah.")
	}
	unit, e := s.ports.ResolveCatalog(ctx, tx, p.FacilityID, "unit", in.UnitID, s.now())
	if e != nil {
		return nil, dInvalid("Unit aktif wajib dipilih.")
	}
	action, e := s.ports.ResolveCatalog(ctx, tx, p.FacilityID, "procedure", in.ActionCode, s.now())
	if e != nil {
		return nil, dInvalid("Tindakan privilege aktif wajib dipilih.")
	}
	tmpl, e := s.ports.ResolveTemplate(ctx, tx, p.FacilityID, in.SafetyTemplateID)
	if e != nil {
		return nil, dInvalid("Template review published wajib dipilih.")
	}
	now := s.now()
	v := DispensingPolicy{ID: dID(), FacilityID: p.FacilityID, Code: in.Code, Name: in.Name, UnitID: in.UnitID, ActionCode: in.ActionCode, SafetyTemplateID: in.SafetyTemplateID, UnitSnapshot: unit, ActionSnapshot: action, TemplateSnapshot: tmpl, Status: "draft", Version: 1, CreatedBy: p.ID, CreatedAt: now, UpdatedAt: now}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, nil, "policy", v.ID, v.Version, "policy_created", v, "", "", req)
	return map[string]any{"item": v}, e
}
func (s *DispensingService) policy(ctx context.Context, tx *gorm.DB, fac, id string, active bool) (DispensingPolicy, error) {
	var v DispensingPolicy
	if !uuid.MatchString(id) {
		return v, dInvalid("ID kebijakan tidak sah.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=?", fac, id).Take(&v).Error
	if e != nil {
		return v, e
	}
	if active && v.Status != "active" {
		return v, dConflict("Kebijakan belum disetujui.")
	}
	return v, nil
}
func (s *DispensingService) transitionPolicy(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id, action string, in VersionInput, req string) (any, error) {
	v, e := s.policy(ctx, tx, p.FacilityID, id, false)
	if e != nil {
		return nil, e
	}
	if e = dVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	switch action {
	case "submit":
		if v.Status != "draft" {
			return nil, dConflict("Kebijakan bukan draft.")
		}
		v.Status = "submitted"
	case "approve":
		if v.Status != "submitted" {
			return nil, dConflict("Kebijakan belum diajukan.")
		}
		if v.CreatedBy == p.ID {
			return nil, dForbidden("Reviewer kebijakan harus berbeda.")
		}
		if _, e = s.ports.ResolveCatalog(ctx, tx, p.FacilityID, "unit", v.UnitID, s.now()); e != nil {
			return nil, e
		}
		if _, e = s.ports.ResolveCatalog(ctx, tx, p.FacilityID, "procedure", v.ActionCode, s.now()); e != nil {
			return nil, e
		}
		if _, e = s.ports.ResolveTemplate(ctx, tx, p.FacilityID, v.SafetyTemplateID); e != nil {
			return nil, e
		}
		v.Status = "active"
		v.ReviewedBy = &p.ID
	default:
		return nil, dInvalid("Transisi tidak sah.")
	}
	v.Version++
	v.UpdatedAt = s.now()
	if e = tx.Save(&v).Error; e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, nil, "policy", v.ID, v.Version, "policy_"+action, v, "", "", req)
	return map[string]any{"item": v}, e
}

type CaseInput struct {
	RxContext
	IdempotencyKey string `json:"idempotency_key"`
	OrderID        string `json:"order_id"`
	PolicyID       string `json:"policy_id"`
}
type CaseActionInput struct {
	RxContext
	IdempotencyKey    string `json:"idempotency_key"`
	Version           int64  `json:"version"`
	PharmacistStaffID string `json:"pharmacist_staff_id"`
	Reason            string `json:"reason"`
	EvidenceRef       string `json:"evidence_ref"`
}

func (s *DispensingService) createCase(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in CaseInput, req string) (any, error) {
	o, raw, e := s.order(ctx, tx, p.FacilityID, in.OrderID)
	if e != nil {
		return nil, e
	}
	if e = activeCareInstruction(o); e != nil {
		return nil, e
	}
	snap, e := s.context(ctx, tx, p.FacilityID, o, &in.RxContext)
	if e != nil {
		return nil, e
	}
	if o.Task.Status != "pending" {
		return nil, dConflict("Task resep telah diterima atau terminal.")
	}
	policy, e := s.policy(ctx, tx, p.FacilityID, in.PolicyID, true)
	if e != nil {
		return nil, e
	}
	var n int64
	if e = tx.Model(&RxCase{}).Where("facility_id=? AND order_id=?", p.FacilityID, o.ID).Count(&n).Error; e != nil {
		return nil, e
	}
	if n > 0 {
		return nil, dConflict("Resep sudah memiliki kasus farmasi.")
	}
	plan := o.Prescription
	plan.Code = o.Code
	plan.Quantity = o.Quantity
	plan.SourceSnapshot = o.SourceSnapshot
	if _, e := dQuantity(plan.Quantity, false); e != nil {
		return nil, e
	}
	now := s.now()
	c := RxCase{ID: dID(), FacilityID: p.FacilityID, OrderID: o.ID, EncounterID: o.EncounterID, TaskID: o.Task.ID, TaskVersion: o.Task.Version, TaskSourceRevision: 1, OriginalPatientID: o.OriginalPatientID, CanonicalPatientID: snap.Canonical.ID, PatientSnapshot: dRaw(snap), OrderSnapshot: raw, PolicySnapshot: dRaw(policy), EffectivePlan: dRaw(plan), OrderedQuantity: amount.MustParse(plan.Quantity), CommittedQuantity: amount.MustParse("0"), ReturnedQuantity: amount.MustParse("0"), Status: "accepted", Version: 1, CreatedBy: p.ID, CreatedAt: now, UpdatedAt: now}
	c.TaskSourceRevision = 0
	if e = s.task(ctx, tx, p, &c, "accepted", req); e != nil {
		return nil, e
	}
	if e = tx.Create(&c).Error; e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "case", c.ID, c.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "case", c.ID, c.Version, "case_accepted", c, "", "", req)
	return map[string]any{"item": c}, e
}
func (s *DispensingService) cancelCase(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in CaseActionInput, req string) (any, error) {
	c, o, e := s.authorizeCase(ctx, tx, p, id, &in.RxContext)
	if e != nil {
		return nil, e
	}
	if e = dVersion(c.Version, in.Version); e != nil {
		return nil, e
	}
	if o.Task.Status != "accepted" || !c.CommittedQuantity.IsZero() {
		return nil, dConflict("Pembatalan hanya sebelum persiapan dimulai.")
	}
	if e = dEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if e = s.task(ctx, tx, p, &c, "cancelled", req); e != nil {
		return nil, e
	}
	c.Status = "cancelled"
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "case", c.ID, c.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "case", c.ID, c.Version, "case_cancelled", c, in.Reason, in.EvidenceRef, req)
	return map[string]any{"item": c}, e
}

type ReviewInput struct {
	CaseActionInput
	AllergyStatus     string `json:"allergy_status"`
	InteractionStatus string `json:"interaction_status"`
	Findings          string `json:"findings"`
	SourceRef         string `json:"source_ref"`
	Decision          string `json:"decision"`
}

func reviewStatus(v string) bool { return v == "unknown" || v == "reviewed_none" || v == "risk" }
func (s *DispensingService) review(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ReviewInput, req string) (any, error) {
	c, o, e := s.authorizeCase(ctx, tx, p, id, &in.RxContext)
	if e != nil {
		return nil, e
	}
	if e = activeCareInstruction(o); e != nil {
		return nil, e
	}
	if e = dVersion(c.Version, in.Version); e != nil {
		return nil, e
	}
	if c.Status == "completed" || c.Status == "cancelled" {
		return nil, dConflict("Resep terminal tidak ditelaah untuk dispensing baru.")
	}
	pharm, e := s.pharmacist(ctx, tx, p, c, in.PharmacistStaffID)
	if e != nil {
		return nil, e
	}
	if e = dEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if !reviewStatus(in.AllergyStatus) || !reviewStatus(in.InteractionStatus) || !textOK(in.Findings, 3, 4000) || !textOK(in.SourceRef, 3, 500) || (in.Decision != "approved" && in.Decision != "clarification_required") {
		return nil, dInvalid("Telaah alergi/interaksi, temuan, sumber dan keputusan wajib eksplisit.")
	}
	plan, e := s.currentPlan(ctx, tx, p.FacilityID, c)
	if e != nil {
		return nil, e
	}
	var policy DispensingPolicy
	_ = json.Unmarshal(c.PolicySnapshot, &policy)
	if s.ports.ResolveTemplate == nil {
		return nil, dInvalid("Sumber kebijakan review belum tersedia.")
	}
	if _, e = s.ports.ResolveTemplate(ctx, tx, p.FacilityID, policy.SafetyTemplateID); e != nil {
		return nil, dConflict("Template keselamatan tidak lagi published.")
	}
	safetyVersion, safetyHash, ownerRisk, e := s.safety(ctx, tx, p.FacilityID, o.ID)
	if e != nil {
		return nil, e
	}
	requires := in.AllergyStatus != "reviewed_none" || in.InteractionStatus != "reviewed_none" || ownerRisk
	if in.Decision == "approved" && requires {
		approved, e := s.approvedClarification(tx, p.FacilityID, c.ID, plan, safetyVersion, safetyHash)
		if e != nil {
			return nil, e
		}
		if !approved {
			return nil, dConflict("Temuan/belum diketahui memerlukan klarifikasi dokter yang disetujui dan telaah eksplisit.")
		}
	}
	v := RxReview{ID: dID(), FacilityID: p.FacilityID, CaseID: c.ID, PlanHash: dHash(plan), SafetyVersion: safetyVersion, SafetyHash: safetyHash, PharmacistStaffID: in.PharmacistStaffID, PharmacistSnapshot: pharm, AllergyStatus: in.AllergyStatus, InteractionStatus: in.InteractionStatus, Findings: in.Findings, SourceRef: in.SourceRef, Decision: in.Decision, Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedBy: p.ID, CreatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	if in.Decision == "approved" {
		if c.CommittedQuantity.IsZero() {
			c.Status = "reviewed"
		} else {
			c.Status = "partial"
		}
	} else if c.CommittedQuantity.IsZero() {
		c.Status = "accepted"
	}
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "review", v.ID, 1); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "review", v.ID, 1, "review_recorded", v, in.Reason, in.EvidenceRef, req)
	return map[string]any{"item": v, "case": c}, e
}

type ClarificationInput struct {
	CaseActionInput
	ProposedPlan PrescriptionPlan `json:"proposed_plan"`
}

func (s *DispensingService) clarification(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ClarificationInput, req string) (any, error) {
	c, _, e := s.authorizeCase(ctx, tx, p, id, &in.RxContext)
	if e != nil {
		return nil, e
	}
	if e = dVersion(c.Version, in.Version); e != nil {
		return nil, e
	}
	if e = dEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if !c.CommittedQuantity.IsZero() || c.Status == "cancelled" {
		return nil, dConflict("Perubahan setelah penyerahan memerlukan resep baru, bukan mengganti otorisasi lama.")
	}
	var n int64
	if e = tx.Model(&RxPreparation{}).Where("facility_id=? AND case_id=? AND status IN ('prepared','verified')", p.FacilityID, c.ID).Count(&n).Error; e != nil {
		return nil, e
	}
	if n > 0 {
		return nil, dConflict("Batalkan persiapan/reservasi sebelum perubahan rencana.")
	}
	if e = tx.Model(&RxClarification{}).Where("facility_id=? AND case_id=? AND status='pending'", p.FacilityID, c.ID).Count(&n).Error; e != nil {
		return nil, e
	}
	if n > 0 {
		return nil, dConflict("Masih ada klarifikasi menunggu keputusan.")
	}
	plan, e := s.plan(ctx, tx, p.FacilityID, in.ProposedPlan)
	if e != nil {
		return nil, e
	}
	safetyVersion, safetyHash, _, e := s.safety(ctx, tx, p.FacilityID, c.OrderID)
	if e != nil {
		return nil, e
	}
	v := RxClarification{ID: dID(), FacilityID: p.FacilityID, CaseID: c.ID, ProposedPlan: dRaw(plan), SafetyVersion: safetyVersion, SafetyHash: safetyHash, Status: "pending", Version: 1, Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedBy: p.ID, CreatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	c.Status = "accepted"
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "clarification", v.ID, v.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "clarification", v.ID, v.Version, "clarification_created", v, in.Reason, in.EvidenceRef, req)
	return map[string]any{"item": v, "case": c}, e
}
func (s *DispensingService) decideClarification(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id, action string, in CaseActionInput, req string) (any, error) {
	var v RxClarification
	if !uuid.MatchString(id) {
		return nil, dInvalid("ID klarifikasi tidak sah.")
	}
	if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
		return nil, e
	}
	c, _, e := s.authorizeCase(ctx, tx, p, v.CaseID, &in.RxContext)
	if e != nil {
		return nil, e
	}
	if s.ports.AuthorizePrescriber == nil || s.ports.AuthorizePrescriber(ctx, tx, p.FacilityID, p.ID, c.EncounterID) != nil {
		return nil, dForbidden("Keputusan hanya oleh dokter penanggung jawab yang masih berwenang.")
	}
	if v.CreatedBy == p.ID {
		return nil, dForbidden("Pengusul tidak dapat menyetujui perubahan sendiri.")
	}
	if e = dVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	if v.Status != "pending" {
		return nil, dConflict("Klarifikasi sudah diputuskan.")
	}
	if e = dEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if !c.CommittedQuantity.IsZero() {
		return nil, dConflict("Resep telah diserahkan; perubahan memerlukan resep baru.")
	}
	if action == "approve" {
		safetyVersion, safetyHash, _, e := s.safety(ctx, tx, p.FacilityID, c.OrderID)
		if e != nil {
			return nil, e
		}
		if safetyVersion != v.SafetyVersion || safetyHash != v.SafetyHash {
			return nil, dConflict("Bukti keselamatan berubah sejak usulan; tolak dan ajukan klarifikasi baru.")
		}
		var plan PrescriptionPlan
		if e = json.Unmarshal(v.ProposedPlan, &plan); e != nil {
			return nil, e
		}
		validated, e := s.plan(ctx, tx, p.FacilityID, plan)
		if e != nil {
			return nil, e
		}
		if dHash(plan) != dHash(validated) {
			return nil, dConflict("Sumber rencana berubah; buat klarifikasi baru.")
		}
		c.EffectivePlan = v.ProposedPlan
		c.OrderedQuantity = amount.MustParse(plan.Quantity)
		v.Status = "approved"
	} else {
		v.Status = "rejected"
	}
	now := s.now()
	v.Version++
	v.DecidedBy = &p.ID
	v.DecidedAt = &now
	v.DecisionReason = in.Reason
	v.DecisionEvidence = in.EvidenceRef
	if e = tx.Save(&v).Error; e != nil {
		return nil, e
	}
	c.Status = "accepted"
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "clarification", v.ID, v.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "clarification", v.ID, v.Version, "clarification_"+action, v, in.Reason, in.EvidenceRef, req)
	return map[string]any{"item": v, "case": c}, e
}
func (s *DispensingService) approvedReview(ctx context.Context, tx *gorm.DB, p identityapi.Principal, c RxCase, plan PrescriptionPlan) (RxReview, error) {
	var r RxReview
	var policy DispensingPolicy
	if json.Unmarshal(c.PolicySnapshot, &policy) != nil || s.ports.ResolveTemplate == nil {
		return r, dInvalid("Sumber kebijakan keselamatan tidak terbaca.")
	}
	currentTemplate, e := s.ports.ResolveTemplate(ctx, tx, p.FacilityID, policy.SafetyTemplateID)
	if e != nil || dHash(currentTemplate) != dHash(policy.TemplateSnapshot) {
		return r, dConflict("Template keselamatan berubah atau tidak lagi published; kebijakan/telaah baru diperlukan.")
	}
	e = tx.Where("facility_id=? AND case_id=?", p.FacilityID, c.ID).Order("created_at DESC,id DESC").Take(&r).Error
	if e != nil {
		return r, dConflict("Telaah apoteker yang disetujui wajib tersedia.")
	}
	if r.Decision != "approved" || r.PlanHash != dHash(plan) {
		return r, dConflict("Rencana berubah atau telaah memerlukan klarifikasi.")
	}
	safetyVersion, safetyHash, ownerRisk, e := s.safety(ctx, tx, p.FacilityID, c.OrderID)
	if e != nil {
		return r, e
	}
	if safetyVersion != r.SafetyVersion || safetyHash != r.SafetyHash {
		return r, dConflict("Review keselamatan RME berubah; telaah farmasi ulang diperlukan.")
	}
	var pending int64
	if e = tx.Model(&RxClarification{}).Where("facility_id=? AND case_id=? AND (status='pending' OR created_at>? OR decided_at>?)", p.FacilityID, c.ID, r.CreatedAt, r.CreatedAt).Count(&pending).Error; e != nil {
		return r, e
	}
	if pending > 0 {
		return r, dConflict("Klarifikasi memerlukan keputusan dan telaah farmasi baru.")
	}
	if ownerRisk || r.AllergyStatus != "reviewed_none" || r.InteractionStatus != "reviewed_none" {
		ok, e := s.approvedClarification(tx, p.FacilityID, c.ID, plan, safetyVersion, safetyHash)
		if e != nil {
			return r, e
		}
		if !ok {
			return r, dConflict("Klarifikasi dokter saat ini belum disetujui.")
		}
	}
	return r, nil
}

// Safety is always read from the EMR owner, including historical positive
// evidence. Client flags cannot erase the owner's unknown or positive history.
func (s *DispensingService) safety(ctx context.Context, tx *gorm.DB, fac, orderID string) (int64, string, bool, error) {
	_, raw, e := s.order(ctx, tx, fac, orderID)
	if e != nil {
		return 0, "", true, e
	}
	var source struct {
		Current struct {
			Version       int64  `json:"version"`
			AllergyStatus string `json:"allergy_status"`
		} `json:"current_safety"`
		Previous []struct {
			AllergyStatus string `json:"allergy_status"`
		} `json:"previous_safety"`
		Retained *struct {
			PositiveHistory *bool  `json:"positive_history"`
			HistoryCount    *int64 `json:"history_count"`
			EvidenceHash    string `json:"evidence_hash"`
		} `json:"retained_safety"`
	}
	if json.Unmarshal(raw, &source) != nil {
		return 0, "", true, dInvalid("Bukti keselamatan RME tidak terbaca.")
	}
	if source.Retained == nil || source.Retained.PositiveHistory == nil || source.Retained.HistoryCount == nil || *source.Retained.HistoryCount < 0 || len(source.Retained.EvidenceHash) != 64 {
		return 0, "", true, dConflict("Bukti lengkap riwayat keselamatan dari owner RME belum tersedia.")
	}
	if _, e = hex.DecodeString(source.Retained.EvidenceHash); e != nil {
		return 0, "", true, dConflict("Sidik bukti riwayat keselamatan owner RME tidak sah.")
	}
	risk := source.Current.Version < 1 || source.Current.AllergyStatus != "reviewed_none" || *source.Retained.PositiveHistory
	for _, v := range source.Previous {
		if v.AllergyStatus == "present" {
			risk = true
		}
	}
	var owner map[string]json.RawMessage
	if json.Unmarshal(raw, &owner) != nil {
		return 0, "", true, dInvalid("Bukti keselamatan RME tidak terbaca.")
	}
	return source.Current.Version, dHash(map[string]json.RawMessage{"current_safety": owner["current_safety"], "previous_safety": owner["previous_safety"], "retained_safety": owner["retained_safety"]}), risk, nil
}
func (s *DispensingService) approvedClarification(tx *gorm.DB, fac, caseID string, plan PrescriptionPlan, safetyVersion int64, safetyHash string) (bool, error) {
	items := []RxClarification{}
	if e := tx.Where("facility_id=? AND case_id=? AND status='approved' AND safety_version=? AND safety_hash=?", fac, caseID, safetyVersion, safetyHash).Order("decided_at DESC,id DESC").Find(&items).Error; e != nil {
		return false, e
	}
	for _, item := range items {
		var approved PrescriptionPlan
		if json.Unmarshal(item.ProposedPlan, &approved) == nil && dHash(approved) == dHash(plan) {
			return true, nil
		}
	}
	return false, nil
}
func (s *DispensingService) stock(ctx context.Context, tx *gorm.DB, fac string, plan PrescriptionPlan) ([]json.RawMessage, error) {
	items := []json.RawMessage{}
	codes := []string{plan.Code}
	if len(plan.Components) > 0 {
		codes = []string{}
		for _, r := range plan.Components {
			codes = append(codes, r.Code)
		}
	}
	if s.ports.ListStock == nil {
		return nil, dInvalid("Reader stok Supply belum tersedia.")
	}
	for _, code := range codes {
		// Selection, FEFO and prepared-batch revalidation must see the entire
		// owner collection. A display page may contain only blocked old lots.
		for offset := 0; ; offset += 100 {
			rows, e := s.ports.ListStock(ctx, tx, fac, code, 100, offset)
			if e != nil {
				return nil, e
			}
			if len(rows) > 100 {
				return nil, dInvalid("Owner stok mengembalikan halaman melampaui batas kontrak.")
			}
			for _, row := range rows {
				if len(items) >= 10000 {
					return nil, &dispensingProblem{503, "DISPENSING_STOCK_LIMIT", "Koleksi batch melebihi batas pemeriksaan 10000 kandidat; transaksi dihentikan tanpa pemotongan diam-diam."}
				}
				var data map[string]any
				if e = json.Unmarshal(row, &data); e != nil || data == nil {
					return nil, dInvalid("Kandidat stok owner tidak terbaca.")
				}
				data["component_code"] = code
				items = append(items, dRaw(data))
			}
			if len(rows) < 100 {
				break
			}
		}
	}
	return items, nil
}

var _ = fmt.Sprint
