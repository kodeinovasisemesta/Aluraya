package revenue

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"aluraya/backend/internal/platform/audit"
	"aluraya/backend/internal/platform/decimal"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"io"
	"strings"
	"time"
)

// ListRoomTariffs exposes only the code and name available for the selected
// stay. CaptureOccupiedRoom validates the selected tariff again on posting.
func (s *Service) ListRoomTariffs(ctx context.Context, tx *gorm.DB, facility, code string, at time.Time, contractID *string, classID string) ([]json.RawMessage, error) {
	if err := requireChargeTx(tx); err != nil {
		return nil, err
	}
	var rows []struct{ Snapshot json.RawMessage }
	err := applicable(tx.WithContext(ctx).Table("revenue.tariffs"), today(at)).
		Where("facility_id=? AND service_kind='room' AND lower(service_code)=lower(?)", facility, code).
		Where("(contract_id IS NULL OR contract_id=?) AND (service_class_id IS NULL OR service_class_id=?)", contractID, classID).
		Select("jsonb_build_object('id',id,'code',code,'name',name) AS snapshot").
		Order("(contract_id IS NOT NULL) DESC, (service_class_id IS NOT NULL) DESC, code,id").Limit(100).Find(&rows).Error
	items := make([]json.RawMessage, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.Snapshot)
	}
	return items, err
}

type roomReceipt struct {
	FacilityID     string
	StayID         string
	PayloadHash    string
	SourceSnapshot json.RawMessage `gorm:"type:jsonb"`
	Result         json.RawMessage `gorm:"type:jsonb"`
	CreatedAt      time.Time
}

func (roomReceipt) TableName() string { return "revenue.occupied_room_receipts" }

func (s *Service) CaptureOccupiedRoom(ctx context.Context, tx *gorm.DB, facility string, in revenueapi.OccupiedRoomInput, actor, request string) (revenueapi.ChargeResult, error) {
	var result revenueapi.ChargeResult
	if e := requireChargeTx(tx); e != nil {
		return result, e
	}
	facility, actor = strings.ToLower(facility), strings.ToLower(actor)
	for _, v := range []*string{&in.StayID, &in.EncounterID, &in.PatientID, &in.ServiceClassID, &in.PolicyID, &in.TariffID} {
		*v = strings.ToLower(*v)
		if !chargeUUID.MatchString(*v) {
			return result, chargeInvalid("Stay, kunjungan, pasien, kelas, kebijakan dan tarif kamar wajib sah.")
		}
	}
	for _, v := range []*string{in.ContractID, in.GuarantorID} {
		if v != nil {
			*v = strings.ToLower(*v)
			if !chargeUUID.MatchString(*v) {
				return result, chargeInvalid("Coverage kamar tidak sah.")
			}
		}
	}
	in.ServiceCode = strings.ToUpper(strings.TrimSpace(in.ServiceCode))
	q, e := decimal.Parse(in.Quantity)
	if e != nil || q.Sign() <= 0 || !q.IsInteger() || !revCode.MatchString(in.ServiceCode) {
		return result, chargeInvalid("Unit kamar harus hasil kebijakan exact positif dan kode kamar sah.")
	}
	in.Quantity = q.String()
	in.OccupiedAt, in.ExitedAt, in.OccurredAt = in.OccupiedAt.UTC(), in.ExitedAt.UTC(), in.OccurredAt.UTC()
	if in.OccupiedAt.IsZero() || !in.ExitedAt.After(in.OccupiedAt) || in.ExitedAt.After(s.now()) || !in.OccurredAt.Equal(in.OccupiedAt) {
		return result, chargeInvalid("Sumber biaya kamar harus interval okupansi yang sudah ditutup, dengan harga as-of awal okupansi.")
	}
	if len(in.SourceSnapshot) == 0 || len(in.SourceSnapshot) > 128<<10 {
		return result, chargeInvalid("Snapshot okupansi wajib ada dan terbatas.")
	}
	decoder := json.NewDecoder(bytes.NewReader(in.SourceSnapshot))
	decoder.UseNumber()
	var source map[string]any
	if decoder.Decode(&source) != nil || len(source) == 0 || !errors.Is(decoder.Decode(new(any)), io.EOF) {
		return result, chargeInvalid("Snapshot okupansi harus objek JSON.")
	}
	in.SourceSnapshot, e = json.Marshal(source)
	if e != nil {
		return result, e
	}
	if e = identityapi.ValidateUser(ctx, tx, facility, actor); e != nil {
		return result, e
	}
	if e = tx.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(hashtextextended(?,0))", "revenue-occupied-room:"+facility+":"+in.StayID).Error; e != nil {
		return result, e
	}
	hash, e := chargeHash(in)
	if e != nil {
		return result, e
	}
	var prior roomReceipt
	e = tx.Where("facility_id=? AND stay_id=?", facility, in.StayID).Take(&prior).Error
	if e == nil {
		if prior.PayloadHash != hash {
			return result, chargeConflict("Stay kamar telah dicapture dengan sumber, pasien atau harga berbeda.")
		}
		if e = json.Unmarshal(prior.Result, &result); e != nil {
			return result, e
		}
		result.Replayed = true
		return result, chargeAudit(ctx, tx, actor, facility, "revenue.occupied_room.replayed", result.ChargeID, request)
	}
	if !errors.Is(e, gorm.ErrRecordNotFound) {
		return result, e
	}
	price, e := s.Price(ctx, tx, facility, revenueapi.PriceInput{TariffID: &in.TariffID, ServiceKind: "room", ServiceCode: in.ServiceCode, Quantity: in.Quantity, OccurredAt: in.OccurredAt, ContractID: in.ContractID, GuarantorID: in.GuarantorID, ServiceClassID: &in.ServiceClassID})
	if e != nil {
		return result, e
	}
	id, e := audit.NewID()
	if e != nil {
		return result, e
	}
	at := s.now()
	quote := Quote{ID: id, FacilityID: facility, Snapshot: price, CreatedBy: actor, CreatedAt: at, ExpiresAt: at.Add(15 * time.Minute)}
	if e = tx.Create(&quote).Error; e != nil {
		return result, e
	}
	if e = chargeAudit(ctx, tx, actor, facility, "revenue.occupied_room.quoted", id, request); e != nil {
		return result, e
	}
	result, e = s.Capture(ctx, tx, facility, revenueapi.CaptureInput{QuoteID: id, PatientID: in.PatientID, SourceDomain: "frontdesk.adt.room", SourceKey: in.StayID, SourceRevision: 1, ComponentKey: "occupied-room", EventKind: "occupied_room"}, actor, request)
	if e != nil {
		return result, e
	}
	raw, e := json.Marshal(result)
	if e != nil {
		return result, e
	}
	e = tx.Create(&roomReceipt{FacilityID: facility, StayID: in.StayID, PayloadHash: hash, SourceSnapshot: in.SourceSnapshot, Result: raw, CreatedAt: at}).Error
	return result, e
}
