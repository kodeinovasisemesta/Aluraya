package api

import "time"

type DispensedDrugInput struct {
	CaseID, PreparationID, LineID, OrderID, PatientID, ServiceCode, Quantity, TariffID string
	OccurredAt                                                                         time.Time
	ContractID, GuarantorID, ServiceClassID                                            *string
}
