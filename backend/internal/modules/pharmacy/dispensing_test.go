package pharmacy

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

	"aluraya/backend/internal/modules/emr"
	"aluraya/backend/internal/modules/frontdesk"
	"aluraya/backend/internal/modules/identity"
	"aluraya/backend/internal/modules/mpi"
	pharmacyapi "aluraya/backend/internal/modules/pharmacy/api"
	"aluraya/backend/internal/modules/supply"
	supplyapi "aluraya/backend/internal/modules/supply/api"
	"aluraya/backend/internal/platform/audit"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestPharmacyExactBaseAndRecipeQuantities(t *testing.T) {
	for _, v := range []struct{ quantity, factor, want string }{{"1.5000", "12.000000", "18.0000"}, {"9007199254740993.1234", "1.000000", "9007199254740993.1234"}, {"10000", "0.000001", "0.0100"}, {"100", "0.333300", "33.3300"}} {
		got, err := pharmacyBaseQuantity(v.quantity, v.factor)
		if err != nil || got.String() != v.want {
			t.Fatalf("exact stock product %s x %s: %s %v", v.quantity, v.factor, got.String(), err)
		}
	}
	for _, v := range [][2]string{{"1", "0.333333"}, {"3", "0.333333"}, {"0.0001", "0.000001"}, {"9999999999999999.9999", "2.000000"}, {"-1", "1.000000"}, {"0", "1.000000"}, {"1e2", "1.000000"}, {"1", "NaN"}, {"1", "Infinity"}, {"1", "0.000000"}, {"1", "1.0000001"}} {
		if _, err := pharmacyBaseQuantity(v[0], v[1]); err == nil {
			t.Fatalf("unsafe stock conversion accepted: %v", v)
		}
	}
	for _, v := range []struct{ component, output, total, want string }{{"3", "1", "2", "1.5000"}, {"0.1250", "2", "4", "0.0625"}, {"9007199254740993.1234", "1", "1", "9007199254740993.1234"}} {
		got, err := pharmacyRecipeQuantity(v.component, v.output, v.total)
		if err != nil || got.String() != v.want {
			t.Fatalf("exact recipe proportion: %+v got %s %v", v, got.String(), err)
		}
	}
	for _, v := range [][3]string{{"1", "1", "3"}, {"0.0001", "1", "2"}, {"1", "1", "0"}, {"9999999999999999.9999", "2", "1"}} {
		if _, err := pharmacyRecipeQuantity(v[0], v[1], v[2]); err == nil {
			t.Fatalf("unsafe recipe proportion accepted: %v", v)
		}
	}
}

// This uses real MPI, EMR task and Supply inventory recorders. Clinical
// authority/reference callbacks and charge/Quality effects are controlled ports
// requiring the same actual transaction. Root's HTTP suite proves the composed
// People/Revenue/Finance/Quality bridges independently of these test callbacks.
func TestDispensingIntegration(t *testing.T) {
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
	rawDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rawDB.Close() })
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	id := func() string { v, e := audit.NewID(); must(e); return v }
	ctx := context.Background()
	facility, unit, actor, reviewer, doctor, viewer, foreign := id(), id(), id(), id(), id(), id(), id()
	staff, checkerStaff, doctorStaff, warehouse, templateID := id(), id(), id(), id(), id()
	now := time.Now().UTC().Truncate(time.Second)
	password := "Synthetic Dispensing Test Password"
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	must(err)
	pharmacistID := id()
	for _, v := range []struct{ id, role string }{{pharmacistID, "apoteker"}, {actor, "admin"}, {reviewer, "admin"}, {doctor, "clinician"}, {viewer, "viewer"}} {
		must(db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,?, ?,?,?,?)`, v.id, v.id+"@example.test", "Synthetic Dispensing Actor", string(passwordHash), v.role, facility, unit).Error)
	}
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,code,name,created_by) VALUES(?,?,'facility','SYN_PH_FAC','Synthetic Pharmacy Facility',?)`, facility, facility, actor).Error)
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'unit',?,'SYN_PH_UNIT','Synthetic Pharmacy Unit',?)`, unit, facility, facility, actor).Error)
	must(db.Exec(`INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'warehouse',?,'SYN_PH_WH','Synthetic Pharmacy Warehouse',?)`, warehouse, facility, facility, actor).Error)
	for _, v := range []struct{ id, user, profession string }{{staff, actor, "pharmacist"}, {checkerStaff, reviewer, "pharmacist"}, {doctorStaff, doctor, "doctor"}} {
		must(db.Exec(`INSERT INTO people.staff(id,facility_id,employee_code,name,profession,user_id,created_by,updated_by) VALUES(?,?,?,'Synthetic Pharmacy Staff',?,?,?,?)`, v.id, facility, "SYN_"+v.id, v.profession, v.user, actor, actor).Error)
	}
	patient := mpi.Patient{ID: id(), FacilityID: facility, MRN: "SYN-" + id(), Name: "Synthetic Dispensing Patient", Sex: "unknown", IdentityStatus: "unverified", IdentityKind: "known", VerificationSource: "unknown", Status: "active", Version: 1, CreatedBy: actor, UpdatedBy: actor, CreatedAt: now, UpdatedAt: now}
	must(db.Create(&patient).Error)
	wrongPatient := mpi.Patient{ID: id(), FacilityID: facility, MRN: "SYN-" + id(), Name: "Synthetic Other Patient", Sex: "unknown", IdentityStatus: "unverified", IdentityKind: "known", VerificationSource: "unknown", Status: "active", Version: 1, CreatedBy: actor, UpdatedBy: actor, CreatedAt: now, UpdatedAt: now}
	must(db.Create(&wrongPatient).Error)
	doctorJSON, _ := json.Marshal(frontdesk.DoctorRef{ID: doctorStaff, UserID: doctor, Name: "Synthetic Prescriber", UnitID: unit, ActionCode: "SYN_PH_CONSULT", Version: 1})
	schedule := frontdesk.Schedule{ID: id(), FacilityID: facility, Code: "SYN_PH_SESSION", Name: "Synthetic Prescription Session", UnitID: unit, DoctorStaffID: doctorStaff, ActionCode: "SYN_PH_CONSULT", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour), Quota: 20, Status: "published", PublishedAt: &now, Version: 1, UnitSnapshot: json.RawMessage(`{}`), DoctorSnapshot: doctorJSON, CreatedBy: actor, UpdatedBy: actor, CreatedAt: now, UpdatedAt: now}
	must(db.Create(&schedule).Error)
	scheduleJSON, _ := json.Marshal(schedule)
	booking := frontdesk.Booking{ID: id(), FacilityID: facility, ScheduleID: schedule.ID, OriginalPatientID: patient.ID, CanonicalPatientID: patient.ID, UnitID: unit, DoctorStaffID: doctorStaff, ServiceDate: now.Format("2006-01-02"), PatientSnapshot: json.RawMessage(`{}`), ScheduleSnapshot: scheduleJSON, CoverageSnapshot: json.RawMessage(`{}`), Priority: "normal", Status: "booked", Version: 1, CreatedBy: actor, UpdatedBy: actor, CreatedAt: now, UpdatedAt: now}
	must(db.Create(&booking).Error)
	encounter := frontdesk.Encounter{ID: id(), FacilityID: facility, BookingID: booking.ID, ScheduleID: schedule.ID, OriginalPatientID: patient.ID, CanonicalPatientID: patient.ID, UnitID: unit, DoctorStaffID: doctorStaff, ServiceDate: booking.ServiceDate, PatientSnapshot: json.RawMessage(`{}`), ScheduleSnapshot: scheduleJSON, CoverageSnapshot: json.RawMessage(`{}`), AdministrativeStatus: "registered", ClinicalStatus: "not_documented", FinancialStatus: "not_invoiced", Version: 1, RegisteredBy: actor, UpdatedBy: actor, RegisteredAt: now, UpdatedAt: now}
	must(db.Create(&encounter).Error)
	must(db.Model(&booking).Updates(map[string]any{"status": "checked_in", "encounter_id": encounter.ID, "version": 2}).Error)
	actualTx := func(tx *gorm.DB) bool {
		if tx == nil || tx.Statement == nil {
			return false
		}
		_, ok := tx.Statement.ConnPool.(gorm.TxCommitter)
		return ok
	}
	var qualified, prescriberQualified atomic.Bool
	qualified.Store(true)
	prescriberQualified.Store(true)
	type safetyFixture struct {
		Version          int64
		Status           string
		Previous         []map[string]any
		RetainedPositive bool
		RetainedHash     string
		RetainedCount    int64
		MissingRetained  bool
	}
	var safety atomic.Value
	safety.Store(safetyFixture{Version: 1, Status: "reviewed_none", Previous: []map[string]any{}})
	lookupDrug := func(ctx context.Context, tx *gorm.DB, f, code string, at time.Time) (json.RawMessage, error) {
		if !actualTx(tx) || f != facility {
			return nil, errors.New("drug reference requires same-facility transaction")
		}
		return pharmacyapi.LookupPrescribingFormulary(ctx, tx, f, code, at)
	}
	warehouseRef := func(_ context.Context, tx *gorm.DB, f, w string) (json.RawMessage, error) {
		if !actualTx(tx) || f != facility || w != warehouse {
			return nil, errors.New("warehouse owner denied reference")
		}
		return json.Marshal(map[string]any{"id": warehouse, "code": "SYN_PH_WH", "name": "Synthetic Warehouse", "version": 1})
	}
	inventory := supply.New(db, supply.Ports{ResolveDrug: lookupDrug, ResolveWarehouse: warehouseRef})
	mpiSvc := mpi.New(db)
	emrSvc := emr.New(db, emr.Ports{MPIReferences: mpiSvc})
	lookupOrder := func(ctx context.Context, tx *gorm.DB, f, oid string) (json.RawMessage, error) {
		if !actualTx(tx) || f != facility {
			return nil, errors.New("prescription owner requires caller transaction")
		}
		var o emr.Order
		if e := tx.Where("facility_id=? AND id=?", f, oid).Take(&o).Error; e != nil {
			return nil, e
		}
		var task emr.Task
		if e := tx.Where("facility_id=? AND order_id=?", f, oid).Take(&task).Error; e != nil {
			return nil, e
		}
		snapshot, e := mpiSvc.SnapshotReference(ctx, tx, f, o.OriginalPatientID)
		if e != nil {
			return nil, e
		}
		currentSafety := safety.Load().(safetyFixture)
		out := map[string]any{"id": o.ID, "created_by": doctor, "prescriber_user_id": doctor, "encounter_id": o.EncounterID, "original_patient_id": o.OriginalPatientID, "canonical_patient_id": snapshot.Canonical.ID, "kind": o.Kind, "code": o.Code, "quantity": o.Quantity, "priority": o.Priority, "instructions": o.Instructions, "requested_at": o.RequestedAt, "status": o.Status, "instruction_status": "active", "instruction_version": o.Version, "version": o.Version, "encounter_version": encounter.Version, "administrative_status": "registered", "patient_version": snapshot.Resolution.Version, "patient_snapshot": snapshot, "source_snapshot": o.SourceSnapshot, "allergy_snapshot": o.AllergySnapshot, "current_safety": map[string]any{"version": currentSafety.Version, "allergy_status": currentSafety.Status}, "previous_safety": currentSafety.Previous, "prescription": o.Prescription, "task": map[string]any{"id": task.ID, "status": task.Status, "version": task.Version}}
		if !currentSafety.MissingRetained {
			proofHash := currentSafety.RetainedHash
			if proofHash == "" {
				source, _ := json.Marshal(currentSafety)
				digest := sha256.Sum256(source)
				proofHash = hex.EncodeToString(digest[:])
			}
			out["retained_safety"] = map[string]any{"positive_history": currentSafety.RetainedPositive, "history_count": currentSafety.RetainedCount, "evidence_hash": proofHash}
		}
		return json.Marshal(out)
	}
	portEffect := func(ctx context.Context, tx *gorm.DB, f, a, action, obj string) (json.RawMessage, error) {
		if !actualTx(tx) || f != facility {
			return nil, errors.New("bridge escaped source transaction")
		}
		if e := audit.Record(ctx, tx, audit.Event{ActorID: &a, FacilityID: &f, Action: action, ObjectType: "synthetic_pharmacy_bridge", ObjectID: obj, Outcome: "success"}); e != nil {
			return nil, e
		}
		return json.Marshal(map[string]any{"id": obj, "charge_id": obj, "finance_intent_id": obj, "status": "native_pending"})
	}
	stockRefs := func(ctx context.Context, tx *gorm.DB, f, drug string, limit, offset int) ([]json.RawMessage, error) {
		if !actualTx(tx) || f != facility {
			return nil, errors.New("stock reference requires caller transaction")
		}
		rows, e := inventory.ListDispensingStock(ctx, tx, f, drug, limit, offset)
		if e != nil {
			return nil, e
		}
		items := []json.RawMessage{}
		for _, r := range rows {
			raw, e := json.Marshal(r)
			if e != nil {
				return nil, e
			}
			items = append(items, raw)
		}
		return items, nil
	}
	templateBody := "Synthetic approved pharmacy safety checklist; no medical advice"
	templateHash := sha256.Sum256([]byte(templateBody))
	ports := DispensingPorts{LookupOrder: lookupOrder, MPIResolver: mpiSvc, MPIReferences: mpiSvc, MPIIdentitySnapshots: mpiSvc, Inventory: inventory, Tasks: emrSvc, ResolveDrug: lookupDrug, ListStock: stockRefs,
		ResolveTemplate: func(_ context.Context, tx *gorm.DB, f, tid string) (json.RawMessage, error) {
			if !actualTx(tx) || f != facility || tid != templateID {
				return nil, errors.New("template source denied")
			}
			return json.Marshal(map[string]any{"id": templateID, "type": "clinical_template", "code": "SYN_PH_SAFETY", "name": "Synthetic Safety Template", "title": "Synthetic Safety Template", "body": templateBody, "status": "published", "version": 1, "revision": 1, "content_hash": hex.EncodeToString(templateHash[:])})
		},
		ResolveCatalog: func(_ context.Context, tx *gorm.DB, f, kind, value string, _ time.Time) (json.RawMessage, error) {
			if !actualTx(tx) || f != facility || value != unit && value != "SYN_PH_DISPENSE" {
				return nil, errors.New("catalog denied")
			}
			return json.Marshal(map[string]any{"id": unit, "kind": kind, "code": value, "name": "Synthetic Pharmacy Reference", "version": 1})
		},
		AuthorizePharmacist: func(_ context.Context, tx *gorm.DB, f, a, s, u, action string, _ time.Time) (json.RawMessage, error) {
			if !actualTx(tx) || f != facility || u != unit || action != "SYN_PH_DISPENSE" || !qualified.Load() || !(a == actor && s == staff || a == reviewer && s == checkerStaff) {
				return nil, errors.New("current pharmacist authority denied")
			}
			return json.Marshal(map[string]any{"id": s, "user_id": a, "profession": "pharmacist", "name": "Synthetic Qualified Pharmacist", "privilege_version": 1})
		},
		AuthorizePrescriber: func(_ context.Context, tx *gorm.DB, f, a, e string) error {
			if !actualTx(tx) || f != facility || a != doctor || e != encounter.ID || !prescriberQualified.Load() {
				return errors.New("current assigned prescriber denied")
			}
			return nil
		},
		CaptureDrug: func(ctx context.Context, tx *gorm.DB, f string, in pharmacyapi.DispenseChargeInput, a, req string) (json.RawMessage, error) {
			if in.PatientID != patient.ID || in.LineID == "" || in.Quantity == "" || in.TariffID == "" || in.OccurredAt.IsZero() {
				return nil, errors.New("invalid actual dispense charge source")
			}
			return portEffect(ctx, tx, f, a, "synthetic.pharmacy.charged", in.LineID)
		},
		ReportAdverse: func(ctx context.Context, tx *gorm.DB, f string, in pharmacyapi.AdverseInput, a, req string) (json.RawMessage, error) {
			if in.PatientID != patient.ID || in.EncounterID != encounter.ID {
				return nil, errors.New("wrong adverse source patient")
			}
			return portEffect(ctx, tx, f, a, "synthetic.pharmacy.adverse", in.SourceKey)
		},
		RecallBatch: func(ctx context.Context, tx *gorm.DB, f string, in pharmacyapi.BatchActionInput, a, req string) (json.RawMessage, error) {
			r, e := inventory.RecallBatch(ctx, tx, f, a, in.BatchID, in.Version, in.Reason, in.EvidenceRef, req)
			if e != nil {
				return nil, e
			}
			return json.Marshal(r)
		},
		DestroyStock: func(ctx context.Context, tx *gorm.DB, f string, in pharmacyapi.DestroyInput, a, req string) (json.RawMessage, error) {
			r, e := inventory.DestroyStock(ctx, tx, f, a, supplyapi.DestroyInput{SourceKey: in.SourceKey, BatchID: in.BatchID, LocationID: in.LocationID, BaseQuantity: in.BaseQuantity, Reason: in.Reason, EvidenceRef: in.EvidenceRef, ExpectedVersion: in.ExpectedVersion}, req)
			if e != nil {
				return nil, e
			}
			return json.Marshal(r)
		},
	}
	svc := NewDispensing(db, ports)
	access, err := identity.New(db, identity.Config{Environment: "development", SessionTTL: time.Hour, TrustedOrigins: []string{"http://localhost:3000"}, EncryptionKey: bytes.Repeat([]byte{23}, 32), RequireAdminMFA: false})
	must(err)
	mux := http.NewServeMux()
	access.RegisterRoutes(mux)
	svc.RegisterRoutes(mux, access)
	inventory.RegisterRoutes(mux, access)
	type session struct {
		cookie *http.Cookie
		csrf   string
	}
	call := func(method, path string, body any, s *session) *httptest.ResponseRecorder {
		var encoded []byte
		if body != nil {
			encoded, _ = json.Marshal(body)
		}
		prefix := "/api/v1/pharmacy/dispensing/"
		if strings.HasPrefix(path, "auth/") || strings.HasPrefix(path, "supply/") {
			prefix = "/api/v1/"
		}
		r := httptest.NewRequest(method, prefix+path, bytes.NewReader(encoded))
		r.RemoteAddr = "[fd10:" + actor[:4] + "::1]:1234"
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
	login := func(uid string) *session {
		w := call("POST", "auth/login", map[string]any{"email": uid + "@example.test", "password": password}, nil)
		v := object(w, 200)
		return &session{cookie: w.Result().Cookies()[0], csrf: v["csrf_token"].(string)}
	}
	a, b, d, v := login(actor), login(reviewer), login(doctor), login(viewer)
	mutation := func(extra map[string]any) map[string]any {
		out := map[string]any{"idempotency_key": id(), "patient_id": patient.ID, "patient_version": patient.Version, "encounter_version": encounter.Version, "identity_confirmed": true}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	policy := item(call("POST", "policies", map[string]any{"idempotency_key": id(), "code": "SYN_PH_POLICY", "name": "Synthetic Dispensing Policy", "unit_id": unit, "action_code": "SYN_PH_DISPENSE", "safety_template_id": templateID}, a), 201)
	policy = item(call("POST", "policies/"+policy["id"].(string)+"/submit", map[string]any{"idempotency_key": id(), "version": policy["version"]}, a), 201)
	object(call("POST", "policies/"+policy["id"].(string)+"/approve", map[string]any{"idempotency_key": id(), "version": policy["version"]}, a), 403)
	policy = item(call("POST", "policies/"+policy["id"].(string)+"/approve", map[string]any{"idempotency_key": id(), "version": policy["version"]}, b), 201)
	location := item(call("POST", "supply/locations", map[string]any{"idempotency_key": id(), "warehouse_id": warehouse, "code": "SYN_PH_LOC", "name": "Synthetic Pharmacy Shelf"}, a), 201)
	newDrug := func(factor, control string) string {
		drugID, drugCode := id(), "SYN_PH_"+strings.ReplaceAll(id(), "-", "")
		must(db.Exec(`INSERT INTO pharmacy.formulary(id,lineage_id,facility_id,code,name,code_system,code_version,dosage_form,strength,base_unit,dispense_unit,conversion_factor,effective_from,status,created_by,reviewed_by,control_class) VALUES(?,?,?,?,'Synthetic Non-drug Fixture','SYNTHETIC','1','SIMULATION','SIMULATION','SYN_UNIT','SYN_PACK',?,'2020-01-01','active',?,?,?)`, drugID, drugID, facility, drugCode, factor, actor, reviewer, control).Error)
		return drugCode
	}
	newOrder := func(drug, qty string) emr.Order {
		var snap json.RawMessage
		must(db.Transaction(func(tx *gorm.DB) error {
			var e error
			snap, e = lookupDrug(ctx, tx, facility, drug, time.Now().UTC())
			return e
		}))
		o := emr.Order{ID: id(), FacilityID: facility, EncounterID: encounter.ID, OriginalPatientID: patient.ID, CanonicalPatientID: patient.ID, PatientSnapshot: json.RawMessage(`{}`), DoctorSnapshot: doctorJSON, Kind: "prescription", Code: drug, Priority: "routine", Instructions: "Synthetic approved prescription instructions", Quantity: qty, RequestedAt: now, Prescription: &emr.Prescription{Dose: "1.0000", DoseUnit: "SYN_UNIT", Route: "SYN_ROUTE", Frequency: "SYN_FREQUENCY", Duration: "SYN_DURATION", QuantityUnit: "SYN_PACK", AllergyReviewVersion: 1, AllergyReviewConfirmed: true}, SourceSnapshot: snap, AllergySnapshot: json.RawMessage(`{"allergy_status":"reviewed_none","version":1}`), Status: "submitted", Version: 1, CreatedBy: doctor, UpdatedBy: doctor, SubmittedAt: &now, CreatedAt: now, UpdatedAt: now}
		must(db.Create(&o).Error)
		must(db.Create(&emr.Task{ID: id(), FacilityID: facility, EncounterID: encounter.ID, OrderID: o.ID, Kind: "prescription", Status: "pending", Version: 1, CreatedAt: now, UpdatedAt: now}).Error)
		return o
	}
	newCase := func(drug, qty string) map[string]any {
		o := newOrder(drug, qty)
		return item(call("POST", "cases", mutation(map[string]any{"order_id": o.ID, "policy_id": policy["id"]}), a), 201)
	}
	caseDetail := func(cid string) map[string]any { return object(call("GET", "cases/"+cid, nil, a), 200) }
	caseMutation := func(cid string, extra map[string]any) map[string]any {
		current := caseDetail(cid)["item"].(map[string]any)
		extra["version"] = current["version"]
		return mutation(extra)
	}
	stockItems := map[string]map[string]any{}
	newStock := func(drug, qty, status string, days int) map[string]any {
		stockItem, ok := stockItems[drug]
		if !ok {
			stockItem = item(call("POST", "supply/items", map[string]any{"idempotency_key": id(), "code": "SYN_ITEM_" + strings.ReplaceAll(id(), "-", ""), "name": "Synthetic Linked Stock", "kind": "drug", "drug_code": drug, "serial_tracked": false, "expiry_required": true}, a), 201)
			stockItems[drug] = stockItem
		}
		batch := item(call("POST", "supply/batches", map[string]any{"idempotency_key": id(), "item_id": stockItem["id"], "code": "SYN_BATCH_" + strings.ReplaceAll(id(), "-", ""), "serial_number": "", "expires_on": time.Now().In(time.FixedZone("Jakarta", 7*3600)).AddDate(0, 0, days).Format("2006-01-02"), "status": status, "reason": "Synthetic stock fixture evidence", "evidence_ref": "SYN_STOCK_EVIDENCE"}, a), 201)
		object(call("POST", "supply/receipts", map[string]any{"idempotency_key": id(), "batch_id": batch["id"], "location_id": location["id"], "base_quantity": qty, "kind": "receipt", "source_key": id(), "occurred_at": now, "reason": "Synthetic stock receipt evidence", "evidence_ref": "SYN_STOCK_EVIDENCE"}, a), 201)
		return batch
	}
	reason, evidence := "Synthetic dispensing verification; no real medicine or patient", "SYN_PRIVATE_PHARMACY_EVIDENCE"
	review := func(cid string, extra map[string]any) *httptest.ResponseRecorder {
		input := map[string]any{"pharmacist_staff_id": staff, "allergy_status": "reviewed_none", "interaction_status": "reviewed_none", "findings": "SYN_PRIVATE_REVIEW_FINDINGS", "source_ref": "SYN_APPROVED_SAFETY_SOURCE", "decision": "approved", "reason": reason, "evidence_ref": evidence}
		for k, v := range extra {
			input[k] = v
		}
		return call("POST", "cases/"+cid+"/reviews", caseMutation(cid, input), a)
	}
	newReviewedCase := func(drug, qty string) map[string]any {
		c := newCase(drug, qty)
		item(review(c["id"].(string), nil), 201)
		return caseDetail(c["id"].(string))["item"].(map[string]any)
	}
	allocation := func(batch map[string]any, qty string, extra map[string]any) map[string]any {
		v := map[string]any{"batch_id": batch["id"], "location_id": location["id"], "quantity": qty, "fefo_override_reason": ""}
		for k, value := range extra {
			v[k] = value
		}
		return v
	}
	prepare := func(cid, kind, qty string, allocations []map[string]any, extra map[string]any) *httptest.ResponseRecorder {
		input := map[string]any{"pharmacist_staff_id": staff, "kind": kind, "quantity": qty, "allocations": allocations, "components": []any{}, "yield": "", "beyond_use_at": nil, "instructions": "Synthetic approved prescription instructions", "reason": reason, "evidence_ref": evidence}
		for k, value := range extra {
			input[k] = value
		}
		return call("POST", "cases/"+cid+"/preparations", caseMutation(cid, input), a)
	}
	preparation := func(cid, pid string) map[string]any {
		for _, v := range caseDetail(cid)["preparations"].([]any) {
			p := v.(map[string]any)
			if p["id"] == pid {
				return p
			}
		}
		t.Fatal("preparation missing")
		return nil
	}
	preparationMutation := func(cid, pid string, extra map[string]any) map[string]any {
		input := map[string]any{"version": preparation(cid, pid)["version"], "reason": reason, "evidence_ref": evidence}
		for k, value := range extra {
			input[k] = value
		}
		return mutation(input)
	}
	verify := func(cid, pid string) map[string]any {
		return item(call("POST", "preparations/"+pid+"/verify", preparationMutation(cid, pid, map[string]any{"pharmacist_staff_id": checkerStaff, "witness_ref": "SYN_WITNESS_REFERENCE"}), b), 201)
	}
	prepLines := func(cid, pid string) []map[string]any {
		out := []map[string]any{}
		for _, v := range caseDetail(cid)["lines"].([]any) {
			line := v.(map[string]any)
			if line["preparation_id"] == pid {
				out = append(out, line)
			}
		}
		return out
	}
	commitBody := func(cid, pid string) map[string]any {
		tariffs := []map[string]any{}
		for _, line := range prepLines(cid, pid) {
			tariffs = append(tariffs, map[string]any{"line_id": line["id"], "tariff_id": id()})
		}
		return preparationMutation(cid, pid, map[string]any{"pharmacist_staff_id": checkerStaff, "recipient_name": "Synthetic Recipient", "recipient_role": "patient", "handed_at": time.Now().UTC(), "witness_ref": "SYN_WITNESS_REFERENCE", "tariffs": tariffs})
	}
	commit := func(cid, pid string) map[string]any {
		return item(call("POST", "preparations/"+pid+"/commit", commitBody(cid, pid), b), 201)
	}
	balance := func(bid string) map[string]any {
		rows := object(call("GET", "supply/balances?batch_id="+bid, nil, a), 200)["items"].([]any)
		if len(rows) != 1 {
			t.Fatal("fixture stock balance missing")
		}
		return rows[0].(map[string]any)
	}
	effectCount := func(action string) int64 {
		var n int64
		must(db.Table("audit.events").Where("facility_id=? AND action=?", facility, action).Count(&n).Error)
		return n
	}
	plan := func(drug, qty string) map[string]any {
		return map[string]any{"code": drug, "quantity": qty, "dose": "1.0000", "dose_unit": "SYN_UNIT", "route": "SYN_ROUTE", "frequency": "SYN_FREQUENCY", "duration": "SYN_DURATION", "quantity_unit": "SYN_PACK", "components": []any{}, "yield": ""}
	}
	clarify := func(cid string, proposed map[string]any) map[string]any {
		return item(call("POST", "cases/"+cid+"/clarifications", caseMutation(cid, map[string]any{"proposed_plan": proposed, "reason": reason, "evidence_ref": evidence}), a), 201)
	}
	approveClarification := func(c map[string]any) map[string]any {
		return item(call("POST", "clarifications/"+c["id"].(string)+"/approve", mutation(map[string]any{"version": c["version"], "reason": reason, "evidence_ref": evidence}), d), 201)
	}
	completeOne := func(drug, qty string, batch map[string]any) (map[string]any, map[string]any) {
		c := newReviewedCase(drug, qty)
		cid := c["id"].(string)
		p := item(prepare(cid, "normal", qty, []map[string]any{allocation(batch, qty, nil)}, nil), 201)
		verify(cid, p["id"].(string))
		commit(cid, p["id"].(string))
		return caseDetail(cid)["item"].(map[string]any), prepLines(cid, p["id"].(string))[0]
	}
	state := func() map[string]string {
		out := map[string]string{}
		for _, table := range []string{"pharmacy.rx_cases", "pharmacy.rx_reviews", "pharmacy.rx_clarifications", "pharmacy.rx_preparations", "pharmacy.rx_lines", "pharmacy.rx_returns", "pharmacy.rx_history", "pharmacy.rx_requests", "supply.balances", "supply.reservations", "supply.movements", "supply.history", "supply.source_bindings", "supply.source_receipts", "emr.order_tasks", "emr.task_receipts", "mpi.reference_uses", "platform.outbox_events"} {
			var data string
			must(db.Raw("SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text)::text,'[]') FROM "+table+" x WHERE facility_id=?", facility).Scan(&data).Error)
			sum := sha256.Sum256([]byte(data))
			out[table] = hex.EncodeToString(sum[:])
		}
		var data string
		must(db.Raw("SELECT coalesce(jsonb_agg(to_jsonb(x) ORDER BY to_jsonb(x)::text)::text,'[]') FROM audit.events x WHERE facility_id=? AND action NOT LIKE 'access.%' AND action NOT IN ('pharmacy.dispensing.case_read','pharmacy.dispensing.list','pharmacy.dispensing.label_read')", facility).Scan(&data).Error)
		sum := sha256.Sum256([]byte(data))
		out["audit.domain"] = hex.EncodeToString(sum[:])
		return out
	}

	t.Run("scope approved policy context and concurrent acceptance", func(t *testing.T) {
		object(call("GET", "cases", nil, nil), 401)
		object(call("GET", "cases", nil, v), 403)
		drug := newDrug("1.000000", "regular")
		order := newOrder(drug, "2.0000")
		in := mutation(map[string]any{"order_id": order.ID, "policy_id": policy["id"], "patient_id": wrongPatient.ID})
		object(call("POST", "cases", in, a), 409)
		in = mutation(map[string]any{"order_id": order.ID, "policy_id": policy["id"], "patient_version": 99})
		object(call("POST", "cases", in, a), 409)
		var wg sync.WaitGroup
		results := make(chan *httptest.ResponseRecorder, 6)
		for range 6 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				results <- call("POST", "cases", mutation(map[string]any{"order_id": order.ID, "policy_id": policy["id"]}), a)
			}()
		}
		wg.Wait()
		close(results)
		winners := 0
		var accepted map[string]any
		for response := range results {
			if response.Code == 201 {
				accepted = item(response, 201)
				winners++
			} else {
				object(response, 409)
			}
		}
		if winners != 1 {
			t.Fatalf("same prescription accepted%d times", winners)
		}
		cid := accepted["id"].(string)
		object(call("GET", "cases/"+cid, nil, d), 200)
		technical := login(pharmacistID)
		for _, suffix := range []string{"", "/context"} {
			object(call("GET", "cases/"+cid+suffix, nil, technical), 200)
			object(call("GET", "cases/"+cid+suffix, nil, v), 403)
		}
		foreignActor := id()
		must(db.Exec(`INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id) VALUES(?,?,?,?,'admin',?,?)`, foreignActor, foreignActor+"@example.test", "Synthetic Foreign Pharmacist", string(passwordHash), foreign, id()).Error)
		foreignSession := login(foreignActor)
		object(call("GET", "cases/"+cid, nil, foreignSession), 404)
		if e := db.Exec("UPDATE pharmacy.dispensing_policies SET name='changed',version=version+1 WHERE id=?", policy["id"]).Error; e == nil {
			t.Fatal("approved dispensing policy content changed")
		}
		qualified.Store(false)
		object(review(cid, nil), 403)
		qualified.Store(true)
	})

	t.Run("review uncertainty and prescriber only substitution preserves original", func(t *testing.T) {
		drugA, drugB := newDrug("1.000000", "regular"), newDrug("1.000000", "regular")
		c := newCase(drugA, "2.0000")
		cid := c["id"].(string)
		object(review(cid, map[string]any{"allergy_status": "unknown", "interaction_status": "risk", "decision": "approved"}), 409)
		item(review(cid, map[string]any{"allergy_status": "unknown", "interaction_status": "risk", "decision": "clarification_required"}), 201)
		clarification := clarify(cid, plan(drugB, "3.0000"))
		decision := mutation(map[string]any{"version": clarification["version"], "reason": reason, "evidence_ref": evidence})
		object(call("POST", "clarifications/"+clarification["id"].(string)+"/approve", decision, a), 403)
		prescriberQualified.Store(false)
		object(call("POST", "clarifications/"+clarification["id"].(string)+"/approve", decision, d), 403)
		prescriberQualified.Store(true)
		approveClarification(clarification)
		current := caseDetail(cid)["item"].(map[string]any)
		effective := current["effective_plan"].(map[string]any)
		if effective["code"] != drugB || current["ordered_quantity"] != "3.0000" {
			t.Fatal("approved effective plan not applied")
		}
		var original emr.Order
		must(db.Where("id=?", c["order_id"]).Take(&original).Error)
		if original.Code != drugA || original.Quantity != "2.0000" {
			t.Fatal("substitution overwrote original EMR order")
		}
		item(review(cid, map[string]any{"allergy_status": "unknown", "interaction_status": "risk", "decision": "approved"}), 201)
		stock := newStock(drugB, "5", "released", 20)
		p := item(prepare(cid, "normal", "1", []map[string]any{allocation(stock, "1", nil)}, nil), 201)
		object(call("POST", "cases/"+cid+"/clarifications", caseMutation(cid, map[string]any{"proposed_plan": plan(drugA, "2"), "reason": reason, "evidence_ref": evidence}), a), 409)
		item(call("POST", "preparations/"+p["id"].(string)+"/cancel", preparationMutation(cid, p["id"].(string), nil), a), 201)
	})

	t.Run("owner safety cannot be downgraded and stale review blocks each clinical step", func(t *testing.T) {
		defer safety.Store(safetyFixture{Version: 1, Status: "reviewed_none", Previous: []map[string]any{}})
		for _, source := range []safetyFixture{
			{Version: 2, Status: "unknown", Previous: []map[string]any{}},
			{Version: 3, Status: "present", Previous: []map[string]any{}},
			{Version: 4, Status: "reviewed_none", Previous: []map[string]any{{"version": 3, "allergy_status": "present"}}},
			{Version: 5, Status: "reviewed_none", Previous: []map[string]any{}, RetainedPositive: true, RetainedCount: 2},
		} {
			safety.Store(source)
			drug := newDrug("1.000000", "regular")
			c := newCase(drug, "1")
			cid := c["id"].(string)
			object(review(cid, nil), 409)
			item(review(cid, map[string]any{"decision": "clarification_required"}), 201)
			approveClarification(clarify(cid, plan(drug, "1")))
			item(review(cid, nil), 201)
			// MPI merge or owner history can add evidence without changing
			// the current safety review version; approval binds the evidence.
			safety.Store(safetyFixture{Version: source.Version, Status: source.Status, Previous: []map[string]any{{"version": source.Version - 1, "allergy_status": "present", "allergies": "SYN_NEW_MERGED_EVIDENCE"}}})
			object(review(cid, nil), 409)
			// A prior approval of the same plan must not unlock newly changed
			// owner evidence merely because the pharmacist says reviewed_none.
			safety.Store(safetyFixture{Version: source.Version + 10, Status: "present", Previous: source.Previous})
			object(review(cid, nil), 409)
		}

		safety.Store(safetyFixture{Version: 20, Status: "reviewed_none", Previous: []map[string]any{}})
		drug := newDrug("1.000000", "regular")
		stock := newStock(drug, "3", "released", 20)
		c := newReviewedCase(drug, "1")
		cid := c["id"].(string)
		safety.Store(safetyFixture{Version: 20, Status: "reviewed_none", Previous: []map[string]any{}, RetainedHash: strings.Repeat("a", 64)})
		object(prepare(cid, "normal", "1", []map[string]any{allocation(stock, "1", nil)}, nil), 409)
		safety.Store(safetyFixture{Version: 20, Status: "reviewed_none", Previous: []map[string]any{{"version": 19, "allergy_status": "present"}}})
		object(prepare(cid, "normal", "1", []map[string]any{allocation(stock, "1", nil)}, nil), 409)
		safety.Store(safetyFixture{Version: 21, Status: "reviewed_none", Previous: []map[string]any{}})
		object(prepare(cid, "normal", "1", []map[string]any{allocation(stock, "1", nil)}, nil), 409)
		item(review(cid, nil), 201)
		p := item(prepare(cid, "normal", "1", []map[string]any{allocation(stock, "1", nil)}, nil), 201)
		pid := p["id"].(string)
		safety.Store(safetyFixture{Version: 21, Status: "reviewed_none", Previous: []map[string]any{}, RetainedHash: strings.Repeat("b", 64)})
		object(call("POST", "preparations/"+pid+"/verify", preparationMutation(cid, pid, map[string]any{"pharmacist_staff_id": checkerStaff, "witness_ref": "SYN_WITNESS_REFERENCE"}), b), 409)
		safety.Store(safetyFixture{Version: 21, Status: "reviewed_none", Previous: []map[string]any{{"version": 19, "allergy_status": "present"}}})
		object(call("POST", "preparations/"+pid+"/verify", preparationMutation(cid, pid, map[string]any{"pharmacist_staff_id": checkerStaff, "witness_ref": "SYN_WITNESS_REFERENCE"}), b), 409)
		safety.Store(safetyFixture{Version: 22, Status: "reviewed_none", Previous: []map[string]any{}})
		object(call("POST", "preparations/"+pid+"/verify", preparationMutation(cid, pid, map[string]any{"pharmacist_staff_id": checkerStaff, "witness_ref": "SYN_WITNESS_REFERENCE"}), b), 409)
		// A fresh review can retain the approved plan while updating the
		// safety version; preparation must still reference its own review.
		item(call("POST", "preparations/"+pid+"/cancel", preparationMutation(cid, pid, nil), a), 201)
		item(review(cid, nil), 201)
		p = item(prepare(cid, "normal", "1", []map[string]any{allocation(stock, "1", nil)}, nil), 201)
		pid = p["id"].(string)
		verify(cid, pid)
		safety.Store(safetyFixture{Version: 22, Status: "reviewed_none", Previous: []map[string]any{}, RetainedHash: strings.Repeat("c", 64)})
		object(call("POST", "preparations/"+pid+"/commit", commitBody(cid, pid), b), 409)
		safety.Store(safetyFixture{Version: 22, Status: "reviewed_none", Previous: []map[string]any{{"version": 19, "allergy_status": "present"}}})
		before := state()
		object(call("POST", "preparations/"+pid+"/commit", commitBody(cid, pid), b), 409)
		if !reflect.DeepEqual(before, state()) {
			t.Fatal("merged prior safety evidence left stock, charge or source-task effects")
		}
		safety.Store(safetyFixture{Version: 23, Status: "reviewed_none", Previous: []map[string]any{}})
		before = state()
		object(call("POST", "preparations/"+pid+"/commit", commitBody(cid, pid), b), 409)
		if !reflect.DeepEqual(before, state()) {
			t.Fatal("stale owner safety left stock, charge or source-task effects")
		}

		safety.Store(safetyFixture{Version: 30, Status: "reviewed_none", Previous: []map[string]any{}})
		c = newCase(drug, "1")
		pending := clarify(c["id"].(string), plan(drug, "1"))
		safety.Store(safetyFixture{Version: 30, Status: "reviewed_none", Previous: []map[string]any{}, RetainedHash: strings.Repeat("d", 64)})
		object(call("POST", "clarifications/"+pending["id"].(string)+"/approve", mutation(map[string]any{"version": pending["version"], "reason": reason, "evidence_ref": evidence}), d), 409)
		safety.Store(safetyFixture{Version: 30, Status: "reviewed_none", Previous: []map[string]any{{"version": 29, "allergy_status": "present"}}})
		object(call("POST", "clarifications/"+pending["id"].(string)+"/approve", mutation(map[string]any{"version": pending["version"], "reason": reason, "evidence_ref": evidence}), d), 409)
		safety.Store(safetyFixture{Version: 30, Status: "reviewed_none", Previous: []map[string]any{}, MissingRetained: true})
		object(review(c["id"].(string), nil), 409)
	})

	t.Run("FEFO cancellation partial dispense exact stock and committed replay", func(t *testing.T) {
		drug := newDrug("12.000000", "regular")
		early := newStock(drug, "18", "released", 10)
		late := newStock(drug, "18", "released", 30)
		c := newReviewedCase(drug, "2")
		cid := c["id"].(string)
		object(prepare(cid, "normal", "0.5000", []map[string]any{allocation(late, "0.5000", nil)}, nil), 409)
		p := item(prepare(cid, "normal", "0.5000", []map[string]any{allocation(late, "0.5000", map[string]any{"fefo_override_reason": "Synthetic explicit FEFO logistics exception"})}, nil), 201)
		if balance(late["id"].(string))["reserved"] != "6.0000" {
			t.Fatal("preparation failed exact base-unit reservation")
		}
		item(call("POST", "preparations/"+p["id"].(string)+"/cancel", preparationMutation(cid, p["id"].(string), nil), a), 201)
		if balance(late["id"].(string))["reserved"] != "0.0000" {
			t.Fatal("cancellation left reservation")
		}
		cancelledCase := caseDetail(cid)["item"].(map[string]any)
		var afterCancelTask emr.Task
		must(db.Where("order_id=?", c["order_id"]).Take(&afterCancelTask).Error)
		if cancelledCase["status"] != "reviewed" || cancelledCase["committed_quantity"] != "0.0000" || afterCancelTask.Status != "started" || afterCancelTask.Version != 3 || balance(late["id"].(string))["on_hand"] != "18.0000" {
			t.Fatal("canceling only preparation failed reviewed status or rewound physical/task evidence")
		}
		p = item(prepare(cid, "normal", "0.5000", []map[string]any{allocation(early, "0.5000", nil)}, nil), 201)
		pid := p["id"].(string)
		another := item(prepare(cid, "normal", "0.2500", []map[string]any{allocation(early, "0.2500", nil)}, nil), 201)
		item(call("POST", "preparations/"+another["id"].(string)+"/cancel", preparationMutation(cid, another["id"].(string), nil), a), 201)
		cancelledCase = caseDetail(cid)["item"].(map[string]any)
		must(db.Where("order_id=?", c["order_id"]).Take(&afterCancelTask).Error)
		if cancelledCase["status"] != "preparing" || balance(early["id"].(string))["reserved"] != "6.0000" || afterCancelTask.Status != "started" || afterCancelTask.Version != 3 {
			t.Fatal("canceling one of multiple preparations hid remaining preparation or rewound task")
		}
		pendingFirst := item(prepare(cid, "normal", "0.2500", []map[string]any{allocation(early, "0.2500", nil)}, nil), 201)
		pendingSecond := item(prepare(cid, "normal", "0.2500", []map[string]any{allocation(early, "0.2500", nil)}, nil), 201)
		object(call("POST", "preparations/"+pid+"/verify", preparationMutation(cid, pid, map[string]any{"pharmacist_staff_id": staff, "witness_ref": "SYN_WITNESS"}), a), 403)
		verify(cid, pid)
		before := effectCount("synthetic.pharmacy.charged")
		firstPID := pid
		input := commitBody(cid, pid)
		var wg sync.WaitGroup
		results := make(chan *httptest.ResponseRecorder, 4)
		for range 4 {
			wg.Add(1)
			go func() { defer wg.Done(); results <- call("POST", "preparations/"+pid+"/commit", input, b) }()
		}
		wg.Wait()
		close(results)
		fresh := 0
		for response := range results {
			if response.Code == 201 {
				fresh++
			} else {
				object(response, 200)
			}
		}
		if fresh != 1 {
			t.Fatalf("commit retry fresh effects%d", fresh)
		}
		if effectCount("synthetic.pharmacy.charged") != before+1 || balance(early["id"].(string))["on_hand"] != "12.0000" {
			t.Fatal("retry duplicated charge or issue")
		}
		changed := map[string]any{}
		for key, value := range input {
			changed[key] = value
		}
		changed["recipient_name"] = "Different Synthetic Recipient"
		object(call("POST", "preparations/"+firstPID+"/commit", changed, b), 409)
		if effectCount("synthetic.pharmacy.charged") != before+1 {
			t.Fatal("changed replay payload created a new charge")
		}
		current := caseDetail(cid)["item"].(map[string]any)
		if current["status"] != "preparing" || current["committed_quantity"] != "0.5000" {
			t.Fatal("partial fulfillment hid other active preparations or lost gross output")
		}
		var task emr.Task
		must(db.Where("order_id=?", c["order_id"]).Take(&task).Error)
		if task.Status != "started" {
			t.Fatal("partial dispense prematurely completed task")
		}
		item(call("POST", "preparations/"+pendingFirst["id"].(string)+"/cancel", preparationMutation(cid, pendingFirst["id"].(string), nil), a), 201)
		cancelledCase = caseDetail(cid)["item"].(map[string]any)
		must(db.Where("order_id=?", c["order_id"]).Take(&afterCancelTask).Error)
		if cancelledCase["status"] != "preparing" || cancelledCase["committed_quantity"] != "0.5000" || balance(early["id"].(string))["reserved"] != "3.0000" || afterCancelTask.Status != "started" || afterCancelTask.Version != 3 {
			t.Fatal("canceling after partial commit hid another active preparation")
		}
		item(call("POST", "preparations/"+pendingSecond["id"].(string)+"/cancel", preparationMutation(cid, pendingSecond["id"].(string), nil), a), 201)
		cancelledCase = caseDetail(cid)["item"].(map[string]any)
		must(db.Where("order_id=?", c["order_id"]).Take(&afterCancelTask).Error)
		if cancelledCase["status"] != "partial" || cancelledCase["committed_quantity"] != "0.5000" || balance(early["id"].(string))["on_hand"] != "12.0000" || balance(early["id"].(string))["reserved"] != "0.0000" || afterCancelTask.Status != "started" || afterCancelTask.Version != 3 || effectCount("synthetic.pharmacy.charged") != before+1 {
			t.Fatal("canceling last partial preparation changed authorized output, charge or task evidence")
		}
		p = item(prepare(cid, "normal", "1.5000", []map[string]any{allocation(early, "1.0000", nil), allocation(late, "0.5000", nil)}, nil), 201)
		pid = p["id"].(string)
		verify(cid, pid)
		commit(cid, pid)
		current = caseDetail(cid)["item"].(map[string]any)
		if current["status"] != "completed" || current["committed_quantity"] != "2.0000" {
			t.Fatal("full remainder did not complete prescription")
		}
		visitRefs, err := VisitChargeRefs(ctx, db, facility, encounter.ID)
		must(err)
		lines := map[string]int{}
		for _, ref := range visitRefs {
			if ref.SourceDomain == "pharmacy.dispensing" && ref.ChargeID == ref.SourceKey {
				lines[ref.SourceKey]++
			}
		}
		for _, prepID := range []string{firstPID, pid} {
			for _, line := range prepLines(cid, prepID) {
				if lines[line["id"].(string)] != 1 {
					t.Fatal("journey must count each committed line exactly once across partial fills and retries")
				}
			}
		}
		must(db.Where("order_id=?", c["order_id"]).Take(&task).Error)
		if task.Status != "completed" || task.Version != 4 {
			t.Fatal("EMR source task transitions duplicated or failed")
		}
		if label := call("GET", "preparations/"+pid+"/label", nil, a); label.Code != 200 || !strings.Contains(label.Body.String(), patient.MRN) || !strings.Contains(label.Body.String(), drug) {
			t.Fatal("protected dispense label lacks source identifiers")
		}
		qualified.Store(false)
		object(call("POST", "preparations/"+firstPID+"/commit", input, b), 403)
		qualified.Store(true)
	})

	t.Run("last stock concurrency controlled witness and blocked source", func(t *testing.T) {
		drug := newDrug("1.000000", "narcotic")
		batch := newStock(drug, "1", "released", 20)
		first, second := newReviewedCase(drug, "1"), newReviewedCase(drug, "1")
		var wg sync.WaitGroup
		results := make(chan *httptest.ResponseRecorder, 2)
		for _, c := range []map[string]any{first, second} {
			wg.Add(1)
			go func(cid string) {
				defer wg.Done()
				results <- prepare(cid, "normal", "1", []map[string]any{allocation(batch, "1", nil)}, nil)
			}(c["id"].(string))
		}
		wg.Wait()
		close(results)
		var prep map[string]any
		fresh := 0
		for response := range results {
			if response.Code == 201 {
				prep = item(response, 201)
				fresh++
			} else {
				object(response, 409)
			}
		}
		if fresh != 1 {
			t.Fatal("last stock had multiple preparation winners")
		}
		cid, pid := prep["case_id"].(string), prep["id"].(string)
		object(call("POST", "preparations/"+pid+"/verify", preparationMutation(cid, pid, map[string]any{"pharmacist_staff_id": checkerStaff, "witness_ref": ""}), b), 422)
		verify(cid, pid)
		input := commitBody(cid, pid)
		input["witness_ref"] = ""
		object(call("POST", "preparations/"+pid+"/commit", input, b), 422)
		commit(cid, pid)
		for _, status := range []string{"expired", "quarantine"} {
			code := newDrug("1.000000", "regular")
			days := 10
			batchStatus := "quarantine"
			if status == "expired" {
				days = -1
			}
			stock := newStock(code, "1", batchStatus, days)
			c := newReviewedCase(code, "1")
			object(prepare(c["id"].(string), "normal", "1", []map[string]any{allocation(stock, "1", nil)}, nil), 409)
		}
	})

	t.Run("stock selection and final validation reach eligible batch after first page", func(t *testing.T) {
		drug := newDrug("1.000000", "regular")
		for range 100 {
			newStock(drug, "1", "quarantine", 10)
		}
		tail := newStock(drug, "1", "released", 30)
		must(db.Transaction(func(tx *gorm.DB) error {
			first, err := inventory.ListDispensingStock(ctx, tx, facility, drug, 100, 0)
			if err != nil {
				return err
			}
			if len(first) != 100 {
				t.Fatal("fixture first owner page is not full")
			}
			for _, row := range first {
				if row.BatchID == tail["id"] || !row.Blocked {
					t.Fatal("fixture first page did not contain only blocked history")
				}
			}
			second, err := inventory.ListDispensingStock(ctx, tx, facility, drug, 100, 100)
			if err != nil {
				return err
			}
			if len(second) != 1 || second[0].BatchID != tail["id"] || second[0].Blocked {
				t.Fatal("eligible tail owner page missing")
			}
			return nil
		}))
		c := newReviewedCase(drug, "1")
		cid := c["id"].(string)
		p := item(prepare(cid, "normal", "1", []map[string]any{allocation(tail, "1", nil)}, nil), 201)
		pid := p["id"].(string)
		verify(cid, pid)
		commit(cid, pid)
		if balance(tail["id"].(string))["on_hand"] != "0.0000" || caseDetail(cid)["item"].(map[string]any)["status"] != "completed" {
			t.Fatal("eligible tail stock was inaccessible at prepare/verify/commit")
		}
	})

	t.Run("return quarantine recall trace disposal and medication event evidence", func(t *testing.T) {
		drug := newDrug("1.000000", "regular")
		stock := newStock(drug, "3", "released", 20)
		c, line := completeOne(drug, "1", stock)
		cid := c["id"].(string)
		ret := func(qty string) *httptest.ResponseRecorder {
			return call("POST", "cases/"+cid+"/returns", caseMutation(cid, map[string]any{"pharmacist_staff_id": staff, "line_id": line["id"], "quantity": qty, "returned_at": time.Now().UTC(), "reason": reason, "evidence_ref": evidence}), a)
		}
		returned := item(ret("0.2500"), 201)
		if returned["financial_status"] != "pending_review" || balance(stock["id"].(string))["available"] != "0.0000" {
			t.Fatal("return was treated as usable or settled money")
		}
		object(ret("0.8000"), 409)
		item(ret("0.7500"), 201)
		current := caseDetail(cid)["item"].(map[string]any)
		if current["committed_quantity"] != "1.0000" || current["returned_quantity"] != "1.0000" {
			t.Fatal("returns changed original gross authorization accounting")
		}
		object(prepare(cid, "normal", "0.1000", []map[string]any{allocation(stock, "0.1000", nil)}, nil), 409)
		trace := object(call("GET", "traces?batch_id="+stock["id"].(string), nil, a), 200)
		encoded, _ := json.Marshal(trace)
		if !strings.Contains(string(encoded), patient.ID) || !strings.Contains(string(encoded), line["id"].(string)) {
			t.Fatal("batch patient trace lost dispense source")
		}
		batch := object(call("GET", "supply/batches/"+stock["id"].(string), nil, a), 200)["item"].(map[string]any)
		item(call("POST", "recalls", map[string]any{"idempotency_key": id(), "policy_id": policy["id"], "pharmacist_staff_id": staff, "batch_id": stock["id"], "version": batch["version"], "reason": reason, "evidence_ref": evidence}, a), 201)
		bal := balance(stock["id"].(string))
		disposal := item(call("POST", "disposals", map[string]any{"idempotency_key": id(), "policy_id": policy["id"], "pharmacist_staff_id": staff, "batch_id": stock["id"], "location_id": location["id"], "base_quantity": "1", "balance_version": bal["version"], "reason": reason, "evidence_ref": evidence, "witness_ref": "SYN_DISPOSAL_WITNESS"}, a), 201)
		approval := map[string]any{"idempotency_key": id(), "version": disposal["version"], "pharmacist_staff_id": staff, "reason": reason, "evidence_ref": evidence, "witness_ref": "SYN_DISPOSAL_WITNESS"}
		object(call("POST", "disposals/"+disposal["id"].(string)+"/approve", approval, a), 403)
		approval["pharmacist_staff_id"] = checkerStaff
		approval["idempotency_key"] = id()
		item(call("POST", "disposals/"+disposal["id"].(string)+"/approve", approval, b), 201)
		if balance(stock["id"].(string))["on_hand"] != "2.0000" {
			t.Fatal("approved disposal did not remove one blocked unit")
		}
		item(call("POST", "cases/"+cid+"/reconciliations", caseMutation(cid, map[string]any{"pharmacist_staff_id": staff, "event": "discharge", "medications": []map[string]any{{"code": drug, "name": "Synthetic Medicine", "instructions": "Synthetic source directions", "action": "hold", "source_ref": "SYN_RECON_SOURCE"}}, "reason": reason, "evidence_ref": evidence}), a), 201)
		before := effectCount("synthetic.pharmacy.adverse")
		item(call("POST", "cases/"+cid+"/adverse-reactions", caseMutation(cid, map[string]any{"pharmacist_staff_id": staff, "summary": "Synthetic suspected reaction", "description": "SYN_PRIVATE_ADVERSE_DESCRIPTION", "severity": "moderate", "occurred_at": time.Now().UTC(), "reason": reason, "evidence_ref": evidence}), a), 201)
		if effectCount("synthetic.pharmacy.adverse") != before+1 {
			t.Fatal("adverse report missing same-transaction Quality evidence")
		}
		reconciled := object(call("GET", "supply/reconciliation", nil, a), 200)
		if reconciled["consistent"] != true {
			t.Fatal("return/disposal lost stock ledger consistency")
		}
	})

	t.Run("partial compound issues proportional ingredients without extra output charge", func(t *testing.T) {
		drugA, drugB := newDrug("12.000000", "regular"), newDrug("0.500000", "regular")
		batchA, batchB := newStock(drugA, "20", "released", 20), newStock(drugB, "20", "released", 20)
		c := newCase(drugA, "2")
		cid := c["id"].(string)
		total := []map[string]any{
			{"code": drugA, "quantity": "3.0000", "unit": "SYN_PACK", "instructions": "Synthetic approved A"},
			{"code": drugB, "quantity": "5.0000", "unit": "SYN_PACK", "instructions": "Synthetic approved B"},
		}
		proposed := plan(drugA, "2")
		proposed["components"], proposed["yield"] = total, "2.0000"
		approveClarification(clarify(cid, proposed))
		item(review(cid, nil), 201)
		allocations := []map[string]any{allocation(batchA, "0.7500", map[string]any{"component_code": drugA}), allocation(batchB, "1.2500", map[string]any{"component_code": drugB})}
		extra := map[string]any{"components": total, "yield": "0.5000", "beyond_use_at": time.Now().UTC().Add(time.Hour)}
		before := state()
		object(prepare(cid, "compound", "0.5000", allocations, extra), 409)
		if !reflect.DeepEqual(before, state()) {
			t.Fatal("unscaled partial recipe left stock or source effects")
		}
		extra["components"] = []map[string]any{
			{"code": drugA, "quantity": "0.7500", "unit": "SYN_PACK", "instructions": "Synthetic approved A"},
			{"code": drugB, "quantity": "1.2500", "unit": "SYN_PACK", "instructions": "Synthetic approved B"},
		}
		p := item(prepare(cid, "compound", "0.5000", allocations, extra), 201)
		pid := p["id"].(string)
		if balance(batchA["id"].(string))["reserved"] != "9.0000" || balance(batchB["id"].(string))["reserved"] != "0.6250" {
			t.Fatal("partial compound did not reserve exact source base units")
		}
		verify(cid, pid)
		charges := effectCount("synthetic.pharmacy.charged")
		commit(cid, pid)
		if effectCount("synthetic.pharmacy.charged") != charges+2 {
			t.Fatal("partial compound created an extra output charge or omitted ingredient charge")
		}
		if balance(batchA["id"].(string))["on_hand"] != "11.0000" || balance(batchB["id"].(string))["on_hand"] != "19.3750" {
			t.Fatal("partial compound did not issue exact proportional stock")
		}
		current := caseDetail(cid)["item"].(map[string]any)
		if current["committed_quantity"] != "0.5000" || current["status"] != "partial" {
			t.Fatal("compound authorization counted ingredients instead of output")
		}
		var ingredientA map[string]any
		for _, line := range prepLines(cid, pid) {
			if line["code"] == drugA {
				ingredientA = line
			}
		}
		if ingredientA == nil {
			t.Fatal("compound ingredient source line missing")
		}
		item(call("POST", "cases/"+cid+"/returns", caseMutation(cid, map[string]any{"pharmacist_staff_id": staff, "line_id": ingredientA["id"], "quantity": "0.2500", "returned_at": time.Now().UTC(), "reason": reason, "evidence_ref": evidence}), a), 201)
		current = caseDetail(cid)["item"].(map[string]any)
		if current["committed_quantity"] != "0.5000" || current["returned_quantity"] != "0.0000" || balance(batchA["id"].(string))["on_hand"] != "14.0000" {
			t.Fatal("ingredient return was mixed into output quantity or lost exact physical stock")
		}
	})

	t.Run("two ingredient compound proportional stock charge and full rollback", func(t *testing.T) {
		newCompound := func() (map[string]any, map[string]any, map[string]any, map[string]any) {
			aCode, bCode := newDrug("1.000000", "regular"), newDrug("1.000000", "regular")
			aBatch, bBatch := newStock(aCode, "10", "released", 20), newStock(bCode, "10", "released", 20)
			c := newCase(aCode, "1")
			cid := c["id"].(string)
			components := []map[string]any{{"code": aCode, "quantity": "2.0000", "unit": "SYN_PACK", "instructions": "Synthetic component A"}, {"code": bCode, "quantity": "3.0000", "unit": "SYN_PACK", "instructions": "Synthetic component B"}}
			proposed := plan(aCode, "1")
			proposed["components"] = components
			proposed["yield"] = "1.0000"
			approveClarification(clarify(cid, proposed))
			item(review(cid, nil), 201)
			p := item(prepare(cid, "compound", "1", []map[string]any{allocation(aBatch, "2", map[string]any{"component_code": aCode}), allocation(bBatch, "3", map[string]any{"component_code": bCode})}, map[string]any{"components": components, "yield": "1.0000", "beyond_use_at": time.Now().UTC().Add(time.Hour)}), 201)
			verify(cid, p["id"].(string))
			return c, p, aBatch, bBatch
		}
		for _, failure := range []string{"second_charge", "task", "audit", "outbox", "request"} {
			c, p, batchA, batchB := newCompound()
			cid, pid := c["id"].(string), p["id"].(string)
			before := state()
			originalCharge := svc.ports.CaptureDrug
			callback := "synthetic_pharmacy_failure_" + failure
			var calls atomic.Int64
			switch failure {
			case "second_charge":
				svc.ports.CaptureDrug = func(ctx context.Context, tx *gorm.DB, f string, in pharmacyapi.DispenseChargeInput, a, req string) (json.RawMessage, error) {
					if calls.Add(1) == 2 {
						return nil, errors.New("synthetic second ingredient charge failure")
					}
					return originalCharge(ctx, tx, f, in, a, req)
				}
			case "audit", "request", "task":
				must(db.Callback().Create().Before("gorm:create").Register(callback, func(tx *gorm.DB) {
					match := tx.Statement.Table == "pharmacy.rx_requests" || tx.Statement.Schema != nil && tx.Statement.Schema.Table == "pharmacy.rx_requests"
					if failure == "task" {
						match = tx.Statement.Table == "emr.task_receipts" || tx.Statement.Schema != nil && tx.Statement.Schema.Table == "emr.task_receipts"
					}
					if failure == "audit" {
						e, ok := tx.Statement.Dest.(*audit.Event)
						match = ok && strings.HasPrefix(e.Action, "pharmacy.dispensing.") && strings.Contains(e.Action, "commit")
					}
					if match {
						tx.AddError(errors.New("synthetic dispensing persistence failure"))
					}
				}))
			case "outbox":
				must(db.Callback().Raw().Before("gorm:raw").Register(callback, func(tx *gorm.DB) {
					if strings.Contains(tx.Statement.SQL.String(), "INSERT INTO platform.outbox_events") {
						for _, value := range tx.Statement.Vars {
							if kind, ok := value.(string); ok && kind == "pharmacy.dispensing.preparation_commit.v1" {
								tx.AddError(errors.New("synthetic late outbox failure"))
							}
						}
					}
				}))
			}
			response := call("POST", "preparations/"+pid+"/commit", commitBody(cid, pid), b)
			svc.ports.CaptureDrug = originalCharge
			if failure == "audit" || failure == "request" || failure == "task" {
				must(db.Callback().Create().Remove(callback))
			}
			if failure == "outbox" {
				must(db.Callback().Raw().Remove(callback))
			}
			object(response, 503)
			if !reflect.DeepEqual(before, state()) {
				t.Fatalf("%s failure left pharmacy/Supply/EMR/MPI/audit/outbox effects", failure)
			}
			if balance(batchA["id"].(string))["on_hand"] != "10.0000" || balance(batchB["id"].(string))["reserved"] != "3.0000" {
				t.Fatal("failed compound commit left stock issue")
			}
		}
		c, p, aBatch, bBatch := newCompound()
		cid, pid := c["id"].(string), p["id"].(string)
		before := effectCount("synthetic.pharmacy.charged")
		commit(cid, pid)
		if effectCount("synthetic.pharmacy.charged") != before+2 {
			t.Fatal("compound did not charge exactly the two actual ingredients")
		}
		if balance(aBatch["id"].(string))["on_hand"] != "8.0000" || balance(bBatch["id"].(string))["on_hand"] != "7.0000" {
			t.Fatal("compound stock not issued proportionally")
		}
		if e := db.Exec("UPDATE pharmacy.rx_preparations SET status='prepared',version=version+1 WHERE id=?", pid).Error; e == nil {
			t.Fatal("runtime reopened committed preparation")
		}
		if e := db.Exec("DELETE FROM pharmacy.rx_history WHERE facility_id=?", facility).Error; e == nil {
			t.Fatal("runtime deleted pharmacy evidence")
		}
		for _, marker := range []string{patient.Name, evidence, "SYN_PRIVATE_REVIEW_FINDINGS", "SYN_PRIVATE_ADVERSE_DESCRIPTION", "SYN_NEW_MERGED_EVIDENCE"} {
			for _, check := range []struct{ table, field string }{{"audit.events", "details"}, {"platform.outbox_events", "payload"}} {
				var n int64
				must(db.Table(check.table).Where("facility_id=? AND "+check.field+"::text LIKE ?", facility, "%"+marker+"%").Count(&n).Error)
				if n != 0 {
					t.Fatal("private clinical/evidence text leaked into generic event metadata")
				}
			}
		}
	})
}
