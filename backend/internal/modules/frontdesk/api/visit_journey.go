package api

import "time"

// VisitJourney contains only permitted projections. Omitted sections or
// modalities cannot be inferred to be empty, complete or paid.
type VisitJourney struct {
	Orders  []VisitOrderGroup `json:"orders,omitempty"`
	Billing *VisitBilling     `json:"billing,omitempty"`
	Finance *VisitFinance     `json:"finance,omitempty"`
	Care    *VisitCareItems   `json:"care_items,omitempty"`
}

// VisitCareItems lists procedures and consumables recorded by nurses on an
// IGD or inpatient episode. Cancelled rows are counted, not listed.
type VisitCareItems struct {
	Procedures  int             `json:"procedures"`
	Consumables int             `json:"consumables"`
	Cancelled   int             `json:"cancelled"`
	Unpriced    int             `json:"unpriced"`
	Items       []VisitCareItem `json:"items"`
}

type VisitCareItem struct {
	Kind       string    `json:"kind"`
	Name       string    `json:"name"`
	Quantity   string    `json:"quantity"`
	Unit       string    `json:"unit"`
	OccurredAt time.Time `json:"occurred_at"`
	Priced     bool      `json:"priced"`
}

type VisitOrderGroup struct {
	Kind      string `json:"kind"`
	Total     int    `json:"total"`
	Completed int    `json:"completed"`
	Cancelled int    `json:"cancelled"`
	Draft     int    `json:"draft"`
}

type VisitBilling struct {
	PendingProceduresCount int            `json:"pending_procedures_count"`
	PendingCareCount       int            `json:"pending_care_count"`
	ChargeCount            int            `json:"charge_count"`
	UnbilledCount          int            `json:"unbilled_count"`
	Invoices               []VisitInvoice `json:"invoices"`
}

type VisitInvoice struct {
	ID            string         `json:"id"`
	Number        string         `json:"number"`
	Status        string         `json:"status"`
	NetAmount     string         `json:"net_amount"`
	PatientDue    string         `json:"patient_due"`
	PayerDue      string         `json:"payer_due"`
	PaymentStatus string         `json:"payment_status"`
	Receipts      []VisitReceipt `json:"receipts"`
}

type VisitReceipt struct {
	ID        string `json:"id"`
	PaymentID string `json:"payment_id"`
	Number    string `json:"number"`
	Amount    string `json:"amount"`
	Method    string `json:"method"`
	Party     string `json:"party"`
}

type VisitFinance struct {
	Sources    []VisitJournalSource `json:"sources"`
	CashTotal  int                  `json:"cash_total"`
	CashLinked int                  `json:"cash_linked"`
}

type VisitJournalSource struct {
	SourceKind string `json:"source_kind"`
	SourceID   string `json:"source_id"`
	Status     string `json:"status"`
	JournalID  string `json:"journal_id,omitempty"`
	EntryID    string `json:"entry_id,omitempty"`
	ReversalID string `json:"reversal_id,omitempty"`
	TotalDR    string `json:"total_dr,omitempty"`
	TotalCR    string `json:"total_cr,omitempty"`
}
