package governance

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

func (s *PilotService) RegisterRoutes(mux *http.ServeMux, auth identityapi.Access) {
	add := func(method, path, permission string, h http.HandlerFunc) {
		mux.Handle(method+" /api/v1/governance/pilot/"+path, auth.Require(permission)(h))
	}
	add("GET", "catalog", "pilot.read", s.catalogHTTP)
	add("GET", "releases", "pilot.read", s.listHTTP)
	add("POST", "releases", "pilot.write", s.createHTTP)
	add("GET", "releases/{id}", "pilot.read", s.detailHTTP)
	add("PATCH", "releases/{id}", "pilot.write", s.patchHTTP)
	add("GET", "releases/{id}/manifest", "pilot.read", s.manifestHTTP)
	add("POST", "releases/{id}/submit", "pilot.write", s.submitHTTP)
	add("POST", "releases/{id}/revisions", "pilot.write", s.revisionHTTP)
	add("POST", "releases/{id}/evidence", "pilot.write", s.evidenceHTTP)
	add("POST", "releases/{id}/evidence/{evidenceID}/review", "pilot.review", s.reviewHTTP)
	add("POST", "releases/{id}/issues", "pilot.write", s.issueHTTP)
	add("POST", "releases/{id}/issues/{issueID}/resolve", "pilot.review", s.resolveHTTP)
	add("POST", "releases/{id}/decisions", "pilot.review", s.decisionHTTP)
}
func pFailure(w http.ResponseWriter, e error) {
	var pe *pilotError
	switch {
	case errors.As(e, &pe):
		fail(w, pe.status, pe.code, pe.message)
	case errors.Is(e, gorm.ErrRecordNotFound):
		fail(w, 404, "PILOT_NOT_FOUND", "Paket atau bukti tidak ditemukan pada fasilitas ini.")
	default:
		fail(w, 503, "PILOT_UNAVAILABLE", "Layanan pilot belum dapat memproses permintaan.")
	}
}
func (s *PilotService) answer(w http.ResponseWriter, raw []byte, e error) {
	if e != nil {
		pFailure(w, e)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(201)
	_, _ = w.Write(raw)
}
func (s *PilotService) catalogHTTP(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	facts, e := s.runtime(r.Context(), s.db.WithContext(r.Context()), p.FacilityID)
	if e != nil {
		pFailure(w, e)
		return
	}
	respond(w, 200, map[string]any{"gates": pilotGates, "capabilities": pilotCapabilities, "runtime": facts})
}
func (s *PilotService) listHTTP(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	limit, offset := 20, 0
	var e error
	if v := r.URL.Query().Get("limit"); v != "" {
		limit, e = strconv.Atoi(v)
		if e != nil || limit < 1 || limit > 100 {
			pFailure(w, pInvalid("Batas halaman harus1–100."))
			return
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		offset, e = strconv.Atoi(v)
		if e != nil || offset < 0 || offset > 100000 {
			pFailure(w, pInvalid("Offset halaman tidak sah."))
			return
		}
	}
	q := s.db.WithContext(r.Context()).Where("facility_id=?", p.FacilityID)
	if status := r.URL.Query().Get("status"); status != "" {
		if status != "draft" && status != "submitted" && status != "closed" {
			pFailure(w, pInvalid("Filter status tidak sah."))
			return
		}
		q = q.Where("status=?", status)
	}
	rows := []PilotRelease{}
	if e = q.Order("created_at DESC,id").Limit(limit + 1).Offset(offset).Find(&rows).Error; e != nil {
		pFailure(w, e)
		return
	}
	more := len(rows) > limit
	if more {
		rows = rows[:limit]
	}
	respond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset, "has_more": more})
}
func (s *PilotService) readDetail(r *http.Request) (PilotDetail, error) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var d PilotDetail
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := tx.Exec("SELECT pg_advisory_xact_lock_shared(hashtextextended(?,0))", "governance-pilot:"+p.FacilityID).Error; e != nil {
			return e
		}
		var e error
		d, e = s.detail(r.Context(), tx, p.FacilityID, r.PathValue("id"))
		return e
	})
	return d, e
}
func (s *PilotService) detailHTTP(w http.ResponseWriter, r *http.Request) {
	d, e := s.readDetail(r)
	if e != nil {
		pFailure(w, e)
		return
	}
	respond(w, 200, d)
}
func (s *PilotService) manifestHTTP(w http.ResponseWriter, r *http.Request) {
	d, e := s.readDetail(r)
	if e != nil {
		pFailure(w, e)
		return
	}
	if d.Decision != nil {
		respond(w, 200, map[string]any{"release_id": d.Item.ID, "snapshot": d.Decision.Snapshot, "snapshot_hash": d.Decision.SnapshotHash, "decision": d.Decision, "current_readiness": d.Readiness, "historical": true, "deployment_executed": false, "external_delivery_verified": false})
		return
	}
	snapshot := pJSON(d)
	respond(w, 200, map[string]any{"release_id": d.Item.ID, "snapshot": snapshot, "snapshot_hash": pHash(d), "historical": false, "deployment_executed": false, "external_delivery_verified": false})
}
func (s *PilotService) createHTTP(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in PilotReleaseInput
	if !decode(w, r, &in) {
		return
	}
	raw, e := s.mutate(r.Context(), p, "create", in.PilotAction, in, pRequest(r), func(tx *gorm.DB) (any, error) {
		v, e := s.validateScope(r.Context(), tx, p.FacilityID, in)
		if e != nil {
			return nil, e
		}
		var count int64
		if e = tx.Model(&PilotRelease{}).Where("facility_id=? AND code=?", p.FacilityID, v.Code).Count(&count).Error; e != nil {
			return nil, e
		}
		if count > 0 {
			return nil, pConflict("Kode paket telah dipakai; gunakan revisi dari paket tertutup.")
		}
		v.ID = pID()
		v.LineageID = v.ID
		v.FacilityID = p.FacilityID
		v.Status = "draft"
		v.Version = 1
		v.Revision = 1
		v.CreatedBy = p.ID
		v.LastEditedBy = p.ID
		v.CreatedAt = s.now()
		v.UpdatedAt = v.CreatedAt
		if e = tx.Create(&v).Error; e != nil {
			return nil, e
		}
		if e = s.event(r.Context(), tx, p, v, "created", in.PilotAction, pRequest(r)); e != nil {
			return nil, e
		}
		return map[string]any{"item": v}, nil
	})
	s.answer(w, raw, e)
}
func (s *PilotService) patchHTTP(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in PilotReleaseInput
	if !decode(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	raw, e := s.mutate(r.Context(), p, "patch:"+id, in.PilotAction, in, pRequest(r), func(tx *gorm.DB) (any, error) {
		v, e := s.changeRelease(r.Context(), tx, p, id, in.PilotAction)
		if e != nil {
			return nil, e
		}
		if v.Status != "draft" {
			return nil, pConflict("Scope yang disubmit immutable; buat revisi setelah keputusan.")
		}
		if in.Code == "" {
			in.Code = v.Code
		}
		if in.Code != v.Code {
			return nil, pInvalid("Kode paket tidak dapat diubah.")
		}
		content, e := s.validateScope(r.Context(), tx, p.FacilityID, in)
		if e != nil {
			return nil, e
		}
		changes := map[string]any{"name": content.Name, "unit_id": content.UnitID, "purpose": content.Purpose, "target_environment": content.TargetEnvironment, "starts_at": content.StartsAt, "ends_at": content.EndsAt, "capabilities": gorm.Expr("?::jsonb", string(pJSON(content.Capabilities))), "sop_document_ids": gorm.Expr("?::jsonb", string(pJSON(content.SOPDocumentIDs))), "support_contact": content.SupportContact, "rollback_plan": content.RollbackPlan, "scope_hash": content.ScopeHash, "last_edited_by": p.ID}
		if e = s.bump(tx, &v, changes); e != nil {
			return nil, e
		}
		if e = s.event(r.Context(), tx, p, v, "scope_updated", in.PilotAction, pRequest(r)); e != nil {
			return nil, e
		}
		return map[string]any{"item": v}, nil
	})
	s.answer(w, raw, e)
}
func (s *PilotService) submitHTTP(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in PilotAction
	if !decode(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	raw, e := s.mutate(r.Context(), p, "submit:"+id, in, in, pRequest(r), func(tx *gorm.DB) (any, error) {
		v, e := s.changeRelease(r.Context(), tx, p, id, in)
		if e != nil {
			return nil, e
		}
		if v.Status != "draft" {
			return nil, pConflict("Hanya scope draft dapat disubmit.")
		}
		d, e := s.detail(r.Context(), tx, p.FacilityID, id)
		if e != nil {
			return nil, e
		}
		if len(d.SOPs) == 0 {
			return nil, pConflict("Tautkan sekurangnya satu SOP aktif sebelum submit.")
		}
		for _, sop := range d.SOPs {
			if sop.Status != "active" || !pHashPattern.MatchString(sop.ContentHash) {
				return nil, pConflict("Semua SOP harus aktif dan mempunyai hash owner yang sah.")
			}
		}
		if s.ports.ValidateUnit == nil || s.ports.ValidateUnit(r.Context(), tx, p.FacilityID, v.UnitID) != nil {
			return nil, pConflict("Unit scope tidak lagi aktif.")
		}
		if e = s.bump(tx, &v, map[string]any{"status": "submitted", "submitted_by": p.ID}); e != nil {
			return nil, e
		}
		if e = s.event(r.Context(), tx, p, v, "submitted", in, pRequest(r)); e != nil {
			return nil, e
		}
		return map[string]any{"item": v}, nil
	})
	s.answer(w, raw, e)
}
func (s *PilotService) revisionHTTP(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in PilotAction
	if !decode(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	raw, e := s.mutate(r.Context(), p, "revision:"+id, in, in, pRequest(r), func(tx *gorm.DB) (any, error) {
		old, e := s.release(tx, p.FacilityID, id, false)
		if e != nil {
			return nil, e
		}
		if old.Status != "closed" || old.Version != in.Version {
			return nil, pConflict("Revisi memerlukan paket tertutup dan versi terkini.")
		}
		var max int64
		if e = tx.Model(&PilotRelease{}).Select("COALESCE(max(revision),0)").Where("facility_id=? AND lineage_id=?", p.FacilityID, old.LineageID).Scan(&max).Error; e != nil {
			return nil, e
		}
		v := old
		v.ID = pID()
		v.ParentID = &old.ID
		v.Status = "draft"
		v.Revision = max + 1
		v.Version = 1
		v.CreatedBy = p.ID
		v.LastEditedBy = p.ID
		v.SubmittedBy = nil
		v.CreatedAt = s.now()
		v.UpdatedAt = v.CreatedAt
		if e = tx.Create(&v).Error; e != nil {
			return nil, e
		}
		if e = s.event(r.Context(), tx, p, v, "revision_created", in, pRequest(r)); e != nil {
			return nil, e
		}
		return map[string]any{"item": v}, nil
	})
	s.answer(w, raw, e)
}
func (s *PilotService) evidenceHTTP(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in PilotEvidenceInput
	if !decode(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	raw, e := s.mutate(r.Context(), p, "evidence:"+id, in.PilotAction, in, pRequest(r), func(tx *gorm.DB) (any, error) {
		v, e := s.changeRelease(r.Context(), tx, p, id, in.PilotAction)
		if e != nil {
			return nil, e
		}
		if _, ok := pGate(in.GateCode); !ok || !pContains([]string{"engineering", "rs_attestation", "partner_attestation"}, in.Origin) || !pText(in.Reference, 8, 500) || !pHashPattern.MatchString(in.ContentSHA256) || !pText(in.Summary, 10, 4000) {
			return nil, pInvalid("Gate, asal, referensi, hash dan ringkasan bukti wajib sah.")
		}
		now := s.now()
		observed, expires := in.ObservedAt.UTC().Truncate(time.Microsecond), in.ExpiresAt.UTC().Truncate(time.Microsecond)
		if observed.IsZero() || observed.After(now) || observed.Before(now.Add(-90*24*time.Hour)) || !expires.After(now) || expires.Sub(observed) > 90*24*time.Hour {
			return nil, pInvalid("Bukti harus sudah diamati, belum kedaluwarsa, dan masa berlaku maksimum90hari.")
		}
		var count int64
		if e = tx.Model(&PilotEvidence{}).Where("release_id=? AND facility_id=?", id, p.FacilityID).Count(&count).Error; e != nil {
			return nil, e
		}
		if count >= 100 {
			return nil, pConflict("Paket mencapai batas100bukti; gunakan revisi.")
		}
		item := PilotEvidence{ID: pID(), FacilityID: p.FacilityID, ReleaseID: id, GateCode: in.GateCode, Origin: in.Origin, Reference: in.Reference, ContentSHA256: in.ContentSHA256, Summary: in.Summary, ObservedAt: observed, ExpiresAt: expires, ScopeHash: v.ScopeHash, CreatedBy: p.ID, CreatedAt: now}
		if e = tx.Create(&item).Error; e != nil {
			return nil, e
		}
		if e = s.bump(tx, &v, map[string]any{}); e != nil {
			return nil, e
		}
		if e = s.event(r.Context(), tx, p, v, "evidence_added", in.PilotAction, pRequest(r)); e != nil {
			return nil, e
		}
		return map[string]any{"item": item, "release": v}, nil
	})
	s.answer(w, raw, e)
}
func (s *PilotService) reviewHTTP(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in PilotEvidenceReviewInput
	if !decode(w, r, &in) {
		return
	}
	id, eid := r.PathValue("id"), r.PathValue("evidenceID")
	raw, e := s.mutate(r.Context(), p, "review:"+id+":"+eid, in.PilotAction, in, pRequest(r), func(tx *gorm.DB) (any, error) {
		v, e := s.changeRelease(r.Context(), tx, p, id, in.PilotAction)
		if e != nil {
			return nil, e
		}
		if !uuid.MatchString(eid) {
			return nil, gorm.ErrRecordNotFound
		}
		if in.Outcome != "accepted" && in.Outcome != "rejected" {
			return nil, pInvalid("Keputusan bukti harus accepted atau rejected.")
		}
		var item PilotEvidence
		if e = tx.Where("id=? AND release_id=? AND facility_id=?", eid, id, p.FacilityID).Take(&item).Error; e != nil {
			return nil, e
		}
		if item.CreatedBy == p.ID {
			return nil, pForbidden("Bukti memerlukan reviewer berbeda dari pembuat.")
		}
		var count int64
		if e = tx.Model(&PilotEvidenceReview{}).Where("evidence_id=?", eid).Count(&count).Error; e != nil {
			return nil, e
		}
		if count > 0 {
			return nil, pConflict("Bukti telah direview; tambahkan bukti baru untuk koreksi.")
		}
		if in.Outcome == "accepted" && (item.ScopeHash != v.ScopeHash || !item.ExpiresAt.After(s.now())) {
			return nil, pConflict("Bukti kedaluwarsa atau terikat scope lama tidak dapat diterima.")
		}
		review := PilotEvidenceReview{ID: pID(), FacilityID: p.FacilityID, ReleaseID: id, EvidenceID: eid, Outcome: in.Outcome, ReviewedBy: p.ID, Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedAt: s.now()}
		if e = tx.Create(&review).Error; e != nil {
			return nil, e
		}
		item.Review = &review
		if e = s.bump(tx, &v, map[string]any{}); e != nil {
			return nil, e
		}
		if e = s.event(r.Context(), tx, p, v, "evidence_reviewed", in.PilotAction, pRequest(r)); e != nil {
			return nil, e
		}
		return map[string]any{"item": item, "release": v}, nil
	})
	s.answer(w, raw, e)
}
func (s *PilotService) issueHTTP(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in PilotIssueInput
	if !decode(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	raw, e := s.mutate(r.Context(), p, "issue:"+id, in.PilotAction, in, pRequest(r), func(tx *gorm.DB) (any, error) {
		v, e := s.changeRelease(r.Context(), tx, p, id, in.PilotAction)
		if e != nil {
			return nil, e
		}
		if !pText(in.Title, 5, 200) || !pText(in.Description, 10, 4000) || !pContains([]string{"blocker", "high", "medium", "low"}, in.Severity) || !pContains([]string{"patient_identity", "record_privacy", "stock_money", "core_availability", "general"}, in.RiskClass) {
			return nil, pInvalid("Judul, dampak, tingkat dan kategori issue wajib sah.")
		}
		var count int64
		if e = tx.Model(&PilotIssue{}).Where("release_id=? AND facility_id=?", id, p.FacilityID).Count(&count).Error; e != nil {
			return nil, e
		}
		if count >= 100 {
			return nil, pConflict("Paket mencapai batas100issue; gunakan revisi.")
		}
		item := PilotIssue{ID: pID(), FacilityID: p.FacilityID, ReleaseID: id, Title: in.Title, Severity: in.Severity, RiskClass: in.RiskClass, Description: in.Description, ReportedBy: p.ID, CreatedAt: s.now()}
		if e = tx.Create(&item).Error; e != nil {
			return nil, e
		}
		if e = s.bump(tx, &v, map[string]any{}); e != nil {
			return nil, e
		}
		if e = s.event(r.Context(), tx, p, v, "issue_added", in.PilotAction, pRequest(r)); e != nil {
			return nil, e
		}
		return map[string]any{"item": item, "release": v}, nil
	})
	s.answer(w, raw, e)
}
func (s *PilotService) resolveHTTP(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in PilotAction
	if !decode(w, r, &in) {
		return
	}
	id, iid := r.PathValue("id"), r.PathValue("issueID")
	raw, e := s.mutate(r.Context(), p, "resolve:"+id+":"+iid, in, in, pRequest(r), func(tx *gorm.DB) (any, error) {
		v, e := s.changeRelease(r.Context(), tx, p, id, in)
		if e != nil {
			return nil, e
		}
		if !uuid.MatchString(iid) {
			return nil, gorm.ErrRecordNotFound
		}
		var item PilotIssue
		if e = tx.Where("id=? AND release_id=? AND facility_id=?", iid, id, p.FacilityID).Take(&item).Error; e != nil {
			return nil, e
		}
		if item.ReportedBy == p.ID {
			return nil, pForbidden("Penyelesaian issue memerlukan reviewer berbeda dari pelapor.")
		}
		var count int64
		if e = tx.Model(&PilotIssueResolution{}).Where("issue_id=?", iid).Count(&count).Error; e != nil {
			return nil, e
		}
		if count > 0 {
			return nil, pConflict("Issue telah mempunyai keputusan penyelesaian.")
		}
		resolution := PilotIssueResolution{ID: pID(), FacilityID: p.FacilityID, ReleaseID: id, IssueID: iid, ResolvedBy: p.ID, Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedAt: s.now()}
		if e = tx.Create(&resolution).Error; e != nil {
			return nil, e
		}
		item.Resolution = &resolution
		if e = s.bump(tx, &v, map[string]any{}); e != nil {
			return nil, e
		}
		if e = s.event(r.Context(), tx, p, v, "issue_resolved", in, pRequest(r)); e != nil {
			return nil, e
		}
		return map[string]any{"item": item, "release": v}, nil
	})
	s.answer(w, raw, e)
}
func (s *PilotService) decisionHTTP(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in PilotDecisionInput
	if !decode(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	raw, e := s.mutate(r.Context(), p, "decision:"+id, in.PilotAction, in, pRequest(r), func(tx *gorm.DB) (any, error) {
		v, e := s.changeRelease(r.Context(), tx, p, id, in.PilotAction)
		if e != nil {
			return nil, e
		}
		if v.Status != "submitted" {
			return nil, pConflict("Keputusan memerlukan scope submitted yang dibekukan.")
		}
		if v.CreatedBy == p.ID || v.LastEditedBy == p.ID || v.SubmittedBy != nil && *v.SubmittedBy == p.ID {
			return nil, pForbidden("Keputusan akhir memerlukan reviewer berbeda dari pembuat/editor/submitter.")
		}
		if in.Outcome != "go" && in.Outcome != "no_go" {
			return nil, pInvalid("Keputusan wajib go atau no_go.")
		}
		ack := "no_go_review_only"
		if in.Outcome == "go" {
			ack = "engineering_rehearsal_only"
			if v.Purpose == "operational_pilot" {
				ack = "rs_operational_authorization_recorded"
			}
		}
		if in.Acknowledgement != ack {
			return nil, pInvalid("Pengakuan keputusan tidak cocok dengan tujuan/hasil pilot.")
		}
		d, e := s.detail(r.Context(), tx, p.FacilityID, id)
		if e != nil {
			return nil, e
		}
		if in.Outcome == "go" && !d.Readiness.Ready {
			return nil, pConflict("Gate belum terpenuhi; keputusan GO ditolak. Tinjau blocker atau catat NO-GO.")
		}
		snapshot := pJSON(d)
		item := PilotDecision{ID: pID(), FacilityID: p.FacilityID, ReleaseID: id, Outcome: in.Outcome, Acknowledgement: in.Acknowledgement, Snapshot: snapshot, SnapshotHash: pHash(d), CreatedBy: p.ID, Reason: in.Reason, EvidenceRef: in.EvidenceRef, CreatedAt: s.now()}
		if e = tx.Create(&item).Error; e != nil {
			return nil, e
		}
		if e = s.bump(tx, &v, map[string]any{"status": "closed"}); e != nil {
			return nil, e
		}
		if e = s.event(r.Context(), tx, p, v, "decision_recorded", in.PilotAction, pRequest(r)); e != nil {
			return nil, e
		}
		return map[string]any{"item": item, "release": v, "readiness": d.Readiness}, nil
	})
	s.answer(w, raw, e)
}
