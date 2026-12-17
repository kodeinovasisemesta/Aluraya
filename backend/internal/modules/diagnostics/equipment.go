package diagnostics

import (
	"context"
	"net/http"
	"time"

	supplyapi "aluraya/backend/internal/modules/supply/api"
	"gorm.io/gorm"
)

// Radiology can select a device by code and current location. No access to
// acquisitions, responsible staff, damage reports or maintenance evidence.
type radiologyDevice struct {
	ID           string `json:"id"`
	Code         string `json:"code"`
	Name         string `json:"name"`
	LocationCode string `json:"location_code"`
	Modality     string `json:"modality"`
	Issue        string `json:"issue"`
}

func (s *Service) equipmentOptions(tx *gorm.DB, c Case, r *http.Request) (any, error) {
	if c.Status != "accepted" || c.Blocked {
		return nil, conflict("Periksa identitas dan status kasus sebelum memilih alat.")
	}
	limit, offset, e := pagination(r)
	if e != nil {
		return nil, e
	}
	q := r.URL.Query()
	start, e1 := time.Parse(time.RFC3339, q.Get("starts_at"))
	end, e2 := time.Parse(time.RFC3339, q.Get("ends_at"))
	if e1 != nil || e2 != nil || !end.After(start) || end.Sub(start) > 24*time.Hour {
		return nil, invalid("Isi waktu mulai dan akhir jadwal radiologi hingga 24 jam.")
	}
	rows := []radiologyDevice{}
	e = tx.Raw(`SELECT id,code,name,location_code,modality,
    diagnostics.equipment_issue(facility_id,id,modality,?,?,?) AS issue
   FROM supply.equipment_register
   WHERE facility_id=? AND modality<>'' ORDER BY modality,code,id LIMIT ? OFFSET ?`,
		start, end, c.ID, c.FacilityID, limit, offset).Scan(&rows).Error
	if e != nil {
		return nil, e
	}
	return map[string]any{"items": rows, "limit": limit, "offset": offset}, nil
}

func (v *Study) describeEquipment(tx *gorm.DB) error {
	var d radiologyDevice
	if e := tx.Table("supply.equipment_register").Select("code,location_code,modality").
		Where("facility_id=? AND id=? AND modality<>''", v.FacilityID, v.EquipmentID).Take(&d).Error; e != nil {
		if notFound(e) {
			return conflict("Alat radiologi tidak ditemukan di fasilitas ini.")
		}
		return e
	}
	v.EquipmentCode = d.Code
	v.EquipmentLocation = d.LocationCode
	if v.Modality == "" {
		v.Modality = d.Modality
	}
	return nil
}

func (v *Study) readiness(tx *gorm.DB) error {
	if v.EquipmentID != nil {
		if e := v.describeEquipment(tx); e != nil {
			return e
		}
	}
	return tx.Raw("SELECT diagnostics.equipment_issue(?,?,?,?,?,?)",
		v.FacilityID, v.EquipmentID, v.Modality, v.StartsAt, v.EndsAt, v.CaseID).Scan(&v.EquipmentIssue).Error
}

func (v *Study) checkEquipment(ctx context.Context, tx *gorm.DB) error {
	if e := supplyapi.LockInventory(ctx, tx, v.FacilityID); e != nil {
		return e
	}
	if e := v.readiness(tx); e != nil {
		return e
	}
	switch v.EquipmentIssue {
	case "":
		return nil
	case "required":
		return conflict("Pilih alat radiologi terdaftar untuk fasilitas ini.")
	case "booked":
		return conflict("Alat atau modalitas berbenturan dengan jadwal lain.")
	default:
		return conflict("Modalitas tidak sesuai atau alat tidak tersedia. Periksa status, pemeliharaan dan kalibrasi di IPSRS.")
	}
}
