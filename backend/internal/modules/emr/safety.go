package emr

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/httpserver"
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"net/http"
	"strings"
	"time"
)

func (s *Service) currentSafety(ctx context.Context, tx *gorm.DB, facility, encID string) (SafetyReview, error) {
	var item SafetyReview
	e := tx.WithContext(ctx).Where("facility_id=? AND encounter_id=?", facility, encID).Take(&item).Error
	return item, e
}
func (s *Service) safetyHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	var in SafetyInput
	if !emrDecode(w, r, &in) {
		return
	}
	if !strings.EqualFold(in.EncounterID, r.PathValue("id")) {
		emrFailure(w, emrConflict("Konteks kunjungan berbeda."))
		return
	}
	s.mutationHTTP(w, r, p, "safety."+strings.ToLower(in.EncounterID), in.IdempotencyKey, in, 200, func(tx *gorm.DB) (any, error) {
		var item SafetyReview
		e := tx.WithContext(r.Context()).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND encounter_id=?", p.FacilityID, in.EncounterID).Take(&item).Error
		create := errors.Is(e, gorm.ErrRecordNotFound)
		if e != nil && !create {
			return nil, e
		}
		if create && in.Version != 0 {
			return nil, emrConflict("Review keselamatan belum ada; gunakan versi0.")
		}
		if !create {
			if e = emrVersion(item.Version, in.Version); e != nil {
				return nil, e
			}
		}
		bound, e := s.authorize(r.Context(), tx, p, in.EncounterID, &in.ContextInput, "safety:"+in.EncounterID+":"+strconvInt(in.Version+1))
		if e != nil {
			return nil, e
		}
		if in.AllergyStatus != "unknown" && in.AllergyStatus != "reviewed_none" && in.AllergyStatus != "present" {
			return nil, emrInvalid("Pilih status alergi unknown, reviewed_none atau present.")
		}
		if in.AllergyStatus == "present" && len(in.Allergies) == 0 || in.AllergyStatus != "present" && len(in.Allergies) != 0 || len(in.Allergies) > 50 || len(in.Problems) > 50 || !emrText(in.Source, 1, 500) || in.ReviewedAt.IsZero() || in.ReviewedAt.After(s.now().Add(5*time.Minute)) {
			return nil, emrInvalid("Review alergi/masalah, sumber dan waktu tidak valid.")
		}
		for _, a := range in.Allergies {
			if !emrText(a.Substance, 1, 200) || len(a.Manifestation) > 1000 || (a.Severity != "unknown" && a.Severity != "mild" && a.Severity != "moderate" && a.Severity != "severe") {
				return nil, emrInvalid("Alergen, manifestasi dan derajat perlu dicatat secara eksplisit.")
			}
			if a.DrugCode != "" {
				if s.ports.ResolveDrug == nil {
					return nil, emrInvalid("Resolver obat belum tersedia.")
				}
				if _, e = s.ports.ResolveDrug(r.Context(), tx, p.FacilityID, a.DrugCode, s.now()); e != nil {
					return nil, emrInvalid("Kode obat alergi belum aktif; catat zat dari sumber sebagai teks bila kode tidak tersedia.")
				}
			}
		}
		for i, v := range in.Problems {
			if !emrCode.MatchString(v.Code) || (v.Status != "active" && v.Status != "resolved") || s.ports.ResolveCatalog == nil {
				return nil, emrInvalid("Masalah harus mengacu kode diagnosis dan status aktif/resolved.")
			}
			raw, e := s.ports.ResolveCatalog(r.Context(), tx, p.FacilityID, "diagnosis", v.Code, s.now())
			if e != nil {
				return nil, emrInvalid("Kode masalah belum aktif pada katalog.")
			}
			in.Problems[i].Snapshot = raw
			var value struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(raw, &value)
			in.Problems[i].Name = value.Name
		}
		if in.Allergies == nil {
			in.Allergies = []Allergy{}
		}
		if in.Problems == nil {
			in.Problems = []ProblemEntry{}
		}
		if create {
			item = SafetyReview{ID: emrID(), FacilityID: p.FacilityID, EncounterID: bound.Encounter.ID, OriginalPatientID: bound.Encounter.OriginalPatientID}
		}
		item.CanonicalPatientID = bound.Patient.Canonical.ID
		item.AllergyStatus = in.AllergyStatus
		item.Allergies = in.Allergies
		item.Problems = in.Problems
		item.Source = in.Source
		item.ReviewedAt = in.ReviewedAt
		item.Version = in.Version + 1
		item.AuthorID = p.ID
		item.UpdatedAt = s.now()
		if create {
			e = tx.Create(&item).Error
		} else {
			e = tx.Save(&item).Error
		}
		if e != nil {
			return nil, e
		}
		snapshot, e := json.Marshal(item)
		if e != nil {
			return nil, e
		}
		if e = tx.Create(&SafetyHistory{ID: emrID(), FacilityID: p.FacilityID, ReviewID: item.ID, Version: item.Version, Snapshot: snapshot, ActorID: p.ID, OccurredAt: s.now()}).Error; e != nil {
			return nil, e
		}
		if e = s.event(r.Context(), tx, p, "emr.safety.reviewed", "emr_safety", item.ID, httpserver.RequestID(r.Context())); e != nil {
			return nil, e
		}
		return item, nil
	})
}

// SafetyEvidence allows the order module to preserve clinician-reviewed data;
// it makes no inference about allergy classes, interactions or prescribing.
func (s *Service) safetyEvidence(ctx context.Context, tx *gorm.DB, c ClinicalContext) (SafetyReview, []SafetyReview, error) {
	current, e := s.currentSafety(ctx, tx, c.Encounter.FacilityID, c.Encounter.ID)
	if errors.Is(e, gorm.ErrRecordNotFound) {
		e = nil
	}
	if e != nil {
		return current, nil, e
	}
	previous := []SafetyReview{}
	if s.ports.MPIReferenceGroups == nil {
		return current, nil, emrInvalid("Resolver riwayat identitas belum tersedia.")
	}
	ids, e := s.ports.MPIReferenceGroups.ResolveReferenceIDs(ctx, tx, c.Encounter.FacilityID, c.Encounter.OriginalPatientID)
	if e != nil {
		return current, nil, e
	}
	e = tx.WithContext(ctx).Where("facility_id=? AND encounter_id<>? AND (original_patient_id IN ? OR canonical_patient_id IN ?)", c.Encounter.FacilityID, c.Encounter.ID, ids, ids).Order("reviewed_at DESC,id").Limit(10).Find(&previous).Error
	return current, previous, e
}

var _ = identityapi.Principal{}
