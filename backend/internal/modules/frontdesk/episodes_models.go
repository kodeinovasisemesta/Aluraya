package frontdesk

import (
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"net/http"
	"strings"
	"time"
)

type EpisodePorts struct {
	Frontdesk           *Service
	ListReferences      func(context.Context, *gorm.DB, string, string, int, int) ([]json.RawMessage, error)
	ResolveClass        func(context.Context, *gorm.DB, string, string) (json.RawMessage, error)
	LookupClinicalProof func(context.Context, *gorm.DB, string, string, frontdeskapi.EpisodeClinicalProofInput) (frontdeskapi.EpisodeClinicalReference, error)
	HasActivePlacement  func(context.Context, *gorm.DB, string, string) (bool, error)
	// LookupNurseTriageProof resolves a final nurse triage note (care module).
	LookupNurseTriageProof func(ctx context.Context, tx *gorm.DB, facility, actor, encounter, document string) (frontdeskapi.EpisodeClinicalReference, error)
	// DoctorStaffForUser maps a doctor account to its People staff record (G5).
	DoctorStaffForUser func(ctx context.Context, tx *gorm.DB, facility, userID string) (string, error)
	// LookupDoctorAccount proves an active doctor with a linked account (F3).
	LookupDoctorAccount func(ctx context.Context, tx *gorm.DB, facility, staffID string) (DoctorRef, error)
	// ServeFile streams a clean private file after the episode authorized the
	// actor (G7). It writes its own error response.
	ServeFile func(w http.ResponseWriter, r *http.Request, actorID, facility, fileID string)
}

// SetFileServer wires the private file store after it exists.
func (s *EpisodeService) SetFileServer(fn func(w http.ResponseWriter, r *http.Request, actorID, facility, fileID string)) {
	s.ports.ServeFile = fn
}

// SetNurseTriageProof wires the care module after both services exist.
func (s *EpisodeService) SetNurseTriageProof(fn func(ctx context.Context, tx *gorm.DB, facility, actor, encounter, document string) (frontdeskapi.EpisodeClinicalReference, error)) {
	s.ports.LookupNurseTriageProof = fn
}

// triageNurse reports whether p may act on this IGD episode as a triage nurse
// (permission episodes.triage + same unit). Final authority is re-checked by the
// care module against the nurse's active shift assignment.
func (s *EpisodeService) triageNurse(p identityapi.Principal, v Episode) bool {
	return v.Kind == "emergency" && p.HasPermission("episodes.triage") && strings.EqualFold(v.UnitID, p.UnitID)
}

type EpisodeService struct {
	db    *gorm.DB
	core  *Service
	ports EpisodePorts
	now   func() time.Time
}

func NewEpisodes(db *gorm.DB, ports EpisodePorts) *EpisodeService {
	return &EpisodeService{db: db, core: ports.Frontdesk, ports: ports, now: func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }}
}
func (s *EpisodeService) SetPlacementGuard(fn func(context.Context, *gorm.DB, string, string) (bool, error)) {
	s.ports.HasActivePlacement = fn
}

type Episode struct {
	ID                   string          `json:"id"`
	FacilityID           string          `json:"facility_id"`
	Kind                 string          `json:"kind"`
	ParentEncounterID    *string         `json:"parent_encounter_id"`
	OriginalPatientID    string          `json:"original_patient_id"`
	CanonicalPatientID   string          `json:"canonical_patient_id"`
	PatientSnapshot      json.RawMessage `json:"patient_snapshot" gorm:"type:jsonb"`
	UnitID               string          `json:"unit_id"`
	ServiceClassID       *string         `json:"service_class_id"`
	ServiceClassName     string          `json:"service_class_name,omitempty"`
	DoctorStaffID        string          `json:"doctor_staff_id"`
	DoctorUserID         string          `json:"doctor_user_id"`
	ActionCode           string          `json:"action_code"`
	DoctorSnapshot       json.RawMessage `json:"doctor_snapshot" gorm:"type:jsonb"`
	Status               string          `json:"status"`
	ClinicalOutcome      string          `json:"clinical_outcome"`
	OutcomeDocumentID    *string         `json:"outcome_document_id"`
	OutcomeAt            *time.Time      `json:"outcome_at"`
	DestinationRef       string          `json:"destination_ref"`
	PhysicalExitedAt     *time.Time      `json:"physical_exited_at"`
	AdministrativeStatus string          `json:"administrative_status"`
	LocationEffectiveAt  time.Time       `json:"location_effective_at"`
	Version              int64           `json:"version"`
	RegisteredAt         time.Time       `json:"registered_at"`
	CreatedBy            string          `json:"created_by"`
	UpdatedBy            string          `json:"updated_by"`
	CreatedAt            time.Time       `json:"created_at"`
	UpdatedAt            time.Time       `json:"updated_at"`
}

func (Episode) TableName() string { return "frontdesk.episodes" }

type EpisodeAction struct {
	frontdeskapi.EpisodePatientContext
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
	Reason         string `json:"reason"`
	EvidenceRef    string `json:"evidence_ref"`
}

// InpatientHandoff reveals only the linked destination needed for the ER disposition.
type InpatientHandoff struct {
	ID           string    `json:"id"`
	Status       string    `json:"status"`
	RegisteredAt time.Time `json:"registered_at"`
	CanOpen      bool      `json:"can_open"`
}

type EpisodeInput struct {
	EpisodeAction
	Kind              string             `json:"kind"`
	ParentVersion     *int64             `json:"parent_version,omitempty"`
	ParentEncounterID *string            `json:"parent_encounter_id"`
	UnitID            string             `json:"unit_id"`
	DoctorStaffID     string             `json:"doctor_staff_id"`
	ActionCode        string             `json:"action_code"`
	RegisteredAt      time.Time          `json:"registered_at"`
	Coverage          *CoverageSelection `json:"coverage,omitempty"`
}
type EpisodeHistory struct {
	ID          string          `json:"id"`
	FacilityID  string          `json:"-"`
	EpisodeID   string          `json:"episode_id"`
	Version     int64           `json:"version"`
	Action      string          `json:"action"`
	Snapshot    json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	Reason      string          `json:"reason"`
	EvidenceRef string          `json:"evidence_ref"`
	ActorID     string          `json:"actor_id"`
	OccurredAt  time.Time       `json:"occurred_at"`
}

func (EpisodeHistory) TableName() string { return "frontdesk.episode_history" }

type EpisodeClinicalReceipt struct {
	ID         string                                `json:"id"`
	FacilityID string                                `json:"-"`
	EpisodeID  string                                `json:"episode_id"`
	Kind       string                                `json:"kind"`
	Reference  frontdeskapi.EpisodeClinicalReference `json:"reference" gorm:"serializer:json;type:jsonb"`
	ActorID    string                                `json:"actor_id"`
	CreatedAt  time.Time                             `json:"created_at"`
}

func (EpisodeClinicalReceipt) TableName() string { return "frontdesk.episode_clinical_receipts" }
