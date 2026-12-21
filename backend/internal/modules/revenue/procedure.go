package revenue

import (
	"context"
	"encoding/json"
	"errors"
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
	if _, _, _, ok := procedureSource(in.SourceDomain); !ok {
		return empty, chargeInvalid("Sumber tindakan tidak terdaftar.")
	}
	price, err := s.procedurePrice(ctx, tx, facility, in)
	if err != nil {
		return empty, err
	}
	if in.AutoTariffToken != nil {
		// Repeat the uniqueness check on save. An additional matching tariff
		// must never cause a silent switch to the first or cheapest match.
		kind, _, _, _ := procedureSource(in.SourceDomain)
		items, err := s.listTariffs(ctx, tx, facility, kind, in.ServiceCode, in.OccurredAt, in.ContractID, in.ServiceClassID)
		if err != nil {
			return empty, err
		}
		current, err := procedurePreview(facility, in, price)
		if err != nil {
			return empty, err
		}
		if len(items) != 1 || current == nil || current.Token != *in.AutoTariffToken {
			return empty, chargeConflict("Tarif otomatis berubah. Periksa ulang biaya tindakan.")
		}
		var match struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(items[0], &match) != nil || match.ID != current.TariffID {
			return empty, chargeConflict("Tarif otomatis tidak tersedia lagi.")
		}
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
	_, event, component, _ := procedureSource(in.SourceDomain)
	domain := in.SourceDomain
	if domain == "" {
		domain = "care.procedure"
	}
	return s.Capture(ctx, tx, facility, revenueapi.CaptureInput{QuoteID: quoteID, PatientID: in.PatientID, SourceDomain: domain, SourceKey: in.SourceID, SourceRevision: 1, ComponentKey: component, EventKind: event}, actor, request)
}

// procedureSource maps the clinical owner of a performed item to its tariff
// kind, charge event and component. Empty means a doctor procedure in EMR.
func procedureSource(domain string) (kind, event, component string, ok bool) {
	switch domain {
	case "", "care.procedure":
		return "procedure", "performed_procedure", "outpatient-procedure", true
	case "care.nursing_procedure":
		return "procedure", "performed_procedure", "nursing-procedure", true
	case "emr.visit":
		return "procedure", "performed_procedure", "doctor-visit", true
	case "care.consumable_use":
		return "consumable", "used_consumable", "nursing-consumable", true
	}
	return "", "", "", false
}

func (s *Service) ListProcedureTariffs(ctx context.Context, tx *gorm.DB, facility, code string, at time.Time, contractID, classID *string) ([]json.RawMessage, error) {
	return s.listTariffs(ctx, tx, facility, "procedure", code, at, contractID, classID)
}

// ListConsumableTariffs lists tariffs for a Supply consumable item code (BHP/alkes).
func (s *Service) ListConsumableTariffs(ctx context.Context, tx *gorm.DB, facility, code string, at time.Time, contractID, classID *string) ([]json.RawMessage, error) {
	return s.listTariffs(ctx, tx, facility, "consumable", code, at, contractID, classID)
}

func (s *Service) listTariffs(ctx context.Context, tx *gorm.DB, facility, kind, code string, at time.Time, contractID, classID *string) ([]json.RawMessage, error) {
	if err := requireChargeTx(tx); err != nil {
		return nil, err
	}
	if at.IsZero() || !chargeUUID.MatchString(facility) || code == "" {
		return nil, revInvalid("Referensi tarif tindakan tidak sah.")
	}
	var rows []struct{ Snapshot json.RawMessage }
	err := applicable(tx.WithContext(ctx).Table("revenue.tariffs"), today(at)).Where("facility_id=? AND service_kind=? AND lower(service_code)=lower(?)", facility, kind, code).Where("(contract_id IS NULL OR contract_id=?) AND (service_class_id IS NULL OR service_class_id=?)", contractID, classID).Select("jsonb_build_object('id',id,'code',code,'name',name,'price',price::text,'effective_from',effective_from,'effective_until',effective_until,'service_code',service_code,'contract_id',contract_id,'service_class_id',service_class_id) AS snapshot").Order("code,id").Limit(101).Find(&rows).Error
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

func (s *Service) procedurePrice(ctx context.Context, tx *gorm.DB, facility string, in revenueapi.ProcedureCharge) (revenueapi.PriceSnapshot, error) {
	kind, _, _, ok := procedureSource(in.SourceDomain)
	if !ok {
		return revenueapi.PriceSnapshot{}, chargeInvalid("Sumber tindakan tidak terdaftar.")
	}
	return s.Price(ctx, tx, facility, revenueapi.PriceInput{
		TariffID: &in.TariffID, ServiceKind: kind, ServiceCode: in.ServiceCode,
		Quantity: in.Quantity, OccurredAt: in.OccurredAt, ContractID: in.ContractID,
		GuarantorID: in.GuarantorID, ServiceClassID: in.ServiceClassID,
	})
}

// PreviewProcedureTariff prices a unique candidate supplied by EMR. A stale
// master/contract or an unavailable rate still allows a deferred performance.
func (s *Service) PreviewProcedureTariff(ctx context.Context, tx *gorm.DB, facility string, in revenueapi.ProcedureCharge) (*revenueapi.ProcedureTariffPreview, error) {
	if err := requireChargeTx(tx); err != nil {
		return nil, err
	}
	price, err := s.procedurePrice(ctx, tx, facility, in)
	if err != nil {
		var problem *revenueProblem
		if errors.Is(err, gorm.ErrRecordNotFound) || (errors.As(err, &problem) && (problem.Status == 422 || problem.Status == 409)) {
			return nil, nil
		}
		return nil, err
	}
	return procedurePreview(facility, in, price)
}

func procedurePreview(facility string, in revenueapi.ProcedureCharge, price revenueapi.PriceSnapshot) (*revenueapi.ProcedureTariffPreview, error) {
	if price.NetAmount == "0.0000" {
		return nil, nil
	}
	token, err := chargeHash(struct {
		FacilityID, OrderID, PatientID string
		Price                          revenueapi.PriceSnapshot
	}{facility, in.OrderID, in.PatientID, price})
	if err != nil {
		return nil, err
	}
	return &revenueapi.ProcedureTariffPreview{
		TariffID: price.TariffID, UnitPrice: price.UnitPrice, NetAmount: price.NetAmount,
		PatientAmount: price.PatientAmount, PayerAmount: price.PayerAmount, Token: token,
	}, nil
}

// ReverseSourceCharge lets a clinical owner withdraw the charge of its own
// cancelled source in the same transaction. A charge already bound to a package
// or invoice is refused; that correction belongs to the reviewed billing flow.
func (s *Service) ReverseSourceCharge(ctx context.Context, tx *gorm.DB, facility, chargeID, key, reason, actor, request string) error {
	_, _, err := s.reverseCharge(ctx, tx, facility, chargeID, key, reason, actor, request)
	return err
}
