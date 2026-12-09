package revenue

import (
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/platform/httpserver"
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"net/http"
	"strings"
	"time"
)

const PricingPolicy = "IDR_HALF_UP_4DP_WHOLE_IDR_PER_QUOTE_V1"

type Amounts struct{ Gross, Discount, UnroundedNet, Rounding, Net, UnroundedPayer, Patient, Payer decimal.Decimal }

// Calculate applies discount and payer caps independently per quote. Every
// operation is exact fixed-scale arithmetic with an explicit half-up boundary.
func Calculate(unit, quantity, discountPercent decimal.Decimal, discountCap *decimal.Decimal, coveragePercent decimal.Decimal, coverageCap *decimal.Decimal) (Amounts, error) {
	var a Amounts
	hundred := decimal.MustParse("100")
	if unit.Sign() < 0 || quantity.Sign() <= 0 || discountPercent.Sign() < 0 || discountPercent.Cmp(hundred) > 0 || coveragePercent.Sign() < 0 || coveragePercent.Cmp(hundred) > 0 || (discountCap != nil && (discountCap.Sign() < 0 || !discountCap.IsInteger())) || (coverageCap != nil && (coverageCap.Sign() < 0 || !coverageCap.IsInteger())) {
		return a, revInvalid("Jumlah/harga/persentase/cap tidak valid.")
	}
	var e error
	if a.Gross, e = unit.Mul(quantity); e != nil {
		return a, e
	}
	if a.Discount, e = a.Gross.Percent(discountPercent); e != nil {
		return a, e
	}
	if discountCap != nil {
		a.Discount = decimal.Min(a.Discount, *discountCap)
	}
	a.Discount = decimal.Min(a.Discount, a.Gross)
	if a.UnroundedNet, e = a.Gross.Sub(a.Discount); e != nil {
		return a, e
	}
	if a.UnroundedPayer, e = a.UnroundedNet.Percent(coveragePercent); e != nil {
		return a, e
	}
	if coverageCap != nil {
		a.UnroundedPayer = decimal.Min(a.UnroundedPayer, *coverageCap)
	}
	a.UnroundedPayer = decimal.Min(a.UnroundedPayer, a.UnroundedNet)
	if a.Net, e = a.UnroundedNet.RoundIDR(); e != nil {
		return a, e
	}
	if a.Payer, e = a.UnroundedPayer.RoundIDR(); e != nil {
		return a, e
	}
	a.Payer = decimal.Min(a.Payer, a.Net)
	if a.Patient, e = a.Net.Sub(a.Payer); e != nil {
		return a, e
	}
	if a.Rounding, e = a.Net.Sub(a.UnroundedNet); e != nil {
		return a, e
	}
	return a, nil
}
func eligible(row MasterVersion, date string) bool {
	row.dates()
	return (row.Status == "active" || row.Status == "retired") && row.EffectiveFrom <= date && (row.EffectiveUntil == nil || date <= *row.EffectiveUntil) && (row.SupersededFrom == nil || date < *row.SupersededFrom)
}
func applicable(q *gorm.DB, date string) *gorm.DB {
	return q.Where("status IN ('active','retired') AND effective_from<=?::date AND (effective_until IS NULL OR effective_until>=?::date) AND (superseded_from IS NULL OR superseded_from>?::date)", date, date, date)
}
func (s *Service) Price(ctx context.Context, tx *gorm.DB, facility string, in revenueapi.PriceInput) (revenueapi.PriceSnapshot, error) {
	result := revenueapi.PriceSnapshot{}
	if tx == nil {
		return result, revInvalid("Transaksi pemanggil wajib digunakan untuk pricing.")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return result, revInvalid("Pricing memerlukan transaksi pemanggil.")
	}
	if !optionalUUID(in.TariffID) || !optionalUUID(in.PackageID) || !optionalUUID(in.ContractID) || !optionalUUID(in.GuarantorID) || !optionalUUID(in.ServiceClassID) || in.OccurredAt.IsZero() || in.OccurredAt.After(s.now().Add(5*time.Minute)) {
		return result, revInvalid("Referensi harga dan waktu kejadian harus valid, bukan kejadian masa depan.")
	}
	quantity, e := decimal.Parse(in.Quantity)
	if e != nil || quantity.Sign() <= 0 {
		return result, revInvalid("Kuantitas harus string desimal positif maksimum empat pecahan.")
	}
	date := today(in.OccurredAt)
	result.Currency = "IDR"
	result.Scale = 4
	result.Policy = PricingPolicy
	result.Quantity = quantity.String()
	result.EffectiveAt = in.OccurredAt
	result.ContractID = in.ContractID
	result.GuarantorID = in.GuarantorID
	result.ServiceClassID = in.ServiceClassID
	var contract Contract
	var payer Guarantor
	if in.ContractID != nil {
		if e = tx.WithContext(ctx).Where("id=? AND facility_id=?", *in.ContractID, facility).Take(&contract).Error; e != nil {
			return result, revInvalid("Kontrak tidak tersedia pada fasilitas ini.")
		}
		contract.dates()
		if !eligible(contract.MasterVersion, date) {
			return result, revConflict("Versi kontrak tidak berlaku pada waktu kejadian.")
		}
		if in.GuarantorID != nil && *in.GuarantorID != contract.GuarantorID {
			return result, revInvalid("Kontrak tidak sesuai penjamin.")
		}
		id := contract.GuarantorID
		result.GuarantorID = &id
		payer, e = s.guarantor(ctx, tx, facility, id)
		if e != nil {
			return result, e
		}
		result.ContractSnapshot, _ = json.Marshal(contract)
		result.PayerSnapshot, _ = json.Marshal(payer)
	} else if in.GuarantorID != nil {
		payer, e = s.guarantor(ctx, tx, facility, *in.GuarantorID)
		if e != nil {
			return result, e
		}
		if payer.Kind != "self_pay" {
			return result, revInvalid("Penjamin non-pribadi memerlukan kontrak aktif yang dipilih eksplisit.")
		}
		result.PayerSnapshot, _ = json.Marshal(payer)
	}
	class, e := s.classRef(ctx, tx, facility, in.ServiceClassID)
	if e != nil {
		return result, e
	}
	result.ClassSnapshot = class
	var unit decimal.Decimal
	if in.PackageID != nil {
		if in.TariffID != nil || in.ServiceCode != "" || in.ServiceKind != "" || !quantity.IsInteger() {
			return result, revInvalid("Paket harga tetap memakai jumlah paket bulat dan tidak dapat digabung input tarif/layanan.")
		}
		var pack Package
		if e = tx.WithContext(ctx).Where("id=? AND facility_id=?", *in.PackageID, facility).Take(&pack).Error; e != nil {
			return result, e
		}
		pack.dates()
		if !eligible(pack.MasterVersion, date) {
			return result, revConflict("Paket tidak berlaku pada waktu kejadian.")
		}
		for _, component := range pack.Components {
			if component.SourceRef == nil || component.SourceRef.ID == "" {
				return result, revConflict("Snapshot komponen paket belum disetujui.")
			}
		}
		unit = pack.Price
		result.PackageID = in.PackageID
		result.ServiceKind = "package"
		result.ServiceCode = pack.Code
		result.PackageSnapshot, _ = json.Marshal(pack)
	} else {
		var tariff Tariff
		if in.TariffID != nil {
			if e = tx.WithContext(ctx).Where("id=? AND facility_id=?", *in.TariffID, facility).Take(&tariff).Error; e != nil {
				return result, e
			}
			tariff.dates()
			if !eligible(tariff.MasterVersion, date) {
				return result, revConflict("Versi tarif tidak berlaku pada waktu kejadian.")
			}
			if (in.ServiceKind != "" && in.ServiceKind != tariff.ServiceKind) || (in.ServiceCode != "" && !strings.EqualFold(in.ServiceCode, tariff.ServiceCode)) || (tariff.ContractID != nil && !sameID(tariff.ContractID, in.ContractID)) || (tariff.ServiceClassID != nil && !sameID(tariff.ServiceClassID, in.ServiceClassID)) {
				return result, revInvalid("Tarif eksplisit tidak sesuai layanan, kelas atau kontrak.")
			}
		} else {
			if !kindValid(in.ServiceKind) || !revCode.MatchString(in.ServiceCode) {
				return result, revInvalid("Pilih tarif atau jenis/kode layanan yang valid.")
			}
			q := applicable(tx.WithContext(ctx).Where("facility_id=? AND service_kind=? AND lower(service_code)=lower(?)", facility, in.ServiceKind, in.ServiceCode), date)
			if in.ContractID == nil {
				q = q.Where("contract_id IS NULL")
			} else {
				q = q.Where("(contract_id IS NULL OR contract_id=?::uuid)", *in.ContractID)
			}
			if in.ServiceClassID == nil {
				q = q.Where("service_class_id IS NULL")
			} else {
				q = q.Where("(service_class_id IS NULL OR service_class_id=?::uuid)", *in.ServiceClassID)
			}
			if e = q.Order("(contract_id IS NOT NULL) DESC,(service_class_id IS NOT NULL) DESC,effective_from DESC,id").Take(&tariff).Error; e != nil {
				return result, e
			}
			tariff.dates()
		}
		ref, e := s.serviceRef(ctx, tx, facility, tariff.ServiceKind, tariff.ServiceCode, date)
		if e != nil {
			return result, e
		}
		_ = ref
		var frozen revenueapi.ResourceRef
		if json.Unmarshal(tariff.ServiceSnapshot, &frozen) != nil || frozen.ID == "" {
			return result, revConflict("Snapshot referensi tarif tidak tersedia.")
		}
		result.ServiceSnapshot = &frozen
		unit = tariff.Price
		result.TariffID = tariff.ID
		result.ServiceKind = tariff.ServiceKind
		result.ServiceCode = tariff.ServiceCode
		result.TariffSnapshot, _ = json.Marshal(tariff)
	}
	amounts, e := Calculate(unit, quantity, contract.DiscountPercent, contract.DiscountCap, contract.CoveragePercent, contract.CoverageCap)
	if e != nil {
		return result, revInvalid("Perhitungan melampaui presisi yang didukung atau kebijakan nominal tidak valid.")
	}
	result.UnitPrice = unit.String()
	result.GrossAmount = amounts.Gross.String()
	result.DiscountAmount = amounts.Discount.String()
	result.UnroundedNetAmount = amounts.UnroundedNet.String()
	result.RoundingAdjustment = amounts.Rounding.String()
	result.NetAmount = amounts.Net.String()
	result.UnroundedPayerAmount = amounts.UnroundedPayer.String()
	result.PatientAmount = amounts.Patient.String()
	result.PayerAmount = amounts.Payer.String()
	return result, nil
}
func (s *Service) LoadQuote(ctx context.Context, tx *gorm.DB, facility, id string) (Quote, error) {
	var q Quote
	if tx == nil || !revUUID.MatchString(id) {
		return q, revInvalid("Transaksi dan ID quote wajib valid.")
	}
	e := tx.WithContext(ctx).Where("id=? AND facility_id=?", id, facility).Take(&q).Error
	return q, e
}
func (s *Service) quoteHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := revPrincipal(w, r)
	if !ok {
		return
	}
	var in revenueapi.PriceInput
	if !revDecode(w, r, &in) {
		return
	}
	var quote Quote
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		snapshot, e := s.Price(r.Context(), tx, p.FacilityID, in)
		if e != nil {
			return e
		}
		id, e := audit.NewID()
		if e != nil {
			return e
		}
		now := s.now()
		quote = Quote{ID: id, FacilityID: p.FacilityID, Snapshot: snapshot, CreatedBy: p.ID, CreatedAt: now, ExpiresAt: now.Add(15 * time.Minute)}
		if e = tx.Create(&quote).Error; e != nil {
			return e
		}
		return s.event(r.Context(), tx, p, "revenue.quote.created", "quote", id, httpserver.RequestID(r.Context()))
	})
	if e != nil {
		revFailure(w, e)
		return
	}
	revRespond(w, 201, map[string]any{"quote": quote})
}
func (s *Service) getQuoteHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := revPrincipal(w, r)
	if !ok {
		return
	}
	quote, e := s.LoadQuote(r.Context(), s.db, p.FacilityID, r.PathValue("id"))
	if e != nil {
		revFailure(w, e)
		return
	}
	if e = s.event(r.Context(), s.db, p, "revenue.quote.read", "quote", quote.ID, httpserver.RequestID(r.Context())); e != nil {
		revFailure(w, e)
		return
	}
	revRespond(w, 200, map[string]any{"quote": quote})
}
