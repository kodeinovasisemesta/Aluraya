package frontdesk

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestSchedulingIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set migrated dedicated _test TEST_DATABASE_URL")
	}
	u, e := url.Parse(dsn)
	if e != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("dedicated _test database required")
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
	fac, unit, doctor, actor := id(), id(), id(), id()
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,'Synthetic Scheduler','synthetic-unused','admin',?,?)`, actor, actor+"@example.test", fac, unit).Error)
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','SYN_SCHEDULE_FAC','Synthetic Schedule Facility',?)`, fac, fac, actor).Error)
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'unit',?,'SYN_SCHEDULE_UNIT','Synthetic Schedule Unit',?)`, unit, fac, fac, actor).Error)
	must(db.Exec(`INSERT INTO people.staff(id,facility_id,employee_code,name,profession,created_by,updated_by) VALUES(?,?,'SYN_SCHEDULE_DOC','Synthetic Doctor','doctor',?,?)`, doctor, fac, actor, actor).Error)
	checkTx := func(tx *gorm.DB) error {
		if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
			return errors.New("actual SQL tx required")
		}
		return nil
	}
	ports := Ports{ResolveUnit: func(ctx context.Context, tx *gorm.DB, f, id string) (UnitRef, error) {
		if e := checkTx(tx); e != nil {
			return UnitRef{}, e
		}
		if !strings.EqualFold(f, fac) || id != unit {
			return UnitRef{}, errors.New("foreign unit")
		}
		return UnitRef{ID: unit, Name: "Synthetic unit", Code: "SYN_SCHEDULE_UNIT", Version: 1, Snapshot: json.RawMessage(`{}`)}, nil
	}, ResolveDoctor: func(ctx context.Context, tx *gorm.DB, f, id, u, code string, start, end time.Time) (DoctorRef, error) {
		if e := checkTx(tx); e != nil {
			return DoctorRef{}, e
		}
		if !strings.EqualFold(f, fac) || id != doctor || u != unit || code != "SYN_CONSULT" || !end.After(start) {
			return DoctorRef{}, errors.New("doctor qualifications invalid")
		}
		return DoctorRef{ID: doctor, UnitID: unit, Name: "Synthetic doctor", Profession: "doctor", ActionCode: code, Version: 1, Snapshot: json.RawMessage(`{}`)}, nil
	}, ResolveDoctorIdentity: func(ctx context.Context, tx *gorm.DB, f, id string) (DoctorRef, error) {
		if e := checkTx(tx); e != nil {
			return DoctorRef{}, e
		}
		if !strings.EqualFold(f, fac) || !strings.EqualFold(id, doctor) {
			return DoctorRef{}, errors.New("foreign doctor")
		}
		return DoctorRef{ID: doctor, Name: "Synthetic doctor", Version: 1}, nil
	}}
	s := New(db, ports)
	s.now = func() time.Time { return now }
	p := identityapi.Principal{ID: actor, FacilityID: fac, UnitID: unit, Role: "admin"}
	in := ScheduleInput{Code: "SYN_SESSION_A", Name: "Synthetic session A", UnitID: unit, DoctorStaffID: doctor, ActionCode: "SYN_CONSULT", StartsAt: now.Add(24 * time.Hour), EndsAt: now.Add(25 * time.Hour), Quota: 1}
	bad := in
	bad.UnitID = id()
	if _, e = s.CreateSchedule(ctx, p, bad, "test"); e == nil {
		t.Fatal("foreign unit accepted")
	}
	bad = in
	bad.Quota = 501
	if _, e = s.CreateSchedule(ctx, p, bad, "test"); e == nil {
		t.Fatal("invalid quota accepted")
	}
	bad = in
	bad.EndsAt = bad.StartsAt.Add(25 * time.Hour)
	if _, e = s.CreateSchedule(ctx, p, bad, "test"); e == nil {
		t.Fatal("long session accepted")
	}
	first, e := s.CreateSchedule(ctx, p, in, "test")
	must(e)
	in.Code = "SYN_SESSION_B"
	second, e := s.CreateSchedule(ctx, p, in, "test")
	must(e)
	var wg sync.WaitGroup
	results := make(chan Schedule, 2)
	errs := make(chan error, 2)
	for _, row := range []Schedule{first, second} {
		wg.Add(1)
		go func(row Schedule) {
			defer wg.Done()
			q := p
			q.FacilityID = strings.ToUpper(fac)
			v, e := s.TransitionSchedule(ctx, q, row.ID, "publish", ScheduleAction{Version: 1}, "test")
			if e == nil {
				results <- v
			} else {
				errs <- e
			}
		}(row)
	}
	wg.Wait()
	close(results)
	close(errs)
	if len(results) != 1 || len(errs) != 1 {
		t.Fatalf("overlap must have one winner, got %d successes/%d errors", len(results), len(errs))
	}
	winner := <-results
	if winner.Status != "published" || winner.Version != 2 {
		t.Fatal("publication state")
	}
	leave, e := s.CreateLeave(ctx, p, LeaveInput{DoctorStaffID: doctor, StartsAt: in.StartsAt, EndsAt: in.EndsAt, Reason: "Synthetic approved doctor unavailability"}, "test")
	must(e)
	must(db.Where("id=?", winner.ID).Take(&winner).Error)
	if winner.Status != "suspended" || winner.Version != 3 {
		t.Fatal("leave did not suspend schedule")
	}
	if _, e = s.TransitionSchedule(ctx, p, winner.ID, "publish", ScheduleAction{Version: winner.Version}, "test"); e == nil {
		t.Fatal("publication during doctor leave accepted")
	}
	_, e = s.CreateLeave(ctx, p, LeaveInput{DoctorStaffID: doctor, StartsAt: in.StartsAt, EndsAt: in.EndsAt, Reason: "Synthetic overlapping leave request"}, "test")
	if e == nil {
		t.Fatal("overlapping leaves accepted")
	}
	_, e = s.RevokeLeave(ctx, p, leave.ID, ScheduleAction{Version: 1, Reason: "Synthetic schedule availability restored"}, "test")
	must(e)
	must(db.Where("id=?", winner.ID).Take(&winner).Error)
	if winner.Status != "suspended" {
		t.Fatal("leave revocation silently republished")
	}
	winner, e = s.TransitionSchedule(ctx, p, winner.ID, "publish", ScheduleAction{Version: winner.Version}, "test")
	must(e)
	edit := in
	edit.Code = winner.Code
	edit.Version = winner.Version
	edit.StartsAt = in.StartsAt.Add(24 * time.Hour)
	edit.EndsAt = in.EndsAt.Add(24 * time.Hour)
	edit.Reason = "Synthetic shift moved following approved schedule change"
	winner, e = s.UpdateSchedule(ctx, p, winner.ID, edit, "test")
	must(e)
	if winner.Status != "suspended" || winner.Version != 5 {
		t.Fatal("published edit must suspend and preserve history")
	}
	edit.Version = 1
	if _, e = s.UpdateSchedule(ctx, p, winner.ID, edit, "test"); e == nil {
		t.Fatal("stale edit accepted")
	}
	var snapshot struct{ Snapshot json.RawMessage }
	must(db.Table("frontdesk.schedule_revisions").Select("snapshot").Where("schedule_id=? AND version=2", winner.ID).Take(&snapshot).Error)
	var old Schedule
	must(json.Unmarshal(snapshot.Snapshot, &old))
	if !old.StartsAt.Equal(in.StartsAt) || old.Status != "published" {
		t.Fatal("old schedule snapshot changed")
	}
	if e = db.Exec(`UPDATE frontdesk.schedule_revisions SET reason='tamper' WHERE schedule_id=?`, winner.ID).Error; e == nil {
		t.Fatal("runtime can mutate schedule history")
	}
	winner, e = s.TransitionSchedule(ctx, p, winner.ID, "cancel", ScheduleAction{Version: winner.Version, Reason: "Synthetic session cancelled after operator review"}, "test")
	must(e)
	if _, e = s.TransitionSchedule(ctx, p, winner.ID, "publish", ScheduleAction{Version: winner.Version}, "test"); e == nil {
		t.Fatal("cancelled schedule republished")
	}
	must(db.Transaction(func(tx *gorm.DB) error {
		if e := fdLockFacility(ctx, tx, fac); e != nil {
			return e
		}
		if e := s.scheduleAvailable(ctx, tx, winner); e == nil {
			t.Fatal("cancelled schedule available")
		}
		return nil
	}))
	if e = fdLockFacility(ctx, db, fac); e == nil {
		t.Fatal("nontransaction facility lock accepted")
	}
}
