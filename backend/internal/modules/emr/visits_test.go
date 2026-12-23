package emr

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"aluraya/backend/internal/platform/audit"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestVisitCode(t *testing.T) {
	for code, want := range map[string]bool{"VISITE_SP": true, "visite-umum": true, "RI-VISITE-SP": true, "RI-VISIT": false, "XRI-VISITE": false, "VISIT": false, "KONSUL": false, "VISITE SP": false, "": false} {
		if visitCode(code) != want {
			t.Errorf("visitCode(%q)=%v, want %v", code, !want, want)
		}
	}
	at := time.Date(2026, 12, 21, 17, 30, 0, 0, time.UTC) // 00:30 WIB on the 22nd
	if visitDay(at) != "2026-12-22" {
		t.Fatalf("visit day uses WIB: %s", visitDay(at))
	}
}

// F1: a finalized visit document becomes one visit row with its charge; the
// row is immutable except the one-time charge and the cancellation.
func TestDoctorVisitsIntegrationF1(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires migrated disposable _test database")
	}
	if u, err := url.Parse(dsn); err != nil || !strings.HasSuffix(u.Path, "_test") {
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
	fac, ward, staff, patient, doctor, reviewer := id(), id(), id(), id(), id(), id()
	for _, uid := range []string{doctor, reviewer} {
		exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,active,mfa_secret)
		VALUES(?,?,'Synthetic doctor','unused-synthetic-hash','admin',?,?,true,'synthetic')`, uid, uid+"@example.test", fac, ward)
	}
	exec(`INSERT INTO mpi.patients(id,facility_id,mrn,name,sex,identity_status,identity_kind,verification_source,created_by,updated_by)
		VALUES(?,?,'TESTVISIT','Synthetic patient','unknown','temporary','unknown','unknown',?,?)`, patient, fac, doctor, doctor)
	encounter := func(kind string) string {
		eid := id()
		exec(`INSERT INTO frontdesk.encounters(id,facility_id,original_patient_id,canonical_patient_id,unit_id,doctor_staff_id,service_date,patient_snapshot,schedule_snapshot,coverage_snapshot,referral,verification,administrative_status,clinical_status,financial_status,version,registered_by,updated_by,registered_at,updated_at,encounter_kind)
			VALUES(?,?,?,?,?,?,'2026-12-21','{}','{}','{}','{}','{}','registered','not_documented','not_invoiced',1,?,?,now(),now(),?)`, eid, fac, patient, patient, ward, staff, doctor, doctor, kind)
		return eid
	}
	for _, code := range []string{"VISITE_SP", "VISITE_UMUM"} {
		entry := id()
		exec(`INSERT INTO master.catalog_entries(id,lineage_id,facility_id,kind,code,name,code_system,code_version,effective_from,mapping,status,created_by,reviewed_by)
			VALUES(?,?,?,'procedure',?,?,'aluraya-tindakan','1',current_date-3,'{}'::jsonb,'active',?,?)`, entry, entry, fac, code, "Visite sintetis "+code, doctor, reviewer)
	}
	tariffA, tariffB := id(), id()
	tariffs := map[string][]string{"VISITE_SP": {tariffA}, "VISITE_UMUM": {}}
	captured, reversed := []string{}, []string{}
	s := New(tx, Ports{})
	s.visits = ProcedurePorts{
		Coverage: func(context.Context, *gorm.DB, string, string, time.Time) (frontdeskapi.ProcedureCoverage, error) {
			return frontdeskapi.ProcedureCoverage{PricingStatus: "self_pay"}, nil
		},
		Tariffs: func(_ context.Context, _ *gorm.DB, _, code string, _ time.Time, _, _ *string) ([]json.RawMessage, error) {
			out := []json.RawMessage{}
			for _, t := range tariffs[code] {
				out = append(out, json.RawMessage(fmt.Sprintf(`{"id":%q}`, t)))
			}
			return out, nil
		},
		Preview: func(_ context.Context, _ *gorm.DB, _ string, in revenueapi.ProcedureCharge) (*revenueapi.ProcedureTariffPreview, error) {
			return &revenueapi.ProcedureTariffPreview{TariffID: in.TariffID, NetAmount: "150000.0000", Token: strings.Repeat("a", 64)}, nil
		},
		Capture: func(_ context.Context, _ *gorm.DB, _ string, in revenueapi.ProcedureCharge, _, _ string) (revenueapi.ChargeResult, error) {
			if in.SourceDomain != visitDomain || in.Quantity != "1" || in.PatientID != patient {
				t.Fatalf("visit charge input: %+v", in)
			}
			captured = append(captured, in.ServiceCode+":"+in.TariffID)
			return revenueapi.ChargeResult{ChargeID: id()}, nil
		},
		Reverse: func(_ context.Context, _ *gorm.DB, _, charge, _, _, _, _ string) error {
			reversed = append(reversed, charge)
			return nil
		},
	}
	p := identityapi.Principal{ID: doctor, FacilityID: fac, Role: "doctor"}
	document := func(enc string, visit *VisitDetail) Document {
		d := Document{ID: id(), FacilityID: fac, EncounterID: enc, OriginalPatientID: patient, CanonicalPatientID: patient, Kind: "visit", Title: "Visite sintetis",
			Content: Content{Subjective: "s", Objective: "o", Assessment: "a", Plan: "p", Diagnoses: []Diagnosis{}, Vitals: []Vital{}, Visit: visit}, OccurredAt: time.Now().Add(-time.Minute),
			Status: "draft", Version: 1, AuthorID: doctor, AuthorSnapshot: json.RawMessage(`{}`), PatientSnapshot: json.RawMessage(`{}`), ContextSnapshot: json.RawMessage(`{}`),
			Attestation: json.RawMessage(`{}`), CreatedAt: time.Now(), UpdatedAt: time.Now()}
		check(tx.Create(&d).Error)
		return d
	}
	inpatient := encounter("inpatient")
	bound := func(enc, kind string) ClinicalContext {
		return ClinicalContext{Encounter: frontdeskapi.EncounterReference{ID: enc, EncounterKind: kind, DoctorStaffID: staff}, Doctor: json.RawMessage(`{"name":"Synthetic doctor"}`)}
	}

	t.Run("visit only for inpatient and with a visit code", func(t *testing.T) {
		outpatient := encounter("emergency")
		if _, e := s.recordVisit(ctx, tx, p, document(outpatient, &VisitDetail{Code: "VISITE_SP"}), bound(outpatient, "emergency"), "req"); e == nil {
			t.Fatal("IGD visit accepted")
		}
		if _, e := s.recordVisit(ctx, tx, p, document(inpatient, nil), bound(inpatient, "inpatient"), "req"); e == nil {
			t.Fatal("visit without code accepted")
		}
	})

	var charged DoctorVisit
	t.Run("unique tariff charges at finalize", func(t *testing.T) {
		v, e := s.recordVisit(ctx, tx, p, document(inpatient, &VisitDetail{Code: "visite_sp"}), bound(inpatient, "inpatient"), "req")
		check(e)
		if v.Code != "VISITE_SP" || v.ChargeID == nil || v.TariffID == nil || *v.TariffID != tariffA || v.Version != 2 || len(captured) != 1 {
			t.Fatalf("charged visit %+v captured %v", v, captured)
		}
		charged = v
		var events int64
		check(tx.Table("audit.events").Where("action='emr.visit.recorded' AND object_id=?", v.ID).Count(&events).Error)
		if events != 1 {
			t.Fatalf("audit events %d", events)
		}
	})

	var pending DoctorVisit
	t.Run("no tariff keeps the visit pending", func(t *testing.T) {
		v, e := s.recordVisit(ctx, tx, p, document(inpatient, &VisitDetail{Code: "VISITE_UMUM"}), bound(inpatient, "inpatient"), "req")
		check(e)
		if v.ChargeID != nil || v.Version != 1 || len(captured) != 1 {
			t.Fatalf("pending visit %+v", v)
		}
		pending = v
	})

	t.Run("several tariffs need a listed choice", func(t *testing.T) {
		tariffs["VISITE_UMUM"] = []string{tariffA, tariffB}
		defer func() { tariffs["VISITE_UMUM"] = []string{} }()
		if _, e := s.recordVisit(ctx, tx, p, document(inpatient, &VisitDetail{Code: "VISITE_UMUM"}), bound(inpatient, "inpatient"), "req"); e == nil {
			t.Fatal("ambiguous tariff accepted")
		}
		other := id()
		if _, e := s.recordVisit(ctx, tx, p, document(inpatient, &VisitDetail{Code: "VISITE_UMUM", TariffID: &other}), bound(inpatient, "inpatient"), "req"); e == nil {
			t.Fatal("unlisted tariff accepted")
		}
		v, e := s.recordVisit(ctx, tx, p, document(inpatient, &VisitDetail{Code: "VISITE_UMUM", TariffID: &tariffB}), bound(inpatient, "inpatient"), "req")
		check(e)
		if v.TariffID == nil || *v.TariffID != tariffB {
			t.Fatalf("chosen tariff %+v", v)
		}
	})

	t.Run("visit codes are found past the first catalog page", func(t *testing.T) {
		exec(`INSERT INTO master.catalog_entries(id,lineage_id,facility_id,kind,code,name,code_system,code_version,effective_from,mapping,status,created_by,reviewed_by)
			SELECT x.id,x.id,?,'procedure','AAA_'||x.n,'Tindakan sintetis','aluraya-tindakan','1',current_date-3,'{}'::jsonb,'active',?,?
			FROM (SELECT gen_random_uuid() id, n FROM generate_series(1,120) n) x`, fac, doctor, reviewer)
		codes, e := visitCodes(ctx, tx, fac, time.Now())
		check(e)
		if len(codes) != 2 || codes[0].Code != "VISITE_SP" || codes[1].Code != "VISITE_UMUM" || codes[0].Name == "" {
			t.Fatalf("visit codes: %+v", codes)
		}
	})

	t.Run("billing lists the pending visit and sets its tariff once", func(t *testing.T) {
		waiting, e := s.recordVisit(ctx, tx, p, document(inpatient, &VisitDetail{Code: "VISITE_UMUM"}), bound(inpatient, "inpatient"), "req")
		check(e)
		tariffs["VISITE_UMUM"] = []string{tariffA}
		defer func() { tariffs["VISITE_UMUM"] = []string{} }()
		find := func() *pendingVisit {
			items, e := s.pendingVisits(ctx, tx, fac, inpatient)
			check(e)
			for i := range items {
				if items[i].ID == charged.ID {
					t.Fatal("charged visit listed as pending")
				}
				if items[i].ID == waiting.ID {
					return &items[i]
				}
			}
			return nil
		}
		if row := find(); row == nil || !tariffListed(row.Tariffs, tariffA) || row.Problem != "" {
			t.Fatalf("pending visit: %+v", row)
		}
		set := func(tariff string, version int64) (DoctorVisit, error) {
			return s.chargePendingVisit(ctx, tx, p, waiting.ID, visitAction{Version: version, TariffID: tariff}, "req")
		}
		if _, e := set(tariffB, waiting.Version); e == nil {
			t.Fatal("unlisted tariff accepted")
		}
		v, e := set(tariffA, waiting.Version)
		check(e)
		if v.ChargeID == nil || v.TariffID == nil || *v.TariffID != tariffA {
			t.Fatalf("tariff not set: %+v", v)
		}
		if _, e := set(tariffA, v.Version); e == nil {
			t.Fatal("visit charged twice")
		}
		if find() != nil {
			t.Fatal("charged visit still pending")
		}
	})

	t.Run("database keeps visits immutable", func(t *testing.T) {
		sp := tx.SavePoint("immutable")
		check(sp.Error)
		if e := tx.Exec(`UPDATE emr.doctor_visits SET code='VISITE_X', version=version+1 WHERE id=?`, charged.ID).Error; e == nil {
			t.Fatal("visit code changed")
		}
		check(tx.RollbackTo("immutable").Error)
		if e := tx.Exec(`UPDATE emr.doctor_visits SET charge_id=?, tariff_id=?, charged_by=?, charged_at=now(), version=version+1 WHERE id=?`, id(), id(), doctor, charged.ID).Error; e == nil {
			t.Fatal("charge set twice")
		}
		check(tx.RollbackTo("immutable").Error)
		if e := tx.Exec(`DELETE FROM emr.doctor_visits WHERE id=?`, charged.ID).Error; e == nil {
			t.Fatal("visit deleted")
		}
		check(tx.RollbackTo("immutable").Error)
		// Billing sets the missing charge once.
		check(tx.Exec(`UPDATE emr.doctor_visits SET charge_id=?, tariff_id=?, charged_by=?, charged_at=now(), version=version+1 WHERE id=?`, id(), tariffA, doctor, pending.ID).Error)
		// Cancellation keeps the charge reference.
		check(tx.Exec(`UPDATE emr.doctor_visits SET status='cancelled', cancel_reason='Salah pasien sintetis', cancelled_by=?, cancelled_at=now(), version=version+1 WHERE id=?`, doctor, charged.ID).Error)
	})

	t.Run("billing source follows the visit", func(t *testing.T) {
		raw, e := s.LookupVisitBillingSource(ctx, tx, fac, charged.ID)
		check(e)
		var src struct{ Status, Code, Quantity string }
		check(json.Unmarshal(raw, &src))
		if src.Status != "cancelled" || src.Code != "VISITE_SP" || src.Quantity != "1.0000" {
			t.Fatalf("billing source %+v", src)
		}
		raw, e = s.LookupVisitBillingSource(ctx, tx, fac, pending.ID)
		check(e)
		check(json.Unmarshal(raw, &src))
		if src.Status != "performed" {
			t.Fatalf("pending source %+v", src)
		}
	})

	t.Run("discharge plan binds only submitted prescriptions of the encounter F4", func(t *testing.T) {
		order := func(enc, kind, status string) string {
			oid := id()
			var rx any
			if kind == "prescription" {
				rx = `{"dose":"500","dose_unit":"mg","route":"oral","frequency":"3x sehari","duration":"5 hari"}`
			}
			submitted, cancelled, reason := any(nil), any(nil), ""
			if status != "draft" {
				submitted = time.Now()
			}
			if status == "cancelled" {
				cancelled, reason = time.Now(), "Dibatalkan sintetis untuk uji"
			}
			check(tx.Exec(`INSERT INTO emr.orders(id,facility_id,encounter_id,original_patient_id,canonical_patient_id,patient_snapshot,doctor_snapshot,kind,code,priority,instructions,quantity,requested_at,prescription,source_snapshot,status,version,created_by,updated_by,submitted_at,cancelled_at,cancel_reason,created_at,updated_at)
				VALUES(?,?,?,?,?,'{}','{}',?,'SYN_DRUG','routine','Sesudah makan',10,now(),?::jsonb,'{"name":"Obat sintetis"}',?,1,?,?,?,?,?,now(),now())`, oid, fac, enc, patient, patient, kind, rx, status, doctor, doctor, submitted, cancelled, reason).Error)
			return oid
		}
		good, draft, cancelled, lab, foreign := order(inpatient, "prescription", "submitted"), order(inpatient, "prescription", "draft"), order(inpatient, "prescription", "cancelled"), order(inpatient, "lab", "submitted"), order(encounter("emergency"), "prescription", "submitted")
		for _, bad := range []string{draft, cancelled, lab, foreign, id()} {
			plan := &DischargePlan{Medications: []DischargeMedication{{OrderID: bad}}}
			if e := s.bindDischargeMedications(ctx, tx, fac, inpatient, plan); e == nil {
				t.Fatalf("order %s accepted as discharge medication", bad)
			}
		}
		plan := &DischargePlan{PlannedDate: "2026-12-24", Education: "Minum obat teratur dan kontrol sesuai jadwal", Medications: []DischargeMedication{{OrderID: good, Code: "DIUBAH"}}}
		check(s.bindDischargeMedications(ctx, tx, fac, inpatient, plan))
		m := plan.Medications[0]
		if m.Code != "SYN_DRUG" || m.Prescription == nil || m.Prescription.Frequency != "3x sehari" || m.Instructions != "Sesudah makan" {
			t.Fatalf("discharge medication snapshot %+v", m)
		}
		if e := checkDischargePlan(dischargePlanKind, plan, true); e != nil {
			t.Fatal(e)
		}
	})
}

func TestCheckDischargePlan(t *testing.T) {
	ok := DischargePlan{PlannedDate: "2026-12-24", Education: "Edukasi sintetis yang cukup panjang"}
	if e := checkDischargePlan(dischargePlanKind, &ok, true); e != nil {
		t.Fatal(e)
	}
	if e := checkDischargePlan(dischargePlanKind, nil, false); e != nil {
		t.Fatal("empty draft plan refused")
	}
	for name, c := range map[string]struct {
		kind  string
		plan  *DischargePlan
		final bool
	}{
		"final without plan":       {dischargePlanKind, nil, true},
		"plan on other kind":       {"soap", &ok, false},
		"bad date":                 {dischargePlanKind, &DischargePlan{PlannedDate: "2026-02-30"}, false},
		"control before discharge": {dischargePlanKind, &DischargePlan{PlannedDate: "2026-12-24", ControlDate: "2026-12-20", ControlPlace: "Poli Dalam"}, false},
		"control without place":    {dischargePlanKind, &DischargePlan{ControlDate: "2026-12-30"}, false},
		"duplicate medication":     {dischargePlanKind, &DischargePlan{Medications: []DischargeMedication{{OrderID: "11111111-1111-1111-1111-111111111111"}, {OrderID: "11111111-1111-1111-1111-111111111111"}}}, false},
		"final without education":  {dischargePlanKind, &DischargePlan{PlannedDate: "2026-12-24"}, true},
	} {
		if e := checkDischargePlan(c.kind, c.plan, c.final); e == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}
