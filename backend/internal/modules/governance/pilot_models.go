package governance

import (
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"time"
)

type PilotIntegrationFact struct {
	Code       string `json:"code"`
	Configured bool   `json:"configured"`
	Verified   bool   `json:"verified"`
	Status     string `json:"status"`
}
type PilotRuntimeFacts struct {
	Environment           string                 `json:"environment"`
	Ready                 bool                   `json:"ready"`
	SchemaVersion         int64                  `json:"schema_version"`
	RequiredSchemaVersion int64                  `json:"required_schema_version"`
	Integrations          []PilotIntegrationFact `json:"integrations"`
}
type PilotPorts struct {
	ValidateUnit func(context.Context, *gorm.DB, string, string) error
	RuntimeFacts func(context.Context, *gorm.DB, string) (PilotRuntimeFacts, error)
}
type PilotService struct {
	db    *gorm.DB
	ports PilotPorts
	now   func() time.Time
}

func NewPilot(db *gorm.DB, ports PilotPorts) *PilotService {
	return &PilotService{db: db, ports: ports, now: func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }}
}

type PilotCapability struct {
	Code                 string   `json:"code"`
	Status               string   `json:"status"`
	RequirementStatus    string   `json:"requirement_status"`
	RequirementIDs       []string `json:"requirement_ids"`
	AcceptanceCriteria   string   `json:"acceptance_criteria"`
	Reason               string   `json:"reason"`
	RequiredIntegrations []string `json:"required_integrations"`
}
type PilotRelease struct {
	ID                string            `json:"id"`
	FacilityID        string            `json:"facility_id"`
	LineageID         string            `json:"lineage_id"`
	ParentID          *string           `json:"parent_id"`
	Code              string            `json:"code"`
	Name              string            `json:"name"`
	UnitID            string            `json:"unit_id"`
	Purpose           string            `json:"purpose"`
	TargetEnvironment string            `json:"target_environment"`
	StartsAt          time.Time         `json:"starts_at"`
	EndsAt            time.Time         `json:"ends_at"`
	Capabilities      []PilotCapability `json:"capabilities" gorm:"serializer:json;type:jsonb"`
	SOPDocumentIDs    []string          `json:"sop_document_ids" gorm:"serializer:json;type:jsonb"`
	SupportContact    string            `json:"support_contact"`
	RollbackPlan      string            `json:"rollback_plan"`
	ScopeHash         string            `json:"scope_hash"`
	Status            string            `json:"status"`
	Revision          int64             `json:"revision"`
	Version           int64             `json:"version"`
	CreatedBy         string            `json:"created_by"`
	LastEditedBy      string            `json:"last_edited_by"`
	SubmittedBy       *string           `json:"submitted_by"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`
}

func (PilotRelease) TableName() string { return "governance.pilot_releases" }

type PilotAction struct {
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
	Reason         string `json:"reason"`
	EvidenceRef    string `json:"evidence_ref"`
}
type PilotReleaseInput struct {
	PilotAction
	Code              string            `json:"code"`
	Name              string            `json:"name"`
	UnitID            string            `json:"unit_id"`
	Purpose           string            `json:"purpose"`
	TargetEnvironment string            `json:"target_environment"`
	StartsAt          time.Time         `json:"starts_at"`
	EndsAt            time.Time         `json:"ends_at"`
	Capabilities      []PilotCapability `json:"capabilities"`
	SOPDocumentIDs    []string          `json:"sop_document_ids"`
	SupportContact    string            `json:"support_contact"`
	RollbackPlan      string            `json:"rollback_plan"`
}
type PilotEvidence struct {
	ID            string               `json:"id"`
	FacilityID    string               `json:"facility_id"`
	ReleaseID     string               `json:"release_id"`
	GateCode      string               `json:"gate_code"`
	Origin        string               `json:"origin"`
	Reference     string               `json:"reference"`
	ContentSHA256 string               `json:"content_sha256"`
	Summary       string               `json:"summary"`
	ObservedAt    time.Time            `json:"observed_at"`
	ExpiresAt     time.Time            `json:"expires_at"`
	ScopeHash     string               `json:"scope_hash"`
	CreatedBy     string               `json:"created_by"`
	CreatedAt     time.Time            `json:"created_at"`
	Review        *PilotEvidenceReview `json:"review,omitempty" gorm:"-"`
}

func (PilotEvidence) TableName() string { return "governance.pilot_evidence" }

type PilotEvidenceInput struct {
	PilotAction
	GateCode      string    `json:"gate_code"`
	Origin        string    `json:"origin"`
	Reference     string    `json:"reference"`
	ContentSHA256 string    `json:"content_sha256"`
	Summary       string    `json:"summary"`
	ObservedAt    time.Time `json:"observed_at"`
	ExpiresAt     time.Time `json:"expires_at"`
}
type PilotEvidenceReview struct {
	ID          string    `json:"id"`
	FacilityID  string    `json:"facility_id"`
	ReleaseID   string    `json:"release_id"`
	EvidenceID  string    `json:"evidence_id"`
	Outcome     string    `json:"outcome"`
	ReviewedBy  string    `json:"reviewed_by"`
	Reason      string    `json:"reason"`
	EvidenceRef string    `json:"evidence_ref"`
	CreatedAt   time.Time `json:"created_at"`
}

func (PilotEvidenceReview) TableName() string { return "governance.pilot_evidence_reviews" }

type PilotEvidenceReviewInput struct {
	PilotAction
	Outcome string `json:"outcome"`
}
type PilotIssue struct {
	ID          string                `json:"id"`
	FacilityID  string                `json:"facility_id"`
	ReleaseID   string                `json:"release_id"`
	Title       string                `json:"title"`
	Severity    string                `json:"severity"`
	RiskClass   string                `json:"risk_class"`
	Description string                `json:"description"`
	ReportedBy  string                `json:"reported_by"`
	CreatedAt   time.Time             `json:"created_at"`
	Resolution  *PilotIssueResolution `json:"resolution,omitempty" gorm:"-"`
}

func (PilotIssue) TableName() string { return "governance.pilot_issues" }

type PilotIssueInput struct {
	PilotAction
	Title       string `json:"title"`
	Severity    string `json:"severity"`
	RiskClass   string `json:"risk_class"`
	Description string `json:"description"`
}
type PilotIssueResolution struct {
	ID          string    `json:"id"`
	FacilityID  string    `json:"facility_id"`
	ReleaseID   string    `json:"release_id"`
	IssueID     string    `json:"issue_id"`
	ResolvedBy  string    `json:"resolved_by"`
	Reason      string    `json:"reason"`
	EvidenceRef string    `json:"evidence_ref"`
	CreatedAt   time.Time `json:"created_at"`
}

func (PilotIssueResolution) TableName() string { return "governance.pilot_issue_resolutions" }

type PilotDecision struct {
	ID              string          `json:"id"`
	FacilityID      string          `json:"facility_id"`
	ReleaseID       string          `json:"release_id"`
	Outcome         string          `json:"outcome"`
	Acknowledgement string          `json:"acknowledgement"`
	Snapshot        json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	SnapshotHash    string          `json:"snapshot_hash"`
	CreatedBy       string          `json:"created_by"`
	Reason          string          `json:"reason"`
	EvidenceRef     string          `json:"evidence_ref"`
	CreatedAt       time.Time       `json:"created_at"`
}

func (PilotDecision) TableName() string { return "governance.pilot_decisions" }

type PilotDecisionInput struct {
	PilotAction
	Outcome         string `json:"outcome"`
	Acknowledgement string `json:"acknowledgement"`
}
type PilotHistory struct {
	ID          string    `json:"id"`
	FacilityID  string    `json:"facility_id"`
	ReleaseID   string    `json:"release_id"`
	Action      string    `json:"action"`
	Version     int64     `json:"version"`
	ActorID     string    `json:"actor_id"`
	Reason      string    `json:"reason"`
	EvidenceRef string    `json:"evidence_ref"`
	CreatedAt   time.Time `json:"created_at"`
}

func (PilotHistory) TableName() string { return "governance.pilot_history" }

type pilotRequest struct {
	FacilityID     string
	ActorID        string
	IdempotencyKey string
	Action         string
	PayloadHash    string
	Response       json.RawMessage `gorm:"type:jsonb"`
	CreatedAt      time.Time
}

func (pilotRequest) TableName() string { return "governance.pilot_requests" }

type PilotGate struct {
	Code               string   `json:"code"`
	Name               string   `json:"name"`
	OperationalOrigins []string `json:"operational_origins"`
}
type PilotGateState struct {
	Code               string   `json:"code"`
	Name               string   `json:"name"`
	Status             string   `json:"status"`
	AcceptedEvidenceID *string  `json:"accepted_evidence_id,omitempty"`
	RequiredOrigins    []string `json:"required_origins"`
}
type PilotReadiness struct {
	Ready     bool             `json:"ready"`
	Result    string           `json:"result"`
	Blockers  []string         `json:"blockers"`
	Gates     []PilotGateState `json:"gates"`
	CheckedAt time.Time        `json:"checked_at"`
}
type PilotSOP struct {
	ID          string `json:"id"`
	Code        string `json:"code"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	ContentHash string `json:"content_hash"`
	Version     int    `json:"version"`
}
type PilotDetail struct {
	Item      PilotRelease      `json:"item"`
	Readiness PilotReadiness    `json:"readiness"`
	Evidence  []PilotEvidence   `json:"evidence"`
	Issues    []PilotIssue      `json:"issues"`
	History   []PilotHistory    `json:"history"`
	Decision  *PilotDecision    `json:"decision,omitempty"`
	Runtime   PilotRuntimeFacts `json:"runtime"`
	SOPs      []PilotSOP        `json:"sops"`
}
