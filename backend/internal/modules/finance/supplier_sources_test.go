package finance

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

// Copy an existing balanced settlement using the runtime role. Direct inserts
// must fail before a second document can appear in the GL posting queue.
func verifySupplierSourceGuards(t *testing.T, db *gorm.DB, fac, docID string) {
	t.Helper()
	var s SettlementIntent
	if err := db.Where("facility_id=? AND source_id=? AND kind='supplier_invoice'", fac, docID).Take(&s).Error; err != nil {
		t.Fatal(err)
	}
	if s.SourceKey != "supplier:supplier_invoice:"+docID || s.Method != "internal" || s.Party != "facility" ||
		s.PatientID != "" || s.InvoiceID != nil || s.PaymentID != nil || s.TotalDR != s.Amount || s.TotalCR != s.Amount {
		t.Fatal("supplier document source mixed with billing or amount mismatch")
	}
	var snapshot map[string]any
	if err := json.Unmarshal(s.MappingSnapshot, &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot["document_id"] != docID || snapshot["debit_dimension"] != "purchase_clearing" ||
		snapshot["credit_dimension"] != "supplier_payable" || snapshot["evidence_ref"] != nil || snapshot["review_ref"] != nil {
		t.Fatal("incorrect supplier mapping or private review data in snapshot")
	}
	for _, kind := range []string{"price_correction", "supplier_invoice", "supplier_payment"} {
		err := db.Exec(`WITH orphan AS (SELECT gen_random_uuid() AS id, ?::text AS kind)
            INSERT INTO finance.settlement_intents(id,facility_id,source_key,source_id,payload_hash,kind,method,party,amount,
              patient_amount,payer_amount,currency,status,total_dr,total_cr,mapping_snapshot,lines,occurred_at,created_at)
            SELECT gen_random_uuid(),s.facility_id,'supplier:'||o.kind||':'||o.id::text,o.id,s.payload_hash,
              o.kind,s.method,s.party,s.amount,s.patient_amount,s.payer_amount,s.currency,s.status,s.total_dr,s.total_cr,
              jsonb_set(s.mapping_snapshot,'{document_id}',to_jsonb(o.id)),s.lines,s.occurred_at,s.created_at
            FROM finance.settlement_intents s CROSS JOIN orphan o WHERE s.id=? AND s.facility_id=?`, kind, s.ID, fac).Error
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "23514" || pg.ConstraintName != "supplier_source_requires_approval" {
			t.Fatalf("%s: runtime settlement insert not rejected by owner guard: %v", kind, err)
		}
	}
}
