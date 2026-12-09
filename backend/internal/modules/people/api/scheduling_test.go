package api_test

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	peopleapi "aluraya/backend/internal/modules/people/api"
	"aluraya/backend/internal/platform/audit"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestSchedulingDoctorOwnerBoundary(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set dedicated migrated _test TEST_DATABASE_URL")
	}
	u, e := url.Parse(dsn)
	if e != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("dedicated _test DB required")
	}
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal("connect test DB")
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
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	fac, unit, doctor, creator, reviewer, assignment, credential, privilege, action := id(), id(), id(), id(), id(), id(), id(), id(), id()
	ctx := context.Background()
	start := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Second)
	end := start.Add(time.Hour)
	before := start.Add(-24 * time.Hour)
	after := end.Add(24 * time.Hour)
	for _, actor := range []string{creator, reviewer} {
		must(db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,'Synthetic Owner Boundary','unused','admin',?,?)`, actor, actor+"@example.test", fac, unit).Error)
	}
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,attributes,created_by) VALUES(?,?,'facility','SYN_OWNER_FAC','Synthetic Owner Facility','{"private":"SYN_PRIVATE_UNIT_MARKER"}',?)`, fac, fac, creator).Error)
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'unit',?,'SYN_OWNER_UNIT','Synthetic Owner Unit',?)`, unit, fac, fac, creator).Error)
	must(db.Exec(`INSERT INTO master.catalog_entries(id,lineage_id,facility_id,kind,code,name,code_system,code_version,effective_from,status,created_by,reviewed_by) VALUES(?,?,?,'procedure','SYN_OWNER_CONSULT','Synthetic Owner Consultation','urn:synthetic','test',?,'active',?,?)`, action, action, fac, before.Format("2006-01-02"), creator, reviewer).Error)
	must(db.Exec(`INSERT INTO people.staff(id,facility_id,employee_code,name,profession,created_by,updated_by) VALUES(?,?,'SYN_OWNER_DOC','Synthetic Owner Doctor','doctor',?,?)`, doctor, fac, creator, creator).Error)
	must(db.Exec(`INSERT INTO people.assignments(id,facility_id,staff_id,unit_id,effective_from,effective_until,created_by,updated_by) VALUES(?,?,?,?,?,?,?,?)`, assignment, fac, doctor, unit, before, after, creator, creator).Error)
	must(db.Exec(`INSERT INTO people.credentials(id,facility_id,staff_id,document_type,number,issuer,valid_from,valid_until,status,created_by,prepared_by,submitted_by,reviewed_by,reviewed_at) VALUES(?,?,?,'synthetic','SYN_PRIVATE_CREDENTIAL_MARKER','Synthetic issuer',?,?,'approved',?,?,?,?,now())`, credential, fac, doctor, before, after, creator, creator, creator, reviewer).Error)
	must(db.Exec(`INSERT INTO people.privileges(id,facility_id,staff_id,credential_id,unit_id,action_code,effective_from,effective_until,status,created_by,prepared_by,submitted_by,reviewed_by,reviewed_at) VALUES(?,?,?,?,?,'SYN_OWNER_CONSULT',?,?,'approved',?,?,?,?,now())`, privilege, fac, doctor, credential, unit, before, after, creator, creator, creator, reviewer).Error)
	lookup := func(tx *gorm.DB, f, d, u string) (peopleapi.SchedulingDoctor, error) {
		return peopleapi.LookupSchedulingDoctor(ctx, tx, f, d, u, "SYN_OWNER_CONSULT", start, end)
	}
	must(db.Transaction(func(tx *gorm.DB) error {
		ref, e := lookup(tx, fac, doctor, unit)
		if e != nil {
			return e
		}
		if ref.ID != doctor || ref.UnitID != unit || ref.Profession != "doctor" || ref.Version != 1 || !strings.Contains(string(ref.Snapshot), privilege) || strings.Contains(string(ref.Snapshot), "SYN_PRIVATE_") {
			t.Fatal("minimum qualified reference/snapshot failed")
		}
		if _, e = lookup(tx, id(), doctor, unit); e == nil {
			t.Fatal("foreign facility accepted")
		}
		if _, e = lookup(tx, fac, doctor, id()); e == nil {
			t.Fatal("foreign unit accepted")
		}
		if _, e = peopleapi.LookupSchedulingDoctor(ctx, tx, fac, doctor, unit, "SYN_OWNER_CONSULT", end, start); e == nil {
			t.Fatal("reversed interval accepted")
		}
		return nil
	}))
	if _, e = lookup(db, fac, doctor, unit); e == nil {
		t.Fatal("lookup accepted nontransaction DB")
	}
	if _, e = peopleapi.LookupDoctorIdentity(ctx, nil, fac, doctor); e == nil {
		t.Fatal("nil transaction accepted")
	}
	// Scheduling may include a doctor without an account. Clinical access must
	// additionally bind the current active IAM account to that exact staff row.
	must(db.Transaction(func(tx *gorm.DB) error {
		if _, e := peopleapi.ValidateClinicalDoctor(ctx, tx, fac, creator, doctor, unit, "SYN_OWNER_CONSULT", start); e == nil {
			t.Fatal("unlinked administrator acquired clinical authority")
		}
		return nil
	}))
	must(db.Exec("UPDATE people.staff SET user_id=? WHERE id=?", creator, doctor).Error)
	must(db.Transaction(func(tx *gorm.DB) error {
		snapshot, e := peopleapi.ValidateClinicalDoctor(ctx, tx, fac, creator, doctor, unit, "SYN_OWNER_CONSULT", start)
		if e != nil {
			return e
		}
		if strings.Contains(string(snapshot), "SYN_PRIVATE_") {
			t.Fatal("clinical reference leaked credential document")
		}
		if _, e = peopleapi.ValidateClinicalDoctor(ctx, tx, fac, reviewer, doctor, unit, "SYN_OWNER_CONSULT", start); e == nil {
			t.Fatal("other account acquired assigned doctor authority")
		}
		return nil
	}))
	if _, e = peopleapi.ValidateClinicalDoctor(ctx, db, fac, creator, doctor, unit, "SYN_OWNER_CONSULT", start); e == nil {
		t.Fatal("clinical authority accepted nontransaction handle")
	}
	rollback := errors.New("synthetic rollback")
	rejectChange := func(label, sql string, args ...any) {
		t.Helper()
		e := db.Transaction(func(tx *gorm.DB) error {
			if e := tx.Exec(sql, args...).Error; e != nil {
				return e
			}
			if _, e := lookup(tx, fac, doctor, unit); e == nil {
				t.Fatalf("%s still eligible", label)
			}
			return rollback
		})
		if !errors.Is(e, rollback) {
			t.Fatalf("%s fixture mutation: %v", label, e)
		}
	}
	rejectChange("credential expires mid-session", `UPDATE people.credentials SET valid_until=? WHERE id=?`, end.Add(-time.Minute), credential)
	rejectChange("privilege expires mid-session", `UPDATE people.privileges SET effective_until=? WHERE id=?`, end.Add(-time.Minute), privilege)
	rejectChange("assignment expires mid-session", `UPDATE people.assignments SET effective_until=? WHERE id=?`, end.Add(-time.Minute), assignment)
	rejectChange("inactive assignment", `UPDATE people.assignments SET active=false WHERE id=?`, assignment)
	rejectChange("revoked privilege", `UPDATE people.privileges SET status='revoked',revoked_by=?,revoked_at=now(),review_note='Synthetic administrative revocation' WHERE id=?`, reviewer, privilege)
	rejectChange("revoked credential", `UPDATE people.credentials SET status='revoked',revoked_by=?,revoked_at=now(),review_note='Synthetic administrative revocation' WHERE id=?`, reviewer, credential)
	rejectChange("inactive doctor", `UPDATE people.staff SET active=false WHERE id=?`, doctor)
	rejectChange("non-doctor profession", `UPDATE people.staff SET profession='nurse' WHERE id=?`, doctor)
	rejectChange("inactive clinic", `UPDATE master.organization_nodes SET active=false WHERE id=?`, unit)
	rejectChange("retired-only procedure", `UPDATE master.catalog_entries SET status='retired',version=version+1 WHERE id=?`, action)
	e = db.Transaction(func(tx *gorm.DB) error {
		if e := tx.Exec(`UPDATE people.assignments SET active=false WHERE id=?`, assignment).Error; e != nil {
			return e
		}
		if _, e := peopleapi.LookupDoctorIdentity(ctx, tx, fac, doctor); e != nil {
			return e
		}
		return rollback
	})
	if !errors.Is(e, rollback) {
		t.Fatal(e)
	}
}
