package api

import "time"

// ProcedureCharge carries the verified facts from the clinical owner to Revenue.
type ProcedureCharge struct {
	OrderID         string
	AutoTariffToken *string
	PatientID       string
	SourceID        string
	ServiceCode     string
	Quantity        string
	TariffID        string
	ContractID      *string
	GuarantorID     *string
	ServiceClassID  *string
	OccurredAt      time.Time
	// Empty for doctor procedures (care.procedure); care.nursing_procedure
	// for procedures recorded by a nurse on an IGD or inpatient episode;
	// care.consumable_use for BHP/alkes a nurse used from unit stock, priced
	// with tariffs of kind "consumable" on the Supply item code.
	SourceDomain string
}

// ProcedureTariffPreview is a read-only calculation, with no quote or posting.
// The token identifies the exact calculation to revalidate on performance.
type ProcedureTariffPreview struct {
	TariffID      string `json:"tariff_id"`
	UnitPrice     string `json:"unit_price"`
	NetAmount     string `json:"net_amount"`
	PatientAmount string `json:"patient_amount"`
	PayerAmount   string `json:"payer_amount"`
	Token         string `json:"token"`
}
