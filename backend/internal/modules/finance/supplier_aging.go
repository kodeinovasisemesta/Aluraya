package finance

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

// Reconstruct the approvals known at the selected WIB cutoff. In particular,
// a backdated payment approved tomorrow will not rewrite today's liabilities.
// Each return is reserved until rejection or credit approval. Never count
// a submitted credit twice or include a noncash credit in paid totals.
const supplierAgingSQL = `WITH params AS (
  SELECT ?::uuid AS facility_id,?::date AS as_of,lower(?::text) AS supplier
 ), scope AS (
  SELECT *, (as_of+1)::timestamp AT TIME ZONE 'Asia/Jakarta' AS cutoff FROM params
 ), documents AS (
  SELECT d.id,d.reference,d.supplier_code,d.supplier_name,d.invoice_date,d.due_date,s.as_of,s.cutoff,
    d.reviewed_at,d.amount,d.status,d.kind,d.invoice_id
  FROM finance.supplier_documents d JOIN scope s ON s.facility_id=d.facility_id
  WHERE d.kind IN ('supplier_invoice','supplier_payment','supplier_credit') AND d.created_at<s.cutoff
    AND (s.supplier='' OR lower(d.supplier_code)=s.supplier)
  UNION ALL
  SELECT r.id,r.reference,d.supplier_code,d.supplier_name,d.invoice_date,d.due_date,s.as_of,s.cutoff,
    NULL::timestamptz,r.amount,'submitted','purchase_return',r.invoice_id
  FROM supply.purchase_returns r JOIN scope s ON s.facility_id=r.facility_id
  JOIN finance.supplier_documents d ON d.facility_id=r.facility_id AND d.id=r.invoice_id
  WHERE r.created_at<s.cutoff AND (r.status<>'returned' OR r.reviewed_at>=s.cutoff)
    AND (s.supplier='' OR lower(d.supplier_code)=s.supplier)
    AND NOT EXISTS (SELECT FROM finance.supplier_documents c WHERE c.facility_id=r.facility_id
      AND c.return_id=r.id AND c.status='approved' AND c.reviewed_at<s.cutoff)
 )` + supplierAgingRollup

const supplierAgingRollup = `,
 payments AS (
    SELECT invoice_id,
      coalesce(sum(amount) FILTER (WHERE kind='supplier_payment' AND status='approved' AND reviewed_at<cutoff),0.0000) AS paid,
      coalesce(sum(amount) FILTER (WHERE kind='supplier_credit' AND status='approved' AND reviewed_at<cutoff),0.0000) AS credited,
      coalesce(sum(amount) FILTER (WHERE kind<>'supplier_credit' AND (status='submitted' OR reviewed_at>=cutoff)),0.0000) AS reserved
    FROM documents WHERE kind IN ('supplier_payment','supplier_credit','purchase_return')
    GROUP BY invoice_id
 ), balances AS (
   SELECT d.id,d.reference,d.supplier_code,d.supplier_name,d.invoice_date,d.due_date,
     d.as_of-d.due_date AS days, d.amount, coalesce(p.paid,0.0000) AS paid,
     coalesce(p.credited,0.0000) AS credited,coalesce(p.reserved,0.0000) AS reserved,
     d.amount-coalesce(p.paid,0.0000)-coalesce(p.credited,0.0000) AS outstanding
   FROM documents d LEFT JOIN payments p ON p.invoice_id=d.id
   WHERE d.kind='supplier_invoice' AND d.status='approved' AND d.reviewed_at<d.cutoff
 ), unpaid AS (
   SELECT *, CASE WHEN days<=0 THEN 'current' WHEN days<=30 THEN '1_30' WHEN days<=60 THEN '31_60'
     WHEN days<=90 THEN '61_90' ELSE 'over_90' END AS bucket
   FROM balances WHERE outstanding>0
 ), groups AS (
    SELECT bucket,count(*) AS invoice_count,sum(outstanding) AS outstanding,sum(reserved) AS reserved
    FROM unpaid GROUP BY bucket
 ), bucket_rows AS (
    SELECT b.ord,b.bucket,coalesce(g.invoice_count,0) AS invoice_count,
       coalesce(g.outstanding,0.0000)::text AS outstanding,coalesce(g.reserved,0.0000)::text AS reserved
    FROM (VALUES (1,'current'),(2,'1_30'),(3,'31_60'),(4,'61_90'),(5,'over_90')) b(ord,bucket)
    LEFT JOIN groups g ON g.bucket=b.bucket
 ), page_rows AS (
    SELECT id,reference,supplier_code,supplier_name,invoice_date,due_date,greatest(days,0) AS overdue_days,bucket,
       amount::text,paid::text,credited::text,reserved::text,outstanding::text
    FROM unpaid ORDER BY due_date,lower(supplier_code),id LIMIT ? OFFSET ?
 )
 SELECT transaction_timestamp() AS checked_at,
    (SELECT count(*) FROM balances WHERE outstanding<reserved) AS invalid_count,
    count(*) AS invoice_count,count(DISTINCT lower(supplier_code)) AS supplier_count,
    coalesce(sum(outstanding),0.0000)::text AS outstanding,
    coalesce(sum(outstanding) FILTER (WHERE days>0),0.0000)::text AS overdue,
    coalesce(sum(reserved),0.0000)::text AS reserved,
    (SELECT jsonb_agg(to_jsonb(b)-'ord' ORDER BY b.ord) FROM bucket_rows b) AS buckets,
    coalesce((SELECT jsonb_agg(p ORDER BY p.due_date,lower(p.supplier_code),p.id) FROM page_rows p),'[]'::jsonb) AS invoices
 FROM unpaid`

type supplierAgingReport struct {
	AsOf          string          `json:"as_of" gorm:"-"`
	CheckedAt     time.Time       `json:"checked_at"`
	InvalidCount  int64           `json:"-"`
	InvoiceCount  int64           `json:"invoice_count"`
	SupplierCount int64           `json:"supplier_count"`
	Outstanding   string          `json:"outstanding"`
	Overdue       string          `json:"overdue"`
	Reserved      string          `json:"reserved"`
	Buckets       json.RawMessage `json:"buckets" gorm:"type:jsonb"`
	Invoices      json.RawMessage `json:"invoices" gorm:"type:jsonb"`
}

func (s *Service) supplierAging(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	limit, offset, err := page(r)
	if err != nil {
		failure(w, err)
		return
	}
	q := r.URL.Query()
	supplier := strings.TrimSpace(q.Get("supplier_code"))
	if supplier != "" && !supplierReference.MatchString(supplier) {
		failure(w, invalid("Periksa kode pemasok."))
		return
	}
	today := s.now().In(time.FixedZone("WIB", 7*3600)).Format(time.DateOnly)
	date := q.Get("as_of")
	if date == "" {
		date = today
	}
	if _, e := parseCivilDate(date); e != nil || date > today {
		failure(w, invalid("Isi tanggal laporan yang valid sampai hari ini (WIB)."))
		return
	}
	var report supplierAgingReport
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := tx.Raw(supplierAgingSQL, p.FacilityID, date, supplier, limit, offset).Scan(&report).Error; e != nil {
			return e
		}
		if report.InvalidCount != 0 {
			return conflict("Saldo faktur tidak sesuai pembayaran pemasok. Periksa dokumen terkait.")
		}
		report.AsOf = date
		return supplierAudit(r, tx, p, "aging", "")
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead})
	if err != nil {
		failure(w, err)
		return
	}
	respond(w, http.StatusOK, map[string]any{"item": report})
}
