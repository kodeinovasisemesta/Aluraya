package revenue

import (
	"context"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	"gorm.io/gorm"
)

// VisitTimes adds when the first invoice was issued and when the patient's own
// share was settled (I2). Payer payments do not count: the patient does not
// wait for them.
func (s *BillingService) VisitTimes(ctx context.Context, tx *gorm.DB, facility string, encounters []string, times map[string]*frontdeskapi.VisitTimes) error {
	flags, err := s.PatientPaymentFlags(ctx, tx, facility, encounters)
	if err != nil || len(flags) == 0 {
		return err
	}
	var rows []struct {
		EncounterID string
		Billed      time.Time
		Paid        *time.Time
	}
	if err := tx.WithContext(ctx).Raw(`SELECT i.encounter_id, min(i.issued_at) AS billed, max(p.confirmed_at) AS paid
		FROM revenue.billing_invoices i
		LEFT JOIN revenue.billing_payments p ON p.facility_id=i.facility_id AND p.invoice_id=i.id AND p.party='patient' AND p.status='confirmed'
		WHERE i.facility_id=? AND i.encounter_id IN ? AND i.status='issued' GROUP BY i.encounter_id`, facility, encounters).Scan(&rows).Error; err != nil {
		return err
	}
	for _, r := range rows {
		t := times[r.EncounterID]
		if t == nil {
			continue
		}
		billed := r.Billed
		t.BilledAt, t.Payment = &billed, flags[r.EncounterID]
		if t.Payment == "paid" {
			t.PaidAt = r.Paid
		}
	}
	return nil
}
