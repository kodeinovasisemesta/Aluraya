package app

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"aluraya/backend/internal/modules/emr"
	"aluraya/backend/internal/modules/finance"
	"aluraya/backend/internal/modules/frontdesk"
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	"aluraya/backend/internal/modules/identity"
	"aluraya/backend/internal/modules/revenue"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"aluraya/backend/internal/platform/worklist"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// IGD and inpatient episodes share the visit summary and the doctor task list
// with outpatient visits. Synthetic rows only; the transaction is rolled back.
func TestEpisodeSummaryAndDoctorTasks(t *testing.T) {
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
	ctx := context.Background()
	tx := db.WithContext(ctx).Begin()
	check(tx.Error)
	defer tx.Rollback()
	id := func() string { v, e := audit.NewID(); check(e); return v }
	exec := func(q string, args ...any) { t.Helper(); check(tx.Exec(q, args...).Error) }
	fac, unit, ward, doctor, other, patient, patient2 := id(), id(), id(), id(), id(), id(), id()
	user := func(permissions ...string) (string, string) {
		uid := id()
		var grants any
		if len(permissions) > 0 {
			v, err := json.Marshal(permissions)
			check(err)
			grants = string(v)
		}
		exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active,mfa_secret,permissions)
		VALUES(?,?,'Synthetic episode','unused-synthetic-hash','admin',?,?,true,'synthetic',?)`, uid, uid+"@example.test", fac, unit, grants)
		seed := sha256.Sum256([]byte(id()))
		token := base64.RawURLEncoding.EncodeToString(seed[:])
		exec(`INSERT INTO iam.sessions(token_hash,user_id,mfa_authenticated,expires_at,created_at)
		VALUES(?,?,true,now()+interval '1 hour',now())`, fmt.Sprintf("%x", sha256.Sum256([]byte(token))), uid)
		return uid, token
	}
	actor, admin := user()
	dpjp, dpjpToken := user("emr.read", "emr.write")
	otherDoctor, _ := user("emr.read", "emr.write")
	_, unrelated := user("emr.read")
	_, deskToken := user("frontdesk.read")
	_, billingToken := user("frontdesk.read", "billing.read")
	nurseUser, nurseToken := user("care.read")
	_, offShiftToken := user("care.read")
	exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','TEST','Synthetic hospital',?)`, fac, fac, actor)
	exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'unit',?,'IGD','Synthetic IGD',?)`, unit, fac, fac, actor)
	exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'unit',?,'WARD','Synthetic ward',?)`, ward, fac, fac, actor)
	for _, staff := range []string{doctor, other} {
		exec(`INSERT INTO people.staff(id,facility_id,employee_code,name,profession,created_by,updated_by) VALUES(?,?,?,'Synthetic doctor','doctor',?,?)`, staff, fac, staff[:8], actor, actor)
	}
	for i, pid := range []string{patient, patient2} {
		exec(`INSERT INTO mpi.patients(id,facility_id,mrn,name,sex,identity_status,identity_kind,verification_source,created_by,updated_by)
		VALUES(?,?,?,'Synthetic patient','unknown','temporary','unknown','unknown',?,?)`, pid, fac, fmt.Sprintf("TESTEP%d", i), actor, actor)
	}
	registered := time.Now().Add(-2 * time.Hour)
	episode := func(kind, status, place, staff, doctorUser, pid string) string {
		eid := id()
		admin := "registered"
		if status == "cancelled" {
			admin = "cancelled"
		}
		exec(`INSERT INTO frontdesk.encounters(id,facility_id,original_patient_id,canonical_patient_id,unit_id,doctor_staff_id,service_date,patient_snapshot,schedule_snapshot,coverage_snapshot,referral,verification,administrative_status,clinical_status,financial_status,version,registered_by,updated_by,registered_at,updated_at,encounter_kind)
			VALUES(?,?,?,?,?,?,'2026-12-19','{}','{}','{}','{}','{}','registered','not_documented','not_invoiced',1,?,?,?,now(),?)`, eid, fac, pid, pid, place, staff, actor, actor, registered, kind)
		exec(`INSERT INTO frontdesk.episodes(id,facility_id,kind,original_patient_id,canonical_patient_id,patient_snapshot,unit_id,doctor_staff_id,doctor_user_id,action_code,doctor_snapshot,status,administrative_status,location_effective_at,version,registered_at,created_by,updated_by,created_at,updated_at)
			VALUES(?,?,?,?,?,'{}',?,?,?,'SYN_ACUTE','{"name":"Synthetic doctor"}',?,?,?,1,?,?,?,now(),now())`, eid, fac, kind, pid, pid, place, staff, doctorUser, status, admin, registered, registered, actor, actor)
		return eid
	}
	igd := episode("emergency", "active", unit, doctor, dpjp, patient)
	inpatient := episode("inpatient", "active", ward, doctor, dpjp, patient2)
	episode("emergency", "cancelled", unit, doctor, dpjp, patient)
	episode("emergency", "active", unit, other, otherDoctor, patient2)

	// Nurse-recorded rows on the IGD episode (G6c): one procedure and one
	// consumable without a tariff, and one cancelled consumable.
	nurse := id()
	exec(`INSERT INTO care.nursing_procedures(id,facility_id,encounter_id,original_patient_id,code,name,quantity,occurred_at,staff_id,qualification,catalog_snapshot,coverage_snapshot,status,version,created_by,created_at)
		VALUES(?,?,?,?,'SYN-INFUS','Synthetic infusion',1,now()-interval '30 minutes',?,'{}','{}','{}','recorded',1,?,now())`, id(), fac, igd, patient, nurse, actor)
	consumable := func(status string) {
		cancel := []any{"", "", nil, nil, nil}
		if status == "cancelled" {
			cancel = []any{"Synthetic wrong item", "SYN-EVIDENCE", actor, time.Now(), id()}
		}
		exec(`INSERT INTO care.consumable_uses(id,facility_id,encounter_id,original_patient_id,item_id,item_code,item_name,batch_id,location_id,quantity,base_unit,occurred_at,staff_id,qualification,stock_snapshot,coverage_snapshot,issue_movement_id,status,version,created_by,created_at,cancel_reason,cancel_evidence,cancelled_by,cancelled_at,return_movement_id)
			VALUES(?,?,?,?,?,'SYN-KASA','Synthetic gauze',?,?,2,'lembar',now()-interval '20 minutes',?,'{}','{}','{}',?,?,1,?,now(),?,?,?,?,?)`,
			append([]any{id(), fac, igd, patient, id(), id(), id(), nurse, id(), status, actor}, cancel...)...)
	}
	consumable("recorded")
	consumable("cancelled")

	authorize := func(_ context.Context, _ *gorm.DB, _, actorID, staff, _, _ string, _ time.Time) (json.RawMessage, error) {
		if actorID == dpjp && staff == doctor {
			return json.RawMessage(`{}`), nil
		}
		return nil, errors.New("not the responsible doctor")
	}
	records := emr.New(tx, emr.Ports{AuthorizeDoctor: authorize})

	t.Run("doctor tasks list open episodes of the responsible doctor only", func(t *testing.T) {
		var list worklist.List
		p := identity.Principal{ID: dpjp, FacilityID: fac, Permissions: []string{"emr.read", "emr.write"}}
		check(records.DoctorTasks(tx, p, time.Now(), &list))
		keys := []string{}
		for _, item := range list {
			keys = append(keys, fmt.Sprintf("%s:%d:%s", item.Key, item.Count, item.TargetID))
		}
		sort.Strings(keys)
		want := []string{"emergency_patient:1:" + igd, "inpatient_patient:1:" + inpatient}
		if strings.Join(keys, ",") != strings.Join(want, ",") {
			t.Fatalf("doctor tasks %v, want %v", keys, want)
		}
		var none worklist.List
		check(records.DoctorTasks(tx, identity.Principal{ID: otherDoctor, FacilityID: fac, Permissions: []string{"emr.read", "emr.write"}}, time.Now(), &none))
		if len(none) != 0 {
			t.Fatalf("unauthorized doctor received tasks: %+v", none)
		}
	})

	t.Run("visit summary serves IGD and inpatient episodes", func(t *testing.T) {
		auth, err := identity.New(tx, identity.Config{Environment: "test", SessionTTL: time.Hour, TrustedOrigins: []string{"https://example.test"}, EncryptionKey: make([]byte, 32), RequireAdminMFA: true})
		check(err)
		router := httpserver.New(httpserver.Options{})
		desk := frontdesk.New(tx, frontdesk.Ports{ResolveUnit: func(_ context.Context, _ *gorm.DB, _, unitID string) (frontdesk.UnitRef, error) {
			names := map[string]string{unit: "Synthetic IGD", ward: "Synthetic ward"}
			return frontdesk.UnitRef{ID: unitID, Name: names[unitID]}, nil
		}})
		billing := revenue.NewBilling(tx, revenue.New(tx, revenue.Ports{}), revenue.BillingPorts{})
		clinicalRead := func(_ context.Context, _ *gorm.DB, p identity.Principal, _ string) (*frontdeskapi.VisitStatus, error) {
			if p.ID != dpjp && p.ID != nurseUser {
				return nil, nil
			}
			return &frontdeskapi.VisitStatus{Status: "final"}, nil
		}
		outpatientOnly := func(context.Context, *gorm.DB, identity.Principal, string) (*frontdeskapi.VisitStatus, error) {
			t.Fatal("outpatient completion read for an episode")
			return nil, nil
		}
		desk.RegisterVisitSummary(router.Mux, auth, clinicalRead, clinicalRead, outpatientOnly, billing.LatestVisitInvoice,
			func(string) frontdesk.VisitIntegrations { return frontdesk.VisitIntegrations{} }, visitJourney(records, billing, finance.New(tx)))
		type summary struct {
			Journey            *frontdeskapi.VisitJourney
			Kind, Unit, Doctor string
			Administrative     frontdeskapi.VisitStatus
			Clinical           *frontdeskapi.VisitStatus
		}
		get := func(token, target string, want int) summary {
			t.Helper()
			req := httptest.NewRequest("GET", "/api/v1/frontdesk/encounters/"+target+"/summary", nil)
			req.AddCookie(&http.Cookie{Name: "aluraya_session", Value: token})
			w := httptest.NewRecorder()
			router.Handler.ServeHTTP(w, req)
			if w.Code != want {
				t.Fatalf("summary status %d / want %d: %s", w.Code, want, w.Body.String())
			}
			var v summary
			if want == 200 {
				check(json.Unmarshal(w.Body.Bytes(), &v))
			}
			return v
		}
		if v := get(admin, igd, 200); v.Kind != "emergency" || v.Unit != "Synthetic IGD" || v.Doctor != "Synthetic doctor" || v.Administrative.Status != "registered" || v.Clinical != nil {
			t.Fatalf("staff IGD summary: %+v", v)
		}
		if v := get(dpjpToken, inpatient, 200); v.Kind != "inpatient" || v.Unit != "Synthetic ward" || v.Clinical == nil || v.Clinical.Status != "pending" {
			t.Fatalf("doctor inpatient summary: %+v", v)
		}
		get(unrelated, igd, 404)

		// Care items go to the nurse Care admitted (stubbed) and to billing
		// readers. Front desk and an off-shift nurse see none of them.
		if v := get(deskToken, igd, 200); v.Journey != nil && v.Journey.Care != nil {
			t.Fatalf("front desk received nurse items: %+v", v.Journey.Care)
		}
		v := get(billingToken, igd, 200)
		if v.Journey == nil || v.Journey.Care == nil || v.Journey.Billing == nil {
			t.Fatalf("billing reader journey: %+v", v.Journey)
		}
		items := v.Journey.Care
		if items.Procedures != 1 || items.Consumables != 1 || items.Cancelled != 1 || items.Unpriced != 2 || len(items.Items) != 2 {
			t.Fatalf("care items %+v", items)
		}
		if items.Items[0].Kind != "consumable" || items.Items[0].Quantity != "2" || items.Items[0].Unit != "lembar" || items.Items[0].Priced {
			t.Fatalf("newest item %+v", items.Items[0])
		}
		if v.Journey.Billing.PendingCareCount != 2 || v.Journey.Billing.ChargeCount != 0 {
			t.Fatalf("billing counts %+v", v.Journey.Billing)
		}
		if v := get(nurseToken, igd, 200); v.Journey == nil || v.Journey.Care == nil || v.Journey.Care.Unpriced != 2 || v.Journey.Billing != nil {
			t.Fatalf("care reader journey: %+v", v.Journey)
		}
		get(offShiftToken, igd, 404)
		if v := get(billingToken, inpatient, 200); v.Journey == nil || v.Journey.Care != nil {
			t.Fatalf("inpatient without nurse items: %+v", v.Journey)
		}
	})
}
