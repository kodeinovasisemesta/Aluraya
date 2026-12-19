package care

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	careapi "aluraya/backend/internal/modules/care/api"
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	supplyapi "aluraya/backend/internal/modules/supply/api"
	"aluraya/backend/internal/platform/decimal"
	"aluraya/backend/internal/platform/httpserver"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	consumableDomain = "care.consumable_use"
	stockDomain      = "care.consumption"
)

// ConsumableUse is the clinical proof that a nurse used BHP/alkes from the
// unit's stock on a patient. Supply holds the stock movement; Revenue the charge.
type ConsumableUse struct {
	ID                string          `json:"id"`
	FacilityID        string          `json:"-"`
	EncounterID       string          `json:"encounter_id"`
	OriginalPatientID string          `json:"original_patient_id"`
	ItemID            string          `json:"item_id"`
	ItemCode          string          `json:"item_code"`
	ItemName          string          `json:"item_name"`
	BatchID           string          `json:"batch_id"`
	LocationID        string          `json:"location_id"`
	Quantity          string          `json:"quantity"`
	BaseUnit          string          `json:"base_unit"`
	OccurredAt        time.Time       `json:"occurred_at"`
	LateReason        string          `json:"late_reason,omitempty"`
	Note              string          `json:"note,omitempty"`
	StaffID           string          `json:"staff_id"`
	AssignmentID      *string         `json:"assignment_id,omitempty"`
	Qualification     json.RawMessage `json:"-" gorm:"type:jsonb"`
	StockSnapshot     json.RawMessage `json:"stock_snapshot" gorm:"type:jsonb"`
	CoverageSnapshot  json.RawMessage `json:"coverage_snapshot" gorm:"type:jsonb"`
	IssueMovementID   string          `json:"issue_movement_id"`
	ReturnMovementID  *string         `json:"return_movement_id,omitempty"`
	TariffID          *string         `json:"tariff_id"`
	ChargeID          *string         `json:"charge_id"`
	ChargedBy         *string         `json:"charged_by,omitempty"`
	Status            string          `json:"status"`
	CancelReason      string          `json:"cancel_reason,omitempty"`
	CancelEvidence    string          `json:"cancel_evidence,omitempty"`
	CancelledBy       *string         `json:"cancelled_by,omitempty"`
	CancelledAt       *time.Time      `json:"cancelled_at,omitempty"`
	Version           int64           `json:"version"`
	CreatedBy         string          `json:"created_by"`
	CreatedAt         time.Time       `json:"created_at"`
}

func (ConsumableUse) TableName() string { return "care.consumable_uses" }

type ConsumableInput struct {
	Action
	BatchID        string    `json:"batch_id"`
	LocationID     string    `json:"location_id"`
	BalanceVersion int64     `json:"balance_version"`
	Quantity       string    `json:"quantity"`
	OccurredAt     time.Time `json:"occurred_at"`
	LateReason     string    `json:"late_reason"`
	Note           string    `json:"note"`
	TariffID       *string   `json:"tariff_id"`
}

type consumableOption struct {
	supplyapi.DispensingStock
	Tariffs    []json.RawMessage                  `json:"tariffs"`
	AutoTariff *revenueapi.ProcedureTariffPreview `json:"auto_tariff,omitempty"`
}

// Quantity is in the item's base unit: above zero, at most 1000, four decimals.
func consumableQuantity(v string) (string, bool) {
	if !regexpQuantity(v) {
		return "", false
	}
	d, e := decimal.Parse(v)
	if e != nil || d.Sign() <= 0 {
		return "", false
	}
	limit := decimal.MustParse("1000")
	over, e := d.Sub(limit)
	if e != nil || over.Sign() > 0 {
		return "", false
	}
	return d.String(), true
}

func regexpQuantity(v string) bool {
	if len(v) == 0 || len(v) > 9 {
		return false
	}
	dot := strings.IndexByte(v, '.')
	whole, frac := v, ""
	if dot >= 0 {
		whole, frac = v[:dot], v[dot+1:]
		if len(frac) < 1 || len(frac) > 4 {
			return false
		}
	}
	if len(whole) < 1 || len(whole) > 4 {
		return false
	}
	for _, c := range whole + frac {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func (s *Service) consumablesConfigured() error {
	n := s.procedures
	if e := s.nursingConfigured(); e != nil {
		return e
	}
	if n.UnitStock == nil || n.LookupStock == nil || n.Inventory == nil || n.ConsumableTariffs == nil {
		return conflict("Kontrak stok BHP unit belum dikonfigurasi.")
	}
	return nil
}

// The balance must sit in a warehouse whose current parent is the patient's unit.
func stockInUnit(stock supplyapi.DispensingStock, unitID string) bool {
	var v struct {
		Warehouse struct {
			ParentID string `json:"parent_id"`
		} `json:"warehouse"`
	}
	return json.Unmarshal(stock.SourceSnapshot, &v) == nil && strings.EqualFold(v.Warehouse.ParentID, unitID)
}

func consumableCharge(encounter, source, code, quantity string, at time.Time, tariff string, coverage frontdeskapi.ProcedureCoverage) revenueapi.ProcedureCharge {
	charge := nursingCharge(encounter, source, code, quantity, at, tariff, coverage)
	charge.SourceDomain = consumableDomain
	return charge
}

func (s *Service) consumablesHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	result := map[string]any{"items": []ConsumableUse{}, "options": []consumableOption{}, "can_record": false}
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		if e := s.consumablesConfigured(); e != nil {
			return e
		}
		c, e := s.ResolveContext(r.Context(), tx, p, r.PathValue("id"))
		if e != nil {
			return e
		}
		if !acuteKind(c.Encounter.EncounterKind) {
			return invalid("Pemakaian BHP dicatat pada episode IGD atau rawat inap.")
		}
		items := []ConsumableUse{}
		if e = tx.Where("facility_id=? AND encounter_id=?", p.FacilityID, c.Encounter.ID).Order("occurred_at DESC,id").Limit(100).Find(&items).Error; e != nil {
			return e
		}
		result["items"] = items
		if c.Profession == "doctor" || !p.HasPermission("care.write") || s.procedures.ValidateEncounter(r.Context(), tx, p.FacilityID, c.Encounter.ID) != nil {
			return nil
		}
		stock, e := s.procedures.UnitStock(r.Context(), tx, p.FacilityID, c.Encounter.UnitID)
		if e != nil {
			return e
		}
		at := s.now()
		coverage, e := s.procedures.Coverage(r.Context(), tx, p.FacilityID, c.Encounter.ID, at)
		if e != nil {
			return e
		}
		options := []consumableOption{}
		for _, v := range stock {
			option := consumableOption{DispensingStock: v, Tariffs: []json.RawMessage{}}
			if coverage.Priced() {
				if tariffs, e := s.procedures.ConsumableTariffs(r.Context(), tx, p.FacilityID, v.ItemCode, at, coverage.ContractID, coverage.ServiceClassID); e == nil {
					option.Tariffs = tariffs
					if len(tariffs) == 1 {
						var only struct {
							ID string `json:"id"`
						}
						if json.Unmarshal(tariffs[0], &only) == nil && validID(only.ID) {
							option.AutoTariff, _ = s.procedures.Preview(r.Context(), tx, p.FacilityID, consumableCharge(c.Encounter.ID, "", v.ItemCode, "1", at, only.ID, coverage))
						}
					}
				}
			}
			options = append(options, option)
		}
		result["options"], result["coverage"], result["can_record"] = options, coverage, true
		return nil
	})
	if e != nil {
		failure(w, e)
		return
	}
	respond(w, 200, result)
}

func (s *Service) RecordConsumable(ctx context.Context, p identityapi.Principal, encounter string, in ConsumableInput) (json.RawMessage, bool, error) {
	if e := s.consumablesConfigured(); e != nil {
		return nil, false, e
	}
	in.Note, in.LateReason = strings.TrimSpace(in.Note), strings.TrimSpace(in.LateReason)
	quantity, ok := consumableQuantity(in.Quantity)
	if !ok || !validID(in.BatchID) || !validID(in.LocationID) || in.BalanceVersion < 1 || len(in.Note) > 1000 || len(in.LateReason) > 1000 {
		return nil, false, invalid("Pilih stok unit, isi jumlah lebih dari 0 sampai 1000 (maksimal 4 desimal) dan catatan hingga 1000 karakter.")
	}
	in.OccurredAt = in.OccurredAt.UTC().Truncate(time.Microsecond)
	if e := s.event(in.OccurredAt, in.LateReason); e != nil {
		return nil, false, e
	}
	return s.operation(ctx, p, "consumable.record", encounter, in.Action, in, func(tx *gorm.DB, c careapi.Context) (any, error) {
		if c.Profession == "doctor" {
			return nil, forbidden("Pemakaian BHP dicatat oleh perawat/bidan yang sedang bertugas.")
		}
		if !acuteKind(c.Encounter.EncounterKind) {
			return nil, invalid("Pemakaian BHP dicatat pada episode IGD atau rawat inap.")
		}
		if e := s.procedures.ValidateEncounter(ctx, tx, p.FacilityID, c.Encounter.ID); e != nil {
			return nil, e
		}
		if in.OccurredAt.Before(c.Encounter.RegisteredAt) {
			return nil, invalid("Waktu pemakaian tidak boleh sebelum pasien terdaftar.")
		}
		stock, e := s.procedures.LookupStock(ctx, tx, p.FacilityID, in.BatchID, in.LocationID)
		if e != nil {
			return nil, e
		}
		if !stockInUnit(stock, c.Encounter.UnitID) {
			return nil, forbidden("Stok ini bukan milik gudang unit pasien.")
		}
		if stock.Blocked || stock.Status != "released" || stock.BalanceVersion != in.BalanceVersion {
			return nil, conflict("Saldo stok berubah atau tidak tersedia; muat ulang daftar stok.")
		}
		coverage, e := s.procedures.Coverage(ctx, tx, p.FacilityID, c.Encounter.ID, in.OccurredAt)
		if e != nil {
			return nil, e
		}
		row := ConsumableUse{ID: newID(), FacilityID: p.FacilityID, EncounterID: c.Encounter.ID, OriginalPatientID: c.Encounter.OriginalPatientID,
			ItemID: stock.ItemID, ItemCode: stock.ItemCode, ItemName: stock.ItemName, BatchID: stock.BatchID, LocationID: stock.LocationID,
			Quantity: quantity, BaseUnit: stock.BaseUnit, OccurredAt: in.OccurredAt, LateReason: in.LateReason, Note: in.Note,
			StaffID: c.StaffID, Qualification: raw(map[string]any{"profession": c.Profession, "staff_id": c.StaffID, "assignment_id": c.AssignmentID}),
			StockSnapshot: raw(stock), CoverageSnapshot: raw(coverage), Status: "recorded", Version: 1, CreatedBy: p.ID, CreatedAt: s.now()}
		if row.ItemName == "" {
			row.ItemName = stock.ItemCode
		}
		if c.AssignmentID != "" {
			row.AssignmentID = &c.AssignmentID
		}
		request := httpserver.RequestID(ctx)
		reservation, e := s.procedures.Inventory.Reserve(ctx, tx, p.FacilityID, p.ID, supplyapi.Command{SourceDomain: stockDomain, SourceKey: row.ID, SourceRevision: 1, BatchID: stock.BatchID, LocationID: stock.LocationID, BaseQuantity: quantity, ExpectedVersion: in.BalanceVersion, Reason: in.Reason, EvidenceRef: in.EvidenceRef}, request)
		if e != nil {
			return nil, stockRefusal(e)
		}
		issued, e := s.procedures.Inventory.Issue(ctx, tx, p.FacilityID, p.ID, supplyapi.Command{SourceDomain: stockDomain, SourceKey: row.ID, SourceRevision: 1, BatchID: stock.BatchID, LocationID: stock.LocationID, ReservationID: reservation.ReservationID, BaseQuantity: quantity, ExpectedVersion: reservation.Version, Reason: in.Reason, EvidenceRef: in.EvidenceRef}, request)
		if e != nil {
			return nil, stockRefusal(e)
		}
		if !validID(issued.MovementID) {
			return nil, conflict("Supply tidak mengembalikan bukti pengeluaran stok.")
		}
		row.IssueMovementID = issued.MovementID
		tariff, e := tariffChoice(ctx, tx, s.procedures.ConsumableTariffs, p.FacilityID, stock.ItemCode, in.OccurredAt, coverage, in.TariffID)
		if e != nil {
			return nil, e
		}
		if tariff != "" {
			charge := consumableCharge(c.Encounter.ID, row.ID, stock.ItemCode, quantity, in.OccurredAt, tariff, coverage)
			charge.PatientID = c.Encounter.OriginalPatientID
			result, e := s.procedures.Capture(ctx, tx, p.FacilityID, charge, p.ID, request)
			if e != nil {
				return nil, e
			}
			row.TariffID, row.ChargeID = &tariff, &result.ChargeID
		}
		if e = tx.Create(&row).Error; e != nil {
			return nil, e
		}
		if e = s.record(ctx, tx, p, "consumable_use", row.ID, "consumable-recorded", 1, row, in.Action, c.Encounter.OriginalPatientID); e != nil {
			return nil, e
		}
		return map[string]any{"item": row}, nil
	})
}

// Cancelling returns the stock to the same unit location and withdraws a charge
// that is not yet on an invoice. The row stays, marked cancelled with a reason.
func (s *Service) CancelConsumable(ctx context.Context, p identityapi.Principal, id string, in Action) (json.RawMessage, bool, error) {
	if e := s.consumablesConfigured(); e != nil {
		return nil, false, e
	}
	if !validID(id) {
		return nil, false, invalid("Pemakaian BHP wajib UUID.")
	}
	var encounter string
	if e := s.db.WithContext(ctx).Model(&ConsumableUse{}).Select("encounter_id").Where("facility_id=? AND id=?", p.FacilityID, id).Scan(&encounter).Error; e != nil {
		return nil, false, e
	}
	if encounter == "" {
		return nil, false, gorm.ErrRecordNotFound
	}
	return s.operation(ctx, p, "consumable.cancel:"+id, encounter, in, in, func(tx *gorm.DB, c careapi.Context) (any, error) {
		if c.Profession == "doctor" {
			return nil, forbidden("Pembatalan pemakaian BHP dilakukan oleh perawat/bidan yang bertugas.")
		}
		var row ConsumableUse
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("facility_id=? AND id=? AND encounter_id=?", p.FacilityID, id, c.Encounter.ID).Take(&row).Error; e != nil {
			return nil, e
		}
		if row.Status != "recorded" || row.Version != in.Version {
			return nil, conflict("Pemakaian sudah dibatalkan atau versinya berubah; muat ulang.")
		}
		request := httpserver.RequestID(ctx)
		if row.ChargeID != nil {
			if e := s.procedures.Reverse(ctx, tx, p.FacilityID, *row.ChargeID, "care-consumable:"+row.ID, in.Reason, p.ID, request); e != nil {
				var bound interface{ HTTPStatus() int }
				if errors.As(e, &bound) && bound.HTTPStatus() == 409 {
					return nil, conflict("Biaya BHP sudah masuk invoice atau paket; minta koreksi melalui billing.")
				}
				return nil, e
			}
		}
		// The return is its own Supply source (like a pharmacy return document);
		// reusing the issue's key is refused. Replays are caught by care.requests.
		returned, e := s.procedures.Inventory.Return(ctx, tx, p.FacilityID, p.ID, supplyapi.Command{SourceDomain: stockDomain, SourceKey: newID(), SourceRevision: 1, BatchID: row.BatchID, LocationID: row.LocationID, IssueMovementID: row.IssueMovementID, BaseQuantity: row.Quantity, Reason: in.Reason, EvidenceRef: in.EvidenceRef}, request)
		if e != nil {
			return nil, stockRefusal(e)
		}
		if !validID(returned.MovementID) {
			return nil, conflict("Supply tidak mengembalikan bukti retur stok.")
		}
		now := s.now()
		row.Status, row.CancelReason, row.CancelEvidence, row.CancelledBy, row.CancelledAt, row.ReturnMovementID, row.Version = "cancelled", strings.TrimSpace(in.Reason), strings.TrimSpace(in.EvidenceRef), &p.ID, &now, &returned.MovementID, row.Version+1
		if e := tx.Model(&ConsumableUse{}).Where("facility_id=? AND id=? AND version=?", p.FacilityID, row.ID, in.Version).
			Updates(map[string]any{"status": row.Status, "cancel_reason": row.CancelReason, "cancel_evidence": row.CancelEvidence, "cancelled_by": p.ID, "cancelled_at": now, "return_movement_id": returned.MovementID, "version": row.Version}).Error; e != nil {
			return nil, e
		}
		if e := s.record(ctx, tx, p, "consumable_use", row.ID, "consumable-cancelled", row.Version, row, in, c.Encounter.OriginalPatientID); e != nil {
			return nil, e
		}
		return map[string]any{"item": row}, nil
	})
}

// LookupConsumableBillingSource is the owner proof Billing checks before an invoice.
func (s *Service) LookupConsumableBillingSource(ctx context.Context, tx *gorm.DB, facility, id string) (json.RawMessage, error) {
	if !validID(facility) || !validID(id) {
		return nil, invalid("Referensi pemakaian BHP tidak sah.")
	}
	var row ConsumableUse
	if e := tx.WithContext(ctx).Where("facility_id=? AND id=?", facility, id).Take(&row).Error; e != nil {
		return nil, e
	}
	status := "performed"
	if row.Status != "recorded" {
		status = "cancelled"
	}
	return json.Marshal(map[string]any{"id": row.ID, "encounter_id": row.EncounterID, "original_patient_id": row.OriginalPatientID, "status": status,
		"version": row.Version, "charge_id": row.ChargeID, "code": row.ItemCode, "quantity": row.Quantity, "occurred_at": row.OccurredAt})
}

// stockRefusal turns Supply's refusal (stock short, balance changed, batch
// blocked) into a Care answer the nurse can act on; other errors stay 500.
func stockRefusal(e error) error {
	var refused interface {
		HTTPStatus() int
		PublicMessage() string
	}
	if errors.As(e, &refused) {
		switch refused.HTTPStatus() {
		case 409:
			return conflict("Stok unit menolak: " + refused.PublicMessage())
		case 422:
			return invalid("Stok unit menolak: " + refused.PublicMessage())
		}
	}
	return e
}
