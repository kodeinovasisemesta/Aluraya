package emr

import (
	"encoding/json"
	"time"
)

type Diagnosis struct {
	Code     string          `json:"code"`
	Role     string          `json:"role"`
	Snapshot json.RawMessage `json:"snapshot,omitempty"`
}
type Vital struct {
	Code       string    `json:"code"`
	Value      string    `json:"value"`
	Unit       string    `json:"unit"`
	OccurredAt time.Time `json:"occurred_at"`
}
type Content struct {
	Assessment    string            `json:"assessment"`
	Subjective    string            `json:"subjective"`
	Objective     string            `json:"objective"`
	Plan          string            `json:"plan"`
	Summary       string            `json:"summary"`
	Instructions  string            `json:"instructions"`
	Text          string            `json:"text"`
	Diagnoses     []Diagnosis       `json:"diagnoses"`
	Vitals        []Vital           `json:"vitals"`
	Triage        *TriageAssessment `json:"triage,omitempty"`
	Outcome       *EpisodeOutcome   `json:"outcome,omitempty"`
	Visit         *VisitDetail      `json:"visit,omitempty"`
	DischargePlan *DischargePlan    `json:"discharge_plan,omitempty"`
}
type Document struct {
	ID                 string          `json:"id"`
	FacilityID         string          `json:"facility_id"`
	EncounterID        string          `json:"encounter_id"`
	OriginalPatientID  string          `json:"original_patient_id"`
	CanonicalPatientID string          `json:"canonical_patient_id"`
	Kind               string          `json:"kind"`
	Title              string          `json:"title"`
	Content            Content         `json:"content" gorm:"serializer:json;type:jsonb"`
	OccurredAt         time.Time       `json:"occurred_at"`
	Status             string          `json:"status"`
	Version            int64           `json:"version"`
	AuthorID           string          `json:"author_id"`
	AuthorSnapshot     json.RawMessage `json:"author_snapshot" gorm:"type:jsonb"`
	PatientSnapshot    json.RawMessage `json:"patient_snapshot" gorm:"type:jsonb"`
	ContextSnapshot    json.RawMessage `json:"context_snapshot" gorm:"type:jsonb"`
	AddendumOfID       *string         `json:"addendum_of_id"`
	AddendumReason     string          `json:"addendum_reason"`
	FinalizedAt        *time.Time      `json:"finalized_at"`
	FinalizedBy        *string         `json:"finalized_by"`
	SHA256             string          `json:"sha256"`
	Attestation        json.RawMessage `json:"attestation" gorm:"type:jsonb"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

func (Document) TableName() string { return "emr.documents" }

type DocumentInput struct {
	ContextInput
	IdempotencyKey string    `json:"idempotency_key"`
	Version        int64     `json:"version"`
	Kind           string    `json:"kind"`
	Title          string    `json:"title"`
	OccurredAt     time.Time `json:"occurred_at"`
	Content        Content   `json:"content"`
}
type ActionInput struct {
	ContextInput
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
	Reason         string `json:"reason"`
}
type DocumentHistory struct {
	ID         string          `json:"id"`
	FacilityID string          `json:"-"`
	DocumentID string          `json:"document_id"`
	Version    int64           `json:"version"`
	Snapshot   json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	Action     string          `json:"action"`
	ActorID    string          `json:"actor_id"`
	OccurredAt time.Time       `json:"occurred_at"`
}

func (DocumentHistory) TableName() string { return "emr.document_history" }

type Allergy struct {
	DrugCode      string `json:"drug_code"`
	Substance     string `json:"substance"`
	Manifestation string `json:"manifestation"`
	Severity      string `json:"severity"`
}
type ProblemEntry struct {
	Code     string          `json:"code"`
	Name     string          `json:"name"`
	Status   string          `json:"status"`
	Snapshot json.RawMessage `json:"snapshot,omitempty"`
}
type SafetyReview struct {
	ID                 string         `json:"id"`
	FacilityID         string         `json:"facility_id"`
	EncounterID        string         `json:"encounter_id"`
	OriginalPatientID  string         `json:"original_patient_id"`
	CanonicalPatientID string         `json:"canonical_patient_id"`
	AllergyStatus      string         `json:"allergy_status"`
	Allergies          []Allergy      `json:"allergies" gorm:"serializer:json;type:jsonb"`
	Problems           []ProblemEntry `json:"problems" gorm:"serializer:json;type:jsonb"`
	Source             string         `json:"source"`
	ReviewedAt         time.Time      `json:"reviewed_at"`
	Version            int64          `json:"version"`
	AuthorID           string         `json:"author_id"`
	UpdatedAt          time.Time      `json:"updated_at"`
}

func (SafetyReview) TableName() string { return "emr.safety_reviews" }

type SafetyInput struct {
	ContextInput
	IdempotencyKey string         `json:"idempotency_key"`
	Version        int64          `json:"version"`
	AllergyStatus  string         `json:"allergy_status"`
	Allergies      []Allergy      `json:"allergies"`
	Problems       []ProblemEntry `json:"problems"`
	Source         string         `json:"source"`
	ReviewedAt     time.Time      `json:"reviewed_at"`
}
type SafetyHistory struct {
	ID         string
	FacilityID string
	ReviewID   string
	Version    int64
	Snapshot   json.RawMessage `gorm:"type:jsonb"`
	ActorID    string
	OccurredAt time.Time
}

func (SafetyHistory) TableName() string { return "emr.safety_history" }

type Consent struct {
	ID                 string          `json:"id"`
	FacilityID         string          `json:"facility_id"`
	EncounterID        string          `json:"encounter_id"`
	OriginalPatientID  string          `json:"original_patient_id"`
	CanonicalPatientID string          `json:"canonical_patient_id"`
	ActionCode         string          `json:"action_code"`
	TemplateID         string          `json:"template_id"`
	TemplateSnapshot   json.RawMessage `json:"template_snapshot" gorm:"type:jsonb"`
	PatientSnapshot    json.RawMessage `json:"patient_snapshot" gorm:"type:jsonb"`
	Status             string          `json:"status"`
	SignatoryType      string          `json:"signatory_type"`
	SignatoryName      string          `json:"signatory_name"`
	Relationship       string          `json:"relationship"`
	AuthoritySource    string          `json:"authority_source"`
	AuthorityReference string          `json:"authority_reference"`
	EvidenceReference  string          `json:"evidence_reference"`
	DecisionAt         time.Time       `json:"decision_at"`
	RecordedBy         string          `json:"recorded_by"`
	Version            int64           `json:"version"`
	RevokedAt          *time.Time      `json:"revoked_at"`
	RevokedBy          *string         `json:"revoked_by"`
	RevokeReason       string          `json:"revoke_reason"`
	CreatedAt          time.Time       `json:"created_at"`
}

func (Consent) TableName() string { return "emr.consents" }
