package frontdesk

import (
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"time"
)

type ADTEpisodeOwner interface {
	LookupEpisode(context.Context, *gorm.DB, string, string) (frontdeskapi.EpisodeReference, error)
	ValidateEpisodePatient(context.Context, *gorm.DB, string, string, frontdeskapi.EpisodePatientContext) (frontdeskapi.EpisodeReference, error)
	PlaceEpisode(context.Context, *gorm.DB, string, string, string, frontdeskapi.EpisodeLocationInput, string) (frontdeskapi.EpisodeReference, error)
	TransferEpisode(context.Context, *gorm.DB, string, string, string, frontdeskapi.EpisodeLocationInput, string) (frontdeskapi.EpisodeReference, error)
	ExitEpisode(context.Context, *gorm.DB, string, string, string, frontdeskapi.EpisodeExitInput, string) (frontdeskapi.EpisodeReference, error)
}
type ADTPorts struct {
	Episodes           ADTEpisodeOwner
	ResolveBed         func(context.Context, *gorm.DB, string, string) (frontdeskapi.ADTBedReference, error)
	ResolveClass       func(context.Context, *gorm.DB, string, string) (frontdeskapi.ADTClassReference, error)
	ListReferences     func(context.Context, *gorm.DB, string, string, int, int) ([]json.RawMessage, error)
	ListRoomTariffs    func(context.Context, *gorm.DB, string, string, time.Time, *string, string) ([]json.RawMessage, error)
	CaptureRoom        func(context.Context, *gorm.DB, string, string, frontdeskapi.ADTRoomChargeInput, string) (json.RawMessage, error)
	MPIResolver        mpiapi.Resolver
	MPIReferences      mpiapi.ReferenceRecorder
	MPIReferenceGroups mpiapi.ReferenceGroupResolver
}
type ADTService struct {
	db    *gorm.DB
	ports ADTPorts
	now   func() time.Time
}

func NewADT(db *gorm.DB, p ADTPorts) *ADTService {
	return &ADTService{db: db, ports: p, now: func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }}
}

type ADTBed struct {
	ID             string          `json:"id"`
	FacilityID     string          `json:"facility_id"`
	BedID          string          `json:"bed_id"`
	RoomID         string          `json:"room_id"`
	UnitID         string          `json:"unit_id"`
	ServiceClassID string          `json:"service_class_id"`
	BedSnapshot    json.RawMessage `json:"bed_snapshot" gorm:"type:jsonb"`
	ClassSnapshot  json.RawMessage `json:"class_snapshot" gorm:"type:jsonb"`
	State          string          `json:"state"`
	ReadyAt        *time.Time      `json:"ready_at"`
	Version        int64           `json:"version"`
	LastStateActor string          `json:"last_state_actor"`
	LastStateAt    time.Time       `json:"last_state_at"`
	CreatedBy      string          `json:"created_by"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

func (ADTBed) TableName() string { return "frontdesk.adt_beds" }

type ADTAdmission struct {
	ID                 string    `json:"id"`
	FacilityID         string    `json:"facility_id"`
	EpisodeID          string    `json:"episode_id"`
	OriginalPatientID  string    `json:"original_patient_id"`
	CanonicalPatientID string    `json:"canonical_patient_id"`
	UnitID             string    `json:"unit_id"`
	ServiceClassID     string    `json:"service_class_id"`
	Status             string    `json:"status"`
	Version            int64     `json:"version"`
	CreatedBy          string    `json:"created_by"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

func (ADTAdmission) TableName() string { return "frontdesk.adt_admissions" }

type ADTAllocation struct {
	ID                 string          `json:"id"`
	FacilityID         string          `json:"facility_id"`
	BedID              string          `json:"bed_id"`
	AdmissionID        string          `json:"admission_id"`
	EpisodeID          string          `json:"episode_id"`
	OriginalPatientID  string          `json:"original_patient_id"`
	CanonicalPatientID string          `json:"canonical_patient_id"`
	UnitID             string          `json:"unit_id"`
	RoomID             string          `json:"room_id"`
	ServiceClassID     string          `json:"service_class_id"`
	RoomCode           string          `json:"room_code"`
	BedSnapshot        json.RawMessage `json:"bed_snapshot" gorm:"type:jsonb"`
	ClassSnapshot      json.RawMessage `json:"class_snapshot" gorm:"type:jsonb"`
	Status             string          `json:"status"`
	ClaimStartAt       time.Time       `json:"claim_start_at"`
	ClaimEndAt         *time.Time      `json:"claim_end_at"`
	OccupiedAt         *time.Time      `json:"occupied_at"`
	ExitedAt           *time.Time      `json:"exited_at"`
	Version            int64           `json:"version"`
	CreatedBy          string          `json:"created_by"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
	EffectiveStatus    string          `json:"effective_status" gorm:"-"`
	ChargeID           *string         `json:"charge_id"`
	ChargeQuantity     *string         `json:"charge_quantity"`
	ChargeSnapshot     json.RawMessage `json:"charge_snapshot" gorm:"type:jsonb"`
}

func (ADTAllocation) TableName() string { return "frontdesk.adt_allocations" }

type ADTTransfer struct {
	ID                  string     `json:"id"`
	FacilityID          string     `json:"facility_id"`
	EpisodeID           string     `json:"episode_id"`
	SourceAllocationID  string     `json:"source_allocation_id"`
	TargetAllocationID  string     `json:"target_allocation_id"`
	TargetDoctorStaffID string     `json:"target_doctor_staff_id"`
	TargetActionCode    string     `json:"target_action_code"`
	Status              string     `json:"status"`
	Version             int64      `json:"version"`
	SentBy              string     `json:"sent_by"`
	ReceivedBy          *string    `json:"received_by"`
	EffectiveAt         *time.Time `json:"effective_at"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

func (ADTTransfer) TableName() string { return "frontdesk.adt_transfers" }

type ADTRoomPolicy struct {
	ID          string    `json:"id"`
	FacilityID  string    `json:"facility_id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Mode        string    `json:"mode"`
	Status      string    `json:"status"`
	Version     int64     `json:"version"`
	CreatedBy   string    `json:"created_by"`
	SubmittedBy *string   `json:"submitted_by"`
	ReviewedBy  *string   `json:"reviewed_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (ADTRoomPolicy) TableName() string { return "frontdesk.adt_room_policies" }

type ADTHistory struct {
	ID         string          `json:"id"`
	FacilityID string          `json:"-"`
	ObjectType string          `json:"object_type"`
	ObjectID   string          `json:"object_id"`
	Version    int64           `json:"version"`
	Action     string          `json:"action"`
	Snapshot   json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	ActorID    string          `json:"actor_id"`
	OccurredAt time.Time       `json:"occurred_at"`
}

func (ADTHistory) TableName() string { return "frontdesk.adt_history" }

type adtRequest struct {
	FacilityID, ActorID, Operation, RequestKey, PayloadHash string
	Result                                                  json.RawMessage `gorm:"type:jsonb"`
	CreatedAt                                               time.Time
}

func (adtRequest) TableName() string { return "frontdesk.adt_requests" }

type ADTAction struct {
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
	Reason         string `json:"reason"`
	EvidenceRef    string `json:"evidence_ref"`
}
type ADTContext struct {
	frontdeskapi.EpisodePatientContext
	EpisodeID      string `json:"episode_id"`
	EpisodeVersion int64  `json:"episode_version"`
}
type ADTBedInput struct {
	ADTAction
	BedID          string `json:"bed_id"`
	ServiceClassID string `json:"service_class_id"`
}
type ADTBedStatusInput struct {
	ADTAction
	Status      string    `json:"status"`
	EffectiveAt time.Time `json:"effective_at"`
}
type ADTAdmissionInput struct {
	ADTAction
	ADTContext
	UnitID         string `json:"unit_id"`
	ServiceClassID string `json:"service_class_id"`
}
type ADTPlacementInput struct {
	ADTAction
	ADTContext
	BedID       string    `json:"bed_id"`
	ExpiresAt   time.Time `json:"expires_at"`
	EffectiveAt time.Time `json:"effective_at"`
}
type ADTPatientAction struct {
	ADTAction
	ADTContext
	EffectiveAt time.Time `json:"effective_at"`
}
type ADTTransferInput struct {
	ADTAction
	ADTContext
	SourceAllocationID  string    `json:"source_allocation_id"`
	TargetBedID         string    `json:"target_bed_id"`
	ExpiresAt           time.Time `json:"expires_at"`
	TargetDoctorStaffID string    `json:"target_doctor_staff_id"`
	TargetActionCode    string    `json:"target_action_code"`
}
type ADTPolicyInput struct {
	ADTAction
	Code string `json:"code"`
	Name string `json:"name"`
	Mode string `json:"mode"`
}
type ADTChargeInput struct {
	ADTAction
	ADTContext
	PolicyID    string  `json:"policy_id"`
	TariffID    string  `json:"tariff_id"`
	ContractID  *string `json:"contract_id"`
	GuarantorID *string `json:"guarantor_id"`
}
