package revenue

import (
	"context"
	"strings"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

func (s *ClaimsService) editProfile(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ClaimProfileInput) (any, error) {
	v, e := s.profile(ctx, tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	if e = clVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	if v.Status != "draft" {
		return nil, clConflict("Hanya draft profil dapat diedit; revisi versi aktif dahulu.")
	}
	if strings.ToUpper(strings.TrimSpace(in.Code)) != v.Code || in.PayerKind != v.PayerKind {
		return nil, clInvalid("Kode dan jenis penjamin lineage tidak dapat diganti.")
	}
	if !clText(in.Name, 2, 200) || !clText(in.SchemaVersion, 1, 100) || !clText(in.GrouperVersion, 1, 100) || (in.VClaimAdapter != "disabled" && in.VClaimAdapter != "manual_reference") || (in.EKlaimAdapter != "disabled" && in.EKlaimAdapter != "manual_handoff") || in.ManualTransport != "manual_handoff" || !clText(in.Instructions, 10, 4000) || len(in.RequiredDocuments) < 2 || len(in.RequiredDocuments) > 5 {
		return nil, clInvalid("Profil/versi/checklist dan mode manual wajib valid.")
	}
	seen := map[string]bool{}
	for _, kind := range in.RequiredDocuments {
		if !clDocumentKind(kind) || seen[kind] {
			return nil, clInvalid("Checklist dokumen tidak sah/duplikat.")
		}
		seen[kind] = true
	}
	if !seen["clinical_summary"] || !seen["service_detail"] {
		return nil, clInvalid("Clinical_summary dan service_detail wajib pada checklist.")
	}
	v.Name = in.Name
	v.SchemaVersion = in.SchemaVersion
	v.GrouperVersion = in.GrouperVersion
	v.RequiredDocuments = clRaw(in.RequiredDocuments)
	v.VClaimAdapter = in.VClaimAdapter
	v.EKlaimAdapter = in.EKlaimAdapter
	v.ManualTransport = in.ManualTransport
	v.Instructions = in.Instructions
	v.UpdatedBy = p.ID
	v.Version++
	v.UpdatedAt = s.now()
	if e = tx.Save(&v).Error; e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, nil, "claim_profile", v.ID, v.Version, "profile_edited", v)
	return map[string]any{"item": v}, e
}
