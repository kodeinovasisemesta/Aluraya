// Package api defines the Revenue boundary. Monetary values and quantities are
// decimal strings; no transport accepts floating point money.
package api

import (
	"encoding/json"
	"time"
)

type ResourceRef struct {
	ID       string          `json:"id"`
	Kind     string          `json:"kind"`
	Code     string          `json:"code"`
	Name     string          `json:"name"`
	Version  int64           `json:"version"`
	Snapshot json.RawMessage `json:"snapshot,omitempty"`
}
type PriceInput struct {
	TariffID       *string   `json:"tariff_id"`
	ServiceKind    string    `json:"service_kind"`
	ServiceCode    string    `json:"service_code"`
	ServiceClassID *string   `json:"service_class_id"`
	ContractID     *string   `json:"contract_id"`
	GuarantorID    *string   `json:"guarantor_id"`
	PackageID      *string   `json:"package_id"`
	Quantity       string    `json:"quantity"`
	OccurredAt     time.Time `json:"occurred_at"`
}
type PriceSnapshot struct {
	Currency             string          `json:"currency"`
	Scale                int             `json:"scale"`
	Policy               string          `json:"policy"`
	Quantity             string          `json:"quantity"`
	UnitPrice            string          `json:"unit_price"`
	GrossAmount          string          `json:"gross_amount"`
	DiscountAmount       string          `json:"discount_amount"`
	UnroundedNetAmount   string          `json:"unrounded_net_amount"`
	RoundingAdjustment   string          `json:"rounding_adjustment"`
	NetAmount            string          `json:"net_amount"`
	UnroundedPayerAmount string          `json:"unrounded_payer_amount"`
	PatientAmount        string          `json:"patient_amount"`
	PayerAmount          string          `json:"payer_amount"`
	TariffID             string          `json:"tariff_id,omitempty"`
	ContractID           *string         `json:"contract_id"`
	GuarantorID          *string         `json:"guarantor_id"`
	PackageID            *string         `json:"package_id"`
	ServiceKind          string          `json:"service_kind"`
	ServiceCode          string          `json:"service_code"`
	ServiceClassID       *string         `json:"service_class_id"`
	EffectiveAt          time.Time       `json:"effective_at"`
	TariffSnapshot       json.RawMessage `json:"tariff_snapshot,omitempty"`
	ContractSnapshot     json.RawMessage `json:"contract_snapshot,omitempty"`
	PayerSnapshot        json.RawMessage `json:"payer_snapshot,omitempty"`
	PackageSnapshot      json.RawMessage `json:"package_snapshot,omitempty"`
	ServiceSnapshot      *ResourceRef    `json:"service_snapshot,omitempty"`
	ClassSnapshot        *ResourceRef    `json:"class_snapshot,omitempty"`
}
