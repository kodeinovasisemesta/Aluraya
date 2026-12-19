package mpi

import (
	"net/http"

	"aluraya/backend/internal/platform/httpserver"
	"aluraya/backend/internal/platform/printing"
	"gorm.io/gorm"
)

// printLabelHTTP records one print of patient labels (B2) with the number of
// copies. The web prints name, MRN, birth date and an MRN barcode, all of
// which the caller can already read with mpi.read.
func (s *Service) printLabelHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := mpiPrincipal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	copies, err := printing.DecodeCopies(r)
	if err != nil || !mpiUUID.MatchString(id) {
		mpiFailure(w, mpiInvalid("Jumlah label 1 sampai 20 dan referensi pasien harus UUID."))
		return
	}
	var receipt printing.Receipt
	err = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var found int64
		if e := tx.Model(&Patient{}).Where("facility_id=? AND id=?", p.FacilityID, id).Count(&found).Error; e != nil {
			return e
		}
		if found == 0 {
			return gorm.ErrRecordNotFound
		}
		var e error
		receipt, e = printing.Record(r.Context(), tx, p.FacilityID, p.ID, "patient_label", id, httpserver.RequestID(r.Context()), copies, s.now())
		return e
	})
	if err != nil {
		mpiFailure(w, err)
		return
	}
	mpiRespond(w, http.StatusCreated, receipt)
}
