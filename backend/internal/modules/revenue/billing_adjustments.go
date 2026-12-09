package revenue

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	amount "aluraya/backend/internal/platform/decimal"
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"math/big"
	"strings"
)

type BillingAdjustmentInput struct {
	BillingAction
	InvoiceID        string  `json:"invoice_id"`
	Kind             string  `json:"kind"`
	PatientAmount    string  `json:"patient_amount"`
	PayerAmount      string  `json:"payer_amount"`
	PharmacyReturnID *string `json:"pharmacy_return_id"`
	ValuationPolicy  string  `json:"valuation_policy"`
}
type billingReturn struct {
	ID                string `json:"id"`
	OriginalPatientID string `json:"original_patient_id"`
	ChargeID          string `json:"charge_id"`
	Quantity          string `json:"quantity"`
	IssuedQuantity    string `json:"issued_quantity"`
	FinancialStatus   string `json:"financial_status"`
}

func bProportion(value, quantity, total amount.Decimal) (amount.Decimal, error) {
	if value.Sign() < 0 || quantity.Sign() < 0 || total.Sign() <= 0 || quantity.Cmp(total) > 0 {
		return amount.Decimal{}, bInvalid("Proporsi retur tidak sah.")
	}
	a, _ := new(big.Rat).SetString(value.String())
	q, _ := new(big.Rat).SetString(quantity.String())
	t, _ := new(big.Rat).SetString(total.String())
	a.Mul(a, q)
	a.Quo(a, t)
	n, d := a.Num(), a.Denom()
	whole, rem := new(big.Int), new(big.Int)
	whole.QuoRem(n, d, rem)
	if new(big.Int).Mul(rem, big.NewInt(2)).Cmp(d) >= 0 {
		whole.Add(whole, big.NewInt(1))
	}
	v, e := amount.Parse(whole.String())
	if e != nil {
		return v, bInvalid("Proporsi retur melampaui batas nominal.")
	}
	return v, nil
}
func (s *BillingService) returnValuation(ctx context.Context, tx *gorm.DB, p identityapi.Principal, invoice BillingInvoice, id, policy string, patient, payer amount.Decimal, exclude string, preview bool) (json.RawMessage, error) {
	if s.ports.LookupReturn == nil || s.ports.RecordReturnDecision == nil || !revUUID.MatchString(id) {
		return nil, bUnavailable("Kontrak financial review retur belum tersedia.")
	}
	raw, e := s.ports.LookupReturn(ctx, tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	var source billingReturn
	if json.Unmarshal(raw, &source) != nil || source.ID != id || !revUUID.MatchString(source.ChargeID) || source.FinancialStatus != "pending_review" {
		return nil, bConflict("Retur tidak lagi menunggu financial review atau bukti tidak lengkap.")
	}
	resolved, e := s.ports.MPIResolver.ResolveReference(ctx, tx, p.FacilityID, invoice.OriginalPatientID)
	if e != nil {
		return nil, e
	}
	if e = s.samePatient(ctx, tx, p.FacilityID, source.OriginalPatientID, resolved.CanonicalPatientID); e != nil {
		return nil, e
	}
	qty, e := amount.Parse(source.Quantity)
	if e != nil || qty.Sign() <= 0 {
		return nil, bConflict("Jumlah retur sumber tidak sah.")
	}
	issued, e := amount.Parse(source.IssuedQuantity)
	if e != nil || issued.Sign() <= 0 || qty.Cmp(issued) > 0 {
		return nil, bConflict("Jumlah issue sumber tidak sah.")
	}
	var charged Charge
	if e = tx.Where("facility_id=? AND id=? AND kind='charge'", p.FacilityID, source.ChargeID).Take(&charged).Error; e != nil {
		return nil, e
	}
	cq, ce := amount.Parse(charged.Quantity)
	if ce != nil || cq.Cmp(issued) != 0 || charged.SourceDomain != "pharmacy.dispensing" || charged.PriceSnapshot.ServiceKind != "drug" {
		return nil, bConflict("Retur harus terikat pada jumlah baris charge obat aktual yang sama.")
	}
	var binding BillingBinding
	if e = tx.Where("facility_id=? AND charge_id=? AND invoice_id=? AND active", p.FacilityID, source.ChargeID, invoice.ID).Take(&binding).Error; e != nil {
		return nil, bConflict("Charge retur tidak terikat pada invoice ini.")
	}
	var line BillingInvoiceLine
	if binding.PackageGroupID != nil {
		if policy != "manual_package" && !preview {
			return nil, bConflict("Retur bahan paket memerlukan valuation_policy manual_package dan penilaian nominal eksplisit oleh dua petugas.")
		}
		if e = tx.Where("facility_id=? AND invoice_id=? AND package_group_id=?", p.FacilityID, invoice.ID, *binding.PackageGroupID).Take(&line).Error; e != nil {
			return nil, e
		}
		var prior struct{ Patient, Payer amount.Decimal }
		if e = tx.Model(&BillingAdjustment{}).Select("COALESCE(sum(patient_amount),0)::numeric(20,4) AS patient,COALESCE(sum(payer_amount),0)::numeric(20,4) AS payer").Where("facility_id=? AND invoice_id=? AND status='approved' AND return_snapshot->>'package_group_id'=? AND id<>?::uuid", p.FacilityID, invoice.ID, *binding.PackageGroupID, exclude).Scan(&prior).Error; e != nil {
			return nil, e
		}
		maxPatient, e := bSub(line.PatientAmount, prior.Patient)
		if e != nil {
			return nil, e
		}
		maxPayer, e := bSub(line.PayerAmount, prior.Payer)
		if e != nil {
			return nil, e
		}
		if !preview && (patient.Cmp(maxPatient) > 0 || payer.Cmp(maxPayer) > 0) {
			return nil, bConflict("Kredit manual melebihi sisa liabilitas pihak pada grup paket.")
		}
		var data map[string]any
		_ = json.Unmarshal(raw, &data)
		data["valuation_policy"] = "manual_package"
		data["package_group_id"] = *binding.PackageGroupID
		data["patient_amount"] = patient
		data["payer_amount"] = payer
		data["manual_valuation_required"] = true
		data["maximum_patient_amount"] = maxPatient
		data["maximum_payer_amount"] = maxPayer
		return bRaw(data), nil
	}
	if policy != "" && policy != "proportional_source" {
		return nil, bInvalid("Valuation policy sumber langsung harus proportional_source.")
	}
	if e = tx.Where("facility_id=? AND invoice_id=? AND charge_id=?", p.FacilityID, invoice.ID, source.ChargeID).Take(&line).Error; e != nil {
		return nil, e
	}
	var prior []BillingAdjustment
	if e = tx.Where("facility_id=? AND invoice_id=? AND status='approved' AND return_snapshot->>'charge_id'=? AND id<>?::uuid", p.FacilityID, invoice.ID, source.ChargeID, exclude).Find(&prior).Error; e != nil {
		return nil, e
	}
	var previousQuantity, previousPatient, previousPayer amount.Decimal
	for _, a := range prior {
		var old billingReturn
		if e = json.Unmarshal(a.ReturnSnapshot, &old); e != nil {
			return nil, e
		}
		q, e := amount.Parse(old.Quantity)
		if e != nil {
			return nil, e
		}
		previousQuantity, e = previousQuantity.Add(q)
		if e != nil {
			return nil, e
		}
		previousPatient, e = previousPatient.Add(a.PatientAmount)
		if e != nil {
			return nil, e
		}
		previousPayer, e = previousPayer.Add(a.PayerAmount)
		if e != nil {
			return nil, e
		}
	}
	total, e := previousQuantity.Add(qty)
	if e != nil || total.Cmp(issued) > 0 {
		return nil, bConflict("Total retur yang dinilai melebihi jumlah issue asli.")
	}
	expectedPatient, e := bProportion(line.PatientAmount, total, issued)
	if e != nil {
		return nil, e
	}
	expectedPatient, e = bSub(expectedPatient, previousPatient)
	if e != nil {
		return nil, e
	}
	expectedPayer, e := bProportion(line.PayerAmount, total, issued)
	if e != nil {
		return nil, e
	}
	expectedPayer, e = bSub(expectedPayer, previousPayer)
	if e != nil {
		return nil, e
	}
	if !preview && (patient.Cmp(expectedPatient) != 0 || payer.Cmp(expectedPayer) != 0) {
		return nil, bConflict("Nilai kredit retur harus sama dengan proporsi kumulatif sumber (half-up IDR); periksa preview valuasi retur.")
	}
	var data map[string]any
	_ = json.Unmarshal(raw, &data)
	data["valuation_policy"] = "proportional_source"
	data["patient_amount"] = expectedPatient
	data["payer_amount"] = expectedPayer
	data["manual_valuation_required"] = false
	return bRaw(data), nil
}
func (s *BillingService) adjustment(ctx context.Context, tx *gorm.DB, fac, id string) (BillingAdjustment, error) {
	var v BillingAdjustment
	if !revUUID.MatchString(id) {
		return v, bInvalid("ID adjustment wajib UUID.")
	}
	e := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=?", fac, id).Take(&v).Error
	return v, e
}
func (s *BillingService) createAdjustment(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in BillingAdjustmentInput, req string) (any, error) {
	invoice, _, e := s.invoicePatient(ctx, tx, p, in.InvoiceID, in.BillingContext)
	if e != nil {
		return nil, e
	}
	if in.Version > 0 {
		if e = bVersion(invoice.Version, in.Version); e != nil {
			return nil, e
		}
	}
	if e = bEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if in.Kind != "discount" && in.Kind != "credit" && in.Kind != "void" {
		return nil, bInvalid("Jenis adjustment tidak sah.")
	}
	if invoice.Status == "void" || in.Kind != "void" && invoice.Status != "issued" {
		return nil, bConflict("Adjustment memerlukan invoice issued; void juga dapat membatalkan draft.")
	}
	// Facility advisory lock and the invoice row lock serialize concurrent
	// request/issue paths; existing duplicate legacy proposals remain readable.
	if in.Kind == "void" {
		var pending int64
		if e = tx.Model(&BillingAdjustment{}).Where("facility_id=? AND invoice_id=? AND kind='void' AND status='pending'", p.FacilityID, invoice.ID).Count(&pending).Error; e != nil {
			return nil, e
		}
		if pending > 0 {
			return nil, bConflict("Sudah ada pengajuan pembatalan yang menunggu review.")
		}
	}
	patient, payer := amount.Decimal{}, amount.Decimal{}
	if in.Kind != "void" {
		patient, e = bMoney(in.PatientAmount, true)
		if e != nil {
			return nil, e
		}
		payer, e = bMoney(in.PayerAmount, true)
		if e != nil {
			return nil, e
		}
		if patient.IsZero() && payer.IsZero() && in.PharmacyReturnID == nil {
			return nil, bInvalid("Kredit/diskon harus bernilai positif.")
		}
	}
	snapshot := bRaw(map[string]any{})
	if in.PharmacyReturnID != nil {
		if in.Kind != "credit" {
			return nil, bInvalid("Retur hanya dapat ditaut ke credit note.")
		}
		snapshot, e = s.returnValuation(ctx, tx, p, invoice, *in.PharmacyReturnID, in.ValuationPolicy, patient, payer, "00000000-0000-0000-0000-000000000000", false)
		if e != nil {
			return nil, e
		}
	}
	balance, e := s.balance(ctx, tx, invoice)
	if e != nil {
		return nil, e
	}
	remainingPatient, e := bSub(invoice.PatientAmount, balance.PatientCredit)
	if e != nil {
		return nil, e
	}
	remainingPayer, e := bSub(invoice.PayerAmount, balance.PayerCredit)
	if e != nil {
		return nil, e
	}
	if patient.Cmp(remainingPatient) > 0 || payer.Cmp(remainingPayer) > 0 {
		return nil, bConflict("Kredit melebihi nilai pihak pada invoice setelah koreksi terdahulu.")
	}
	v := BillingAdjustment{ID: bID(), FacilityID: p.FacilityID, InvoiceID: invoice.ID, Kind: in.Kind, PatientAmount: patient, PayerAmount: payer, PharmacyReturnID: in.PharmacyReturnID, ReturnSnapshot: snapshot, Status: "pending", Version: 1, Reason: in.Reason, EvidenceRef: in.EvidenceRef, FinanceSnapshot: bRaw(map[string]any{}), CreatedBy: p.ID, CreatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	if _, e = s.patient(ctx, tx, p, in.BillingContext, "adjustment:"+v.ID); e != nil {
		return nil, e
	}
	e = s.event(ctx, tx, p, "adjustment_requested", "adjustment", v.ID, v.Version, v, req)
	return map[string]any{"item": v}, e
}
func (s *BillingService) decideAdjustment(ctx context.Context, tx *gorm.DB, p identityapi.Principal, id, action string, in BillingAction, req string) (any, error) {
	v, e := s.adjustment(ctx, tx, p.FacilityID, id)
	if e != nil {
		return nil, e
	}
	invoice, _, e := s.invoicePatient(ctx, tx, p, v.InvoiceID, in.BillingContext)
	if e != nil {
		return nil, e
	}
	if e = bVersion(v.Version, in.Version); e != nil {
		return nil, e
	}
	if e = bEvidence(in.Reason, in.EvidenceRef); e != nil {
		return nil, e
	}
	if v.Status != "pending" {
		return nil, bConflict("Adjustment telah diputuskan.")
	}
	if v.CreatedBy == p.ID {
		return nil, bForbidden("Adjustment memerlukan reviewer berbeda.")
	}
	if action == "approve" {
		if invoice.Status == "void" || v.Kind != "void" && invoice.Status != "issued" {
			return nil, bConflict("Invoice tidak lagi dapat dikoreksi.")
		}
		var pending int64
		if e = tx.Model(&BillingPayment{}).Where("facility_id=? AND invoice_id=? AND status IN('pending','dispatching','unknown')", p.FacilityID, invoice.ID).Count(&pending).Error; e != nil {
			return nil, e
		}
		if pending > 0 {
			return nil, bConflict("Rekonsiliasi pembayaran pending/unknown sebelum mengubah kewajiban invoice.")
		}
		balance, e := s.balance(ctx, tx, invoice)
		if e != nil {
			return nil, e
		}
		if v.Kind == "void" {
			var movements int64
			if e = tx.Model(&BillingAllocation{}).Where("facility_id=? AND invoice_id=?", p.FacilityID, invoice.ID).Count(&movements).Error; e != nil {
				return nil, e
			}
			if movements > 0 || balance.PatientCredit.Sign() > 0 || balance.PayerCredit.Sign() > 0 {
				return nil, bConflict("Invoice dengan alokasi uang/kredit memerlukan credit note dan refund, bukan void.")
			}
			if invoice.Status == "issued" {
				var lines []BillingInvoiceLine
				if e = tx.Where("facility_id=? AND invoice_id=? AND kind='package'", p.FacilityID, invoice.ID).Find(&lines).Error; e != nil {
					return nil, e
				}
				for _, line := range lines {
					var group BillingPackageGroup
					if e = json.Unmarshal(line.SourceSnapshot, &group); e != nil {
						return nil, e
					}
					patient, _ := group.PatientDelta.Neg()
					payer, _ := group.PayerDelta.Neg()
					if patient.Sign() != 0 || payer.Sign() != 0 {
						proof, e := s.finance(ctx, tx, p, "package_adjustment", "internal", "split", invoice.OriginalPatientID, invoice.ID, "", v.ID+":"+line.ID, patient, payer, in.Reason, in.EvidenceRef, req, s.now())
						if e != nil {
							return nil, e
						}
						var proofs []json.RawMessage
						_ = json.Unmarshal(v.FinanceSnapshot, &proofs)
						proofs = append(proofs, proof)
						v.FinanceSnapshot = bRaw(proofs)
					}
				}
			}
			invoice.Status = "void"
			invoice.VoidedBy = &p.ID
			invoice.VoidedAt = ptrTime(s.now())
			if e = s.releaseBindings(ctx, tx, p.FacilityID, &invoice.ID, nil); e != nil {
				return nil, e
			}
		} else {
			rp, e := bSub(invoice.PatientAmount, balance.PatientCredit)
			if e != nil {
				return nil, e
			}
			ry, e := bSub(invoice.PayerAmount, balance.PayerCredit)
			if e != nil {
				return nil, e
			}
			if v.PatientAmount.Cmp(rp) > 0 || v.PayerAmount.Cmp(ry) > 0 {
				return nil, bConflict("Sisa nilai kredit berubah; buat pengajuan baru.")
			}
			if v.PharmacyReturnID != nil {
				var source map[string]any
				_ = json.Unmarshal(v.ReturnSnapshot, &source)
				policy, _ := source["valuation_policy"].(string)
				current, e := s.returnValuation(ctx, tx, p, invoice, *v.PharmacyReturnID, policy, v.PatientAmount, v.PayerAmount, v.ID, false)
				if e != nil {
					return nil, e
				}
				if bHash(current) != bHash(v.ReturnSnapshot) {
					return nil, bConflict("Bukti/valuasi retur berubah; ajukan ulang.")
				}
			}
			if v.PatientAmount.Sign() > 0 || v.PayerAmount.Sign() > 0 {
				v.FinanceSnapshot, e = s.finance(ctx, tx, p, "credit", "internal", "split", invoice.OriginalPatientID, invoice.ID, "", v.ID, v.PatientAmount, v.PayerAmount, v.Reason, v.EvidenceRef, req, s.now())
				if e != nil {
					return nil, e
				}
			}
			if v.PharmacyReturnID != nil {
				if _, e = s.ports.RecordReturnDecision(ctx, tx, p.FacilityID, *v.PharmacyReturnID, v.ID, p.ID, req); e != nil {
					return nil, e
				}
			}
		}
		v.Status = "approved"
		if e = s.touchInvoice(ctx, tx, &invoice); e != nil {
			return nil, e
		}
	} else {
		v.Status = "rejected"
	}
	v.Version++
	v.ReviewedBy = &p.ID
	v.ReviewedAt = ptrTime(s.now())
	v.DecisionReason = in.Reason
	v.DecisionEvidence = in.EvidenceRef
	if e = tx.Save(&v).Error; e != nil {
		return nil, e
	}
	if e = s.event(ctx, tx, p, "adjustment_"+action, "adjustment", v.ID, v.Version, v, req); e != nil {
		return nil, e
	}
	bal, e := s.balance(ctx, tx, invoice)
	return map[string]any{"item": v, "invoice": invoice, "balance": bal}, e
}

var _ = strings.TrimSpace
