package emr

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/httpserver"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"net/http"
	"strings"
)

func (s *Service) RegisterRoutes(mux *http.ServeMux, access identityapi.Access) {
	add := func(method, path, permission string, h http.HandlerFunc) {
		mux.Handle(method+" /api/v1/emr/"+path, access.Require(permission)(h))
	}
	s.registerDischargePlan(mux, access)
	add("GET", "worklist", "emr.read", s.worklistHTTP)
	add("GET", "encounters/{id}/context", "emr.read", s.contextHTTP)
	add("GET", "encounters/{id}/timeline", "emr.read", s.timelineHTTP)
	add("GET", "encounters/{id}/references", "emr.read", s.referencesHTTP)
	add("GET", "encounters/{id}/diagnostic-results", "emr.read", s.listDiagnosticResultsHTTP)
	add("GET", "encounters/{id}/documents", "emr.read", s.documentsHTTP)
	add("POST", "encounters/{id}/documents", "emr.write", s.createDocumentHTTP)
	add("GET", "documents/{id}", "emr.read", s.getDocumentHTTP)
	add("PATCH", "documents/{id}", "emr.write", s.patchDocumentHTTP)
	add("POST", "documents/{id}/finalize", "emr.finalize", s.finalizeDocumentHTTP)
	add("POST", "documents/{id}/addenda", "emr.write", s.addendumHTTP)
	add("GET", "documents/{id}/export", "emr.export", s.exportHTTP)
	add("PUT", "encounters/{id}/safety", "emr.write", s.safetyHTTP)
	add("GET", "encounters/{id}/consents", "emr.read", s.consentsHTTP)
	add("POST", "encounters/{id}/consents", "emr.consent", s.createConsentHTTP)
	add("POST", "consents/{id}/revoke", "emr.consent", s.revokeConsentHTTP)
	s.RegisterOrderRoutes(mux, access)
}
func (s *Service) readContext(w http.ResponseWriter, r *http.Request, fn func(*gorm.DB, identityapi.Principal, ClinicalContext) (any, error)) {
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	var value any
	ctx := r.Context()
	if r.Method == http.MethodGet {
		ctx = teamRead(ctx)
	}
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		bound, e := s.authorize(ctx, tx, p, r.PathValue("id"), nil, "")
		if e != nil {
			return e
		}
		value, e = fn(tx, p, bound)
		if e != nil {
			return e
		}
		return s.event(r.Context(), tx, p, "emr.encounter.read", "emr_encounter", bound.Encounter.ID, httpserver.RequestID(r.Context()))
	})
	if e != nil {
		emrFailure(w, e)
		return
	}
	emrRespond(w, 200, value)
}
func (s *Service) worklistHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, e := emrPage(r)
	if e != nil {
		emrFailure(w, e)
		return
	}
	if s.ports.Worklist == nil {
		emrFailure(w, emrInvalid("Worklist klinis belum tersedia."))
		return
	}
	var result any
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		items, e := s.ports.Worklist.ListDoctorEncounters(r.Context(), tx, p.FacilityID, p.ID, limit, offset)
		if e != nil {
			return e
		}
		out := items[:0]
		for _, item := range items {
			if _, e := s.authorize(r.Context(), tx, p, item.ID, nil, ""); e == nil {
				out = append(out, item)
			} else {
				var problem *problem
				if !errors.As(e, &problem) || problem.Status != 403 {
					return e
				}
			}
		}
		result = map[string]any{"items": out, "limit": limit, "offset": offset}
		return s.event(r.Context(), tx, p, "emr.worklist.read", "emr_worklist", "", httpserver.RequestID(r.Context()))
	})
	if e != nil {
		emrFailure(w, e)
		return
	}
	emrRespond(w, 200, result)
}
func (s *Service) contextHTTP(w http.ResponseWriter, r *http.Request) {
	s.readContext(w, r, func(tx *gorm.DB, p identityapi.Principal, c ClinicalContext) (any, error) {
		current, previous, e := s.safetyEvidence(r.Context(), tx, c)
		if e != nil {
			return nil, e
		}
		var safety any
		if current.ID != "" {
			safety = current
		}
		return map[string]any{"context": c, "safety": safety, "previous_safety_reviews": previous}, nil
	})
}
func (s *Service) referencesHTTP(w http.ResponseWriter, r *http.Request) {
	s.readContext(w, r, func(tx *gorm.DB, p identityapi.Principal, c ClinicalContext) (any, error) {
		limit, offset, e := emrPage(r)
		if e != nil {
			return nil, e
		}
		if s.ports.ListReferences == nil {
			return nil, emrInvalid("Resolver daftar referensi belum tersedia.")
		}
		items, e := s.ports.ListReferences(r.Context(), tx, p.FacilityID, r.URL.Query().Get("kind"), s.now(), limit, offset)
		if e != nil {
			return nil, e
		}
		return map[string]any{"items": items, "limit": limit, "offset": offset}, nil
	})
}
func (s *Service) patientIDs(ctx context.Context, tx *gorm.DB, c ClinicalContext) ([]string, error) {
	if s.ports.MPIReferenceGroups == nil {
		return nil, emrInvalid("Resolver histori MPI belum tersedia.")
	}
	return s.ports.MPIReferenceGroups.ResolveReferenceIDs(ctx, tx, c.Encounter.FacilityID, c.Encounter.OriginalPatientID)
}
func (s *Service) timelineHTTP(w http.ResponseWriter, r *http.Request) {
	s.readContext(w, r, func(tx *gorm.DB, p identityapi.Principal, c ClinicalContext) (any, error) {
		ids, e := s.patientIDs(r.Context(), tx, c)
		if e != nil {
			return nil, e
		}
		documents := []Document{}
		consents := []Consent{}
		reviews := []SafetyReview{}
		query := func() *gorm.DB {
			return tx.WithContext(r.Context()).Where("facility_id=? AND (original_patient_id IN ? OR canonical_patient_id IN ?)", p.FacilityID, ids, ids)
		}
		if e = query().Where("(status='final' OR (encounter_id=? AND author_id=?))", c.Encounter.ID, p.ID).Order("created_at DESC,id").Limit(100).Find(&documents).Error; e != nil {
			return nil, e
		}
		if e = query().Order("created_at DESC,id").Limit(100).Find(&consents).Error; e != nil {
			return nil, e
		}
		if e = query().Order("reviewed_at DESC,id").Limit(100).Find(&reviews).Error; e != nil {
			return nil, e
		}
		return map[string]any{"documents": documents, "consents": consents, "safety_reviews": reviews, "limit_per_category": 100}, nil
	})
}
func (s *Service) documentsHTTP(w http.ResponseWriter, r *http.Request) {
	s.readContext(w, r, func(tx *gorm.DB, p identityapi.Principal, c ClinicalContext) (any, error) {
		limit, offset, e := emrPage(r)
		if e != nil {
			return nil, e
		}
		items := []Document{}
		e = tx.Where("facility_id=? AND encounter_id=?", p.FacilityID, c.Encounter.ID).Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&items).Error
		return map[string]any{"items": items, "limit": limit, "offset": offset}, e
	})
}
func (s *Service) consentsHTTP(w http.ResponseWriter, r *http.Request) {
	s.readContext(w, r, func(tx *gorm.DB, p identityapi.Principal, c ClinicalContext) (any, error) {
		limit, offset, e := emrPage(r)
		if e != nil {
			return nil, e
		}
		items := []Consent{}
		e = tx.Where("facility_id=? AND encounter_id=?", p.FacilityID, c.Encounter.ID).Order("created_at DESC,id").Limit(limit).Offset(offset).Find(&items).Error
		if e != nil {
			return nil, e
		}
		history := []ConsentEvent{}
		ids := make([]string, 0, len(items))
		for _, item := range items {
			ids = append(ids, item.ID)
		}
		if len(ids) > 0 {
			if e = tx.Where("facility_id=? AND consent_id IN ?", p.FacilityID, ids).Order("occurred_at, (snapshot->>'version')::bigint,id").Limit(200).Find(&history).Error; e != nil {
				return nil, e
			}
		}
		return map[string]any{"items": items, "history": history, "limit": limit, "offset": offset}, nil
	})
}
func (s *Service) readDocument(r *http.Request, p identityapi.Principal, tx *gorm.DB) (Document, []DocumentHistory, error) {
	var item Document
	if !emrUUID.MatchString(r.PathValue("id")) {
		return item, nil, emrInvalid("Dokumen harus UUID.")
	}
	if e := tx.Where("facility_id=? AND id=?", p.FacilityID, r.PathValue("id")).Take(&item).Error; e != nil {
		return item, nil, e
	}
	if _, e := s.authorize(teamRead(r.Context()), tx, p, item.EncounterID, nil, ""); e != nil {
		return item, nil, e
	}
	history := []DocumentHistory{}
	e := tx.Where("facility_id=? AND document_id=?", p.FacilityID, item.ID).Order("version").Find(&history).Error
	return item, history, e
}
func (s *Service) getDocumentHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	var item Document
	var history []DocumentHistory
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var e error
		item, history, e = s.readDocument(r, p, tx)
		if e != nil {
			return e
		}
		return s.event(r.Context(), tx, p, "emr.document.read", "emr_document", item.ID, httpserver.RequestID(r.Context()))
	})
	if e != nil {
		emrFailure(w, e)
		return
	}
	emrRespond(w, 200, map[string]any{"item": item, "history": history})
}
func (s *Service) exportHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	format := r.URL.Query().Get("format")
	if format == "" {
		format = "json"
	}
	if format != "json" && format != "markdown" {
		emrFailure(w, emrInvalid("Format ekspor json atau markdown."))
		return
	}
	var item Document
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var e error
		item, _, e = s.readDocument(r, p, tx)
		if e != nil {
			return e
		}
		if item.Status != "final" {
			return emrConflict("Hanya versi final dapat diekspor dengan evidence finalisasi.")
		}
		return s.event(r.Context(), tx, p, "emr.document.exported", "emr_document", item.ID, httpserver.RequestID(r.Context()))
	})
	if e != nil {
		emrFailure(w, e)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if format == "json" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="aluraya-document-`+item.ID+`.json"`)
		_ = json.NewEncoder(w).Encode(map[string]any{"document": item, "release": "authorized_staff_export", "certified_signature": false})
		return
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="aluraya-document-`+item.ID+`.md"`)
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\nDokumen: %s\nJenis: %s\nEncounter: %s\nPenulis: %s\nFinalisasi: %s\nSHA-256: %s\nMetode: authenticated_local_attestation (bukan TTE tersertifikasi)\n\n", item.Title, item.ID, item.Kind, item.EncounterID, item.AuthorID, item.FinalizedAt.Format("2006-01-02T15:04:05Z07:00"), item.SHA256)
	for _, v := range []struct{ name, value string }{{"Asesmen", item.Content.Assessment}, {"Subjective", item.Content.Subjective}, {"Objective", item.Content.Objective}, {"Plan", item.Content.Plan}, {"Ringkasan", item.Content.Summary}, {"Instruksi", item.Content.Instructions}, {"Isi surat", item.Content.Text}} {
		if v.value != "" {
			fmt.Fprintf(&b, "## %s\n\n%s\n\n", v.name, v.value)
		}
	}
	details, _ := json.MarshalIndent(map[string]any{"patient_snapshot": item.PatientSnapshot, "diagnoses": item.Content.Diagnoses, "vitals": item.Content.Vitals, "attestation": item.Attestation}, "", "  ")
	fmt.Fprintf(&b, "## Snapshot dan evidence\n\n```json\n%s\n```\n", details)
	_, _ = w.Write([]byte(b.String()))
}
