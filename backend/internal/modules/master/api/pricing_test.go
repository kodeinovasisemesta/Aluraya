package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	masterapi "aluraya/backend/internal/modules/master/api"
	"aluraya/backend/internal/modules/mpi"
	pharmacyapi "aluraya/backend/internal/modules/pharmacy/api"
	"aluraya/backend/internal/platform/audit"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestPricingReferencesAndMinimumIdentitySnapshot(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires migrated dedicated _test PostgreSQL")
	}
	u, e := url.Parse(dsn)
	if e != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("dedicated _test database required")
	}
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal("connect test PostgreSQL")
	}
	raw, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = raw.Close() })
	id := func() string {
		v, e := audit.NewID()
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	facility, foreign, actor, reviewer := id(), id(), id(), id()
	for _, user := range []string{actor, reviewer} {
		if e = db.Exec("INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,?,'synthetic-test-hash','admin',?,?)", user, user+"@example.test", "Synthetic Pricing Fixture", facility, id()).Error; e != nil {
			t.Fatal(e)
		}
	}
	unit, room, class, warehouse, unitWarehouse := id(), id(), id(), id(), id()
	for _, v := range []struct{ id, kind, parent, code string }{{facility, "facility", "", "SYN-FAC"}, {unit, "unit", facility, "SYN-UNIT"}, {room, "room", unit, "SYN-ROOM"}, {class, "service_class", facility, "SYN-CLASS"}, {warehouse, "warehouse", facility, "SYN-WH"}, {unitWarehouse, "warehouse", unit, "SYN-UNIT-WH"}} {
		var parent any
		if v.parent != "" {
			parent = v.parent
		}
		if e = db.Exec("INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,?,?,?,'Synthetic Pricing Reference',?)", v.id, facility, v.kind, parent, v.code, actor).Error; e != nil {
			t.Fatal(e)
		}
	}
	code := "SYN-" + id()
	lineage, oldID, newID := id(), id(), id()
	for _, v := range []struct {
		id, status, from string
		until            any
		revision         int
	}{{oldID, "retired", "2020-01-01", "2025-12-31", 1}, {newID, "active", "2026-01-01", nil, 2}} {
		if e = db.Exec("INSERT INTO master.catalog_entries(id,lineage_id,facility_id,kind,code,name,code_system,code_version,effective_from,effective_to,revision,version,status,created_by,reviewed_by) VALUES(?,?,?,'procedure',?,'Synthetic Clinical Reference','synthetic','v1',?,?,?,3,?,?,?)", v.id, lineage, facility, code, v.from, v.until, v.revision, v.status, actor, reviewer).Error; e != nil {
			t.Fatal(e)
		}
	}
	drugCode := "SYN-DRUG-" + id()
	drugID := id()
	if e = db.Exec("INSERT INTO pharmacy.formulary(id,lineage_id,facility_id,code,name,dosage_form,strength,base_unit,dispense_unit,conversion_factor,code_system,code_version,effective_from,revision,version,status,created_by,reviewed_by) VALUES(?,?,?,?,'Synthetic Non-drug Reference','SIMULASI','SIMULASI','UNIT','BOX','12.000000','synthetic','v1','2020-01-01',1,3,'active',?,?)", drugID, drugID, facility, drugCode, actor, reviewer).Error; e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	if _, e = masterapi.LookupPricingService(ctx, db, facility, "procedure", code, "2026-01-01"); e == nil {
		t.Fatal("standalone pricing DB handle accepted")
	}
	if _, e = pharmacyapi.LookupPricingFormulary(ctx, db, facility, drugCode, "2026-01-01"); e == nil {
		t.Fatal("standalone formulary DB handle accepted")
	}
	if _, e = masterapi.LookupSupplyWarehouse(ctx, db, facility, warehouse); e == nil {
		t.Fatal("standalone warehouse DB handle accepted")
	}
	e = db.Transaction(func(tx *gorm.DB) error {
		wh, e := masterapi.LookupSupplyWarehouse(ctx, tx, facility, warehouse)
		if e != nil {
			return e
		}
		var whSnapshot map[string]any
		if json.Unmarshal(wh, &whSnapshot) != nil || whSnapshot["id"] != warehouse || whSnapshot["kind"] != "warehouse" {
			t.Fatal("warehouse owner snapshot incorrect")
		}
		if _, e = masterapi.LookupSupplyWarehouse(ctx, tx, foreign, warehouse); !errors.Is(e, gorm.ErrRecordNotFound) {
			t.Fatal("foreign warehouse exposed")
		}
		if _, e = masterapi.LookupSupplyWarehouse(ctx, tx, facility, unit); !errors.Is(e, gorm.ErrRecordNotFound) {
			t.Fatal("unit accepted as stock warehouse")
		}
		warehouses, e := masterapi.ListSupplyWarehouses(ctx, tx, facility, 50, 0)
		if e != nil || len(warehouses) != 2 {
			t.Fatal("warehouse reference list incorrect")
		}
		if _, e = masterapi.LookupSupplyWarehouse(ctx, tx, facility, unitWarehouse); e != nil {
			t.Fatal("active unit warehouse rejected")
		}
		if e = tx.Table("master.organization_nodes").Where("id=?", warehouse).Updates(map[string]any{"active": false, "version": gorm.Expr("version+1")}).Error; e != nil {
			return e
		}
		if _, e = masterapi.LookupSupplyWarehouse(ctx, tx, facility, warehouse); !errors.Is(e, gorm.ErrRecordNotFound) {
			t.Fatal("inactive warehouse accepted")
		}
		old, e := masterapi.LookupPricingService(ctx, tx, facility, "procedure", code, "2024-06-01")
		if e != nil {
			return e
		}
		if old.ID != oldID || old.Version != 1 {
			t.Fatal("historical approved revision did not resolve")
		}
		latest, e := masterapi.LookupPricingService(ctx, tx, facility, "support", strings.ToLower(code), "2026-06-01")
		if e != nil {
			return e
		}
		if latest.ID != newID || latest.Kind != "support" || latest.Version != 2 {
			t.Fatal("typed support reference or latest revision incorrect")
		}
		var snap map[string]any
		if json.Unmarshal(latest.Snapshot, &snap) != nil || snap["effective_from"] != "2026-01-01" {
			t.Fatal("reference date snapshot is not canonical date text")
		}
		if _, e = masterapi.LookupPricingService(ctx, tx, foreign, "procedure", code, "2026-06-01"); !errors.Is(e, gorm.ErrRecordNotFound) {
			t.Fatal("foreign clinical reference exposed")
		}
		if _, e = masterapi.LookupPricingService(ctx, tx, facility, "examination", code, "2026-06-01"); !errors.Is(e, gorm.ErrRecordNotFound) {
			t.Fatal("procedure confused with examination")
		}
		r, e := masterapi.LookupPricingService(ctx, tx, facility, "room", "SYN-ROOM", "2026-06-01")
		if e != nil {
			return e
		}
		if r.ID != room {
			t.Fatal("room code treated as UUID")
		}
		c, e := masterapi.LookupPricingClass(ctx, tx, facility, class)
		if e != nil {
			return e
		}
		if c.ID != class || c.Kind != "service_class" {
			t.Fatal("class reference incorrect")
		}
		if _, e = masterapi.LookupPricingClass(ctx, tx, foreign, class); !errors.Is(e, gorm.ErrRecordNotFound) {
			t.Fatal("foreign class exposed")
		}
		d, e := pharmacyapi.LookupPricingFormulary(ctx, tx, facility, drugCode, "2026-06-01")
		if e != nil {
			return e
		}
		var ds map[string]any
		_ = json.Unmarshal(d.Snapshot, &ds)
		if d.ID != drugID || ds["conversion_factor"] != "12.000000" {
			t.Fatal("formulary reference lost exact conversion")
		}
		if _, e = pharmacyapi.LookupPricingFormulary(ctx, tx, foreign, drugCode, "2026-06-01"); !errors.Is(e, gorm.ErrRecordNotFound) {
			t.Fatal("foreign formulary reference exposed")
		}
		clinicalAt := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
		active, e := masterapi.LookupClinicalReference(ctx, tx, facility, "procedure", code, clinicalAt)
		if e != nil {
			return e
		}
		var clinical map[string]any
		_ = json.Unmarshal(active, &clinical)
		if clinical["id"] != newID {
			t.Fatal("clinical active revision did not resolve")
		}
		if _, e = masterapi.LookupClinicalReference(ctx, tx, facility, "procedure", code, time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)); !errors.Is(e, gorm.ErrRecordNotFound) {
			t.Fatal("historical retired catalog accepted for new clinical order")
		}
		prescribing, e := pharmacyapi.LookupPrescribingFormulary(ctx, tx, facility, drugCode, clinicalAt)
		if e != nil {
			return e
		}
		var rx map[string]any
		_ = json.Unmarshal(prescribing, &rx)
		if rx["conversion_factor"] != "12.000000" {
			t.Fatal("prescribing source lost exact conversion")
		}
		if e = tx.Table("pharmacy.formulary").Where("id=?", drugID).Updates(map[string]any{"status": "retired", "version": gorm.Expr("version+1")}).Error; e != nil {
			return e
		}
		if _, e = pharmacyapi.LookupPrescribingFormulary(ctx, tx, facility, drugCode, clinicalAt); !errors.Is(e, gorm.ErrRecordNotFound) {
			t.Fatal("retired drug accepted for new prescription")
		}
		if _, e = pharmacyapi.LookupPricingFormulary(ctx, tx, facility, drugCode, "2026-06-01"); e != nil {
			return e
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	patient := id()
	privateMarker := "SYNTHETIC-PRIVATE-CONTACT-EVIDENCE"
	if e = db.Exec("INSERT INTO mpi.patients(id,facility_id,mrn,name,sex,identity_status,identity_kind,verification_source,evidence_note,phone,address,created_by,updated_by) VALUES(?,?,?,'Synthetic Billing Identity','unknown','unverified','known','unknown',?,?,?, ?,?)", patient, facility, "SYN-"+patient, privateMarker, privateMarker, privateMarker, actor, actor).Error; e != nil {
		t.Fatal(e)
	}
	svc := mpi.New(db)
	if _, e = svc.SnapshotReference(ctx, db, facility, patient); e == nil {
		t.Fatal("identity snapshot accepted non-transaction handle")
	}
	e = db.Transaction(func(tx *gorm.DB) error {
		if e := svc.RecordReferenceUse(ctx, tx, facility, patient, "synthetic.revenue", id()+":revision1"); e != nil {
			return e
		}
		snapshot, e := svc.SnapshotReference(ctx, tx, facility, patient)
		if e != nil {
			return e
		}
		b, e := json.Marshal(snapshot)
		if e != nil {
			return e
		}
		if snapshot.Original.ID != patient || snapshot.Canonical.ID != patient || snapshot.Original.MRN != "SYN-"+patient {
			t.Fatal("identity snapshot lost original/canonical reference")
		}
		if strings.Contains(string(b), privateMarker) || strings.Contains(string(b), "related_people") || strings.Contains(string(b), "identifiers") {
			t.Fatal("financial projection exposed unnecessary private data")
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
}
