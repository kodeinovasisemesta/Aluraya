package diagnostics

import (
	"encoding/json"
	"time"
)

type Profile struct {
	ID                   string          `json:"id"`
	FacilityID           string          `json:"facility_id"`
	Code                 string          `json:"code"`
	Name                 string          `json:"name"`
	Kind                 string          `json:"kind"`
	ExaminationCode      string          `json:"examination_code"`
	UnitID               string          `json:"unit_id"`
	ValidationActionCode string          `json:"validation_action_code"`
	SpecimenType         string          `json:"specimen_type"`
	Method               string          `json:"method"`
	ResultUnit           string          `json:"result_unit"`
	ReferenceRange       string          `json:"reference_range"`
	Status               string          `json:"status"`
	Version              int64           `json:"version"`
	SourceSnapshot       json.RawMessage `json:"source_snapshot" gorm:"type:jsonb"`
	UnitSnapshot         json.RawMessage `json:"unit_snapshot" gorm:"type:jsonb"`
	ActionSnapshot       json.RawMessage `json:"action_snapshot" gorm:"type:jsonb"`
	CreatedBy            string          `json:"created_by"`
	ReviewedBy           *string         `json:"reviewed_by"`
	CreatedAt            time.Time       `json:"created_at"`
	UpdatedAt            time.Time       `json:"updated_at"`
}

func (Profile) TableName() string { return "diagnostics.profiles" }

type Case struct {
	ID                 string          `json:"id"`
	FacilityID         string          `json:"facility_id"`
	OrderID            string          `json:"order_id"`
	TaskID             string          `json:"task_id"`
	TaskVersion        int64           `json:"task_version"`
	TaskSourceRevision int64           `json:"task_source_revision"`
	Kind               string          `json:"kind"`
	Accession          string          `json:"accession"`
	Barcode            string          `json:"barcode"`
	ProfileID          string          `json:"profile_id"`
	ProfileSnapshot    json.RawMessage `json:"profile_snapshot" gorm:"type:jsonb"`
	OriginalPatientID  string          `json:"original_patient_id"`
	CanonicalPatientID string          `json:"canonical_patient_id"`
	PatientSnapshot    json.RawMessage `json:"patient_snapshot" gorm:"type:jsonb"`
	OrderSnapshot      json.RawMessage `json:"order_snapshot" gorm:"type:jsonb"`
	EncounterID        string          `json:"encounter_id"`
	EncounterVersion   int64           `json:"encounter_version"`
	Status             string          `json:"status"`
	Version            int64           `json:"version"`
	Blocked            bool            `json:"blocked"`
	BlockedBy          *string         `json:"blocked_by"`
	ChargeSnapshot     json.RawMessage `json:"charge_snapshot" gorm:"type:jsonb"`
	CreatedBy          string          `json:"created_by"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
	StartedAt          *time.Time      `json:"started_at"`
	PerformedAt        *time.Time      `json:"performed_at"`
	ReleasedAt         *time.Time      `json:"released_at"`
}

func (Case) TableName() string { return "diagnostics.cases" }

type Specimen struct {
	ID           string     `json:"id"`
	FacilityID   string     `json:"facility_id"`
	CaseID       string     `json:"case_id"`
	SpecimenType string     `json:"specimen_type"`
	Barcode      string     `json:"barcode"`
	Status       string     `json:"status"`
	Version      int64      `json:"version"`
	ReplacesID   *string    `json:"replaces_id"`
	EvidenceRef  string     `json:"evidence_ref"`
	CollectedAt  time.Time  `json:"collected_at"`
	ReceivedAt   *time.Time `json:"received_at"`
	RejectedAt   *time.Time `json:"rejected_at"`
	CreatedBy    string     `json:"created_by"`
	CreatedAt    time.Time  `json:"created_at"`
}

func (Specimen) TableName() string { return "diagnostics.specimens" }

type Study struct {
	EquipmentID       *string   `json:"equipment_id,omitempty"`
	EquipmentCode     string    `json:"equipment_code,omitempty" gorm:"-"`
	EquipmentLocation string    `json:"equipment_location,omitempty" gorm:"-"`
	EquipmentIssue    string    `json:"equipment_issue,omitempty" gorm:"-"`
	ID                string    `json:"id"`
	FacilityID        string    `json:"facility_id"`
	CaseID            string    `json:"case_id"`
	Modality          string    `json:"modality"`
	StartsAt          time.Time `json:"starts_at"`
	EndsAt            time.Time `json:"ends_at"`
	Status            string    `json:"status"`
	StudyInstanceUID  string    `json:"study_instance_uid"`
	ArchiveCode       string    `json:"archive_code"`
	EvidenceRef       string    `json:"evidence_ref"`
	Reason            string    `json:"reason"`
	Version           int64     `json:"version"`
	CreatedBy         string    `json:"created_by"`
	UpdatedAt         time.Time `json:"updated_at"`
}

func (Study) TableName() string { return "diagnostics.studies" }

type Result struct {
	ID                  string          `json:"id"`
	FacilityID          string          `json:"facility_id"`
	CaseID              string          `json:"case_id"`
	Revision            int64           `json:"revision"`
	Version             int64           `json:"version"`
	Status              string          `json:"status"`
	Content             json.RawMessage `json:"content" gorm:"type:jsonb"`
	AmendmentOfID       *string         `json:"amendment_of_id"`
	AmendmentReason     string          `json:"amendment_reason"`
	SHA256              string          `json:"sha256"`
	ValidatorSnapshot   json.RawMessage `json:"validator_snapshot" gorm:"type:jsonb"`
	CreatedBy           string          `json:"created_by"`
	TechnicalBy         *string         `json:"technical_by"`
	ReleasedBy          *string         `json:"released_by"`
	CreatedAt           time.Time       `json:"created_at"`
	UpdatedAt           time.Time       `json:"updated_at"`
	ValidatedAt         *time.Time      `json:"validated_at"`
	ReleasedAt          *time.Time      `json:"released_at"`
	PublicationSnapshot json.RawMessage `json:"publication_snapshot" gorm:"type:jsonb"`
	CriticalSnapshot    json.RawMessage `json:"critical_snapshot" gorm:"type:jsonb"`
}

func (Result) TableName() string { return "diagnostics.results" }

type ResultContent struct {
	Method          string    `json:"method"`
	Unit            string    `json:"unit"`
	ReferenceRange  string    `json:"reference_range"`
	Value           string    `json:"value"`
	Interpretation  string    `json:"interpretation"`
	Report          string    `json:"report"`
	Source          string    `json:"source"`
	ObservedAt      time.Time `json:"observed_at"`
	Critical        bool      `json:"critical"`
	CriticalSummary string    `json:"critical_summary"`
}
type Communication struct {
	ID           string    `json:"id"`
	FacilityID   string    `json:"facility_id"`
	CaseID       string    `json:"case_id"`
	ResultID     string    `json:"result_id"`
	Action       string    `json:"action"`
	ReceiverName string    `json:"receiver_name"`
	ReceiverRole string    `json:"receiver_role"`
	Channel      string    `json:"channel"`
	ReadBack     bool      `json:"read_back"`
	OccurredAt   time.Time `json:"occurred_at"`
	RecordedAt   time.Time `json:"recorded_at"`
	ActorID      string    `json:"actor_id"`
	Reason       string    `json:"reason"`
	EvidenceRef  string    `json:"evidence_ref"`
}

func (Communication) TableName() string { return "diagnostics.communications" }

type History struct {
	ID          string          `json:"id"`
	FacilityID  string          `json:"facility_id"`
	CaseID      *string         `json:"case_id"`
	ObjectType  string          `json:"object_type"`
	ObjectID    string          `json:"object_id"`
	Version     int64           `json:"version"`
	Action      string          `json:"action"`
	Snapshot    json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	ActorID     string          `json:"actor_id"`
	OccurredAt  time.Time       `json:"occurred_at"`
	Reason      string          `json:"reason"`
	EvidenceRef string          `json:"evidence_ref"`
}

func (History) TableName() string { return "diagnostics.history" }
