package diagnostics

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	diagnosticsapi "aluraya/backend/internal/modules/diagnostics/api"
	"aluraya/backend/internal/modules/emr"
	"aluraya/backend/internal/modules/frontdesk"
	"aluraya/backend/internal/modules/identity"
	"aluraya/backend/internal/modules/mpi"
	"aluraya/backend/internal/platform/audit"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Real SQL locks, constraints, MPI reference-use and EMR task/critical recorders
// run here. Root's HTTP suite additionally exercises actual People/Revenue/
// Finance/result-publication bridges through the composed application.
func TestDiagnosticsIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires migrated dedicated _test PostgreSQL")
	}
	u, err := url.Parse(dsn)
	if err != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("dedicated _test database required")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("connect dedicated PostgreSQL")
	}
	raw, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	id := func() string { v, e := audit.NewID(); must(e); return v }
	facility, unit, actor, reviewer, outsider, staff := id(), id(), id(), id(), id(), id()
	now := time.Now().UTC().Truncate(time.Second)
	password := "Synthetic Diagnostics Test Password"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	must(err)
	for _, v := range []struct{ id, role string }{{actor, "admin"}, {reviewer, "admin"}, {outsider, "viewer"}} {
		must(db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,?, ?,?,?,?)`, v.id, v.id+"@example.test", "Synthetic Diagnostics Actor", string(hash), v.role, facility, unit).Error)
	}
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','SYN_DX_FAC','Synthetic Diagnostics Facility',?)`, facility, facility, actor).Error)
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'unit',?,'SYN_DX_UNIT','Synthetic Diagnostics Unit',?)`, unit, facility, facility, actor).Error)
	must(db.Exec(`INSERT INTO people.staff(id,facility_id,employee_code,name,profession,user_id,created_by,updated_by) VALUES(?,?,'SYN_DX_DOC','Synthetic Diagnostics Validator','doctor',?,?,?)`, staff, facility, reviewer, actor, actor).Error)
	newPatient := func(name string) mpi.Patient {
		p := mpi.Patient{ID: id(), FacilityID: facility, MRN: "SYN-" + id(), Name: name, Sex: "unknown", IdentityStatus: "unverified", IdentityKind: "known", VerificationSource: "unknown", Status: "active", Version: 1, CreatedBy: actor, UpdatedBy: actor, CreatedAt: now, UpdatedAt: now}
		must(db.Create(&p).Error)
		return p
	}
	patient, wrongPatient := newPatient("Synthetic Diagnostics Patient"), newPatient("Synthetic Different Patient")
	doctorJSON, _ := json.Marshal(frontdesk.DoctorRef{ID: staff, UserID: reviewer, Name: "Synthetic Diagnostics Validator", UnitID: unit, ActionCode: "SYN_DX_VALIDATE", Version: 1})
	schedule := frontdesk.Schedule{ID: id(), FacilityID: facility, Code: "SYN_DX_SESSION", Name: "Synthetic Diagnostics Session", UnitID: unit, DoctorStaffID: staff, ActionCode: "SYN_DX_VALIDATE", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour), Quota: 20, Status: "published", PublishedAt: &now, Version: 1, UnitSnapshot: json.RawMessage(`{}`), DoctorSnapshot: doctorJSON, CreatedBy: actor, UpdatedBy: actor, CreatedAt: now, UpdatedAt: now}
	must(db.Create(&schedule).Error)
	scheduleJSON, _ := json.Marshal(schedule)
	booking := frontdesk.Booking{ID: id(), FacilityID: facility, ScheduleID: schedule.ID, OriginalPatientID: patient.ID, CanonicalPatientID: patient.ID, UnitID: unit, DoctorStaffID: staff, ServiceDate: now.Format("2006-01-02"), PatientSnapshot: json.RawMessage(`{}`), ScheduleSnapshot: scheduleJSON, CoverageSnapshot: json.RawMessage(`{}`), Priority: "normal", Status: "booked", Version: 1, CreatedBy: actor, UpdatedBy: actor, CreatedAt: now, UpdatedAt: now}
	must(db.Create(&booking).Error)
	encounter := frontdesk.Encounter{ID: id(), FacilityID: facility, BookingID: booking.ID, ScheduleID: schedule.ID, OriginalPatientID: patient.ID, CanonicalPatientID: patient.ID, UnitID: unit, DoctorStaffID: staff, ServiceDate: booking.ServiceDate, PatientSnapshot: json.RawMessage(`{}`), ScheduleSnapshot: scheduleJSON, CoverageSnapshot: json.RawMessage(`{}`), AdministrativeStatus: "registered", ClinicalStatus: "not_documented", FinancialStatus: "not_invoiced", Version: 1, RegisteredBy: actor, UpdatedBy: actor, RegisteredAt: now, UpdatedAt: now}
	must(db.Create(&encounter).Error)
	must(db.Model(&booking).Updates(map[string]any{"status": "checked_in", "encounter_id": encounter.ID, "version": 2}).Error)
	newOrder := func(kind string) emr.Order {
		o := emr.Order{ID: id(), FacilityID: facility, EncounterID: encounter.ID, OriginalPatientID: patient.ID, CanonicalPatientID: patient.ID, PatientSnapshot: json.RawMessage(`{}`), DoctorSnapshot: doctorJSON, Kind: kind, Code: "SYN_DX_EXAM", Priority: "routine", Instructions: "Synthetic diagnostic examination only", Quantity: "1.0000", RequestedAt: now, SourceSnapshot: json.RawMessage(`{"code":"SYN_DX_EXAM","version":1}`), AllergySnapshot: json.RawMessage(`{}`), Status: "submitted", Version: 1, CreatedBy: actor, UpdatedBy: actor, SubmittedAt: &now, CreatedAt: now, UpdatedAt: now}
		must(db.Create(&o).Error)
		must(db.Create(&emr.Task{ID: id(), FacilityID: facility, EncounterID: encounter.ID, OrderID: o.ID, Kind: kind, Status: "pending", Version: 1, CreatedAt: now, UpdatedAt: now}).Error)
		return o
	}
	mpiSvc := mpi.New(db)
	emrSvc := emr.New(db, emr.Ports{MPIReferences: mpiSvc})
	actualTx := func(tx *gorm.DB) bool {
		if tx == nil || tx.Statement == nil {
			return false
		}
		_, ok := tx.Statement.ConnPool.(gorm.TxCommitter)
		return ok
	}
	var qualified atomic.Bool
	qualified.Store(true)
	lookupOrder := func(ctx context.Context, tx *gorm.DB, f, orderID string) (json.RawMessage, error) {
		if !actualTx(tx) || f != facility {
			return nil, errors.New("owner order requires same-facility transaction")
		}
		var order emr.Order
		if e := tx.Where("facility_id=? AND id=?", f, orderID).Take(&order).Error; e != nil {
			return nil, e
		}
		var task emr.Task
		if e := tx.Where("facility_id=? AND order_id=?", f, orderID).Take(&task).Error; e != nil {
			return nil, e
		}
		return json.Marshal(map[string]any{"id": order.ID, "encounter_id": order.EncounterID, "original_patient_id": order.OriginalPatientID, "canonical_patient_id": order.CanonicalPatientID, "kind": order.Kind, "code": order.Code, "quantity": order.Quantity, "status": order.Status, "version": order.Version, "encounter_version": 1, "administrative_status": "registered", "task": map[string]any{"id": task.ID, "status": task.Status, "version": task.Version}})
	}
	portEffect := func(ctx context.Context, tx *gorm.DB, f, a, kind, obj string) (json.RawMessage, error) {
		if !actualTx(tx) || f != facility {
			return nil, errors.New("bridge escaped caller transaction")
		}
		if e := audit.Record(ctx, tx, audit.Event{ActorID: &a, FacilityID: &f, Action: kind, ObjectType: "synthetic_diagnostic_bridge", ObjectID: obj, Outcome: "success"}); e != nil {
			return nil, e
		}
		if kind == "synthetic.diagnostics.charged" {
			return json.Marshal(map[string]any{"charge_id": obj, "status": "recorded"})
		}
		return json.Marshal(map[string]any{"id": obj, "status": "recorded"})
	}
	ports := Ports{LookupOrder: lookupOrder, MPIResolver: mpiSvc, MPIReferences: mpiSvc, MPIIdentitySnapshots: mpiSvc, Tasks: emrSvc, Critical: emrSvc,
		ResolveCatalog: func(_ context.Context, tx *gorm.DB, f, kind, code string, _ time.Time) (json.RawMessage, error) {
			if !actualTx(tx) || f != facility || !strings.HasPrefix(code, "SYN_DX_") && code != unit {
				return nil, errors.New("unapproved reference")
			}
			return json.Marshal(map[string]any{"id": unit, "kind": kind, "code": code, "name": "Synthetic Diagnostic Reference", "version": 1})
		},
		AuthorizeValidator: func(_ context.Context, tx *gorm.DB, f, a, s, u, action string, _ time.Time) (json.RawMessage, error) {
			if !actualTx(tx) || f != facility || a != reviewer || s != staff || u != unit || action != "SYN_DX_VALIDATE" || !qualified.Load() {
				return nil, errors.New("validator authority revoked or mismatched")
			}
			return json.Marshal(map[string]any{"id": staff, "user_id": reviewer, "name": "Synthetic Validator", "privilege_version": 1})
		},
		AuthorizeViewer: func(_ context.Context, tx *gorm.DB, f, a, e string) error {
			if !actualTx(tx) || f != facility || a != reviewer || e != encounter.ID {
				return errors.New("clinical viewer denied")
			}
			return nil
		},
		ResultPublisher: func(ctx context.Context, tx *gorm.DB, f string, p diagnosticsapi.ResultPublication, a, req string) (json.RawMessage, error) {
			if p.OriginalPatientID != patient.ID || p.EncounterID != encounter.ID || p.Revision < 1 || len(p.SHA256) != 64 {
				return nil, errors.New("invalid publication source")
			}
			return portEffect(ctx, tx, f, a, "synthetic.diagnostics.published", p.ResultID)
		},
		CaptureCharge: func(ctx context.Context, tx *gorm.DB, f string, in diagnosticsapi.ChargeInput, a, req string) (json.RawMessage, error) {
			if in.PatientID != patient.ID || in.Code != "SYN_DX_EXAM" || in.Quantity != "1.0000" || in.TariffID == "" || in.OccurredAt.IsZero() {
				return nil, errors.New("invalid performed charge source")
			}
			return portEffect(ctx, tx, f, a, "synthetic.diagnostics.charged", in.CaseID)
		},
	}
	svc := New(db, ports)
	svc.now = func() time.Time { return now }
	access, err := identity.New(db, identity.Config{Environment: "development", SessionTTL: time.Hour, TrustedOrigins: []string{"http://localhost:3000"}, EncryptionKey: bytes.Repeat([]byte{21}, 32), RequireAdminMFA: false})
	must(err)
	mux := http.NewServeMux()
	access.RegisterRoutes(mux)
	svc.RegisterRoutes(mux, access)
	type session struct {
		cookie *http.Cookie
		csrf   string
	}
	call := func(method, path string, body any, s *session) *httptest.ResponseRecorder {
		var raw []byte
		if body != nil {
			raw, _ = json.Marshal(body)
		}
		prefix := "/api/v1/diagnostics/"
		if strings.HasPrefix(path, "auth/") {
			prefix = "/api/v1/"
		}
		r := httptest.NewRequest(method, prefix+path, bytes.NewReader(raw))
		r.RemoteAddr = "[fd09:" + actor[:4] + "::1]:1234"
		r.Header.Set("Origin", "http://localhost:3000")
		r.Header.Set("Content-Type", "application/json")
		if s != nil {
			r.AddCookie(s.cookie)
			r.Header.Set("X-CSRF-Token", s.csrf)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	object := func(w *httptest.ResponseRecorder, status int) map[string]any {
		t.Helper()
		if w.Code != status {
			t.Fatalf("expected HTTP%d got%d: %s", status, w.Code, w.Body.String())
		}
		var v map[string]any
		must(json.Unmarshal(w.Body.Bytes(), &v))
		return v
	}
	item := func(w *httptest.ResponseRecorder, status int) map[string]any {
		t.Helper()
		return object(w, status)["item"].(map[string]any)
	}
	login := func(actor string) *session {
		w := call("POST", "auth/login", map[string]any{"email": actor + "@example.test", "password": password}, nil)
		v := object(w, 200)
		return &session{w.Result().Cookies()[0], v["csrf_token"].(string)}
	}
	a, b, v := login(actor), login(reviewer), login(outsider)
	mutation := func(extra map[string]any) map[string]any {
		in := map[string]any{"idempotency_key": id(), "patient_id": patient.ID, "patient_version": 1, "encounter_version": 1, "identity_confirmed": true}
		for k, v := range extra {
			in[k] = v
		}
		return in
	}
	caseItem := func(caseID string) map[string]any { t.Helper(); return item(call("GET", "cases/"+caseID, nil, a), 200) }
	caseMutation := func(caseID string, extra map[string]any) map[string]any {
		in := mutation(map[string]any{"version": caseItem(caseID)["version"]})
		for k, v := range extra {
			in[k] = v
		}
		return in
	}
	const reason = "Synthetic diagnostic verification without actual patient service"
	const evidence = "SYN_PRIVATE_DIAGNOSTIC_EVIDENCE"
	profile := func(kind string) map[string]any {
		in := map[string]any{"idempotency_key": id(), "code": "SYN_DX_" + id(), "name": "Synthetic Diagnostic Profile", "kind": kind, "examination_code": "SYN_DX_EXAM", "unit_id": unit, "validation_action_code": "SYN_DX_VALIDATE", "specimen_type": "SYN_SAMPLE", "method": "SYN_MANUAL", "result_unit": "SYN_UNIT", "reference_range": "SYNTHETIC_NOT_CLINICAL"}
		if kind == "radiology" {
			in["specimen_type"] = ""
		}
		p := item(call("POST", "profiles", in, a), 201)
		p = item(call("POST", "profiles/"+p["id"].(string)+"/submit", map[string]any{"idempotency_key": id(), "version": p["version"]}, a), 201)
		object(call("POST", "profiles/"+p["id"].(string)+"/approve", map[string]any{"idempotency_key": id(), "version": p["version"]}, a), 403)
		return item(call("POST", "profiles/"+p["id"].(string)+"/approve", map[string]any{"idempotency_key": id(), "version": p["version"]}, b), 201)
	}
	labProfile, radioProfile := profile("lab"), profile("radiology")
	accept := func(order emr.Order, p map[string]any) map[string]any {
		t.Helper()
		return item(call("POST", "cases", mutation(map[string]any{"order_id": order.ID, "profile_id": p["id"]}), a), 201)
	}
	newCase := func(kind string) map[string]any {
		p := labProfile
		if kind == "radiology" {
			p = radioProfile
		}
		return accept(newOrder(kind), p)
	}
	collect := func(c map[string]any) map[string]any {
		t.Helper()
		cid := c["id"].(string)
		return item(call("POST", "cases/"+cid+"/specimens", caseMutation(cid, map[string]any{"specimen_type": "SYN_SAMPLE", "evidence_ref": evidence, "collected_at": now}), a), 201)
	}
	receive := func(c, s map[string]any) map[string]any {
		t.Helper()
		return item(call("POST", "specimens/"+s["id"].(string)+"/receive", mutation(map[string]any{"version": s["version"], "scanned_barcode": s["barcode"], "reason": reason, "evidence_ref": evidence, "occurred_at": now}), a), 201)
	}
	perform := func(c map[string]any) {
		t.Helper()
		cid := c["id"].(string)
		if c["kind"] == "lab" {
			receive(c, collect(c))
		}
		item(call("POST", "cases/"+cid+"/start", caseMutation(cid, map[string]any{"scanned_barcode": c["barcode"], "reason": reason, "evidence_ref": evidence}), a), 201)
		item(call("POST", "cases/"+cid+"/perform", caseMutation(cid, map[string]any{"performed_at": now, "reason": reason, "evidence_ref": evidence}), a), 201)
	}
	resultBody := func(c map[string]any, extra map[string]any) map[string]any {
		in := caseMutation(c["id"].(string), map[string]any{"method": "SYN_MANUAL", "unit": "SYN_UNIT", "reference_range": "SYNTHETIC_NOT_CLINICAL", "value": "12.3400", "interpretation": "Synthetic test only", "report": "Synthetic diagnostic report without actual clinical meaning", "source": "manual", "observed_at": now, "critical": true, "critical_summary": "SYN_PRIVATE_CRITICAL_SUMMARY"})
		for k, v := range extra {
			in[k] = v
		}
		return in
	}
	draft := func(c map[string]any, extra map[string]any) map[string]any {
		t.Helper()
		return item(call("POST", "cases/"+c["id"].(string)+"/results", resultBody(c, extra), a), 201)
	}
	validate := func(r map[string]any) map[string]any {
		t.Helper()
		return item(call("POST", "results/"+r["id"].(string)+"/validate", mutation(map[string]any{"version": r["version"], "reason": reason, "evidence_ref": evidence}), b), 201)
	}
	releaseBody := func(r map[string]any) map[string]any {
		return mutation(map[string]any{"version": r["version"], "validator_staff_id": staff, "tariff_id": id(), "reason": reason, "evidence_ref": evidence})
	}
	effectCount := func(action string) int64 {
		t.Helper()
		var n int64
		must(db.Table("audit.events").Where("facility_id=? AND action=?", facility, action).Count(&n).Error)
		return n
	}
	counts := func() []int64 {
		t.Helper()
		out := []int64{}
		for _, table := range []string{"diagnostics.cases", "diagnostics.specimens", "diagnostics.results", "diagnostics.history", "diagnostics.requests", "diagnostics.communications", "emr.task_receipts", "emr.critical_results", "mpi.reference_uses", "audit.events", "platform.outbox_events"} {
			var n int64
			q := db.Table(table).Where("facility_id=?", facility)
			// Authentication authorizes the endpoint outside the clinical
			// transaction; that security audit correctly survives a failure.
			if table == "audit.events" {
				q = q.Where("action<>'access.authorized'")
			}
			must(q.Count(&n).Error)
			out = append(out, n)
		}
		return out
	}

	t.Run("permissions profile immutability acceptance concurrency and context", func(t *testing.T) {
		object(call("GET", "cases", nil, nil), 401)
		object(call("GET", "cases", nil, v), 403)
		object(call("GET", "case-counts", nil, v), 403)
		object(call("GET", "case-counts?kind=x", nil, a), 422)
		acceptedLab := func() float64 {
			t.Helper()
			return object(call("GET", "case-counts?kind=lab", nil, a), 200)["counts"].(map[string]any)["accepted"].(float64)
		}
		labBefore := acceptedLab()
		if e := db.Exec("UPDATE diagnostics.profiles SET name='tamper',version=version+1 WHERE id=?", labProfile["id"]).Error; e == nil {
			t.Fatal("active profile content rewritten")
		}
		o := newOrder("lab")
		in := mutation(map[string]any{"order_id": o.ID, "profile_id": labProfile["id"], "patient_id": wrongPatient.ID})
		object(call("POST", "cases", in, a), 409)
		in["idempotency_key"] = id()
		in["patient_id"] = patient.ID
		in["patient_version"] = 999
		object(call("POST", "cases", in, a), 409)
		var wg sync.WaitGroup
		out := make(chan *httptest.ResponseRecorder, 5)
		for range 5 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				out <- call("POST", "cases", mutation(map[string]any{"order_id": o.ID, "profile_id": labProfile["id"]}), a)
			}()
		}
		wg.Wait()
		close(out)
		winners := 0
		for w := range out {
			if w.Code == 201 {
				winners++
			} else {
				object(w, 409)
			}
		}
		if winners != 1 {
			t.Fatalf("acceptance had%d winners", winners)
		}
		if got := acceptedLab(); got != labBefore+1 {
			t.Fatalf("stage tab count (D2): before %v after %v", labBefore, got)
		}
		c := newCase("lab")
		cid := c["id"].(string)
		if w := call("GET", "cases/"+cid+"/label", nil, a); w.Code != 200 || !strings.Contains(w.Body.String(), "<svg") || !strings.Contains(w.Header().Get("Content-Type"), "image/svg+xml") {
			t.Fatal("protected barcode label missing")
		}
		bad := caseMutation(cid, map[string]any{"patient_id": wrongPatient.ID, "specimen_type": "SYN_SAMPLE", "collected_at": now, "evidence_ref": evidence})
		object(call("POST", "cases/"+cid+"/specimens", bad, a), 409)
	})

	t.Run("specimen mismatch persists block independent reconciliation and recollect", func(t *testing.T) {
		c := newCase("lab")
		cid := c["id"].(string)
		s := collect(c)
		wrong := mutation(map[string]any{"version": s["version"], "scanned_barcode": "WRONG_SCANNED_LABEL", "occurred_at": now, "reason": reason, "evidence_ref": evidence})
		mismatch := object(call("POST", "specimens/"+s["id"].(string)+"/receive", wrong, a), 201)
		if mismatch["blocked"] != true || caseItem(cid)["blocked"] != true {
			t.Fatal("mismatch evidence rolled back or did not block case")
		}
		s = mismatch["item"].(map[string]any)
		object(call("POST", "cases/"+cid+"/start", caseMutation(cid, map[string]any{"scanned_barcode": c["barcode"], "reason": reason, "evidence_ref": evidence}), a), 409)
		resolve := caseMutation(cid, map[string]any{"reason": reason, "evidence_ref": evidence})
		object(call("POST", "cases/"+cid+"/resolve-mismatch", resolve, a), 403)
		resolve["idempotency_key"] = id()
		item(call("POST", "cases/"+cid+"/resolve-mismatch", resolve, b), 201)
		s = receive(c, s)
		s = item(call("POST", "specimens/"+s["id"].(string)+"/reject", mutation(map[string]any{"version": s["version"], "scanned_barcode": s["barcode"], "occurred_at": now, "reason": reason, "evidence_ref": evidence}), a), 201)
		object(call("POST", "cases/"+cid+"/start", caseMutation(cid, map[string]any{"scanned_barcode": c["barcode"], "reason": reason, "evidence_ref": evidence}), a), 409)
		recollected := item(call("POST", "specimens/"+s["id"].(string)+"/recollect", mutation(map[string]any{"version": s["version"], "scanned_barcode": s["barcode"], "occurred_at": now, "reason": reason, "evidence_ref": evidence}), b), 201)
		if recollected["id"] == s["id"] || recollected["barcode"] == s["barcode"] {
			t.Fatal("recollection reused rejected identity")
		}
		receive(c, recollected)
		var original Specimen
		must(db.Where("id=?", s["id"]).Take(&original).Error)
		if original.Status != "recollected" && original.Status != "rejected" {
			t.Fatal("recollection erased original rejection")
		}
		if e := db.Exec("UPDATE diagnostics.cases SET original_patient_id=?,version=version+1 WHERE id=?", wrongPatient.ID, cid).Error; e == nil {
			t.Fatal("case patient reassigned")
		}
	})

	t.Run("radiology overlap manual reference unavailable viewer and completion", func(t *testing.T) {
		c, other := newCase("radiology"), newCase("radiology")
		cid := c["id"].(string)
		scheduleBody := func(cid string) map[string]any {
			return caseMutation(cid, map[string]any{"modality": "SYN_CT", "starts_at": now.Add(-time.Hour), "ends_at": now.Add(-time.Minute), "reason": reason, "evidence_ref": evidence})
		}
		options := "/equipment?starts_at=" + now.Format(time.RFC3339) + "&ends_at=" + now.Add(time.Hour).Format(time.RFC3339)
		object(call("GET", "cases/"+cid+options, nil, v), 403)
		object(call("GET", "cases/"+cid+"/equipment", nil, a), 422)
		object(call("GET", "cases/"+newCase("lab")["id"].(string)+options, nil, a), 403)
		got := object(call("GET", "cases/"+cid+options, nil, a), 200)
		if len(got["items"].([]any)) != 0 {
			t.Fatal("empty facility returned equipment belonging to another facility")
		}
		invalid := scheduleBody(cid)
		invalid["equipment_id"] = "bad"
		object(call("POST", "cases/"+cid+"/schedule", invalid, a), 422)
		unknown := scheduleBody(cid)
		unknown["equipment_id"] = id()
		object(call("POST", "cases/"+cid+"/schedule", unknown, a), 409)
		initial := object(call("POST", "cases/"+cid+"/schedule", scheduleBody(cid), a), 201)["study"].(map[string]any)
		object(call("POST", "cases/"+other["id"].(string)+"/schedule", scheduleBody(other["id"].(string)), a), 409)
		change := scheduleBody(cid)
		change["starts_at"] = now.Add(-70 * time.Minute)
		change["study_version"] = 2
		object(call("POST", "cases/"+cid+"/schedule", change, a), 409)
		change["idempotency_key"] = id()
		change["study_version"] = initial["version"]
		next := object(call("POST", "cases/"+cid+"/schedule", change, a), 201)["study"].(map[string]any)
		if next["id"] != initial["id"] || next["version"] != float64(2) || next["starts_at"] == initial["starts_at"] {
			t.Fatal("rescheduling did not preserve study identity and update version")
		}
		object(call("POST", "cases/"+cid+"/schedule", change, a), 200)
		var historyCount int64
		must(db.Table("diagnostics.history").Where("case_id=? AND action='study_rescheduled'", cid).Count(&historyCount).Error)
		if historyCount != 1 {
			t.Fatal("rescheduled history not recorded exactly once")
		}
		item(call("POST", "cases/"+cid+"/study", caseMutation(cid, map[string]any{"status": "unavailable", "study_instance_uid": "", "archive_code": "", "reason": reason, "evidence_ref": evidence}), a), 201)
		afterReference := scheduleBody(cid)
		afterReference["study_version"] = 3
		object(call("POST", "cases/"+cid+"/schedule", afterReference, a), 409)
		object(call("GET", "cases/"+cid+"/viewer", nil, a), 403)
		object(call("GET", "cases/"+cid+"/viewer", nil, b), 503)
		object(call("POST", "cases/"+cid+"/study", caseMutation(cid, map[string]any{"status": "manual_reference", "study_instance_uid": "https://unsafe.example.test/", "archive_code": "SYN_ARCHIVE", "reason": reason, "evidence_ref": evidence}), a), 422)
		item(call("POST", "cases/"+cid+"/study", caseMutation(cid, map[string]any{"status": "manual_reference", "study_instance_uid": "1.2.840.10008.999.1", "archive_code": "SYN_ARCHIVE", "reason": reason, "evidence_ref": evidence}), a), 201)
		perform(c)
		r := validate(draft(c, nil))
		item(call("POST", "results/"+r["id"].(string)+"/release", releaseBody(r), b), 201)
	})

	t.Run("registered equipment, reservation and replacement after damage", func(t *testing.T) {
		device, backup := radiologyEquipment(t, db, facility)
		c, other := newCase("radiology"), newCase("radiology")
		cid, otherID := c["id"].(string), other["id"].(string)
		scheduleBody := func(cid string) map[string]any {
			return caseMutation(cid, map[string]any{"equipment_id": device, "starts_at": now.Add(-time.Minute), "ends_at": now.Add(time.Hour), "reason": reason, "evidence_ref": evidence})
		}
		startBody := func(cid string, c map[string]any) map[string]any {
			return caseMutation(cid, map[string]any{"scanned_barcode": c["barcode"], "reason": reason, "evidence_ref": evidence})
		}
		getIssue := func(cid string) any {
			opts := object(call("GET", "cases/"+cid+"/equipment?starts_at="+now.Format(time.RFC3339)+"&ends_at="+now.Add(time.Hour).Format(time.RFC3339), nil, a), 200)
			devices := opts["items"].([]any)
			if len(devices) != 2 || devices[1].(map[string]any)["id"] != backup || devices[1].(map[string]any)["issue"] != "" {
				t.Fatalf("independent scanner of the same modality must remain free: %v", devices)
			}
			dev := devices[0].(map[string]any)
			if len(dev) != 6 || dev["id"] != device || dev["modality"] != "CT" || dev["code"] != "FA01" {
				t.Fatal(dev)
			}
			return dev["issue"]
		}
		if got := getIssue(cid); got != "" {
			t.Fatal(got)
		}
		noDevice := scheduleBody(cid)
		delete(noDevice, "equipment_id")
		noDevice["modality"] = "other"
		object(call("POST", "cases/"+cid+"/schedule", noDevice, a), 409)
		wrong := scheduleBody(cid)
		wrong["modality"] = "MR"
		object(call("POST", "cases/"+cid+"/schedule", wrong, a), 409)
		future := scheduleBody(cid)
		future["starts_at"] = now.Add(time.Minute)
		study := object(call("POST", "cases/"+cid+"/schedule", future, a), 201)["study"].(map[string]any)
		if study["equipment_id"] != device || study["equipment_code"] != "FA01" || study["modality"] != "CT" {
			t.Fatal(study)
		}
		object(call("POST", "cases/"+cid+"/start", startBody(cid, c), a), 409)
		object(call("POST", "cases/"+cid+"/study", caseMutation(cid, map[string]any{"status": "unavailable", "reason": reason, "evidence_ref": evidence}), a), 409)
		change := scheduleBody(cid)
		change["study_version"] = study["version"]
		object(call("POST", "cases/"+cid+"/schedule", change, a), 201)
		if got := getIssue(otherID); got != "booked" {
			t.Fatal(got)
		}
		var canBook bool
		must(db.Raw("SELECT frontdesk.equipment_schedulable(?,?,?,?,NULL)", facility, device, now, now.Add(time.Hour)).Scan(&canBook).Error)
		if canBook {
			t.Fatal("front desk must honor a radiology reservation")
		}
		object(call("POST", "cases/"+otherID+"/schedule", scheduleBody(otherID), a), 409)
		adjacent := scheduleBody(otherID)
		adjacent["starts_at"] = now.Add(-time.Hour)
		adjacent["ends_at"] = now.Add(-time.Minute)
		object(call("POST", "cases/"+otherID+"/schedule", adjacent, a), 201)
		object(call("POST", "cases/"+cid+"/start", startBody(cid, c), a), 201)
		object(call("POST", "cases/"+cid+"/study", caseMutation(cid, map[string]any{"status": "unavailable", "reason": reason, "evidence_ref": evidence}), a), 201)
		object(call("POST", "cases/"+cid+"/perform", caseMutation(cid, map[string]any{"performed_at": now, "reason": reason, "evidence_ref": evidence}), a), 201)
		must(db.Exec("INSERT INTO supply.equipment_events(equipment_id,facility_id,version,action,actor_id,reason,evidence_ref,ticket_number) VALUES (?,?,3,'damage',?,?,?,'SYN-TKT')", device, facility, actor, reason, evidence).Error)
		if got := getIssue(otherID); got != "unavailable" {
			t.Fatal(got)
		}
		detail := object(call("GET", "cases/"+otherID, nil, a), 200)
		if got := detail["study"].(map[string]any)["equipment_issue"]; got != "unavailable" {
			t.Fatal(got)
		}
		object(call("POST", "cases/"+otherID+"/start", startBody(otherID, other), a), 409)
		replacement := scheduleBody(otherID)
		replacement["equipment_id"], replacement["study_version"] = backup, 1
		object(call("POST", "cases/"+otherID+"/schedule", replacement, a), 201)
		object(call("POST", "cases/"+otherID+"/start", startBody(otherID, other), a), 201)
	})

	t.Run("validated final immutable current authority critical and amendment no recharge", func(t *testing.T) {
		c := newCase("lab")
		cid := c["id"].(string)
		perform(c)
		r := draft(c, nil)
		object(call("POST", "results/"+r["id"].(string)+"/release", releaseBody(r), b), 409)
		object(call("POST", "results/"+r["id"].(string)+"/prints", nil, b), 409) // draft is not a report (B4)
		object(call("POST", "results/"+r["id"].(string)+"/validate", mutation(map[string]any{"version": r["version"], "reason": reason, "evidence_ref": evidence}), a), 403)
		r = validate(r)
		body := releaseBody(r)
		object(call("POST", "results/"+r["id"].(string)+"/release", body, a), 403)
		qualified.Store(false)
		object(call("POST", "results/"+r["id"].(string)+"/release", body, b), 403)
		qualified.Store(true)
		before := effectCount("synthetic.diagnostics.charged")
		final := item(call("POST", "results/"+r["id"].(string)+"/release", body, b), 201)
		if final["status"] != "released" || len(final["sha256"].(string)) != 64 {
			t.Fatal("release evidence missing")
		}
		canonical, err := json.Marshal(final["content"])
		must(err)
		digest := sha256.Sum256(canonical)
		if final["sha256"] != hex.EncodeToString(digest[:]) {
			t.Fatal("stored final hash does not reproduce from canonical result content")
		}
		if effectCount("synthetic.diagnostics.charged") != before+1 {
			t.Fatal("first release missing exact charge")
		}
		item(call("POST", "results/"+r["id"].(string)+"/release", body, b), 200)
		if printed := object(call("POST", "results/"+r["id"].(string)+"/prints", nil, b), 201); printed["sequence"] != float64(1) || printed["reprint"] != false {
			t.Fatalf("first result print: %v", printed)
		}
		if printed := object(call("POST", "results/"+r["id"].(string)+"/prints", nil, a), 201); printed["sequence"] != float64(2) || printed["reprint"] != true {
			t.Fatalf("result reprint: %v", printed)
		}
		qualified.Store(false)
		object(call("POST", "results/"+r["id"].(string)+"/release", body, b), 403)
		qualified.Store(true)
		var task emr.Task
		must(db.Where("order_id=?", c["order_id"]).Take(&task).Error)
		if task.Status != "completed" {
			t.Fatal("released result did not complete source task")
		}
		var critical emr.CriticalResult
		must(db.Where("order_id=?", c["order_id"]).Take(&critical).Error)
		if critical.Status != "received" || critical.AcknowledgedAt != nil {
			t.Fatal("critical publication falsely acknowledged")
		}
		communication := caseMutation(cid, map[string]any{"result_id": r["id"], "receiver_name": "Synthetic Receiver", "receiver_role": "SYN_DOCTOR", "channel": "phone", "occurred_at": now, "read_back": true, "reason": reason, "evidence_ref": evidence})
		item(call("POST", "cases/"+cid+"/communications", communication, a), 201)
		must(db.Where("id=?", critical.ID).Take(&critical).Error)
		if critical.Status != "received" {
			t.Fatal("manual communication impersonated physician acknowledgement")
		}
		item(call("POST", "cases/"+cid+"/escalate", caseMutation(cid, map[string]any{"result_id": r["id"], "reason": reason, "evidence_ref": evidence}), a), 201)
		if e := db.Exec("UPDATE diagnostics.results SET content='{}',version=version+1 WHERE id=?", r["id"]).Error; e == nil {
			t.Fatal("runtime rewrote released result")
		}
		if e := db.Exec("DELETE FROM diagnostics.history WHERE facility_id=?", facility).Error; e == nil {
			t.Fatal("runtime deleted diagnostic history")
		}
		amended := validate(draft(c, map[string]any{"amendment_of_id": r["id"], "amendment_reason": "Synthetic corrected report keeps original version", "value": "13.0000"}))
		item(call("POST", "results/"+amended["id"].(string)+"/release", releaseBody(amended), b), 201)
		object(call("POST", "results/"+r["id"].(string)+"/prints", nil, b), 409) // superseded by the amendment
		if printed := object(call("POST", "results/"+amended["id"].(string)+"/prints", nil, b), 201); printed["sequence"] != float64(1) {
			t.Fatalf("amended result print: %v", printed)
		}
		var kinds []string
		must(db.Raw("SELECT document_kind FROM audit.document_prints WHERE facility_id=? ORDER BY printed_at", facility).Scan(&kinds).Error)
		if strings.Join(kinds, ",") != "lab_result,lab_result,lab_result" {
			t.Fatalf("result prints: %v", kinds)
		}
		if effectCount("synthetic.diagnostics.charged") != before+1 {
			t.Fatal("amendment charged a second time")
		}
		var versions int64
		must(db.Table("diagnostics.results").Where("case_id=? AND status='released'", cid).Count(&versions).Error)
		if versions != 2 {
			t.Fatal("amendment lost released original")
		}
		visitRefs, err := VisitChargeRefs(context.Background(), db, facility, encounter.ID)
		must(err)
		matches := 0
		for _, ref := range visitRefs {
			if ref.SourceKey == cid && ref.SourceDomain == "diagnostics.lab" && ref.ChargeID == cid {
				matches++
			}
		}
		if matches != 1 {
			t.Fatal("journey must count one charge per diagnostic case across result revisions")
		}
		var criticalVersions int64
		must(db.Table("emr.critical_results").Where("order_id=?", c["order_id"]).Count(&criticalVersions).Error)
		if criticalVersions != 2 {
			t.Fatal("critical amendment lacks new receipt")
		}
		corrected := validate(draft(c, map[string]any{"amendment_of_id": amended["id"], "amendment_reason": "Synthetic amendment corrects critical classification", "critical": false, "critical_summary": ""}))
		item(call("POST", "results/"+corrected["id"].(string)+"/release", releaseBody(corrected), b), 201)
		item(call("POST", "cases/"+cid+"/communications", caseMutation(cid, map[string]any{"result_id": corrected["id"], "receiver_name": "Synthetic Receiver", "receiver_role": "SYN_DOCTOR", "channel": "phone", "occurred_at": now, "read_back": true, "reason": reason, "evidence_ref": evidence}), a), 201)
		if effectCount("synthetic.diagnostics.charged") != before+1 {
			t.Fatal("correction communication charged again")
		}
		must(db.Table("emr.critical_results").Where("order_id=?", c["order_id"]).Count(&criticalVersions).Error)
		if criticalVersions != 2 {
			t.Fatal("noncritical correction fabricated or removed critical receipts")
		}
	})

	t.Run("release rollback after every owner persistence and metadata privacy", func(t *testing.T) {
		for _, failure := range []string{"publisher", "charge", "audit", "outbox", "request"} {
			c := newCase("lab")
			perform(c)
			r := validate(draft(c, nil))
			before := counts()
			originalPublisher, originalCharge := svc.ports.ResultPublisher, svc.ports.CaptureCharge
			callback := "synthetic_diagnostics_fail_" + failure
			var outboxWrites atomic.Int64
			switch failure {
			case "publisher":
				svc.ports.ResultPublisher = func(context.Context, *gorm.DB, string, diagnosticsapi.ResultPublication, string, string) (json.RawMessage, error) {
					return nil, errors.New("synthetic publisher failure")
				}
			case "charge":
				svc.ports.CaptureCharge = func(context.Context, *gorm.DB, string, diagnosticsapi.ChargeInput, string, string) (json.RawMessage, error) {
					return nil, errors.New("synthetic charge failure")
				}
			case "audit", "request":
				table := "audit.events"
				if failure == "request" {
					table = "diagnostics.requests"
				}
				must(db.Callback().Create().Before("gorm:create").Register(callback, func(tx *gorm.DB) {
					match := tx.Statement.Table == table || tx.Statement.Schema != nil && tx.Statement.Schema.Table == table
					if failure == "audit" {
						event, ok := tx.Statement.Dest.(*audit.Event)
						match = ok && event.Action == "diagnostics.result_release"
					}
					if match {
						tx.AddError(errors.New("synthetic persistence failure"))
					}
				}))
			case "outbox":
				must(db.Callback().Raw().Before("gorm:raw").Register(callback, func(tx *gorm.DB) {
					if strings.Contains(tx.Statement.SQL.String(), "INSERT INTO platform.outbox_events") && outboxWrites.Add(1) == 3 {
						tx.AddError(errors.New("synthetic outbox failure"))
					}
				}))
			}
			object(call("POST", "results/"+r["id"].(string)+"/release", releaseBody(r), b), 503)
			svc.ports.ResultPublisher, svc.ports.CaptureCharge = originalPublisher, originalCharge
			if failure == "audit" || failure == "request" {
				must(db.Callback().Create().Remove(callback))
			}
			if failure == "outbox" {
				must(db.Callback().Raw().Remove(callback))
			}
			after := counts()
			if !reflect.DeepEqual(before, after) {
				t.Fatalf("%s failure changed diagnostic case/specimen/result/history/request/communication, EMR task/critical, MPI, audit/outbox counts: %v -> %v", failure, before, after)
			}
			var stored Result
			must(db.Where("id=?", r["id"]).Take(&stored).Error)
			if stored.Status != "validated" {
				t.Fatal("failed release left final result")
			}
			var task emr.Task
			must(db.Where("order_id=?", c["order_id"]).Take(&task).Error)
			if task.Status != "started" {
				t.Fatal("failed release changed task")
			}
		}
		for _, check := range []struct{ table, field string }{{"audit.events", "details"}, {"platform.outbox_events", "payload"}} {
			for _, marker := range []string{evidence, "SYN_PRIVATE_CRITICAL_SUMMARY", patient.Name} {
				var n int64
				must(db.Table(check.table).Where("facility_id=? AND "+check.field+"::text LIKE ?", facility, "%"+marker+"%").Count(&n).Error)
				if n != 0 {
					t.Fatalf("%s leaked clinical/evidence marker", check.table)
				}
			}
		}
	})
}
