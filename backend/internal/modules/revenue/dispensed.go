package revenue

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/decimal"
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"strings"
	"time"
)

type dispensedReceipt struct {
	FacilityID  string
	SourceKey   string
	PayloadHash string
	Result      json.RawMessage `gorm:"type:jsonb"`
	CreatedAt   time.Time
}

func (dispensedReceipt) TableName() string { return "revenue.dispensed_drug_receipts" }
func (s *Service) CaptureDispensedDrug(ctx context.Context, tx *gorm.DB, facility string, in revenueapi.DispensedDrugInput, actor, request string) (revenueapi.ChargeResult, error) {
	var result revenueapi.ChargeResult
	if err := requireChargeTx(tx); err != nil {
		return result, err
	}
	facility, actor = strings.ToLower(facility), strings.ToLower(actor)
	for _, v := range []*string{&in.CaseID, &in.PreparationID, &in.LineID, &in.OrderID, &in.PatientID, &in.TariffID} {
		*v = strings.ToLower(*v)
		if !chargeUUID.MatchString(*v) {
			return result, chargeInvalid("Identitas sumber dispensing, pasien dan tarif wajib sah.")
		}
	}
	for _, v := range []*string{in.ContractID, in.GuarantorID, in.ServiceClassID} {
		if v != nil {
			*v = strings.ToLower(*v)
		}
	}
	in.ServiceCode = strings.ToUpper(strings.TrimSpace(in.ServiceCode))
	in.OccurredAt = in.OccurredAt.UTC()
	qty, err := decimal.Parse(in.Quantity)
	if err != nil || qty.Sign() <= 0 {
		return result, chargeInvalid("Quantity dispensing harus string desimal positif pada satuan dispensing sumber.")
	}
	in.Quantity = qty.String()
	if err = identityapi.ValidateUser(ctx, tx, facility, actor); err != nil {
		return result, err
	}
	hash, err := chargeHash(in)
	if err != nil {
		return result, err
	}
	if err = tx.Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "revenue-dispensed:"+facility+":"+in.LineID).Error; err != nil {
		return result, err
	}
	var prior dispensedReceipt
	err = tx.Where("facility_id=? AND source_key=?", facility, in.LineID).Take(&prior).Error
	if err == nil {
		if prior.PayloadHash != hash {
			return result, chargeConflict("Baris sumber dispensing sudah dipakai dengan isi berbeda.")
		}
		if err = json.Unmarshal(prior.Result, &result); err != nil {
			return result, err
		}
		result.Replayed = true
		return result, chargeAudit(ctx, tx, actor, facility, "revenue.dispensed_drug.replayed", result.ChargeID, request)
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return result, err
	}
	price, err := s.Price(ctx, tx, facility, revenueapi.PriceInput{TariffID: &in.TariffID, ServiceKind: "drug", ServiceCode: in.ServiceCode, Quantity: in.Quantity, OccurredAt: in.OccurredAt, ContractID: in.ContractID, GuarantorID: in.GuarantorID, ServiceClassID: in.ServiceClassID})
	if err != nil {
		return result, err
	}
	quoteID, err := audit.NewID()
	if err != nil {
		return result, err
	}
	now := s.now()
	quote := Quote{ID: quoteID, FacilityID: facility, Snapshot: price, CreatedBy: actor, CreatedAt: now, ExpiresAt: now.Add(15 * time.Minute)}
	if err = tx.Create(&quote).Error; err != nil {
		return result, err
	}
	if err = chargeAudit(ctx, tx, actor, facility, "revenue.dispensed_drug.quoted", quote.ID, request); err != nil {
		return result, err
	}
	result, err = s.Capture(ctx, tx, facility, revenueapi.CaptureInput{QuoteID: quote.ID, PatientID: in.PatientID, SourceDomain: "pharmacy.dispensing", SourceKey: in.LineID, SourceRevision: 1, ComponentKey: "dispensed-drug", EventKind: "dispensed_drug"}, actor, request)
	if err != nil {
		return result, err
	}
	data, err := json.Marshal(result)
	if err != nil {
		return result, err
	}
	err = tx.Create(&dispensedReceipt{FacilityID: facility, SourceKey: in.LineID, PayloadHash: hash, Result: data, CreatedAt: now}).Error
	return result, err
}
func (s *Service) ListDispensingTariffs(ctx context.Context, tx *gorm.DB, facility string, at time.Time, limit, offset int) ([]json.RawMessage, error) {
	if err := requireChargeTx(tx); err != nil {
		return nil, err
	}
	if at.IsZero() || limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, revInvalid("Referensi tarif/pagination tidak sah.")
	}
	var rows []struct{ Snapshot json.RawMessage }
	err := applicable(tx.WithContext(ctx).Table("revenue.tariffs"), today(at)).Where("facility_id=? AND service_kind='drug'", facility).Select("jsonb_build_object('id',id,'code',code,'name',name,'version',version,'status',status,'service_kind',service_kind,'service_code',service_code,'price',price::text,'contract_id',contract_id,'service_class_id',service_class_id,'priced_on',?::date) AS snapshot", today(at)).Order("code,id").Limit(limit).Offset(offset).Find(&rows).Error
	items := []json.RawMessage{}
	for _, v := range rows {
		items = append(items, v.Snapshot)
	}
	return items, err
}
