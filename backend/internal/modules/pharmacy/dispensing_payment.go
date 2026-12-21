package pharmacy

import (
	"context"
	"encoding/json"
	"net/http"

	"gorm.io/gorm"
)

// Status bayar di antrean farmasi (D1). Hanya penanda: aturan boleh serah obat
// sebelum bayar menunggu keputusan RS (keputusan tertunda no. 7), jadi tidak ada
// pemblokiran di sini.
const (
	PaymentAwaiting = "awaiting_payment"
	PaymentPaid     = "paid"
	PaymentPayer    = "payer"
)

// paymentStatus combines the billing flag of issued invoices with the visit's
// coverage. Without an issued invoice a payer-covered visit is "payer" and a
// self-pay visit still awaits payment.
func paymentStatus(flag string, covered bool) string {
	switch flag {
	case PaymentAwaiting, PaymentPaid, PaymentPayer:
		return flag
	}
	if covered {
		return PaymentPayer
	}
	return PaymentAwaiting
}

// withPayment adds "payment_status" to each item that has an "encounter_id".
// When the ports are not wired the items are returned unchanged.
func (s *DispensingService) withPayment(ctx context.Context, tx *gorm.DB, facility string, items []json.RawMessage) ([]json.RawMessage, error) {
	if s.ports.PaymentFlags == nil || s.ports.PayerCovered == nil || len(items) == 0 {
		return items, nil
	}
	objects := make([]map[string]json.RawMessage, len(items))
	ids := []string{}
	seen := map[string]bool{}
	for i, raw := range items {
		if e := json.Unmarshal(raw, &objects[i]); e != nil {
			return nil, e
		}
		var id string
		_ = json.Unmarshal(objects[i]["encounter_id"], &id)
		if id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	flags, e := s.ports.PaymentFlags(ctx, tx, facility, ids)
	if e != nil {
		return nil, e
	}
	covered, e := s.ports.PayerCovered(ctx, tx, facility, ids)
	if e != nil {
		return nil, e
	}
	out := make([]json.RawMessage, len(items))
	for i, o := range objects {
		var id string
		_ = json.Unmarshal(o["encounter_id"], &id)
		if id != "" {
			o["payment_status"], _ = json.Marshal(paymentStatus(flags[id], covered[id]))
		}
		if out[i], e = json.Marshal(o); e != nil {
			return nil, e
		}
	}
	return out, nil
}

// SetPaymentReaders wires the D1 readers after billing exists.
func (s *DispensingService) SetPaymentReaders(flags func(context.Context, *gorm.DB, string, []string) (map[string]string, error), covered func(context.Context, *gorm.DB, string, []string) (map[string]bool, error)) {
	s.ports.PaymentFlags, s.ports.PayerCovered = flags, covered
}

// caseCountsHTTP returns the number of pharmacy cases per status for the
// stage tabs of the pharmacy screen (D2). Counts only; no patient data.
func (s *DispensingService) caseCountsHTTP() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, ok := dPrincipal(w, r)
		if !ok {
			return
		}
		counts := map[string]int64{"accepted": 0, "reviewed": 0, "preparing": 0, "partial": 0, "completed": 0, "cancelled": 0}
		e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if e := s.lock(r.Context(), tx, p); e != nil {
				return e
			}
			var rows []struct {
				Status string
				N      int64
			}
			if e := tx.Raw("SELECT status, count(*) AS n FROM pharmacy.rx_cases WHERE facility_id=? GROUP BY status", p.FacilityID).Scan(&rows).Error; e != nil {
				return e
			}
			for _, row := range rows {
				counts[row.Status] = row.N
			}
			return nil
		})
		if e != nil {
			dFailure(w, e)
			return
		}
		respond(w, http.StatusOK, map[string]any{"counts": counts})
	}
}
