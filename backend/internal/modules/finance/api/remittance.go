package api

import (
	"context"
	"errors"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/platform/decimal"
	"gorm.io/gorm"
)

// PayerInvoice contains no patient identity, clinical facts or internal invoice
// payload. All amounts are scoped to the named payer only.
type PayerInvoice struct {
	Available      decimal.Decimal
	Reserved       decimal.Decimal
	ClaimStatus    string
	ClaimRemaining *decimal.Decimal
}

type PayerInvoices interface {
	LookupPayerInvoices(context.Context, *gorm.DB, string, string, []string) (map[string]PayerInvoice, error)
}

var ErrTransferIneligible = errors.New("invoice no longer eligible for payer transfer")

type TransferAllocation struct {
	Number string `json:"invoice_number"`
	Amount string `json:"amount"`
}
type PayerTransfer struct {
	TransferID, GuarantorCode, EvidenceRef, RequestID string
	ReceivedAt                                        time.Time
	Items                                             []TransferAllocation
}
type TransferReceipt struct {
	Number, PaymentID, ReceiptNumber string
}

// PayerBankReceiver is the transactional Billing boundary. Only the owning
// Finance workflow may supply a reviewed statement. A failure rolls back all
// invoices, receipts, allocations, and settlement intents in the same transaction.
type PayerBankReceiver interface {
	ReceivePayerTransfer(context.Context, *gorm.DB, identityapi.Principal, PayerTransfer) ([]TransferReceipt, error)
}
