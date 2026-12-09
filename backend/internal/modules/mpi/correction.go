package mpi

import (
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"bytes"
	"encoding/json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"net/http"
	"strings"
)

type CorrectionInput struct {
	Version            int64           `json:"version"`
	Reason             string          `json:"reason"`
	VerificationSource string          `json:"verification_source"`
	EvidenceNote       string          `json:"evidence_note"`
	Patch              json.RawMessage `json:"patch"`
}

func inputFromPatient(p Patient) PatientInput {
	in := PatientInput{Name: p.Name, BirthDate: p.BirthDate, Sex: p.Sex, IdentityStatus: p.IdentityStatus, IdentityKind: p.IdentityKind, InfantOfPatientID: p.InfantOfPatientID, Phone: p.Phone, Email: p.Email, Address: p.Address, VerificationSource: p.VerificationSource, EvidenceNote: p.EvidenceNote, Identifiers: []IdentifierInput{}, RelatedPeople: []RelatedInput{}}
	for _, i := range p.Identifiers {
		in.Identifiers = append(in.Identifiers, IdentifierInput{System: i.System, Value: i.Value})
	}
	for _, v := range p.RelatedPeople {
		from := v.ValidFrom
		in.RelatedPeople = append(in.RelatedPeople, RelatedInput{Name: v.Name, Relationship: v.Relationship, RelatedPatientID: v.RelatedPatientID, Phone: v.Phone, Email: v.Email, EvidenceType: v.EvidenceType, EvidenceReference: v.EvidenceReference, ValidFrom: &from, ValidUntil: v.ValidUntil})
	}
	return in
}
func (s *Service) patched(p Patient, c CorrectionInput) (PatientInput, error) {
	var patch map[string]json.RawMessage
	if e := json.Unmarshal(c.Patch, &patch); e != nil || len(patch) == 0 {
		return PatientInput{}, mpiInvalid("Patch koreksi harus objek berisi perubahan.")
	}
	allowed := map[string]bool{"name": true, "birth_date": true, "sex": true, "identity_status": true, "identity_kind": true, "infant_of_patient_id": true, "phone": true, "email": true, "address": true, "identifiers": true, "related_people": true}
	baseBytes, _ := json.Marshal(inputFromPatient(p))
	var base map[string]json.RawMessage
	_ = json.Unmarshal(baseBytes, &base)
	for key, value := range patch {
		if !allowed[key] {
			return PatientInput{}, mpiInvalid("Patch memuat field yang tidak dapat dikoreksi.")
		}
		base[key] = value
	}
	base["verification_source"], _ = json.Marshal(c.VerificationSource)
	base["evidence_note"], _ = json.Marshal(c.EvidenceNote)
	merged, _ := json.Marshal(base)
	var in PatientInput
	dec := json.NewDecoder(bytes.NewReader(merged))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil {
		return in, mpiInvalid("Nilai patch koreksi tidak valid.")
	}
	if e := normalizeInput(&in, s.now()); e != nil {
		return in, e
	}
	return in, nil
}
func (s *Service) proposeHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := mpiPrincipal(w, r)
	if !ok {
		return
	}
	var in CorrectionInput
	if !mpiDecode(w, r, &in) {
		return
	}
	in.Reason = strings.TrimSpace(in.Reason)
	in.EvidenceNote = strings.TrimSpace(in.EvidenceNote)
	if in.Version < 1 || !bounded(in.Reason, 10, 500) || !sourceValid(in.VerificationSource) || len(in.EvidenceNote) > 500 {
		mpiFailure(w, mpiInvalid("Versi, alasan koreksi 10–500 karakter dan provenance wajib diisi."))
		return
	}
	var item Correction
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		patient, e := s.loadPatient(r.Context(), tx, p.FacilityID, r.PathValue("id"), true)
		if e != nil {
			return e
		}
		if patient.Status != "active" || patient.Version != in.Version {
			return mpiConflict("Pasien telah berubah atau menjadi alias. Gunakan identitas kanonis dan versi terbaru.")
		}
		candidate, e := s.patched(patient, in)
		if e != nil {
			return e
		}
		if e = s.validateLinks(r.Context(), tx, p.FacilityID, patient.ID, candidate); e != nil {
			return e
		}
		id, e := audit.NewID()
		if e != nil {
			return e
		}
		item = Correction{ID: id, FacilityID: p.FacilityID, PatientID: patient.ID, BaseVersion: in.Version, Version: 1, Status: "pending", Reason: in.Reason, VerificationSource: in.VerificationSource, EvidenceNote: in.EvidenceNote, Patch: in.Patch, ProposedBy: p.ID, CreatedAt: s.now()}
		if e = tx.Create(&item).Error; e != nil {
			return e
		}
		return s.writeAudit(r.Context(), tx, p, "mpi.correction.proposed", "correction", id, httpserver.RequestID(r.Context()))
	})
	if e != nil {
		mpiFailure(w, e)
		return
	}
	mpiRespond(w, 201, map[string]any{"correction": item})
}
func (s *Service) reviewHTTP(w http.ResponseWriter, r *http.Request, approve bool) {
	p, ok := mpiPrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		Version int64  `json:"version"`
		Note    string `json:"note"`
	}
	if !mpiDecode(w, r, &in) {
		return
	}
	if in.Version < 1 || len(in.Note) > 500 || (!approve && !bounded(in.Note, 5, 500)) {
		mpiFailure(w, mpiInvalid("Versi dan catatan review tidak valid; penolakan memerlukan catatan."))
		return
	}
	id := r.PathValue("id")
	if !mpiUUID.MatchString(id) {
		mpiFailure(w, mpiInvalid("ID koreksi harus UUID."))
		return
	}
	var c Correction
	var patient Patient
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		// Always lock patient before the correction, matching merge's patient order.
		if e := tx.Where("id=? AND facility_id=?", id, p.FacilityID).Take(&c).Error; e != nil {
			return e
		}
		var e error
		patient, e = s.loadPatient(r.Context(), tx, p.FacilityID, c.PatientID, true)
		if e != nil {
			return e
		}
		if e = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&c).Error; e != nil {
			return e
		}
		if c.Version != in.Version || c.Status != "pending" {
			return mpiConflict("Koreksi sudah ditinjau atau versinya berubah.")
		}
		if c.ProposedBy == p.ID {
			return mpiForbidden("SEPARATE_REVIEWER_REQUIRED", "Koreksi harus ditinjau petugas berbeda dari pengaju.")
		}
		if approve {
			if patient.Status != "active" || patient.Version != c.BaseVersion {
				return mpiConflict("Identitas berubah sejak usulan dibuat; ajukan koreksi baru setelah tinjauan.")
			}
			candidate, e := s.patched(patient, CorrectionInput{Patch: c.Patch, VerificationSource: c.VerificationSource, EvidenceNote: c.EvidenceNote})
			if e != nil {
				return e
			}
			if e = s.validateLinks(r.Context(), tx, p.FacilityID, patient.ID, candidate); e != nil {
				return e
			}
			demographics(&patient, candidate, p.ID, s.now())
			patient.Version++
			if e = tx.Omit("Identifiers", "RelatedPeople", "MatchedAliases").Save(&patient).Error; e != nil {
				return e
			}
			if e = s.replaceIdentifiers(r.Context(), tx, patient, candidate.Identifiers, p.ID); e != nil {
				return e
			}
			var fields map[string]json.RawMessage
			_ = json.Unmarshal(c.Patch, &fields)
			if _, changed := fields["related_people"]; changed {
				if e = s.replaceRelated(r.Context(), tx, patient, candidate.RelatedPeople, p.ID); e != nil {
					return e
				}
			}
			if e = s.appendSnapshot(r.Context(), tx, patient, "correction", c.Reason, p.ID); e != nil {
				return e
			}
			c.Status = "approved"
		} else {
			c.Status = "rejected"
		}
		now := s.now()
		c.Version++
		c.ReviewedBy = &p.ID
		c.ReviewedAt = &now
		c.ReviewNote = strings.TrimSpace(in.Note)
		if e = tx.Model(&Correction{}).Where("id=? AND facility_id=?", c.ID, p.FacilityID).Select("status", "version", "reviewed_by", "reviewed_at", "review_note").Updates(&c).Error; e != nil {
			return e
		}
		patient, e = s.loadPatient(r.Context(), tx, p.FacilityID, patient.ID, false)
		if e != nil {
			return e
		}
		return s.writeAudit(r.Context(), tx, p, "mpi.correction."+c.Status, "correction", c.ID, httpserver.RequestID(r.Context()))
	})
	if e != nil {
		mpiFailure(w, e)
		return
	}
	mpiRespond(w, 200, map[string]any{"correction": c, "patient": patient})
}
func (s *Service) correctionsHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := mpiPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, e := mpiPagination(r)
	if e != nil {
		mpiFailure(w, e)
		return
	}
	q := s.db.WithContext(r.Context()).Where("facility_id=?", p.FacilityID)
	id := r.PathValue("id")
	if id != "" {
		if _, e = s.loadPatient(r.Context(), s.db, p.FacilityID, id, false); e != nil {
			mpiFailure(w, e)
			return
		}
		q = q.Where("patient_id=?", id)
	}
	if status := r.URL.Query().Get("status"); status != "" {
		if status != "pending" && status != "approved" && status != "rejected" {
			mpiFailure(w, mpiInvalid("Status koreksi tidak valid."))
			return
		}
		q = q.Where("status=?", status)
	}
	items := []Correction{}
	if e = q.Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&items).Error; e != nil {
		mpiFailure(w, e)
		return
	}
	if e = s.readAudit(r, p, "mpi.corrections.read", id); e != nil {
		mpiFailure(w, e)
		return
	}
	mpiRespond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
func (s *Service) correctionHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := mpiPrincipal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !mpiUUID.MatchString(id) {
		mpiFailure(w, mpiInvalid("ID koreksi harus UUID."))
		return
	}
	var c Correction
	if e := s.db.WithContext(r.Context()).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&c).Error; e != nil {
		mpiFailure(w, e)
		return
	}
	if e := s.readAudit(r, p, "mpi.correction.read", id); e != nil {
		mpiFailure(w, e)
		return
	}
	mpiRespond(w, 200, map[string]any{"correction": c})
}
