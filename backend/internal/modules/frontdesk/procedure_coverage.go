package frontdesk

import (
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
)

// LookupProcedureCoverage returns the payer references recorded at check-in.
// Revenue revalidates the references for the actual service date.
func (s *Service) LookupProcedureCoverage(ctx context.Context, tx *gorm.DB, facility, encounter string) (json.RawMessage, error) {
	if tx == nil || tx.Statement == nil {
		return nil, fdInvalid("Transaksi diperlukan.")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return nil, fdInvalid("Transaksi diperlukan.")
	}
	if !fdUUID.MatchString(facility) || !fdUUID.MatchString(encounter) {
		return nil, fdInvalid("Referensi kunjungan tidak sah.")
	}
	var row Encounter
	err := tx.WithContext(ctx).Select("coverage_snapshot").Where("facility_id=? AND id=? AND encounter_kind='outpatient'", facility, encounter).Take(&row).Error
	if err == nil {
		return row.CoverageSnapshot, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	// IGD / inpatient episodes: priced with the episode's service class; no payer
	// contract is attached to episodes yet, so they are priced as self-pay (umum).
	var ep Episode
	if err := tx.WithContext(ctx).Select("id, service_class_id").Where("facility_id=? AND id=?", facility, encounter).Take(&ep).Error; err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"guarantor_id": nil, "contract_id": nil, "service_class_id": ep.ServiceClassID, "pricing_status": "self_pay"})
}
