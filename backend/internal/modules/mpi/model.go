// Package mpi owns patient identity. A family link or identity record never
// establishes consent, a care relationship or portal authorization.
package mpi

import (
	"encoding/json"
	"time"
)

type Patient struct {
	ID                 string          `json:"id"`
	FacilityID         string          `json:"facility_id"`
	MRN                string          `json:"mrn"`
	Name               string          `json:"name"`
	BirthDate          *string         `json:"birth_date" gorm:"type:date"`
	Sex                string          `json:"sex"`
	IdentityStatus     string          `json:"identity_status"`
	IdentityKind       string          `json:"identity_kind"`
	InfantOfPatientID  *string         `json:"infant_of_patient_id"`
	Phone              string          `json:"phone"`
	Email              string          `json:"email"`
	Address            string          `json:"address"`
	VerificationSource string          `json:"verification_source"`
	EvidenceNote       string          `json:"evidence_note"`
	VerifiedBy         *string         `json:"verified_by"`
	VerifiedAt         *time.Time      `json:"verified_at"`
	Status             string          `json:"status"`
	MergedInto         *string         `json:"merged_into"`
	Version            int64           `json:"version"`
	CreatedBy          string          `json:"created_by"`
	UpdatedBy          string          `json:"updated_by"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
	Identifiers        []Identifier    `json:"identifiers" gorm:"-"`
	RelatedPeople      []RelatedPerson `json:"related_people" gorm:"-"`
	MatchedAliases     []Alias         `json:"matched_aliases,omitempty" gorm:"-"`
}

func (Patient) TableName() string { return "mpi.patients" }

type Alias struct {
	ID  string `json:"id"`
	MRN string `json:"mrn"`
}
type Identifier struct {
	ID              string     `json:"id"`
	FacilityID      string     `json:"facility_id"`
	PatientID       string     `json:"patient_id"`
	System          string     `json:"system"`
	Value           string     `json:"value"`
	NormalizedValue string     `json:"-"`
	Active          bool       `json:"active"`
	VerifiedAt      *time.Time `json:"verified_at"`
	CreatedBy       string     `json:"created_by"`
	CreatedAt       time.Time  `json:"created_at"`
	RetiredAt       *time.Time `json:"retired_at"`
}

func (Identifier) TableName() string { return "mpi.identifiers" }

type RelatedPerson struct {
	ID                string     `json:"id"`
	FacilityID        string     `json:"facility_id"`
	PatientID         string     `json:"patient_id"`
	Name              string     `json:"name"`
	Relationship      string     `json:"relationship"`
	RelatedPatientID  *string    `json:"related_patient_id"`
	Phone             string     `json:"phone"`
	Email             string     `json:"email"`
	EvidenceType      string     `json:"evidence_type"`
	EvidenceReference string     `json:"evidence_reference"`
	ValidFrom         time.Time  `json:"valid_from"`
	ValidUntil        *time.Time `json:"valid_until"`
	Active            bool       `json:"active"`
	CreatedBy         string     `json:"created_by"`
	CreatedAt         time.Time  `json:"created_at"`
	RetiredAt         *time.Time `json:"retired_at"`
}

func (RelatedPerson) TableName() string { return "mpi.related_people" }

type Snapshot struct {
	ID         string          `json:"id"`
	FacilityID string          `json:"facility_id"`
	PatientID  string          `json:"patient_id"`
	Version    int64           `json:"version"`
	Payload    json.RawMessage `json:"payload" gorm:"type:jsonb"`
	Kind       string          `json:"kind"`
	Reason     string          `json:"reason"`
	ActorID    string          `json:"actor_id"`
	CreatedAt  time.Time       `json:"created_at"`
}

func (Snapshot) TableName() string { return "mpi.snapshots" }

type Correction struct {
	ID                 string          `json:"id"`
	FacilityID         string          `json:"facility_id"`
	PatientID          string          `json:"patient_id"`
	BaseVersion        int64           `json:"base_version"`
	Version            int64           `json:"version"`
	Status             string          `json:"status"`
	Reason             string          `json:"reason"`
	VerificationSource string          `json:"verification_source"`
	EvidenceNote       string          `json:"evidence_note"`
	Patch              json.RawMessage `json:"patch" gorm:"type:jsonb"`
	ProposedBy         string          `json:"proposed_by"`
	ReviewedBy         *string         `json:"reviewed_by"`
	ReviewNote         string          `json:"review_note"`
	CreatedAt          time.Time       `json:"created_at"`
	ReviewedAt         *time.Time      `json:"reviewed_at"`
}

func (Correction) TableName() string { return "mpi.corrections" }

type registration struct {
	ID          string
	FacilityID  string
	KeyHash     string
	PayloadHash string
	PatientID   string
	Response    json.RawMessage `gorm:"type:jsonb"`
	CreatedAt   time.Time
}

func (registration) TableName() string { return "mpi.registrations" }

type IdentifierInput struct {
	System string `json:"system"`
	Value  string `json:"value"`
}
type RelatedInput struct {
	Name              string     `json:"name"`
	Relationship      string     `json:"relationship"`
	RelatedPatientID  *string    `json:"related_patient_id"`
	Phone             string     `json:"phone"`
	Email             string     `json:"email"`
	EvidenceType      string     `json:"evidence_type"`
	EvidenceReference string     `json:"evidence_reference"`
	ValidFrom         *time.Time `json:"valid_from"`
	ValidUntil        *time.Time `json:"valid_until"`
}
type PatientInput struct {
	Name               string            `json:"name"`
	BirthDate          *string           `json:"birth_date"`
	Sex                string            `json:"sex"`
	IdentityStatus     string            `json:"identity_status"`
	IdentityKind       string            `json:"identity_kind"`
	InfantOfPatientID  *string           `json:"infant_of_patient_id"`
	Phone              string            `json:"phone"`
	Email              string            `json:"email"`
	Address            string            `json:"address"`
	VerificationSource string            `json:"verification_source"`
	EvidenceNote       string            `json:"evidence_note"`
	Identifiers        []IdentifierInput `json:"identifiers"`
	RelatedPeople      []RelatedInput    `json:"related_people"`
}
