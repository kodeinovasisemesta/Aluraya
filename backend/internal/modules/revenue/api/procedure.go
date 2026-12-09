package api

import "time"

// ProcedureCharge carries the verified facts from the clinical owner to Revenue.
type ProcedureCharge struct {
	PatientID      string
	SourceID       string
	ServiceCode    string
	Quantity       string
	TariffID       string
	ContractID     *string
	GuarantorID    *string
	ServiceClassID *string
	OccurredAt     time.Time
}
