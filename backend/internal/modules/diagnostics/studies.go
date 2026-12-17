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
	EquipmentID  string `json:"equipment_id,omitempty"`
	StudyVersion int64  `json:"study_version,omitempty"`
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
	in.Modality = strings.TrimSpace(in.Modality)
	if c.Kind != "radiology" || c.Status != "accepted" || c.Blocked || in.StartsAt.IsZero() || !in.EndsAt.After(in.StartsAt) || in.EndsAt.Sub(in.StartsAt) > 24*time.Hour {
		return nil, invalid("Periksa kasus radiologi dan interval jadwal hingga 24 jam.")
	}
	if in.EquipmentID == "" && !text(in.Modality, 1, 64) || in.EquipmentID != "" && !uuidRE.MatchString(in.EquipmentID) {
		return nil, invalid("Pilih alat radiologi atau isi modalitas bila register belum tersedia.")
	}
	if e = verifyEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	var v Study
	action := "study_scheduled"
	e = tx.Where("facility_id=? AND case_id=?", p.FacilityID, c.ID).Take(&v).Error
	switch {
	case notFound(e):
		if in.StudyVersion != 0 {
			return nil, conflict("Jadwal yang diubah tidak ditemukan.")
		}
		v = Study{ID: newID(), FacilityID: p.FacilityID, CaseID: c.ID, Status: "scheduled", Version: 1, CreatedBy: p.ID}
	case e != nil:
		return nil, e
	default:
		if v.Status != "scheduled" || v.Version != in.StudyVersion {
			return nil, conflict("Jadwal sudah berubah atau studi telah memiliki referensi. Muat ulang kasus.")
		}
		v.Version++
		action = "study_rescheduled"
	}
	v.EquipmentID = nil
	if in.EquipmentID != "" {
		in.EquipmentID = strings.ToLower(in.EquipmentID)
		v.EquipmentID = &in.EquipmentID
		in.Modality = strings.ToUpper(in.Modality)
	}
	v.Modality = in.Modality
	v.StartsAt, v.EndsAt = in.StartsAt, in.EndsAt
	v.EvidenceRef, v.Reason, v.UpdatedAt = in.EvidenceRef, in.Reason, s.now()
	if e = v.checkEquipment(ctx, tx); e != nil {
		return nil, e
	}
	if v.Version == 1 {
		e = tx.Create(&v).Error
	} else {
		e = tx.Save(&v).Error
	}
	if e != nil {
		return nil, e
	}
	if e = s.saveCase(ctx, tx, &c); e != nil {
		return nil, e
	}
	if e = s.reference(ctx, tx, p, c, "study", v.ID, v.Version); e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, &c.ID, "study", v.ID, v.Version, action, v, in.Reason, in.EvidenceRef, req)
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
	var v Study
	if e = tx.Where("facility_id=? AND case_id=?", p.FacilityID, c.ID).Take(&v).Error; e != nil {
		return nil, conflict("Jadwal studi belum dicatat.")
	}
	if v.EquipmentID != nil && c.Status == "accepted" {
		return nil, conflict("Pindai dan mulai pemeriksaan sebelum mencatat referensi atau gangguan PACS.")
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
