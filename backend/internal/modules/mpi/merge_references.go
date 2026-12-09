package mpi

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"aluraya/backend/internal/platform/audit"
	"gorm.io/gorm"
)

type ReferenceUse struct {
	ID                 string    `json:"id"`
	FacilityID         string    `json:"facility_id"`
	OriginalPatientID  string    `json:"original_patient_id"`
	CanonicalPatientID string    `json:"canonical_patient_id"`
	OriginalVersion    int64     `json:"original_version"`
	CanonicalVersion   int64     `json:"canonical_version"`
	Domain             string    `json:"domain"`
	ObjectKey          string    `json:"object_key"`
	CreatedAt          time.Time `json:"created_at"`
}

func (ReferenceUse) TableName() string { return "mpi.reference_uses" }

var referenceDomain = regexp.MustCompile(`^[a-z][a-z0-9_.-]{1,63}$`)

// RecordReferenceUse is the transaction boundary for future domain consumers.
// Call it with the same transaction that writes the domain reference, preserve
// the original patient UUID and the clinical identity snapshot in that domain,
// and never rewrite historical clinical rows during an MPI merge. No HTTP route
// exposes this hook: it is not a way to grant patient/portal access.
func (s *Service) RecordReferenceUse(ctx context.Context, tx *gorm.DB, facilityID, originalPatientID, domain, objectKey string) error {
	originalPatientID = strings.ToLower(originalPatientID)
	if tx == nil || !referenceDomain.MatchString(domain) || len(strings.TrimSpace(objectKey)) < 1 || len(objectKey) > 128 {
		return mpiInvalid("Referensi domain memerlukan transaksi dan kunci objek opak yang valid.")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return mpiInvalid("Pemakaian referensi harus berada di transaksi domain pemanggil.")
	}
	canonical, _, err := s.resolveCanonical(ctx, tx, facilityID, originalPatientID)
	if err != nil {
		return err
	}
	var original Patient
	if canonical.ID == originalPatientID {
		original, err = s.loadPatient(ctx, tx, facilityID, originalPatientID, true)
	} else {
		original, _, err = s.lockMergePatients(ctx, tx, facilityID, originalPatientID, canonical.ID)
	}
	if err != nil {
		return err
	}
	resolved, _, err := s.resolveCanonical(ctx, tx, facilityID, originalPatientID)
	if err != nil {
		return err
	}
	if resolved.ID != canonical.ID {
		return mpiConflict("Rantai identitas berubah. Ulangi transaksi referensi.")
	}
	canonical = resolved
	// A key identifies one immutable domain-object version. Replaying an older
	// key after an MPI transition must not silently discard the newer use and
	// thereby bypass recovery's reference fence.
	var prior ReferenceUse
	err = tx.WithContext(ctx).Where("facility_id=? AND domain=? AND object_key=? AND original_patient_id=?", facilityID, domain, strings.TrimSpace(objectKey), original.ID).Take(&prior).Error
	if err == nil {
		if prior.CanonicalPatientID != canonical.ID || prior.OriginalVersion != original.Version || prior.CanonicalVersion != canonical.Version {
			return mpiConflict("Kunci referensi sudah merekam versi identitas berbeda. Gunakan kunci versi objek domain baru.")
		}
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	id, err := audit.NewID()
	if err != nil {
		return err
	}
	v := ReferenceUse{ID: id, FacilityID: facilityID, OriginalPatientID: original.ID, CanonicalPatientID: canonical.ID, OriginalVersion: original.Version, CanonicalVersion: canonical.Version, Domain: domain, ObjectKey: strings.TrimSpace(objectKey), CreatedAt: s.now()}
	return tx.WithContext(ctx).Create(&v).Error
}
