package frontdesk

import (
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// LookupEncounter gives subsequent modules a stable administrative reference.
// Consumers authorize their own operation and record fresh MPI reference-use
// when binding a clinical object. This lookup alone never grants such access.
func (s *Service) LookupEncounter(ctx context.Context, tx *gorm.DB, facilityID, encounterID string) (frontdeskapi.EncounterReference, error) {
	var ref frontdeskapi.EncounterReference
	if tx == nil || tx.Statement == nil {
		return ref, fdInvalid("Transaksi SQL wajib digunakan.")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return ref, fdInvalid("Transaksi SQL sebenarnya wajib digunakan.")
	}
	if !fdUUID.MatchString(facilityID) || !fdUUID.MatchString(encounterID) {
		return ref, fdInvalid("Referensi encounter harus valid.")
	}
	var item Encounter
	if err := tx.WithContext(ctx).Where("facility_id=? AND id=?", facilityID, encounterID).Take(&item).Error; err != nil {
		return ref, err
	}
	if item.EncounterKind != "outpatient" {
		var episode Episode
		if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=?", facilityID, item.ID).Take(&episode).Error; err != nil {
			return ref, err
		}
		ref = episodeClinicalReference(episode)
		coverage, _, err := encounterCoverage(ctx, tx, facilityID, item.ID)
		if err != nil {
			return ref, err
		}
		ref.BaseTariffEligible = allowEpisodeBaseTariff(episode, coverage)
		return ref, nil
	}
	if err := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND id=?", facilityID, item.ID).Take(&item).Error; err != nil {
		return ref, err
	}
	var schedule Schedule
	if err := json.Unmarshal(item.ScheduleSnapshot, &schedule); err != nil {
		return ref, err
	}
	var doctor DoctorRef
	if err := json.Unmarshal(schedule.DoctorSnapshot, &doctor); err != nil {
		return ref, err
	}
	return frontdeskapi.EncounterReference{BaseTariffEligible: allowBaseTariff(item), ID: item.ID, EncounterKind: item.EncounterKind, FacilityID: item.FacilityID, BookingID: item.BookingID, OriginalPatientID: item.OriginalPatientID, CanonicalPatientID: item.CanonicalPatientID, UnitID: schedule.UnitID, DoctorStaffID: schedule.DoctorStaffID, DoctorUserID: doctor.UserID, ActionCode: schedule.ActionCode, AdministrativeStatus: item.AdministrativeStatus, Version: item.Version, RegisteredAt: item.RegisteredAt}, nil
}

// A missing or ambiguous coverage snapshot must not cause a default charge.
// Existing clinical references remain readable regardless of the pricing hint.
// IGD patients paying themselves have no class, so the basic tariff is the
// only correct rate. Inpatient rates depend on the room class and stay manual.
func allowEpisodeBaseTariff(v Episode, ref frontdeskapi.ProcedureCoverage) bool {
	return v.Kind == "emergency" && v.Status != "cancelled" && v.AdministrativeStatus != "cancelled" && v.ServiceClassID == nil &&
		ref.PricingStatus == "self_pay" && ref.ContractID == nil && ref.GuarantorID == nil && ref.ServiceClassID == nil
}

func allowBaseTariff(v Encounter) bool {
	if v.EncounterKind != "outpatient" || v.AdministrativeStatus == "cancelled" {
		return false
	}
	ref, err := coverageReference(v.CoverageSnapshot)
	return err == nil && ref.PricingStatus == "self_pay" && ref.ContractID == nil && ref.GuarantorID == nil && ref.ServiceClassID == nil
}
