package pharmacy

import (
	pharmacyapi "aluraya/backend/internal/modules/pharmacy/api"
	amount "aluraya/backend/internal/platform/decimal"
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
)

func (s *DispensingService) SetCareUsageGuard(guard func(context.Context, *gorm.DB, string, string) (string, error)) {
	s.ports.CareUsedQuantity = guard
}

func (s *DispensingService) LookupCareDispense(ctx context.Context, tx *gorm.DB, facility, id string) (pharmacyapi.CareDispenseSource, error) {
	var result pharmacyapi.CareDispenseSource
	if !dTx(tx) || !uuid.MatchString(facility) || !uuid.MatchString(id) {
		return result, dInvalid("Sumber penyerahan Care memerlukan transaksi dan ID sah.")
	}
	prep, err := s.preparation(ctx, tx, facility, strings.ToLower(id))
	if err != nil {
		return result, err
	}
	if prep.Status != "committed" || prep.HandedAt == nil || prep.VerifiedBy == nil || prep.VerifiedStaffID == nil {
		return result, dConflict("Sumber belum merupakan penyerahan terverifikasi aktual.")
	}
	var c RxCase
	if err = tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=?", facility, prep.CaseID).Take(&c).Error; err != nil {
		return result, err
	}
	var review RxReview
	if err = tx.Where("facility_id=? AND case_id=? AND id=? AND decision='approved'", facility, c.ID, prep.ReviewID).Take(&review).Error; err != nil {
		return result, err
	}
	var plan PrescriptionPlan
	if err = json.Unmarshal(prep.PlanSnapshot, &plan); err != nil {
		return result, err
	}
	var currentPlan PrescriptionPlan
	if err = json.Unmarshal(c.EffectivePlan, &currentPlan); err != nil {
		return result, err
	}
	if dHash(currentPlan) != prep.PlanHash {
		return result, dConflict("Instruksi efektif berubah; telaah kembali sumber pemberian.")
	}
	if review.PlanHash != prep.PlanHash {
		return result, dConflict("Hash telaah dan penyiapan berbeda.")
	}
	usable := prep.Quantity
	var returned amount.Decimal
	if err = tx.Model(&RxReturn{}).Select("COALESCE(sum(quantity),0)::numeric(20,4)").Where("facility_id=? AND line_id IN (SELECT id FROM pharmacy.rx_lines WHERE facility_id=? AND preparation_id=?)", facility, facility, prep.ID).Scan(&returned).Error; err != nil {
		return result, err
	}
	if len(plan.Components) > 0 && returned.Sign() > 0 {
		usable = amount.MustParse("0")
	} else {
		usable, err = usable.Sub(returned)
		if err != nil || usable.Sign() < 0 {
			return result, dConflict("Retur output memerlukan rekonsiliasi.")
		}
	}
	result = pharmacyapi.CareDispenseSource{PreparationID: prep.ID, CaseID: c.ID, OrderID: c.OrderID, EncounterID: c.EncounterID, PatientID: c.OriginalPatientID, DrugCode: plan.Code, Dose: plan.Dose, DoseUnit: plan.DoseUnit, Route: plan.Route, QuantityUnit: plan.QuantityUnit, UsableQuantity: usable.String(), Version: prep.Version, HandedAt: *prep.HandedAt, Snapshot: dRaw(map[string]any{"preparation": prep, "review": review, "plan": plan, "returned_quantity": returned.String(), "usable_output": usable.String()})}
	return result, nil
}

func (s *DispensingService) ListCareDispenses(ctx context.Context, tx *gorm.DB, facility, encounter string, limit, offset int) ([]pharmacyapi.CareDispenseSource, error) {
	if !dTx(tx) || !uuid.MatchString(facility) || !uuid.MatchString(encounter) || limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, dInvalid("Halaman sumber penyerahan wajib sah.")
	}
	var rows []struct{ ID string }
	if err := tx.WithContext(ctx).Table("pharmacy.rx_preparations p").Select("p.id").Joins("JOIN pharmacy.rx_cases c ON c.id=p.case_id AND c.facility_id=p.facility_id").Where("p.facility_id=? AND c.encounter_id=? AND p.status='committed'", facility, encounter).Order("p.handed_at,p.id").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return nil, err
	}
	items := []pharmacyapi.CareDispenseSource{}
	for _, r := range rows {
		v, e := s.LookupCareDispense(ctx, tx, facility, r.ID)
		if e != nil {
			return nil, e
		}
		items = append(items, v)
	}
	return items, nil
}
