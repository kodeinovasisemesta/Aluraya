package api

import "time"

// These commands are internal owner contracts, never assertions accepted from
// a public client without the dispensing workflow proving the source first.
type DispenseChargeInput struct {
	CaseID, PreparationID, LineID, OrderID, PatientID, Code, Quantity, TariffID string
	OccurredAt                                                                  time.Time
	ContractID, GuarantorID, ServiceClassID                                     *string
}
type BatchActionInput struct {
	BatchID             string
	Version             int64
	Reason, EvidenceRef string
}
type DestroyInput struct {
	SourceKey, BatchID, LocationID, BaseQuantity, Reason, EvidenceRef string
	ExpectedVersion                                                   int64
}
type AdverseInput struct {
	SourceKey, PatientID, EncounterID, Summary, Description, Severity, EvidenceRef string
	OccurredAt                                                                     time.Time
}
