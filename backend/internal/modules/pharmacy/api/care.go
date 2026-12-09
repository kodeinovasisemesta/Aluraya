package api

import (
	"encoding/json"
	"time"
)

// CareDispenseSource is owner evidence of reviewed and delivered output. It
// never asserts administration to a patient or grants clinical access.
type CareDispenseSource struct {
	PreparationID  string          `json:"preparation_id"`
	CaseID         string          `json:"case_id"`
	OrderID        string          `json:"order_id"`
	EncounterID    string          `json:"encounter_id"`
	PatientID      string          `json:"patient_id"`
	DrugCode       string          `json:"drug_code"`
	Dose           string          `json:"dose"`
	DoseUnit       string          `json:"dose_unit"`
	Route          string          `json:"route"`
	QuantityUnit   string          `json:"quantity_unit"`
	UsableQuantity string          `json:"usable_quantity"`
	Version        int64           `json:"version"`
	HandedAt       time.Time       `json:"handed_at"`
	Snapshot       json.RawMessage `json:"snapshot"`
}
