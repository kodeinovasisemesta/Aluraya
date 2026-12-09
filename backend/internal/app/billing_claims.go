package app

import (
	mpiapi "aluraya/backend/internal/modules/mpi/api"
	"aluraya/backend/internal/modules/revenue"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"aluraya/backend/internal/platform/decimal"
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
)

type claimBillingRead struct {
	Patient         mpiapi.IdentitySnapshot      `json:"patient"`
	Lines           []revenue.BillingInvoiceLine `json:"lines"`
	Item            revenue.BillingInvoice       `json:"item"`
	Balance         revenue.BillingBalance       `json:"balance"`
	ContentHash     string                       `json:"content_hash"`
	ContentSnapshot json.RawMessage              `json:"content_snapshot"`
	PayerReceipts   []struct {
		ReceiptID string `json:"receipt_id"`
		PaymentID string `json:"payment_id"`
		NetAmount string `json:"net_amount"`
		Confirmed bool   `json:"confirmed"`
	} `json:"payer_receipts"`
}

func readClaimBilling(ctx context.Context, tx *gorm.DB, s *revenue.BillingService, facility, id string) (claimBillingRead, error) {
	var result claimBillingRead
	raw, e := s.LookupBillingInvoice(ctx, tx, facility, id)
	if e != nil {
		return result, e
	}
	e = json.Unmarshal(raw, &result)
	if e != nil {
		return result, e
	}
	if result.Item.ID != id || result.Item.FacilityID != facility || len(result.ContentHash) != 64 || result.Patient.Canonical.ID == "" {
		return result, errors.New("claim billing source reference is invalid")
	}
	return result, nil
}
func claimInvoiceReference(ctx context.Context, tx *gorm.DB, s *revenue.BillingService, facility, id string) (revenueapi.ClaimInvoiceReference, error) {
	var result revenueapi.ClaimInvoiceReference
	v, e := readClaimBilling(ctx, tx, s, facility, id)
	if e != nil {
		return result, e
	}
	payer, e := v.Item.PayerAmount.Sub(v.Balance.PayerCredit)
	if e != nil || payer.Sign() < 0 {
		return result, errors.New("claim payer liability is invalid")
	}
	guarantor := ""
	if v.Item.GuarantorID != nil {
		guarantor = *v.Item.GuarantorID
	}
	payerKind := ""
	for _, line := range v.Lines {
		if line.PayerAmount.Sign() <= 0 {
			continue
		}
		var source struct {
			Charge struct {
				PriceSnapshot revenueapi.PriceSnapshot `json:"price_snapshot"`
			} `json:"charge"`
			PackageSnapshot revenueapi.PriceSnapshot `json:"package_snapshot"`
		}
		if e = json.Unmarshal(line.SourceSnapshot, &source); e != nil {
			return result, e
		}
		price := source.Charge.PriceSnapshot
		if line.Kind == "package" {
			price = source.PackageSnapshot
		}
		var historical struct {
			ID   string `json:"id"`
			Kind string `json:"kind"`
		}
		if e = json.Unmarshal(price.PayerSnapshot, &historical); e != nil {
			return result, e
		}
		if historical.ID != guarantor || historical.Kind == "" || payerKind != "" && historical.Kind != payerKind {
			return result, errors.New("claim payer kind differs from original invoice sources")
		}
		payerKind = historical.Kind
	}
	return revenueapi.ClaimInvoiceReference{ID: v.Item.ID, EncounterID: v.Item.EncounterID, OriginalPatientID: v.Item.OriginalPatientID, CanonicalPatientID: v.Patient.Canonical.ID, GuarantorID: guarantor, PayerKind: payerKind, Version: v.Item.Version, Status: v.Item.Status, Currency: v.Item.Currency, PayerAmount: payer.String(), ContentHash: v.ContentHash, Snapshot: v.ContentSnapshot}, nil
}
func claimSettlementReference(ctx context.Context, tx *gorm.DB, s *revenue.BillingService, facility, id string) (revenueapi.ClaimSettlementReference, error) {
	var result revenueapi.ClaimSettlementReference
	v, e := readClaimBilling(ctx, tx, s, facility, id)
	if e != nil {
		return result, e
	}
	total := decimal.MustParse("0")
	ids := []string{}
	for _, r := range v.PayerReceipts {
		n, e := decimal.Parse(r.NetAmount)
		if e != nil || n.Sign() < 0 || !r.Confirmed {
			return result, errors.New("claim receipt source is not confirmed")
		}
		total, e = total.Add(n)
		if e != nil {
			return result, e
		}
		if n.Sign() > 0 {
			ids = append(ids, r.ReceiptID)
		}
	}
	if total.Cmp(v.Balance.PayerPaid) != 0 {
		return result, errors.New("payer receipt reconciliation differs from billing balance")
	}
	snapshot, _ := json.Marshal(map[string]any{"invoice_id": v.Item.ID, "content_hash": v.ContentHash, "payer_receipts": v.PayerReceipts, "net_settled": total.String(), "posting_status": "native_pending"})
	return revenueapi.ClaimSettlementReference{Amount: total.String(), ReceiptIDs: ids, Snapshot: snapshot}, nil
}
