package people

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"aluraya/backend/internal/modules/identity"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/modules/master"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestAttendanceInterval(t *testing.T) {
	a := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, d := range []time.Duration{0, -time.Minute, 24*time.Hour + time.Minute, time.Second} {
		if shiftInterval(a, a.Add(d)) {
			t.Fatalf("invalid shift %s", d)
		}
	}
	if !shiftInterval(a, a.Add(24*time.Hour)) || !shiftInterval(a, a.Add(time.Minute)) {
		t.Fatal("valid boundary rejected")
	}
}

func TestAttendanceIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires migrated _test PostgreSQL")
	}
	u, err := url.Parse(dsn)
	if err != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("use a temporary test database")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	must(err)
	pool, err := db.DB()
	must(err)
	t.Cleanup(func() { _ = pool.Close() })
	id := func() string { v, e := auditID(); must(e); return v }
	exec := func(sql string, args ...any) { t.Helper(); must(db.Exec(sql, args...).Error) }
	const origin = "https://example.test"
	access, err := identity.New(db, identity.Config{Environment: "test", SessionTTL: time.Hour, TrustedOrigins: []string{origin}, EncryptionKey: make([]byte, 32), RequireAdminMFA: true})
	must(err)
	mux := http.NewServeMux()
	access.RegisterRoutes(mux)
	New(db, master.New(db), identityapi.ValidateUser).RegisterRoutes(mux, access)
	type object = map[string]any
	type actor struct{ uid, token, csrf string }
	send := func(a actor, path string, body object) *httptest.ResponseRecorder {
		method := "GET"
		if body != nil {
			method = "POST"
		}
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(method, "/api/v1/"+path, bytes.NewReader(b))
		req.AddCookie(&http.Cookie{Name: "aluraya_session", Value: a.token})
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", a.csrf)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}
	call := func(a actor, path string, body object, want int) object {
		t.Helper()
		w := send(a, path, body)
		if w.Code != want {
			t.Fatalf("%s want %d got %d %s", path, want, w.Code, w.Body.String())
		}
		if want < 400 && strings.HasPrefix(path, "people/") && w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("missing no-store")
		}
		var data object
		must(json.Unmarshal(w.Body.Bytes(), &data))
		return data
	}
	user := func(fac, role string, mfa bool) actor {
		token := sha256.Sum256([]byte(id()))
		who := actor{uid: id(), token: base64.RawURLEncoding.EncodeToString(token[:])}
		exec("INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,mfa_secret) VALUES(?,?,'Synthetic HR','unused',?,?,?,'synthetic')", who.uid, who.uid+"@example.test", role, fac, id())
		exec("INSERT INTO iam.sessions(token_hash,user_id,mfa_authenticated,expires_at,created_at) VALUES(?,?,?,now()+interval '1 hour',now())", fmt.Sprintf("%x", sha256.Sum256([]byte(who.token))), who.uid, mfa)
		who.csrf = call(who, "auth/me", nil, 200)["csrf_token"].(string)
		return who
	}
	fac, unit, staff, assignment := id(), id(), id(), id()
	maker, reviewer := user(fac, "hr_maker", true), user(fac, "hr_reviewer", true)
	outsider := user(id(), "hr_reviewer", true)
	payroll := user(fac, "payroll_maker", true)
	exec("INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','FAC','Synthetic facility',?)", fac, fac, maker.uid)
	exec("INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'unit',?,'UNIT','Synthetic unit',?)", unit, fac, fac, maker.uid)
	exec("INSERT INTO people.staff(id,facility_id,employee_code,name,profession,created_by,updated_by) VALUES(?,?,'E-01','Synthetic worker','nurse',?,?)", staff, fac, maker.uid, maker.uid)
	exec("INSERT INTO people.assignments(id,facility_id,unit_id,staff_id,effective_from,effective_until,created_by,updated_by) VALUES(?,?,?,?,'2024-12-31','2025-02-25',?,?)", assignment, fac, unit, staff, maker.uid, maker.uid)
	const shifts = "people/shifts"
	const assignments = "people/attendance-assignments"
	const evidence = "Synthetic attendance proof"
	call(user(fac, "admin", true), shifts, nil, 403)
	call(user(fac, "finance_reviewer", true), shifts, nil, 403)
	call(user(fac, "hr_maker", false), assignments, nil, 403)
	call(maker, shifts+"?month=2025-14", nil, 422)
	if len(call(outsider, assignments, nil, 200)["items"].([]any)) != 0 {
		t.Fatal("assignment leak")
	}
	if len(call(maker, assignments+"?q=E-01", nil, 200)["items"].([]any)) != 1 {
		t.Fatal("missing assignment")
	}
	proof := func(v int) object {
		return object{"version": v, "reason": "Synthetic shift approval", "evidence_ref": evidence, "idempotency_key": id()}
	}
	request := func(start, end time.Time) object {
		in := proof(0)
		in["assignment_id"] = assignment
		in["starts_at"] = start
		in["ends_at"] = end
		return in
	}
	status := func(body object, want string) object {
		t.Helper()
		row := body["item"].(object)
		if row["status"] != want {
			t.Fatalf("got %v expected %s", row, want)
		}
		return row
	}
	start := time.Date(2025, 1, 1, 2, 0, 0, 0, time.FixedZone("WIB", 7*3600))
	end := start.Add(8 * time.Hour)
	input := request(start, end)
	call(payroll, shifts, input, 403)
	call(reviewer, shifts, input, 403)
	call(maker, shifts, request(start.AddDate(0, 2, 0), end.AddDate(0, 2, 0)), 409)
	created := status(call(maker, shifts, input, 201), "requested")
	shiftID := created["id"].(string)
	path := shifts + "/" + shiftID + "/"
	if call(maker, shifts, input, 200)["replayed"] != true {
		t.Fatal("request replay missing")
	}
	input["reason"] = "Another request"
	call(maker, shifts, input, 409)
	call(maker, shifts, request(start, end), 409)
	call(maker, path+"approve", proof(1), 403)
	call(outsider, path+"approve", proof(1), 404)
	call(outsider, path+"history", nil, 404)
	status(call(reviewer, path+"approve", proof(1), 201), "published")
	call(reviewer, path+"reject", proof(1), 409)
	if len(call(payroll, shifts+"?month=2025-01&status=published", nil, 200)["items"].([]any)) != 1 {
		t.Fatal("WIB month misplaced")
	}
	record := func(version int, kind string) object {
		in := proof(version)
		in["attendance_status"] = kind
		if kind == "present" {
			in["clock_in"] = start.Add(15 * time.Minute)
			in["clock_out"] = end.Add(45 * time.Minute)
		}
		return in
	}
	invalid := record(2, "absent")
	invalid["clock_in"] = start
	call(maker, path+"record", invalid, 422)
	proposed := status(call(maker, path+"record", record(2, "present"), 201), "pending")
	if proposed["paid_minutes"] != float64(465) || proposed["overtime_minutes"] != float64(45) {
		t.Fatalf("invalid minutes %v", proposed)
	}
	verify := func(ready bool, minutes, overtime int) {
		t.Helper()
		var got struct {
			Ready                        bool
			PaidMinutes, OvertimeMinutes int
		}
		must(db.Table("people.payroll_attendance").Where("facility_id=? AND shift_id=?", fac, shiftID).Take(&got).Error)
		if got.Ready != ready || got.PaidMinutes != minutes || got.OvertimeMinutes != overtime {
			t.Fatalf("unexpected projection %+v", got)
		}
	}
	verify(false, 0, 0)
	decision := proof(3)
	status(call(reviewer, path+"approve", decision, 201), "approved")
	status(call(reviewer, path+"approve", decision, 200), "approved")
	verify(true, 465, 45)
	status(call(maker, path+"record", record(4, "leave"), 201), "pending")
	verify(false, 0, 0)
	call(maker, shifts, request(end, end.Add(2*time.Hour)), 409)
	status(call(reviewer, path+"reject", proof(5), 201), "approved")
	verify(true, 465, 45)
	status(call(maker, path+"record", record(6, "absent"), 201), "pending")
	status(call(reviewer, path+"approve", proof(7), 201), "approved")
	verify(true, 0, 0)
	history := call(reviewer, path+"history", nil, 200)["items"].([]any)
	if len(history) != 8 || history[0].(object)["attendance_status"] != "absent" || history[4].(object)["attendance_status"] != "present" {
		t.Fatal("lost original value or duplicated replay")
	}
	if db.Exec("UPDATE people.shift_events SET reason='Overwritten history' WHERE shift_id=?", shiftID).Error == nil {
		t.Fatal("mutable history")
	}
	// Simultaneous requests for adjacent free hours can reserve them only once.
	responses := make(chan int, 2)
	for range 2 {
		next := request(end, end.Add(2*time.Hour))
		go func() { responses <- send(maker, shifts, next).Code }()
	}
	a, b := <-responses, <-responses
	if !(a == 201 && b == 409 || b == 201 && a == 409) {
		t.Fatalf("overlap race %d %d", a, b)
	}
	next := call(reviewer, shifts+"?status=requested", nil, 200)["items"].([]any)[0].(object)
	status(call(reviewer, shifts+"/"+next["id"].(string)+"/reject", proof(1), 201), "rejected")
	exec("INSERT INTO people.payroll_locks(facility_id,period_start) VALUES(?,'2025-01-01')", fac)
	call(maker, path+"record", record(8, "leave"), 409)
	call(maker, shifts, request(end, end.Add(time.Hour)), 409)
	if status(call(reviewer, path+"approve", decision, 200), "approved")["locked"] != true {
		t.Fatal("lock missing on replay")
	}
	if call(maker, shifts+"?id="+shiftID, nil, 200)["items"].([]any)[0].(object)["can_record"] != false {
		t.Fatal("locked visible as writable")
	}
	// A reviewer cannot approve their own roster or attendance, even when
	// the proposal came from another account. Check the whole actual interval
	// against the assignment again at both submission and approval.
	febStart := start.AddDate(0, 1, 0)
	febEnd := end.AddDate(0, 1, 0)
	feb := status(call(maker, shifts, request(febStart, febEnd), 201), "requested")
	febPath := shifts + "/" + feb["id"].(string) + "/"
	exec("UPDATE people.staff SET user_id=? WHERE id=?", reviewer.uid, staff)
	call(reviewer, febPath+"approve", proof(1), 403)
	second := user(fac, "hr_reviewer", true)
	status(call(second, febPath+"approve", proof(1), 201), "published")
	febRecord := record(2, "present")
	febRecord["clock_in"] = febStart
	febRecord["clock_out"] = febEnd.Add(time.Hour)
	exec("UPDATE people.assignments SET effective_until=? WHERE id=?", febEnd, assignment)
	call(maker, febPath+"record", febRecord, 409)
	febRecord["clock_out"] = febEnd
	status(call(maker, febPath+"record", febRecord, 201), "pending")
	call(reviewer, febPath+"approve", proof(3), 403)
	exec("UPDATE people.assignments SET effective_until=? WHERE id=?", febEnd.Add(-time.Minute), assignment)
	call(second, febPath+"approve", proof(3), 409)
	exec("UPDATE people.assignments SET effective_until=? WHERE id=?", febEnd, assignment)
	exec("UPDATE people.staff SET active=false WHERE id=?", staff)
	call(second, febPath+"approve", proof(3), 409)
	status(call(second, febPath+"reject", proof(3), 201), "published")
	call(maker, febPath+"record", record(4, "leave"), 409)
	if len(call(maker, assignments, nil, 200)["items"].([]any)) != 0 {
		t.Fatal("inactive employee listed")
	}
	verify(true, 0, 0)
	var n int64
	must(db.Table("audit.events").Where("facility_id=? AND action LIKE 'people.shift.%' AND details::text LIKE ?", fac, "%"+evidence+"%").Count(&n).Error)
	if n != 0 {
		t.Fatal("attendance evidence leaked in audit metadata")
	}
}
