package finance

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFinanceReportBindMarkers(t *testing.T) {
	if strings.Count(cashFlowSQL, "?") != 4 || strings.Count(supplierAgingSQL, "?") != 5 {
		t.Fatal("unexpected number of report query parameters")
	}
}

func TestReportRollups(t *testing.T) {
	f := newStockHTTP(t)
	// Synthetic cash legs include an old receipt reversed in this period, an
	// internal transfer, a fee with fractional IDR and an unrecognized source.
	const docs = `WITH target(start_date,end_date) AS (VALUES ('2025-02-01'::date,'2025-02-28'::date)),
    diagnostics(invalid_count,unposted_journals) AS (VALUES(0,1)),
    cash_lines AS (
     SELECT kind,doc_id,entry_id,CASE WHEN kind='reversal' THEN doc_id END AS reversal_id,day::date AS accounting_date,
      'settlement'::text AS source_kind,entry_id AS source_id,entry_id AS journal_id,source_type,account_code,NULL::text AS purchase_activity,
      dr::numeric(20,4),cr::numeric(20,4)
     FROM (VALUES
      ('entry',1,1,'2025-01-01','cash_receipt','CASH',13,0),
      ('reversal',11,1,'2025-02-01','cash_receipt','CASH',0,13),
      ('entry',2,2,'2025-02-02','transfer','CASH',0,999),
      ('entry',2,2,'2025-02-02','transfer','BANK',999,0),
      ('entry',3,3,'2025-02-03','provider_fee','BANK',0,2.0001),
      ('entry',4,4,'2025-02-28','unknown','BANK',9,0)
     ) l(kind,doc_id,entry_id,day,source_type,account_code,dr,cr)
    )`
	var report cashFlowReport
	f.must(f.db.Raw(docs+cashFlowRollup, 1, 1).Scan(&report).Error)
	var totals map[string]string
	f.must(json.Unmarshal(report.Totals, &totals))
	if totals["opening"] != "13.0000" || totals["inflow"] != "9.0000" || totals["outflow"] != "15.0001" ||
		totals["net"] != "-6.0001" || totals["closing"] != "6.9999" || report.DocumentCount != 3 ||
		report.TransferCount != 1 || report.UnclassifiedCount != 1 || !strings.Contains(string(report.Documents), "provider_fee") {
		t.Fatalf("unexpected cash rollup %+v", report)
	}

	const bills = `WITH documents AS (
      SELECT id,'invoice-'||id AS reference,'SUP' AS supplier_code,'Synthetic' AS supplier_name,
        '2024-01-01'::date AS invoice_date,
        '2025-02-01'::date-days AS due_date,'2025-02-01'::date AS as_of,
        '2025-02-02 00:00+07'::timestamptz AS cutoff, '2025-01-01 13:00+07'::timestamptz AS reviewed_at,
        10.0000 AS amount,'approved'::text AS status,'supplier_invoice'::text AS kind,NULL::int AS invoice_id
      FROM (VALUES (1,-1),(2,0),(3,1),(4,30),(5,31),(6,60),(7,61),(8,90),(9,91)) b(id,days)
      UNION ALL
      SELECT 10,'payment','SUP','Synthetic','2024-01-01'::date,'2024-01-01'::date,'2025-02-01'::date,
        '2025-02-02 00:00+07'::timestamptz,reviewed_at::timestamptz,amount,status,'supplier_payment',9
      FROM (VALUES ('approved','2025-02-01 23:59:59+07',4.0000),
        ('approved','2025-02-02 00:00:00+07',3.0000),('returned','2025-01-20 10:00+07',1.0000)
      ) p(status,reviewed_at,amount)
    )`
	var aging supplierAgingReport
	f.must(f.db.Raw(bills+supplierAgingRollup, 1, 0).Scan(&aging).Error)
	if aging.InvoiceCount != 9 || aging.Outstanding != "86.0000" || aging.Overdue != "66.0000" || aging.Reserved != "3.0000" ||
		!strings.Contains(string(aging.Invoices), "invoice-9") {
		t.Fatalf("unexpected aging totals %+v", aging)
	}
	var buckets []struct{ Outstanding string }
	f.must(json.Unmarshal(aging.Buckets, &buckets))
	if len(buckets) != 5 {
		t.Fatal("expected all five age buckets")
	}
	for i, row := range buckets {
		if i < 4 && row.Outstanding != "20.0000" || i == 4 && row.Outstanding != "6.0000" {
			t.Fatalf("bucket %d has unexpected amount %s", i, row.Outstanding)
		}
	}
}
