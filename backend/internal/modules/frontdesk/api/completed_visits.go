package api

import (
	"encoding/json"
	"time"
)

// CompletedVisit is a visit (outpatient, IGD or inpatient) whose
// administrative flow is complete (C2). Billing uses it to list visits ready for a draft invoice.
type CompletedVisit struct {
	EncounterID       string          `json:"encounter_id"`
	EncounterKind     string          `json:"encounter_kind"`
	OriginalPatientID string          `json:"original_patient_id"`
	PatientSnapshot   json.RawMessage `json:"patient_snapshot"`
	ServiceDate       string          `json:"service_date"`
	CompletedAt       time.Time       `json:"completed_at"`
}
