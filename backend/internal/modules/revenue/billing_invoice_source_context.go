package revenue

import (
	"encoding/json"
	"net/http"
	"strings"

	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
)

// invoiceSourceContext exposes only the current canonical identity necessary to
// confirm an eligible service charge. It is not a general MPI search.
func (s *BillingService) invoiceSourceContext(w http.ResponseWriter, r *http.Request) {
	p, ok := bPrincipal(w, r)
	if !ok {
		return
	}
	id := strings.ToLower(r.PathValue("id"))
	if !revUUID.MatchString(id) {
		bFailure(w, gorm.ErrRecordNotFound)
		return
	}
	var result map[string]any
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		ctx := r.Context()
		if e := s.lock(ctx, tx, p); e != nil {
			return e
		}
		if s.ports.MPIIdentitySnapshots == nil {
			return bUnavailable("Konteks identitas billing belum tersedia.")
		}
		var c Charge
		if e := tx.Where("facility_id=? AND id=? AND kind='charge'", p.FacilityID, id).Take(&c).Error; e != nil {
			return e
		}
		snap, e := s.ports.MPIIdentitySnapshots.SnapshotReference(ctx, tx, p.FacilityID, c.OriginalPatientID)
		if e != nil {
			return e
		}
		charge, raw, e := s.actualCharge(ctx, tx, p, id, "", snap.Canonical.ID)
		if e != nil {
			return e
		}
		if _, e = s.chargeFinance(ctx, tx, p.FacilityID, charge); e != nil {
			return e
		}
		var count int64
		if e = tx.Model(&BillingBinding{}).Where("facility_id=? AND charge_id=? AND active", p.FacilityID, id).Count(&count).Error; e != nil {
			return e
		}
		if count != 0 {
			return bConflict("Charge sudah terikat; muat ulang sumber billing.")
		}
		var source billingChargeSource
		if json.Unmarshal(raw, &source) != nil || !revUUID.MatchString(source.EncounterID) {
			return bConflict("Kunjungan sumber belum dapat dipastikan.")
		}
		patient := snap.Canonical
		result = map[string]any{"item": map[string]any{
			"patient":      map[string]any{"id": patient.ID, "mrn": patient.MRN, "name": patient.Name, "birth_date": patient.BirthDate, "sex": patient.Sex, "version": patient.Version},
			"encounter_id": source.EncounterID,
		}}
		return s.event(ctx, tx, p, "invoice_source_context_read", "charge", id, 0, nil, httpserver.RequestID(ctx))
	})
	if err != nil {
		bFailure(w, err)
		return
	}
	revRespond(w, http.StatusOK, result)
}
