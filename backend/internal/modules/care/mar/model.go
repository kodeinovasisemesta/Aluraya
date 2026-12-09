// Package mar owns medication administration records. It never treats a
// prescription or a pharmacy handover as evidence that medicine was given.
package mar

import (
	careapi "aluraya/backend/internal/modules/care/api"
	emrapi "aluraya/backend/internal/modules/emr/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	supplyapi "aluraya/backend/internal/modules/supply/api"
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"time"
)

// DispenseSource must be proved by the Pharmacy owner inside the caller's
// transaction. UsableQuantity is delivered output less patient returns. Dose,
// route and unit come from the pharmacist-reviewed effective prescription plan.
type DispenseSource struct {
	PreparationID  string          `json:"preparation_id"`
	CaseID         string          `json:"case_id"`
	OrderID        string          `json:"order_id"`
	EncounterID    string          `json:"encounter_id"`
	PatientID      string          `json:"patient_id"`
	DrugCode       string          `json:"drug_code"`
	Dose           string          `json:"dose"`
	DoseUnit       string          `json:"dose_unit"`
	Route          string          `json:"route"`
	QuantityUnit   string          `json:"quantity_unit"`
	UsableQuantity string          `json:"usable_quantity"`
	Version        int64           `json:"version"`
	HandedAt       time.Time       `json:"handed_at"`
	Snapshot       json.RawMessage `json:"snapshot"`
}
type Ports struct {
	ResolveContext           func(context.Context, *gorm.DB, identityapi.Principal, string) (careapi.Context, error)
	ValidateRoutineEncounter func(context.Context, *gorm.DB, string, string) error
	LookupPrescription       func(context.Context, *gorm.DB, string, string) (emrapi.PrescriptionOrder, error)
	LookupDispense           func(context.Context, *gorm.DB, string, string) (DispenseSource, error)
	ResolveTemplate          func(context.Context, *gorm.DB, string, string) (json.RawMessage, error)
	ResolveDrug              func(context.Context, *gorm.DB, string, string, time.Time) (json.RawMessage, error)
	AuthorizePharmacist      func(context.Context, *gorm.DB, string, string, string, string, string, time.Time) (json.RawMessage, error)
	LookupStock              func(context.Context, *gorm.DB, string, string, string) (supplyapi.DispensingStock, error)
	Inventory                supplyapi.Recorder
	MPIReferences            mpiapi.ReferenceRecorder
	ResolveReviewContext     func(context.Context, *gorm.DB, identityapi.Principal, string, string, string) (careapi.Context, error)
	ListPrescriptions        func(context.Context, *gorm.DB, string, string, int, int) ([]emrapi.PrescriptionOrder, error)
	ListDispenses            func(context.Context, *gorm.DB, string, string, int, int) ([]DispenseSource, error)
	ListTemplates            func(context.Context, *gorm.DB, string, int, int) ([]json.RawMessage, error)
}
type Service struct {
	db    *gorm.DB
	ports Ports
	now   func() time.Time
}

func New(db *gorm.DB, p Ports) *Service {
	return &Service{db: db, ports: p, now: func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }}
}

type Action struct {
	IdempotencyKey    string `json:"idempotency_key"`
	EncounterID       string `json:"encounter_id"`
	EncounterVersion  int64  `json:"encounter_version"`
	PatientID         string `json:"patient_id"`
	PatientVersion    int64  `json:"patient_version"`
	IdentityConfirmed bool   `json:"identity_confirmed"`
	Version           int64  `json:"version"`
	Reason            string `json:"reason"`
	EvidenceRef       string `json:"evidence_ref"`
}
type ScheduleInput struct {
	Action
	OrderID             string    `json:"order_id"`
	PrescriptionVersion int64     `json:"prescription_version"`
	InstructionVersion  int64     `json:"instruction_version"`
	PreparationID       string    `json:"preparation_id"`
	PreparationVersion  int64     `json:"preparation_version"`
	DrugCode            string    `json:"drug_code"`
	Dose                string    `json:"dose"`
	DoseUnit            string    `json:"dose_unit"`
	Route               string    `json:"route"`
	Quantity            string    `json:"quantity"`
	QuantityUnit        string    `json:"quantity_unit"`
	ScheduledAt         time.Time `json:"scheduled_at"`
	PolicyDocumentID    string    `json:"policy_document_id"`
	PolicyHash          string    `json:"policy_hash"`
}
type Schedule struct {
	ID                   string          `json:"id"`
	FacilityID           string          `json:"-"`
	EncounterID          string          `json:"encounter_id"`
	OriginalPatientID    string          `json:"original_patient_id"`
	OrderID              string          `json:"order_id"`
	PreparationID        string          `json:"preparation_id"`
	DrugCode             string          `json:"drug_code"`
	Dose                 string          `json:"dose"`
	DoseUnit             string          `json:"dose_unit"`
	Route                string          `json:"route"`
	Quantity             string          `json:"quantity"`
	QuantityUnit         string          `json:"quantity_unit"`
	ScheduledAt          time.Time       `json:"scheduled_at"`
	Status               string          `json:"status"`
	Version              int64           `json:"version"`
	PolicyDocumentID     string          `json:"policy_document_id"`
	PolicyHash           string          `json:"policy_hash"`
	DoubleCheckRequired  bool            `json:"double_check_required"`
	PrescriptionSnapshot json.RawMessage `json:"prescription_snapshot" gorm:"type:jsonb"`
	DispenseSnapshot     json.RawMessage `json:"dispense_snapshot" gorm:"type:jsonb"`
	PolicySnapshot       json.RawMessage `json:"policy_snapshot" gorm:"type:jsonb"`
	ContextSnapshot      json.RawMessage `json:"context_snapshot" gorm:"type:jsonb"`
	CreatedBy            string          `json:"created_by"`
	CreatedAt            time.Time       `json:"created_at"`
	UpdatedAt            time.Time       `json:"updated_at"`
}

func (Schedule) TableName() string { return "care.mar_schedules" }

type EventInput struct {
	Action
	SourceKey             string    `json:"source_key"`
	Status                string    `json:"status"`
	ActualAt              time.Time `json:"actual_at"`
	LateReason            string    `json:"late_reason"`
	PatientVerified       bool      `json:"patient_verified"`
	DrugVerified          bool      `json:"drug_verified"`
	InstructionVerified   bool      `json:"instruction_verified"`
	PolicyChecksConfirmed bool      `json:"policy_checks_confirmed"`
	VerificationID        string    `json:"verification_id"`
	Notes                 string    `json:"notes"`
}
type EmergencyInput struct {
	EventInput
	DrugCode                string `json:"drug_code"`
	Dose                    string `json:"dose"`
	DoseUnit                string `json:"dose_unit"`
	Route                   string `json:"route"`
	Quantity                string `json:"quantity"`
	QuantityUnit            string `json:"quantity_unit"`
	AvailableInstructionRef string `json:"available_instruction_ref"`
	PolicyDocumentID        string `json:"policy_document_id"`
	PolicyHash              string `json:"policy_hash"`
	StockKind               string `json:"stock_kind"`
	BatchID                 string `json:"batch_id"`
	LocationID              string `json:"location_id"`
	BaseQuantity            string `json:"base_quantity"`
	BalanceVersion          int64  `json:"balance_version"`
}
type Event struct {
	ID                      string          `json:"id"`
	FacilityID              string          `json:"-"`
	EncounterID             string          `json:"encounter_id"`
	OriginalPatientID       string          `json:"original_patient_id"`
	ScheduleID              *string         `json:"schedule_id"`
	SourceKey               string          `json:"source_key"`
	Kind                    string          `json:"kind"`
	Status                  string          `json:"status"`
	DrugCode                string          `json:"drug_code"`
	Dose                    string          `json:"dose"`
	DoseUnit                string          `json:"dose_unit"`
	Route                   string          `json:"route"`
	Quantity                string          `json:"quantity"`
	QuantityUnit            string          `json:"quantity_unit"`
	ActualAt                time.Time       `json:"actual_at"`
	RecordedAt              time.Time       `json:"recorded_at"`
	LateReason              string          `json:"late_reason"`
	Notes                   string          `json:"notes"`
	Reason                  string          `json:"reason"`
	EvidenceRef             string          `json:"evidence_ref"`
	PerformedBy             string          `json:"performed_by"`
	StaffID                 string          `json:"staff_id"`
	VerificationID          *string         `json:"verification_id"`
	StockKind               string          `json:"stock_kind"`
	MovementID              *string         `json:"movement_id"`
	AvailableInstructionRef string          `json:"available_instruction_ref"`
	SourceSnapshot          json.RawMessage `json:"source_snapshot" gorm:"type:jsonb"`
	ContextSnapshot         json.RawMessage `json:"context_snapshot" gorm:"type:jsonb"`
	SHA256                  string          `json:"sha256"`
}

func (Event) TableName() string { return "care.mar_events" }

type Verification struct {
	ID              string          `json:"id"`
	FacilityID      string          `json:"-"`
	ScheduleID      string          `json:"schedule_id"`
	ScheduleVersion int64           `json:"schedule_version"`
	SourceHash      string          `json:"source_hash"`
	VerifiedBy      string          `json:"verified_by"`
	StaffID         string          `json:"staff_id"`
	EvidenceRef     string          `json:"evidence_ref"`
	CreatedAt       time.Time       `json:"created_at"`
	Snapshot        json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
}

func (Verification) TableName() string { return "care.mar_verifications" }

type ReviewInput struct {
	Action
	Role              string `json:"role"`
	Decision          string `json:"decision"`
	OrderID           string `json:"order_id"`
	PharmacistStaffID string `json:"pharmacist_staff_id"`
	ActionCode        string `json:"action_code"`
}
type Review struct {
	ID             string          `json:"id"`
	FacilityID     string          `json:"-"`
	EventID        string          `json:"event_id"`
	Role           string          `json:"role"`
	Decision       string          `json:"decision"`
	OrderID        string          `json:"order_id"`
	Reason         string          `json:"reason"`
	EvidenceRef    string          `json:"evidence_ref"`
	ReviewedBy     string          `json:"reviewed_by"`
	CreatedAt      time.Time       `json:"created_at"`
	SourceSnapshot json.RawMessage `json:"source_snapshot" gorm:"type:jsonb"`
}

func (Review) TableName() string { return "care.mar_reviews" }

type AddendumInput struct {
	Action
	Text string `json:"text"`
}
type Addendum struct {
	ID           string    `json:"id"`
	FacilityID   string    `json:"-"`
	EventID      string    `json:"event_id"`
	Text         string    `json:"text"`
	Reason       string    `json:"reason"`
	EvidenceRef  string    `json:"evidence_ref"`
	CreatedBy    string    `json:"created_by"`
	CreatedAt    time.Time `json:"created_at"`
	OriginalHash string    `json:"original_hash"`
	SHA256       string    `json:"sha256"`
}

func (Addendum) TableName() string { return "care.mar_addenda" }

type StockInput struct {
	Action
	BatchID        string `json:"batch_id"`
	LocationID     string `json:"location_id"`
	BaseQuantity   string `json:"base_quantity"`
	BalanceVersion int64  `json:"balance_version"`
}
type StockReconciliation struct {
	ID             string          `json:"id"`
	FacilityID     string          `json:"-"`
	EventID        string          `json:"event_id"`
	MovementID     string          `json:"movement_id"`
	BatchID        string          `json:"batch_id"`
	LocationID     string          `json:"location_id"`
	BaseQuantity   string          `json:"base_quantity"`
	SourceSnapshot json.RawMessage `json:"source_snapshot" gorm:"type:jsonb"`
	CreatedBy      string          `json:"created_by"`
	CreatedAt      time.Time       `json:"created_at"`
}

func (StockReconciliation) TableName() string { return "care.mar_stock_reconciliations" }
