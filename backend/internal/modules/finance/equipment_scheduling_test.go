package finance

import (
	"context"
	"net/url"
	"testing"
	"time"

	"aluraya/backend/internal/modules/frontdesk"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/modules/supply"
	"aluraya/backend/internal/platform/worklist"
	"gorm.io/gorm"
)

func TestEquipmentScheduling(t *testing.T) {
	f := newStockHTTP(t)
	row, _ := newEquipmentFixture(t, f, "CT")
	device := row["id"].(string)
	unit, doctor := f.id(), f.id()
	p := identityapi.Principal{ID: f.admin.uid, FacilityID: f.fac, UnitID: unit, Role: "admin"}
	f.exec("INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'unit',?,'UNIT','Synthetic unit',?)", unit, f.fac, f.fac, p.ID)
	f.exec("INSERT INTO people.staff(id,facility_id,employee_code,name,profession,created_by,updated_by) VALUES(?,?,'DOC','Synthetic Doctor','doctor',?,?)", doctor, f.fac, p.ID, p.ID)
	svc := frontdesk.New(f.db, frontdesk.Ports{
		ResolveUnit: func(ctx context.Context, tx *gorm.DB, facility, id string) (frontdesk.UnitRef, error) {
			return frontdesk.UnitRef{ID: id, Version: 1}, nil
		},
		ResolveDoctor: func(ctx context.Context, tx *gorm.DB, facility, id, u, code string, start, end time.Time) (frontdesk.DoctorRef, error) {
			return frontdesk.DoctorRef{ID: id, UnitID: u, ActionCode: code, Version: 1}, nil
		},
	})
	ctx := context.Background()
	start := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Second)
	in := frontdesk.ScheduleInput{Code: "EQUIP_A", Name: "Synthetic session", UnitID: unit, DoctorStaffID: doctor, ActionCode: "SYN_DEVICE", StartsAt: start, EndsAt: start.Add(time.Hour), Quota: 5, EquipmentID: device}
	fail := func(candidate frontdesk.ScheduleInput) {
		t.Helper()
		if _, err := svc.CreateSchedule(ctx, p, candidate, f.id()); err == nil {
			t.Fatalf("unexpected acceptance of %s", candidate.Code)
		}
	}
	bad := in
	bad.EquipmentID = f.id()
	fail(bad)
	bad = in
	bad.StartsAt, bad.EndsAt = start.AddDate(0, 0, 16), start.AddDate(0, 0, 16).Add(time.Hour)
	fail(bad)
	draft, err := svc.CreateSchedule(ctx, p, in, f.id())
	f.must(err)
	published, err := svc.TransitionSchedule(ctx, p, draft.ID, "publish", frontdesk.ScheduleAction{Version: draft.Version}, f.id())
	f.must(err)
	if published.EquipmentID == nil || *published.EquipmentID != device {
		t.Fatal("lost device")
	}
	bad = in
	bad.Code = "EQUIP_CONFLICT"
	fail(bad)
	bad = in
	bad.EquipmentID = ""
	bad.Version = published.Version
	bad.Reason = equipmentEvidence
	if _, err = svc.UpdateSchedule(ctx, p, published.ID, bad, f.id()); err == nil {
		t.Fatal("published equipment removed")
	}

	option := "frontdesk/schedule-equipment?starts_at=" + url.QueryEscape(in.StartsAt.Format(time.RFC3339)) + "&ends_at=" + url.QueryEscape(in.EndsAt.Format(time.RFC3339))
	items := func(path string) []any {
		t.Helper()
		return f.call(f.admin, path, nil, 200)["items"].([]any)
	}
	f.call(f.viewer, option, nil, 403)
	if found := items(option); len(found) != 1 || found[0].(stockJSON)["available"] != false || len(found[0].(stockJSON)) != 5 {
		t.Fatal("incorrect schedule projection")
	}
	if found := items(option + "&schedule_id=" + published.ID); len(found) != 1 || found[0].(stockJSON)["available"] != true {
		t.Fatal("session conflicts with itself")
	}
	if len(items("frontdesk/schedules?status=published")) != 1 {
		t.Fatal("active device not found")
	}
	var issue string
	f.must(f.db.Raw("SELECT diagnostics.equipment_issue(?,?,'CT',?,?,NULL)", f.fac, device, in.StartsAt, in.EndsAt).Scan(&issue).Error)
	if issue != "booked" {
		t.Fatalf("radiology overlap allowed: %q", issue)
	}
	next := in
	next.Code = "EQUIP_B"
	next.StartsAt, next.EndsAt = in.EndsAt, in.EndsAt.Add(time.Hour)
	pending, err := svc.CreateSchedule(ctx, p, next, f.id())
	f.must(err)
	var tasks worklist.List
	f.must(supply.EquipmentTasks(f.db, p, &tasks))
	if len(tasks) != 1 || tasks[0].Key != "equipment_due" || tasks[0].TargetID != device {
		t.Fatalf("missing deadline: %v", tasks)
	}
	damage := f.call(f.admin, "supply/equipment/"+device+"/damage", stockJSON{"idempotency_key": f.id(), "version": row["version"], "ticket_number": "TK-1", "reason": equipmentEvidence, "evidence_ref": "Laporan alat rusak"}, 201)["item"].(stockJSON)
	if damage["blocked_schedules"] != float64(1) {
		t.Fatalf("wrong impact: %v", damage["blocked_schedules"])
	}
	if len(items("frontdesk/schedules?status=published")) != 0 || len(items("frontdesk/schedules?equipment=blocked")) != 1 {
		t.Fatal("blocked schedule exposed for booking or hidden from desk")
	}
	detail := f.call(f.admin, "frontdesk/schedules/"+published.ID, nil, 200)["item"].(stockJSON)
	if detail["equipment_blocked"] != true || detail["equipment_location"] != "STORE" {
		t.Fatalf("wrong device status: %v", detail)
	}
	tasks = nil
	f.must(supply.EquipmentTasks(f.db, p, &tasks))
	f.must(frontdesk.DeskTasks(f.db, p, start.Format(time.DateOnly), &tasks))
	if len(tasks) != 2 || tasks[0].Key != "equipment_damaged" || tasks[1].Key != "equipment_blocked" {
		t.Fatalf("incorrect alerts: %v", tasks)
	}
	if _, err = svc.TransitionSchedule(ctx, p, pending.ID, "publish", frontdesk.ScheduleAction{Version: pending.Version}, f.id()); err == nil {
		t.Fatal("damaged device published")
	}
	if err = f.db.Exec("UPDATE frontdesk.schedules SET status='published',published_at=now() WHERE id=?", pending.ID).Error; err == nil {
		t.Fatal("database accepted damaged device")
	}
	_, err = svc.TransitionSchedule(ctx, p, published.ID, "suspend", frontdesk.ScheduleAction{Version: published.Version, Reason: equipmentEvidence}, f.id())
	f.must(err)
	if len(items("frontdesk/schedules?equipment=blocked")) != 0 {
		t.Fatal("alert after suspension")
	}
	next.Code = "CONSULT"
	next.EquipmentID = ""
	_, err = svc.CreateSchedule(ctx, p, next, f.id())
	f.must(err)
}
