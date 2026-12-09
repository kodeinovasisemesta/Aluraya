package revenue

import (
	"encoding/json"
	"time"
)

type ClaimProfile struct {
	ID                string          `json:"id"`
	FacilityID        string          `json:"facility_id"`
	LineageID         string          `json:"lineage_id"`
	Revision          int64           `json:"revision"`
	Code              string          `json:"code"`
	Name              string          `json:"name"`
	PayerKind         string          `json:"payer_kind"`
	SchemaVersion     string          `json:"schema_version"`
	GrouperVersion    string          `json:"grouper_version"`
	RequiredDocuments json.RawMessage `json:"required_documents" gorm:"type:jsonb"`
	VClaimAdapter     string          `json:"vclaim_adapter" gorm:"column:v_claim_adapter"`
	EKlaimAdapter     string          `json:"eklaim_adapter" gorm:"column:e_klaim_adapter"`
	ManualTransport   string          `json:"manual_transport"`
	Instructions      string          `json:"instructions"`
	Status            string          `json:"status"`
	Version           int64           `json:"version"`
	CreatedBy         string          `json:"created_by"`
	UpdatedBy         string          `json:"updated_by"`
	SubmittedBy       *string         `json:"submitted_by"`
	ReviewedBy        *string         `json:"reviewed_by"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

func (ClaimProfile) TableName() string { return "revenue.claim_profiles" }

type ClaimCase struct {
	ID                 string          `json:"id"`
	FacilityID         string          `json:"facility_id"`
	InvoiceID          string          `json:"invoice_id"`
	ProfileID          string          `json:"profile_id"`
	EncounterID        string          `json:"encounter_id"`
	OriginalPatientID  string          `json:"original_patient_id"`
	CanonicalPatientID string          `json:"canonical_patient_id"`
	GuarantorID        string          `json:"guarantor_id"`
	PatientSnapshot    json.RawMessage `json:"patient_snapshot" gorm:"type:jsonb"`
	ProfileSnapshot    json.RawMessage `json:"profile_snapshot" gorm:"type:jsonb"`
	InvoiceSnapshot    json.RawMessage `json:"invoice_snapshot" gorm:"type:jsonb"`
	Status             string          `json:"status"`
	StoredStatus       string          `json:"stored_status" gorm:"-"`
	SettlementStatus   string          `json:"settlement_status" gorm:"-"`
	SettlementAmount   string          `json:"settlement_amount" gorm:"-"`
	PayerARRemaining   string          `json:"payer_ar_remaining" gorm:"-"`
	AcceptedVariance   string          `json:"accepted_variance" gorm:"-"`
	Version            int64           `json:"version"`
	LatestPacketID     *string         `json:"latest_packet_id"`
	CurrentHandoffID   *string         `json:"current_handoff_id"`
	AcceptedAmount     string          `json:"accepted_amount" gorm:"type:numeric(20,4)"`
	SettlementSnapshot json.RawMessage `json:"settlement_snapshot" gorm:"type:jsonb"`
	CreatedBy          string          `json:"created_by"`
	Reason             string          `json:"reason"`
	EvidenceRef        string          `json:"evidence_ref"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

func (ClaimCase) TableName() string { return "revenue.claim_cases" }

type ClaimCoding struct {
	ID             string          `json:"id"`
	FacilityID     string          `json:"-"`
	CaseID         string          `json:"case_id"`
	Kind           string          `json:"kind"`
	Code           string          `json:"code"`
	Position       string          `json:"position"`
	SourceRef      string          `json:"source_ref"`
	SourceSnapshot json.RawMessage `json:"source_snapshot" gorm:"type:jsonb"`
	ReplacesID     *string         `json:"replaces_id"`
	Withdrawn      bool            `json:"withdrawn"`
	Reason         string          `json:"reason"`
	EvidenceRef    string          `json:"evidence_ref"`
	CreatedBy      string          `json:"created_by"`
	CreatedAt      time.Time       `json:"created_at"`
}

func (ClaimCoding) TableName() string { return "revenue.claim_codings" }

type ClaimDocument struct {
	ID             string          `json:"id"`
	FacilityID     string          `json:"-"`
	CaseID         string          `json:"case_id"`
	Kind           string          `json:"kind"`
	Reference      string          `json:"reference"`
	ContentSHA256  string          `json:"content_sha256"`
	Notes          string          `json:"notes"`
	Verification   string          `json:"verification"`
	SourceSnapshot json.RawMessage `json:"source_snapshot" gorm:"type:jsonb"`
	ReplacesID     *string         `json:"replaces_id"`
	Reason         string          `json:"reason"`
	EvidenceRef    string          `json:"evidence_ref"`
	CreatedBy      string          `json:"created_by"`
	CreatedAt      time.Time       `json:"created_at"`
}

func (ClaimDocument) TableName() string { return "revenue.claim_documents" }

type ClaimGrouper struct {
	ID             string    `json:"id"`
	FacilityID     string    `json:"-"`
	CaseID         string    `json:"case_id"`
	GroupCode      string    `json:"group_code"`
	Description    string    `json:"description"`
	Amount         string    `json:"amount" gorm:"type:numeric(20,4)"`
	SchemaVersion  string    `json:"schema_version"`
	GrouperVersion string    `json:"grouper_version"`
	ResultRef      string    `json:"result_ref"`
	ResultSHA256   string    `json:"result_sha256"`
	Source         string    `json:"source"`
	Reason         string    `json:"reason"`
	EvidenceRef    string    `json:"evidence_ref"`
	CreatedBy      string    `json:"created_by"`
	CreatedAt      time.Time `json:"created_at"`
}

func (ClaimGrouper) TableName() string { return "revenue.claim_groupers" }

type ClaimPacket struct {
	ID                 string          `json:"id"`
	FacilityID         string          `json:"-"`
	CaseID             string          `json:"case_id"`
	Revision           int64           `json:"revision"`
	PreviousPacketID   *string         `json:"previous_packet_id"`
	SourceHash         string          `json:"source_hash"`
	Content            json.RawMessage `json:"content" gorm:"type:jsonb"`
	SHA256             string          `json:"sha256"`
	ClaimedAmount      string          `json:"claimed_amount" gorm:"type:numeric(20,4)"`
	InvoiceContentHash string          `json:"invoice_content_hash"`
	Status             string          `json:"status"`
	Version            int64           `json:"version"`
	CreatedBy          string          `json:"created_by"`
	ReviewedBy         *string         `json:"reviewed_by"`
	CorrectionReason   string          `json:"correction_reason"`
	Reason             string          `json:"reason"`
	EvidenceRef        string          `json:"evidence_ref"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

func (ClaimPacket) TableName() string { return "revenue.claim_packets" }

type ClaimHandoff struct {
	ID                string    `json:"id"`
	FacilityID        string    `json:"-"`
	CaseID            string    `json:"case_id"`
	PacketID          string    `json:"packet_id"`
	Attempt           int64     `json:"attempt"`
	ExternalReference string    `json:"external_reference"`
	Channel           string    `json:"channel"`
	DeliveryStatus    string    `json:"delivery_status"`
	Status            string    `json:"status"`
	Version           int64     `json:"version"`
	SentAt            time.Time `json:"sent_at"`
	Reason            string    `json:"reason"`
	EvidenceRef       string    `json:"evidence_ref"`
	CreatedBy         string    `json:"created_by"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

func (ClaimHandoff) TableName() string { return "revenue.claim_handoffs" }

type ClaimOutcome struct {
	ID                string     `json:"id"`
	FacilityID        string     `json:"-"`
	CaseID            string     `json:"case_id"`
	HandoffID         string     `json:"handoff_id"`
	PacketID          string     `json:"packet_id"`
	Outcome           string     `json:"outcome"`
	ExternalReference string     `json:"external_reference"`
	ResponseRef       string     `json:"response_ref"`
	ResponseSHA256    string     `json:"response_sha256"`
	Amount            string     `json:"amount" gorm:"type:numeric(20,4)"`
	Status            string     `json:"status"`
	Version           int64      `json:"version"`
	OccurredAt        time.Time  `json:"occurred_at"`
	Reason            string     `json:"reason"`
	EvidenceRef       string     `json:"evidence_ref"`
	CreatedBy         string     `json:"created_by"`
	ApprovedBy        *string    `json:"approved_by"`
	ApprovedAt        *time.Time `json:"approved_at"`
	CreatedAt         time.Time  `json:"created_at"`
}

func (ClaimOutcome) TableName() string { return "revenue.claim_outcomes" }

type ClaimHistory struct {
	ID         string          `json:"id"`
	FacilityID string          `json:"-"`
	CaseID     *string         `json:"case_id"`
	ObjectType string          `json:"object_type"`
	ObjectID   string          `json:"object_id"`
	Action     string          `json:"action"`
	Version    int64           `json:"version"`
	Snapshot   json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	ActorID    string          `json:"actor_id"`
	OccurredAt time.Time       `json:"occurred_at"`
}

func (ClaimHistory) TableName() string { return "revenue.claim_history" }

type claimRequest struct {
	FacilityID, ActorID, Operation, RequestKey, PayloadHash string
	Result                                                  json.RawMessage `gorm:"type:jsonb"`
	CreatedAt                                               time.Time
}

func (claimRequest) TableName() string { return "revenue.claim_requests" }
