package api

import (
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"time"
)

type SettlementInput struct {
	VerifiedProvider     string    `json:"verified_provider"`
	ProviderEventID      string    `json:"provider_event_id"`
	FacilityID           string    `json:"facility_id"`
	SourceKey            string    `json:"source_key"`
	SourceID             string    `json:"source_id"`
	Kind                 string    `json:"kind"`
	Method               string    `json:"method"`
	Party                string    `json:"party"`
	PatientID            string    `json:"patient_id"`
	InvoiceID            string    `json:"invoice_id"`
	PaymentID            string    `json:"payment_id"`
	ARMappingID          string    `json:"ar_mapping_id"`
	ReversePackageLineID string    `json:"reverse_package_line_id,omitempty"`
	Amount               string    `json:"amount"`
	PatientAmount        string    `json:"patient_amount"`
	PayerAmount          string    `json:"payer_amount"`
	OccurredAt           time.Time `json:"occurred_at"`
	ActorID              string    `json:"-"`
	RequestID            string    `json:"-"`
}

type SettlementRecorder interface {
	RecordSettlement(context.Context, *gorm.DB, SettlementInput) (json.RawMessage, error)
}
