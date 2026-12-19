package care

import (
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"time"
)

type Ports struct {
	Encounters           frontdeskapi.Resolver
	MPIIdentitySnapshots mpiapi.Snapshotter
	MPIReferences        mpiapi.ReferenceRecorder
	AuthorizeNurse       func(context.Context, *gorm.DB, string, string, string, string, string, time.Time) (json.RawMessage, error)
	AuthorizeDoctor      func(context.Context, *gorm.DB, string, string, string, string, string, time.Time) (json.RawMessage, error)
	ListUnitEncounters   func(context.Context, *gorm.DB, string, string, int, int) ([]frontdeskapi.ClinicalWorklistItem, error)
	ListReferences       func(context.Context, *gorm.DB, string, string, int, int) ([]json.RawMessage, error)
	ResolveTemplate      func(context.Context, *gorm.DB, string, string) (json.RawMessage, error)
	SnapshotOrders       func(context.Context, *gorm.DB, string, string) (json.RawMessage, error)
	LookupCritical       func(context.Context, *gorm.DB, string, string) (json.RawMessage, error)
	ListCritical         func(context.Context, *gorm.DB, string, string, int, int) ([]json.RawMessage, error)
}
type Service struct {
	db         *gorm.DB
	ports      Ports
	procedures NursingProcedurePorts
	now        func() time.Time
}

func New(db *gorm.DB, ports Ports) *Service {
	return &Service{db: db, ports: ports, now: func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }}
}

type Action struct {
	IdempotencyKey    string `json:"idempotency_key"`
	Version           int64  `json:"version"`
	Reason            string `json:"reason"`
	EvidenceRef       string `json:"evidence_ref"`
	PatientID         string `json:"patient_id"`
	PatientVersion    int64  `json:"patient_version"`
	EncounterVersion  int64  `json:"encounter_version"`
	IdentityConfirmed bool   `json:"identity_confirmed"`
}
type Assignment struct {
	ID                    string          `json:"id"`
	FacilityID            string          `json:"-"`
	UserID                string          `json:"user_id"`
	StaffID               string          `json:"staff_id"`
	UnitID                string          `json:"unit_id"`
	ActionCode            string          `json:"action_code"`
	ShiftStart            time.Time       `json:"shift_start"`
	ShiftEnd              time.Time       `json:"shift_end"`
	Status                string          `json:"status"`
	Version               int64           `json:"version"`
	QualificationSnapshot json.RawMessage `json:"qualification_snapshot" gorm:"type:jsonb"`
	CreatedBy             string          `json:"created_by"`
	CreatedAt             time.Time       `json:"created_at"`
	UpdatedBy             string          `json:"updated_by"`
	UpdatedAt             time.Time       `json:"updated_at"`
}

func (Assignment) TableName() string { return "care.assignments" }

type AssignmentInput struct {
	Action
	UserID     string    `json:"user_id"`
	StaffID    string    `json:"staff_id"`
	UnitID     string    `json:"unit_id"`
	ActionCode string    `json:"action_code"`
	ShiftStart time.Time `json:"shift_start"`
	ShiftEnd   time.Time `json:"shift_end"`
}
type Note struct {
	Assessment        *NursingAssessment `json:"assessment,omitempty" gorm:"serializer:json;type:jsonb"`
	Triage            *NurseTriage       `json:"triage,omitempty" gorm:"serializer:json;type:jsonb"`
	Screening         *NoteScreening     `json:"screening,omitempty" gorm:"serializer:json;type:jsonb"`
	ID                string             `json:"id"`
	FacilityID        string             `json:"-"`
	EncounterID       string             `json:"encounter_id"`
	OriginalPatientID string             `json:"original_patient_id"`
	UnitID            string             `json:"unit_id"`
	Kind              string             `json:"kind"`
	Title             string             `json:"title"`
	Text              string             `json:"text"`
	Status            string             `json:"status"`
	Version           int64              `json:"version"`
	EventAt           time.Time          `json:"event_at"`
	LateReason        string             `json:"late_reason"`
	AuthorID          string             `json:"author_id"`
	AuthorStaffID     string             `json:"author_staff_id"`
	ContextSnapshot   json.RawMessage    `json:"context_snapshot" gorm:"type:jsonb"`
	SHA256            string             `json:"sha256"`
	FinalizedAt       *time.Time         `json:"finalized_at"`
	CreatedAt         time.Time          `json:"created_at"`
}

func (Note) TableName() string { return "care.notes" }

type NoteInput struct {
	Assessment *NursingAssessment `json:"assessment,omitempty"`
	Triage     *NurseTriage       `json:"triage,omitempty"`
	Screening  *NoteScreening     `json:"screening,omitempty"`
	Action
	Kind       string    `json:"kind"`
	Title      string    `json:"title"`
	Text       string    `json:"text"`
	EventAt    time.Time `json:"event_at"`
	LateReason string    `json:"late_reason"`
}
type Addendum struct {
	ID         string    `json:"id"`
	FacilityID string    `json:"-"`
	NoteID     string    `json:"note_id"`
	Text       string    `json:"text"`
	EventAt    time.Time `json:"event_at"`
	LateReason string    `json:"late_reason"`
	SHA256     string    `json:"sha256"`
	ActorID    string    `json:"actor_id"`
	CreatedAt  time.Time `json:"created_at"`
}

func (Addendum) TableName() string { return "care.note_addenda" }

type AddendumInput struct {
	Action
	Text       string    `json:"text"`
	EventAt    time.Time `json:"event_at"`
	LateReason string    `json:"late_reason"`
}
type Handover struct {
	ID                string          `json:"id"`
	FacilityID        string          `json:"-"`
	EncounterID       string          `json:"encounter_id"`
	OriginalPatientID string          `json:"original_patient_id"`
	SourceUnitID      string          `json:"source_unit_id"`
	TargetUnitID      string          `json:"target_unit_id"`
	TargetUserID      string          `json:"target_user_id"`
	TargetStaffID     string          `json:"target_staff_id"`
	TargetActionCode  string          `json:"target_action_code"`
	Summary           string          `json:"summary"`
	ActiveOrdersText  string          `json:"active_orders_text"`
	SourceSnapshot    json.RawMessage `json:"source_snapshot" gorm:"type:jsonb"`
	Status            string          `json:"status"`
	Version           int64           `json:"version"`
	EventAt           time.Time       `json:"event_at"`
	SentBy            string          `json:"sent_by"`
	SentAt            time.Time       `json:"sent_at"`
	AcknowledgedBy    *string         `json:"acknowledged_by"`
	AcknowledgedAt    *time.Time      `json:"acknowledged_at"`
}

func (Handover) TableName() string { return "care.handovers" }

type HandoverInput struct {
	Action
	TargetUserID     string    `json:"target_user_id"`
	TargetStaffID    string    `json:"target_staff_id"`
	TargetUnitID     string    `json:"target_unit_id"`
	TargetActionCode string    `json:"target_action_code"`
	Summary          string    `json:"summary"`
	ActiveOrdersText string    `json:"active_orders_text"`
	EventAt          time.Time `json:"event_at"`
}
type EventInput struct {
	Action
	EventAt time.Time `json:"event_at"`
}
type Plan struct {
	ID                string          `json:"id"`
	FacilityID        string          `json:"-"`
	EncounterID       string          `json:"encounter_id"`
	OriginalPatientID string          `json:"original_patient_id"`
	Title             string          `json:"title"`
	TemplateID        string          `json:"template_id"`
	TemplateHash      string          `json:"template_hash"`
	TemplateSnapshot  json.RawMessage `json:"template_snapshot" gorm:"type:jsonb"`
	Status            string          `json:"status"`
	Version           int64           `json:"version"`
	CreatedBy         string          `json:"created_by"`
	CreatedAt         time.Time       `json:"created_at"`
}

func (Plan) TableName() string { return "care.plans" }

type PlanInput struct {
	Action
	TemplateID   string `json:"template_id"`
	TemplateHash string `json:"template_hash"`
	Title        string `json:"title"`
}
type Task struct {
	ID          string    `json:"id"`
	FacilityID  string    `json:"-"`
	PlanID      string    `json:"plan_id"`
	EncounterID string    `json:"encounter_id"`
	Code        string    `json:"code"`
	Title       string    `json:"title"`
	Target      string    `json:"target"`
	Status      string    `json:"status"`
	Version     int64     `json:"version"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (Task) TableName() string { return "care.tasks" }

type TaskRecord struct {
	ID             string    `json:"id"`
	FacilityID     string    `json:"-"`
	TaskID         *string   `json:"task_id"`
	PlanID         string    `json:"plan_id"`
	Status         string    `json:"status"`
	Text           string    `json:"text"`
	EvidenceNoteID *string   `json:"evidence_note_id"`
	EventAt        time.Time `json:"event_at"`
	ActorID        string    `json:"actor_id"`
	CreatedAt      time.Time `json:"created_at"`
}

func (TaskRecord) TableName() string { return "care.task_records" }

type TaskInput struct {
	Action
	Status         string    `json:"status"`
	Text           string    `json:"text"`
	EvidenceNoteID *string   `json:"evidence_note_id"`
	EventAt        time.Time `json:"event_at"`
}
type EvaluationInput struct {
	Action
	Complete       bool      `json:"complete"`
	Text           string    `json:"text"`
	EvidenceNoteID *string   `json:"evidence_note_id"`
	EventAt        time.Time `json:"event_at"`
}
type History struct {
	ID          string          `json:"id"`
	FacilityID  string          `json:"-"`
	ObjectType  string          `json:"object_type"`
	ObjectID    string          `json:"object_id"`
	Action      string          `json:"action"`
	Version     int64           `json:"version"`
	Snapshot    json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	Reason      string          `json:"reason"`
	EvidenceRef string          `json:"evidence_ref"`
	ActorID     string          `json:"actor_id"`
	CreatedAt   time.Time       `json:"created_at"`
}

func (History) TableName() string { return "care.history" }

type request struct {
	FacilityID  string
	ActorID     string
	Operation   string
	RequestKey  string
	PayloadHash string
	Result      json.RawMessage `gorm:"type:jsonb"`
	CreatedAt   time.Time
}

func (request) TableName() string { return "care.requests" }

type CriticalRecord struct {
	ID             string          `json:"id"`
	FacilityID     string          `json:"-"`
	EncounterID    string          `json:"encounter_id"`
	SourceID       string          `json:"source_id"`
	SourceVersion  int64           `json:"source_version"`
	Action         string          `json:"action"`
	Text           string          `json:"text"`
	SourceSnapshot json.RawMessage `json:"source_snapshot" gorm:"type:jsonb"`
	EventAt        time.Time       `json:"event_at"`
	ActorID        string          `json:"actor_id"`
	CreatedAt      time.Time       `json:"created_at"`
}

func (CriticalRecord) TableName() string { return "care.critical_records" }

type CriticalInput struct {
	Action
	SourceID      string    `json:"source_id"`
	SourceVersion int64     `json:"source_version"`
	ActionCode    string    `json:"action"`
	Text          string    `json:"text"`
	EventAt       time.Time `json:"event_at"`
}
