package mpi

import (
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	"context"
	"gorm.io/gorm"
)

// ResolveReference requires the calling use case's transaction. The caller must
// still check its own authorization and record a reference use on clinical write.
func (s *Service) ResolveReference(ctx context.Context, tx *gorm.DB, facilityID, patientID string) (mpiapi.Resolution, error) {
	if tx == nil {
		return mpiapi.Resolution{}, mpiInvalid("Transaksi pemanggil wajib digunakan untuk resolusi pasien.")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return mpiapi.Resolution{}, mpiInvalid("Resolusi pasien harus berada di transaksi domain pemanggil.")
	}
	p, chain, e := s.resolveCanonical(ctx, tx, facilityID, patientID)
	if e != nil {
		return mpiapi.Resolution{}, e
	}
	return mpiapi.Resolution{RequestedPatientID: patientID, CanonicalPatientID: p.ID, MRN: p.MRN, Version: p.Version, AliasChain: chain}, nil
}
