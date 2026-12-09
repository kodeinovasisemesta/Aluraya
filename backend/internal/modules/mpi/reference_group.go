package mpi

import (
	"context"
	"gorm.io/gorm"
)

// ResolveReferenceIDs returns only the current canonical UUID and predecessor
// UUIDs in the same facility. It is a search aid, not clinical authorization.
func (s *Service) ResolveReferenceIDs(ctx context.Context, tx *gorm.DB, facilityID, patientID string) ([]string, error) {
	resolution, err := s.ResolveReference(ctx, tx, facilityID, patientID)
	if err != nil {
		return nil, err
	}
	var ids []string
	err = tx.WithContext(ctx).Raw(`WITH RECURSIVE identity_group(id) AS (
	 SELECT id FROM mpi.patients WHERE facility_id=? AND id=?
	 UNION SELECT p.id FROM mpi.patients p JOIN identity_group g ON p.merged_into=g.id WHERE p.facility_id=? AND p.status='merged'
	) SELECT id FROM identity_group ORDER BY id LIMIT 10001`, facilityID, resolution.CanonicalPatientID, facilityID).Scan(&ids).Error
	if err != nil {
		return nil, err
	}
	if len(ids) > 10000 {
		return nil, mpiConflict("Kelompok alias terlalu besar untuk pencarian otomatis; perlukan penelaahan rekam medis.")
	}
	return ids, nil
}
