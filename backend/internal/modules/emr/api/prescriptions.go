package api

import (
	"encoding/json"
	"time"
)

type PrescriptionOrder struct {
	DiagnosticOrder
	InstructionStatus  string                 `json:"instruction_status"`
	InstructionVersion int64                  `json:"instruction_version"`
	StoppedAt          *time.Time             `json:"stopped_at,omitempty"`
	CreatedBy          string                 `json:"created_by"`
	PrescriberUserID   string                 `json:"prescriber_user_id"`
	Prescription       json.RawMessage        `json:"prescription"`
	AllergySnapshot    json.RawMessage        `json:"allergy_snapshot"`
	CurrentSafety      json.RawMessage        `json:"current_safety"`
	PreviousSafety     []json.RawMessage      `json:"previous_safety"`
	RetainedSafety     RetainedSafetyEvidence `json:"retained_safety"`
}

// RetainedSafetyEvidence is a bounded proof of owner evidence across the MPI
// reference group. HistoryCount counts immutable safety_history versions;
// EvidenceHash also includes all current reviews. No historical clinical body
// is exposed through this summary.
type RetainedSafetyEvidence struct {
	PositiveHistory bool   `json:"positive_history"`
	HistoryCount    int64  `json:"history_count"`
	EvidenceHash    string `json:"evidence_hash"`
}
