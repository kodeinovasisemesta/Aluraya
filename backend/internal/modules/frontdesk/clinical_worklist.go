package frontdesk

import (
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	"context"
	"gorm.io/gorm"
	"strings"
)

func (s *Service) ListDoctorEncounters(ctx context.Context, tx *gorm.DB, facilityID, doctorUserID string, limit, offset int) ([]frontdeskapi.ClinicalWorklistItem, error) {
	if tx == nil || tx.Statement == nil {
		return nil, fdInvalid("Transaksi wajib digunakan.")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return nil, fdInvalid("Transaksi SQL sebenarnya wajib digunakan.")
	}
	if !fdUUID.MatchString(facilityID) || !fdUUID.MatchString(doctorUserID) || limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, fdInvalid("Referensi dan pagination harus valid.")
	}
	var rows []Encounter
	err := tx.WithContext(ctx).Select("id,facility_id,patient_snapshot,schedule_snapshot").Where("facility_id=? AND ((encounter_kind='outpatient' AND lower(schedule_snapshot #>> '{doctor_snapshot,user_id}')=?) OR (encounter_kind IN('emergency','inpatient') AND EXISTS(SELECT 1 FROM frontdesk.episodes ep WHERE ep.id=frontdesk.encounters.id AND ep.facility_id=frontdesk.encounters.facility_id AND ep.doctor_user_id=?)))", facilityID, strings.ToLower(doctorUserID), strings.ToLower(doctorUserID)).Order("registered_at DESC,id").Limit(limit).Offset(offset).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	items := []frontdeskapi.ClinicalWorklistItem{}
	for _, row := range rows {
		ref, err := s.LookupEncounter(ctx, tx, facilityID, row.ID)
		if err != nil {
			return nil, err
		}
		snapshot := row.ScheduleSnapshot
		if ref.EncounterKind != "outpatient" {
			unit := UnitRef{ID: ref.UnitID, Name: "Unit episode saat ini"}
			if s.ports.ResolveUnit != nil {
				var e error
				unit, e = s.ports.ResolveUnit(ctx, tx, facilityID, ref.UnitID)
				if e != nil {
					return nil, e
				}
			}
			name := "IGD tanpa jadwal"
			if ref.EncounterKind == "inpatient" {
				name = "Rawat inap"
			}
			snapshot = epJSON(map[string]any{"source_kind": ref.EncounterKind, "name": name, "unit_snapshot": unit})
		}
		items = append(items, frontdeskapi.ClinicalWorklistItem{EncounterReference: ref, PatientSnapshot: row.PatientSnapshot, ScheduleSnapshot: snapshot})
	}
	return items, nil
}
