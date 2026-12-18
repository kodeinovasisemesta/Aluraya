package api_test

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	masterapi "aluraya/backend/internal/modules/master/api"
	peopleapi "aluraya/backend/internal/modules/people/api"
	"aluraya/backend/internal/platform/audit"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// The shift form lists, per nurse, only the unit/action pairs ValidateCareNurse
// would accept now, and each unit carries its service setting.
func TestCareStaffAuthoritiesForShiftForm(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set dedicated migrated _test TEST_DATABASE_URL")
	}
	if u, e := url.Parse(dsn); e != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("dedicated _test DB required")
	}
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal("connect test DB")
	}
	raw, _ := db.DB()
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
	fac, igd, ward, poli, nurseUser, creator, reviewer, nurse, credential := id(), id(), id(), id(), id(), id(), id(), id(), id()
	ctx := context.Background()
	now := time.Now().UTC()
	before, after := now.Add(-24*time.Hour), now.Add(24*time.Hour)
	for _, actor := range []string{creator, reviewer} {
		must(db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,'Synthetic Admin','unused','admin',?,?)`, actor, actor+"@example.test", fac, igd).Error)
	}
	must(db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,'Synthetic Nurse','unused','clinician',?,?)`, nurseUser, nurseUser+"@example.test", fac, igd).Error)
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','SYN_NS_FAC','Synthetic Facility',?)`, fac, fac, creator).Error)
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,attributes,created_by) VALUES(?,?,'unit',?,'SYN_NS_IGD','Synthetic IGD','{"service_setting":"emergency"}',?)`, igd, fac, fac, creator).Error)
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,attributes,created_by) VALUES(?,?,'unit',?,'SYN_NS_WARD','Synthetic ICU','{"service_setting":"inpatient"}',?)`, ward, fac, fac, creator).Error)
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'unit',?,'SYN_NS_POLI','Synthetic Poli',?)`, poli, fac, fac, creator).Error)
	must(db.Exec(`INSERT INTO people.staff(id,facility_id,employee_code,name,profession,user_id,created_by,updated_by) VALUES(?,?,'SYN_NS_1','Synthetic Nurse','nurse',?,?,?)`, nurse, fac, nurseUser, creator, creator).Error)
	must(db.Exec(`INSERT INTO people.credentials(id,facility_id,staff_id,document_type,number,issuer,valid_from,valid_until,status,created_by,prepared_by,submitted_by,reviewed_by,reviewed_at) VALUES(?,?,?,'synthetic','SYN_NS_STR','Synthetic issuer',?,?,'approved',?,?,?,?,now())`, credential, fac, nurse, before, after, creator, creator, creator, reviewer).Error)
	// People assignment exists on IGD and ICU, not on Poli.
	for _, unit := range []string{igd, ward} {
		must(db.Exec(`INSERT INTO people.assignments(id,facility_id,staff_id,unit_id,effective_from,effective_until,created_by,updated_by) VALUES(?,?,?,?,?,?,?,?)`, id(), fac, nurse, unit, before, after, creator, creator).Error)
	}
	privilege := func(unit, action string, from, until time.Time) {
		must(db.Exec(`INSERT INTO people.privileges(id,facility_id,staff_id,credential_id,unit_id,action_code,effective_from,effective_until,status,created_by,prepared_by,submitted_by,reviewed_by,reviewed_at) VALUES(?,?,?,?,?,?,?,?,'approved',?,?,?,?,now())`, id(), fac, nurse, credential, unit, action, from, until, creator, creator, creator, reviewer).Error)
	}
	privilege(igd, "SYN_NS_IGD_CARE", before, after)
	privilege(ward, "SYN_NS_ICU_CARE", before, after)
	privilege(poli, "SYN_NS_POLI_CARE", before, after)                           // no People assignment on Poli
	privilege(igd, "SYN_NS_OLD", now.Add(-72*time.Hour), now.Add(-48*time.Hour)) // expired

	must(db.Transaction(func(tx *gorm.DB) error {
		items, e := peopleapi.ListCareStaff(ctx, tx, fac, 100, 0)
		if e != nil {
			return e
		}
		if len(items) != 1 {
			t.Fatalf("want 1 nurse, got %d", len(items))
		}
		var got struct {
			Authorities []peopleapi.CareAuthority `json:"authorities"`
		}
		must(json.Unmarshal(items[0], &got))
		pairs := map[string]string{}
		for _, a := range got.Authorities {
			pairs[a.UnitID] = a.ActionCode
			if !a.Until.After(now) {
				t.Errorf("authority %s already ended", a.ActionCode)
			}
		}
		if len(got.Authorities) != 2 || pairs[igd] != "SYN_NS_IGD_CARE" || pairs[ward] != "SYN_NS_ICU_CARE" {
			t.Fatalf("authorities wrong: %+v", got.Authorities)
		}
		units, e := masterapi.ListClinicalReferences(ctx, tx, fac, "unit", now, 100, 0)
		if e != nil {
			return e
		}
		settings := map[string]string{}
		for _, raw := range units {
			var u struct {
				Code           string  `json:"code"`
				ServiceSetting *string `json:"service_setting"`
			}
			must(json.Unmarshal(raw, &u))
			if u.ServiceSetting != nil {
				settings[u.Code] = *u.ServiceSetting
			}
		}
		if settings["SYN_NS_IGD"] != "emergency" || settings["SYN_NS_WARD"] != "inpatient" {
			t.Fatalf("unit service settings wrong: %v", settings)
		}
		if _, ok := settings["SYN_NS_POLI"]; ok {
			t.Fatal("unit without service setting must omit the key")
		}
		return nil
	}))
}
