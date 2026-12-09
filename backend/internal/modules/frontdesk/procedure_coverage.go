package frontdesk

import (
	"context"
	"encoding/json"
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
	if err := tx.WithContext(ctx).Select("coverage_snapshot").Where("facility_id=? AND id=? AND encounter_kind='outpatient'", facility, encounter).Take(&row).Error; err != nil {
		return nil, err
	}
	return row.CoverageSnapshot, nil
}
