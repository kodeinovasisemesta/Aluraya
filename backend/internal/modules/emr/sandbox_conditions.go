package emr

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/satusehat"
	"gorm.io/gorm"
)

type SandboxConditionProvider interface {
	ModeForFacility(string) string
	CanReconcileCondition(string, satusehat.ConditionInput) bool
	CreateCondition(context.Context, string, satusehat.ConditionInput) satusehat.EncounterOutcome
	ReconcileCondition(context.Context, string, satusehat.ConditionInput) satusehat.EncounterOutcome
}

type SandboxConditionLookup func(context.Context, *gorm.DB, string, string) (frontdeskapi.SandboxConditionEncounter, error)

type conditionPublication struct {
	*Service
	partner   SandboxConditionProvider
	encounter SandboxConditionLookup
}

type conditionAttempt struct {
	FacilityID, EncounterID, DocumentID, DocumentSHA256, DiagnosisKey string
	Revision                                                          int64
	Action                                                            string
	Source                                                            satusehat.ConditionInput `gorm:"serializer:json;type:jsonb"`
	Status, ResultCode, ActorID                                       string
	StartedAt                                                         time.Time
	FinishedAt                                                        *time.Time
}

func (conditionAttempt) TableName() string { return "emr.sandbox_condition_attempts" }

type conditionReceipt struct {
	FacilityID, EncounterID, DiagnosisKey     string
	Revision                                  int64
	OrganizationID, PartnerID, PartnerVersion string
	ConfirmedAt                               time.Time
}

func (conditionReceipt) TableName() string { return "emr.sandbox_condition_receipts" }

type conditionItem struct {
	DiagnosisKey   string     `json:"diagnosis_key"`
	Code           string     `json:"code"`
	Role           string     `json:"role"`
	Display        string     `json:"display,omitempty"`
	SNOMEDCode     string     `json:"snomed_code,omitempty"`
	SNOMEDDisplay  string     `json:"snomed_display,omitempty"`
	Status         string     `json:"status"`
	ResultCode     string     `json:"result_code,omitempty"`
	Blockers       []string   `json:"blockers"`
	CanSend        bool       `json:"can_send"`
	CanReconcile   bool       `json:"can_reconcile"`
	ReviewToken    string     `json:"review_token"`
	PartnerID      string     `json:"partner_id,omitempty"`
	PartnerVersion string     `json:"partner_version,omitempty"`
	UpdatedAt      *time.Time `json:"updated_at,omitempty"`
}

type conditionView struct {
	Mode               string          `json:"mode"`
	Blockers           []string        `json:"blockers"`
	EncounterPartnerID string          `json:"encounter_partner_id,omitempty"`
	DocumentID         string          `json:"document_id,omitempty"`
	FinalizedAt        *time.Time      `json:"finalized_at,omitempty"`
	Items              []conditionItem `json:"items"`
}

type conditionRow struct {
	conditionItem
	source  satusehat.ConditionInput
	attempt conditionAttempt
}

type conditionReview struct {
	conditionView
	rows         map[string]conditionRow
	documentHash string
}

const conditionLease = 2 * time.Minute

func conditionKey(document, code string) string {
	// RFC 9562 UUIDv8, application-defined SHA-256 name using an immutable document.
	hash := sha256.Sum256([]byte("aluraya.condition.v1:" + document + ":" + strings.ToUpper(code)))
	hash[6] = (hash[6] & 0x0f) | 0x80
	hash[8] = (hash[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", hash[:4], hash[4:6], hash[6:8], hash[8:10], hash[10:16])
}

var icd10Code = regexp.MustCompile(`^[A-Z][0-9]{2}(\.[0-9A-Z]{1,4})?$`)
var sctID = regexp.MustCompile(`^[1-9][0-9]{5,17}$`)

func signedCoding(dx Diagnosis, in *satusehat.ConditionInput) bool {
	var entry struct {
		ID, Kind, Code, Name string
		System               string `json:"code_system"`
		Edition              string `json:"code_version"`
		Revision             int
		Version              int
		SNOMEDCode           string `json:"snomed_code"`
		SNOMEDDisplay        string `json:"snomed_display"`
	}
	if json.Unmarshal(dx.Snapshot, &entry) != nil || !emrUUID.MatchString(entry.ID) || entry.Kind != "diagnosis" ||
		entry.Revision < 1 || entry.Version < 1 || strings.TrimSpace(entry.Edition) == "" ||
		(!strings.EqualFold(entry.System, "ICD-10") && entry.System != "http://hl7.org/fhir/sid/icd-10") ||
		!strings.EqualFold(dx.Code, entry.Code) || !icd10Code.MatchString(entry.Code) || !emrText(entry.Name, 1, 200) ||
		(dx.Role != "primary" && dx.Role != "secondary") {
		return false
	}
	in.ICD10Code, in.ICD10Display = entry.Code, entry.Name
	if !sctID.MatchString(entry.SNOMEDCode) || !emrText(entry.SNOMEDDisplay, 1, 200) {
		return false
	}
	in.SNOMEDCode, in.SNOMEDDisplay = entry.SNOMEDCode, entry.SNOMEDDisplay
	return true
}

// Use the same facility lock as RME document, addendum and closure writes.
// A read sees a coherent source and reservation. No lock is held during HTTP.
func conditionLock(ctx context.Context, tx *gorm.DB, facility string, write bool) error {
	statement := "SELECT pg_advisory_xact_lock_shared(hashtextextended(?,0))"
	if write {
		statement = "SELECT pg_advisory_xact_lock(hashtextextended(?,0))"
	}
	return tx.WithContext(ctx).Exec(statement, "emr:"+strings.ToLower(facility)).Error
}

func (s conditionPublication) state(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id string, write bool) (conditionReview, error) {
	r := conditionReview{conditionView: conditionView{Mode: "disabled", Items: []conditionItem{}, Blockers: []string{}}, rows: map[string]conditionRow{}}
	if !p.HasPermission("emr.read") || (write && !p.HasPermission("emr.finalize")) {
		return r, emrForbidden("Kewenangan klinis untuk diagnosis diperlukan.")
	}
	if err := conditionLock(ctx, tx, p.FacilityID, write); err != nil {
		return r, err
	}
	bound, err := s.authorize(ctx, tx, p, id, nil, "")
	if err != nil {
		return r, err
	}
	if bound.Encounter.EncounterKind != "outpatient" {
		return r, emrInvalid("Pengiriman diagnosis ini hanya untuk rawat jalan.")
	}
	if s.partner != nil {
		r.Mode = s.partner.ModeForFacility(p.FacilityID)
	}
	if s.encounter == nil {
		return r, emrInvalid("Sumber registrasi sandbox belum tersedia.")
	}
	binding, err := s.encounter(ctx, tx, p.FacilityID, id)
	if err != nil {
		return r, err
	}
	r.Blockers = append(r.Blockers, binding.Blockers...)
	if r.Mode != "sandbox" && !slices.Contains(r.Blockers, "connector_disabled") {
		r.Blockers = append(r.Blockers, "connector_disabled")
	}
	r.EncounterPartnerID = binding.PartnerID
	if binding.PartnerID == "" && !slices.Contains(r.Blockers, "registration_unconfirmed") {
		r.Blockers = append(r.Blockers, "registration_unconfirmed")
	}
	base := tx.WithContext(ctx).Where("facility_id=? AND encounter_id=?", p.FacilityID, id)
	var closure OutpatientCompletion
	if err = base.Session(&gorm.Session{}).Select("document_id,document_sha256,original_patient_id,responsible_user_id,completed_at").Take(&closure).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		r.Blockers = append(r.Blockers, "completion_missing")
		return r, nil
	} else if err != nil {
		return r, err
	}
	var d Document
	err = base.Session(&gorm.Session{}).Select("id,original_patient_id,canonical_patient_id,author_id,addendum_of_id,status,sha256,finalized_by,finalized_at,context_snapshot,content").Where("id=?", closure.DocumentID).Take(&d).Error
	if err != nil {
		return r, err
	}
	r.DocumentID, r.FinalizedAt, r.documentHash = d.ID, d.FinalizedAt, d.SHA256
	if d.Status != "final" || d.FinalizedAt == nil || d.SHA256 != closure.DocumentSHA256 || len(d.SHA256) != 64 || d.FinalizedBy == nil ||
		*d.FinalizedBy != d.AuthorID || d.AuthorID != closure.ResponsibleUserID || d.AuthorID != bound.Encounter.DoctorUserID ||
		d.OriginalPatientID != closure.OriginalPatientID || d.OriginalPatientID != bound.Encounter.OriginalPatientID ||
		d.FinalizedAt.After(closure.CompletedAt) {
		r.Blockers = append(r.Blockers, "document_invalid")
		return r, nil
	}
	// The upstream recorder comes from registration. Its staff and unit must
	// also be the ones captured when the physician signed this document.
	var signed struct {
		Encounter frontdeskapi.EncounterReference `json:"encounter"`
	}
	if err := json.Unmarshal(d.ContextSnapshot, &signed); err != nil || signed.Encounter.ID != id || signed.Encounter.DoctorUserID != d.AuthorID {
		r.Blockers = append(r.Blockers, "document_invalid")
	} else if binding.PartnerID != "" && (binding.Registration.EncounterID != id || signed.Encounter.DoctorStaffID != binding.Registration.StaffID || signed.Encounter.UnitID != binding.Registration.UnitID) {
		r.Blockers = append(r.Blockers, "registration_source_changed")
	}
	if d.CanonicalPatientID != bound.Patient.Canonical.ID {
		r.Blockers = append(r.Blockers, "source_changed")
	}
	needsReview, err := conditionAddendumReview(base, d)
	if err != nil {
		return r, err
	}
	if needsReview {
		r.Blockers = append(r.Blockers, "addendum_review")
	}
	if len(d.Content.Diagnoses) == 0 {
		r.Blockers = append(r.Blockers, "diagnosis_missing")
		return r, nil
	}

	var attempts []conditionAttempt
	if err = base.Session(&gorm.Session{}).Select("DISTINCT ON (diagnosis_key) *").Order("diagnosis_key,revision DESC").Find(&attempts).Error; err != nil {
		return r, err
	}
	latest := make(map[string]conditionAttempt, len(attempts))
	for _, a := range attempts {
		latest[a.DiagnosisKey] = a
	}
	type confirmedCondition struct {
		DiagnosisKey, PartnerID, PartnerVersion, ResultCode string
		ConfirmedAt                                         time.Time
	}
	var receipts []confirmedCondition
	err = base.Session(&gorm.Session{}).Table("emr.sandbox_condition_receipts rc").
		Joins("JOIN emr.sandbox_condition_attempts a USING(facility_id,encounter_id,diagnosis_key,revision)").
		Select("rc.diagnosis_key,rc.partner_id,rc.partner_version,rc.confirmed_at,a.result_code").Scan(&receipts).Error
	if err != nil {
		return r, err
	}
	confirmed := make(map[string]confirmedCondition, len(receipts))
	for _, item := range receipts {
		confirmed[item.DiagnosisKey] = item
	}
	for _, dx := range d.Content.Diagnoses {
		key := conditionKey(d.ID, dx.Code)
		in := satusehat.ConditionInput{Registration: binding.Registration, ExternalEncounterID: binding.PartnerID, SourceID: key, RecordedAt: d.FinalizedAt.UTC()}
		v := conditionItem{DiagnosisKey: key, Code: dx.Code, Role: dx.Role, Blockers: []string{}, Status: "not_sent"}
		mapped := signedCoding(dx, &in)
		if in.ICD10Code != "" {
			v.Code = in.ICD10Code
		}
		v.Display, v.SNOMEDCode, v.SNOMEDDisplay = in.ICD10Display, in.SNOMEDCode, in.SNOMEDDisplay
		if !mapped {
			v.Blockers = append(v.Blockers, "terminology_unmapped")
		} else if len(r.Blockers) == 0 && !s.partner.CanReconcileCondition(p.FacilityID, in) {
			v.Blockers = append(v.Blockers, "condition_invalid")
		}
		a := latest[key]
		v.CanSend = len(r.Blockers) == 0 && len(v.Blockers) == 0 && p.HasPermission("emr.finalize")
		if a.Revision > 0 {
			v.Status, v.ResultCode, v.UpdatedAt = a.Status, a.ResultCode, a.FinishedAt
			if v.UpdatedAt == nil {
				v.UpdatedAt = &a.StartedAt
				if !s.now().Before(a.StartedAt.Add(conditionLease)) {
					v.Status = "unknown"
				}
			}
			if r.Mode == "sandbox" && a.Source != in {
				v.Blockers = append(v.Blockers, "source_changed")
			}
			v.CanSend = v.CanSend && len(v.Blockers) == 0 && v.Status == "rejected"
			v.CanReconcile = p.HasPermission("emr.finalize") && r.Mode == "sandbox" && (v.Status == "unknown" || v.Status == "needs_review") && s.partner.CanReconcileCondition(p.FacilityID, a.Source)
		}
		if receipt, ok := confirmed[key]; ok {
			v.Status, v.PartnerID, v.PartnerVersion, v.UpdatedAt = "accepted", receipt.PartnerID, receipt.PartnerVersion, &receipt.ConfirmedAt
			v.ResultCode = receipt.ResultCode
			v.CanSend, v.CanReconcile = false, false
		}
		token, err := json.Marshal([]any{p.FacilityID, id, d.SHA256, in, r.Blockers, v, a.Revision})
		if err != nil {
			return r, err
		}
		sum := sha256.Sum256(token)
		v.ReviewToken = hex.EncodeToString(sum[:])
		r.rows[key] = conditionRow{v, in, a}
		r.Items = append(r.Items, v)
	}
	return r, nil
}

// A signed, explicitly chosen first addendum can supply its own structured
// diagnoses. Multiple branches or a further amendment require clinical review.
func conditionAddendumReview(base *gorm.DB, d Document) (bool, error) {
	var children int64
	if err := base.Session(&gorm.Session{}).Model(&Document{}).Where("addendum_of_id=?", d.ID).Count(&children).Error; err != nil {
		return false, err
	}
	if children > 0 || d.AddendumOfID == nil {
		return children > 0, nil
	}
	var parent Document
	err := base.Session(&gorm.Session{}).Select("id,original_patient_id,canonical_patient_id,addendum_of_id,author_id,finalized_by,finalized_at,status").Where("id=?", *d.AddendumOfID).Take(&parent).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if parent.AddendumOfID != nil || parent.Status != "final" || parent.FinalizedBy == nil || parent.FinalizedAt == nil ||
		parent.OriginalPatientID != d.OriginalPatientID || parent.CanonicalPatientID != d.CanonicalPatientID ||
		parent.AuthorID != d.AuthorID || *parent.FinalizedBy != parent.AuthorID || parent.FinalizedAt.After(*d.FinalizedAt) {
		return true, nil
	}
	var siblings int64
	err = base.Session(&gorm.Session{}).Model(&Document{}).Where("addendum_of_id=? AND id<>?", parent.ID, d.ID).Count(&siblings).Error
	return siblings > 0, err
}
