package revenue

import (
	"context"
	"errors"
	"strings"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ClaimProfileInput struct {
	IdempotencyKey    string   `json:"idempotency_key"`
	Version           int64    `json:"version"`
	Code              string   `json:"code"`
	Name              string   `json:"name"`
	PayerKind         string   `json:"payer_kind"`
	SchemaVersion     string   `json:"schema_version"`
	GrouperVersion    string   `json:"grouper_version"`
	RequiredDocuments []string `json:"required_documents"`
	VClaimAdapter     string   `json:"vclaim_adapter"`
	EKlaimAdapter     string   `json:"eklaim_adapter"`
	ManualTransport   string   `json:"manual_transport"`
	Instructions      string   `json:"instructions"`
}

func clDocumentKind(k string) bool {
	return k == "clinical_summary" || k == "service_detail" || k == "payer_authorization" || k == "grouper_output" || k == "supporting_evidence"
}

// Validate the same adapter modes and packet requirements on creation and revision.
func (in ClaimProfileInput) validate() error {
	if !revCode.MatchString(in.Code) || !clText(in.Name, 2, 200) ||
		(in.PayerKind != "bpjs" && in.PayerKind != "insurance" && in.PayerKind != "corporate") ||
		!clText(in.SchemaVersion, 1, 100) || !clText(in.GrouperVersion, 1, 100) ||
		(in.VClaimAdapter != "disabled" && in.VClaimAdapter != "manual_reference") ||
		(in.EKlaimAdapter != "disabled" && in.EKlaimAdapter != "manual_handoff") ||
		in.ManualTransport != "manual_handoff" || !clText(in.Instructions, 10, 4000) ||
		len(in.RequiredDocuments) < 2 || len(in.RequiredDocuments) > 5 {
		return clInvalid("Profil, versi skema/grouper dan mode manual eksplisit wajib valid.")
	}
	seen := map[string]bool{}
	for _, k := range in.RequiredDocuments {
		if !clDocumentKind(k) || seen[k] {
			return clInvalid("Checklist dokumen tidak sah atau duplikat.")
		}
		seen[k] = true
	}
	if !seen["clinical_summary"] || !seen["service_detail"] {
		return clInvalid("Checklist minimal clinical_summary dan service_detail diperlukan.")
	}
	return nil
}

func (s *ClaimsService) createProfile(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in ClaimProfileInput) (any, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	if err := in.validate(); err != nil {
		return nil, err
	}
	var n int64
	if e := tx.Model(&ClaimProfile{}).Where("facility_id=? AND code=?", p.FacilityID, in.Code).Count(&n).Error; e != nil {
		return nil, e
	}
	if n > 0 {
		return nil, clConflict("Kode profil sudah ada; gunakan revise pada versi aktif.")
	}
	now := s.now()
	id := clID()
	v := ClaimProfile{ID: id, FacilityID: p.FacilityID, LineageID: id, Revision: 1, Code: in.Code, Name: in.Name, PayerKind: in.PayerKind, SchemaVersion: in.SchemaVersion, GrouperVersion: in.GrouperVersion, RequiredDocuments: clRaw(in.RequiredDocuments), VClaimAdapter: in.VClaimAdapter, EKlaimAdapter: in.EKlaimAdapter, ManualTransport: in.ManualTransport, Instructions: in.Instructions, Status: "draft", Version: 1, CreatedBy: p.ID, UpdatedBy: p.ID, CreatedAt: now, UpdatedAt: now}
	if e := tx.Create(&v).Error; e != nil {
		return nil, e
	}
	e := s.history(ctx, tx, p, nil, "claim_profile", v.ID, v.Version, "profile_created", v)
	return map[string]any{"item": v}, e
}
func (s *ClaimsService) profile(ctx context.Context, tx *gorm.DB, fac, id string) (ClaimProfile, error) {
	var v ClaimProfile
	if !revUUID.MatchString(id) {
		return v, clInvalid("ID profil wajib UUID.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", fac, id).Take(&v).Error
	return v, e
}
func (s *ClaimsService) profileAction(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id, action string, in ClaimVersionInput) (any, error) {
	v, e := s.profile(ctx, tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	if e = clVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	now := s.now()
	switch action {
	case "submit":
		if v.Status != "draft" {
			return nil, clConflict("Hanya profil draft dapat diajukan.")
		}
		v.Status = "submitted"
		v.SubmittedBy = &p.ID
		v.Version++
		v.UpdatedAt = now
		if e = tx.Save(&v).Error; e != nil {
			return nil, e
		}
	case "approve":
		if v.Status != "submitted" {
			return nil, clConflict("Profil belum diajukan.")
		}
		if v.CreatedBy == p.ID || v.UpdatedBy == p.ID || v.SubmittedBy != nil && *v.SubmittedBy == p.ID {
			return nil, clForbidden("Pembuat profil tidak dapat menyetujui sendiri.")
		}
		var active ClaimProfile
		e = tx.Where("facility_id=? AND lineage_id=? AND status='active'", p.FacilityID, v.LineageID).Take(&active).Error
		if e == nil {
			active.Status = "retired"
			active.Version++
			active.UpdatedAt = now
			if e = tx.Save(&active).Error; e != nil {
				return nil, e
			}
		} else if !errors.Is(e, gorm.ErrRecordNotFound) {
			return nil, e
		}
		v.Status = "active"
		v.ReviewedBy = &p.ID
		v.Version++
		v.UpdatedAt = now
		if e = tx.Save(&v).Error; e != nil {
			return nil, e
		}
	case "revise":
		if v.Status != "active" {
			return nil, clConflict("Revisi dimulai dari profil aktif.")
		}
		var n int64
		if e = tx.Model(&ClaimProfile{}).Where("facility_id=? AND lineage_id=? AND status IN('draft','submitted')", p.FacilityID, v.LineageID).Count(&n).Error; e != nil {
			return nil, e
		}
		if n > 0 {
			return nil, clConflict("Masih ada revisi draft/review profil ini.")
		}
		v.ID = clID()
		v.Revision++
		v.Version = 1
		v.Status = "draft"
		v.CreatedBy = p.ID
		v.UpdatedBy = p.ID
		v.SubmittedBy = nil
		v.ReviewedBy = nil
		v.CreatedAt = now
		v.UpdatedAt = now
		if e = tx.Create(&v).Error; e != nil {
			return nil, e
		}
	default:
		return nil, clInvalid("Aksi profil tidak dikenal.")
	}
	e = s.history(ctx, tx, p, nil, "claim_profile", v.ID, v.Version, "profile_"+action, v)
	return map[string]any{"item": v}, e
}

type ClaimCreateInput struct {
	ClaimActionInput
	InvoiceID string `json:"invoice_id"`
	ProfileID string `json:"profile_id"`
}

func (s *ClaimsService) createCase(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in ClaimCreateInput) (any, error) {
	if e := clEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	b, e := s.bind(ctx, tx, p, in.InvoiceID, &in.ClaimContextInput)
	if e != nil {
		return nil, e
	}
	if e = clClaimableInvoice(b.Invoice); e != nil {
		return nil, e
	}
	profile, e := s.profile(ctx, tx, p.FacilityID, in.ProfileID)
	if e != nil {
		return nil, e
	}
	if profile.Status != "active" {
		return nil, clConflict("Profil klaim belum aktif.")
	}
	if profile.PayerKind != b.Invoice.PayerKind {
		return nil, clConflict("Jenis penjamin pada profil tidak cocok dengan snapshot penjamin historis invoice.")
	}
	var n int64
	if e = tx.Model(&ClaimCase{}).Where("facility_id=? AND invoice_id=?", p.FacilityID, in.InvoiceID).Count(&n).Error; e != nil {
		return nil, e
	}
	if n > 0 {
		return nil, clConflict("Invoice sudah memiliki kasus klaim.")
	}
	now := s.now()
	c := ClaimCase{ID: clID(), FacilityID: p.FacilityID, InvoiceID: b.Invoice.ID, ProfileID: profile.ID, EncounterID: b.Invoice.EncounterID, OriginalPatientID: b.Invoice.OriginalPatientID, CanonicalPatientID: b.Patient.Canonical.ID, GuarantorID: b.Invoice.GuarantorID, PatientSnapshot: clRaw(b.Patient), ProfileSnapshot: clRaw(profile), InvoiceSnapshot: b.Invoice.Snapshot, Status: "draft", Version: 1, AcceptedAmount: "0.0000", SettlementSnapshot: clRaw(map[string]any{}), CreatedBy: p.ID, Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedAt: now, UpdatedAt: now}
	if e = tx.Create(&c).Error; e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "case", c.ID, c.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "claim_case", c.ID, c.Version, "case_created", c)
	return map[string]any{"item": c}, e
}

type ClaimCodingInput struct {
	ClaimActionInput
	Kind       string  `json:"kind"`
	Code       string  `json:"code"`
	Position   string  `json:"position"`
	SourceRef  string  `json:"source_ref"`
	ReplacesID *string `json:"replaces_id"`
	Withdrawn  bool    `json:"withdrawn"`
}

func (s *ClaimsService) addCoding(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ClaimCodingInput) (any, error) {
	c, b, e := s.boundCase(ctx, tx, p, id, &in.ClaimContextInput)
	if e != nil {
		return nil, e
	}
	if e = clVersion(c.Version, in.Version); e != nil {
		return nil, e
	}
	if e = clMutable(c); e != nil {
		return nil, e
	}
	if e = clEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if (in.Kind != "diagnosis" && in.Kind != "procedure") || (in.Position != "primary" && in.Position != "secondary") || in.Kind == "procedure" && in.Position != "secondary" || !revCode.MatchString(in.Code) || !clText(in.SourceRef, 3, 500) || s.ports.ResolveCatalog == nil {
		return nil, clInvalid("Coding harus mengacu diagnosis/procedure berkode, posisi dan sumber yang sah.")
	}
	active, e := s.activeCodings(ctx, tx, c)
	if e != nil {
		return nil, e
	}
	var previous *ClaimCoding
	for i := range active {
		v := &active[i]
		if in.ReplacesID != nil && v.ID == *in.ReplacesID {
			previous = v
		}
		if v.Kind == in.Kind && !in.Withdrawn && (in.ReplacesID == nil || v.ID != *in.ReplacesID) && ((v.Code == strings.ToUpper(in.Code)) || in.Kind == "diagnosis" && in.Position == "primary" && v.Position == "primary") {
			return nil, clConflict("Coding aktif duplikat atau diagnosis utama sudah ada; gunakan replaces_id.")
		}
	}
	if in.ReplacesID != nil && (previous == nil || previous.Kind != in.Kind) {
		return nil, clConflict("Coding yang diganti bukan versi aktif kasus/jenis ini.")
	}
	if in.Withdrawn && previous == nil {
		return nil, clInvalid("Penarikan coding memerlukan replaces_id aktif.")
	}
	if len(active) >= 100 && previous == nil {
		return nil, clConflict("Maksimal100 coding aktif per kasus.")
	}
	source, e := s.ports.ResolveCatalog(ctx, tx, p.FacilityID, in.Kind, in.Code, s.now())
	if e != nil {
		return nil, clInvalid("Coding belum aktif pada katalog owner/versi yang dipilih.")
	}
	if in.Withdrawn {
		source = previous.SourceSnapshot
		in.Code = previous.Code
		in.Position = previous.Position
	}
	found := false
	for _, d := range b.Clinical.FinalDocuments {
		if d.ID == in.SourceRef {
			found = true
		}
	}
	if !found {
		return nil, clInvalid("Source_ref coding harus ID dokumen final pada konteks RME.")
	}
	v := ClaimCoding{ID: clID(), FacilityID: p.FacilityID, CaseID: c.ID, Kind: in.Kind, Code: strings.ToUpper(in.Code), Position: in.Position, SourceRef: in.SourceRef, SourceSnapshot: source, ReplacesID: in.ReplacesID, Withdrawn: in.Withdrawn, Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedBy: p.ID, CreatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "coding", v.ID, 1); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "claim_coding", v.ID, 1, "coding_recorded", v)
	return map[string]any{"item": v, "case": c}, e
}

type ClaimDocumentInput struct {
	ClaimActionInput
	Kind          string  `json:"kind"`
	Reference     string  `json:"reference"`
	ContentSHA256 string  `json:"content_sha256"`
	Notes         string  `json:"notes"`
	ReplacesID    *string `json:"replaces_id"`
}

func (s *ClaimsService) addDocument(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ClaimDocumentInput) (any, error) {
	c, b, e := s.boundCase(ctx, tx, p, id, &in.ClaimContextInput)
	if e != nil {
		return nil, e
	}
	if e = clVersion(c.Version, in.Version); e != nil {
		return nil, e
	}
	if e = clMutable(c); e != nil {
		return nil, e
	}
	if e = clEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if !clDocumentKind(in.Kind) || !clText(in.Reference, 3, 500) || !clSHA.MatchString(in.ContentSHA256) || !clText(in.Notes, 3, 4000) {
		return nil, clInvalid("Jenis, referensi, hash dan keterangan dokumen wajib sah.")
	}
	active, e := s.activeDocuments(ctx, tx, c)
	if e != nil {
		return nil, e
	}
	replaced := in.ReplacesID == nil
	for _, d := range active {
		if in.ReplacesID != nil && d.ID == *in.ReplacesID && d.Kind == in.Kind {
			replaced = true
		}
		if d.Kind == in.Kind && (in.ReplacesID == nil || d.ID != *in.ReplacesID) {
			return nil, clConflict("Jenis bukti aktif sudah ada; gunakan replaces_id untuk koreksi.")
		}
	}
	if !replaced {
		return nil, clConflict("Bukti yang diganti bukan versi aktif kasus/jenis ini.")
	}
	verification := "operator_attested_reference"
	var source any = map[string]any{"reference": in.Reference, "sha256": in.ContentSHA256, "verification": verification}
	if in.Kind == "clinical_summary" {
		found := false
		for _, d := range b.Clinical.FinalDocuments {
			if d.ID == in.Reference && d.SHA256 == in.ContentSHA256 {
				found = true
				source = d
			}
		}
		if !found {
			return nil, clConflict("Bukti klinis harus ID/hash dokumen final owner yang sama.")
		}
		verification = "owner_snapshot"
	}
	if in.Kind == "service_detail" {
		if in.Reference != b.Invoice.ID || in.ContentSHA256 != b.Invoice.ContentHash {
			return nil, clConflict("Rincian invoice harus menggunakan ID/content_hash owner terkini.")
		}
		source = b.Invoice.Snapshot
		verification = "owner_snapshot"
	}
	v := ClaimDocument{ID: clID(), FacilityID: p.FacilityID, CaseID: c.ID, Kind: in.Kind, Reference: in.Reference, ContentSHA256: in.ContentSHA256, Notes: in.Notes, Verification: verification, SourceSnapshot: clRaw(source), ReplacesID: in.ReplacesID, Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedBy: p.ID, CreatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "document", v.ID, 1); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "claim_document", v.ID, 1, "document_recorded", v)
	return map[string]any{"item": v, "case": c}, e
}

type ClaimGrouperInput struct {
	ClaimActionInput
	GroupCode      string `json:"group_code"`
	Description    string `json:"description"`
	Amount         string `json:"amount"`
	SchemaVersion  string `json:"schema_version"`
	GrouperVersion string `json:"grouper_version"`
	ResultRef      string `json:"result_ref"`
	ResultSHA256   string `json:"result_sha256"`
}

func (s *ClaimsService) addGrouper(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ClaimGrouperInput) (any, error) {
	c, _, e := s.boundCase(ctx, tx, p, id, &in.ClaimContextInput)
	if e != nil {
		return nil, e
	}
	if e = clVersion(c.Version, in.Version); e != nil {
		return nil, e
	}
	if e = clMutable(c); e != nil {
		return nil, e
	}
	if e = clEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	profile, e := clProfileOf(c)
	if e != nil {
		return nil, e
	}
	amount, e := clMoney(in.Amount, true)
	if e != nil {
		return nil, e
	}
	if !revCode.MatchString(in.GroupCode) || !clText(in.Description, 3, 1000) || !clText(in.ResultRef, 3, 500) || !clSHA.MatchString(in.ResultSHA256) || profile.SchemaVersion != in.SchemaVersion || profile.GrouperVersion != in.GrouperVersion {
		return nil, clInvalid("Hasil grouper manual harus bersumber eksplisit dan versi cocok profil.")
	}
	v := ClaimGrouper{ID: clID(), FacilityID: p.FacilityID, CaseID: c.ID, GroupCode: in.GroupCode, Description: in.Description, Amount: amount, SchemaVersion: in.SchemaVersion, GrouperVersion: in.GrouperVersion, ResultRef: in.ResultRef, ResultSHA256: in.ResultSHA256, Source: "manual_attested_result", Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedBy: p.ID, CreatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "grouper", v.ID, 1); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "claim_grouper", v.ID, 1, "grouper_recorded", v)
	return map[string]any{"item": v, "case": c}, e
}
