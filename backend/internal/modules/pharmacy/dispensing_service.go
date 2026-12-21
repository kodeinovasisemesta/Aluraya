package pharmacy

import (
	emrapi "aluraya/backend/internal/modules/emr/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	pharmacyapi "aluraya/backend/internal/modules/pharmacy/api"
	supplyapi "aluraya/backend/internal/modules/supply/api"
	"aluraya/backend/internal/platform/audit"
	amount "aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/platform/outbox"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"math/big"
	"strings"
	"time"
)

type DispensingPorts struct {
	CareUsedQuantity func(context.Context, *gorm.DB, string, string) (string, error)
	LookupOrder      func(context.Context, *gorm.DB, string, string) (json.RawMessage, error)
	ListOrders       func(context.Context, *gorm.DB, string, int, int) ([]json.RawMessage, error)
	// PaymentFlags and PayerCovered feed the payment marker of the queue (D1).
	PaymentFlags         func(context.Context, *gorm.DB, string, []string) (map[string]string, error)
	PayerCovered         func(context.Context, *gorm.DB, string, []string) (map[string]bool, error)
	ResolveDrug          func(context.Context, *gorm.DB, string, string, time.Time) (json.RawMessage, error)
	ResolveTemplate      func(context.Context, *gorm.DB, string, string) (json.RawMessage, error)
	ResolveCatalog       func(context.Context, *gorm.DB, string, string, string, time.Time) (json.RawMessage, error)
	ListReferences       func(context.Context, *gorm.DB, string, string, time.Time, int, int) ([]json.RawMessage, error)
	ListStock            func(context.Context, *gorm.DB, string, string, int, int) ([]json.RawMessage, error)
	AuthorizePharmacist  func(context.Context, *gorm.DB, string, string, string, string, string, time.Time) (json.RawMessage, error)
	AuthorizePrescriber  func(context.Context, *gorm.DB, string, string, string) error
	MPIResolver          mpiapi.Resolver
	MPIReferences        mpiapi.ReferenceRecorder
	MPIIdentitySnapshots mpiapi.Snapshotter
	Inventory            supplyapi.Recorder
	Tasks                emrapi.TaskRecorder
	CaptureDrug          func(context.Context, *gorm.DB, string, pharmacyapi.DispenseChargeInput, string, string) (json.RawMessage, error)
	RecallBatch          func(context.Context, *gorm.DB, string, pharmacyapi.BatchActionInput, string, string) (json.RawMessage, error)
	DestroyStock         func(context.Context, *gorm.DB, string, pharmacyapi.DestroyInput, string, string) (json.RawMessage, error)
	ReportAdverse        func(context.Context, *gorm.DB, string, pharmacyapi.AdverseInput, string, string) (json.RawMessage, error)
}
type DispensingService struct {
	db    *gorm.DB
	ports DispensingPorts
	now   func() time.Time
}

func NewDispensing(db *gorm.DB, p DispensingPorts) *DispensingService {
	return &DispensingService{db: db, ports: p, now: func() time.Time { return time.Now().UTC() }}
}

type dispensingProblem struct {
	Status        int
	Code, Message string
}

func (e *dispensingProblem) Error() string { return e.Code }
func dInvalid(m string) error              { return &dispensingProblem{422, "INVALID_DISPENSING_DATA", m} }
func dConflict(m string) error             { return &dispensingProblem{409, "DISPENSING_CONFLICT", m} }
func dForbidden(m string) error            { return &dispensingProblem{403, "DISPENSING_FORBIDDEN", m} }
func dID() string {
	id, e := audit.NewID()
	if e != nil {
		panic("secure ID unavailable")
	}
	return id
}
func dRaw(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
func dHash(v any) string {
	b := dRaw(v)
	var obj any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if d.Decode(&obj) == nil {
		b = dRaw(obj)
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func dTx(tx *gorm.DB) bool {
	if tx == nil || tx.Statement == nil {
		return false
	}
	_, ok := tx.Statement.ConnPool.(gorm.TxCommitter)
	return ok
}
func dVersion(got, want int64) error {
	if want < 1 {
		return dInvalid("Versi wajib diisi.")
	}
	if got != want {
		return dConflict("Data berubah; muat ulang konteks dan versi.")
	}
	return nil
}
func dQuantity(q string, zero bool) (amount.Decimal, error) {
	v, e := amount.Parse(q)
	if e != nil || v.Sign() < 0 || !zero && v.IsZero() {
		return v, dInvalid("Kuantitas harus string desimal positif maksimum empat pecahan.")
	}
	return v, nil
}
func pharmacyBaseQuantity(q, factor string) (amount.Decimal, error) {
	qv, e := dQuantity(q, false)
	if e != nil {
		return amount.Decimal{}, e
	}
	if !positiveDecimal(factor) {
		return amount.Decimal{}, dInvalid("Faktor konversi sumber tidak valid.")
	}
	a, _ := new(big.Rat).SetString(qv.String())
	b, _ := new(big.Rat).SetString(factor)
	a.Mul(a, b)
	return exactRxDecimal(a)
}
func pharmacyRecipeQuantity(component, output, total string) (amount.Decimal, error) {
	a, e := dQuantity(component, false)
	if e != nil {
		return amount.Decimal{}, e
	}
	b, e := dQuantity(output, false)
	if e != nil {
		return amount.Decimal{}, e
	}
	c, e := dQuantity(total, false)
	if e != nil {
		return amount.Decimal{}, e
	}
	r, _ := new(big.Rat).SetString(a.String())
	rb, _ := new(big.Rat).SetString(b.String())
	rc, _ := new(big.Rat).SetString(c.String())
	r.Mul(r, rb)
	r.Quo(r, rc)
	return exactRxDecimal(r)
}
func exactRxDecimal(r *big.Rat) (amount.Decimal, error) {
	scaled := new(big.Rat).Mul(r, big.NewRat(10000, 1))
	if !scaled.IsInt() {
		return amount.Decimal{}, dInvalid("Konversi/resep tidak tepat pada empat pecahan; pembulatan stok tidak diperbolehkan.")
	}
	v, e := amount.Parse(r.FloatString(4))
	if e != nil || v.Sign() <= 0 {
		return v, dInvalid("Hasil konversi di luar batas numeric(20,4).")
	}
	return v, nil
}
func dEvidence(reason, evidence string) error {
	if !textOK(reason, 10, 1000) || !textOK(evidence, 3, 500) {
		return dInvalid("Alasan minimal10 dan referensi bukti wajib diisi.")
	}
	return nil
}
func (s *DispensingService) lock(ctx context.Context, tx *gorm.DB, p identityapi.Principal) error {
	if !dTx(tx) || !uuid.MatchString(p.ID) || !uuid.MatchString(p.FacilityID) {
		return dInvalid("Transaksi aktif dan actor/fasilitas sah wajib digunakan.")
	}
	for _, prefix := range []string{"emr:", "pharmacy-dispensing:", "supply:", "revenue-billing:"} {
		if e := tx.WithContext(ctx).Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?,0))`, prefix+strings.ToLower(p.FacilityID)).Error; e != nil {
			return e
		}
	}
	if e := identityapi.ValidateUser(ctx, tx, p.FacilityID, p.ID); e != nil {
		return dForbidden("Akun petugas tidak aktif.")
	}
	return nil
}

type rxRequest struct {
	FacilityID, ActorID, Operation, RequestKey, PayloadHash string
	Result                                                  json.RawMessage `gorm:"type:jsonb"`
	CreatedAt                                               time.Time
}

func (rxRequest) TableName() string { return "pharmacy.rx_requests" }
func (s *DispensingService) operation(ctx context.Context, p identityapi.Principal, op, key string, input any, guard func(*gorm.DB) error, fn func(*gorm.DB) (any, error)) (json.RawMessage, bool, error) {
	if !textOK(key, 8, 128) || strings.ContainsAny(key, "\r\n\x00") {
		return nil, false, dInvalid("Key idempotensi stabil8–128 karakter wajib diisi.")
	}
	var result json.RawMessage
	replay := false
	hash := dHash(input)
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := s.lock(ctx, tx, p); e != nil {
			return e
		}
		if guard != nil {
			if e := guard(tx); e != nil {
				return e
			}
		}
		var old rxRequest
		e := tx.Where("facility_id=? AND actor_id=? AND operation=? AND request_key=?", p.FacilityID, p.ID, op, key).Take(&old).Error
		if e == nil {
			if old.PayloadHash != hash {
				return dConflict("Key idempotensi digunakan untuk payload berbeda.")
			}
			result = old.Result
			replay = true
			return s.audit(ctx, tx, p, "pharmacy.dispensing.replayed", "request", "", "")
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		v, e := fn(tx)
		if e != nil {
			return e
		}
		result = dRaw(v)
		return tx.Create(&rxRequest{FacilityID: p.FacilityID, ActorID: p.ID, Operation: op, RequestKey: key, PayloadHash: hash, Result: result, CreatedAt: s.now()}).Error
	})
	return result, replay, e
}
func (s *DispensingService) audit(ctx context.Context, tx *gorm.DB, p identityapi.Principal, action, kind, id, req string) error {
	return audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: kind, ObjectID: id, Outcome: "success", RequestID: req})
}
func (s *DispensingService) history(ctx context.Context, tx *gorm.DB, p identityapi.Principal, caseID *string, kind, id string, v int64, action string, obj any, reason, evidence, req string) error {
	h := RxHistory{ID: dID(), FacilityID: p.FacilityID, CaseID: caseID, ObjectType: kind, ObjectID: id, Version: v, Action: action, Snapshot: dRaw(obj), Reason: reason, EvidenceRef: evidence, ActorID: p.ID, OccurredAt: s.now()}
	if e := tx.Create(&h).Error; e != nil {
		return e
	}
	if e := s.audit(ctx, tx, p, "pharmacy.dispensing."+action, kind, id, req); e != nil {
		return e
	}
	_, e := outbox.Enqueue(ctx, tx, outbox.Input{FacilityID: p.FacilityID, Kind: "pharmacy.dispensing." + strings.ReplaceAll(action, "-", "_") + ".v1", SourceKey: h.ID, Payload: dRaw(map[string]any{"object_id": id, "object_type": kind, "version": v, "action": action})})
	return e
}

type RxContext struct {
	PatientID         string `json:"patient_id"`
	PatientVersion    int64  `json:"patient_version"`
	EncounterVersion  int64  `json:"encounter_version"`
	IdentityConfirmed bool   `json:"identity_confirmed"`
}
type rxOrder struct {
	InstructionStatus    string           `json:"instruction_status"`
	InstructionVersion   int64            `json:"instruction_version"`
	ID                   string           `json:"id"`
	EncounterID          string           `json:"encounter_id"`
	OriginalPatientID    string           `json:"original_patient_id"`
	CanonicalPatientID   string           `json:"canonical_patient_id"`
	Kind                 string           `json:"kind"`
	Code                 string           `json:"code"`
	Quantity             string           `json:"quantity"`
	Status               string           `json:"status"`
	Version              int64            `json:"version"`
	EncounterVersion     int64            `json:"encounter_version"`
	AdministrativeStatus string           `json:"administrative_status"`
	SourceSnapshot       json.RawMessage  `json:"source_snapshot"`
	AllergySnapshot      json.RawMessage  `json:"allergy_snapshot"`
	RetainedSafety       json.RawMessage  `json:"retained_safety"`
	Prescription         PrescriptionPlan `json:"prescription"`
	Task                 struct {
		ID      string `json:"id"`
		Status  string `json:"status"`
		Version int64  `json:"version"`
	} `json:"task"`
}

func (s *DispensingService) order(ctx context.Context, tx *gorm.DB, fac, id string) (rxOrder, json.RawMessage, error) {
	var v rxOrder
	if !uuid.MatchString(id) || s.ports.LookupOrder == nil {
		return v, nil, dInvalid("Owner resep belum tersedia.")
	}
	data, e := s.ports.LookupOrder(ctx, tx, fac, id)
	if e != nil {
		return v, nil, e
	}
	if e = json.Unmarshal(data, &v); e != nil {
		return v, nil, e
	}
	if v.Kind != "prescription" || !uuid.MatchString(v.Task.ID) || !uuid.MatchString(v.OriginalPatientID) {
		return v, nil, dInvalid("Sumber order bukan e-resep yang sah.")
	}
	return v, data, nil
}
func (s *DispensingService) context(ctx context.Context, tx *gorm.DB, fac string, o rxOrder, in *RxContext) (mpiapi.IdentitySnapshot, error) {
	var snap mpiapi.IdentitySnapshot
	if s.ports.MPIResolver == nil || s.ports.MPIIdentitySnapshots == nil {
		return snap, dInvalid("Owner identitas belum tersedia.")
	}
	r, e := s.ports.MPIResolver.ResolveReference(ctx, tx, fac, o.OriginalPatientID)
	if e != nil {
		return snap, e
	}
	if in != nil {
		if !in.IdentityConfirmed || !strings.EqualFold(in.PatientID, o.OriginalPatientID) && !strings.EqualFold(in.PatientID, r.CanonicalPatientID) || in.PatientVersion != r.Version || in.EncounterVersion != o.EncounterVersion {
			return snap, dConflict("Identitas/kunjungan berubah atau belum dikonfirmasi.")
		}
		if o.Status != "submitted" || o.AdministrativeStatus == "cancelled" {
			return snap, dConflict("Resep atau kunjungan tidak aktif.")
		}
	}
	return s.ports.MPIIdentitySnapshots.SnapshotReference(ctx, tx, fac, o.OriginalPatientID)
}
func (s *DispensingService) caseByID(ctx context.Context, tx *gorm.DB, fac, id string) (RxCase, error) {
	var c RxCase
	if !uuid.MatchString(id) {
		return c, dInvalid("ID kasus tidak sah.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", fac, id).Take(&c).Error
	return c, e
}
func (s *DispensingService) authorizeCase(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in *RxContext) (RxCase, rxOrder, error) {
	c, e := s.caseByID(ctx, tx, p.FacilityID, id)
	if e != nil {
		return c, rxOrder{}, e
	}
	o, _, e := s.order(ctx, tx, p.FacilityID, c.OrderID)
	if e != nil {
		return c, o, e
	}
	snap, e := s.context(ctx, tx, p.FacilityID, o, in)
	if e != nil {
		return c, o, e
	}
	if p.Role != "admin" {
		if s.ports.AuthorizePrescriber == nil || s.ports.AuthorizePrescriber(ctx, tx, p.FacilityID, p.ID, c.EncounterID) != nil {
			return c, o, dForbidden("Akses resep hanya untuk petugas berwenang atau dokter penanggung jawab.")
		}
	}
	c.PatientSnapshot = dRaw(snap)
	c.CanonicalPatientID = snap.Canonical.ID
	return c, o, nil
}
func (s *DispensingService) saveCase(ctx context.Context, tx *gorm.DB, c *RxCase) error {
	old := c.Version
	c.Version++
	c.UpdatedAt = s.now()
	r := tx.WithContext(ctx).Model(&RxCase{}).Where("facility_id=? AND id=? AND version=?", c.FacilityID, c.ID, old).Select("*").Updates(c)
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return dConflict("Kasus berubah.")
	}
	return nil
}
func (s *DispensingService) reference(ctx context.Context, tx *gorm.DB, p identityapi.Principal, c RxCase, kind, id string, v int64) error {
	if s.ports.MPIReferences == nil {
		return dInvalid("Pencatatan referensi pasien wajib tersedia.")
	}
	return s.ports.MPIReferences.RecordReferenceUse(ctx, tx, p.FacilityID, c.OriginalPatientID, "pharmacy.dispensing", fmt.Sprintf("%s:%s:%d", kind, id, v))
}
func (s *DispensingService) task(ctx context.Context, tx *gorm.DB, p identityapi.Principal, c *RxCase, status, req string) error {
	if s.ports.Tasks == nil {
		return dInvalid("Task EMR belum tersedia.")
	}
	c.TaskSourceRevision++
	v, e := s.ports.Tasks.RecordTaskTransition(ctx, tx, p.FacilityID, emrapi.TaskTransition{TaskID: c.TaskID, ExpectedVersion: c.TaskVersion, Status: status, SourceDomain: "pharmacy.dispensing", SourceKey: c.ID, SourceRevision: c.TaskSourceRevision}, p.ID, req)
	if e != nil {
		return e
	}
	c.TaskVersion = v.Version
	return nil
}
func (s *DispensingService) pharmacist(ctx context.Context, tx *gorm.DB, p identityapi.Principal, c RxCase, staff string) (json.RawMessage, error) {
	var policy DispensingPolicy
	if json.Unmarshal(c.PolicySnapshot, &policy) != nil || s.ports.AuthorizePharmacist == nil || !uuid.MatchString(staff) {
		return nil, dInvalid("Apoteker tertaut aktif wajib dipilih.")
	}
	v, e := s.ports.AuthorizePharmacist(ctx, tx, p.FacilityID, p.ID, staff, policy.UnitID, policy.ActionCode, s.now())
	if e != nil {
		return nil, dForbidden("Binding akun, assignment, credential atau privilege apoteker tidak aktif.")
	}
	return v, nil
}
func planOf(c RxCase) (PrescriptionPlan, error) {
	var p PrescriptionPlan
	e := json.Unmarshal(c.EffectivePlan, &p)
	return p, e
}
func drugOf(raw json.RawMessage) map[string]any {
	var v map[string]any
	_ = json.Unmarshal(raw, &v)
	return v
}
func (s *DispensingService) plan(ctx context.Context, tx *gorm.DB, fac string, in PrescriptionPlan) (PrescriptionPlan, error) {
	if s.ports.ResolveDrug == nil {
		return in, dInvalid("Owner formularium belum tersedia.")
	}
	src, e := s.ports.ResolveDrug(ctx, tx, fac, in.Code, s.now())
	if e != nil {
		return in, dInvalid("Obat rencana tidak aktif pada formularium.")
	}
	m := drugOf(src)
	q, e := dQuantity(in.Quantity, false)
	if e != nil {
		return in, e
	}
	if _, e = dQuantity(in.Dose, false); e != nil {
		return in, e
	}
	if !textOK(in.DoseUnit, 1, 40) || !textOK(in.Route, 1, 120) || !textOK(in.Frequency, 1, 200) || !textOK(in.Duration, 1, 200) || in.QuantityUnit != m["dispense_unit"] {
		return in, dInvalid("Arahan dosis/rute/frekuensi/durasi dan satuan rencana wajib eksplisit.")
	}
	in.Code = fmt.Sprint(m["code"])
	in.Quantity = q.String()
	in.SourceSnapshot = src
	if len(in.Components) > 0 {
		if len(in.Components) > 20 {
			return in, dInvalid("Maksimal20 komponen rencana.")
		}
		yield, e := dQuantity(in.Yield, false)
		if e != nil || yield.Cmp(q) != 0 {
			return in, dInvalid("Yield resep harus sama dengan jumlah output yang disetujui.")
		}
		seen := map[string]bool{}
		for i := range in.Components {
			r := &in.Components[i]
			if seen[strings.ToUpper(r.Code)] {
				return in, dInvalid("Komponen obat tidak boleh duplikat.")
			}
			seen[strings.ToUpper(r.Code)] = true
			source, e := s.ports.ResolveDrug(ctx, tx, fac, r.Code, s.now())
			if e != nil {
				return in, dInvalid("Komponen obat tidak aktif.")
			}
			d := drugOf(source)
			v, e := dQuantity(r.Quantity, false)
			if e != nil {
				return in, e
			}
			if r.Unit != d["dispense_unit"] || !textOK(r.Instructions, 1, 2000) {
				return in, dInvalid("Satuan dan instruksi komponen wajib sesuai sumber.")
			}
			r.Code = fmt.Sprint(d["code"])
			r.Quantity = v.String()
			r.SourceSnapshot = source
		}
		in.Yield = q.String()
	} else if in.Yield != "" {
		return in, dInvalid("Yield hanya untuk rencana komponen.")
	}
	return in, nil
}
func (s *DispensingService) currentPlan(ctx context.Context, tx *gorm.DB, fac string, c RxCase) (PrescriptionPlan, error) {
	p, e := planOf(c)
	if e != nil {
		return p, e
	}
	latest, e := s.plan(ctx, tx, fac, p)
	if e != nil {
		return p, e
	}
	if !sameDrugSource(p.SourceSnapshot, latest.SourceSnapshot) {
		return p, dConflict("Metadata obat berubah; klarifikasi/review sumber diperlukan.")
	}
	for i := range p.Components {
		if !sameDrugSource(p.Components[i].SourceSnapshot, latest.Components[i].SourceSnapshot) {
			return p, dConflict("Metadata komponen berubah; klarifikasi/review ulang diperlukan.")
		}
	}
	return p, nil
}
func sameDrugSource(a, b json.RawMessage) bool {
	x, y := drugOf(a), drugOf(b)
	for _, k := range []string{"code", "dosage_form", "strength", "base_unit", "dispense_unit", "conversion_factor", "control_class"} {
		if fmt.Sprint(x[k]) != fmt.Sprint(y[k]) {
			return false
		}
	}
	return true
}

func activeCareInstruction(o rxOrder) error {
	if o.InstructionStatus != "active" {
		return dConflict("Instruksi resep telah dihentikan atau sumber status instruksi belum tersedia.")
	}
	return nil
}
