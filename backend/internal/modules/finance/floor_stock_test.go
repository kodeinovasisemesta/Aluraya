package finance

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestFloorStockInput(t *testing.T) {
	version := int64(0)
	in := floorStockInput{Version: &version, Quantity: "1.0000", Decision: "unit_expense", EvidenceRef: "FIN-001/X"}
	if in.validate("submit") != nil || in.validate("approve") == nil || in.validate("return") == nil || in.validate("bill") == nil {
		t.Fatal("action boundaries")
	}
	for _, bad := range []string{"", "https://example.test", "Patient notes", "1234567890123456"} {
		in.EvidenceRef = bad
		if in.validate("submit") == nil {
			t.Fatal("accepted invalid evidence")
		}
	}
}

func TestFloorStockIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set migrated disposable _test TEST_DATABASE_URL")
	}
	u, err := url.Parse(dsn)
	if err != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("requires disposable _test database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("connect test DB")
	}
	sql, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sql.Close() })
	id := func() string {
		v, err := audit.NewID()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if err := db.Exec(q, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	fac, item, batch, location := id(), id(), id(), id()
	actor := func(facility, role string) identityapi.Principal {
		user := id()
		exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active)
    VALUES(?,?,'Synthetic operator','unusable-synthetic-hash',?,?,?,true)`, user, user+"@example.test", role, facility, id())
		return identityapi.Principal{ID: user, FacilityID: facility, Role: role}
	}
	maker, reviewer, other := actor(fac, "finance_maker"), actor(fac, "finance_reviewer"), actor(id(), "finance_maker")
	exec(`INSERT INTO supply.items VALUES(?,?,'TEST','Test drug','drug','ml','ml',1,false,false,'{}',true,1,?,now(),now())`, item, fac, maker.ID)
	exec(`INSERT INTO supply.batches VALUES(?,?,?,'SYN','',NULL,'released',1,?,?,now(),now())`, batch, fac, item, maker.ID, maker.ID)
	warehouse := id()
	exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','FAC','Synthetic facility',?)`, fac, fac, maker.ID)
	exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'warehouse',?,'WH','Synthetic warehouse',?)`, warehouse, fac, fac, maker.ID)
	exec(`INSERT INTO supply.locations VALUES(?,?,?,'UNIT','Unit','{}',true,1,?,now(),now())`, location, fac, warehouse, maker.ID)
	movement := func(domain, kind, delta string, source any) string {
		t.Helper()
		key := id()
		exec(`INSERT INTO supply.movements(id,facility_id,item_id,batch_id,location_id,kind,delta,group_id,source_domain,source_key,
    source_revision,leg,issue_movement_id,evidence_ref,reason,occurred_at,created_by,created_at)
    VALUES(?,?,?,?,?,?,?,?,?,?,1,'single',?,'private-reference','private-note',now(),?,now())`, key, fac, item, batch, location, kind, delta, id(), domain, id(), source, maker.ID)
		return key
	}
	const domain = "care.consumption"
	key := movement(domain, "issue", "-3.5", nil)
	pharmacy := movement("pharmacy.dispensing", "issue", "-1", nil)
	fetch := func(status string, version int64) floorStockRow {
		t.Helper()
		var rows []floorStockRow
		if err := stockWorklist(db, maker).Scan(&rows).Error; err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].MovementID != key || rows[0].Status != status || rows[0].Version != version {
			t.Fatalf("unexpected worklist %+v", rows)
		}
		encoded, _ := json.Marshal(rows)
		if strings.Contains(string(encoded), "private-") || strings.Contains(string(encoded), maker.ID) {
			t.Fatal("private source or user leaked")
		}
		return rows[0]
	}
	svc := New(db)
	ctx := context.Background()
	submit := func(row floorStockRow, decision string) floorStockInput {
		return floorStockInput{Version: &row.Version, Quantity: row.Quantity, Decision: decision, EvidenceRef: "FIN/001"}
	}
	review := func(row floorStockRow) floorStockInput {
		return floorStockInput{Version: &row.Version, Quantity: row.Quantity, EvidenceRef: "VER/001"}
	}
	assertResult := func(err error, code int) {
		t.Helper()
		if code == 200 && err == nil {
			return
		}
		if code == 404 && errors.Is(err, gorm.ErrRecordNotFound) {
			return
		}
		var p *problem
		if errors.As(err, &p) && p.Status == code {
			return
		}
		t.Fatalf("expected %d, got %v", code, err)
	}
	initial := fetch("pending", 0)
	in := submit(initial, "billable")
	assertResult(svc.classifyFloorStock(ctx, other, key, "submit", in), 404)
	assertResult(svc.classifyFloorStock(ctx, maker, pharmacy, "submit", in), 404)
	assertResult(svc.classifyFloorStock(ctx, reviewer, key, "submit", in), 403)
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- svc.classifyFloorStock(ctx, maker, key, "submit", in) }()
	}
	a, b := <-results, <-results
	if a != nil {
		a, b = b, a
	}
	assertResult(a, 200)
	assertResult(b, 409)
	proposed := fetch("submitted", 1)
	if !proposed.Mine {
		t.Fatal("missing own proposal flag")
	}
	self := maker
	self.Permissions = []string{"finance.read", "finance.review"}
	assertResult(svc.classifyFloorStock(ctx, self, key, "approve", review(proposed)), 403)
	narrowed := reviewer
	narrowed.Permissions = []string{"finance.review"}
	assertResult(svc.classifyFloorStock(ctx, narrowed, key, "approve", review(proposed)), 403)
	returned := review(proposed)
	returned.Correction = "both"
	assertResult(svc.classifyFloorStock(ctx, reviewer, key, "return", returned), 200)
	corrected := fetch("returned", 2)
	if corrected.Correction != "both" {
		t.Fatal("missing reason")
	}
	assertResult(svc.classifyFloorStock(ctx, maker, key, "submit", submit(corrected, "bundled")), 200)
	reviewable := fetch("submitted", 3)
	assertResult(svc.classifyFloorStock(ctx, reviewer, key, "approve", review(reviewable)), 200)
	approved := fetch("approved", 4)
	assertResult(svc.classifyFloorStock(ctx, maker, key, "submit", submit(approved, "billable")), 409)
	if err := db.Exec("UPDATE finance.floor_stock_classifications SET version=version+1, decision='unit_expense' WHERE facility_id=? AND movement_id=?", fac, key).Error; err == nil {
		t.Fatal("approved state could be overwritten")
	}
	movement(domain, "return", "0.5", key)
	adjusted := fetch("adjusted", 4)
	if adjusted.Quantity != "3.0000" {
		t.Fatalf("wrong net quantity %q", adjusted.Quantity)
	}
	assertResult(svc.classifyFloorStock(ctx, maker, key, "submit", submit(approved, "billable")), 409)
	assertResult(svc.classifyFloorStock(ctx, maker, key, "submit", submit(adjusted, "unit_expense")), 200)
	pending := fetch("submitted", 5)
	movement(domain, "return", "3", key)
	assertResult(svc.classifyFloorStock(ctx, reviewer, key, "approve", review(pending)), 404)
	var count int64
	for query, expected := range map[string]int64{
		"SELECT count(*) FROM finance.floor_stock_history WHERE facility_id=?":                        5,
		"SELECT count(*) FROM finance.floor_stock_classifications WHERE facility_id=?":                1,
		"SELECT count(*) FROM finance.floor_stock_worklist WHERE facility_id=?":                       0,
		"SELECT count(*) FROM audit.events WHERE facility_id=? AND object_type='finance_floor_stock'": 5,
		"SELECT count(*) FROM finance.journals WHERE facility_id=?":                                   0,
		"SELECT count(*) FROM revenue.charges WHERE facility_id=?":                                    0,
	} {
		if err := db.Raw(query, fac).Scan(&count).Error; err != nil || count != expected {
			t.Fatalf("%s expected %d, got %d (%v)", query, expected, count, err)
		}
	}
}
