package api

import "time"

// BillingFinanceInput describes a proved billing event inside the caller's
// transaction. Monetary allocations are derived by Billing, never accepted as
// an assertion of GL posting or bank settlement from a browser.
type BillingFinanceInput struct {
	VerifiedProvider, ProviderEventID                                         string
	SourceKey, SourceID, Kind, Method, Party, PatientID, InvoiceID, PaymentID string
	ARMappingID                                                               string
	ReversePackageLineID                                                      string
	Amount, PatientAmount, PayerAmount, Reason, EvidenceRef                   string
	OccurredAt                                                                time.Time
}
