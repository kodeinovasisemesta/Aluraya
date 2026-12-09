package revenue

import (
	"context"
	"time"
)

// Gateway methods are called only after the durable dispatch claim commits.
// Adapters must use RequestKey idempotently and verify authoritative responses;
// the browser never supplies a successful gateway result.
type BillingGateway interface {
	Create(context.Context, BillingGatewayRequest) (BillingGatewayResult, error)
	Refund(context.Context, BillingGatewayRequest, string) (BillingGatewayResult, error)
	Lookup(context.Context, BillingGatewayRequest, string) (BillingGatewayResult, error)
}
type BillingGatewayRequest struct {
	Operation  string    `json:"operation"`
	FacilityID string    `json:"facility_id"`
	PaymentID  string    `json:"payment_id"`
	RefundID   string    `json:"refund_id,omitempty"`
	RequestKey string    `json:"request_key"`
	Amount     string    `json:"amount"`
	Currency   string    `json:"currency"`
	OccurredAt time.Time `json:"occurred_at"`
}
type BillingGatewayResult struct {
	ExternalID  string    `json:"external_id"`
	Status      string    `json:"status"`
	CheckoutURL string    `json:"checkout_url"`
	EvidenceRef string    `json:"evidence_ref"`
	OccurredAt  time.Time `json:"occurred_at"`
}
type BillingProviderEvent struct {
	Kind        string    `json:"kind"`
	FacilityID  string    `json:"facility_id"`
	EventID     string    `json:"event_id"`
	PaymentID   string    `json:"payment_id"`
	RefundID    string    `json:"refund_id,omitempty"`
	ExternalID  string    `json:"external_id"`
	Status      string    `json:"status"`
	Amount      string    `json:"amount"`
	Currency    string    `json:"currency"`
	EvidenceRef string    `json:"evidence_ref"`
	OccurredAt  time.Time `json:"occurred_at"`
}
