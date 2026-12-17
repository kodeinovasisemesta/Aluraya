package frontdesk

import (
	"context"
	"encoding/json"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	"gorm.io/gorm"
)

func coverageReference(raw json.RawMessage) (frontdeskapi.ProcedureCoverage, error) {
	type named struct {
		Name string `json:"name"`
	}
	var row struct {
		frontdeskapi.ProcedureCoverage
		Guarantor named `json:"guarantor"`
		Contract  named `json:"contract"`
		Class     named `json:"class"`
	}
	if err := json.Unmarshal(raw, &row); err != nil {
		return row.ProcedureCoverage, err
	}
	row.GuarantorName, row.ContractName, row.ServiceClassName = row.Guarantor.Name, row.Contract.Name, row.Class.Name
	if row.PricingStatus == "" {
		row.PricingStatus = "not_selected"
	}
	return row.ProcedureCoverage, nil
}

// Coverage is fixed at registration or completed once from documented evidence.
// Only the narrow projection travels to the clinical and billing workspaces.
func encounterCoverage(ctx context.Context, tx *gorm.DB, facility, encounter string) (frontdeskapi.ProcedureCoverage, string, error) {
	var row Encounter
	err := tx.WithContext(ctx).Table("frontdesk.encounters AS e").
		Select("e.encounter_kind, COALESCE(c.coverage_snapshot, e.coverage_snapshot) AS coverage_snapshot").
		Joins("LEFT JOIN frontdesk.episode_coverage_confirmations c ON c.facility_id=e.facility_id AND c.episode_id=e.id").
		Where("e.facility_id=? AND e.id=?", facility, encounter).Take(&row).Error
	if err != nil {
		return frontdeskapi.ProcedureCoverage{}, "", err
	}
	ref, err := coverageReference(row.CoverageSnapshot)
	return ref, row.EncounterKind, err
}

// LookupProcedureCoverage resolves the last placement effective at the service
// instant. Reservations never change class; at a transfer boundary the receiving
// class applies. The history version breaks ties for same-time transitions.
func (s *Service) LookupProcedureCoverage(ctx context.Context, tx *gorm.DB, facility, encounter string, at time.Time) (frontdeskapi.ProcedureCoverage, error) {
	if !epTx(tx) || !fdUUID.MatchString(facility) || !fdUUID.MatchString(encounter) || at.IsZero() {
		return frontdeskapi.ProcedureCoverage{}, fdInvalid("Transaksi, kunjungan dan waktu tindakan wajib sah.")
	}
	ref, kind, err := encounterCoverage(ctx, tx, facility, encounter)
	if err != nil || kind == "outpatient" {
		return ref, err
	}
	var location struct {
		ServiceClassID   *string
		ServiceClassName string
	}
	err = tx.WithContext(ctx).Table("frontdesk.episode_history").
		Select("snapshot->>'service_class_id' AS service_class_id, COALESCE(snapshot->>'service_class_name','') AS service_class_name").
		Where("facility_id=? AND episode_id=? AND action IN ('registered','placed','transferred') AND (snapshot->>'location_effective_at')::timestamptz<=?", facility, encounter, at).
		Order("version DESC").Take(&location).Error
	if err != nil {
		return ref, err
	}
	ref.ServiceClassID, ref.ServiceClassName = location.ServiceClassID, location.ServiceClassName
	return ref, nil
}
