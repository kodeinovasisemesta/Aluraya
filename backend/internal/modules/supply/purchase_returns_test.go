package supply

import (
	"testing"
	"time"
)

func TestPurchaseReturnInput(t *testing.T) {
	now := time.Now().UTC()
	valid := purchaseReturnInput{ReceiptID: id(), Quantity: "1.025", Reference: " rt/01 ", OccurredAt: now,
		Reason: "  Kelebihan pengiriman ", EvidenceRef: " Bukti serah terima "}
	amount, err := valid.validate(now)
	if err != nil || amount.String() != "1.0250" || valid.Reference != "RT/01" || valid.Reason != "Kelebihan pengiriman" || valid.EvidenceRef != "Bukti serah terima" {
		t.Fatalf("unexpected normalized return %+v %v (%v)", valid, amount, err)
	}
	for name, change := range map[string]func(*purchaseReturnInput){
		"invalid receipt":   func(v *purchaseReturnInput) { v.ReceiptID = "missing" },
		"invalid reference": func(v *purchaseReturnInput) { v.Reference = "RT 01" },
		"zero":              func(v *purchaseReturnInput) { v.Quantity = "0" },
		"negative":          func(v *purchaseReturnInput) { v.Quantity = "-1" },
		"precision":         func(v *purchaseReturnInput) { v.Quantity = "0.00001" },
		"future":            func(v *purchaseReturnInput) { v.OccurredAt = now.Add(time.Second) },
		"no date":           func(v *purchaseReturnInput) { v.OccurredAt = time.Time{} },
		"short reason":      func(v *purchaseReturnInput) { v.Reason = "   kurang   " },
		"no proof":          func(v *purchaseReturnInput) { v.EvidenceRef = "" },
	} {
		t.Run(name, func(t *testing.T) {
			input := valid
			change(&input)
			if _, err := input.validate(now); err == nil {
				t.Error("invalid return accepted")
			}
		})
	}
}
