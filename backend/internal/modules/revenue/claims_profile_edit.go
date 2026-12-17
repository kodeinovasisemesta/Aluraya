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
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	if in.Code != v.Code || in.PayerKind != v.PayerKind {
		return nil, clInvalid("Kode dan jenis penjamin lineage tidak dapat diganti.")
	}
	if err := in.validate(); err != nil {
		return nil, err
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
