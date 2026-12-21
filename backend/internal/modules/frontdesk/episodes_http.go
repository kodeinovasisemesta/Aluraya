package frontdesk

import (
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"net/http"
	"strings"
	"time"
)

func (s *EpisodeService) RegisterRoutes(mux *http.ServeMux, auth identityapi.Access) {
	add := func(method, path, permission string, h http.HandlerFunc) {
		mux.Handle(method+" /api/v1/frontdesk/episodes"+path, auth.Require(permission)(h))
	}
	add("GET", "", "episodes.read", s.listHTTP)
	add("POST", "", "episodes.write", s.createHTTP)
	add("GET", "/{id}", "episodes.read", s.detailHTTP)
	add("GET", "/{id}/context", "episodes.read", s.detailHTTP)
	add("GET", "/references", "episodes.write", s.referencesHTTP)
	add("POST", "/{id}/coverage", "episodes.write", s.coverageHTTP)
	add("POST", "/{id}/triage", "episodes.clinical", s.triageHTTP)
	add("POST", "/{id}/outcome", "episodes.clinical", s.outcomeHTTP)
	add("POST", "/{id}/physical-exit", "episodes.write", s.exitHTTP)
	add("POST", "/{id}/administrative-completion", "episodes.review", s.administrativeHTTP)
	add("POST", "/{id}/cancel", "episodes.write", s.cancelHTTP)
	s.registerDoctorRoutes(add)
	s.registerConsultRoutes(add)
	s.registerDocumentRoutes(add)
}
func (s *EpisodeService) answer(w http.ResponseWriter, data json.RawMessage, replay bool, e error) {
	if e != nil {
		fdFailure(w, e)
		return
	}
	status := 201
	if replay {
		status = 200
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}
func epNormalize(in *EpisodeAction) {
	in.PatientID = strings.ToLower(in.PatientID)
	in.IdempotencyKey = strings.ToLower(in.IdempotencyKey)
}
func (s *EpisodeService) readable(r *http.Request, tx *gorm.DB, p identityapi.Principal, id string) (Episode, error) {
	return s.readableCtx(r.Context(), tx, p, id)
}
func (s *EpisodeService) readableCtx(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string) (Episode, error) {
	v, e := s.episode(ctx, tx, p.FacilityID, id, false)
	if e != nil {
		return v, e
	}
	if p.Role != "admin" {
		if e := s.actor(ctx, tx, p, true); e != nil {
			return v, e
		}
		if e := s.doctor(ctx, tx, p, v); e != nil && !s.triageNurse(p, v) {
			if _, team := s.CareTeamMember(ctx, tx, p.FacilityID, v.ID, p.ID); team != nil {
				return v, e
			}
		}
	}
	return v, nil
}
func (s *EpisodeService) detailHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var result any
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := s.configured(); e != nil {
			return e
		}
		v, e := s.readable(r, tx, p, r.PathValue("id"))
		if e != nil {
			return e
		}
		patient, e := s.core.ports.MPIIdentitySnapshots.SnapshotReference(r.Context(), tx, p.FacilityID, v.OriginalPatientID)
		if e != nil {
			return e
		}
		history := []EpisodeHistory{}
		refs := []EpisodeClinicalReceipt{}
		if e := tx.Where("facility_id=? AND episode_id=?", p.FacilityID, v.ID).Order("version,id").Limit(501).Find(&history).Error; e != nil {
			return e
		}
		if len(history) > 500 {
			return fdConflict("Histori episode melebihi batas detail; rekonsiliasi arsip diperlukan.")
		}
		if e := tx.Where("facility_id=? AND episode_id=?", p.FacilityID, v.ID).Order("created_at,id").Limit(501).Find(&refs).Error; e != nil {
			return e
		}
		if len(refs) > 500 {
			return fdConflict("Bukti episode melebihi batas detail.")
		}
		var child *InpatientHandoff
		if v.Kind == "emergency" {
			var rows []InpatientHandoff
			// The assigned ER doctor needs the destination ID for a disposition, even if
			// the ward doctor differs. The child workspace checks its own authorization.
			e = tx.Model(&Episode{}).Select("id, status, registered_at, (? OR doctor_user_id = ?) AS can_open", p.Role == "admin", p.ID).
				Where("facility_id=? AND parent_encounter_id=? AND kind='inpatient'", p.FacilityID, v.ID).
				Order("CASE WHEN status IN ('active','waiting') THEN 0 ELSE 1 END, registered_at DESC, id").Limit(1).Find(&rows).Error
			if e != nil {
				return e
			}
			if len(rows) > 0 {
				child = &rows[0]
			}
		}
		canOpenEmergencyParent := false
		if v.Kind == "inpatient" && v.ParentEncounterID != nil {
			q := tx.Model(&Episode{}).Where("facility_id=? AND id=? AND kind='emergency'", p.FacilityID, *v.ParentEncounterID)
			if p.Role != "admin" {
				q = q.Where("doctor_user_id=?", p.ID)
			}
			var count int64
			if e := q.Count(&count).Error; e != nil {
				return e
			}
			canOpenEmergencyParent = count > 0
		}
		coverage, _, e := encounterCoverage(r.Context(), tx, p.FacilityID, v.ID)
		if e != nil {
			return e
		}
		result = map[string]any{"coverage": coverage, "linked_inpatient": child, "can_open_emergency_parent": canOpenEmergencyParent, "item": v, "patient": patient, "encounter": episodeClinicalReference(v), "history": history, "clinical_references": refs}
		return nil
	})
	if e != nil {
		fdFailure(w, e)
		return
	}
	fdRespond(w, 200, result)
}
func (s *EpisodeService) listHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, e := fdPagination(r)
	if e != nil {
		fdFailure(w, e)
		return
	}
	items := []Episode{}
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := s.configured(); e != nil {
			return e
		}
		q := tx.Where("facility_id=?", p.FacilityID)
		if p.Role != "admin" {
			if p.HasPermission("episodes.triage") {
				q = q.Where("(doctor_user_id=? OR (kind='emergency' AND unit_id=?))", p.ID, p.UnitID)
			} else if p.Role == "clinician" && p.HasPermission("episodes.clinical") {
				// The doctor on duty sees active IGD patients of the own unit (G5).
				q = q.Where("(doctor_user_id=? OR (kind='emergency' AND status='active' AND unit_id=?))", p.ID, p.UnitID)
			} else {
				q = q.Where("doctor_user_id=?", p.ID)
			}
		}
		if kind := r.URL.Query().Get("kind"); kind != "" {
			if kind != "emergency" && kind != "inpatient" {
				return fdInvalid("Jenis episode tidak sah.")
			}
			q = q.Where("kind=?", kind)
		}
		if status := r.URL.Query().Get("status"); status != "" {
			if status != "waiting" && status != "active" && status != "exited" && status != "cancelled" {
				return fdInvalid("Status episode tidak sah.")
			}
			q = q.Where("status=?", status)
		}
		if patient := r.URL.Query().Get("patient_id"); patient != "" {
			if !fdUUID.MatchString(patient) {
				return fdInvalid("ID pasien tidak sah.")
			}
			ids, e := s.core.ports.MPIReferenceGroups.ResolveReferenceIDs(r.Context(), tx, p.FacilityID, patient)
			if e != nil {
				return e
			}
			q = q.Where("(original_patient_id IN ? OR canonical_patient_id IN ?)", ids, ids)
		}
		if e := q.Order("registered_at DESC,id").Limit(limit + 1).Offset(offset).Find(&items).Error; e != nil {
			return e
		}
		if p.Role != "admin" {
			for _, item := range items {
				if s.triageNurse(p, item) || (item.DoctorUserID != p.ID && s.unitDoctor(p, item)) {
					continue
				}
				if e := s.doctor(r.Context(), tx, p, item); e != nil {
					return e
				}
			}
		}
		return nil
	})
	if e != nil {
		fdFailure(w, e)
		return
	}
	more := len(items) > limit
	if more {
		items = items[:limit]
	}
	// Latest triage per listed episode, for the IGD board (level only, no clinical content).
	triage := map[string]any{}
	if len(items) > 0 {
		ids := make([]string, 0, len(items))
		for _, item := range items {
			ids = append(ids, item.ID)
		}
		var rows []EpisodeClinicalReceipt
		if e := s.db.WithContext(r.Context()).Where("facility_id=? AND kind='triage' AND episode_id IN ?", p.FacilityID, ids).Order("created_at,id").Find(&rows).Error; e == nil {
			for _, row := range rows {
				triage[row.EpisodeID] = map[string]any{"level_code": row.Reference.LevelCode, "at": row.CreatedAt, "by_nurse": row.Reference.Kind == "nursing_triage"}
			}
		}
	}
	fdRespond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset, "has_more": more, "triage": triage})
}
func (s *EpisodeService) createHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in EpisodeInput
	if !fdDecode(w, r, &in) {
		return
	}
	epNormalize(&in.EpisodeAction)
	in.UnitID = strings.ToLower(in.UnitID)
	in.DoctorStaffID = strings.ToLower(in.DoctorStaffID)
	in.RegisteredAt = in.RegisteredAt.UTC().Truncate(time.Microsecond)
	if in.ParentEncounterID != nil {
		v := strings.ToLower(*in.ParentEncounterID)
		in.ParentEncounterID = &v
	}
	data, replay, e := s.operation(r.Context(), p, "episode.create", in.EpisodeAction, in, false, func(tx *gorm.DB) error {
		_, e := s.patient(r.Context(), tx, p.FacilityID, in.PatientID, in.EpisodePatientContext)
		return e
	}, func(tx *gorm.DB) (any, error) {
		v, e := s.create(r.Context(), tx, p, in, requestID(r))
		return map[string]any{"item": v}, e
	})
	s.answer(w, data, replay, e)
}
func (s *EpisodeService) validateMutation(r *http.Request, p identityapi.Principal, id string, in EpisodeAction, clinical bool) func(*gorm.DB) error {
	return func(tx *gorm.DB) error {
		v, e := s.episode(r.Context(), tx, p.FacilityID, id, false)
		if e != nil {
			return e
		}
		if clinical {
			if e = s.doctor(r.Context(), tx, p, v); e != nil && !(strings.HasSuffix(r.URL.Path, "/triage") && s.triageNurse(p, v)) {
				return e
			}
		}
		_, e = s.patient(r.Context(), tx, p.FacilityID, v.OriginalPatientID, in.EpisodePatientContext)
		return e
	}
}
func (s *EpisodeService) triageHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		EpisodeAction
		FinalDocumentID string `json:"final_document_id"`
	}
	if !fdDecode(w, r, &in) {
		return
	}
	epNormalize(&in.EpisodeAction)
	in.FinalDocumentID = strings.ToLower(in.FinalDocumentID)
	id := strings.ToLower(r.PathValue("id"))
	data, replay, e := s.operation(r.Context(), p, "episode."+id+".triage", in.EpisodeAction, in, true, s.validateMutation(r, p, id, in.EpisodeAction, true), func(tx *gorm.DB) (any, error) {
		v, e := s.clinical(r.Context(), tx, p, id, in.EpisodeAction, in.FinalDocumentID, "triage", "", time.Time{}, requestID(r))
		return map[string]any{"item": v}, e
	})
	s.answer(w, data, replay, e)
}
func (s *EpisodeService) outcomeHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		EpisodeAction
		Outcome            string    `json:"outcome"`
		ClinicalDocumentID string    `json:"clinical_document_id"`
		OccurredAt         time.Time `json:"occurred_at"`
		DestinationRef     string    `json:"destination_ref"`
	}
	if !fdDecode(w, r, &in) {
		return
	}
	if in.Outcome != "discharged" && in.Outcome != "referred" && in.Outcome != "deceased" && in.Outcome != "admitted" {
		fdFailure(w, fdInvalid("Hasil akhir layanan tidak sah."))
		return
	}
	epNormalize(&in.EpisodeAction)
	in.ClinicalDocumentID = strings.ToLower(in.ClinicalDocumentID)
	in.OccurredAt = in.OccurredAt.UTC().Truncate(time.Microsecond)
	id := strings.ToLower(r.PathValue("id"))
	data, replay, e := s.operation(r.Context(), p, "episode."+id+".outcome", in.EpisodeAction, in, true, s.validateMutation(r, p, id, in.EpisodeAction, true), func(tx *gorm.DB) (any, error) {
		v, e := s.clinical(r.Context(), tx, p, id, in.EpisodeAction, in.ClinicalDocumentID, in.Outcome, in.DestinationRef, in.OccurredAt, requestID(r))
		return map[string]any{"item": v}, e
	})
	s.answer(w, data, replay, e)
}
func (s *EpisodeService) noPlacement(ctxR *http.Request, tx *gorm.DB, facility, id string) error {
	if s.ports.HasActivePlacement == nil {
		return fdConflict("Kontrak pemeriksaan reservasi/penempatan bed belum tersedia.")
	}
	active, e := s.ports.HasActivePlacement(ctxR.Context(), tx, facility, id)
	if e != nil {
		return e
	}
	if active {
		return fdConflict("Selesaikan atau batalkan klaim/penempatan bed melalui ADT terlebih dahulu.")
	}
	return nil
}
func (s *EpisodeService) exitHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in struct {
		EpisodeAction
		EffectiveAt time.Time `json:"effective_at"`
	}
	if !fdDecode(w, r, &in) {
		return
	}
	epNormalize(&in.EpisodeAction)
	in.EffectiveAt = in.EffectiveAt.UTC().Truncate(time.Microsecond)
	id := strings.ToLower(r.PathValue("id"))
	data, replay, e := s.operation(r.Context(), p, "episode."+id+".physical-exit", in.EpisodeAction, in, false, s.validateMutation(r, p, id, in.EpisodeAction, false), func(tx *gorm.DB) (any, error) {
		if e := s.noPlacement(r, tx, p.FacilityID, id); e != nil {
			return nil, e
		}
		_, e := s.ExitEpisode(r.Context(), tx, p.FacilityID, p.ID, id, frontdeskapi.EpisodeExitInput{EpisodePatientContext: in.EpisodePatientContext, ExpectedVersion: in.Version, EffectiveAt: in.EffectiveAt, Reason: in.Reason, EvidenceRef: in.EvidenceRef}, requestID(r))
		if e != nil {
			return nil, e
		}
		v, e := s.episode(r.Context(), tx, p.FacilityID, id, false)
		return map[string]any{"item": v}, e
	})
	s.answer(w, data, replay, e)
}
func (s *EpisodeService) administrativeHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in EpisodeAction
	if !fdDecode(w, r, &in) {
		return
	}
	epNormalize(&in)
	id := strings.ToLower(r.PathValue("id"))
	data, replay, e := s.operation(r.Context(), p, "episode."+id+".administrative", in, in, false, s.validateMutation(r, p, id, in, false), func(tx *gorm.DB) (any, error) {
		v, e := s.episode(r.Context(), tx, p.FacilityID, id, true)
		if e != nil {
			return nil, e
		}
		if e = fdVersion(v.Version, in.Version); e != nil {
			return nil, e
		}
		if v.Status != "exited" || v.AdministrativeStatus != "registered" {
			return nil, fdConflict("Penyelesaian administrasi memerlukan keluar fisik; pembayaran bukan prasyarat.")
		}
		e = s.save(r.Context(), tx, p, &v, map[string]any{"administrative_status": "completed"}, "administrative_completed", in.Reason, in.EvidenceRef, requestID(r))
		return map[string]any{"item": v}, e
	})
	s.answer(w, data, replay, e)
}
func (s *EpisodeService) cancelHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	var in EpisodeAction
	if !fdDecode(w, r, &in) {
		return
	}
	epNormalize(&in)
	id := strings.ToLower(r.PathValue("id"))
	data, replay, e := s.operation(r.Context(), p, "episode."+id+".cancel", in, in, false, s.validateMutation(r, p, id, in, false), func(tx *gorm.DB) (any, error) {
		v, e := s.episode(r.Context(), tx, p.FacilityID, id, true)
		if e != nil {
			return nil, e
		}
		if e = fdVersion(v.Version, in.Version); e != nil {
			return nil, e
		}
		if v.Kind != "inpatient" || v.Status != "waiting" || v.ClinicalOutcome != "pending" {
			return nil, fdConflict("Hanya admission menunggu tanpa outcome yang dapat dibatalkan.")
		}
		if e = s.noPlacement(r, tx, p.FacilityID, id); e != nil {
			return nil, e
		}
		e = s.save(r.Context(), tx, p, &v, map[string]any{"status": "cancelled", "administrative_status": "cancelled"}, "cancelled", in.Reason, in.EvidenceRef, requestID(r))
		return map[string]any{"item": v}, e
	})
	s.answer(w, data, replay, e)
}
