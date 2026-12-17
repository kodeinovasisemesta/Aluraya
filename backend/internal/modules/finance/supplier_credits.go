package finance

import (
	"gorm.io/gorm"
	"time"
)

// Only approved and valued physical returns can support a vendor credit.
// A rejected proposal releases the return for resubmission, never for payment.
type creditCandidate struct {
	ReturnID         string    `json:"return_id"`
	Reference        string    `json:"reference"`
	ReceiptID        string    `json:"receipt_id"`
	ReceiptNumber    string    `json:"receipt_number"`
	PoNumber         string    `json:"po_number"`
	InvoiceReference string    `json:"invoice_reference"`
	SupplierName     string    `json:"supplier_name"`
	ItemName         string    `json:"item_name"`
	BatchCode        string    `json:"batch_code"`
	Quantity         string    `json:"quantity"`
	Amount           string    `json:"amount"`
	PayableAccount   string    `json:"payable_account"`
	ClearingAccount  string    `json:"clearing_account"`
	OccurredAt       time.Time `json:"occurred_at"`
}

func creditCandidates(tx *gorm.DB, facility, receiptID, search string) *gorm.DB {
	q := tx.Table("supply.purchase_returns r").
		Select(`r.id AS return_id,r.receipt_id,r.reference,r.quantity,r.amount,r.occurred_at,p.receipt_number,p.po_number,p.item_name,
 p.batch_code,d.reference AS invoice_reference,d.supplier_name,ap.code AS payable_account,cl.code AS clearing_account`).
		Joins("JOIN supply.procurement_receipts p ON p.facility_id=r.facility_id AND p.receipt_id=r.receipt_id").
		Joins("JOIN finance.inventory_valuations v ON v.facility_id=r.facility_id AND v.movement_id=r.movement_id AND v.status='approved'").
		Joins("JOIN finance.supplier_documents d ON d.facility_id=r.facility_id AND d.id=r.invoice_id").
		Joins("JOIN finance.accounts ap ON ap.id=d.credit_account_id AND ap.facility_id=d.facility_id").
		Joins("JOIN finance.accounts cl ON cl.id=d.debit_account_id AND cl.facility_id=d.facility_id").
		Where(`r.facility_id=? AND r.status='approved' AND NOT EXISTS (SELECT FROM finance.supplier_documents c
   WHERE c.facility_id=r.facility_id AND c.return_id=r.id AND c.status<>'returned')`, facility)
	if receiptID != "" {
		q = q.Where("r.receipt_id=?", receiptID)
	}
	if search != "" {
		q = q.Where("strpos(lower(concat_ws(' ',r.reference,p.po_number,p.receipt_number,d.reference,d.supplier_name)),lower(?))>0", search)
	}
	return q.Order("r.created_at DESC,r.id")
}
