package revenue

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	pharmacyapi "aluraya/backend/internal/modules/pharmacy/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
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
	"net/http"
	"strings"
	"time"
)

type BillingPorts struct {
	MPIResolver                 mpiapi.Resolver
	MPIExactMRN                 mpiapi.ExactMRNResolver
	MPIIdentitySnapshots        mpiapi.Snapshotter
	MPIReferences               mpiapi.ReferenceRecorder
	MPIReferenceGroups          mpiapi.ReferenceGroupResolver
	ResolveChargeSource         func(context.Context, *gorm.DB, string, string, string) (json.RawMessage, error)
	ResolveEncounter            func(context.Context, *gorm.DB, string, string) (json.RawMessage, error)
	LookupChargeFinance         func(context.Context, *gorm.DB, string, string) (json.RawMessage, error)
	RecordFinance               func(context.Context, *gorm.DB, string, string, revenueapi.BillingFinanceInput, string) (json.RawMessage, error)
	LookupReturn                func(context.Context, *gorm.DB, string, string) (json.RawMessage, error)
	ListPendingFinancialReturns func(context.Context, *gorm.DB, string, int, int) ([]pharmacyapi.FinancialReturnRef, error)
	RecordReturnDecision        func(context.Context, *gorm.DB, string, string, string, string, string) (json.RawMessage, error)
	Gateway                     BillingGateway
	Provider                    string
	VerifyProviderEvent         func(context.Context, string, http.Header, []byte) (BillingProviderEvent, error)
}
type BillingService struct {
	db      *gorm.DB
	revenue *Service
	ports   BillingPorts
	now     func() time.Time
}
type billingProviderContextKey struct{}
type billingProviderProof struct{ Provider, EventID string }

func bProviderProof(ctx context.Context) (billingProviderProof, bool) {
	v, ok := ctx.Value(billingProviderContextKey{}).(billingProviderProof)
	return v, ok && revCode.MatchString(v.Provider) && textOK(v.EventID, 8, 200)
}

func NewBilling(db *gorm.DB, r *Service, p BillingPorts) *BillingService {
	return &BillingService{db: db, revenue: r, ports: p, now: func() time.Time { return time.Now().UTC() }}
}

type billingProblem struct {
	Status        int
	Code, Message string
}

func (e *billingProblem) Error() string { return e.Code }
func bInvalid(m string) error           { return &billingProblem{422, "INVALID_BILLING_DATA", m} }
func bConflict(m string) error          { return &billingProblem{409, "BILLING_CONFLICT", m} }
func bForbidden(m string) error         { return &billingProblem{403, "BILLING_FORBIDDEN", m} }
func bUnavailable(m string) error       { return &billingProblem{503, "BILLING_UNAVAILABLE", m} }
func bID() string {
	v, e := audit.NewID()
	if e != nil {
		panic("secure billing ID unavailable")
	}
	return v
}
func bRaw(v any) json.RawMessage { data, _ := json.Marshal(v); return data }
func bHash(v any) string {
	data := bRaw(v)
	var object any
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if d.Decode(&object) == nil {
		data = bRaw(object)
	}
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}
func bMoney(v string, zero bool) (amount.Decimal, error) {
	d, e := amount.Parse(v)
	if e != nil || !d.IsInteger() || d.Sign() < 0 || !zero && d.IsZero() {
		return d, bInvalid("Nominal IDR harus string rupiah bulat positif, maksimum numeric(20,4).")
	}
	return d, nil
}
func bEvidence(reason, evidence string) error {
	if !textOK(reason, 10, 2000) || !textOK(evidence, 3, 500) {
		return bInvalid("Alasan minimal10 karakter dan referensi bukti wajib sah.")
	}
	return nil
}
func bVersion(got, want int64) error {
	if want < 1 {
		return bInvalid("Versi wajib diisi.")
	}
	if got != want {
		return bConflict("Versi berubah; muat ulang konteks.")
	}
	return nil
}
func bSum(values ...amount.Decimal) (amount.Decimal, error) {
	var total amount.Decimal
	var e error
	for _, v := range values {
		total, e = total.Add(v)
		if e != nil {
			return total, bInvalid("Total di luar batas nominal.")
		}
	}
	return total, nil
}
func bSub(a, b amount.Decimal) (amount.Decimal, error) {
	v, e := a.Sub(b)
	if e != nil {
		return v, bInvalid("Selisih di luar batas nominal.")
	}
	return v, nil
}
func bFloor(v amount.Decimal) amount.Decimal {
	if v.Sign() < 0 {
		return amount.Decimal{}
	}
	return v
}
func (s *BillingService) lock(ctx context.Context, tx *gorm.DB, p identityapi.Principal) error {
	if requireChargeTx(tx) != nil || !revUUID.MatchString(p.ID) || !revUUID.MatchString(p.FacilityID) {
		return bInvalid("Transaksi/actor/fasilitas wajib sah.")
	}
	for _, prefix := range []string{"emr:", "pharmacy-dispensing:", "supply:", "diagnostics:", "revenue-billing:", "revenue-claims:"} {
		if e := tx.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", prefix+strings.ToLower(p.FacilityID)).Error; e != nil {
			return e
		}
	}
	if _, trusted := bProviderProof(ctx); trusted {
		return nil
	}
	if e := identityapi.ValidateUser(ctx, tx, p.FacilityID, p.ID); e != nil {
		return bForbidden("Akun petugas tidak aktif pada fasilitas ini.")
	}
	return nil
}
func (s *BillingService) patient(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in BillingContext, key string) (mpiapi.IdentitySnapshot, error) {
	var snap mpiapi.IdentitySnapshot
	if !revUUID.MatchString(in.PatientID) || in.PatientVersion < 1 || !in.IdentityConfirmed || s.ports.MPIIdentitySnapshots == nil || s.ports.MPIResolver == nil || s.ports.MPIReferences == nil {
		return snap, bInvalid("Konfirmasi identitas dan versi pasien terkini wajib diisi.")
	}
	snap, e := s.ports.MPIIdentitySnapshots.SnapshotReference(ctx, tx, p.FacilityID, in.PatientID)
	if e != nil {
		return snap, e
	}
	if !strings.EqualFold(in.PatientID, snap.Canonical.ID) || in.PatientVersion != snap.Resolution.Version {
		return snap, bConflict("Identitas/versi pasien berubah; pilih pasien kanonis terkini.")
	}
	if key != "" {
		e = s.ports.MPIReferences.RecordReferenceUse(ctx, tx, p.FacilityID, in.PatientID, "revenue.billing", key)
	}
	return snap, e
}
func (s *BillingService) samePatient(ctx context.Context, tx *gorm.DB, fac, source, canonical string) error {
	if s.ports.MPIResolver == nil {
		return bUnavailable("Resolver identitas belum tersedia.")
	}
	r, e := s.ports.MPIResolver.ResolveReference(ctx, tx, fac, source)
	if e != nil {
		return e
	}
	if r.CanonicalPatientID != canonical {
		return bConflict("Sumber bukan milik pasien yang dikonfirmasi.")
	}
	return nil
}
func (s *BillingService) operation(ctx context.Context, p identityapi.Principal, op, key string, input any, guard func(*gorm.DB) error, fn func(*gorm.DB) (any, error)) (json.RawMessage, bool, error) {
	if !textOK(key, 8, 128) || strings.ContainsAny(key, "\x00\r\n") {
		return nil, false, bInvalid("Idempotency key stabil8–128 karakter wajib diisi.")
	}
	hash := bHash(input)
	var result json.RawMessage
	replay := false
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := s.lock(ctx, tx, p); e != nil {
			return e
		}
		if guard != nil {
			if e := guard(tx); e != nil {
				return e
			}
		}
		var old billingRequest
		e := tx.Where("facility_id=? AND actor_id=? AND operation=? AND request_key=?", p.FacilityID, p.ID, op, key).Take(&old).Error
		if e == nil {
			if old.PayloadHash != hash {
				return bConflict("Idempotency key dipakai untuk isi berbeda.")
			}
			result = old.Result
			replay = true
			return s.event(ctx, tx, p, "replayed", "request", "", 0, nil, "")
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		v, e := fn(tx)
		if e != nil {
			return e
		}
		result = bRaw(v)
		return tx.Create(&billingRequest{FacilityID: p.FacilityID, ActorID: p.ID, Operation: op, RequestKey: key, PayloadHash: hash, Result: result, CreatedAt: s.now()}).Error
	})
	return result, replay, e
}
func (s *BillingService) event(ctx context.Context, tx *gorm.DB, p identityapi.Principal, action, kind, id string, version int64, snapshot any, request string) error {
	action = strings.ReplaceAll(action, "-", "_")
	actor := &p.ID
	details := bRaw(map[string]any{})
	if proof, trusted := bProviderProof(ctx); trusted {
		actor = nil
		details = bRaw(map[string]any{"actor_kind": "provider", "provider": proof.Provider})
		if snapshot != nil {
			snapshot = map[string]any{"actor_kind": "provider", "provider": proof.Provider, "provider_event_id": proof.EventID, "initiator_user_id": p.ID, "item": snapshot}
		}
	}
	if snapshot != nil {
		if e := tx.Create(&BillingHistory{ID: bID(), FacilityID: p.FacilityID, ObjectType: kind, ObjectID: id, Version: version, Action: action, Snapshot: bRaw(snapshot), ActorID: p.ID, OccurredAt: s.now()}).Error; e != nil {
			return e
		}
	}
	if e := audit.Record(ctx, tx, audit.Event{ActorID: actor, FacilityID: &p.FacilityID, Action: "billing." + action, ObjectType: kind, ObjectID: id, RequestID: request, Outcome: "success", Details: details}); e != nil {
		return e
	}
	if snapshot == nil {
		return nil
	}
	_, e := outbox.Enqueue(ctx, tx, outbox.Input{FacilityID: p.FacilityID, Kind: "billing." + action + ".v1", SourceKey: bID(), Payload: bRaw(map[string]any{"object_type": kind, "object_id": id, "version": version})})
	return e
}
func (s *BillingService) finance(ctx context.Context, tx *gorm.DB, p identityapi.Principal, kind, method, party, patient, invoice, payment, id string, patientAmount, payerAmount amount.Decimal, reason, evidence, request string, at time.Time) (json.RawMessage, error) {
	if s.ports.RecordFinance == nil {
		return nil, bUnavailable("Recorder Finance belum tersedia.")
	}
	total, e := bSum(patientAmount, payerAmount)
	if e != nil {
		return nil, e
	}
	var mapping string
	if invoice != "" {
		v, e := s.invoice(ctx, tx, p.FacilityID, invoice)
		if e != nil {
			return nil, e
		}
		mapping = v.ARMappingID
	}
	sourceID := strings.SplitN(id, ":", 2)[0]
	input := revenueapi.BillingFinanceInput{SourceKey: "billing:" + kind + ":" + id, SourceID: sourceID, Kind: kind, Method: method, Party: party, PatientID: patient, InvoiceID: invoice, PaymentID: payment, ARMappingID: mapping, Amount: total.String(), PatientAmount: patientAmount.String(), PayerAmount: payerAmount.String(), Reason: reason, EvidenceRef: evidence, OccurredAt: at}
	if parts := strings.SplitN(id, ":", 2); kind == "package_adjustment" && len(parts) == 2 {
		input.ReversePackageLineID = parts[1]
	}
	actor := p.ID
	if proof, trusted := bProviderProof(ctx); trusted {
		actor = ""
		input.VerifiedProvider = proof.Provider
		input.ProviderEventID = proof.EventID
	}
	return s.ports.RecordFinance(ctx, tx, p.FacilityID, actor, input, request)
}
func (s *BillingService) number(ctx context.Context, tx *gorm.DB, facility, kind string) (string, error) {
	var v struct{ Value int64 }
	e := tx.WithContext(ctx).Raw("INSERT INTO revenue.billing_numbers(facility_id,kind,value)VALUES(?,?,1) ON CONFLICT(facility_id,kind)DO UPDATE SET value=revenue.billing_numbers.value+1 RETURNING value", facility, kind).Scan(&v).Error
	return fmt.Sprintf("%s-%s-%08d", strings.ToUpper(kind), s.now().In(time.FixedZone("WIB", 7*3600)).Format("20060102"), v.Value), e
}
func (s *BillingService) invoice(ctx context.Context, tx *gorm.DB, facility, id string) (BillingInvoice, error) {
	var v BillingInvoice
	if !revUUID.MatchString(id) {
		return v, bInvalid("ID invoice wajib UUID.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", facility, id).Take(&v).Error
	if len(v.DueDate) > 10 {
		v.DueDate = v.DueDate[:10]
	}
	return v, e
}
func (s *BillingService) invoicePatient(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in BillingContext) (BillingInvoice, mpiapi.IdentitySnapshot, error) {
	v, e := s.invoice(ctx, tx, p.FacilityID, id)
	if e != nil {
		return v, mpiapi.IdentitySnapshot{}, e
	}
	snap, e := s.patient(ctx, tx, p, in, "")
	if e == nil {
		e = s.samePatient(ctx, tx, p.FacilityID, v.OriginalPatientID, snap.Canonical.ID)
	}
	return v, snap, e
}
func (s *BillingService) touchInvoice(ctx context.Context, tx *gorm.DB, v *BillingInvoice) error {
	v.Version++
	v.UpdatedAt = s.now()
	return tx.WithContext(ctx).Save(v).Error
}
func IsChargeBillingBound(ctx context.Context, tx *gorm.DB, facility, id string) (bool, error) {
	if requireChargeTx(tx) != nil || !revUUID.MatchString(id) {
		return false, bInvalid("Binding invoice memerlukan transaksi sumber.")
	}
	var n int64
	e := tx.WithContext(ctx).Model(&BillingBinding{}).Where("facility_id=? AND charge_id=? AND active", facility, id).Count(&n).Error
	return n > 0, e
}
func (s *BillingService) balance(ctx context.Context, tx *gorm.DB, invoice BillingInvoice) (BillingBalance, error) {
	var result BillingBalance
	var a struct{ PatientCredit, PayerCredit, PatientPaid, PayerPaid amount.Decimal }
	e := tx.WithContext(ctx).Raw(`SELECT
 COALESCE((SELECT sum(patient_amount) FROM revenue.billing_adjustments WHERE facility_id=? AND invoice_id=? AND status='approved' AND kind IN('credit','discount')),0)::numeric(20,4) AS patient_credit,
 COALESCE((SELECT sum(payer_amount) FROM revenue.billing_adjustments WHERE facility_id=? AND invoice_id=? AND status='approved' AND kind IN('credit','discount')),0)::numeric(20,4) AS payer_credit,
 (COALESCE((SELECT sum(amount) FROM revenue.billing_allocations WHERE facility_id=? AND invoice_id=? AND party='patient'),0)-COALESCE((SELECT sum(amount) FROM revenue.billing_refunds WHERE facility_id=? AND invoice_id=? AND party='patient' AND status='confirmed'),0))::numeric(20,4) AS patient_paid,
 (COALESCE((SELECT sum(amount) FROM revenue.billing_allocations WHERE facility_id=? AND invoice_id=? AND party='payer'),0)-COALESCE((SELECT sum(amount) FROM revenue.billing_refunds WHERE facility_id=? AND invoice_id=? AND party='payer' AND status='confirmed'),0))::numeric(20,4) AS payer_paid`, invoice.FacilityID, invoice.ID, invoice.FacilityID, invoice.ID, invoice.FacilityID, invoice.ID, invoice.FacilityID, invoice.ID, invoice.FacilityID, invoice.ID, invoice.FacilityID, invoice.ID).Scan(&a).Error
	if e != nil {
		return result, e
	}
	result.PatientCredit = a.PatientCredit
	result.PayerCredit = a.PayerCredit
	result.PatientPaid = a.PatientPaid
	result.PayerPaid = a.PayerPaid
	patient, e := bSub(invoice.PatientAmount, a.PatientCredit)
	if e != nil {
		return result, e
	}
	payer, e := bSub(invoice.PayerAmount, a.PayerCredit)
	if e != nil {
		return result, e
	}
	pd, e := bSub(patient, a.PatientPaid)
	if e != nil {
		return result, e
	}
	yd, e := bSub(payer, a.PayerPaid)
	if e != nil {
		return result, e
	}
	result.PatientDue = bFloor(pd)
	result.PayerDue = bFloor(yd)
	neg, _ := pd.Neg()
	result.PatientRefundable = bFloor(neg)
	neg, _ = yd.Neg()
	result.PayerRefundable = bFloor(neg)
	result.PaymentStatus = "unpaid"
	if result.PatientDue.IsZero() && result.PayerDue.IsZero() {
		result.PaymentStatus = "settled"
	} else if a.PatientPaid.Sign() > 0 || a.PayerPaid.Sign() > 0 {
		result.PaymentStatus = "partial"
	}
	if result.PatientRefundable.Sign() > 0 || result.PayerRefundable.Sign() > 0 {
		result.PaymentStatus = "refund_due"
	}
	if invoice.Status == "draft" {
		result.PaymentStatus = "not_issued"
	}
	if invoice.Status == "void" {
		result.PatientDue = amount.Decimal{}
		result.PayerDue = amount.Decimal{}
		result.PaymentStatus = "void"
	}
	return result, nil
}
func (s *BillingService) guardContext(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in BillingContext) error {
	_, e := s.patient(ctx, tx, p, in, "")
	return e
}
func bIDList(ids []string) ([]string, error) {
	if len(ids) > 200 {
		return nil, bInvalid("Maksimum200 sumber per dokumen.")
	}
	out := []string{}
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.ToLower(id)
		if !revUUID.MatchString(id) || seen[id] {
			return nil, bInvalid("Sumber wajib UUID unik.")
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, nil
}
