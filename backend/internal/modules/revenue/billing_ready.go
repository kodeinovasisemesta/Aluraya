package revenue

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// readyToBillHTTP lists completed visits (outpatient, IGD, inpatient) from the last 30 days
// that have no invoice yet, so the billing officer or cashier can open a draft
// with every eligible charge preselected (C2). Identity is still confirmed by
// a person before the draft is created.
func (s *BillingService) readyToBillHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := bPrincipal(w, r)
	if !ok {
		return
	}
	if s.ports.CompletedVisits == nil {
		bFailure(w, bUnavailable("Daftar kunjungan selesai belum tersedia."))
		return
	}
	items, e := s.readyToBill(r.Context(), p.FacilityID)
	if e != nil {
		bFailure(w, e)
		return
	}
	revRespond(w, http.StatusOK, map[string]any{"items": items})
}

func (s *BillingService) readyToBill(ctx context.Context, facility string) ([]map[string]any, error) {
	visits, e := s.ports.CompletedVisits(ctx, s.db, facility, s.now().Add(-30*24*time.Hour), 200)
	if e != nil {
		return nil, e
	}
	reviewed, e := s.reviewedEpisodes(ctx, facility, s.now().Add(-30*24*time.Hour))
	if e != nil {
		return nil, e
	}
	ids := make([]string, 0, len(visits)+len(reviewed))
	for _, v := range visits {
		ids = append(ids, v.EncounterID)
	}
	for _, v := range reviewed {
		ids = append(ids, v.EncounterID)
	}
	billed := map[string]bool{}
	if len(ids) > 0 {
		var rows []string
		if e = s.db.WithContext(ctx).Raw("SELECT DISTINCT encounter_id::text FROM revenue.billing_invoices WHERE facility_id=? AND status<>'void' AND encounter_id IN ?", facility, ids).Scan(&rows).Error; e != nil {
			return nil, e
		}
		for _, id := range rows {
			billed[id] = true
		}
	}
	type identity struct{ Name, MRN string }
	items := []map[string]any{}
	listed := map[string]bool{}
	// F5: inpatient episodes whose bill was reviewed come first; the patient
	// may still be admitted.
	for _, v := range reviewed {
		if billed[v.EncounterID] || len(items) == 50 {
			continue
		}
		var snap struct {
			Canonical identity `json:"canonical"`
			Original  identity `json:"original"`
		}
		_ = json.Unmarshal(v.PatientSnapshot, &snap)
		who := snap.Canonical
		if who.Name == "" {
			who = snap.Original
		}
		listed[v.EncounterID] = true
		items = append(items, map[string]any{"encounter_id": v.EncounterID, "encounter_kind": "inpatient", "original_patient_id": v.OriginalPatientID, "patient_name": who.Name, "mrn": who.MRN, "reviewed_at": v.ReviewedAt, "reviewed_total": v.NetTotal, "reviewed_count": v.ChargeCount})
	}
	for _, v := range visits {
		if billed[v.EncounterID] || listed[v.EncounterID] || len(items) == 50 {
			continue
		}
		var snap struct {
			Canonical identity `json:"canonical"`
			Original  identity `json:"original"`
		}
		_ = json.Unmarshal(v.PatientSnapshot, &snap)
		who := snap.Canonical
		if who.Name == "" {
			who = snap.Original
		}
		items = append(items, map[string]any{"encounter_id": v.EncounterID, "encounter_kind": v.EncounterKind, "original_patient_id": v.OriginalPatientID, "patient_name": who.Name, "mrn": who.MRN, "service_date": v.ServiceDate, "completed_at": v.CompletedAt})
	}
	return items, nil
}
