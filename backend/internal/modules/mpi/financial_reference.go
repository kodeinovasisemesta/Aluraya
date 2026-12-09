package mpi

import (
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	"context"
	"gorm.io/gorm"
)

// SnapshotReference is called after RecordReferenceUse has locked the identity
// group, in the same transaction. The consuming use case still authorizes its
// own operation; this projection grants no care-team or portal access.
func (s *Service) SnapshotReference(ctx context.Context, tx *gorm.DB, facilityID, originalID string) (mpiapi.IdentitySnapshot, error) {
	if tx == nil || tx.Statement == nil {
		return mpiapi.IdentitySnapshot{}, mpiInvalid("Snapshot memerlukan transaksi pemanggil.")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return mpiapi.IdentitySnapshot{}, mpiInvalid("Snapshot memerlukan transaksi pemanggil.")
	}
	original, err := s.loadPatient(ctx, tx, facilityID, originalID, false)
	if err != nil {
		return mpiapi.IdentitySnapshot{}, err
	}
	canonical, chain, err := s.resolveCanonical(ctx, tx, facilityID, originalID)
	if err != nil {
		return mpiapi.IdentitySnapshot{}, err
	}
	projection := func(p Patient) mpiapi.IdentityReference {
		return mpiapi.IdentityReference{ID: p.ID, MRN: p.MRN, Name: p.Name, BirthDate: p.BirthDate, Sex: p.Sex, IdentityStatus: p.IdentityStatus, Version: p.Version}
	}
	return mpiapi.IdentitySnapshot{Original: projection(original), Canonical: projection(canonical), Resolution: mpiapi.Resolution{RequestedPatientID: original.ID, CanonicalPatientID: canonical.ID, MRN: canonical.MRN, Version: canonical.Version, AliasChain: chain}}, nil
}
