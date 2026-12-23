package revenue

import (
	"database/sql"
	"net/http"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

// The invoice detail and the aging report use the same signed balance movements.
// Aggregate before joining invoices so a credit cannot multiply payments.
const billingBalanceMovements = `
 SELECT facility_id, invoice_id, patient_amount AS patient_credit, payer_amount AS payer_credit,
        0::numeric AS patient_paid, 0::numeric AS payer_paid
 FROM revenue.billing_adjustments WHERE status='approved' AND kind IN ('credit','discount')
 UNION ALL
 SELECT facility_id, invoice_id, 0, 0,
        CASE WHEN party='patient' THEN amount ELSE 0 END,
        CASE WHEN party='payer' THEN amount ELSE 0 END
 FROM revenue.billing_allocations
 UNION ALL
 SELECT facility_id, invoice_id, 0, 0,
        CASE WHEN party='patient' THEN -amount ELSE 0 END,
        CASE WHEN party='payer' THEN -amount ELSE 0 END
 FROM revenue.billing_refunds WHERE status='confirmed' AND invoice_id IS NOT NULL`

// Every issued invoice that still has a balance, in one facility on one WIB date.
const outstandingInvoices = `
 WITH movements AS (
  SELECT invoice_id, sum(patient_credit + patient_paid) AS patient_applied,
         sum(payer_credit + payer_paid) AS payer_applied
  FROM (` + billingBalanceMovements + `) m WHERE facility_id=@facility GROUP BY invoice_id
 ), balances AS (
  SELECT i.id, i.number, i.guarantor_id, i.issued_at, i.due_date, CAST(@as_of AS date) - i.due_date AS days,
         greatest(i.patient_amount - coalesce(m.patient_applied,0),0) AS patient,
         greatest(i.payer_amount - coalesce(m.payer_applied,0),0) AS payer
  FROM revenue.billing_invoices i LEFT JOIN movements m ON i.id=m.invoice_id
  WHERE i.facility_id=@facility AND i.status='issued'
 ), outstanding AS (
  SELECT *, CASE WHEN days<=0 THEN 'current' WHEN days<=30 THEN '1_30' WHEN days<=60 THEN '31_60'
              WHEN days<=90 THEN '61_90' ELSE 'over_90' END AS bucket
  FROM balances WHERE patient>0 OR payer>0
 )`

type agingBucket struct {
	Bucket     string `json:"bucket"`
	Invoices   int64  `json:"invoices"`
	PatientDue string `json:"patient_due"`
	PayerDue   string `json:"payer_due"`
	TotalDue   string `json:"total_due"`
}

type receivableAgingReport struct {
	AsOf    string        `json:"as_of"`
	Buckets []agingBucket `json:"buckets"`
	Total   agingBucket   `json:"total"`
	// Guarantors splits payer_due of the total by the guarantor on the invoice.
	Guarantors []payerAging `json:"guarantors"`
}

type payerAging struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Invoices int64  `json:"invoices"`
	Current  string `json:"current"`
	Days30   string `json:"1_30" gorm:"column:days_30"`
	Days60   string `json:"31_60" gorm:"column:days_60"`
	Days90   string `json:"61_90" gorm:"column:days_90"`
	Over90   string `json:"over_90" gorm:"column:over_90"`
	Total    string `json:"total"`
}

// asOf is the server's WIB calendar date, never a client-supplied historical
// cutoff. The balances reflect all current allocations, credits and refunds.
func receivableAging(tx *gorm.DB, facility, asOf string) (receivableAgingReport, error) {
	report := receivableAgingReport{AsOf: asOf}
	var rows []agingBucket
	scope := map[string]any{"facility": facility, "as_of": asOf}
	err := tx.Raw(outstandingInvoices+`
 SELECT coalesce(bucket,'total') AS bucket, count(*) AS invoices, coalesce(sum(patient),0)::text AS patient_due,
        coalesce(sum(payer),0)::text AS payer_due, coalesce(sum(patient+payer),0)::text AS total_due
 FROM outstanding GROUP BY GROUPING SETS ((bucket),())`, scope).Scan(&rows).Error
	if err != nil {
		return report, err
	}
	byBucket := make(map[string]agingBucket, len(rows))
	for _, row := range rows {
		byBucket[row.Bucket] = row
	}
	report.Total = byBucket["total"]
	for _, name := range []string{"current", "1_30", "31_60", "61_90", "over_90"} {
		row, ok := byBucket[name]
		if !ok {
			row = agingBucket{Bucket: name, PatientDue: "0", PayerDue: "0", TotalDue: "0"}
		}
		report.Buckets = append(report.Buckets, row)
	}
	report.Guarantors = []payerAging{}
	err = tx.Raw(outstandingInvoices+`
 SELECT coalesce(g.code,'') AS code, coalesce(g.name,'Penjamin tidak tercatat') AS name, coalesce(g.kind,'') AS kind, count(*) AS invoices,
        coalesce(sum(payer) FILTER (WHERE bucket='current'),0)::text AS current, coalesce(sum(payer) FILTER (WHERE bucket='1_30'),0)::text AS days_30,
        coalesce(sum(payer) FILTER (WHERE bucket='31_60'),0)::text AS days_60, coalesce(sum(payer) FILTER (WHERE bucket='61_90'),0)::text AS days_90,
        coalesce(sum(payer) FILTER (WHERE bucket='over_90'),0)::text AS over_90, sum(payer)::text AS total
 FROM outstanding o LEFT JOIN revenue.guarantors g ON g.id=o.guarantor_id AND g.facility_id=@facility
 WHERE payer>0 GROUP BY g.id,g.code,g.name,g.kind ORDER BY sum(payer) DESC, g.code`, scope).Scan(&report.Guarantors).Error
	return report, err
}

func (s *BillingService) receivableAgingHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := bPrincipal(w, r)
	if !ok {
		return
	}
	if r.URL.RawQuery != "" {
		bFailure(w, bInvalid("Laporan umur piutang hanya menampilkan saldo terkini."))
		return
	}
	ctx := r.Context()
	var report receivableAgingReport
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := identityapi.ValidateUser(ctx, tx, p.FacilityID, p.ID); err != nil {
			return bForbidden("Akun petugas tidak aktif pada fasilitas ini.")
		}
		var err error
		report, err = receivableAging(tx, p.FacilityID, today(s.now()))
		if err != nil {
			return err
		}
		return s.event(ctx, tx, p, "receivable_aging_read", "receivable_aging", "", 0, nil, httpserver.RequestID(ctx))
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		bFailure(w, err)
		return
	}
	revRespond(w, http.StatusOK, report)
}
