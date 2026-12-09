package frontdesk

import (
	"context"
	"strings"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	"gorm.io/gorm"
)

// ListUnitEncounters supplies administrative candidates, never a grant to read
// clinical records. Care must validate current staff, shift and patient scope.
func (s *Service) ListUnitEncounters(ctx context.Context, tx *gorm.DB, facility, unit string, limit, offset int) ([]frontdeskapi.ClinicalWorklistItem, error) {
	if !epTx(tx) || !fdUUID.MatchString(facility) || !fdUUID.MatchString(unit) || limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, fdInvalid("Transaksi, unit dan halaman worklist harus sah.")
	}
	var rows []Encounter
	err := tx.WithContext(ctx).Select("id,facility_id,patient_snapshot,schedule_snapshot").Where(`facility_id=? AND (
	 (encounter_kind='outpatient' AND lower(schedule_snapshot->>'unit_id')=? AND administrative_status NOT IN ('cancelled','completed'))
	 OR (encounter_kind IN ('emergency','inpatient') AND EXISTS (
	 SELECT 1 FROM frontdesk.episodes ep WHERE ep.id=frontdesk.encounters.id AND ep.facility_id=frontdesk.encounters.facility_id
	 AND ep.unit_id=? AND ep.status IN ('active','waiting') AND ep.physical_exited_at IS NULL)))`, facility, strings.ToLower(unit), strings.ToLower(unit)).Order("registered_at DESC,id").Limit(limit).Offset(offset).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	items := []frontdeskapi.ClinicalWorklistItem{}
	for _, row := range rows {
		ref, err := s.LookupEncounter(ctx, tx, facility, row.ID)
		if err != nil {
			return nil, err
		}
		if !strings.EqualFold(ref.UnitID, unit) {
			continue
		}
		items = append(items, frontdeskapi.ClinicalWorklistItem{EncounterReference: ref, PatientSnapshot: row.PatientSnapshot, ScheduleSnapshot: row.ScheduleSnapshot})
	}
	return items, nil
}
