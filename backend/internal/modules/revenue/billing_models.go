package revenue

import (
	amount "aluraya/backend/internal/platform/decimal"
	"encoding/json"
	"time"
)

type BillingInvoice struct {
	ID                 string          `json:"id"`
	FacilityID         string          `json:"facility_id"`
	Number             string          `json:"number"`
	EncounterID        string          `json:"encounter_id"`
	ServiceKind        string          `json:"service_kind"`
	OriginalPatientID  string          `json:"original_patient_id"`
	CanonicalPatientID string          `json:"canonical_patient_id"`
	PatientSnapshot    json.RawMessage `json:"patient_snapshot" gorm:"type:jsonb"`
	GuarantorID        *string         `json:"guarantor_id"`
	ARMappingID        string          `json:"ar_mapping_id"`
	Currency           string          `json:"currency"`
	PatientAmount      amount.Decimal  `json:"patient_amount"`
	PayerAmount        amount.Decimal  `json:"payer_amount"`
	NetAmount          amount.Decimal  `json:"net_amount"`
	DueDate            string          `json:"due_date"`
	Status             string          `json:"status"`
	Version            int64           `json:"version"`
	Reason             string          `json:"reason"`
	EvidenceRef        string          `json:"evidence_ref"`
	CreatedBy          string          `json:"created_by"`
	IssuedBy           *string         `json:"issued_by"`
	IssuedAt           *time.Time      `json:"issued_at"`
	VoidedBy           *string         `json:"voided_by"`
	VoidedAt           *time.Time      `json:"voided_at"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

func (BillingInvoice) TableName() string { return "revenue.billing_invoices" }

type BillingInvoiceLine struct {
	ID             string          `json:"id"`
	FacilityID     string          `json:"-"`
	InvoiceID      string          `json:"invoice_id"`
	ChargeID       *string         `json:"charge_id"`
	PackageGroupID *string         `json:"package_group_id"`
	Kind           string          `json:"kind"`
	Description    string          `json:"description"`
	PatientAmount  amount.Decimal  `json:"patient_amount"`
	PayerAmount    amount.Decimal  `json:"payer_amount"`
	NetAmount      amount.Decimal  `json:"net_amount"`
	SourceSnapshot json.RawMessage `json:"source_snapshot" gorm:"type:jsonb"`
	CreatedAt      time.Time       `json:"created_at"`
}

func (BillingInvoiceLine) TableName() string { return "revenue.billing_invoice_lines" }

type BillingBinding struct {
	ID             string     `json:"id"`
	FacilityID     string     `json:"-"`
	ChargeID       string     `json:"charge_id"`
	InvoiceID      *string    `json:"invoice_id"`
	PackageGroupID *string    `json:"package_group_id"`
	Active         bool       `json:"active"`
	Version        int64      `json:"version"`
	CreatedAt      time.Time  `json:"created_at"`
	ReleasedAt     *time.Time `json:"released_at"`
}

func (BillingBinding) TableName() string { return "revenue.billing_charge_bindings" }

type BillingPackageGroup struct {
	ID                 string          `json:"id"`
	FacilityID         string          `json:"facility_id"`
	EncounterID        string          `json:"encounter_id"`
	OriginalPatientID  string          `json:"original_patient_id"`
	CanonicalPatientID string          `json:"canonical_patient_id"`
	PatientSnapshot    json.RawMessage `json:"patient_snapshot" gorm:"type:jsonb"`
	PackageID          string          `json:"package_id"`
	PackageSnapshot    json.RawMessage `json:"package_snapshot" gorm:"type:jsonb"`
	ChargeIDs          json.RawMessage `json:"charge_ids" gorm:"type:jsonb"`
	ChargeSnapshots    json.RawMessage `json:"charge_snapshots" gorm:"type:jsonb"`
	Quantity           amount.Decimal  `json:"quantity"`
	GuarantorID        *string         `json:"guarantor_id"`
	ARMappingID        string          `json:"ar_mapping_id"`
	PatientAmount      amount.Decimal  `json:"patient_amount"`
	PayerAmount        amount.Decimal  `json:"payer_amount"`
	NetAmount          amount.Decimal  `json:"net_amount"`
	PatientDelta       amount.Decimal  `json:"patient_delta"`
	PayerDelta         amount.Decimal  `json:"payer_delta"`
	Status             string          `json:"status"`
	Version            int64           `json:"version"`
	Reason             string          `json:"reason"`
	EvidenceRef        string          `json:"evidence_ref"`
	DecisionReason     string          `json:"decision_reason"`
	DecisionEvidence   string          `json:"decision_evidence"`
	CreatedBy          string          `json:"created_by"`
	ReviewedBy         *string         `json:"reviewed_by"`
	ReviewedAt         *time.Time      `json:"reviewed_at"`
	CreatedAt          time.Time       `json:"created_at"`
	OccurredAt         time.Time       `json:"occurred_at"`
}

func (BillingPackageGroup) TableName() string { return "revenue.billing_package_groups" }

type BillingShift struct {
	ID           string          `json:"id"`
	FacilityID   string          `json:"facility_id"`
	Status       string          `json:"status"`
	OpeningCash  amount.Decimal  `json:"opening_cash"`
	ExpectedCash *amount.Decimal `json:"expected_cash"`
	CountedCash  *amount.Decimal `json:"counted_cash"`
	Difference   *amount.Decimal `json:"difference"`
	Version      int64           `json:"version"`
	OpenedBy     string          `json:"opened_by"`
	OpenedAt     time.Time       `json:"opened_at"`
	SubmittedAt  *time.Time      `json:"submitted_at"`
	ClosedBy     *string         `json:"closed_by"`
	ClosedAt     *time.Time      `json:"closed_at"`
	Reason       string          `json:"reason"`
	EvidenceRef  string          `json:"evidence_ref"`
}

func (BillingShift) TableName() string { return "revenue.billing_shifts" }

type BillingPayment struct {
	ID                 string          `json:"id"`
	FacilityID         string          `json:"facility_id"`
	OriginalPatientID  string          `json:"original_patient_id"`
	CanonicalPatientID string          `json:"canonical_patient_id"`
	PatientSnapshot    json.RawMessage `json:"patient_snapshot" gorm:"type:jsonb"`
	InvoiceID          *string         `json:"invoice_id"`
	Kind               string          `json:"kind"`
	Party              string          `json:"party"`
	Method             string          `json:"method"`
	Amount             amount.Decimal  `json:"amount"`
	Currency           string          `json:"currency"`
	BankTransferID     *string         `json:"bank_transfer_id,omitempty"`
	ShiftID            *string         `json:"shift_id"`
	Status             string          `json:"status"`
	Version            int64           `json:"version"`
	Provider           string          `json:"provider"`
	ExternalID         string          `json:"external_id"`
	ExternalReference  string          `json:"external_reference"`
	Channel            string          `json:"channel"`
	CheckoutURL        string          `json:"checkout_url"`
	ProviderEvidence   string          `json:"provider_evidence"`
	FinanceSnapshot    json.RawMessage `json:"finance_snapshot" gorm:"type:jsonb"`
	Reason             string          `json:"reason"`
	EvidenceRef        string          `json:"evidence_ref"`
	CreatedBy          string          `json:"created_by"`
	ReceivedAt         time.Time       `json:"received_at"`
	ConfirmedAt        *time.Time      `json:"confirmed_at"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

func (BillingPayment) TableName() string { return "revenue.billing_payments" }

type BillingReceipt struct {
	ID         string          `json:"id"`
	FacilityID string          `json:"facility_id"`
	PaymentID  string          `json:"payment_id"`
	Number     string          `json:"number"`
	Amount     amount.Decimal  `json:"amount"`
	Party      string          `json:"party"`
	Method     string          `json:"method"`
	Snapshot   json.RawMessage `json:"snapshot" gorm:"type:jsonb"`
	CreatedBy  string          `json:"created_by"`
	CreatedAt  time.Time       `json:"created_at"`
}

func (BillingReceipt) TableName() string { return "revenue.billing_receipts" }

type BillingAllocation struct {
	ID              string          `json:"id"`
	FacilityID      string          `json:"-"`
	InvoiceID       string          `json:"invoice_id"`
	PaymentID       string          `json:"payment_id"`
	Kind            string          `json:"kind"`
	Party           string          `json:"party"`
	Amount          amount.Decimal  `json:"amount"`
	FinanceSnapshot json.RawMessage `json:"finance_snapshot" gorm:"type:jsonb"`
	Reason          string          `json:"reason"`
	EvidenceRef     string          `json:"evidence_ref"`
	CreatedBy       string          `json:"created_by"`
	CreatedAt       time.Time       `json:"created_at"`
}

func (BillingAllocation) TableName() string { return "revenue.billing_allocations" }

type BillingAdjustment struct {
	ID               string          `json:"id"`
	FacilityID       string          `json:"facility_id"`
	InvoiceID        string          `json:"invoice_id"`
	Kind             string          `json:"kind"`
	PatientAmount    amount.Decimal  `json:"patient_amount"`
	PayerAmount      amount.Decimal  `json:"payer_amount"`
	PharmacyReturnID *string         `json:"pharmacy_return_id"`
	ReturnSnapshot   json.RawMessage `json:"return_snapshot" gorm:"type:jsonb"`
	Status           string          `json:"status"`
	Version          int64           `json:"version"`
	Reason           string          `json:"reason"`
	EvidenceRef      string          `json:"evidence_ref"`
	DecisionReason   string          `json:"decision_reason"`
	DecisionEvidence string          `json:"decision_evidence"`
	FinanceSnapshot  json.RawMessage `json:"finance_snapshot" gorm:"type:jsonb"`
	CreatedBy        string          `json:"created_by"`
	ReviewedBy       *string         `json:"reviewed_by"`
	ReviewedAt       *time.Time      `json:"reviewed_at"`
	CreatedAt        time.Time       `json:"created_at"`
}

func (BillingAdjustment) TableName() string { return "revenue.billing_adjustments" }

type BillingRefund struct {
	ID                 string          `json:"id"`
	FacilityID         string          `json:"facility_id"`
	PaymentID          string          `json:"payment_id"`
	InvoiceID          *string         `json:"invoice_id"`
	OriginalPatientID  string          `json:"original_patient_id"`
	CanonicalPatientID string          `json:"canonical_patient_id"`
	Party              string          `json:"party"`
	Amount             amount.Decimal  `json:"amount"`
	Method             string          `json:"method"`
	Status             string          `json:"status"`
	Version            int64           `json:"version"`
	ShiftID            *string         `json:"shift_id"`
	Provider           string          `json:"provider"`
	ExternalID         string          `json:"external_id"`
	ProviderEvidence   string          `json:"provider_evidence"`
	RecipientRef       string          `json:"recipient_ref"`
	FinanceSnapshot    json.RawMessage `json:"finance_snapshot" gorm:"type:jsonb"`
	Reason             string          `json:"reason"`
	EvidenceRef        string          `json:"evidence_ref"`
	DecisionReason     string          `json:"decision_reason"`
	DecisionEvidence   string          `json:"decision_evidence"`
	CreatedBy          string          `json:"created_by"`
	ReviewedBy         *string         `json:"reviewed_by"`
	ReviewedAt         *time.Time      `json:"reviewed_at"`
	ExecutedBy         *string         `json:"executed_by"`
	RefundedAt         *time.Time      `json:"refunded_at"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

func (BillingRefund) TableName() string { return "revenue.billing_refunds" }

type BillingHistory struct {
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

func (BillingHistory) TableName() string { return "revenue.billing_history" }

type billingRequest struct {
	FacilityID, ActorID, Operation, RequestKey, PayloadHash string
	Result                                                  json.RawMessage `gorm:"type:jsonb"`
	CreatedAt                                               time.Time
}

func (billingRequest) TableName() string { return "revenue.billing_requests" }

type billingProviderInbox struct {
	FacilityID, Provider, EventID, PayloadHash string
	Result                                     json.RawMessage `gorm:"type:jsonb"`
	CreatedAt                                  time.Time
}

func (billingProviderInbox) TableName() string { return "revenue.billing_provider_inbox" }

type BillingBalance struct {
	PatientDue        amount.Decimal `json:"patient_due"`
	PayerDue          amount.Decimal `json:"payer_due"`
	PatientPaid       amount.Decimal `json:"patient_paid"`
	PayerPaid         amount.Decimal `json:"payer_paid"`
	PatientCredit     amount.Decimal `json:"patient_credit"`
	PayerCredit       amount.Decimal `json:"payer_credit"`
	PatientRefundable amount.Decimal `json:"patient_refundable"`
	PayerRefundable   amount.Decimal `json:"payer_refundable"`
	PaymentStatus     string         `json:"payment_status"`
}
type BillingContext struct {
	PatientID         string `json:"patient_id"`
	PatientVersion    int64  `json:"patient_version"`
	IdentityConfirmed bool   `json:"identity_confirmed"`
}
type BillingAction struct {
	BillingContext
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
	Reason         string `json:"reason"`
	EvidenceRef    string `json:"evidence_ref"`
}
