package finance

import (
	"testing"
	"time"
)

func TestSupplierSubmissionNormalization(t *testing.T) {
	const first = "A0000000-0000-0000-0000-000000000001"
	const second = "b0000000-0000-0000-0000-000000000002"
	// Midnight in Jakarta falls on the previous UTC calendar day.
	now := time.Date(2026, 12, 14, 17, 0, 0, 0, time.UTC)
	invoice := func() supplierSubmission {
		return supplierSubmission{Kind: "supplier_invoice", MovementIDs: []string{second, first}, RequestKey: first, Reference: "INV/12-01", EvidenceRef: "SYN-RECEIPTS",
			SupplierCode: "FOO", SupplierName: "Vendor test", InvoiceDate: "2026-12-15", DueDate: "2026-12-15", PayableAccount: "AP", Amount: "0.0001"}
	}
	a := invoice()
	if err := a.normalize(now); err != nil {
		t.Fatal(err)
	}
	b := invoice()
	b.MovementIDs = []string{first, second}
	if err := b.normalize(now); err != nil {
		t.Fatal(err)
	}
	h1, _ := digest(a)
	h2, _ := digest(b)
	if h1 != h2 || a.Amount != "0.0001" {
		t.Fatal("selection order must not change request or exact value")
	}
	for name, mutate := range map[string]func(*supplierSubmission){
		"duplicate":               func(d *supplierSubmission) { d.MovementIDs = []string{first, a.MovementIDs[0]} },
		"future":                  func(d *supplierSubmission) { d.InvoiceDate = "2026-12-16"; d.DueDate = d.InvoiceDate },
		"invalid civil date":      func(d *supplierSubmission) { d.DueDate = "2027-02-29" },
		"zero":                    func(d *supplierSubmission) { d.Amount = "0" },
		"overflow":                func(d *supplierSubmission) { d.Amount = "10000000000000000" },
		"payment data on invoice": func(d *supplierSubmission) { d.CashAccountID = first },
		"extra fields on payment": func(d *supplierSubmission) {
			d.Kind = "supplier_payment"
			d.MovementIDs = nil
			d.CashAccountID = first
			d.InvoiceID = second
			d.PaidAt = now.Format(time.RFC3339)
		},
		"multiline proof": func(d *supplierSubmission) { d.EvidenceRef = "test-line\nnext" },
		"empty correction": func(d *supplierSubmission) {
			*d = supplierSubmission{Kind: "price_correction", MovementIDs: []string{first}, RequestKey: second, Reference: "X", EvidenceRef: "SYN-RECEIPTS", Amount: "2", PreviousAmount: "2.0000"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			invalid := invoice()
			mutate(&invalid)
			if invalid.normalize(now) == nil {
				t.Fatal("expected validation error")
			}
		})
	}
	payment := supplierSubmission{Kind: "supplier_payment", RequestKey: first, InvoiceID: second, StatementID: first, CashAccountID: second, Reference: "_LEGACY-1", Amount: "12", EvidenceRef: "SYN-BANK-STATEMENT", PaidAt: "2026-12-15T00:00:00+07:00"}
	if err := payment.normalize(now); err != nil || payment.PaidAt != "2026-12-14T17:00:00Z" || payment.Amount != "12.0000" {
		t.Fatalf("valid outgoing bank evidence: %+v %v", payment, err)
	}
	payment.PaidAt = "2026-12-15T00:00:01+07:00"
	if payment.normalize(now) == nil {
		t.Fatal("future payment accepted")
	}
}
