package frontdesk

import (
	"net/http"

	"aluraya/backend/internal/platform/printing"
	"gorm.io/gorm"
)

// printRegistrationSlipHTTP records one print of the outpatient registration
// slip (B1). The slip itself is rendered by the web from data the caller can
// already read; this endpoint only numbers and audits the print.
func (s *Service) printRegistrationSlipHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !fdUUID.MatchString(id) {
		fdFailure(w, fdInvalid("Referensi kunjungan harus UUID."))
		return
	}
	var receipt printing.Receipt
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var found int64
		if err := tx.Model(&Encounter{}).Where("facility_id=? AND id=? AND encounter_kind='outpatient'", p.FacilityID, id).Count(&found).Error; err != nil {
			return err
		}
		if found == 0 {
			return gorm.ErrRecordNotFound
		}
		var err error
		receipt, err = printing.Record(r.Context(), tx, p.FacilityID, p.ID, "registration_slip", id, requestID(r), 1, s.now())
		return err
	})
	if err != nil {
		fdFailure(w, err)
		return
	}
	fdRespond(w, http.StatusCreated, receipt)
}

// printQueueTicketHTTP records one print of a queue ticket (B2). Any ticket of
// the facility can be reprinted while the visit exists; the ticket itself
// carries no patient name.
func (s *Service) printQueueTicketHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !fdUUID.MatchString(id) {
		fdFailure(w, fdInvalid("Referensi tiket harus UUID."))
		return
	}
	var receipt printing.Receipt
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var found int64
		if err := tx.Model(&QueueTicket{}).Where("facility_id=? AND id=?", p.FacilityID, id).Count(&found).Error; err != nil {
			return err
		}
		if found == 0 {
			return gorm.ErrRecordNotFound
		}
		var err error
		receipt, err = printing.Record(r.Context(), tx, p.FacilityID, p.ID, "queue_ticket", id, requestID(r), 1, s.now())
		return err
	})
	if err != nil {
		fdFailure(w, err)
		return
	}
	fdRespond(w, http.StatusCreated, receipt)
}
