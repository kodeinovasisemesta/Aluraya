package mpi

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"gorm.io/gorm"
)

var mergeUUID = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)

func (s *Service) RegisterMergeRoutes(mux *http.ServeMux, access identityapi.Access) {
	add := func(method, path, permission string, handler http.HandlerFunc) {
		mux.Handle(method+" /api/v1/mpi/"+path, access.Require(permission)(handler))
	}
	add("GET", "merges", "mpi.merge", s.listMergeReviews(false))
	add("POST", "merges", "mpi.merge", s.proposeMerge)
	add("GET", "merges/{id}", "mpi.merge", s.getMergeReview(false))
	add("POST", "merges/{id}/recoveries", "mpi.recover", s.proposeRecovery)
	add("GET", "recoveries", "mpi.recover", s.listMergeReviews(true))
	add("GET", "recoveries/{id}", "mpi.recover", s.getMergeReview(true))
	for _, reject := range []bool{false, true} {
		action := "approve"
		if reject {
			action = "reject"
		}
		add("POST", "merges/{id}/"+action, "mpi.merge", s.decideMergeHTTP(false, reject))
		add("POST", "recoveries/{id}/"+action, "mpi.recover", s.decideMergeHTTP(true, reject))
	}
}
func mergePage(r *http.Request) (int, int, error) {
	limit, offset := 50, 0
	var err error
	if v := r.URL.Query().Get("limit"); v != "" {
		limit, err = strconv.Atoi(v)
		if err != nil {
			return 0, 0, mpiInvalid("Limit tidak valid.")
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		offset, err = strconv.Atoi(v)
		if err != nil {
			return 0, 0, mpiInvalid("Offset tidak valid.")
		}
	}
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return 0, 0, mpiInvalid("Batas halaman tidak valid.")
	}
	return limit, offset, nil
}
func mergeImpact() map[string]bool {
	return map[string]bool{"preserves_source_uuid": true, "preserves_source_mrn": true, "moves_identifiers": false, "rewrites_clinical_rows": false, "clinical_rows_present": false}
}
func (s *Service) listMergeReviews(recovery bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		limit, offset, err := mergePage(r)
		if err != nil {
			mpiFailure(w, err)
			return
		}
		q := s.db.WithContext(r.Context()).Where("facility_id=?", p.FacilityID).Order("created_at DESC,id").Limit(limit).Offset(offset)
		if patientID := r.URL.Query().Get("patient_id"); patientID != "" {
			if !mergeUUID.MatchString(patientID) {
				mpiFailure(w, mpiInvalid("Filter pasien harus UUID."))
				return
			}
			q = q.Where("(source_id=? OR target_id=?)", patientID, patientID)
		}
		if status := r.URL.Query().Get("status"); status != "" {
			if status != "proposed" && status != "approved" && status != "rejected" {
				mpiFailure(w, mpiInvalid("Status usulan tidak valid."))
				return
			}
			q = q.Where("status=?", status)
		}
		var items any
		if recovery {
			rows := []RecoveryProposal{}
			err = q.Find(&rows).Error
			items = rows
		} else {
			rows := []MergeProposal{}
			err = q.Find(&rows).Error
			items = rows
		}
		if err != nil {
			mpiFailure(w, err)
			return
		}
		action := "mpi.merges.read"
		if recovery {
			action = "mpi.merge_recoveries.read"
		}
		if err = s.mergeAudit(r, s.db, p, action, ""); err != nil {
			mpiFailure(w, err)
			return
		}
		mpiRespond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
	}
}
func (s *Service) getMergeReview(recovery bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		id := r.PathValue("id")
		if !mergeUUID.MatchString(id) {
			mpiFailure(w, gorm.ErrRecordNotFound)
			return
		}
		var item any
		var err error
		if recovery {
			v := RecoveryProposal{}
			err = s.db.WithContext(r.Context()).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&v).Error
			item = v
		} else {
			v := MergeProposal{}
			err = s.db.WithContext(r.Context()).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&v).Error
			item = v
		}
		if err != nil {
			mpiFailure(w, err)
			return
		}
		action := "mpi.merge.read"
		if recovery {
			action = "mpi.merge_recovery.read"
		}
		if err = s.mergeAudit(r, s.db, p, action, id); err != nil {
			mpiFailure(w, err)
			return
		}
		mpiRespond(w, 200, map[string]any{"item": item, "impact": mergeImpact()})
	}
}
func (s *Service) proposeMerge(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in struct {
		SourceID      string `json:"source_id"`
		TargetID      string `json:"target_id"`
		SourceVersion int64  `json:"source_version"`
		TargetVersion int64  `json:"target_version"`
		Reason        string `json:"reason"`
		Evidence      string `json:"evidence"`
	}
	if !mpiDecode(w, r, &in) {
		return
	}
	if !mergeUUID.MatchString(in.SourceID) || !mergeUUID.MatchString(in.TargetID) || in.SourceVersion < 1 || in.TargetVersion < 1 || !mergeEvidence(in.Reason, in.Evidence) {
		mpiFailure(w, mpiInvalid("Dua identitas, versi, alasan dan bukti eksplisit diperlukan."))
		return
	}
	var m MergeProposal
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		source, target, err := s.lockMergePatients(r.Context(), tx, p.FacilityID, in.SourceID, in.TargetID)
		if err != nil {
			return err
		}
		if err = validMergePair(source, target, in.SourceVersion, in.TargetVersion); err != nil {
			return err
		}
		if err = s.checkMergeDepth(r.Context(), tx, p.FacilityID, source.ID); err != nil {
			return err
		}
		v, err := s.newMergeReview(source, target, p, in.Reason, in.Evidence)
		if err != nil {
			return err
		}
		m.MergeReview = v
		if err = tx.Create(&m).Error; err != nil {
			return err
		}
		return s.mergeAudit(r, tx, p, "mpi.merge.proposed", m.ID)
	})
	if err != nil {
		mpiFailure(w, err)
		return
	}
	mpiRespond(w, 201, map[string]any{"item": m, "impact": mergeImpact()})
}
func (s *Service) proposeRecovery(w http.ResponseWriter, r *http.Request) {
	p, _ := identityapi.PrincipalFromContext(r.Context())
	var in struct {
		SourceVersion int64  `json:"source_version"`
		TargetVersion int64  `json:"target_version"`
		Reason        string `json:"reason"`
		Evidence      string `json:"evidence"`
	}
	if !mpiDecode(w, r, &in) {
		return
	}
	id := r.PathValue("id")
	if !mergeUUID.MatchString(id) || in.SourceVersion < 1 || in.TargetVersion < 1 || !mergeEvidence(in.Reason, in.Evidence) {
		mpiFailure(w, mpiInvalid("Versi, alasan dan bukti pemulihan diperlukan."))
		return
	}
	var v RecoveryProposal
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var m MergeProposal
		if err := tx.Where("id=? AND facility_id=?", id, p.FacilityID).Take(&m).Error; err != nil {
			return err
		}
		source, target, err := s.lockMergePatients(r.Context(), tx, p.FacilityID, m.SourceID, m.TargetID)
		if err != nil {
			return err
		}
		if source.Version != in.SourceVersion || target.Version != in.TargetVersion {
			return mpiConflict("Versi identitas berubah.")
		}
		if err = s.checkRecovery(r.Context(), tx, m, source, target); err != nil {
			return err
		}
		review, err := s.newMergeReview(source, target, p, in.Reason, in.Evidence)
		if err != nil {
			return err
		}
		v = RecoveryProposal{MergeReview: review, MergeID: m.ID}
		if err = tx.Create(&v).Error; err != nil {
			return err
		}
		return s.mergeAudit(r, tx, p, "mpi.merge_recovery.proposed", v.ID)
	})
	if err != nil {
		mpiFailure(w, err)
		return
	}
	mpiRespond(w, 201, map[string]any{"item": v, "impact": mergeImpact()})
}
func (s *Service) decideMergeHTTP(recovery, reject bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _ := identityapi.PrincipalFromContext(r.Context())
		var in struct {
			Version      int64  `json:"version"`
			DecisionNote string `json:"decision_note"`
		}
		if !mpiDecode(w, r, &in) {
			return
		}
		id := r.PathValue("id")
		if !mergeUUID.MatchString(id) {
			mpiFailure(w, gorm.ErrRecordNotFound)
			return
		}
		var item any
		var err error
		if recovery {
			item, err = s.decideRecovery(r, p, id, in.Version, strings.TrimSpace(in.DecisionNote), reject)
		} else {
			item, err = s.decideMerge(r, p, id, in.Version, strings.TrimSpace(in.DecisionNote), reject)
		}
		if err != nil {
			mpiFailure(w, err)
			return
		}
		mpiRespond(w, 200, map[string]any{"item": item, "impact": mergeImpact()})
	}
}
