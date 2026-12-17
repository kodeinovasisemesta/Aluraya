package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"aluraya/backend/internal/modules/identity"
	"aluraya/backend/internal/platform/audit"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestDailyDemoAccess(t *testing.T) {
	for _, cfg := range []identity.Config{
		{Environment: "production", LocalDemoPasswordOnly: true},
		{Environment: "test", LocalDemoPasswordOnly: true},
		{Environment: "development"},
	} {
		mux := http.NewServeMux()
		registerDailyDemo(mux, nil, nil, cfg)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/frontdesk/daily-demo", nil))
		if w.Code != http.StatusNotFound {
			t.Fatal("registered an unavailable demo endpoint")
		}
	}
	admin := identity.Principal{RoleCode: "admin", Role: "admin", Email: "admin.test@aluraya.local"}
	if !dailyDemoAllowed(admin) {
		t.Fatal("demo administrator must be allowed")
	}
	for _, mutate := range []func(*identity.Principal){
		func(p *identity.Principal) { p.Email = "reviewer.test@aluraya.local" },
		func(p *identity.Principal) { p.RoleCode = "custom" },
		func(p *identity.Principal) { p.Role = "viewer" },
		func(p *identity.Principal) { p.Permissions = []string{"frontdesk.schedule.write"} },
	} {
		p := admin
		mutate(&p)
		if dailyDemoAllowed(p) {
			t.Fatal("unauthorized demo preparation")
		}
	}
}

func TestDailyDemoWindowWIB(t *testing.T) {
	for _, at := range []time.Time{time.Date(2026, 12, 31, 16, 55, 0, 0, time.UTC), time.Date(2026, 12, 31, 17, 0, 0, 0, time.UTC)} {
		start, end := dailyWindow(at)
		if !start.After(at) || !start.Before(end) || end.Hour() != 0 || end.Minute() != 0 || end.Add(-time.Nanosecond).Format(time.DateOnly) != at.In(demoZone).Format(time.DateOnly) {
			t.Fatal("session must close at the next midnight in Jakarta", at, start, end)
		}
	}
}

func TestDailyDemoPreparation(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires a migrated disposable _test database")
	}
	u, err := url.Parse(dsn)
	if err != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("use a disposable _test database")
	}
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	must(err)
	pool, err := db.DB()
	must(err)
	defer pool.Close()
	// Roll back all fixtures, including the demo staff e-mail addresses.
	tx := db.Begin()
	must(tx.Error)
	defer tx.Rollback()
	id := func() string { v, e := audit.NewID(); must(e); return v }
	fac, unit, admin, reviewer, doctor, nurse := id(), id(), id(), id(), id(), id()
	actor := identity.Principal{ID: admin, FacilityID: fac, UnitID: unit, Role: "admin", RoleCode: "admin", Email: "admin.test@aluraya.local"}
	for _, a := range []struct{ id, email, role string }{
		{admin, actor.Email, "admin"}, {reviewer, reviewer + "@example.test", "admin"},
		{doctor, "dokter.test@aluraya.local", "clinician"}, {nurse, "perawat.test@aluraya.local", "clinician"},
	} {
		must(tx.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,'Synthetic daily demo','unusable',?,?,?)`, a.id, a.email, a.role, fac, unit).Error)
	}
	now := time.Now().In(demoZone)
	// Use a future day to keep publication stable during midnight CI runs.
	at := time.Date(now.Year(), now.Month(), now.Day()+1, 9, 0, 0, 0, demoZone)
	clock := func() time.Time { return at }
	before, after := now.Add(-time.Hour*48), at.Add(time.Hour*72)
	must(tx.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','DAILY_FAC','Synthetic facility',?)`, fac, fac, admin).Error)
	must(tx.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'unit',?,'DAILY_UNIT','Synthetic unit',?)`, unit, fac, fac, admin).Error)
	code := id()
	must(tx.Exec(`INSERT INTO master.catalog_entries(id,lineage_id,facility_id,kind,code,name,code_system,code_version,effective_from,status,created_by,reviewed_by)
		VALUES(?,?,?,'procedure','DEMO_CONSULT','Synthetic consultation','urn:synthetic','test',?,'active',?,?)`, code, code, fac, before.Format(time.DateOnly), admin, reviewer).Error)
	for _, s := range []struct{ user, code, profession string }{{doctor, "DEMO_DOC", "doctor"}, {nurse, "DEMO_NURSE", "nurse"}} {
		staff, credential := id(), id()
		must(tx.Exec(`INSERT INTO people.staff(id,facility_id,user_id,employee_code,name,profession,created_by,updated_by) VALUES(?,?,?,?,'Demo',?,?,?)`, staff, fac, s.user, s.code, s.profession, admin, admin).Error)
		must(tx.Exec(`INSERT INTO people.assignments(id,facility_id,staff_id,unit_id,effective_from,effective_until,created_by,updated_by) VALUES(?,?,?,?,?,?,?,?)`, id(), fac, staff, unit, before, after, admin, admin).Error)
		must(tx.Exec(`INSERT INTO people.credentials(id,facility_id,staff_id,document_type,number,issuer,valid_from,valid_until,status,created_by,prepared_by,submitted_by,reviewed_by,reviewed_at)
			VALUES(?,?,?,'synthetic',?,'Synthetic issuer',?,?,'approved',?,?,?,?,now())`, credential, fac, staff, s.code, before, after, admin, admin, admin, reviewer).Error)
		if s.user == nurse {
			// Missing privilege must also undo schedule creation and publication.
			_, err = prepareDailyDemo(context.Background(), tx, actor, clock)
			var conflict demoConflict
			if !errors.As(err, &conflict) || !strings.Contains(err.Error(), "Shift") {
				t.Fatalf("missing nurse privilege: %v", err)
			}
			var count int64
			must(tx.Table("frontdesk.schedules").Where("facility_id=?", fac).Count(&count).Error)
			if count != 0 {
				t.Fatal("a partially prepared session survived rollback")
			}
		}
		must(tx.Exec(`INSERT INTO people.privileges(id,facility_id,staff_id,credential_id,unit_id,action_code,effective_from,effective_until,status,created_by,prepared_by,submitted_by,reviewed_by,reviewed_at)
			VALUES(?,?,?,?,?,'DEMO_CONSULT',?,?,'approved',?,?,?,?,now())`, id(), fac, staff, credential, unit, before, after, admin, admin, admin, reviewer).Error)
	}
	for i, name := range []string{"DEMO Pasien Harian 01 Lain", "DEMO Pasien Harian 01", "DEMO Pasien Harian 02"} {
		must(tx.Exec(`INSERT INTO mpi.patients(id,facility_id,mrn,name,sex,identity_status,identity_kind,verification_source,created_by,updated_by)
			VALUES(?,?,?,?,'unknown','unverified','known','unknown',?,?)`, id(), fac, []string{"A001", "A002", "A003"}[i], name, admin, admin).Error)
	}
	first, err := prepareDailyDemo(context.Background(), tx, actor, clock)
	must(err)
	if first.PatientMRN != "A002" || first.ScheduleID == "" || len(first.Checks) != 10 {
		t.Fatalf("unexpected result: %+v", first)
	}
	for _, check := range first.Checks {
		if check.Ready != (check.Key == "patient" || check.Key == "schedule" || check.Key == "nurse") {
			t.Errorf("readiness was not derived from the synthetic facility: %+v", check)
		}
	}
	again, err := prepareDailyDemo(context.Background(), tx, actor, clock)
	must(err)
	if first.ScheduleID != again.ScheduleID || first.PatientMRN != again.PatientMRN {
		t.Error("replay changed the active fixture")
	}
	// A later booking must be resumed before offering an unused patient.
	booking, encounter := id(), id()
	must(tx.Exec(`INSERT INTO frontdesk.bookings(id,facility_id,schedule_id,original_patient_id,canonical_patient_id,unit_id,doctor_staff_id,service_date,
		patient_snapshot,schedule_snapshot,coverage_snapshot,referral,verification,priority,status,version,created_by,updated_by,created_at,updated_at)
		SELECT ?,s.facility_id,s.id,p.id,p.id,s.unit_id,s.doctor_staff_id,?,'{}','{}','{}','{}','{}','normal','confirmed',1,?,?,now(),now()
		FROM frontdesk.schedules s JOIN mpi.patients p USING(facility_id) WHERE s.id=? AND p.mrn='A003'`, booking, first.Date, admin, admin, first.ScheduleID).Error)
	resume, err := prepareDailyDemo(context.Background(), tx, actor, clock)
	must(err)
	if resume.BookingID != booking || resume.EncounterID != "" || resume.PatientMRN != "A003" {
		t.Errorf("expected the pending check-in: %+v", resume)
	}
	must(tx.Exec(`INSERT INTO frontdesk.encounters(id,facility_id,booking_id,schedule_id,original_patient_id,canonical_patient_id,unit_id,doctor_staff_id,service_date,
		patient_snapshot,schedule_snapshot,coverage_snapshot,referral,verification,administrative_status,clinical_status,financial_status,version,registered_by,updated_by,registered_at,updated_at)
		SELECT ?,facility_id,id,schedule_id,original_patient_id,canonical_patient_id,unit_id,doctor_staff_id,service_date,
		'{}','{}','{}','{}','{}','registered','not_documented','not_invoiced',1,?,?,now(),now() FROM frontdesk.bookings WHERE id=?`, encounter, admin, admin, booking).Error)
	must(tx.Exec("UPDATE frontdesk.bookings SET status='checked_in',encounter_id=? WHERE id=?", encounter, booking).Error)
	resume, err = prepareDailyDemo(context.Background(), tx, actor, clock)
	must(err)
	if resume.BookingID != booking || resume.EncounterID != encounter || resume.PatientMRN != "A003" {
		t.Errorf("expected the current visit: %+v", resume)
	}
	must(tx.Exec("UPDATE frontdesk.encounters SET administrative_status='completed' WHERE id=?", encounter).Error)
	resume, err = prepareDailyDemo(context.Background(), tx, actor, clock)
	must(err)
	if resume.BookingID != "" || resume.EncounterID != "" || resume.PatientMRN != "A002" {
		t.Errorf("expected the unused patient: %+v", resume)
	}
	must(tx.Exec("UPDATE frontdesk.schedules SET status='suspended' WHERE id=?", first.ScheduleID).Error)
	if _, err = prepareDailyDemo(context.Background(), tx, actor, clock); err == nil {
		t.Error("a suspension must not be undone by preparing the demo")
	}
	at = at.Add(24 * time.Hour)
	next, err := prepareDailyDemo(context.Background(), tx, actor, clock)
	must(err)
	if next.ScheduleID == first.ScheduleID || next.Date == first.Date {
		t.Error("next day reused prior session")
	}
	at = time.Date(at.Year(), at.Month(), at.Day()+1, 23, 59, 30, 0, demoZone)
	if _, err = prepareDailyDemo(context.Background(), tx, actor, clock); err == nil || !strings.Contains(err.Error(), "00.00 WIB") {
		t.Errorf("expected midnight guard, got %v", err)
	}
	for _, table := range []string{"frontdesk.schedules", "care.assignments"} {
		var n int64
		must(tx.Table(table).Where("facility_id=?", fac).Count(&n).Error)
		if n != 2 {
			t.Fatalf("%s: %d rows instead of one per day", table, n)
		}
	}
}
