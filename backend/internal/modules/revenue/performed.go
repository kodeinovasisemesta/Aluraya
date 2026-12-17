package revenue

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	identityapi "aluraya/backend/internal/modules/identity/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/decimal"
	"gorm.io/gorm"
)

type performedReceipt struct {
	FacilityID   string
	SourceDomain string
	SourceKey    string
	PayloadHash  string
	Result       json.RawMessage `gorm:"type:jsonb"`
	CreatedAt    time.Time
}

func (performedReceipt) TableName() string { return "revenue.performed_examination_receipts" }

func (s *Service) CapturePerformedExamination(ctx context.Context, tx *gorm.DB, facility string, in revenueapi.PerformedExaminationInput, actor, request string) (revenueapi.ChargeResult, error) {
	var result revenueapi.ChargeResult
	if err := requireChargeTx(tx); err != nil {
		return result, err
	}
	facility, actor, in.PatientID, in.TariffID = strings.ToLower(facility), strings.ToLower(actor), strings.ToLower(in.PatientID), strings.ToLower(in.TariffID)
	in.SourceKey = strings.ToLower(in.SourceKey)
	in.ServiceCode = strings.ToUpper(strings.TrimSpace(in.ServiceCode))
	for _, v := range []*string{in.ContractID, in.GuarantorID, in.ServiceClassID} {
		if v != nil {
			*v = strings.ToLower(*v)
		}
	}
	if (in.SourceDomain != "diagnostics.lab" && in.SourceDomain != "diagnostics.radiology") || !chargeUUID.MatchString(in.SourceKey) || !chargeUUID.MatchString(in.PatientID) || !chargeUUID.MatchString(in.TariffID) {
		return result, chargeInvalid("Sumber penunjang, pasien dan tarif pemeriksaan wajib sah.")
	}
	quantity, err := decimal.Parse(in.Quantity)
	if err != nil || quantity.Sign() <= 0 {
		return result, chargeInvalid("Quantity pemeriksaan harus unit sumber exact positif.")
	}
	in.Quantity = quantity.String()
	if err = identityapi.ValidateUser(ctx, tx, facility, actor); err != nil {
		return result, err
	}
	hash, err := chargeHash(in)
	if err != nil {
		return result, err
	}
	if err = tx.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "revenue-performed:"+facility+":"+in.SourceDomain+":"+in.SourceKey).Error; err != nil {
		return result, err
	}
	var prior performedReceipt
	err = tx.Where("facility_id=? AND source_domain=? AND source_key=?", facility, in.SourceDomain, in.SourceKey).Take(&prior).Error
	if err == nil {
		if prior.PayloadHash != hash {
			return result, chargeConflict("Sumber pemeriksaan sudah dicapture dengan harga/pasien/quantity berbeda.")
		}
		if err = json.Unmarshal(prior.Result, &result); err != nil {
			return result, err
		}
		result.Replayed = true
		return result, chargeAudit(ctx, tx, actor, facility, "revenue.performed_examination.replayed", result.ChargeID, request)
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return result, err
	}
	price, err := s.Price(ctx, tx, facility, revenueapi.PriceInput{TariffID: &in.TariffID, ServiceKind: "examination", ServiceCode: in.ServiceCode, Quantity: in.Quantity, OccurredAt: in.OccurredAt, ContractID: in.ContractID, GuarantorID: in.GuarantorID, ServiceClassID: in.ServiceClassID})
	if err != nil {
		return result, err
	}
	quoteID, err := audit.NewID()
	if err != nil {
		return result, err
	}
	at := s.now()
	quote := Quote{ID: quoteID, FacilityID: facility, Snapshot: price, CreatedBy: actor, CreatedAt: at, ExpiresAt: at.Add(15 * time.Minute)}
	if err = tx.Create(&quote).Error; err != nil {
		return result, err
	}
	if err = chargeAudit(ctx, tx, actor, facility, "revenue.performed_examination.quoted", quoteID, request); err != nil {
		return result, err
	}
	result, err = s.Capture(ctx, tx, facility, revenueapi.CaptureInput{QuoteID: quoteID, PatientID: in.PatientID, SourceDomain: in.SourceDomain, SourceKey: in.SourceKey, SourceRevision: 1, ComponentKey: "diagnostic-examination", EventKind: "performed_examination"}, actor, request)
	if err != nil {
		return result, err
	}
	data, err := json.Marshal(result)
	if err != nil {
		return result, err
	}
	err = tx.Create(&performedReceipt{FacilityID: facility, SourceDomain: in.SourceDomain, SourceKey: in.SourceKey, PayloadHash: hash, Result: data, CreatedAt: at}).Error
	return result, err
}

// Diagnostic tariff references are candidates; Price revalidates the exact
// service/quantity/effective instant and any coverage selection at commit.
func (s *Service) ListDiagnosticTariffs(ctx context.Context, tx *gorm.DB, facility string, at time.Time, limit, offset int) ([]json.RawMessage, error) {
	if err := requireChargeTx(tx); err != nil {
		return nil, err
	}
	if at.IsZero() || limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, revInvalid("Referensi tarif/pagination tidak sah.")
	}
	var rows []struct{ Snapshot json.RawMessage }
	err := applicable(tx.WithContext(ctx).Table("revenue.tariffs"), today(at)).Where("facility_id=? AND service_kind='examination'", facility).Select("jsonb_build_object('id',id,'code',code,'name',name,'version',version,'status',status,'service_kind',service_kind,'service_code',service_code,'price',price::text,'contract_id',contract_id,'service_class_id',service_class_id,'priced_on',?::date) AS snapshot", today(at)).Order("code,id").Limit(limit).Offset(offset).Find(&rows).Error
	items := []json.RawMessage{}
	for _, row := range rows {
		items = append(items, row.Snapshot)
	}
	return items, err
}
