package pharmacy

import (
	amount "aluraya/backend/internal/platform/decimal"
	"encoding/json"
	"time"
)

type DispensingPolicy struct {
	ID               string          `json:"id"`
	FacilityID       string          `json:"facility_id"`
	Code             string          `json:"code"`
	Name             string          `json:"name"`
	UnitID           string          `json:"unit_id"`
	ActionCode       string          `json:"action_code"`
	SafetyTemplateID string          `json:"safety_template_id"`
	UnitSnapshot     json.RawMessage `json:"unit_snapshot" gorm:"type:jsonb"`
	ActionSnapshot   json.RawMessage `json:"action_snapshot" gorm:"type:jsonb"`
	TemplateSnapshot json.RawMessage `json:"template_snapshot" gorm:"type:jsonb"`
	Status           string          `json:"status"`
	Version          int64           `json:"version"`
	CreatedBy        string          `json:"created_by"`
	ReviewedBy       *string         `json:"reviewed_by"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

func (DispensingPolicy) TableName() string { return "pharmacy.dispensing_policies" }

type PrescriptionPlan struct {
	Code           string            `json:"code"`
	Quantity       string            `json:"quantity"`
	Dose           string            `json:"dose"`
	DoseUnit       string            `json:"dose_unit"`
	Route          string            `json:"route"`
	Frequency      string            `json:"frequency"`
	Duration       string            `json:"duration"`
	QuantityUnit   string            `json:"quantity_unit"`
	SourceSnapshot json.RawMessage   `json:"source_snapshot" gorm:"type:jsonb"`
	Components     []RecipeComponent `json:"components"`
	Yield          string            `json:"yield"`
}
type RxCase struct {
	ID                 string          `json:"id"`
	FacilityID         string          `json:"facility_id"`
	OrderID            string          `json:"order_id"`
	EncounterID        string          `json:"encounter_id"`
	TaskID             string          `json:"task_id"`
	TaskVersion        int64           `json:"task_version"`
	TaskSourceRevision int64           `json:"task_source_revision"`
	OriginalPatientID  string          `json:"original_patient_id"`
	CanonicalPatientID string          `json:"canonical_patient_id"`
	PatientSnapshot    json.RawMessage `json:"patient_snapshot" gorm:"type:jsonb"`
	OrderSnapshot      json.RawMessage `json:"order_snapshot" gorm:"type:jsonb"`
	PolicySnapshot     json.RawMessage `json:"policy_snapshot" gorm:"type:jsonb"`
	EffectivePlan      json.RawMessage `json:"effective_plan" gorm:"type:jsonb"`
	OrderedQuantity    amount.Decimal  `json:"ordered_quantity"`
	CommittedQuantity  amount.Decimal  `json:"committed_quantity"`
	ReturnedQuantity   amount.Decimal  `json:"returned_quantity"`
	Status             string          `json:"status"`
	Version            int64           `json:"version"`
	CreatedBy          string          `json:"created_by"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

func (RxCase) TableName() string { return "pharmacy.rx_cases" }

type RxReview struct {
	ID                 string          `json:"id"`
	FacilityID         string          `json:"-"`
	CaseID             string          `json:"case_id"`
	PlanHash           string          `json:"plan_hash"`
	SafetyVersion      int64           `json:"safety_version"`
	SafetyHash         string          `json:"safety_hash"`
	PharmacistStaffID  string          `json:"pharmacist_staff_id"`
	PharmacistSnapshot json.RawMessage `json:"pharmacist_snapshot" gorm:"type:jsonb"`
	AllergyStatus      string          `json:"allergy_status"`
	InteractionStatus  string          `json:"interaction_status"`
	Findings           string          `json:"findings"`
	SourceRef          string          `json:"source_ref"`
	Decision           string          `json:"decision"`
	Reason             string          `json:"reason"`
	EvidenceRef        string          `json:"evidence_ref"`
	CreatedBy          string          `json:"created_by"`
	CreatedAt          time.Time       `json:"created_at"`
}

func (RxReview) TableName() string { return "pharmacy.rx_reviews" }

type RxClarification struct {
	ID               string          `json:"id"`
	FacilityID       string          `json:"-"`
	CaseID           string          `json:"case_id"`
	ProposedPlan     json.RawMessage `json:"proposed_plan" gorm:"type:jsonb"`
	SafetyVersion    int64           `json:"safety_version"`
	SafetyHash       string          `json:"safety_hash"`
	Status           string          `json:"status"`
	Version          int64           `json:"version"`
	Reason           string          `json:"reason"`
	EvidenceRef      string          `json:"evidence_ref"`
	DecisionReason   string          `json:"decision_reason"`
	DecisionEvidence string          `json:"decision_evidence"`
	CreatedBy        string          `json:"created_by"`
	DecidedBy        *string         `json:"decided_by"`
	CreatedAt        time.Time       `json:"created_at"`
	DecidedAt        *time.Time      `json:"decided_at"`
}

func (RxClarification) TableName() string { return "pharmacy.rx_clarifications" }

type RecipeComponent struct {
	Code           string          `json:"code"`
	Quantity       string          `json:"quantity"`
	Unit           string          `json:"unit"`
	Instructions   string          `json:"instructions"`
	SourceSnapshot json.RawMessage `json:"source_snapshot,omitempty"`
}
type RxPreparation struct {
	ID              string          `json:"id"`
	FacilityID      string          `json:"-"`
	CaseID          string          `json:"case_id"`
	ReviewID        string          `json:"review_id"`
	PlanHash        string          `json:"plan_hash"`
	PlanSnapshot    json.RawMessage `json:"plan_snapshot" gorm:"type:jsonb"`
	Kind            string          `json:"kind"`
	Quantity        amount.Decimal  `json:"quantity"`
	Components      json.RawMessage `json:"components" gorm:"type:jsonb"`
	Yield           string          `json:"yield"`
	BeyondUseAt     *time.Time      `json:"beyond_use_at"`
	Instructions    string          `json:"instructions"`
	Status          string          `json:"status"`
	Version         int64           `json:"version"`
	LabelToken      string          `json:"label_token"`
	PreparedBy      string          `json:"prepared_by"`
	PreparedStaffID string          `json:"prepared_staff_id"`
	VerifiedBy      *string         `json:"verified_by"`
	VerifiedStaffID *string         `json:"verified_staff_id"`
	RecipientName   string          `json:"recipient_name"`
	RecipientRole   string          `json:"recipient_role"`
	HandedAt        *time.Time      `json:"handed_at"`
	Reason          string          `json:"reason"`
	EvidenceRef     string          `json:"evidence_ref"`
	WitnessRef      string          `json:"witness_ref"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

func (RxPreparation) TableName() string { return "pharmacy.rx_preparations" }

type RxLine struct {
	ID                 string          `json:"id"`
	FacilityID         string          `json:"-"`
	CaseID             string          `json:"case_id"`
	PreparationID      string          `json:"preparation_id"`
	Code               string          `json:"code"`
	BatchID            string          `json:"batch_id"`
	LocationID         string          `json:"location_id"`
	Quantity           amount.Decimal  `json:"quantity"`
	BaseQuantity       amount.Decimal  `json:"base_quantity"`
	SourceSnapshot     json.RawMessage `json:"source_snapshot" gorm:"type:jsonb"`
	StockSnapshot      json.RawMessage `json:"stock_snapshot" gorm:"type:jsonb"`
	ReservationID      string          `json:"reservation_id"`
	ReservationVersion int64           `json:"reservation_version"`
	IssueMovementID    *string         `json:"issue_movement_id"`
	ChargeSnapshot     json.RawMessage `json:"charge_snapshot" gorm:"type:jsonb"`
	FEFOOverrideReason string          `json:"fefo_override_reason"`
	CreatedAt          time.Time       `json:"created_at"`
}

func (RxLine) TableName() string { return "pharmacy.rx_lines" }

type RxReturn struct {
	ID                  string          `json:"id"`
	FacilityID          string          `json:"-"`
	CaseID              string          `json:"case_id"`
	LineID              string          `json:"line_id"`
	Quantity            amount.Decimal  `json:"quantity"`
	BaseQuantity        amount.Decimal  `json:"base_quantity"`
	MovementID          string          `json:"movement_id"`
	FinancialStatus     string          `json:"financial_status"`
	FinancialDecisionID *string         `json:"financial_decision_id,omitempty" gorm:"-"`
	ChargeSnapshot      json.RawMessage `json:"charge_snapshot" gorm:"type:jsonb"`
	Reason              string          `json:"reason"`
	EvidenceRef         string          `json:"evidence_ref"`
	ReturnedAt          time.Time       `json:"returned_at"`
	CreatedBy           string          `json:"created_by"`
	CreatedAt           time.Time       `json:"created_at"`
}

func (RxReturn) TableName() string { return "pharmacy.rx_returns" }

type RxReconciliation struct {
	ID          string          `json:"id"`
	FacilityID  string          `json:"-"`
	CaseID      string          `json:"case_id"`
	Event       string          `json:"event"`
	Medications json.RawMessage `json:"medications" gorm:"type:jsonb"`
	Reason      string          `json:"reason"`
	EvidenceRef string          `json:"evidence_ref"`
	CreatedBy   string          `json:"created_by"`
	CreatedAt   time.Time       `json:"created_at"`
}

func (RxReconciliation) TableName() string { return "pharmacy.rx_reconciliations" }

type RxAdverseReport struct {
	ID              string          `json:"id"`
	FacilityID      string          `json:"-"`
	CaseID          string          `json:"case_id"`
	Summary         string          `json:"summary"`
	Description     string          `json:"description"`
	Severity        string          `json:"severity"`
	EvidenceRef     string          `json:"evidence_ref"`
	QualitySnapshot json.RawMessage `json:"quality_snapshot" gorm:"type:jsonb"`
	OccurredAt      time.Time       `json:"occurred_at"`
	CreatedBy       string          `json:"created_by"`
	CreatedAt       time.Time       `json:"created_at"`
}

func (RxAdverseReport) TableName() string { return "pharmacy.rx_adverse_reports" }

type RxRecall struct {
	ID             string          `json:"id"`
	FacilityID     string          `json:"-"`
	BatchID        string          `json:"batch_id"`
	Reason         string          `json:"reason"`
	EvidenceRef    string          `json:"evidence_ref"`
	SourceSnapshot json.RawMessage `json:"source_snapshot" gorm:"type:jsonb"`
	CreatedBy      string          `json:"created_by"`
	CreatedAt      time.Time       `json:"created_at"`
}

func (RxRecall) TableName() string { return "pharmacy.rx_recalls" }

type RxDisposal struct {
	ID             string          `json:"id"`
	FacilityID     string          `json:"-"`
	PolicyID       string          `json:"policy_id"`
	PolicySnapshot json.RawMessage `json:"policy_snapshot" gorm:"type:jsonb"`
	BatchID        string          `json:"batch_id"`
	LocationID     string          `json:"location_id"`
	BaseQuantity   amount.Decimal  `json:"base_quantity"`
	BalanceVersion int64           `json:"balance_version"`
	Status         string          `json:"status"`
	Version        int64           `json:"version"`
	Reason         string          `json:"reason"`
	EvidenceRef    string          `json:"evidence_ref"`
	WitnessRef     string          `json:"witness_ref"`
	SourceSnapshot json.RawMessage `json:"source_snapshot" gorm:"type:jsonb"`
	CreatedBy      string          `json:"created_by"`
	ApprovedBy     *string         `json:"approved_by"`
	CreatedAt      time.Time       `json:"created_at"`
	ApprovedAt     *time.Time      `json:"approved_at"`
}

func (RxDisposal) TableName() string { return "pharmacy.rx_disposals" }

type RxHistory struct {
	ID          string          `json:"id"`
	FacilityID  string          `json:"-"`
	CaseID      *string         `json:"case_id"`
	ObjectType  string          `json:"object_type"`
	ObjectID    string          `json:"object_id"`
	Version     int64           `json:"version"`
	Action      string          `json:"action"`
	Snapshot    json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	Reason      string          `json:"reason"`
	EvidenceRef string          `json:"evidence_ref"`
	ActorID     string          `json:"actor_id"`
	OccurredAt  time.Time       `json:"occurred_at"`
}

func (RxHistory) TableName() string { return "pharmacy.rx_history" }
