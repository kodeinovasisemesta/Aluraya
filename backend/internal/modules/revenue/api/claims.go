package api

import "encoding/json"

// ClaimInvoiceReference is a caller-transaction owner read. ContentHash and
// Snapshot describe the invoice's current financial content, excluding mutable
// payment balances; a payment must not invalidate an already reviewed packet.
type ClaimInvoiceReference struct {
	ID                 string          `json:"id"`
	EncounterID        string          `json:"encounter_id"`
	OriginalPatientID  string          `json:"original_patient_id"`
	CanonicalPatientID string          `json:"canonical_patient_id"`
	GuarantorID        string          `json:"guarantor_id"`
	PayerKind          string          `json:"payer_kind"`
	Version            int64           `json:"version"`
	Status             string          `json:"status"`
	Currency           string          `json:"currency"`
	PayerAmount        string          `json:"payer_amount"`
	ContentHash        string          `json:"content_hash"`
	Snapshot           json.RawMessage `json:"snapshot"`
}

// ClaimSettlementReference contains only confirmed payer-side receipts net of
// refunds for one invoice. Patient receipts are not insurer settlement.
type ClaimSettlementReference struct {
	Amount     string          `json:"amount"`
	ReceiptIDs []string        `json:"receipt_ids"`
	Snapshot   json.RawMessage `json:"snapshot"`
}
