package revenue

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/platform/httpserver"
	"aluraya/backend/internal/platform/outbox"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ClaimsPorts struct {
	LookupInvoice        func(context.Context, *gorm.DB, string, string) (revenueapi.ClaimInvoiceReference, error)
	ClinicalFacts        func(context.Context, *gorm.DB, string, string) (json.RawMessage, error)
	ResolveCatalog       func(context.Context, *gorm.DB, string, string, string, time.Time) (json.RawMessage, error)
	LookupSettlement     func(context.Context, *gorm.DB, string, string) (revenueapi.ClaimSettlementReference, error)
	MPIResolver          mpiapi.Resolver
	MPIReferences        mpiapi.ReferenceRecorder
	MPIIdentitySnapshots mpiapi.Snapshotter
}
type ClaimsService struct {
	db    *gorm.DB
	ports ClaimsPorts
	now   func() time.Time
}

func NewClaims(db *gorm.DB, ports ClaimsPorts) *ClaimsService {
	return &ClaimsService{db: db, ports: ports, now: func() time.Time { return time.Now().UTC() }}
}

type claimProblem struct {
	Status        int
	Code, Message string
}

func (e *claimProblem) Error() string { return e.Code }
func clInvalid(m string) error        { return &claimProblem{422, "INVALID_CLAIM_DATA", m} }
func clConflict(m string) error       { return &claimProblem{409, "CLAIM_CONFLICT", m} }
func clForbidden(m string) error      { return &claimProblem{403, "CLAIM_FORBIDDEN", m} }
func clID() string {
	v, e := audit.NewID()
	if e != nil {
		panic("secure ID unavailable")
	}
	return v
}
func clRaw(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
func clHash(v any) string {
	b := clRaw(v)
	var x any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if d.Decode(&x) == nil {
		b = clRaw(x)
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

var clSHA = regexp.MustCompile(`^[a-f0-9]{64}$`)

func clText(s string, min, max int) bool {
	return len(strings.TrimSpace(s)) >= min && len(s) <= max && !strings.ContainsRune(s, 0)
}
func clVersion(got, want int64) error {
	if want < 1 {
		return clInvalid("Versi wajib diisi.")
	}
	if got != want {
		return clConflict("Data klaim berubah; muat ulang konteks.")
	}
	return nil
}
func clEvidence(reason, evidence string) error {
	if !clText(reason, 10, 2000) || !clText(evidence, 3, 500) {
		return clInvalid("Alasan minimal10 karakter dan referensi bukti wajib sah.")
	}
	return nil
}
func clMoney(value string, positive bool) (string, error) {
	d, e := decimal.Parse(value)
	if e != nil || d.Sign() < 0 || positive && d.IsZero() || !d.IsInteger() {
		return "", clInvalid("Nominal harus string IDR utuh dalam batas numeric(20,4).")
	}
	return d.String(), nil
}
func clTx(tx *gorm.DB) bool {
	if tx == nil || tx.Statement == nil {
		return false
	}
	_, ok := tx.Statement.ConnPool.(gorm.TxCommitter)
	return ok
}
func (s *ClaimsService) lock(ctx context.Context, tx *gorm.DB, p identityapi.Principal) error {
	if !clTx(tx) || !revUUID.MatchString(p.ID) || !revUUID.MatchString(p.FacilityID) {
		return clInvalid("Transaksi aktif dan actor/fasilitas sah wajib tersedia.")
	}
	for _, prefix := range []string{"emr:", "pharmacy-dispensing:", "supply:", "diagnostics:", "revenue-billing:", "revenue-claims:"} {
		if e := tx.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", prefix+strings.ToLower(p.FacilityID)).Error; e != nil {
			return e
		}
	}
	u, e := identityapi.LookupUser(ctx, tx, p.FacilityID, p.ID)
	if e != nil || !u.Active || u.Role != "admin" {
		return clForbidden("Petugas klaim aktif dan kewenangan terkini diperlukan.")
	}
	return nil
}
func (s *ClaimsService) operation(ctx context.Context, p identityapi.Principal, op, key string, input any, guard func(*gorm.DB) error, fn func(*gorm.DB) (any, error)) (json.RawMessage, bool, error) {
	if !clText(key, 8, 128) || strings.ContainsAny(key, "\r\n") {
		return nil, false, clInvalid("Key idempotensi stabil8–128 karakter wajib diisi.")
	}
	var result json.RawMessage
	replay := false
	hash := clHash(input)
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := s.lock(ctx, tx, p); e != nil {
			return e
		}
		if guard != nil {
			if e := guard(tx); e != nil {
				return e
			}
		}
		var old claimRequest
		e := tx.Where("facility_id=? AND actor_id=? AND operation=? AND request_key=?", p.FacilityID, p.ID, op, key).Take(&old).Error
		if e == nil {
			if old.PayloadHash != hash {
				return clConflict("Key idempotensi dipakai dengan isi berbeda.")
			}
			result = old.Result
			replay = true
			return s.audit(ctx, tx, p, "revenue.claims.replayed", "claim_request", "")
		}
		if !errors.Is(e, gorm.ErrRecordNotFound) {
			return e
		}
		value, e := fn(tx)
		if e != nil {
			return e
		}
		if envelope, ok := value.(map[string]any); ok {
			for _, key := range []string{"item", "case"} {
				if c, ok := envelope[key].(ClaimCase); ok {
					b, e := s.bind(ctx, tx, p, c.InvoiceID, nil)
					if e != nil {
						return e
					}
					view, e := s.decorateCase(ctx, tx, c, b)
					if e != nil {
						return e
					}
					envelope[key] = view
				}
			}
		}
		result = clRaw(value)
		return tx.Create(&claimRequest{FacilityID: p.FacilityID, ActorID: p.ID, Operation: op, RequestKey: key, PayloadHash: hash, Result: result, CreatedAt: s.now()}).Error
	})
	return result, replay, e
}
func (s *ClaimsService) audit(ctx context.Context, tx *gorm.DB, p identityapi.Principal, action, kind, id string) error {
	return audit.Record(ctx, tx, audit.Event{ActorID: &p.ID, FacilityID: &p.FacilityID, Action: action, ObjectType: kind, ObjectID: id, RequestID: httpserver.RequestID(ctx), Outcome: "success"})
}
func (s *ClaimsService) history(ctx context.Context, tx *gorm.DB, p identityapi.Principal, cid *string, kind, id string, version int64, action string, snapshot any) error {
	if e := tx.Create(&ClaimHistory{ID: clID(), FacilityID: p.FacilityID, CaseID: cid, ObjectType: kind, ObjectID: id, Version: version, Action: action, Snapshot: clRaw(snapshot), ActorID: p.ID, OccurredAt: s.now()}).Error; e != nil {
		return e
	}
	if e := s.audit(ctx, tx, p, "revenue.claims."+action, kind, id); e != nil {
		return e
	}
	_, e := outbox.Enqueue(ctx, tx, outbox.Input{FacilityID: p.FacilityID, Kind: "revenue.claims." + action + ".v1", SourceKey: id + ":" + strconvInt(version), Payload: clRaw(map[string]any{"object_id": id, "object_type": kind, "version": version})})
	return e
}

type ClaimContextInput struct {
	PatientID         string `json:"patient_id"`
	PatientVersion    int64  `json:"patient_version"`
	EncounterVersion  int64  `json:"encounter_version"`
	IdentityConfirmed bool   `json:"identity_confirmed"`
}
type ClaimActionInput struct {
	ClaimContextInput
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
	Reason         string `json:"reason"`
	EvidenceRef    string `json:"evidence_ref"`
}
type ClaimVersionInput struct {
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
}
type claimClinical struct {
	EncounterID       string `json:"encounter_id"`
	OriginalPatientID string `json:"original_patient_id"`
	EncounterVersion  int64  `json:"encounter_version"`
	FinalDocuments    []struct {
		ID      string `json:"id"`
		Kind    string `json:"kind"`
		Version int64  `json:"version"`
		SHA256  string `json:"sha256"`
	} `json:"final_documents"`
	Diagnoses  json.RawMessage `json:"diagnoses"`
	Procedures json.RawMessage `json:"procedures"`
}
type claimBound struct {
	Invoice     revenueapi.ClaimInvoiceReference
	Patient     mpiapi.IdentitySnapshot
	Clinical    claimClinical
	ClinicalRaw json.RawMessage
}

func (s *ClaimsService) bind(ctx context.Context, tx *gorm.DB, p identityapi.Principal, invoiceID string, in *ClaimContextInput) (claimBound, error) {
	var b claimBound
	invoiceID = strings.ToLower(strings.TrimSpace(invoiceID))
	if !clTx(tx) || !revUUID.MatchString(invoiceID) || s.ports.LookupInvoice == nil || s.ports.ClinicalFacts == nil || s.ports.MPIResolver == nil || s.ports.MPIIdentitySnapshots == nil {
		return b, clInvalid("Owner invoice, klinis dan MPI wajib tersedia.")
	}
	var e error
	b.Invoice, e = s.ports.LookupInvoice(ctx, tx, p.FacilityID, invoiceID)
	if e != nil {
		return b, e
	}
	v := b.Invoice
	if v.ID != invoiceID || !revUUID.MatchString(v.EncounterID) || !revUUID.MatchString(v.OriginalPatientID) || !revUUID.MatchString(v.GuarantorID) || (v.PayerKind != "bpjs" && v.PayerKind != "insurance" && v.PayerKind != "corporate") || v.Currency != "IDR" || !clSHA.MatchString(v.ContentHash) || (v.Status != "draft" && v.Status != "issued" && v.Status != "partially_paid" && v.Status != "paid" && v.Status != "void") {
		return b, clConflict("Sumber konten/pasien/penjamin invoice wajib sah.")
	}
	if _, e = clMoney(v.PayerAmount, false); e != nil {
		return b, clConflict("Nominal kewajiban penjamin invoice tidak sah.")
	}
	b.Patient, e = s.ports.MPIIdentitySnapshots.SnapshotReference(ctx, tx, p.FacilityID, v.OriginalPatientID)
	if e != nil {
		return b, e
	}
	b.ClinicalRaw, e = s.ports.ClinicalFacts(ctx, tx, p.FacilityID, v.EncounterID)
	if e != nil {
		return b, e
	}
	if e = json.Unmarshal(b.ClinicalRaw, &b.Clinical); e != nil {
		return b, e
	}
	if b.Clinical.EncounterID != v.EncounterID || !revUUID.MatchString(b.Clinical.OriginalPatientID) || b.Clinical.EncounterVersion < 1 {
		return b, clConflict("Sumber klinis berbeda dari pasien/kunjungan invoice.")
	}
	clinicalIdentity, e := s.ports.MPIResolver.ResolveReference(ctx, tx, p.FacilityID, b.Clinical.OriginalPatientID)
	if e != nil {
		return b, e
	}
	if clinicalIdentity.CanonicalPatientID != b.Patient.Canonical.ID {
		return b, clConflict("Identitas klinis dan invoice bukan kelompok MPI yang sama.")
	}
	if in != nil {
		if !in.IdentityConfirmed || !strings.EqualFold(in.PatientID, b.Patient.Canonical.ID) || in.PatientVersion != b.Patient.Resolution.Version || in.EncounterVersion != b.Clinical.EncounterVersion {
			return b, clConflict("Konfirmasi identitas, pasien atau versi kunjungan berubah.")
		}
	}
	return b, nil
}
func clClaimableInvoice(v revenueapi.ClaimInvoiceReference) error {
	if v.Status != "issued" && v.Status != "partially_paid" && v.Status != "paid" {
		return clConflict("Invoice draft/void tidak dapat dibentuk/dikirim sebagai klaim.")
	}
	if _, e := clMoney(v.PayerAmount, true); e != nil {
		return clConflict("Invoice tidak memiliki kewajiban penjamin positif.")
	}
	return nil
}

func (s *ClaimsService) guardReconciliation(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ClaimContextInput) error {
	c, b, e := s.boundCase(ctx, tx, p, id, &in)
	if e != nil {
		return e
	}
	if c.Status != "accepted" && c.Status != "paid" {
		return clConflict("Klaim belum accepted.")
	}
	if c.LatestPacketID == nil || s.ports.LookupSettlement == nil {
		return clConflict("Bukti paket/settlement belum tersedia.")
	}
	packet, e := s.packet(ctx, tx, p.FacilityID, *c.LatestPacketID)
	if e != nil {
		return e
	}
	settled, e := s.ports.LookupSettlement(ctx, tx, p.FacilityID, c.InvoiceID)
	if e != nil {
		return e
	}
	amount, e := clMoney(settled.Amount, false)
	if e != nil {
		return e
	}
	if amount != c.AcceptedAmount || len(settled.ReceiptIDs) == 0 || packet.InvoiceContentHash != b.Invoice.ContentHash {
		return clConflict("Settlement sumber berubah/belum cocok; replay paid tidak diizinkan.")
	}
	return nil
}

// The persisted paid phase records a historical reconciliation. Its public
// status is derived from current payer receipts and invoice content, so a later
// refund or credit cannot leave a stale assertion that the claim is settled.
func (s *ClaimsService) decorateCase(ctx context.Context, tx *gorm.DB, c ClaimCase, b claimBound) (ClaimCase, error) {
	c.StoredStatus = c.Status
	c.SettlementStatus = "pending"
	c.SettlementAmount = "0.0000"
	c.PayerARRemaining = b.Invoice.PayerAmount
	c.AcceptedVariance = "0.0000"
	if c.AcceptedAmount != "0.0000" {
		difference, e := decimal.MustParse(b.Invoice.PayerAmount).Sub(decimal.MustParse(c.AcceptedAmount))
		if e != nil {
			return c, e
		}
		c.AcceptedVariance = difference.String()
	}
	if s.ports.LookupSettlement == nil {
		c.SettlementStatus = "unknown"
		if c.Status == "paid" {
			c.Status = "accepted"
		}
		return c, nil
	}
	settled, e := s.ports.LookupSettlement(ctx, tx, c.FacilityID, c.InvoiceID)
	if e != nil {
		c.SettlementStatus = "unknown"
		if c.Status == "paid" {
			c.Status = "accepted"
		}
		return c, nil
	}
	amount, e := clMoney(settled.Amount, false)
	if e != nil {
		return c, e
	}
	c.SettlementAmount = amount
	remaining, e := decimal.MustParse(b.Invoice.PayerAmount).Sub(decimal.MustParse(amount))
	if e != nil {
		return c, e
	}
	if remaining.Sign() < 0 {
		remaining = decimal.MustParse("0")
	}
	c.PayerARRemaining = remaining.String()
	contentChanged := false
	if c.LatestPacketID != nil {
		v, e := s.packet(ctx, tx, c.FacilityID, *c.LatestPacketID)
		if e != nil {
			return c, e
		}
		contentChanged = v.InvoiceContentHash != b.Invoice.ContentHash
	}
	if contentChanged || c.StoredStatus == "paid" && (amount != c.AcceptedAmount || len(settled.ReceiptIDs) == 0) {
		c.SettlementStatus = "reconciliation_required"
		if c.Status == "paid" {
			c.Status = "accepted"
		}
	} else if c.StoredStatus == "paid" {
		c.SettlementStatus = "reconciled"
	}
	return c, nil
}
func (s *ClaimsService) caseRow(ctx context.Context, tx *gorm.DB, facility, id string) (ClaimCase, error) {
	var c ClaimCase
	if !revUUID.MatchString(id) {
		return c, clInvalid("ID kasus klaim wajib UUID.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", facility, id).Take(&c).Error
	return c, e
}
func (s *ClaimsService) boundCase(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in *ClaimContextInput) (ClaimCase, claimBound, error) {
	c, e := s.caseRow(ctx, tx, p.FacilityID, id)
	if e != nil {
		return c, claimBound{}, e
	}
	b, e := s.bind(ctx, tx, p, c.InvoiceID, in)
	if e != nil {
		return c, b, e
	}
	if c.EncounterID != b.Invoice.EncounterID || c.OriginalPatientID != b.Invoice.OriginalPatientID || c.GuarantorID != b.Invoice.GuarantorID {
		return c, b, clConflict("Binding sumber invoice/kunjungan/penjamin berubah.")
	}
	c.CanonicalPatientID = b.Patient.Canonical.ID
	c.PatientSnapshot = clRaw(b.Patient)
	return c, b, nil
}
func (s *ClaimsService) saveCase(ctx context.Context, tx *gorm.DB, c *ClaimCase) error {
	c.Version++
	c.UpdatedAt = s.now()
	return tx.WithContext(ctx).Save(c).Error
}
func (s *ClaimsService) reference(ctx context.Context, tx *gorm.DB, p identityapi.Principal, c ClaimCase, kind, id string, version int64) error {
	if s.ports.MPIReferences == nil {
		return clInvalid("Recorder referensi MPI wajib tersedia.")
	}
	return s.ports.MPIReferences.RecordReferenceUse(ctx, tx, p.FacilityID, c.OriginalPatientID, "revenue.claims", kind+":"+id+":"+strconvInt(version))
}
func clMutable(c ClaimCase) error {
	if c.Status != "draft" {
		return clConflict("Mulai koreksi beralasan untuk mengubah berkas yang telah diajukan/ditinjau.")
	}
	return nil
}
func clProfileOf(c ClaimCase) (ClaimProfile, error) {
	var p ClaimProfile
	e := json.Unmarshal(c.ProfileSnapshot, &p)
	return p, e
}

type ClaimDeficiency struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (s *ClaimsService) activeCodings(ctx context.Context, tx *gorm.DB, c ClaimCase) ([]ClaimCoding, error) {
	v := []ClaimCoding{}
	e := tx.WithContext(ctx).Table("revenue.claim_codings AS c").Select("c.*").Where("c.facility_id=? AND c.case_id=? AND NOT c.withdrawn AND NOT EXISTS(SELECT 1 FROM revenue.claim_codings r WHERE r.facility_id=c.facility_id AND r.replaces_id=c.id)", c.FacilityID, c.ID).Order("kind,position,code,id").Limit(101).Find(&v).Error
	if e == nil && len(v) > 100 {
		e = clConflict("Maksimal100 coding aktif per kasus.")
	}
	return v, e
}
func (s *ClaimsService) activeDocuments(ctx context.Context, tx *gorm.DB, c ClaimCase) ([]ClaimDocument, error) {
	v := []ClaimDocument{}
	e := tx.WithContext(ctx).Table("revenue.claim_documents AS d").Select("d.*").Where("d.facility_id=? AND d.case_id=? AND NOT EXISTS(SELECT 1 FROM revenue.claim_documents r WHERE r.facility_id=d.facility_id AND r.replaces_id=d.id)", c.FacilityID, c.ID).Order("kind,id").Limit(101).Find(&v).Error
	if e == nil && len(v) > 100 {
		e = clConflict("Maksimal100 bukti aktif per kasus.")
	}
	return v, e
}
func (s *ClaimsService) latestGrouper(ctx context.Context, tx *gorm.DB, c ClaimCase) (*ClaimGrouper, error) {
	var g ClaimGrouper
	e := tx.WithContext(ctx).Where("facility_id=? AND case_id=?", c.FacilityID, c.ID).Order("created_at DESC,id DESC").Take(&g).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &g, e
}
func clClinicalContent(b claimBound) any {
	return map[string]any{"encounter_id": b.Clinical.EncounterID, "original_patient_id": b.Clinical.OriginalPatientID, "final_documents": b.Clinical.FinalDocuments, "diagnoses": b.Clinical.Diagnoses, "procedures": b.Clinical.Procedures}
}
func (s *ClaimsService) source(ctx context.Context, tx *gorm.DB, c ClaimCase, b claimBound) (map[string]any, []ClaimDeficiency, error) {
	codings, e := s.activeCodings(ctx, tx, c)
	if e != nil {
		return nil, nil, e
	}
	docs, e := s.activeDocuments(ctx, tx, c)
	if e != nil {
		return nil, nil, e
	}
	g, e := s.latestGrouper(ctx, tx, c)
	if e != nil {
		return nil, nil, e
	}
	profile, e := clProfileOf(c)
	if e != nil {
		return nil, nil, e
	}
	missing := []ClaimDeficiency{}
	if e = clClaimableInvoice(b.Invoice); e != nil {
		missing = append(missing, ClaimDeficiency{"INVOICE_NOT_CLAIMABLE", "Invoice draft/void atau kewajiban penjamin tidak positif; rekonsiliasi Billing diperlukan."})
	}
	primary := 0
	for _, x := range codings {
		if x.Kind == "diagnosis" && x.Position == "primary" {
			primary++
		}
	}
	if primary != 1 {
		missing = append(missing, ClaimDeficiency{"PRIMARY_DIAGNOSIS_REQUIRED", "Tepat satu diagnosis utama dengan referensi katalog aktif diperlukan."})
	}
	if len(b.Clinical.FinalDocuments) == 0 {
		missing = append(missing, ClaimDeficiency{"FINAL_CLINICAL_DOCUMENT_REQUIRED", "Dokumen klinis final belum tersedia pada owner RME."})
	}
	required := []string{}
	if e = json.Unmarshal(profile.RequiredDocuments, &required); e != nil {
		return nil, nil, e
	}
	byKind := map[string]ClaimDocument{}
	for _, d := range docs {
		byKind[d.Kind] = d
	}
	for _, kind := range required {
		d, ok := byKind[kind]
		if !ok {
			missing = append(missing, ClaimDeficiency{"DOCUMENT_" + strings.ToUpper(kind), "Bukti wajib belum lengkap: " + kind})
			continue
		}
		if kind == "clinical_summary" {
			found := false
			for _, f := range b.Clinical.FinalDocuments {
				if f.ID == d.Reference && f.SHA256 == d.ContentSHA256 {
					found = true
				}
			}
			if !found {
				missing = append(missing, ClaimDeficiency{"CLINICAL_EVIDENCE_CHANGED", "Referensi/hash dokumen final berubah atau tidak cocok."})
			}
		}
		if kind == "service_detail" && (d.Reference != b.Invoice.ID || d.ContentSHA256 != b.Invoice.ContentHash) {
			missing = append(missing, ClaimDeficiency{"INVOICE_EVIDENCE_CHANGED", "Referensi/hash rincian invoice berubah; rekonsiliasi ulang."})
		}
	}
	if g == nil {
		for _, k := range required {
			if k == "grouper_output" {
				missing = append(missing, ClaimDeficiency{"GROUPER_RESULT_REQUIRED", "Hasil grouper manual bersumber dan versi wajib dicatat."})
			}
		}
	} else if g.SchemaVersion != profile.SchemaVersion || g.GrouperVersion != profile.GrouperVersion {
		missing = append(missing, ClaimDeficiency{"GROUPER_VERSION_MISMATCH", "Versi hasil grouper berbeda dari profil kasus."})
	}
	source := map[string]any{"invoice_id": b.Invoice.ID, "invoice_content_hash": b.Invoice.ContentHash, "invoice": b.Invoice.Snapshot, "payer_amount": b.Invoice.PayerAmount, "payer_kind": b.Invoice.PayerKind, "guarantor_id": b.Invoice.GuarantorID, "patient": b.Patient, "clinical": clClinicalContent(b), "profile": profile, "codings": codings, "documents": docs, "grouper": g, "currency": "IDR"}
	return source, missing, nil
}
func clCaseMap(c ClaimCase, missing []ClaimDeficiency) map[string]any {
	var item map[string]any
	_ = json.Unmarshal(clRaw(c), &item)
	item["deficiencies"] = missing
	item["ready"] = len(missing) == 0
	return item
}

var _ = fmt.Sprint
