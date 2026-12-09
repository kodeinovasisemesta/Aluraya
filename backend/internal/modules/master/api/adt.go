package api

import (
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ADTBedReference proves the whole active hierarchy in the caller transaction.
// Operational readiness/occupancy belong to Frontdesk, not the master catalog.
type ADTBedReference struct {
	BedID, RoomID, UnitID                string
	BedCode, RoomCode, UnitCode          string
	BedName, RoomName, UnitName          string
	BedVersion, RoomVersion, UnitVersion int64
	Snapshot                             json.RawMessage
}

func adtBeds(ctx context.Context, tx *gorm.DB, facility string) (*gorm.DB, error) {
	if e := pricingTransaction(tx); e != nil {
		return nil, e
	}
	return tx.WithContext(ctx).Table("master.organization_nodes AS bed").
		Joins("JOIN master.organization_nodes AS room ON room.id=bed.parent_id AND room.facility_id=bed.facility_id AND room.kind='room' AND room.active=true").
		Joins("JOIN master.organization_nodes AS unit ON unit.id=room.parent_id AND unit.facility_id=bed.facility_id AND unit.kind='unit' AND unit.active=true").
		Joins("JOIN master.organization_nodes AS facility ON facility.id=bed.facility_id AND facility.kind='facility' AND facility.active=true").
		Where("bed.facility_id=? AND bed.kind='bed' AND bed.active=true", facility).
		Clauses(clause.Locking{Strength: "SHARE"}).
		Select("bed.id AS bed_id,room.id AS room_id,unit.id AS unit_id,bed.code AS bed_code,room.code AS room_code,unit.code AS unit_code,bed.name AS bed_name,room.name AS room_name,unit.name AS unit_name,bed.version AS bed_version,room.version AS room_version,unit.version AS unit_version"), nil
}

func bedSnapshot(v ADTBedReference) json.RawMessage {
	b, _ := json.Marshal(map[string]any{"id": v.BedID, "code": v.BedCode, "name": v.BedName, "bed_id": v.BedID, "room_id": v.RoomID, "unit_id": v.UnitID, "bed_code": v.BedCode, "room_code": v.RoomCode, "unit_code": v.UnitCode, "bed_name": v.BedName, "room_name": v.RoomName, "unit_name": v.UnitName, "bed_version": v.BedVersion, "room_version": v.RoomVersion, "unit_version": v.UnitVersion, "bed": map[string]any{"id": v.BedID, "code": v.BedCode, "name": v.BedName, "version": v.BedVersion}, "room": map[string]any{"id": v.RoomID, "code": v.RoomCode, "name": v.RoomName, "version": v.RoomVersion}, "unit": map[string]any{"id": v.UnitID, "code": v.UnitCode, "name": v.UnitName, "version": v.UnitVersion}})
	return b
}

func LookupADTBed(ctx context.Context, tx *gorm.DB, facility, id string) (ADTBedReference, error) {
	var v ADTBedReference
	q, e := adtBeds(ctx, tx, facility)
	if e != nil {
		return v, e
	}
	if !clinicalUUID.MatchString(id) {
		return v, gorm.ErrRecordNotFound
	}
	if e = q.Where("bed.id=?", id).Take(&v).Error; e != nil {
		return v, e
	}
	v.Snapshot = bedSnapshot(v)
	return v, nil
}

func ListADTBeds(ctx context.Context, tx *gorm.DB, facility string, limit, offset int) ([]json.RawMessage, error) {
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, gorm.ErrInvalidData
	}
	q, e := adtBeds(ctx, tx, facility)
	if e != nil {
		return nil, e
	}
	var rows []ADTBedReference
	if e = q.Order("unit.code,room.code,bed.code,bed.id").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		return nil, e
	}
	items := make([]json.RawMessage, 0, len(rows))
	for _, v := range rows {
		items = append(items, bedSnapshot(v))
	}
	return items, nil
}

func ListADTClasses(ctx context.Context, tx *gorm.DB, facility string, limit, offset int) ([]json.RawMessage, error) {
	if e := pricingTransaction(tx); e != nil {
		return nil, e
	}
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, gorm.ErrInvalidData
	}
	var rows []struct{ Snapshot json.RawMessage }
	e := tx.WithContext(ctx).Table("master.organization_nodes").Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND kind='service_class' AND active=true", facility).Select("jsonb_build_object('id',id,'code',code,'name',name,'version',version) AS snapshot").Order("code,id").Limit(limit).Offset(offset).Find(&rows).Error
	items := make([]json.RawMessage, 0, len(rows))
	for _, v := range rows {
		items = append(items, v.Snapshot)
	}
	return items, e
}
