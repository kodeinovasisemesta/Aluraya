package frontdesk

import (
	"context"
	"net/http"
	"strings"
	"time"

	supplyapi "aluraya/backend/internal/modules/supply/api"
	"gorm.io/gorm"
)

func sameEquipment(a, b *string) bool {
	return a == b || a != nil && b != nil && *a == *b
}

// Recheck while holding the same facility lock as IPSRS and radiology.
// A previously published session is not proof that its device is still fit.
func checkEquipment(ctx context.Context, tx *gorm.DB, item Schedule) error {
	if item.EquipmentID == nil {
		return nil
	}
	if err := supplyapi.LockInventory(ctx, tx, item.FacilityID); err != nil {
		return err
	}
	var ok bool
	if err := tx.WithContext(ctx).Raw("SELECT frontdesk.equipment_schedulable(?,?,?,?,?)", item.FacilityID, *item.EquipmentID, item.StartsAt, item.EndsAt, item.ID).Scan(&ok).Error; err != nil {
		return err
	}
	if !ok {
		return fdConflict("Alat tidak laik, dalam perawatan, atau sudah dipesan pada sesi ini. Pilih alat atau jadwal lain.")
	}
	return nil
}

type scheduleEquipmentOption struct {
	ID           string `json:"id"`
	Code         string `json:"code"`
	Name         string `json:"name"`
	LocationCode string `json:"location_code"`
	Available    bool   `json:"available"`
}

// Only return fields needed to select a device, never its price or work history.
func (s *Service) scheduleEquipmentHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, err := fdPagination(r)
	if err != nil {
		fdFailure(w, err)
		return
	}
	args := r.URL.Query()
	term := strings.TrimSpace(args.Get("q"))
	own := args.Get("schedule_id")
	if len(term) > 100 || own != "" && !fdUUID.MatchString(own) {
		fdFailure(w, fdInvalid("Pencarian atau referensi jadwal tidak valid."))
		return
	}
	q := s.db.WithContext(r.Context()).Table("supply.equipment_register").Where("facility_id=?", p.FacilityID)
	if term != "" {
		like := "%" + term + "%"
		q = q.Where("(code ILIKE ? OR name ILIKE ? OR location_code ILIKE ?)", like, like, like)
	}
	const columns = "id,code,name,location_code,"
	if args.Has("starts_at") || args.Has("ends_at") {
		start, e1 := time.Parse(time.RFC3339, args.Get("starts_at"))
		end, e2 := time.Parse(time.RFC3339, args.Get("ends_at"))
		if e1 != nil || e2 != nil || !end.After(start) || end.Sub(start) > 24*time.Hour {
			fdFailure(w, fdInvalid("Periksa waktu mulai dan selesai sesi."))
			return
		}
		q = q.Select(columns+"frontdesk.equipment_schedulable(facility_id,id,?,?,NULLIF(?,'')::uuid) AS available", start, end, own)
	} else {
		q = q.Select(columns + "available")
	}
	items := []scheduleEquipmentOption{}
	if err = q.Order("available DESC,code,id").Limit(limit).Offset(offset).Find(&items).Error; err != nil {
		fdFailure(w, err)
		return
	}
	fdRespond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset})
}
