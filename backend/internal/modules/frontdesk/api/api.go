// Package api is the read boundary for administrative encounter references.
// It grants no clinical access, patient relationship, consent or privilege.
package api

import (
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"time"
)

type EncounterReference struct {
	// Internal selection hint for orders without a payer, contract or class.
	BaseTariffEligible   bool      `json:"-" gorm:"-"`
	ID                   string    `json:"id"`
	EncounterKind        string    `json:"encounter_kind"`
	FacilityID           string    `json:"facility_id"`
	BookingID            string    `json:"booking_id,omitempty"`
	OriginalPatientID    string    `json:"original_patient_id"`
	CanonicalPatientID   string    `json:"canonical_patient_id"`
	UnitID               string    `json:"unit_id"`
	DoctorStaffID        string    `json:"doctor_staff_id"`
	DoctorUserID         string    `json:"doctor_user_id"`
	ActionCode           string    `json:"action_code"`
	AdministrativeStatus string    `json:"administrative_status"`
	Version              int64     `json:"version"`
	RegisteredAt         time.Time `json:"registered_at"`
}

type Resolver interface {
	LookupEncounter(context.Context, *gorm.DB, string, string) (EncounterReference, error)
}

type ClinicalWorklistItem struct {
	EncounterReference
	PatientSnapshot  json.RawMessage `json:"patient_snapshot"`
	ScheduleSnapshot json.RawMessage `json:"schedule_snapshot"`
}

// Worklist limits candidate rows by the assigned snapshot account. A clinical
// consumer must re-authorize current staff/privilege before exposing each row.
type Worklist interface {
	ListDoctorEncounters(context.Context, *gorm.DB, string, string, int, int) ([]ClinicalWorklistItem, error)
}

// CareTeamMember is a doctor other than the responsible doctor who may open
// the episode record because of a consultation request (F3): "consultant"
// reads it, "co_care" reads and writes clinical notes.
type CareTeamMember struct {
	ConsultationID string          `json:"consultation_id"`
	StaffID        string          `json:"staff_id"`
	Role           string          `json:"role"`
	Snapshot       json.RawMessage `json:"snapshot"`
}
