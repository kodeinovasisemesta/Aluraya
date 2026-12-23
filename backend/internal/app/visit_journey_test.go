package app

import (
	"context"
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

	"aluraya/backend/internal/modules/care"
	"aluraya/backend/internal/modules/emr"
	"aluraya/backend/internal/modules/finance"
	"aluraya/backend/internal/modules/frontdesk"
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	"aluraya/backend/internal/modules/identity"
	"aluraya/backend/internal/modules/pharmacy"
	"aluraya/backend/internal/modules/revenue"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestVisitJourneyNoGrants(t *testing.T) {
	read := visitJourney(nil, nil, nil)
	for _, grant := range []string{"frontdesk.read", "emr.read", "care.read", "finance.read"} {
		p := identity.Principal{Permissions: []string{grant}}
		if v, err := read(context.Background(), nil, p, "", false, false); err != nil || v != nil {
			t.Fatalf("unrelated %s principal received journey data", grant)
		}
	}
}

// Verify the endpoint with actual sessions and owner tables. The visit
// relationship is supplied by a reader stub to exercise both DPJP outcomes.
func TestVisitJourneyScopes(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires migrated disposable _test database")
	}
	u, err := url.Parse(dsn)
	if err != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("requires disposable _test database")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	check(err)
	pool, err := db.DB()
	check(err)
	defer pool.Close()
	tx := db.Begin()
	check(tx.Error)
	defer tx.Rollback()
	id := func() string { v, e := audit.NewID(); check(e); return v }
	exec := func(q string, args ...any) { t.Helper(); check(tx.Exec(q, args...).Error) }
	fac, unit, doctor, patient, visit, schedule, booking := id(), id(), id(), id(), id(), id(), id()
	user := func(facility string, permissions ...string) (string, string) {
		uid := id()
		var grants any
		if len(permissions) > 0 {
			v, err := json.Marshal(permissions)
			check(err)
			grants = string(v)
		}
		exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active,mfa_secret,permissions)
		VALUES(?,?,'Synthetic visit','unused-synthetic-hash','admin',?,?,true,'synthetic',?)`, uid, uid+"@example.test", facility, unit, grants)
		seed := sha256.Sum256([]byte(id()))
		token := base64.RawURLEncoding.EncodeToString(seed[:])
		exec(`INSERT INTO iam.sessions(token_hash,user_id,mfa_authenticated,expires_at,created_at)
		VALUES(?,?,true,now()+interval '1 hour',now())`, fmt.Sprintf("%x", sha256.Sum256([]byte(token))), uid)
		return uid, token
	}
	actor, admin := user(fac)
	dpjp, clinical := user(fac, "emr.read")
	_, clerk := user(fac, "frontdesk.read", "emr.read")
	_, cashier := user(fac, "frontdesk.read", "billing.read")
	_, unrelated := user(fac, "emr.read")
	_, foreign := user(id())
	exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','TEST','Synthetic hospital',?)`, fac, fac, actor)
	exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'unit',?,'UNIT','Synthetic clinic',?)`, unit, fac, fac, actor)
	exec(`INSERT INTO people.staff(id,facility_id,employee_code,name,profession,created_by,updated_by) VALUES(?,?,'DOCTOR','Synthetic doctor','doctor',?,?)`, doctor, fac, actor, actor)
	exec(`INSERT INTO mpi.patients(id,facility_id,mrn,name,sex,identity_status,identity_kind,verification_source,created_by,updated_by)
		VALUES(?,?,'TEST001','Synthetic patient','unknown','temporary','unknown','unknown',?,?)`, patient, fac, actor, actor)
	exec(`INSERT INTO frontdesk.schedules(id,facility_id,code,name,unit_id,doctor_staff_id,action_code,starts_at,ends_at,quota,unit_snapshot,doctor_snapshot,created_by,updated_by)
		VALUES(?,?,'TEST','Synthetic slot',?,?,'TEST',now(),now()+interval '1 hour',10,'{}','{}',?,?)`, schedule, fac, unit, doctor, actor, actor)
	exec(`INSERT INTO frontdesk.bookings(id,facility_id,schedule_id,original_patient_id,canonical_patient_id,unit_id,doctor_staff_id,service_date,patient_snapshot,schedule_snapshot,
		coverage_snapshot,referral,verification,priority,status,version,created_by,updated_by,created_at,updated_at)
		VALUES(?,?,?,?,?,?,?,'2026-12-16','{}','{}','{}','{}','{}','normal','booked',1,?,?,now(),now())`, booking, fac, schedule, patient, patient, unit, doctor, actor, actor)
	exec(`INSERT INTO frontdesk.encounters(id,facility_id,booking_id,schedule_id,original_patient_id,canonical_patient_id,unit_id,doctor_staff_id,service_date,patient_snapshot,
		schedule_snapshot,coverage_snapshot,referral,verification,administrative_status,clinical_status,financial_status,version,registered_by,updated_by,registered_at,updated_at)
		VALUES(?,?,?,?,?,?,?,?,'2026-12-16','{}','{}','{}','{}','{}','registered','not_documented','not_invoiced',1,?,?,now(),now())`, visit, fac, booking, schedule, patient, patient, unit, doctor, actor, actor)
	for i, kind := range []string{"lab", "procedure", "lab"} {
		order, task := id(), id()
		status := "submitted"
		var submittedAt any = time.Now()
		if i == 2 {
			status = "draft"
			submittedAt = nil
		}
		exec(`INSERT INTO emr.orders(id,facility_id,encounter_id,original_patient_id,canonical_patient_id,patient_snapshot,doctor_snapshot,kind,code,priority,instructions,quantity,
			requested_at,source_snapshot,status,version,created_by,updated_by,submitted_at,created_at,updated_at)
			VALUES(?,?,?,?,?,'{}','{}',?,'TEST','routine','PRIVATE_DETAILS',1,now(),'{}',?,1,?,?,?,now(),now())`, order, fac, visit, patient, patient, kind, status, actor, actor, submittedAt)
		if status == "draft" {
			continue
		}
		exec(`INSERT INTO emr.order_tasks(id,facility_id,encounter_id,order_id,kind,status,source_domain,source_key,source_revision,version,created_at,updated_at)
			VALUES(?,?,?,?,?,'completed','test',?,1,1,now(),now())`, task, fac, visit, order, kind, id())
		if kind == "procedure" {
			exec(`INSERT INTO emr.outpatient_procedures(id,facility_id,encounter_id,order_id,task_id,original_patient_id,code,quantity,occurred_at,evidence,practitioner_id,practitioner_snapshot,created_at)
				VALUES(?,?,?,?,?,?,'TEST',1,now(),'PRIVATE_EVIDENCE',?,'{}',now())`, id(), fac, visit, order, task, patient, dpjp)
		}
	}

	auth, err := identity.New(tx, identity.Config{Environment: "test", SessionTTL: time.Hour, TrustedOrigins: []string{"https://example.test"}, EncryptionKey: make([]byte, 32), RequireAdminMFA: true})
	check(err)
	router := httpserver.New(httpserver.Options{})
	desk := frontdesk.New(tx, frontdesk.Ports{})
	billing := revenue.NewBilling(tx, revenue.New(tx, revenue.Ports{}), revenue.BillingPorts{})
	clinicalRead := func(_ context.Context, _ *gorm.DB, p identity.Principal, _ string) (*frontdeskapi.VisitStatus, error) {
		if p.ID != dpjp {
			return nil, nil
		}
		return &frontdeskapi.VisitStatus{Status: "open"}, nil
	}
	read := visitJourney(emr.New(tx, emr.Ports{}), billing, finance.New(tx))
	desk.RegisterVisitSummary(router.Mux, auth, clinicalRead, clinicalRead, clinicalRead, billing.LatestVisitInvoice, func(string) frontdesk.VisitIntegrations { return frontdesk.VisitIntegrations{} }, read)
	get := func(token string, want int) *frontdeskapi.VisitJourney {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/v1/frontdesk/encounters/"+visit+"/summary", nil)
		req.AddCookie(&http.Cookie{Name: "aluraya_session", Value: token})
		w := httptest.NewRecorder()
		router.Handler.ServeHTTP(w, req)
		if w.Code != want || strings.Contains(w.Body.String(), "PRIVATE_") {
			t.Fatalf("summary status %d / want %d: %s", w.Code, want, w.Body.String())
		}
		var payload struct {
			Journey *frontdeskapi.VisitJourney `json:"journey"`
		}
		check(json.Unmarshal(w.Body.Bytes(), &payload))
		return payload.Journey
	}
	if get(unrelated, 404) != nil || get(foreign, 404) != nil || get(clerk, 200) != nil {
		t.Fatal("journey exposed to unrelated actor")
	}
	if j := get(cashier, 200); j == nil || j.Billing == nil || j.Billing.PendingProceduresCount != 1 || j.Finance != nil || len(j.Orders) != 0 {
		t.Fatalf("billing scope: %+v", j)
	}
	if j := get(clinical, 200); j == nil || j.Billing != nil || j.Finance != nil || len(j.Orders) != 4 || j.Orders[1].Total != 2 || j.Orders[1].Draft != 1 || j.Orders[1].Completed != 1 {
		t.Fatalf("doctor scope: %+v", j)
	}
	if j := get(admin, 200); j == nil || j.Billing == nil || j.Finance == nil || len(j.Orders) != 3 || j.Orders[0].Total != 1 || j.Orders[0].Draft != 0 {
		t.Fatalf("staff scope: %+v", j)
	}

	// Board stages (A2): states only, from the same sources.
	stagesOf := func() frontdeskapi.VisitStages {
		t.Helper()
		st := frontdeskapi.NewVisitStages()
		stages := map[string]*frontdeskapi.VisitStages{visit: &st}
		assessed, err := care.AssessmentStages(context.Background(), tx, fac, []string{visit})
		check(err)
		if v, ok := assessed[visit]; ok {
			st.Assessment = v
		}
		check(emr.BoardStages(context.Background(), tx, fac, []string{visit}, stages))
		check(billing.PaymentStages(context.Background(), tx, fac, []string{visit}, stages))
		return st
	}
	if st := stagesOf(); st != (frontdeskapi.VisitStages{Assessment: "none", Exam: "pending", Support: "done", Pharmacy: "none", Payment: "none"}) {
		t.Fatalf("stages before prescription: %+v", st)
	}
	rx := id()
	exec(`INSERT INTO emr.orders(id,facility_id,encounter_id,original_patient_id,canonical_patient_id,patient_snapshot,doctor_snapshot,kind,code,priority,instructions,quantity,
		requested_at,source_snapshot,prescription,status,version,created_by,updated_by,submitted_at,created_at,updated_at)
		VALUES(?,?,?,?,?,'{}','{}','prescription','TEST','routine','PRIVATE_DETAILS',1,now(),'{}','{}','submitted',1,?,?,now(),now(),now())`, rx, fac, visit, patient, patient, actor, actor)
	exec(`INSERT INTO emr.order_tasks(id,facility_id,encounter_id,order_id,kind,status,version,created_at,updated_at) VALUES(?,?,?,?,'prescription','pending',1,now(),now())`, id(), fac, visit, rx)
	if st := stagesOf(); st.Pharmacy != "pending" || st.Support != "done" {
		t.Fatalf("pending prescription: %+v", st)
	}
	// Service times (I2): the prescription is seen, nothing else is guessed.
	times := map[string]*frontdeskapi.VisitTimes{visit: {}}
	check(emr.VisitTimes(context.Background(), tx, fac, []string{visit}, times))
	check(pharmacy.VisitTimes(context.Background(), tx, fac, []string{visit}, times))
	check(billing.VisitTimes(context.Background(), tx, fac, []string{visit}, times))
	if v := times[visit]; v.PrescribedAt == nil || v.Prescriptions != 1 || v.PharmacyAcceptedAt != nil || v.BilledAt != nil || v.PharmacyDone() {
		t.Fatalf("visit times: %+v", v)
	}
	if st := stagesOf(); st.Exam != "pending" {
		t.Fatalf("exam must stay pending until the visit is completed: %+v", st)
	}
}
