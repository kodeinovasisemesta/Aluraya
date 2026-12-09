package satusehat

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	conditionPath       = "/fhir-r4/v1/Condition"
	conditionCategory   = "http://terminology.hl7.org/CodeSystem/condition-category"
	conditionValidation = "http://terminology.hl7.org/CodeSystem/condition-ver-status"
	icd10System         = "http://hl7.org/fhir/sid/icd-10"
	snomedSystem        = "http://snomed.info/sct"
)

var (
	icd10Pattern  = regexp.MustCompile(`^[A-Z][0-9]{2}(\.[0-9A-Z]{1,4})?$`)
	snomedPattern = regexp.MustCompile(`^[1-9][0-9]{5,17}$`)
)

// ConditionInput is frozen for one diagnosis approved by the encounter's physician.
// Displays come from the signed terminology snapshot. RecordedAt is the time
// the signed source was recorded, and makes no assertion about clinical onset.
type ConditionInput struct {
	Registration        EncounterInput `json:"registration"`
	ExternalEncounterID string         `json:"external_encounter_id"`
	SourceID            string         `json:"source_id"`
	ICD10Code           string         `json:"icd10_code"`
	ICD10Display        string         `json:"icd10_display"`
	SNOMEDCode          string         `json:"snomed_code"`
	SNOMEDDisplay       string         `json:"snomed_display"`
	RecordedAt          time.Time      `json:"recorded_at"`
}

func validTermDisplay(display string) bool {
	return display != "" && strings.TrimSpace(display) == display && utf8.ValidString(display) &&
		utf8.RuneCountInString(display) <= 512 && strings.IndexFunc(display, unicode.IsControl) == -1
}

func (c *Client) CanReconcileCondition(facilityID string, in ConditionInput) bool {
	return c.CanReconcileEncounter(facilityID, in.Registration) && validUUID(in.ExternalEncounterID) && validUUID(in.SourceID) &&
		icd10Pattern.MatchString(in.ICD10Code) && snomedPattern.MatchString(in.SNOMEDCode) &&
		validTermDisplay(in.ICD10Display) && validTermDisplay(in.SNOMEDDisplay) &&
		!in.RecordedAt.Before(in.Registration.RegisteredAt) && in.RecordedAt.Year() <= 9999
}

type conditionResource struct {
	ResourceType       string            `json:"resourceType"`
	ID                 string            `json:"id,omitempty"`
	Meta               *versionMeta      `json:"meta,omitempty"`
	Identifier         []identifier      `json:"identifier"`
	Category           []concept         `json:"category"`
	Code               concept           `json:"code"`
	Subject            reference         `json:"subject"`
	Encounter          reference         `json:"encounter"`
	Recorder           reference         `json:"recorder"`
	RecordedDate       string            `json:"recordedDate"`
	VerificationStatus *concept          `json:"verificationStatus,omitempty"`
	ModifierExtension  []json.RawMessage `json:"modifierExtension,omitempty"`
}

func (in ConditionInput) identifier() identifier {
	return identifier{System: "http://sys-ids.kemkes.go.id/condition/" + in.Registration.Mapping.OrganizationID, Value: in.SourceID}
}

func (in ConditionInput) clinicalRecord() conditionResource {
	return conditionResource{
		ResourceType: "Condition",
		Identifier:   []identifier{in.identifier()},
		Category:     []concept{{Coding: []coding{{System: conditionCategory, Code: "encounter-diagnosis", Display: "Encounter Diagnosis"}}}},
		Code: concept{Coding: []coding{
			{System: icd10System, Code: in.ICD10Code, Display: in.ICD10Display},
			{System: snomedSystem, Code: in.SNOMEDCode, Display: in.SNOMEDDisplay},
		}},
		Subject:      reference{"Patient/" + in.Registration.PatientIHS},
		Encounter:    reference{"Encounter/" + in.ExternalEncounterID},
		Recorder:     reference{"Practitioner/" + in.Registration.Mapping.PractitionerID},
		RecordedDate: in.RecordedAt.UTC().Format(time.RFC3339),
	}
}

func (in ConditionInput) verifyCondition(r conditionResource) EncounterOutcome {
	review := EncounterOutcome{Status: "needs_review"}
	want := in.clinicalRecord()
	if r.ResourceType != want.ResourceType || !validUUID(r.ID) || !hasVisitIdentifier(r.Identifier, in.identifier()) ||
		r.Subject != want.Subject || r.Encounter != want.Encounter || r.Recorder != want.Recorder || !sameStart(r.RecordedDate, in.RecordedAt) ||
		len(r.ModifierExtension) != 0 || len(r.Category) != 1 || len(r.Category[0].Coding) != 1 ||
		r.Category[0].Coding[0].System != conditionCategory || r.Category[0].Coding[0].Code != "encounter-diagnosis" {
		return review
	}
	if r.VerificationStatus != nil {
		for _, code := range r.VerificationStatus.Coding {
			if code.System != conditionValidation || code.Code != "confirmed" {
				return review
			}
		}
		if len(r.VerificationStatus.Coding) == 0 {
			return review
		}
	}
	// FHIR coding order is insignificant. Both approved translations must be present.
	if len(r.Code.Coding) != 2 {
		return review
	}
	first, second := r.Code.Coding[0], r.Code.Coding[1]
	if first.System == snomedSystem {
		first, second = second, first
	}
	if first != want.Code.Coding[0] || second != want.Code.Coding[1] {
		return review
	}
	result := EncounterOutcome{Status: "accepted", ExternalID: strings.ToLower(r.ID)}
	if r.Meta != nil && r.Meta.VersionID != "" {
		if !fhirID.MatchString(r.Meta.VersionID) {
			return review
		}
		result.ExternalVersion = r.Meta.VersionID
	}
	return result
}

func (c *Client) CreateCondition(ctx context.Context, facilityID string, in ConditionInput) EncounterOutcome {
	reg := in.Registration
	mapping, ok := c.EncounterMapping(facilityID, reg.UnitID, reg.StaffID)
	if !ok || mapping != reg.Mapping || !c.CanReconcileCondition(facilityID, in) || in.RecordedAt.After(time.Now()) {
		return EncounterOutcome{Status: "rejected"}
	}
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	token, err := c.accessToken(ctx)
	if err != nil {
		return EncounterOutcome{Status: "rejected"}
	}
	// The local receipt can outlive a correction to the remote patient or visit.
	// Check the original Encounter before sending its first diagnosis fields.
	resp, err := c.encounterRequest(ctx, token, in.ExternalEncounterID, http.MethodGet, nil, "")
	if err != nil {
		return EncounterOutcome{Status: "rejected"}
	}
	defer resp.Body.Close()
	var visit encounterResource
	if resp.StatusCode != http.StatusOK || !readEncounterJSON(resp.Body, &visit) {
		return EncounterOutcome{Status: "rejected"}
	}
	prior := reg.verify(visit)
	if prior.Status != "accepted" || prior.ExternalID != strings.ToLower(in.ExternalEncounterID) {
		return EncounterOutcome{Status: "rejected"}
	}
	return postPublication(ctx, c, token, conditionPath, in.clinicalRecord(), in.verifyCondition)
}

func (c *Client) ReconcileCondition(ctx context.Context, facilityID string, in ConditionInput) EncounterOutcome {
	if !c.CanReconcileCondition(facilityID, in) {
		return EncounterOutcome{Status: "unavailable"}
	}
	filters := url.Values{"subject": {in.Registration.PatientIHS}, "encounter": {in.ExternalEncounterID}}
	return c.reconcilePublication(ctx, conditionPath, filters, in.identifier(), func(data json.RawMessage) EncounterOutcome {
		var r conditionResource
		if json.Unmarshal(data, &r) != nil {
			return EncounterOutcome{Status: "needs_review"}
		}
		return in.verifyCondition(r)
	})
}
