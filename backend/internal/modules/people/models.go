// Package people owns staff, assignment, credential and clinical privilege records.
// It does not establish patient care-team relationships or provide medical advice.
package people

import "time"

type Staff struct {
	ID           string    `json:"id"`
	FacilityID   string    `json:"facility_id"`
	EmployeeCode string    `json:"employee_code"`
	Name         string    `json:"name"`
	Profession   string    `json:"profession"`
	UserID       *string   `json:"user_id"`
	Active       bool      `json:"active"`
	Version      int64     `json:"version"`
	CreatedBy    string    `json:"created_by"`
	UpdatedBy    string    `json:"updated_by"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (Staff) TableName() string { return "people.staff" }

type Assignment struct {
	ID             string     `json:"id"`
	FacilityID     string     `json:"facility_id"`
	StaffID        string     `json:"staff_id"`
	UnitID         string     `json:"unit_id"`
	EffectiveFrom  time.Time  `json:"effective_from"`
	EffectiveUntil *time.Time `json:"effective_until"`
	Active         bool       `json:"active"`
	Version        int64      `json:"version"`
	CreatedBy      string     `json:"created_by"`
	UpdatedBy      string     `json:"updated_by"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func (Assignment) TableName() string { return "people.assignments" }

type Review struct {
	ID           string     `json:"id"`
	FacilityID   string     `json:"facility_id"`
	StaffID      string     `json:"staff_id"`
	Status       string     `json:"status"`
	SupersedesID *string    `json:"supersedes_id"`
	Version      int64      `json:"version"`
	CreatedBy    string     `json:"created_by"`
	PreparedBy   string     `json:"prepared_by"`
	SubmittedBy  *string    `json:"submitted_by"`
	ReviewedBy   *string    `json:"reviewed_by"`
	ReviewedAt   *time.Time `json:"reviewed_at"`
	RevokedBy    *string    `json:"revoked_by"`
	RevokedAt    *time.Time `json:"revoked_at"`
	ReviewNote   string     `json:"review_note"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}
type Credential struct {
	Review
	DocumentType string    `json:"document_type"`
	Number       string    `json:"number"`
	Issuer       string    `json:"issuer"`
	ValidFrom    time.Time `json:"valid_from"`
	ValidUntil   time.Time `json:"valid_until"`
}

func (Credential) TableName() string { return "people.credentials" }

type Privilege struct {
	Review
	CredentialID   string    `json:"credential_id"`
	UnitID         string    `json:"unit_id"`
	ActionCode     string    `json:"action_code"`
	EffectiveFrom  time.Time `json:"effective_from"`
	EffectiveUntil time.Time `json:"effective_until"`
}

func (Privilege) TableName() string { return "people.privileges" }
