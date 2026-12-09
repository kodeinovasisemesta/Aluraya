package api

import (
	"context"
	"gorm.io/gorm"
)

type CaptureInput struct {
	QuoteID        string `json:"quote_id"`
	PatientID      string `json:"patient_id"`
	SourceDomain   string `json:"source_domain"`
	SourceKey      string `json:"source_key"`
	SourceRevision int64  `json:"source_revision"`
	ComponentKey   string `json:"component_key"`
	EventKind      string `json:"event_kind"`
	Synthetic      bool   `json:"synthetic"`
}
type ChargeResult struct {
	ChargeID        string `json:"charge_id"`
	Kind            string `json:"kind"`
	NetAmount       string `json:"net_amount"`
	PatientAmount   string `json:"patient_amount"`
	PayerAmount     string `json:"payer_amount"`
	FinanceIntentID string `json:"finance_intent_id"`
	Replayed        bool   `json:"replayed"`
}

// Recorder may only be called after the consuming domain authorizes and proves
// its performed/dispensed/occupied/completed event. It must pass its actual SQL
// transaction and propagate every error so MPI, Finance, charge and audit writes
// roll back together. Ordered events and medication administration do not charge.
type Recorder interface {
	Capture(context.Context, *gorm.DB, string, CaptureInput, string, string) (ChargeResult, error)
}
