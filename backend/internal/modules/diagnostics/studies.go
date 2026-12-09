package diagnostics

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"context"
	"gorm.io/gorm"
	"regexp"
	"strings"
	"time"
)

type ScheduleInput struct {
	ContextInput
	IdempotencyKey string    `json:"idempotency_key"`
	Version        int64     `json:"version"`
	Modality       string    `json:"modality"`
	StartsAt       time.Time `json:"starts_at"`
	EndsAt         time.Time `json:"ends_at"`
	Reason         string    `json:"reason"`
	EvidenceRef    string    `json:"evidence_ref"`
}
type StudyInput struct {
	ContextInput
	IdempotencyKey   string `json:"idempotency_key"`
	Version          int64  `json:"version"`
	StudyInstanceUID string `json:"study_instance_uid"`
	ArchiveCode      string `json:"archive_code"`
	Status           string `json:"status"`
	Reason           string `json:"reason"`
	EvidenceRef      string `json:"evidence_ref"`
}

var dicomUID = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)+$`)

func validUID(v string) bool {
	if len(v) > 64 || !dicomUID.MatchString(v) {
		return false
	}
	for _, s := range strings.Split(v, ".") {
		if len(s) > 1 && s[0] == '0' {
			return false
		}
	}
	return true
}
func (s *Service) schedule(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in ScheduleInput, req string) (any, error) {
	c, _, e := s.authorizeCase(ctx, tx, p.FacilityID, id, &in.ContextInput)
	if e != nil {
		return nil, e
	}
	if e = checkVersion(c.Version, in.Version); e != nil {
		return nil, e
	}
	if c.Kind != "radiology" || c.Status != "accepted" || c.Blocked || !text(in.Modality, 1, 64) || in.StartsAt.IsZero() || !in.EndsAt.After(in.StartsAt) || in.EndsAt.Sub(in.StartsAt) > 24*time.Hour {
		return nil, invalid("Jadwal radiologi, modality dan interval maksimum24jam wajib valid.")
	}
	if e = verifyEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	var n int64
	if e = tx.Table("diagnostics.studies AS s").Joins("JOIN diagnostics.cases c ON c.id=s.case_id AND c.facility_id=s.facility_id").Where("s.facility_id=? AND lower(s.modality)=lower(?) AND c.status<>'cancelled' AND s.starts_at<? AND s.ends_at>?", p.FacilityID, in.Modality, in.EndsAt, in.StartsAt).Count(&n).Error; e != nil {
		return nil, e
	}
	if n > 0 {
		return nil, conflict("Slot modality berbenturan dengan studi lain.")
	}
	v := Study{ID: newID(), FacilityID: p.FacilityID, CaseID: c.ID, Modality: in.Modality, StartsAt: in.StartsAt, EndsAt: in.EndsAt, Status: "scheduled", EvidenceRef: in.EvidenceRef, Reason: in.Reason, Version: 1, CreatedBy: p.ID, UpdatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "study", v.ID, v.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "study", v.ID, v.Version, "study_scheduled", v, in.Reason, in.EvidenceRef, req)
	return map[string]any{"item": c, "study": v}, e
}
func (s *Service) recordStudy(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, in StudyInput, req string) (any, error) {
	in.ArchiveCode = strings.ToUpper(strings.TrimSpace(in.ArchiveCode))
	c, _, e := s.authorizeCase(ctx, tx, p.FacilityID, id, &in.ContextInput)
	if e != nil {
		return nil, e
	}
	if e = checkVersion(c.Version, in.Version); e != nil {
		return nil, e
	}
	if c.Kind != "radiology" || c.Status == "released" || c.Status == "cancelled" || c.Blocked {
		return nil, conflict("Referensi studi tidak dapat dicatat pada konteks ini.")
	}
	if e = verifyEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if in.Status != "unavailable" && in.Status != "manual_reference" {
		return nil, invalid("Status studi harus manual_reference atau unavailable eksplisit.")
	}
	if in.Status == "manual_reference" && (!validUID(in.StudyInstanceUID) || !codeRE.MatchString(in.ArchiveCode)) {
		return nil, invalid("UID DICOM dan kode arsip wajib valid; URL viewer bebas tidak diterima.")
	}
	if in.Status == "unavailable" && (in.StudyInstanceUID != "" || in.ArchiveCode != "") {
		return nil, invalid("PACS unavailable tidak boleh menyertakan referensi terverifikasi palsu.")
	}
	if in.Status == "manual_reference" {
		var binding struct{ CaseID string }
		err := tx.Table("diagnostics.study_bindings").Where("facility_id=? AND archive_code=? AND study_instance_uid=?", p.FacilityID, in.ArchiveCode, in.StudyInstanceUID).Take(&binding).Error
		if err == nil && binding.CaseID != c.ID {
			return nil, conflict("UID studi/arsip sudah terikat pada kasus berbeda; rekonsiliasi identitas diperlukan.")
		}
		if err != nil && !notFound(err) {
			return nil, err
		}
		if notFound(err) {
			if e = tx.Exec("INSERT INTO diagnostics.study_bindings(facility_id,archive_code,study_instance_uid,case_id,created_at) VALUES(?,?,?,?,?)", p.FacilityID, in.ArchiveCode, in.StudyInstanceUID, c.ID, s.now()).Error; e != nil {
				return nil, e
			}
		}
	}
	var v Study
	if e = tx.Where("facility_id=? AND case_id=?", p.FacilityID, c.ID).Take(&v).Error; e != nil {
		return nil, conflict("Jadwal studi belum dicatat.")
	}
	v.Status = in.Status
	v.StudyInstanceUID = in.StudyInstanceUID
	v.ArchiveCode = in.ArchiveCode
	v.EvidenceRef = in.EvidenceRef
	v.Reason = in.Reason
	v.Version++
	v.UpdatedAt = s.now()
	if e = tx.Save(&v).Error; e != nil {
		return nil, e
	}
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "study", v.ID, v.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "study", v.ID, v.Version, "study_reference_recorded", v, in.Reason, in.EvidenceRef, req)
	return map[string]any{"item": c, "study": v}, e
}
