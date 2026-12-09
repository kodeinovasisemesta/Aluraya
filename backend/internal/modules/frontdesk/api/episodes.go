package api

import "time"

type EpisodePatientContext struct {
	PatientID         string `json:"patient_id"`
	PatientVersion    int64  `json:"patient_version"`
	IdentityConfirmed bool   `json:"identity_confirmed"`
}
type EpisodeReference struct {
	ID                 string     `json:"id"`
	FacilityID         string     `json:"facility_id"`
	Kind               string     `json:"kind"`
	OriginalPatientID  string     `json:"original_patient_id"`
	CanonicalPatientID string     `json:"canonical_patient_id"`
	PatientVersion     int64      `json:"patient_version"`
	UnitID             string     `json:"unit_id"`
	ServiceClassID     *string    `json:"service_class_id"`
	DoctorStaffID      string     `json:"doctor_staff_id"`
	DoctorUserID       string     `json:"doctor_user_id"`
	ActionCode         string     `json:"action_code"`
	Status             string     `json:"status"`
	ClinicalOutcome    string     `json:"clinical_outcome"`
	Version            int64      `json:"version"`
	RegisteredAt       time.Time  `json:"registered_at"`
	OutcomeAt          *time.Time `json:"outcome_at"`
	PhysicalExitedAt   *time.Time `json:"physical_exited_at"`
}
type EpisodeLocationInput struct {
	EpisodePatientContext
	ExpectedVersion                                   int64
	UnitID, ServiceClassID, DoctorStaffID, ActionCode string
	EffectiveAt                                       time.Time
	Reason, EvidenceRef                               string
}
type EpisodeExitInput struct {
	EpisodePatientContext
	ExpectedVersion     int64
	EffectiveAt         time.Time
	Reason, EvidenceRef string
}
type EpisodeClinicalProofInput struct {
	EncounterID string
	EpisodePatientContext
	EncounterVersion    int64
	DocumentID, Purpose string
	OccurredAt          time.Time
}
type EpisodeClinicalReference struct {
	DocumentID         string    `json:"document_id"`
	SHA256             string    `json:"sha256"`
	Kind               string    `json:"kind"`
	Status             string    `json:"status"`
	OccurredAt         time.Time `json:"occurred_at"`
	ProtocolDocumentID string    `json:"protocol_document_id,omitempty"`
	ProtocolHash       string    `json:"protocol_hash,omitempty"`
	LevelCode          string    `json:"level_code,omitempty"`
	DestinationRef     string    `json:"destination_ref,omitempty"`
}
