package frontdesk

import (
	"encoding/json"
	"time"
)

type Referral struct {
	Kind      string `json:"kind"`
	Reference string `json:"reference"`
	Source    string `json:"source"`
}
type Verification struct {
	Status        string    `json:"status"`
	Source        string    `json:"source"`
	Reference     string    `json:"reference"`
	Reason        string    `json:"reason"`
	CheckedAt     time.Time `json:"checked_at"`
	AdapterStatus string    `json:"adapter_status"`
}
type VerificationInput struct {
	Status    string `json:"status"`
	Source    string `json:"source"`
	Reference string `json:"reference"`
	Reason    string `json:"reason"`
}

type Booking struct {
	ID                 string          `json:"id"`
	FacilityID         string          `json:"facility_id"`
	ScheduleID         string          `json:"schedule_id"`
	OriginalPatientID  string          `json:"original_patient_id"`
	CanonicalPatientID string          `json:"canonical_patient_id"`
	UnitID             string          `json:"unit_id"`
	DoctorStaffID      string          `json:"doctor_staff_id"`
	ServiceDate        string          `json:"service_date" gorm:"type:text"`
	PatientSnapshot    json.RawMessage `json:"patient_snapshot" gorm:"type:jsonb"`
	ScheduleSnapshot   json.RawMessage `json:"schedule_snapshot" gorm:"type:jsonb"`
	CoverageSnapshot   json.RawMessage `json:"coverage_snapshot" gorm:"type:jsonb"`
	GuarantorID        string          `json:"guarantor_id"`
	ContractID         string          `json:"contract_id"`
	ServiceClassID     string          `json:"service_class_id"`
	Referral           Referral        `json:"referral" gorm:"serializer:json;type:jsonb"`
	Verification       Verification    `json:"verification" gorm:"serializer:json;type:jsonb"`
	Priority           string          `json:"priority"`
	PriorityReason     string          `json:"priority_reason"`
	Status             string          `json:"status"`
	ImpactReason       string          `json:"impact_reason"`
	Version            int64           `json:"version"`
	EncounterID        *string         `json:"encounter_id"`
	ArrivedAt          *time.Time      `json:"arrived_at"`
	ArrivedBy          *string         `json:"arrived_by"`
	CreatedBy          string          `json:"created_by"`
	UpdatedBy          string          `json:"updated_by"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

func (Booking) TableName() string { return "frontdesk.bookings" }

type BookingHistory struct {
	ID         string          `json:"id"`
	FacilityID string          `json:"-"`
	BookingID  string          `json:"booking_id"`
	Version    int64           `json:"version"`
	Snapshot   json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	Action     string          `json:"action"`
	ActorID    string          `json:"actor_id"`
	OccurredAt time.Time       `json:"occurred_at"`
}

func (BookingHistory) TableName() string { return "frontdesk.booking_revisions" }

type Encounter struct {
	ID                   string          `json:"id"`
	EncounterKind        string          `json:"encounter_kind" gorm:"default:outpatient"`
	FacilityID           string          `json:"facility_id"`
	BookingID            string          `json:"booking_id"`
	ScheduleID           string          `json:"schedule_id"`
	OriginalPatientID    string          `json:"original_patient_id"`
	CanonicalPatientID   string          `json:"canonical_patient_id"`
	UnitID               string          `json:"unit_id"`
	DoctorStaffID        string          `json:"doctor_staff_id"`
	ServiceDate          string          `json:"service_date" gorm:"type:text"`
	PatientSnapshot      json.RawMessage `json:"patient_snapshot" gorm:"type:jsonb"`
	ScheduleSnapshot     json.RawMessage `json:"schedule_snapshot" gorm:"type:jsonb"`
	CoverageSnapshot     json.RawMessage `json:"coverage_snapshot" gorm:"type:jsonb"`
	Referral             Referral        `json:"referral" gorm:"serializer:json;type:jsonb"`
	Verification         Verification    `json:"verification" gorm:"serializer:json;type:jsonb"`
	AdministrativeStatus string          `json:"administrative_status"`
	ClinicalStatus       string          `json:"clinical_status"`
	FinancialStatus      string          `json:"financial_status"`
	AdministrativeReason string          `json:"administrative_reason"`
	Version              int64           `json:"version"`
	RegisteredBy         string          `json:"registered_by"`
	UpdatedBy            string          `json:"updated_by"`
	RegisteredAt         time.Time       `json:"registered_at"`
	UpdatedAt            time.Time       `json:"updated_at"`
}

func (Encounter) TableName() string { return "frontdesk.encounters" }

type QueueTicket struct {
	ID          string     `json:"id"`
	FacilityID  string     `json:"facility_id"`
	EncounterID string     `json:"encounter_id"`
	UnitID      string     `json:"unit_id"`
	ScheduleID  string     `json:"schedule_id"`
	ServiceDate string     `json:"service_date" gorm:"type:text"`
	Stage       string     `json:"stage"`
	Number      string     `json:"number"`
	Sequence    int64      `json:"sequence"`
	Priority    string     `json:"priority"`
	Status      string     `json:"status"`
	Version     int64      `json:"version"`
	CreatedAt   time.Time  `json:"created_at"`
	CalledAt    *time.Time `json:"called_at"`
	StartedAt   *time.Time `json:"started_at"`
	SkippedAt   *time.Time `json:"skipped_at"`
	FinishedAt  *time.Time `json:"finished_at"`
	CancelledAt *time.Time `json:"cancelled_at"`
}

func (QueueTicket) TableName() string { return "frontdesk.queue_tickets" }

type QueueHistory struct {
	ID         string    `json:"id"`
	FacilityID string    `json:"-"`
	TicketID   string    `json:"ticket_id"`
	FromStatus string    `json:"from_status"`
	ToStatus   string    `json:"to_status"`
	Action     string    `json:"action"`
	Reason     string    `json:"reason"`
	ActorID    string    `json:"actor_id"`
	OccurredAt time.Time `json:"occurred_at"`
}

func (QueueHistory) TableName() string { return "frontdesk.queue_history" }

type VerificationHistory struct {
	ID           string       `json:"id"`
	FacilityID   string       `json:"-"`
	EncounterID  string       `json:"encounter_id"`
	Verification Verification `json:"verification" gorm:"serializer:json;type:jsonb"`
	ActorID      string       `json:"actor_id"`
	OccurredAt   time.Time    `json:"occurred_at"`
}

func (VerificationHistory) TableName() string { return "frontdesk.verification_history" }

type workflowRequest struct {
	FacilityID  string
	ActorID     string
	Operation   string
	RequestKey  string
	PayloadHash string
	Result      json.RawMessage `gorm:"type:jsonb"`
	HTTPStatus  int
	CreatedAt   time.Time
}

func (workflowRequest) TableName() string { return "frontdesk.requests" }

type BookingInput struct {
	IdempotencyKey         string            `json:"idempotency_key"`
	ScheduleID             string            `json:"schedule_id"`
	PatientID              string            `json:"patient_id"`
	ExpectedPatientVersion int64             `json:"expected_patient_version"`
	IdentityConfirmed      bool              `json:"identity_confirmed"`
	Referral               Referral          `json:"referral"`
	GuarantorID            string            `json:"guarantor_id"`
	ContractID             string            `json:"contract_id"`
	ServiceClassID         string            `json:"service_class_id"`
	Verification           VerificationInput `json:"verification"`
	Priority               string            `json:"priority"`
	PriorityReason         string            `json:"priority_reason"`
}
type MutationInput struct {
	Version        int64  `json:"version"`
	IdempotencyKey string `json:"idempotency_key"`
	Reason         string `json:"reason"`
}
type RescheduleInput struct {
	MutationInput
	TargetScheduleID       string `json:"target_schedule_id"`
	ExpectedPatientVersion int64  `json:"expected_patient_version"`
	IdentityConfirmed      bool   `json:"identity_confirmed"`
}
type CheckinInput struct {
	Version                int64  `json:"version"`
	IdempotencyKey         string `json:"idempotency_key"`
	PatientID              string `json:"patient_id"`
	ExpectedPatientVersion int64  `json:"expected_patient_version"`
	IdentityConfirmed      bool   `json:"identity_confirmed"`
	// ChiefComplaint is optional at check-in (A4).
	ChiefComplaint *ComplaintInput `json:"chief_complaint,omitempty"`
}
