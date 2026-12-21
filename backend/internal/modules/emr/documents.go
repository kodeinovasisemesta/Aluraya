package emr

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/platform/httpserver"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"net/http"
	"strings"
	"time"
)

func documentKind(kind string) bool {
	switch kind {
	case "assessment", "soap", "discharge_summary", "instructions", "medical_letter", "visit", dischargePlanKind:
		return true
	}
	return false
}
func (s *Service) validateContent(ctx context.Context, tx *gorm.DB, facility, kind string, content Content, final bool) (Content, error) {
	if !documentKind(kind) {
		return content, emrInvalid("Jenis dokumen klinis tidak valid.")
	}
	if e := s.validateAcuteContent(ctx, tx, facility, kind, &content); e != nil {
		return content, e
	}
	for _, v := range []string{content.Assessment, content.Subjective, content.Objective, content.Plan, content.Summary, content.Instructions, content.Text} {
		if len(v) > 12000 {
			return content, emrInvalid("Setiap bagian narasi maksimal12000 karakter.")
		}
	}
	if final {
		complete := false
		switch kind {
		case "assessment":
			complete = emrText(content.Assessment, 1, 12000)
		case "soap", "visit":
			complete = emrText(content.Subjective, 1, 12000) && emrText(content.Objective, 1, 12000) && emrText(content.Assessment, 1, 12000) && emrText(content.Plan, 1, 12000)
		case "discharge_summary":
			complete = emrText(content.Summary, 1, 12000) && emrText(content.Instructions, 1, 12000)
		case "instructions":
			complete = emrText(content.Instructions, 1, 12000)
		case "medical_letter":
			complete = emrText(content.Text, 1, 12000)
		case dischargePlanKind:
			complete = content.DischargePlan != nil
		}
		if !complete {
			return content, emrInvalid("Lengkapi bagian wajib dokumen sebelum finalisasi.")
		}
	}
	if content.Visit != nil && (kind != "visit" || !visitCode(content.Visit.Code) || content.Visit.TariffID != nil && *content.Visit.TariffID != "" && !emrUUID.MatchString(*content.Visit.TariffID)) {
		return content, emrInvalid("Kode visite hanya untuk dokumen visite dan harus berawalan VISITE atau RI-VISITE.")
	}
	if e := checkDischargePlan(kind, content.DischargePlan, final); e != nil {
		return content, e
	}
	if final && kind == "visit" && content.Visit == nil {
		return content, emrInvalid("Pilih kode visite sebelum finalisasi.")
	}
	if len(content.Diagnoses) > 30 || len(content.Vitals) > 50 {
		return content, emrInvalid("Diagnosis atau vital sign melebihi batas satu dokumen.")
	}
	seen := map[string]bool{}
	for i, d := range content.Diagnoses {
		if !emrCode.MatchString(d.Code) || (d.Role != "primary" && d.Role != "secondary") || seen[strings.ToLower(d.Code)] {
			return content, emrInvalid("Diagnosis harus kode aktif, unik dan peran primary/secondary.")
		}
		if s.ports.ResolveCatalog == nil {
			return content, emrInvalid("Resolver diagnosis belum tersedia.")
		}
		raw, e := s.ports.ResolveCatalog(ctx, tx, facility, "diagnosis", d.Code, s.now())
		if e != nil {
			return content, emrInvalid("Diagnosis belum aktif pada katalog fasilitas.")
		}
		content.Diagnoses[i].Snapshot = raw
		seen[strings.ToLower(d.Code)] = true
	}
	units := map[string]string{"weight": "kg", "height": "cm", "temperature": "C", "heart_rate": "beats/min", "respiratory_rate": "breaths/min", "systolic_bp": "mmHg", "diastolic_bp": "mmHg", "spo2": "%"}
	for _, v := range content.Vitals {
		unit, ok := units[v.Code]
		if !ok || v.Unit != unit || v.OccurredAt.IsZero() || v.OccurredAt.After(s.now().Add(5*time.Minute)) {
			return content, emrInvalid("Vital sign memerlukan kode, satuan dan waktu yang sesuai.")
		}
		value, e := decimal.Parse(v.Value)
		if e != nil || value.Cmp(decimal.MustParse("1000000")) > 0 || value.Cmp(decimal.MustParse("-1000000")) < 0 || v.Code != "temperature" && value.Sign() < 0 || v.Code == "spo2" && value.Cmp(decimal.MustParse("100")) > 0 {
			return content, emrInvalid("Vital sign harus desimal finite maksimal4 pecahan dan nilai satuan yang sah.")
		}
	}
	if content.Diagnoses == nil {
		content.Diagnoses = []Diagnosis{}
	}
	if content.Vitals == nil {
		content.Vitals = []Vital{}
	}
	raw, _ := json.Marshal(content)
	if len(raw) > 65536 {
		return content, emrInvalid("Konten dokumen maksimal64KiB.")
	}
	return content, nil
}
func (s *Service) documentHistory(ctx context.Context, tx *gorm.DB, item Document, p identityapi.Principal, action string) error {
	raw, e := json.Marshal(item)
	if e != nil {
		return e
	}
	return tx.WithContext(ctx).Create(&DocumentHistory{ID: emrID(), FacilityID: p.FacilityID, DocumentID: item.ID, Version: item.Version, Snapshot: raw, Action: action, ActorID: p.ID, OccurredAt: s.now()}).Error
}
func (s *Service) createDocument(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in DocumentInput, parent *Document, reason, requestID string) (Document, error) {
	var item Document
	id := emrID()
	bound, e := s.authorize(ctx, tx, p, in.EncounterID, &in.ContextInput, "document:"+id+":1")
	if e != nil {
		return item, e
	}
	if bound.TeamRole != "" && in.Kind != "soap" && in.Kind != "visit" {
		return item, emrForbidden("Dokter rawat bersama hanya dapat menulis catatan SOAP atau visite.")
	}
	if in.Kind == dischargePlanKind && bound.Encounter.EncounterKind != "inpatient" && bound.Encounter.EncounterKind != "emergency" {
		return item, emrInvalid("Rencana pulang hanya untuk pasien IGD dan rawat inap.")
	}
	if in.Kind == "visit" && bound.Encounter.EncounterKind != "inpatient" {
		return item, emrInvalid("Visite hanya untuk pasien rawat inap.")
	}
	if !emrText(in.Title, 1, 200) || in.OccurredAt.IsZero() || in.OccurredAt.After(s.now().Add(5*time.Minute)) {
		return item, emrInvalid("Judul dan waktu kejadian dokumen wajib sah.")
	}
	content, e := s.validateContent(ctx, tx, p.FacilityID, in.Kind, in.Content, false)
	if e == nil {
		e = s.bindDischargeMedications(ctx, tx, p.FacilityID, in.EncounterID, content.DischargePlan)
	}
	if e != nil {
		return item, e
	}
	patientRaw, e := json.Marshal(bound.Patient)
	if e != nil {
		return item, e
	}
	contextRaw, e := json.Marshal(bound)
	if e != nil {
		return item, e
	}
	now := s.now()
	item = Document{ID: id, FacilityID: p.FacilityID, EncounterID: bound.Encounter.ID, OriginalPatientID: bound.Encounter.OriginalPatientID, CanonicalPatientID: bound.Patient.Canonical.ID, Kind: in.Kind, Title: strings.TrimSpace(in.Title), Content: content, OccurredAt: in.OccurredAt, Status: "draft", Version: 1, AuthorID: p.ID, AuthorSnapshot: bound.Doctor, PatientSnapshot: patientRaw, ContextSnapshot: contextRaw, Attestation: json.RawMessage(`{}`), CreatedAt: now, UpdatedAt: now}
	if parent != nil {
		if parent.Status != "final" || parent.EncounterID != item.EncounterID || !emrText(reason, 10, 1000) {
			return item, emrInvalid("Addendum memerlukan dokumen final pada kunjungan yang sama dan alasan10–1000 karakter.")
		}
		item.AddendumOfID = &parent.ID
		item.AddendumReason = reason
	}
	if e = tx.Create(&item).Error; e != nil {
		return item, e
	}
	if e = s.documentHistory(ctx, tx, item, p, "created"); e != nil {
		return item, e
	}
	e = s.event(ctx, tx, p, "emr.document.created", "emr_document", item.ID, requestID)
	return item, e
}
func (s *Service) lockDocument(ctx context.Context, tx *gorm.DB, facility, id string) (Document, error) {
	var item Document
	if !emrUUID.MatchString(id) {
		return item, emrInvalid("ID dokumen harus UUID.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", facility, id).Take(&item).Error
	return item, e
}
func (s *Service) createDocumentHTTP(w http.ResponseWriter, r *http.Request) {
	r = r.WithContext(teamWrite(r.Context()))
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	var in DocumentInput
	if !emrDecode(w, r, &in) {
		return
	}
	if !strings.EqualFold(in.EncounterID, r.PathValue("id")) {
		emrFailure(w, emrConflict("Konteks kunjungan berbeda dari halaman dokumen."))
		return
	}
	s.mutationHTTP(w, r, p, "document.create", in.IdempotencyKey, in, 201, func(tx *gorm.DB) (any, error) {
		return s.createDocument(r.Context(), tx, p, in, nil, "", httpserver.RequestID(r.Context()))
	})
}
func (s *Service) patchDocumentHTTP(w http.ResponseWriter, r *http.Request) {
	r = r.WithContext(teamWrite(r.Context()))
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	var in DocumentInput
	if !emrDecode(w, r, &in) {
		return
	}
	id := strings.ToLower(r.PathValue("id"))
	s.mutationHTTP(w, r, p, "document."+id+".edit", in.IdempotencyKey, in, 200, func(tx *gorm.DB) (any, error) {
		item, e := s.lockDocument(r.Context(), tx, p.FacilityID, id)
		if e != nil {
			return nil, e
		}
		if e = emrVersion(item.Version, in.Version); e != nil {
			return nil, e
		}
		if item.AuthorID != p.ID {
			return nil, emrForbidden("Hanya penulis dapat menyunting draft miliknya.")
		}
		if item.Status != "draft" {
			return nil, emrConflict("Dokumen final tidak dapat ditimpa; buat addendum.")
		}
		if !strings.EqualFold(item.EncounterID, in.EncounterID) || item.Kind != in.Kind {
			return nil, emrConflict("Kunjungan dan jenis dokumen tidak dapat diganti.")
		}
		bound, e := s.authorize(r.Context(), tx, p, item.EncounterID, &in.ContextInput, "document:"+id+":"+strconvInt(item.Version+1))
		if e != nil {
			return nil, e
		}
		if !emrText(in.Title, 1, 200) || in.OccurredAt.IsZero() || in.OccurredAt.After(s.now().Add(5*time.Minute)) {
			return nil, emrInvalid("Judul/waktu dokumen tidak valid.")
		}
		content, e := s.validateContent(r.Context(), tx, p.FacilityID, item.Kind, in.Content, false)
		if e == nil {
			e = s.bindDischargeMedications(r.Context(), tx, p.FacilityID, item.EncounterID, content.DischargePlan)
		}
		if e != nil {
			return nil, e
		}
		item.Content = content
		item.Title = in.Title
		item.OccurredAt = in.OccurredAt
		item.CanonicalPatientID = bound.Patient.Canonical.ID
		item.PatientSnapshot, _ = json.Marshal(bound.Patient)
		item.ContextSnapshot, _ = json.Marshal(bound)
		item.AuthorSnapshot = bound.Doctor
		item.Version++
		item.UpdatedAt = s.now()
		if e = tx.Save(&item).Error; e != nil {
			return nil, e
		}
		if e = s.documentHistory(r.Context(), tx, item, p, "edited"); e != nil {
			return nil, e
		}
		if e = s.event(r.Context(), tx, p, "emr.document.edited", "emr_document", id, httpserver.RequestID(r.Context())); e != nil {
			return nil, e
		}
		return item, nil
	})
}
func (s *Service) finalizeDocumentHTTP(w http.ResponseWriter, r *http.Request) {
	r = r.WithContext(teamWrite(r.Context()))
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	var in ActionInput
	if !emrDecode(w, r, &in) {
		return
	}
	id := strings.ToLower(r.PathValue("id"))
	s.mutationHTTP(w, r, p, "document."+id+".finalize", in.IdempotencyKey, in, 200, func(tx *gorm.DB) (any, error) {
		item, e := s.lockDocument(r.Context(), tx, p.FacilityID, id)
		if e != nil {
			return nil, e
		}
		if e = emrVersion(item.Version, in.Version); e != nil {
			return nil, e
		}
		if item.AuthorID != p.ID {
			return nil, emrForbidden("Hanya penulis dapat memfinalisasi draft miliknya.")
		}
		if item.Status != "draft" {
			return nil, emrConflict("Dokumen sudah final.")
		}
		if !strings.EqualFold(item.EncounterID, in.EncounterID) {
			return nil, emrConflict("Konteks kunjungan berbeda.")
		}
		bound, e := s.authorize(r.Context(), tx, p, item.EncounterID, &in.ContextInput, "document:"+id+":"+strconvInt(item.Version+1))
		if e != nil {
			return nil, e
		}
		content, e := s.validateContent(r.Context(), tx, p.FacilityID, item.Kind, item.Content, true)
		if e == nil {
			e = s.bindDischargeMedications(r.Context(), tx, p.FacilityID, item.EncounterID, content.DischargePlan)
		}
		if e != nil {
			return nil, e
		}
		item.Content = content
		item.ContextSnapshot, _ = json.Marshal(bound)
		item.PatientSnapshot, _ = json.Marshal(bound.Patient)
		item.CanonicalPatientID = bound.Patient.Canonical.ID
		item.AuthorSnapshot = bound.Doctor
		now := s.now()
		item.Status = "final"
		item.FinalizedAt = &now
		item.FinalizedBy = &p.ID
		item.Version++
		item.UpdatedAt = now
		evidence := map[string]any{"document_id": item.ID, "kind": item.Kind, "title": item.Title, "content": item.Content, "occurred_at": item.OccurredAt, "patient_snapshot": bound.Patient, "author_id": p.ID, "author_snapshot": bound.Doctor, "finalized_at": now, "addendum_of_id": item.AddendumOfID, "addendum_reason": item.AddendumReason}
		bytes, e := canonicalEvidence(evidence)
		if e != nil {
			return nil, e
		}
		hash := sha256.Sum256(bytes)
		item.SHA256 = hex.EncodeToString(hash[:])
		item.Attestation, _ = json.Marshal(map[string]any{"method": "authenticated_local_attestation", "actor_id": p.ID, "at": now, "content_sha256": item.SHA256, "certified": false, "schema": "ALURAYA_EMR_CONTENT_V1", "canonicalization": "JSON_OBJECT_KEYS_SORTED_NUMBERS_PRESERVED_V1", "evidence": evidence})
		if e = tx.Save(&item).Error; e != nil {
			return nil, e
		}
		if e = s.documentHistory(r.Context(), tx, item, p, "finalized"); e != nil {
			return nil, e
		}
		if item.Kind == "visit" && item.AddendumOfID == nil {
			if _, e = s.recordVisit(r.Context(), tx, p, item, bound, httpserver.RequestID(r.Context())); e != nil {
				return nil, e
			}
		}
		if _, e = s.emitEvent(r.Context(), tx, p.FacilityID, "emr.document.finalized.v1", "document:"+id+":"+strconvInt(item.Version), map[string]any{"document_id": id, "encounter_id": item.EncounterID, "revision": item.Version, "sha256": item.SHA256}); e != nil {
			return nil, e
		}
		if e = s.event(r.Context(), tx, p, "emr.document.finalized", "emr_document", id, httpserver.RequestID(r.Context())); e != nil {
			return nil, e
		}
		return item, nil
	})
}
func (s *Service) addendumHTTP(w http.ResponseWriter, r *http.Request) {
	r = r.WithContext(teamWrite(r.Context()))
	p, ok := emrPrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		DocumentInput
		Reason string `json:"reason"`
	}
	if !emrDecode(w, r, &in) {
		return
	}
	id := strings.ToLower(r.PathValue("id"))
	s.mutationHTTP(w, r, p, "document."+id+".addendum", in.IdempotencyKey, in, 201, func(tx *gorm.DB) (any, error) {
		parent, e := s.lockDocument(r.Context(), tx, p.FacilityID, id)
		if e != nil {
			return nil, e
		}
		return s.createDocument(r.Context(), tx, p, in.DocumentInput, &parent, in.Reason, httpserver.RequestID(r.Context()))
	})
}
func strconvInt(v int64) string { return fmt.Sprintf("%d", v) }

func canonicalEvidence(v any) ([]byte, error) {
	raw, e := json.Marshal(v)
	if e != nil {
		return nil, e
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var value any
	if e = d.Decode(&value); e != nil {
		return nil, e
	}
	return json.Marshal(value)
}
