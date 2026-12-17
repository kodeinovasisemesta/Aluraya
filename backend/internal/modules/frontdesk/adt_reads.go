package frontdesk

import (
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"net/http"
	"strings"
	"time"
)

type adtBoardItem struct {
	Item             ADTBed         `json:"item"`
	Availability     string         `json:"availability"`
	ActiveAllocation *ADTAllocation `json:"active_allocation"`
	RoomChargeStatus string         `json:"room_charge_status"`
}

func adtFilter(r *http.Request, q *gorm.DB, kind string, now time.Time) (*gorm.DB, error) {
	if unit := r.URL.Query().Get("unit_id"); unit != "" {
		if !fdUUID.MatchString(unit) {
			return nil, fdInvalid("Unit filter wajib UUID.")
		}
		if kind == "beds" || kind == "admissions" || kind == "allocations" {
			q = q.Where("unit_id=?", unit)
		}
	}
	if episode := r.URL.Query().Get("episode_id"); episode != "" {
		if !fdUUID.MatchString(episode) {
			return nil, fdInvalid("Episode filter wajib UUID.")
		}
		if kind != "beds" && kind != "room-policies" {
			q = q.Where("episode_id=?", episode)
		}
	}
	if status := r.URL.Query().Get("status"); status != "" {
		allowed := map[string]string{"beds": "blocked cleaning ready", "admissions": "waiting reserved admitted cancelled", "allocations": "reserved occupied closed expired cancelled", "transfers": "pending received cancelled expired", "room-policies": "draft submitted active"}
		if !strings.Contains(" "+allowed[kind]+" ", " "+status+" ") {
			return nil, fdInvalid("Status filter ADT tidak sah.")
		}
		if kind == "allocations" && status == "expired" {
			return q.Where("(status='expired' OR status='reserved' AND claim_end_at<=?)", now), nil
		}
		if kind == "allocations" && status == "reserved" {
			return q.Where("status='reserved' AND claim_end_at>?", now), nil
		}
		column := "status"
		if kind == "beds" {
			column = "state"
		}
		q = q.Where(column+"=?", status)
	}
	return q, nil
}
func (s *ADTService) listHTTP(w http.ResponseWriter, r *http.Request, kind string) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, e := fdPagination(r)
	if e != nil {
		adtFailure(w, e)
		return
	}
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		q, e := adtFilter(r, tx.Where("facility_id=?", p.FacilityID), kind, s.now())
		if e != nil {
			return e
		}
		q = q.Order("created_at DESC,id").Limit(limit + 1).Offset(offset)
		var items any
		count := 0
		switch kind {
		case "beds":
			v := []ADTBed{}
			if e = q.Find(&v).Error; e != nil {
				return e
			}
			count = len(v)
			if count > limit {
				v = v[:limit]
			}
			items = v
		case "admissions":
			v := []ADTAdmission{}
			if e = q.Find(&v).Error; e != nil {
				return e
			}
			count = len(v)
			if count > limit {
				v = v[:limit]
			}
			items = v
		case "allocations":
			v := []ADTAllocation{}
			if e = q.Find(&v).Error; e != nil {
				return e
			}
			count = len(v)
			if count > limit {
				v = v[:limit]
			}
			for i := range v {
				v[i] = s.readAllocation(v[i])
			}
			items = v
		case "transfers":
			v := []ADTTransfer{}
			if e = q.Find(&v).Error; e != nil {
				return e
			}
			count = len(v)
			if count > limit {
				v = v[:limit]
			}
			items = v
		case "room-policies":
			v := []ADTRoomPolicy{}
			if e = q.Find(&v).Error; e != nil {
				return e
			}
			count = len(v)
			if count > limit {
				v = v[:limit]
			}
			items = v
		}
		fdRespond(w, 200, map[string]any{"items": items, "limit": limit, "offset": offset, "has_more": count > limit})
		return nil
	})
	if e != nil {
		adtFailure(w, e)
	}
}
func (s *ADTService) detailHTTP(w http.ResponseWriter, r *http.Request, kind string) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !fdUUID.MatchString(id) {
		adtFailure(w, fdInvalid("ID objek wajib UUID."))
		return
	}
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		result := map[string]any{}
		objectType := ""
		episodeID := ""
		switch kind {
		case "beds":
			var v ADTBed
			if e := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
				return e
			}
			result["item"] = v
			allocations := []ADTAllocation{}
			if e := tx.Where("facility_id=? AND bed_id=?", p.FacilityID, id).Order("claim_start_at DESC,id").Limit(201).Find(&allocations).Error; e != nil {
				return e
			}
			if len(allocations) > 200 {
				return fdConflict("Detail bed melebihi200alokasi; gunakan daftar alokasi berhalaman.")
			}
			for i := range allocations {
				allocations[i] = s.readAllocation(allocations[i])
			}
			result["allocations"] = allocations
			objectType = "bed"
		case "admissions":
			var v ADTAdmission
			if e := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
				return e
			}
			result["item"] = v
			episodeID = v.EpisodeID
			allocations := []ADTAllocation{}
			if e := tx.Where("facility_id=? AND admission_id=?", p.FacilityID, id).Order("claim_start_at,id").Limit(201).Find(&allocations).Error; e != nil {
				return e
			}
			if len(allocations) > 200 {
				return fdConflict("Detail permintaan melebihi200alokasi; gunakan daftar berhalaman.")
			}
			for i := range allocations {
				allocations[i] = s.readAllocation(allocations[i])
			}
			result["allocations"] = allocations
			objectType = "admission"
		case "allocations":
			var v ADTAllocation
			if e := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
				return e
			}
			result["item"] = s.readAllocation(v)
			episodeID = v.EpisodeID
			objectType = "allocation"
		case "transfers":
			var v ADTTransfer
			if e := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
				return e
			}
			result["item"] = v
			episodeID = v.EpisodeID
			var a, b ADTAllocation
			if e := tx.Where("facility_id=? AND id=?", p.FacilityID, v.SourceAllocationID).Take(&a).Error; e != nil {
				return e
			}
			if e := tx.Where("facility_id=? AND id=?", p.FacilityID, v.TargetAllocationID).Take(&b).Error; e != nil {
				return e
			}
			result["source"] = s.readAllocation(a)
			result["target"] = s.readAllocation(b)
			objectType = "transfer"
		case "room-policies":
			var v ADTRoomPolicy
			if e := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&v).Error; e != nil {
				return e
			}
			result["item"] = v
			objectType = "policy"
		}
		if episodeID != "" {
			if s.ports.Episodes == nil {
				return fdInvalid("Owner episode tidak tersedia.")
			}
			ep, e := s.ports.Episodes.LookupEpisode(r.Context(), tx, p.FacilityID, episodeID)
			if e != nil {
				return e
			}
			result["episode"] = ep
		}
		history := []ADTHistory{}
		if e := tx.Where("facility_id=? AND object_type=? AND object_id=?", p.FacilityID, objectType, id).Order("occurred_at,id").Limit(201).Find(&history).Error; e != nil {
			return e
		}
		if len(history) > 200 {
			return fdConflict("Histori detail melebihi200kejadian; rekonsiliasi sumber diperlukan.")
		}
		result["history"] = history
		fdRespond(w, 200, result)
		return nil
	})
	if e != nil {
		adtFailure(w, e)
	}
}
func (s *ADTService) roomTariffsHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if !fdUUID.MatchString(id) || s.ports.ListRoomTariffs == nil {
		adtFailure(w, fdInvalid("Referensi penempatan atau tarif kamar belum tersedia."))
		return
	}
	var items []json.RawMessage
	err := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var stay ADTAllocation
		if e := tx.Where("facility_id=? AND id=?", p.FacilityID, id).Take(&stay).Error; e != nil {
			return e
		}
		if stay.Status != "closed" || stay.OccupiedAt == nil || stay.ExitedAt == nil || stay.ChargeID != nil {
			return fdConflict("Pilih segmen kamar yang sudah ditutup dan belum dibebankan.")
		}
		coverage, _, e := encounterCoverage(r.Context(), tx, p.FacilityID, stay.EpisodeID)
		if e != nil {
			return e
		}
		if !coverage.Priced() {
			return fdConflict("Lengkapi cara bayar episode sebelum memilih tarif kamar.")
		}
		items, e = s.ports.ListRoomTariffs(r.Context(), tx, p.FacilityID, stay.RoomCode, *stay.OccupiedAt, coverage.ContractID, stay.ServiceClassID)
		return e
	})
	if err != nil {
		adtFailure(w, err)
		return
	}
	fdRespond(w, 200, map[string]any{"items": items})
}

func (s *ADTService) referencesHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, e := fdPagination(r)
	if e != nil {
		adtFailure(w, e)
		return
	}
	kind := r.URL.Query().Get("kind")
	if kind != "bed" && kind != "service_class" || s.ports.ListReferences == nil {
		adtFailure(w, fdInvalid("Jenis referensi bed/service_class belum tersedia."))
		return
	}
	var rows []json.RawMessage
	more := false
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		var e error
		take := limit + 1
		if take > 100 {
			take = 100
		}
		rows, e = s.ports.ListReferences(r.Context(), tx, p.FacilityID, kind, take, offset)
		if e != nil {
			return e
		}
		more = len(rows) > limit
		if limit == 100 && len(rows) == 100 {
			if offset+limit > 100000 {
				return fdConflict("Referensi melampaui batas paging; persempit scope sebelum melanjutkan.")
			}
			extra, e := s.ports.ListReferences(r.Context(), tx, p.FacilityID, kind, 1, offset+limit)
			if e != nil {
				return e
			}
			more = len(extra) > 0
		}
		return nil
	})
	if e != nil {
		adtFailure(w, e)
		return
	}
	if len(rows) > limit {
		rows = rows[:limit]
	}
	if rows == nil {
		rows = []json.RawMessage{}
	}
	fdRespond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset, "has_more": more})
}
func (s *ADTService) boardItem(ctx context.Context, tx *gorm.DB, bed ADTBed) (adtBoardItem, error) {
	row := adtBoardItem{Item: bed, Availability: bed.State, RoomChargeStatus: "none"}
	var v ADTAllocation
	e := tx.Where("facility_id=? AND bed_id=? AND claim_start_at<=? AND (claim_end_at IS NULL OR claim_end_at>?)", bed.FacilityID, bed.ID, s.now(), s.now()).Order("claim_start_at DESC,id").Take(&v).Error
	if e == nil {
		v = s.readAllocation(v)
		row.ActiveAllocation = &v
		if v.Status == "occupied" {
			row.Availability = "occupied"
		} else if v.Status == "reserved" {
			row.Availability = "reserved"
		}
	} else if !errors.Is(e, gorm.ErrRecordNotFound) {
		return row, e
	}
	if row.ActiveAllocation == nil && row.Availability == "ready" {
		if _, e = s.resolveBed(ctx, tx, bed); e != nil {
			row.Availability = "blocked"
		}
		if _, e = s.resolveClass(ctx, tx, bed.FacilityID, bed.ServiceClassID); e != nil {
			row.Availability = "blocked"
		}
	}
	var pending int64
	if e = tx.Model(&ADTAllocation{}).Where("facility_id=? AND bed_id=? AND status='closed' AND charge_id IS NULL", bed.FacilityID, bed.ID).Count(&pending).Error; e != nil {
		return row, e
	}
	if pending > 0 {
		row.RoomChargeStatus = "pending"
	}
	return row, nil
}
func (s *ADTService) boardHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	limit, offset, e := fdPagination(r)
	if e != nil {
		adtFailure(w, e)
		return
	}
	e = s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		q, e := adtFilter(r, tx.Where("facility_id=?", p.FacilityID), "beds", s.now())
		if e != nil {
			return e
		}
		beds := []ADTBed{}
		if e = q.Order("unit_id,room_id,bed_id").Limit(limit + 1).Offset(offset).Find(&beds).Error; e != nil {
			return e
		}
		more := len(beds) > limit
		if more {
			beds = beds[:limit]
		}
		rows := []adtBoardItem{}
		for _, bed := range beds {
			row, e := s.boardItem(r.Context(), tx, bed)
			if e != nil {
				return e
			}
			rows = append(rows, row)
		}
		fdRespond(w, 200, map[string]any{"items": rows, "limit": limit, "offset": offset, "has_more": more, "external_publication_verified": false})
		return nil
	})
	if e != nil {
		adtFailure(w, e)
	}
}
func (s *ADTService) capacityHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := fdPrincipal(w, r)
	if !ok {
		return
	}
	e := s.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
		q, e := adtFilter(r, tx.Where("facility_id=?", p.FacilityID), "beds", s.now())
		if e != nil {
			return e
		}
		beds := []ADTBed{}
		if e = q.Order("id").Limit(10001).Find(&beds).Error; e != nil {
			return e
		}
		if len(beds) > 10000 {
			return fdConflict("Kapasitas sumber melebihi10000bed; pecah scopeunit untuk rekonsiliasi.")
		}
		counts := map[string]int{"ready": 0, "reserved": 0, "occupied": 0, "blocked": 0, "cleaning": 0}
		for _, bed := range beds {
			row, e := s.boardItem(r.Context(), tx, bed)
			if e != nil {
				return e
			}
			counts[row.Availability]++
		}
		fdRespond(w, 200, map[string]any{"registered_beds": len(beds), "counts": counts, "external_publication_verified": false, "source": "local_adt_operational_beds", "checked_at": s.now()})
		return nil
	})
	if e != nil {
		adtFailure(w, e)
	}
}
