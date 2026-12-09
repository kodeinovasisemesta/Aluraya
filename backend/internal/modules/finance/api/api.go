// Package api defines caller-transaction Finance intent recording. An intent
// is pending evidence only; it never claims GL posting or ERP delivery.
package api

import (
	"context"
	"encoding/json"
	"gorm.io/gorm"
)

type Input struct {
	FacilityID         string          `json:"facility_id"`
	SourceKey          string          `json:"source_key"`
	SourceType         string          `json:"source_type"`
	SourceID           string          `json:"source_id"`
	Currency           string          `json:"currency"`
	PatientAmount      string          `json:"patient_amount"`
	PayerAmount        string          `json:"payer_amount"`
	NetAmount          string          `json:"net_amount"`
	MoneySnapshot      json.RawMessage `json:"money_snapshot"`
	ReversalOfIntentID *string         `json:"reversal_of_intent_id"`
	ActorID            string          `json:"-"`
	RequestID          string          `json:"-"`
}
type Result struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	Replayed bool   `json:"replayed"`
}
type Recorder interface {
	RecordIntent(context.Context, *gorm.DB, Input) (Result, error)
}
