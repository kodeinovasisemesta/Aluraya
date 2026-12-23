package pharmacy

import (
	"context"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	"gorm.io/gorm"
)

// VisitTimes adds when pharmacy accepted the first prescription and when the
// last medicine was handed over (I2).
func VisitTimes(ctx context.Context, tx *gorm.DB, facility string, encounters []string, times map[string]*frontdeskapi.VisitTimes) error {
	if len(encounters) == 0 {
		return nil
	}
	var rows []struct {
		EncounterID string
		Accepted    time.Time
		Handed      *time.Time
		N           int
		Open        int
	}
	if err := tx.WithContext(ctx).Raw(`SELECT c.encounter_id, min(c.created_at) AS accepted, max(h.handed) AS handed,
			count(*) AS n, count(*) FILTER (WHERE c.status NOT IN ('completed','cancelled')) AS open
		FROM pharmacy.rx_cases c
		LEFT JOIN LATERAL (SELECT max(p.handed_at) AS handed FROM pharmacy.rx_preparations p
			WHERE p.facility_id=c.facility_id AND p.case_id=c.id AND p.status='committed') h ON true
		WHERE c.facility_id=? AND c.encounter_id IN ? GROUP BY c.encounter_id`, facility, encounters).Scan(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		if t := times[r.EncounterID]; t != nil {
			accepted := r.Accepted
			t.PharmacyAcceptedAt, t.Cases, t.OpenCases = &accepted, r.N, r.Open
			t.MedicineHandedAt = r.Handed
		}
	}
	return nil
}
