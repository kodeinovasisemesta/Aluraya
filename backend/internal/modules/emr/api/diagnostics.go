package api

import (
	"context"
	"encoding/json"
	"time"

	"gorm.io/gorm"
)

// DiagnosticOrder is a minimum source reference, not a grant to access EMR.
// Diagnostics separately authorizes its staff, profile and current context.
type DiagnosticOrder struct {
	BaseTariffEligible   bool            `json:"base_tariff_eligible,omitempty"`
	ID                   string          `json:"id"`
	EncounterID          string          `json:"encounter_id"`
	OriginalPatientID    string          `json:"original_patient_id"`
	CanonicalPatientID   string          `json:"canonical_patient_id"`
	Kind                 string          `json:"kind"`
	Code                 string          `json:"code"`
	Quantity             string          `json:"quantity"`
	Priority             string          `json:"priority"`
	Instructions         string          `json:"instructions"`
	RequestedAt          time.Time       `json:"requested_at"`
	Status               string          `json:"status"`
	Version              int64           `json:"version"`
	EncounterVersion     int64           `json:"encounter_version"`
	AdministrativeStatus string          `json:"administrative_status"`
	PatientVersion       int64           `json:"patient_version"`
	PatientSnapshot      json.RawMessage `json:"patient_snapshot"`
	SourceSnapshot       json.RawMessage `json:"source_snapshot"`
	Task                 DiagnosticTask  `json:"task"`
}
type DiagnosticTask struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Version int64  `json:"version"`
}
type DiagnosticResultInput struct {
	OrderID        string
	SourceDomain   string
	SourceKey      string
	SourceRevision int64
	Payload        json.RawMessage
}
type DiagnosticResultReceipt struct {
	ID         string    `json:"id"`
	SHA256     string    `json:"sha256"`
	ReceivedAt time.Time `json:"received_at"`
	Replayed   bool      `json:"replayed"`
}
type DiagnosticResultRecorder interface {
	RecordDiagnosticResult(context.Context, *gorm.DB, string, DiagnosticResultInput, string, string) (DiagnosticResultReceipt, error)
}
