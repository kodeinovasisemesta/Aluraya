package supply

import (
	identityapi "aluraya/backend/internal/modules/identity/api"
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"strings"
)

type ItemInput struct {
	IdempotencyKey   string `json:"idempotency_key"`
	Code             string `json:"code"`
	Name             string `json:"name"`
	Kind             string `json:"kind"`
	DrugCode         string `json:"drug_code"`
	BaseUnit         string `json:"base_unit"`
	DispenseUnit     string `json:"dispense_unit"`
	ConversionFactor string `json:"conversion_factor"`
	SerialTracked    bool   `json:"serial_tracked"`
	ExpiryRequired   bool   `json:"expiry_required"`
}
type LocationInput struct {
	IdempotencyKey string `json:"idempotency_key"`
	WarehouseID    string `json:"warehouse_id"`
	Code           string `json:"code"`
	Name           string `json:"name"`
}
type PatchInput struct {
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
	Name           string `json:"name"`
	Active         *bool  `json:"active"`
}
type BatchInput struct {
	IdempotencyKey string  `json:"idempotency_key"`
	ItemID         string  `json:"item_id"`
	Code           string  `json:"code"`
	SerialNumber   string  `json:"serial_number"`
	ExpiresOn      *string `json:"expires_on"`
	Status         string  `json:"status"`
	EvidenceRef    string  `json:"evidence_ref"`
	Reason         string  `json:"reason"`
}
type StateInput struct {
	IdempotencyKey string `json:"idempotency_key"`
	Version        int64  `json:"version"`
	Status         string `json:"status"`
	Reason         string `json:"reason"`
	EvidenceRef    string `json:"evidence_ref"`
}

func (s *Service) createItem(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in ItemInput, requestID string) (any, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.Name = strings.TrimSpace(in.Name)
	if !codeRE.MatchString(in.Code) || !text(in.Name, 2, 200) || (in.Kind != "drug" && in.Kind != "consumable") {
		return nil, invalid("Kode, nama dan jenis item wajib valid.")
	}
	snap := json.RawMessage(`{}`)
	if in.Kind == "drug" {
		if s.ports.ResolveDrug == nil || !codeRE.MatchString(in.DrugCode) {
			return nil, invalid("Pilih referensi formularium aktif.")
		}
		var e error
		snap, e = s.ports.ResolveDrug(ctx, tx, p.FacilityID, in.DrugCode, s.now())
		if e != nil {
			return nil, invalid("Referensi formularium tidak aktif pada fasilitas ini.")
		}
		var ref struct {
			ID               string `json:"id"`
			BaseUnit         string `json:"base_unit"`
			DispenseUnit     string `json:"dispense_unit"`
			ConversionFactor string `json:"conversion_factor"`
		}
		if json.Unmarshal(snap, &ref) != nil || !uuidRE.MatchString(ref.ID) {
			return nil, invalid("Identitas sumber formularium tidak tersedia.")
		}
		if in.BaseUnit != "" || in.DispenseUnit != "" || in.ConversionFactor != "" {
			return nil, invalid("Satuan item obat diambil dari sumber formularium, tidak boleh ditimpa.")
		}
		in.BaseUnit = ref.BaseUnit
		in.DispenseUnit = ref.DispenseUnit
		in.ConversionFactor = ref.ConversionFactor
	} else if in.DrugCode != "" {
		return nil, invalid("Consumable tidak menerima referensi obat.")
	}
	if !text(in.BaseUnit, 1, 40) || !text(in.DispenseUnit, 1, 40) {
		return nil, invalid("Satuan dasar dan satuan sumber wajib diisi.")
	}
	f, e := factor(in.ConversionFactor)
	if e != nil {
		return nil, e
	}
	v := Item{ID: id(), FacilityID: p.FacilityID, Code: in.Code, Name: in.Name, Kind: in.Kind, BaseUnit: in.BaseUnit, DispenseUnit: in.DispenseUnit, ConversionFactor: f, SerialTracked: in.SerialTracked, ExpiryRequired: in.ExpiryRequired, SourceSnapshot: snap, Active: true, Version: 1, CreatedBy: p.ID, CreatedAt: s.now(), UpdatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, "item", v.ID, 1, "item_created", v, "", "", requestID)
	return map[string]any{"item": v}, e
}
func (s *Service) createLocation(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in LocationInput, requestID string) (any, error) {
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	if !uuidRE.MatchString(in.WarehouseID) || !codeRE.MatchString(in.Code) || !text(in.Name, 2, 200) || s.ports.ResolveWarehouse == nil {
		return nil, invalid("Gudang sumber, kode dan nama lokasi wajib valid.")
	}
	snap, e := s.ports.ResolveWarehouse(ctx, tx, p.FacilityID, in.WarehouseID)
	if e != nil {
		return nil, invalid("Gudang sumber tidak aktif pada fasilitas ini.")
	}
	v := Location{ID: id(), FacilityID: p.FacilityID, WarehouseID: in.WarehouseID, Code: in.Code, Name: strings.TrimSpace(in.Name), WarehouseSnapshot: snap, Active: true, Version: 1, CreatedBy: p.ID, CreatedAt: s.now(), UpdatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, "location", v.ID, 1, "location_created", v, "", "", requestID)
	return map[string]any{"item": v}, e
}
func (s *Service) patchMaster(ctx context.Context, tx *gorm.DB, p identityapi.Principal, kind, obj string, in PatchInput, requestID string) (any, error) {
	if !uuidRE.MatchString(obj) || !text(in.Name, 2, 200) || in.Active == nil {
		return nil, invalid("Nama, active dan ID wajib diisi.")
	}
	var result any
	if kind == "items" {
		v, e := s.item(ctx, tx, p.FacilityID, obj)
		if e != nil {
			return nil, e
		}
		if e = version(v.Version, in.Version); e != nil {
			return nil, e
		}
		v.Version++
		v.Name = strings.TrimSpace(in.Name)
		v.Active = *in.Active
		v.UpdatedAt = s.now()
		if e = tx.Model(&Item{}).Where("facility_id=? AND id=?", p.FacilityID, obj).Updates(map[string]any{"name": v.Name, "active": v.Active, "version": v.Version, "updated_at": v.UpdatedAt}).Error; e != nil {
			return nil, e
		}
		if e = s.history(ctx, tx, p, "item", obj, v.Version, "item_updated", v, "", "", requestID); e != nil {
			return nil, e
		}
		result = v
	} else {
		v, e := s.location(ctx, tx, p.FacilityID, obj, false)
		if e != nil {
			return nil, e
		}
		if e = version(v.Version, in.Version); e != nil {
			return nil, e
		}
		if *in.Active {
			if _, e = s.ports.ResolveWarehouse(ctx, tx, p.FacilityID, v.WarehouseID); e != nil {
				return nil, conflict("Gudang sumber tidak aktif.")
			}
		}
		v.Version++
		v.Name = strings.TrimSpace(in.Name)
		v.Active = *in.Active
		v.UpdatedAt = s.now()
		if e = tx.Model(&Location{}).Where("facility_id=? AND id=?", p.FacilityID, obj).Updates(map[string]any{"name": v.Name, "active": v.Active, "version": v.Version, "updated_at": v.UpdatedAt}).Error; e != nil {
			return nil, e
		}
		if e = s.history(ctx, tx, p, "location", obj, v.Version, "location_updated", v, "", "", requestID); e != nil {
			return nil, e
		}
		result = v
	}
	return map[string]any{"item": result}, nil
}
func (s *Service) createBatch(ctx context.Context, tx *gorm.DB, p identityapi.Principal, in BatchInput, requestID string) (any, error) {
	i, e := s.item(ctx, tx, p.FacilityID, in.ItemID)
	if e != nil {
		return nil, e
	}
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
	in.SerialNumber = strings.TrimSpace(in.SerialNumber)
	if !i.Active || !codeRE.MatchString(in.Code) || (in.Status != "released" && in.Status != "quarantine") || !text(in.EvidenceRef, 3, 500) || !text(in.Reason, 10, 1000) || len(in.SerialNumber) > 100 {
		return nil, invalid("Item aktif, kode batch, status, bukti dan alasan wajib diisi.")
	}
	if (i.SerialTracked && !text(in.SerialNumber, 1, 100)) || (!i.SerialTracked && in.SerialNumber != "") {
		return nil, invalid("Nomor serial wajib hanya pada item serial.")
	}
	if (i.ExpiryRequired && in.ExpiresOn == nil) || (in.ExpiresOn != nil && !dateValid(*in.ExpiresOn)) {
		return nil, invalid("Tanggal kedaluwarsa batch wajib valid sesuai item.")
	}
	if in.Status == "released" && in.ExpiresOn != nil && *in.ExpiresOn < day(s.now()) {
		return nil, invalid("Batch kedaluwarsa hanya boleh dicatat dalam karantina.")
	}
	v := Batch{ID: id(), FacilityID: p.FacilityID, ItemID: i.ID, Code: in.Code, SerialNumber: in.SerialNumber, ExpiresOn: in.ExpiresOn, Status: in.Status, Version: 1, CreatedBy: p.ID, StatusBy: p.ID, CreatedAt: s.now(), UpdatedAt: s.now()}
	if e = tx.Create(&v).Error; e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, "batch", v.ID, 1, "batch_created", v, in.Reason, in.EvidenceRef, requestID)
	return map[string]any{"item": v}, e
}
func (s *Service) batchStatus(ctx context.Context, tx *gorm.DB, p identityapi.Principal, obj string, in StateInput, requestID string) (any, error) {
	b, i, e := s.batch(ctx, tx, p.FacilityID, obj)
	if e != nil {
		return nil, e
	}
	if e = version(b.Version, in.Version); e != nil {
		return nil, e
	}
	if !text(in.Reason, 10, 1000) || !text(in.EvidenceRef, 3, 500) || (in.Status != "released" && in.Status != "quarantine" && in.Status != "recalled") {
		return nil, invalid("Status, alasan dan bukti pemeriksaan wajib diisi.")
	}
	if b.Status == "recalled" || b.Status == in.Status {
		return nil, conflict("Batch recalled tidak dapat dipulihkan dan status sama tidak membentuk transisi.")
	}
	if in.Status == "released" {
		if b.StatusBy == p.ID {
			return nil, forbidden("Pelepasan karantina memerlukan pemeriksa berbeda.")
		}
		if !i.Active || (b.ExpiresOn != nil && *b.ExpiresOn < day(s.now())) {
			return nil, conflict("Item tidak aktif atau batch kedaluwarsa tidak dapat dilepas.")
		}
	}
	b.Version++
	b.Status = in.Status
	b.StatusBy = p.ID
	b.UpdatedAt = s.now()
	if e = tx.Model(&Batch{}).Where("id=? AND facility_id=?", b.ID, p.FacilityID).Updates(map[string]any{"status": b.Status, "status_by": b.StatusBy, "version": b.Version, "updated_at": b.UpdatedAt}).Error; e != nil {
		return nil, e
	}
	e = s.history(ctx, tx, p, "batch", b.ID, b.Version, "batch_status_changed", b, in.Reason, in.EvidenceRef, requestID)
	return map[string]any{"item": b}, e
}
