package revenue

import (
	"context"
	"encoding/json"
	"time"

	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"aluraya/backend/internal/platform/audit"
	"gorm.io/gorm"
)

// CaptureProcedure is called inside the clinical owner's transaction after
// validating the performance and its patient, order and performer.
func (s *Service) CaptureProcedure(ctx context.Context, tx *gorm.DB, facility string, in revenueapi.ProcedureCharge, actor, request string) (revenueapi.ChargeResult, error) {
	var empty revenueapi.ChargeResult
	if err := requireChargeTx(tx); err != nil {
		return empty, err
	}
	if !chargeUUID.MatchString(in.SourceID) || !chargeUUID.MatchString(in.PatientID) || !chargeUUID.MatchString(in.TariffID) {
		return empty, chargeInvalid("Sumber, pasien dan tarif tindakan wajib sah.")
	}
	price, err := s.Price(ctx, tx, facility, revenueapi.PriceInput{TariffID: &in.TariffID, ServiceKind: "procedure", ServiceCode: in.ServiceCode, Quantity: in.Quantity, OccurredAt: in.OccurredAt, ContractID: in.ContractID, GuarantorID: in.GuarantorID, ServiceClassID: in.ServiceClassID})
	if err != nil {
		return empty, err
	}
	quoteID, err := audit.NewID()
	if err != nil {
		return empty, err
	}
	now := s.now()
	if err = tx.Create(&Quote{ID: quoteID, FacilityID: facility, Snapshot: price, CreatedBy: actor, CreatedAt: now, ExpiresAt: now.Add(15 * time.Minute)}).Error; err != nil {
		return empty, err
	}
	if err = chargeAudit(ctx, tx, actor, facility, "revenue.performed_procedure.quoted", quoteID, request); err != nil {
		return empty, err
	}
	return s.Capture(ctx, tx, facility, revenueapi.CaptureInput{QuoteID: quoteID, PatientID: in.PatientID, SourceDomain: "care.procedure", SourceKey: in.SourceID, SourceRevision: 1, ComponentKey: "outpatient-procedure", EventKind: "performed_procedure"}, actor, request)
}

func (s *Service) ListProcedureTariffs(ctx context.Context, tx *gorm.DB, facility, code string, at time.Time, contractID, classID *string) ([]json.RawMessage, error) {
	if err := requireChargeTx(tx); err != nil {
		return nil, err
	}
	if at.IsZero() || !chargeUUID.MatchString(facility) || code == "" {
		return nil, revInvalid("Referensi tarif tindakan tidak sah.")
	}
	var rows []struct{ Snapshot json.RawMessage }
	err := applicable(tx.WithContext(ctx).Table("revenue.tariffs"), today(at)).Where("facility_id=? AND service_kind='procedure' AND lower(service_code)=lower(?)", facility, code).Where("(contract_id IS NULL OR contract_id=?) AND (service_class_id IS NULL OR service_class_id=?)", contractID, classID).Select("jsonb_build_object('id',id,'code',code,'name',name,'price',price::text,'effective_from',effective_from,'effective_until',effective_until,'service_code',service_code,'contract_id',contract_id,'service_class_id',service_class_id) AS snapshot").Order("code,id").Limit(101).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	if len(rows) > 100 {
		return nil, revInvalid("Terlalu banyak tarif tindakan; perbaiki master tarif.")
	}
	items := make([]json.RawMessage, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.Snapshot)
	}
	return items, nil
}
