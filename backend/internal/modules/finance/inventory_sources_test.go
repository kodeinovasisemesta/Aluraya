package finance

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

// A runtime connection may write ordinary Billing settlements. A balanced
// copy of a real valuation with no approved movement must still be rejected.
func verifyInventorySourceGuards(t *testing.T, db *gorm.DB, facility, movementID string) {
	t.Helper()
	var source SettlementIntent
	if err := db.Where("facility_id=? AND kind='inventory_cost' AND source_id=?", facility, movementID).Take(&source).Error; err != nil {
		t.Fatal(err)
	}
	if source.SourceKey != "supply:inventory_cost:"+movementID || strings.Contains(string(source.MappingSnapshot), "private-stock-") {
		t.Fatal("incorrect source identity or private supply evidence leaked")
	}
	err := db.Exec(`WITH orphan AS (SELECT gen_random_uuid() AS movement_id)
 INSERT INTO finance.settlement_intents(id,facility_id,source_key,source_id,payload_hash,kind,method,party,amount,
 patient_amount,payer_amount,currency,status,total_dr,total_cr,mapping_snapshot,lines,occurred_at,created_at)
 SELECT gen_random_uuid(),s.facility_id,'supply:inventory_cost:'||o.movement_id::text,o.movement_id,s.payload_hash,
 s.kind,s.method,s.party,s.amount,s.patient_amount,s.payer_amount,s.currency,s.status,s.total_dr,s.total_cr,
 jsonb_set(s.mapping_snapshot,'{movement_id}',to_jsonb(o.movement_id)),s.lines,s.occurred_at,s.created_at
 FROM finance.settlement_intents s CROSS JOIN orphan o WHERE s.id=? AND s.facility_id=?`, source.ID, facility).Error
	var pg *pgconn.PgError
	if !errors.As(err, &pg) || pg.Code != "23514" || pg.ConstraintName != "inventory_source_requires_approval" {
		t.Fatalf("orphan source not rejected by owner guard: %v", err)
	}
	if err = db.Exec("UPDATE finance.settlement_intents SET status='voided' WHERE facility_id=? AND id=?", facility, source.ID).Error; !errors.As(err, &pg) || pg.Code != "42501" {
		t.Fatalf("settlement write privilege changed: %v", err)
	}
}
