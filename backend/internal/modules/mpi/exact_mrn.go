package mpi

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	mpiapi "aluraya/backend/internal/modules/mpi/api"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func validExactMRN(mrn string) bool {
	if !utf8.ValidString(mrn) || len(mrn) < 2 || len(mrn) > 80 {
		return false
	}
	for _, r := range mrn {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// ResolveExactMRN resolves one facility-scoped MRN, including historical MRNs
// whose patients now point to a canonical patient. It never guesses when
// case-insensitive matching encounters more than one stored MRN.
func (s *Service) ResolveExactMRN(ctx context.Context, tx *gorm.DB, facilityID, mrn string) (mpiapi.Resolution, error) {
	if tx == nil || tx.Statement == nil {
		return mpiapi.Resolution{}, mpiInvalid("Resolusi nomor RM memerlukan transaksi pemanggil.")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return mpiapi.Resolution{}, mpiInvalid("Resolusi nomor RM memerlukan transaksi pemanggil.")
	}
	if strings.IndexFunc(mrn, unicode.IsControl) >= 0 {
		return mpiapi.Resolution{}, mpiInvalid("Nomor RM tidak valid.")
	}
	mrn = strings.TrimSpace(mrn)
	if !mpiUUID.MatchString(facilityID) || !validExactMRN(mrn) {
		return mpiapi.Resolution{}, mpiInvalid("Nomor RM tidak valid.")
	}
	var rows []struct{ ID string }
	// Do not put the identifier in SQL logs, including error logs.
	read := tx.Session(&gorm.Session{Logger: logger.Discard}).WithContext(ctx)
	if err := read.Table("mpi.patients").Select("id").Where("facility_id=? AND lower(mrn)=lower(?)", facilityID, mrn).Order("id").Limit(2).Find(&rows).Error; err != nil {
		return mpiapi.Resolution{}, err
	}
	if len(rows) == 0 {
		return mpiapi.Resolution{}, gorm.ErrRecordNotFound
	}
	if len(rows) > 1 {
		return mpiapi.Resolution{}, mpiapi.ErrAmbiguousMRN
	}
	return s.ResolveReference(ctx, read, facilityID, rows[0].ID)
}
