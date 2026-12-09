package pharmacy

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	pharmacyapi "aluraya/backend/internal/modules/pharmacy/api"
	supplyapi "aluraya/backend/internal/modules/supply/api"
	amount "aluraya/backend/internal/platform/decimal"
	"context"
	"encoding/json"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

type AllocationInput struct {
	ComponentCode      string `json:"component_code"`
	BatchID            string `json:"batch_id"`
	LocationID         string `json:"location_id"`
	Quantity           string `json:"quantity"`
	FEFOOverrideReason string `json:"fefo_override_reason"`
}
type PreparationInput struct {
	CaseActionInput
	Kind         string            `json:"kind"`
	Quantity     string            `json:"quantity"`
	Allocations  []AllocationInput `json:"allocations"`
	Components   []RecipeComponent `json:"components"`
	Yield        string            `json:"yield"`
	BeyondUseAt  *time.Time        `json:"beyond_use_at"`
	Instructions string            `json:"instructions"`
}
type PreparationActionInput struct {
	CaseActionInput
	WitnessRef     string       `json:"witness_ref"`
	RecipientName  string       `json:"recipient_name"`
	RecipientRole  string       `json:"recipient_role"`
	HandedAt       *time.Time   `json:"handed_at"`
	Tariffs        []LineTariff `json:"tariffs"`
	ContractID     *string      `json:"contract_id"`
	GuarantorID    *string      `json:"guarantor_id"`
	ServiceClassID *string      `json:"service_class_id"`
}
type LineTariff struct {
	LineID   string `json:"line_id"`
	TariffID string `json:"tariff_id"`
}
type stockCandidate struct {
	ItemID           string          `json:"item_id"`
	BatchID          string          `json:"batch_id"`
	LocationID       string          `json:"location_id"`
	ItemCode         string          `json:"item_code"`
	BatchCode        string          `json:"batch_code"`
	LocationCode     string          `json:"location_code"`
	BaseUnit         string          `json:"base_unit"`
	DispenseUnit     string          `json:"dispense_unit"`
	ConversionFactor string          `json:"conversion_factor"`
	SourceSnapshot   json.RawMessage `json:"source_snapshot"`
	Available        amount.Decimal  `json:"available"`
	OnHand           amount.Decimal  `json:"on_hand"`
	Reserved         amount.Decimal  `json:"reserved"`
	ExpiresOn        *string         `json:"expires_on"`
	Status           string          `json:"status"`
	BatchStatus      string          `json:"batch_status"`
	Blocked          bool            `json:"blocked"`
	BalanceVersion   int64           `json:"balance_version"`
	BatchVersion     int64           `json:"batch_version"`
	ComponentCode    string          `json:"component_code"`
}

func ingredientPlans(plan PrescriptionPlan, output amount.Decimal) ([]RecipeComponent, error) {
	if len(plan.Components) == 0 {
		return []RecipeComponent{{Code: plan.Code, Quantity: output.String(), Unit: plan.QuantityUnit, Instructions: "Prescribed regimen", SourceSnapshot: plan.SourceSnapshot}}, nil
	}
	items := []RecipeComponent{}
	for _, component := range plan.Components {
		qty, e := pharmacyRecipeQuantity(component.Quantity, output.String(), plan.Quantity)
		if e != nil {
			return nil, e
		}
		r := component
		r.Quantity = qty.String()
		items = append(items, r)
	}
	return items, nil
}
func controlledPlan(p PrescriptionPlan) bool {
	if v := fmt.Sprint(drugOf(p.SourceSnapshot)["control_class"]); v != "<nil>" && v != "regular" {
		return true
	}
	for _, r := range p.Components {
		if v := fmt.Sprint(drugOf(r.SourceSnapshot)["control_class"]); v != "<nil>" && v != "regular" {
			return true
		}
	}
	return false
}
func (s *DispensingService) prepare(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in PreparationInput, req string) (any, error) {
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
	if c.Status == "completed" || c.Status == "cancelled" || o.Task.Status != "accepted" && o.Task.Status != "started" {
		return nil, dConflict("Task tidak lagi dapat dipersiapkan.")
	}
	if _, e = s.pharmacist(ctx, tx, p, c, in.PharmacistStaffID); e != nil {
		return nil, e
	}
	if e = dEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	plan, e := s.currentPlan(ctx, tx, p.FacilityID, c)
	if e != nil {
		return nil, e
	}
	review, e := s.approvedReview(ctx, tx, p, c, plan)
	if e != nil {
		return nil, e
	}
	qty, e := dQuantity(in.Quantity, false)
	if e != nil {
		return nil, e
	}
	if len(in.Allocations) < 1 || len(in.Allocations) > 30 || !textOK(in.Instructions, 1, 4000) || (in.Kind != "normal" && in.Kind != "compound" && in.Kind != "unit_dose") {
		return nil, dInvalid("Jenis, alokasi batch dan instruksi persiapan wajib sah.")
	}
	if in.Kind == "normal" && (len(in.Components) > 0 || len(plan.Components) > 0) {
		return nil, dConflict("Rencana berkomponen harus memakai persiapan racikan/unit dose yang disetujui.")
	}
	if in.Kind == "compound" && len(plan.Components) == 0 {
		return nil, dConflict("Racikan memerlukan komponen dan yield yang disetujui dokter melalui klarifikasi.")
	}
	var pending amount.Decimal
	if e = tx.Model(&RxPreparation{}).Select("COALESCE(sum(quantity),0)::numeric(20,4)").Where("facility_id=? AND case_id=? AND status IN ('prepared','verified')", p.FacilityID, c.ID).Scan(&pending).Error; e != nil {
		return nil, e
	}
	used, e := c.CommittedQuantity.Add(pending)
	if e != nil {
		return nil, e
	}
	used, e = used.Add(qty)
	if e != nil || used.Cmp(c.OrderedQuantity) > 0 {
		return nil, dConflict("Jumlah persiapan melebihi sisa otorisasi resep.")
	}
	ingredients, e := ingredientPlans(plan, qty)
	if e != nil {
		return nil, e
	}
	if in.Kind != "normal" {
		if !textOK(in.Yield, 1, 80) || in.BeyondUseAt == nil || !in.BeyondUseAt.After(s.now()) {
			return nil, dInvalid("Yield dan batas penggunaan bersumber eksplisit wajib untuk racikan/unit dose.")
		}
		y, e := dQuantity(in.Yield, false)
		if e != nil || y.Cmp(qty) != 0 {
			return nil, dInvalid("Yield harus sama dengan jumlah output persiapan.")
		}
		if len(in.Components) != len(ingredients) {
			return nil, dConflict("Daftar komponen harus sesuai resep yang disetujui.")
		}
		for i, r := range ingredients {
			v := in.Components[i]
			q, e := dQuantity(v.Quantity, false)
			if e != nil || !strings.EqualFold(v.Code, r.Code) || q.String() != r.Quantity || v.Unit != r.Unit {
				return nil, dConflict("Kuantitas/satuan komponen tidak cocok dengan proporsi resep yang disetujui.")
			}
			if len(plan.Components) > 0 && v.Instructions != r.Instructions {
				return nil, dConflict("Instruksi komponen tidak boleh diganti dari rencana dokter.")
			}
		}
	}
	rows, e := s.stock(ctx, tx, p.FacilityID, plan)
	if e != nil {
		return nil, e
	}
	candidates := []stockCandidate{}
	for _, r := range rows {
		var v stockCandidate
		if e = json.Unmarshal(r, &v); e != nil {
			return nil, e
		}
		candidates = append(candidates, v)
	}
	required := map[string]RecipeComponent{}
	totals := map[string]amount.Decimal{}
	for _, r := range ingredients {
		required[strings.ToUpper(r.Code)] = r
	}
	seen := map[string]bool{}
	now := s.now()
	v := RxPreparation{ID: dID(), FacilityID: p.FacilityID, CaseID: c.ID, ReviewID: review.ID, PlanHash: dHash(plan), PlanSnapshot: c.EffectivePlan, Kind: in.Kind, Quantity: qty, Components: dRaw(ingredients), Yield: in.Yield, BeyondUseAt: in.BeyondUseAt, Instructions: in.Instructions, Status: "prepared", Version: 1, LabelToken: "P" + strings.ToUpper(strings.ReplaceAll(dID(), "-", "")), PreparedBy: p.ID, PreparedStaffID: in.PharmacistStaffID, Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedAt: now, UpdatedAt: now}
	lines := []RxLine{}
	if s.ports.Inventory == nil {
		return nil, dInvalid("Recorder inventory wajib tersedia.")
	}
	for _, a := range in.Allocations {
		code := strings.ToUpper(a.ComponentCode)
		if code == "" && len(ingredients) == 1 {
			code = strings.ToUpper(ingredients[0].Code)
		}
		ingredient, ok := required[code]
		if !ok {
			return nil, dConflict("Alokasi obat tidak ada dalam komponen resep yang disetujui.")
		}
		key := strings.ToLower(a.BatchID + ":" + a.LocationID)
		if seen[key] {
			return nil, dInvalid("Batch/lokasi alokasi tidak boleh duplikat.")
		}
		seen[key] = true
		var stock *stockCandidate
		earliest := ""
		for i := range candidates {
			r := &candidates[i]
			if strings.EqualFold(r.ComponentCode, code) && !r.Blocked && r.Available.Sign() > 0 {
				if earliest == "" {
					earliest = r.BatchID
				}
				if strings.EqualFold(r.BatchID, a.BatchID) && strings.EqualFold(r.LocationID, a.LocationID) {
					stock = r
				}
			}
		}
		if stock == nil {
			return nil, dConflict("Batch/lokasi tidak layak atau tidak mempunyai stok tersedia.")
		}
		if earliest != stock.BatchID && !textOK(a.FEFOOverrideReason, 10, 1000) {
			return nil, dConflict("Pilihan di luar batch FEFO memerlukan alasan override eksplisit.")
		}
		if !sameDrugSource(stock.SourceSnapshot, ingredient.SourceSnapshot) || stock.BaseUnit != fmt.Sprint(drugOf(ingredient.SourceSnapshot)["base_unit"]) || stock.DispenseUnit != ingredient.Unit || stock.ConversionFactor != fmt.Sprint(drugOf(ingredient.SourceSnapshot)["conversion_factor"]) {
			return nil, dConflict("Identitas/sediaan/kekuatan/satuan/faktor stok tidak cocok dengan resep.")
		}
		q, e := dQuantity(a.Quantity, false)
		if e != nil {
			return nil, e
		}
		base, e := pharmacyBaseQuantity(q.String(), stock.ConversionFactor)
		if e != nil {
			return nil, e
		}
		if base.Cmp(stock.Available) > 0 {
			return nil, dConflict("Stok dasar tidak cukup.")
		}
		if in.BeyondUseAt != nil && stock.ExpiresOn != nil && in.BeyondUseAt.In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02") > *stock.ExpiresOn {
			return nil, dConflict("Batas penggunaan persiapan melampaui expiry batch.")
		}
		sum, e := totals[code].Add(q)
		if e != nil {
			return nil, e
		}
		totals[code] = sum
		line := RxLine{ID: dID(), FacilityID: p.FacilityID, CaseID: c.ID, PreparationID: v.ID, Code: ingredient.Code, BatchID: stock.BatchID, LocationID: stock.LocationID, Quantity: q, BaseQuantity: base, SourceSnapshot: ingredient.SourceSnapshot, StockSnapshot: dRaw(stock), ChargeSnapshot: dRaw(map[string]any{}), FEFOOverrideReason: a.FEFOOverrideReason, CreatedAt: now}
		reserved, e := s.ports.Inventory.Reserve(ctx, tx, p.FacilityID, p.ID, supplyapi.Command{SourceDomain: "pharmacy.dispensing", SourceKey: line.ID, SourceRevision: 1, BatchID: line.BatchID, LocationID: line.LocationID, BaseQuantity: line.BaseQuantity.String(), Reason: in.Reason, EvidenceRef: in.EvidenceRef}, req)
		if e != nil {
			return nil, e
		}
		line.ReservationID = reserved.ReservationID
		line.ReservationVersion = reserved.Version
		stock.Available, e = stock.Available.Sub(base)
		if e != nil {
			return nil, e
		}
		lines = append(lines, line)
	}
	for code, r := range required {
		if totals[code].String() != r.Quantity {
			return nil, dConflict("Jumlah alokasi per komponen tidak sama dengan jumlah resep proporsional.")
		}
	}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	for i := range lines {
		if e = tx.Create(&lines[i]).Error; e != nil {
			return nil, e
		}
	}
	if o.Task.Status == "accepted" {
		if e = s.task(ctx, tx, p, &c, "started", req); e != nil {
			return nil, e
		}
	}
	c.Status = "preparing"
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "preparation", v.ID, v.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "preparation", v.ID, v.Version, "preparation_created", map[string]any{"preparation": v, "lines": lines}, in.Reason, in.EvidenceRef, req)
	return map[string]any{"item": v, "lines": lines, "case": c}, e
}
func (s *DispensingService) preparation(ctx context.Context, tx *gorm.DB, fac, id string) (RxPreparation, error) {
	var v RxPreparation
	if !uuid.MatchString(id) {
		return v, dInvalid("ID persiapan tidak sah.")
	}
	e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", fac, id).Take(&v).Error
	return v, e
}
func (s *DispensingService) preparationAction(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id, action string, in PreparationActionInput, req string) (any, error) {
	v, e := s.preparation(ctx, tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	c, o, e := s.authorizeCase(ctx, tx, p, v.CaseID, &in.RxContext)
	if e != nil {
		return nil, e
	}
	if action != "cancel" {
		if e = activeCareInstruction(o); e != nil {
			return nil, e
		}
	}
	if e = dVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	if e = dEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if v.Status == "committed" || v.Status == "cancelled" {
		return nil, dConflict("Persiapan sudah terminal.")
	}
	lines := []RxLine{}
	if e = tx.Where("facility_id=? AND preparation_id=?", p.FacilityID, v.ID).Order("created_at,id").Find(&lines).Error; e != nil {
		return nil, e
	}
	if action == "cancel" {
		if s.ports.Inventory == nil {
			return nil, dInvalid("Inventory belum tersedia.")
		}
		for _, line := range lines {
			if _, e = s.ports.Inventory.Release(ctx, tx, p.FacilityID, p.ID, supplyapi.Command{SourceDomain: "pharmacy.dispensing", SourceKey: line.ID, SourceRevision: 2, ReservationID: line.ReservationID, ExpectedVersion: line.ReservationVersion, Reason: in.Reason, EvidenceRef: in.EvidenceRef}, req); e != nil {
				return nil, e
			}
		}
		v.Status = "cancelled"
		if e = s.openCaseStatus(ctx, tx, &c, v.ID); e != nil {
			return nil, e
		}
	} else {
		if _, e = s.pharmacist(ctx, tx, p, c, in.PharmacistStaffID); e != nil {
			return nil, e
		}
		if p.ID == v.PreparedBy {
			return nil, dForbidden("Verifikasi dan penyerahan memerlukan apoteker berbeda dari penyiap.")
		}
		plan, e := s.currentPlan(ctx, tx, p.FacilityID, c)
		if e != nil {
			return nil, e
		}
		review, e := s.approvedReview(ctx, tx, p, c, plan)
		if e != nil {
			return nil, e
		}
		if review.ID != v.ReviewID || v.PlanHash != dHash(plan) {
			return nil, dConflict("Review/rencana berubah; batalkan dan siapkan ulang.")
		}
		if v.BeyondUseAt != nil && !v.BeyondUseAt.After(s.now()) {
			return nil, dConflict("Batas penggunaan persiapan sudah lewat.")
		}
		currentStock, e := s.stock(ctx, tx, p.FacilityID, plan)
		if e != nil {
			return nil, e
		}
		for _, line := range lines {
			eligible := false
			for _, raw := range currentStock {
				var stock stockCandidate
				if json.Unmarshal(raw, &stock) != nil {
					return nil, dInvalid("Konteks stok tidak terbaca.")
				}
				if stock.BatchID == line.BatchID && stock.LocationID == line.LocationID && strings.EqualFold(stock.ComponentCode, line.Code) && !stock.Blocked && sameDrugSource(stock.SourceSnapshot, line.SourceSnapshot) {
					eligible = true
					break
				}
			}
			if !eligible {
				return nil, dConflict("Batch persiapan tidak lagi layak; hentikan penyerahan dan telaah reservasi.")
			}
		}
		if o.Task.Status != "started" {
			return nil, dConflict("Task tidak sedang diproses oleh farmasi.")
		}
		if controlledPlan(plan) && !textOK(in.WitnessRef, 3, 500) {
			return nil, dInvalid("Obat kontrol khusus memerlukan bukti saksi/verifikasi tambahan.")
		}
		if action == "verify" {
			if v.Status != "prepared" {
				return nil, dConflict("Persiapan sudah diverifikasi.")
			}
			v.Status = "verified"
			v.VerifiedBy = &p.ID
			v.VerifiedStaffID = &in.PharmacistStaffID
			v.WitnessRef = in.WitnessRef
		} else {
			if v.Status != "verified" || v.VerifiedBy == nil || *v.VerifiedBy != p.ID || v.VerifiedStaffID == nil || *v.VerifiedStaffID != in.PharmacistStaffID {
				return nil, dForbidden("Penyerahan hanya oleh apoteker verifier yang telah memeriksa.")
			}
			if !textOK(in.RecipientName, 2, 200) || !textOK(in.RecipientRole, 2, 100) || in.HandedAt == nil || in.HandedAt.After(s.now()) || in.HandedAt.Before(v.CreatedAt) {
				return nil, dInvalid("Penerima dan waktu penyerahan aktual wajib sah.")
			}
			if len(in.Tariffs) != len(lines) || s.ports.CaptureDrug == nil || s.ports.Inventory == nil {
				return nil, dInvalid("Tarif per bahan/baris dan recorder stok/charge wajib tersedia.")
			}
			tariffs := map[string]string{}
			for _, t := range in.Tariffs {
				if !uuid.MatchString(t.LineID) || !uuid.MatchString(t.TariffID) || tariffs[t.LineID] != "" {
					return nil, dInvalid("Tarif/baris tidak sah atau duplikat.")
				}
				tariffs[t.LineID] = t.TariffID
			}
			for i := range lines {
				line := &lines[i]
				if tariffs[line.ID] == "" {
					return nil, dInvalid("Tarif baris belum dipilih.")
				}
				issued, e := s.ports.Inventory.Issue(ctx, tx, p.FacilityID, p.ID, supplyapi.Command{SourceDomain: "pharmacy.dispensing", SourceKey: line.ID, SourceRevision: 2, ReservationID: line.ReservationID, ExpectedVersion: line.ReservationVersion, BaseQuantity: line.BaseQuantity.String(), Reason: in.Reason, EvidenceRef: in.EvidenceRef}, req)
				if e != nil {
					return nil, e
				}
				charge, e := s.ports.CaptureDrug(ctx, tx, p.FacilityID, pharmacyapi.DispenseChargeInput{CaseID: c.ID, PreparationID: v.ID, LineID: line.ID, OrderID: c.OrderID, PatientID: c.OriginalPatientID, Code: line.Code, Quantity: line.Quantity.String(), TariffID: tariffs[line.ID], OccurredAt: *in.HandedAt, ContractID: in.ContractID, GuarantorID: in.GuarantorID, ServiceClassID: in.ServiceClassID}, p.ID, req)
				if e != nil {
					return nil, e
				}
				line.IssueMovementID = &issued.MovementID
				line.ReservationVersion = issued.Version
				line.ChargeSnapshot = charge
				if e = tx.Save(line).Error; e != nil {
					return nil, e
				}
			}
			next, e := c.CommittedQuantity.Add(v.Quantity)
			if e != nil || next.Cmp(c.OrderedQuantity) > 0 {
				return nil, dConflict("Penyerahan melebihi jumlah otorisasi.")
			}
			c.CommittedQuantity = next
			if next.Cmp(c.OrderedQuantity) == 0 {
				if e = s.task(ctx, tx, p, &c, "completed", req); e != nil {
					return nil, e
				}
				c.Status = "completed"
			} else {
				if e = s.openCaseStatus(ctx, tx, &c, v.ID); e != nil {
					return nil, e
				}
			}
			v.Status = "committed"
			v.RecipientName = in.RecipientName
			v.RecipientRole = in.RecipientRole
			v.HandedAt = in.HandedAt
			v.WitnessRef = in.WitnessRef
		}
	}
	v.Version++
	v.UpdatedAt = s.now()
	v.Reason = in.Reason
	v.EvidenceRef = in.EvidenceRef
	if e = tx.Save(&v).Error; e != nil {
		return nil, e
	}
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "preparation", v.ID, v.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "preparation", v.ID, v.Version, "preparation_"+action, map[string]any{"preparation": v, "lines": lines}, in.Reason, in.EvidenceRef, req)
	return map[string]any{"item": v, "lines": lines, "case": c}, e
}

// Derive the open case's work state after the current preparation becomes
// terminal. Gross committed output remains authoritative; an active remainder
// keeps the case preparing even when an earlier handover was partial.
func (s *DispensingService) openCaseStatus(ctx context.Context, tx *gorm.DB, c *RxCase, excludeID string) error {
	var active int64
	if e := tx.WithContext(ctx).Model(&RxPreparation{}).Where("facility_id=? AND case_id=? AND id<>? AND status IN ('prepared','verified')", c.FacilityID, c.ID, excludeID).Count(&active).Error; e != nil {
		return e
	}
	c.Status = "reviewed"
	if active > 0 {
		c.Status = "preparing"
	} else if c.CommittedQuantity.Sign() > 0 {
		c.Status = "partial"
	}
	return nil
}
