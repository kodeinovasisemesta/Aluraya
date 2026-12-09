package emr

import (
	"encoding/json"
	"time"
)

type Prescription struct {
	Dose                   string `json:"dose"`
	DoseUnit               string `json:"dose_unit"`
	Route                  string `json:"route"`
	Frequency              string `json:"frequency"`
	Duration               string `json:"duration"`
	QuantityUnit           string `json:"quantity_unit"`
	AllergyReviewVersion   int64  `json:"allergy_review_version"`
	AllergyReviewConfirmed bool   `json:"allergy_review_confirmed"`
	AllergyReviewReason    string `json:"allergy_review_reason"`
}
type Order struct {
	ID                 string          `json:"id"`
	FacilityID         string          `json:"facility_id"`
	EncounterID        string          `json:"encounter_id"`
	OriginalPatientID  string          `json:"original_patient_id"`
	CanonicalPatientID string          `json:"canonical_patient_id"`
	PatientSnapshot    json.RawMessage `json:"patient_snapshot" gorm:"type:jsonb"`
	DoctorSnapshot     json.RawMessage `json:"doctor_snapshot" gorm:"type:jsonb"`
	Kind               string          `json:"kind"`
	Code               string          `json:"code"`
	Priority           string          `json:"priority"`
	Instructions       string          `json:"instructions"`
	Quantity           string          `json:"quantity" gorm:"type:numeric(20,4)"`
	RequestedAt        time.Time       `json:"requested_at"`
	ConsentID          *string         `json:"consent_id"`
	Prescription       *Prescription   `json:"prescription" gorm:"serializer:json;type:jsonb"`
	SourceSnapshot     json.RawMessage `json:"source_snapshot" gorm:"type:jsonb"`
	AllergySnapshot    json.RawMessage `json:"allergy_snapshot" gorm:"type:jsonb"`
	Status             string          `json:"status"`
	Version            int64           `json:"version"`
	CreatedBy          string          `json:"created_by"`
	UpdatedBy          string          `json:"updated_by"`
	SubmittedAt        *time.Time      `json:"submitted_at"`
	CancelledAt        *time.Time      `json:"cancelled_at"`
	CancelReason       string          `json:"cancel_reason"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

func (Order) TableName() string { return "emr.orders" }

type OrderInput struct {
	ContextInput
	IdempotencyKey string        `json:"idempotency_key"`
	Version        int64         `json:"version"`
	Kind           string        `json:"kind"`
	Code           string        `json:"code"`
	Priority       string        `json:"priority"`
	Instructions   string        `json:"instructions"`
	Quantity       string        `json:"quantity"`
	RequestedAt    time.Time     `json:"requested_at"`
	ConsentID      *string       `json:"consent_id"`
	Prescription   *Prescription `json:"prescription"`
}
type OrderMutation struct {
	ContextInput
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
	Reason         string `json:"reason"`
}
type OrderHistory struct {
	ID         string          `json:"id"`
	FacilityID string          `json:"-"`
	OrderID    string          `json:"order_id"`
	Version    int64           `json:"version"`
	Snapshot   json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	Action     string          `json:"action"`
	ActorID    string          `json:"actor_id"`
	OccurredAt time.Time       `json:"occurred_at"`
}

func (OrderHistory) TableName() string { return "emr.order_history" }

type OrderCorrection struct {
	ID           string    `json:"id"`
	FacilityID   string    `json:"facility_id"`
	EncounterID  string    `json:"encounter_id"`
	OrderID      string    `json:"order_id"`
	OrderVersion int64     `json:"order_version"`
	Reason       string    `json:"reason"`
	Status       string    `json:"status"`
	CreatedBy    string    `json:"created_by"`
	CreatedAt    time.Time `json:"created_at"`
}

func (OrderCorrection) TableName() string { return "emr.order_corrections" }

type Task struct {
	ID             string    `json:"id"`
	FacilityID     string    `json:"facility_id"`
	EncounterID    string    `json:"encounter_id"`
	OrderID        string    `json:"order_id"`
	Kind           string    `json:"kind"`
	Status         string    `json:"status"`
	SourceDomain   string    `json:"source_domain"`
	SourceKey      string    `json:"source_key"`
	SourceRevision int64     `json:"source_revision"`
	Version        int64     `json:"version"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (Task) TableName() string { return "emr.order_tasks" }

type taskReceipt struct {
	FacilityID, SourceDomain, SourceKey, PayloadHash string
	SourceRevision                                   int64
	Result                                           json.RawMessage `gorm:"type:jsonb"`
	CreatedAt                                        time.Time
}

func (taskReceipt) TableName() string { return "emr.task_receipts" }

type CriticalResult struct {
	ID             string     `json:"id"`
	FacilityID     string     `json:"facility_id"`
	EncounterID    string     `json:"encounter_id"`
	OrderID        string     `json:"order_id"`
	SourceDomain   string     `json:"source_domain"`
	SourceKey      string     `json:"source_key"`
	SourceRevision int64      `json:"source_revision"`
	PayloadHash    string     `json:"-"`
	Summary        string     `json:"summary"`
	OccurredAt     time.Time  `json:"occurred_at"`
	ReceivedAt     time.Time  `json:"received_at"`
	Status         string     `json:"status"`
	AcknowledgedAt *time.Time `json:"acknowledged_at"`
	AcknowledgedBy *string    `json:"acknowledged_by"`
	EscalatedAt    *time.Time `json:"escalated_at"`
	EscalatedBy    *string    `json:"escalated_by"`
	Version        int64      `json:"version"`
	CreatedAt      time.Time  `json:"created_at"`
}

func (CriticalResult) TableName() string { return "emr.critical_results" }

type CriticalHistory struct {
	ID         string    `json:"id"`
	FacilityID string    `json:"-"`
	CriticalID string    `json:"critical_id"`
	Action     string    `json:"action"`
	Reason     string    `json:"reason"`
	ActorID    string    `json:"actor_id"`
	OccurredAt time.Time `json:"occurred_at"`
}

func (CriticalHistory) TableName() string { return "emr.critical_history" }
