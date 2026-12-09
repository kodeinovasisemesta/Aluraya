package mpi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// MergeReview stores frozen evidence. A decision may be written once; recovery
// is a separate review record and never rewrites the approved merge history.
type MergeReview struct {
	ID                string          `json:"id"`
	FacilityID        string          `json:"facility_id"`
	SourceID          string          `json:"source_id"`
	TargetID          string          `json:"target_id"`
	SourceVersion     int64           `json:"source_version"`
	TargetVersion     int64           `json:"target_version"`
	Reason            string          `json:"reason"`
	Evidence          string          `json:"evidence"`
	Status            string          `json:"status"`
	ProposedBy        string          `json:"proposed_by"`
	ReviewedBy        *string         `json:"reviewed_by"`
	ReviewedAt        *time.Time      `json:"reviewed_at"`
	DecisionNote      string          `json:"decision_note"`
	SourceBefore      json.RawMessage `json:"source_before" gorm:"type:jsonb"`
	TargetBefore      json.RawMessage `json:"target_before" gorm:"type:jsonb"`
	SourceHash        string          `json:"source_hash"`
	TargetHash        string          `json:"target_hash"`
	SourceAfter       json.RawMessage `json:"source_after" gorm:"type:jsonb"`
	TargetAfter       json.RawMessage `json:"target_after" gorm:"type:jsonb"`
	PostSourceVersion *int64          `json:"post_source_version"`
	PostTargetVersion *int64          `json:"post_target_version"`
	PostSourceHash    string          `json:"post_source_hash"`
	PostTargetHash    string          `json:"post_target_hash"`
	Version           int64           `json:"version"`
	CreatedAt         time.Time       `json:"created_at"`
}
type MergeProposal struct{ MergeReview }

func (MergeProposal) TableName() string { return "mpi.merge_proposals" }

type RecoveryProposal struct {
	MergeReview
	MergeID string `json:"merge_id"`
}

func (RecoveryProposal) TableName() string { return "mpi.recovery_proposals" }

func mergeEvidence(reason, evidence string) bool {
	return len(strings.TrimSpace(reason)) >= 10 && len(reason) <= 2000 && len(strings.TrimSpace(evidence)) >= 10 && len(evidence) <= 4000
}
func mergeSnapshot(p Patient) (json.RawMessage, string, error) {
	// Canonical array order makes the fingerprint independent of query order.
	p.Identifiers = append([]Identifier{}, p.Identifiers...)
	sort.Slice(p.Identifiers, func(i, j int) bool { return p.Identifiers[i].ID < p.Identifiers[j].ID })
	p.RelatedPeople = append([]RelatedPerson{}, p.RelatedPeople...)
	sort.Slice(p.RelatedPeople, func(i, j int) bool { return p.RelatedPeople[i].ID < p.RelatedPeople[j].ID })
	b, err := json.Marshal(p)
	if err != nil {
		return nil, "", err
	}
	h := sha256.Sum256(b)
	return b, hex.EncodeToString(h[:]), nil
}
func (s *Service) lockMergePatients(ctx context.Context, tx *gorm.DB, facility, sourceID, targetID string) (Patient, Patient, error) {
	// UUID text is case-insensitive in PostgreSQL; normalize before comparison
	// and ordering so differently cased requests cannot reverse lock order.
	sourceID, targetID = strings.ToLower(sourceID), strings.ToLower(targetID)
	if sourceID == targetID {
		return Patient{}, Patient{}, mpiInvalid("Sumber dan tujuan harus berbeda.")
	}
	ids := []string{sourceID, targetID}
	sort.Strings(ids)
	patients := map[string]Patient{}
	for _, id := range ids {
		p, err := s.loadPatient(ctx, tx, facility, id, true)
		if err != nil {
			return Patient{}, Patient{}, err
		}
		patients[id] = p
	}
	return patients[sourceID], patients[targetID], nil
}
func validMergePair(source, target Patient, sourceVersion, targetVersion int64) error {
	if (source.InfantOfPatientID != nil && *source.InfantOfPatientID == target.ID) || (target.InfantOfPatientID != nil && *target.InfantOfPatientID == source.ID) {
		return mpiInvalid("Ibu dan bayi merupakan dua identitas berbeda dan tidak boleh digabung.")
	}
	if source.Version != sourceVersion || target.Version != targetVersion {
		return mpiConflict("Identitas berubah. Muat ulang kedua pasien dan ajukan ulang.")
	}
	if source.Status != "active" || target.Status != "active" || source.MergedInto != nil || target.MergedInto != nil {
		return mpiConflict("Merge memerlukan dua identitas aktif; alias tidak boleh menjadi sumber atau tujuan baru.")
	}
	return nil
}
func (s *Service) checkMergeDepth(ctx context.Context, tx *gorm.DB, facility, sourceID string) error {
	var depth int
	err := tx.WithContext(ctx).Raw(`WITH RECURSIVE ancestors(id,depth,path) AS (
	 SELECT id,1,ARRAY[id] FROM mpi.patients WHERE id=? AND facility_id=?
	 UNION ALL SELECT p.id,a.depth+1,a.path||p.id FROM mpi.patients p
	 JOIN ancestors a ON p.merged_into=a.id WHERE p.facility_id=? AND a.depth<32 AND NOT p.id=ANY(a.path)
	) SELECT coalesce(max(depth),0) FROM ancestors`, sourceID, facility, facility).Scan(&depth).Error
	if err != nil {
		return err
	}
	if depth >= 32 {
		return mpiConflict("Merge akan melampaui batas rantai alias. Tinjau identitas melalui pengelola rekam medis.")
	}
	return nil
}
func (s *Service) newMergeReview(source, target Patient, p identityapi.Principal, reason, evidence string) (MergeReview, error) {
	id, err := audit.NewID()
	if err != nil {
		return MergeReview{}, err
	}
	beforeS, hashS, err := mergeSnapshot(source)
	if err != nil {
		return MergeReview{}, err
	}
	beforeT, hashT, err := mergeSnapshot(target)
	if err != nil {
		return MergeReview{}, err
	}
	return MergeReview{ID: id, FacilityID: p.FacilityID, SourceID: source.ID, TargetID: target.ID, SourceVersion: source.Version, TargetVersion: target.Version, Reason: strings.TrimSpace(reason), Evidence: strings.TrimSpace(evidence), Status: "proposed", ProposedBy: p.ID, SourceBefore: beforeS, TargetBefore: beforeT, SourceHash: hashS, TargetHash: hashT, Version: 1, CreatedAt: s.now()}, nil
}
func (s *Service) checkRecovery(ctx context.Context, tx *gorm.DB, m MergeProposal, source, target Patient) error {
	if m.Status != "approved" || m.PostSourceVersion == nil || m.PostTargetVersion == nil || m.ReviewedAt == nil {
		return mpiConflict("Hanya merge yang disetujui dapat dipulihkan.")
	}
	if source.Status != "merged" || source.MergedInto == nil || *source.MergedInto != target.ID || target.Status != "active" || target.MergedInto != nil {
		return mpiConflict("Rantai alias telah berubah. Pemulihan otomatis ditolak.")
	}
	if source.Version != *m.PostSourceVersion || target.Version != *m.PostTargetVersion {
		return mpiConflict("Identitas berubah setelah merge. Pemulihan otomatis ditolak.")
	}
	_, hs, err := mergeSnapshot(source)
	if err != nil {
		return err
	}
	_, ht, err := mergeSnapshot(target)
	if err != nil {
		return err
	}
	if hs != m.PostSourceHash || ht != m.PostTargetHash {
		return mpiConflict("Bukti keadaan setelah merge tidak cocok. Pemulihan otomatis ditolak.")
	}
	var count int64
	if err = tx.Model(&RecoveryProposal{}).Where("merge_id=? AND status='approved'", m.ID).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return mpiConflict("Merge sudah pernah dipulihkan.")
	}
	if err = tx.Model(&ReferenceUse{}).Where("facility_id=? AND ((canonical_patient_id=? AND canonical_version>=?) OR (original_patient_id=? AND original_version>=?))", m.FacilityID, target.ID, *m.PostTargetVersion, source.ID, *m.PostSourceVersion).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return mpiConflict("Ada pemakaian identitas oleh modul lain setelah merge. Pemulihan otomatis ditolak.")
	}
	// A later dependency remains disqualifying even if it was itself recovered.
	// Never infer that clinical or identity provenance can be rewound safely.
	if err = tx.Model(&MergeProposal{}).Where("facility_id=? AND status='approved' AND id<>? AND reviewed_at>=? AND (source_id IN ? OR target_id IN ?)", m.FacilityID, m.ID, *m.ReviewedAt, []string{source.ID, target.ID}, []string{source.ID, target.ID}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return mpiConflict("Ada merge bergantung setelahnya. Pemulihan otomatis ditolak.")
	}
	return nil
}
func (s *Service) mutateMergePatients(ctx context.Context, tx *gorm.DB, source, target Patient, p identityapi.Principal, recovery bool, reason string) (Patient, Patient, error) {
	status := "merged"
	var into any = target.ID
	kind := "merge"
	if recovery {
		status = "active"
		into = nil
		kind = "merge_recovery"
	}
	now := s.now()
	if err := tx.Model(&Patient{}).Where("id=? AND facility_id=? AND version=?", source.ID, p.FacilityID, source.Version).Updates(map[string]any{"status": status, "merged_into": into, "version": source.Version + 1, "updated_by": p.ID, "updated_at": now}).Error; err != nil {
		return Patient{}, Patient{}, err
	}
	if err := tx.Model(&Patient{}).Where("id=? AND facility_id=? AND version=?", target.ID, p.FacilityID, target.Version).Updates(map[string]any{"version": target.Version + 1, "updated_by": p.ID, "updated_at": now}).Error; err != nil {
		return Patient{}, Patient{}, err
	}
	source, err := s.loadPatient(ctx, tx, p.FacilityID, source.ID, false)
	if err != nil {
		return Patient{}, Patient{}, err
	}
	target, err = s.loadPatient(ctx, tx, p.FacilityID, target.ID, false)
	if err != nil {
		return Patient{}, Patient{}, err
	}
	// UUID/MRN, demographics, identifiers and relationship ownership are untouched.
	if err = s.appendSnapshot(ctx, tx, source, kind, reason, p.ID); err != nil {
		return Patient{}, Patient{}, err
	}
	if err = s.appendSnapshot(ctx, tx, target, kind, reason, p.ID); err != nil {
		return Patient{}, Patient{}, err
	}
	return source, target, nil
}
func (s *Service) finishMergeReview(v *MergeReview, source, target Patient, p identityapi.Principal, note string) error {
	var err error
	v.SourceAfter, v.PostSourceHash, err = mergeSnapshot(source)
	if err != nil {
		return err
	}
	v.TargetAfter, v.PostTargetHash, err = mergeSnapshot(target)
	if err != nil {
		return err
	}
	sv, tv := source.Version, target.Version
	v.PostSourceVersion = &sv
	v.PostTargetVersion = &tv
	v.Status = "approved"
	v.ReviewedBy = &p.ID
	now := s.now()
	v.ReviewedAt = &now
	v.DecisionNote = strings.TrimSpace(note)
	v.Version++
	return nil
}
func (s *Service) mergeAudit(r *http.Request, tx *gorm.DB, p identityapi.Principal, action, id string) error {
	return s.writeAudit(r.Context(), tx, p, action, "mpi_merge_review", id, httpserver.RequestID(r.Context()))
}
func mergeDecisionAllowed(v MergeReview, p identityapi.Principal, version int64, note string, reject bool) error {
	if v.Status != "proposed" || version != v.Version {
		return mpiConflict("Status atau versi usulan berubah. Muat ulang.")
	}
	if v.ProposedBy == p.ID {
		return mpiForbidden("SEPARATE_REVIEWER_REQUIRED", "Reviewer harus berbeda dari pengaju.")
	}
	if len(note) > 2000 || (reject && len(strings.TrimSpace(note)) < 10) {
		return mpiInvalid("Catatan penolakan minimal 10 karakter, maksimal 2000 karakter.")
	}
	return nil
}
func (s *Service) decideMerge(r *http.Request, p identityapi.Principal, id string, version int64, note string, reject bool) (MergeProposal, error) {
	var m MergeProposal
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		// Proposal read determines the stable patient lock order; no locks on history
		// are held before patient locks, including for recovery and core corrections.
		if err := tx.Where("id=? AND facility_id=?", id, p.FacilityID).Take(&m).Error; err != nil {
			return err
		}
		source, target, err := s.lockMergePatients(r.Context(), tx, p.FacilityID, m.SourceID, m.TargetID)
		if err != nil {
			return err
		}
		if err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&m).Error; err != nil {
			return err
		}
		if err = mergeDecisionAllowed(m.MergeReview, p, version, note, reject); err != nil {
			return err
		}
		if reject {
			now := s.now()
			m.Status = "rejected"
			m.ReviewedBy = &p.ID
			m.ReviewedAt = &now
			m.DecisionNote = strings.TrimSpace(note)
			m.Version++
		} else {
			if err = validMergePair(source, target, m.SourceVersion, m.TargetVersion); err != nil {
				return err
			}
			if err = s.checkMergeDepth(r.Context(), tx, p.FacilityID, source.ID); err != nil {
				return err
			}
			_, hs, err := mergeSnapshot(source)
			if err != nil {
				return err
			}
			_, ht, err := mergeSnapshot(target)
			if err != nil {
				return err
			}
			if hs != m.SourceHash || ht != m.TargetHash {
				return mpiConflict("Bukti identitas berubah sejak usulan dibuat.")
			}
			source, target, err = s.mutateMergePatients(r.Context(), tx, source, target, p, false, m.Reason)
			if err != nil {
				return err
			}
			if err = s.finishMergeReview(&m.MergeReview, source, target, p, note); err != nil {
				return err
			}
		}
		if err = tx.Save(&m).Error; err != nil {
			return err
		}
		action := "mpi.merge.approved"
		if reject {
			action = "mpi.merge.rejected"
		}
		return s.mergeAudit(r, tx, p, action, m.ID)
	})
	return m, err
}
func (s *Service) decideRecovery(r *http.Request, p identityapi.Principal, id string, version int64, note string, reject bool) (RecoveryProposal, error) {
	var v RecoveryProposal
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id=? AND facility_id=?", id, p.FacilityID).Take(&v).Error; err != nil {
			return err
		}
		source, target, err := s.lockMergePatients(r.Context(), tx, p.FacilityID, v.SourceID, v.TargetID)
		if err != nil {
			return err
		}
		if err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id=? AND facility_id=?", id, p.FacilityID).Take(&v).Error; err != nil {
			return err
		}
		if err = mergeDecisionAllowed(v.MergeReview, p, version, note, reject); err != nil {
			return err
		}
		if reject {
			now := s.now()
			v.Status = "rejected"
			v.ReviewedBy = &p.ID
			v.ReviewedAt = &now
			v.DecisionNote = strings.TrimSpace(note)
			v.Version++
		} else {
			var m MergeProposal
			if err = tx.Where("id=? AND facility_id=?", v.MergeID, p.FacilityID).Take(&m).Error; err != nil {
				return err
			}
			if source.Version != v.SourceVersion || target.Version != v.TargetVersion {
				return mpiConflict("Identitas berubah sejak usulan pemulihan.")
			}
			if err = s.checkRecovery(r.Context(), tx, m, source, target); err != nil {
				return err
			}
			source, target, err = s.mutateMergePatients(r.Context(), tx, source, target, p, true, v.Reason)
			if err != nil {
				return err
			}
			if err = s.finishMergeReview(&v.MergeReview, source, target, p, note); err != nil {
				return err
			}
		}
		if err = tx.Save(&v).Error; err != nil {
			return err
		}
		action := "mpi.merge_recovery.approved"
		if reject {
			action = "mpi.merge_recovery.rejected"
		}
		return s.mergeAudit(r, tx, p, action, v.ID)
	})
	return v, err
}
