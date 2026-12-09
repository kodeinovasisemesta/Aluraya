package api

import (
	"encoding/json"
	"time"
)

type ResultPublication struct {
	CaseID            string          `json:"case_id"`
	OrderID           string          `json:"order_id"`
	EncounterID       string          `json:"encounter_id"`
	OriginalPatientID string          `json:"original_patient_id"`
	Kind              string          `json:"kind"`
	Accession         string          `json:"accession"`
	ResultID          string          `json:"result_id"`
	Revision          int64           `json:"revision"`
	Content           json.RawMessage `json:"content"`
	SHA256            string          `json:"sha256"`
	ReleasedAt        time.Time       `json:"released_at"`
	ValidatorSnapshot json.RawMessage `json:"validator_snapshot"`
	AmendmentReason   string          `json:"amendment_reason"`
}
type ChargeInput struct {
	CaseID, OrderID, PatientID, Code, Quantity, TariffID string
	OccurredAt                                           time.Time
	ContractID, GuarantorID, ServiceClassID              *string
}
