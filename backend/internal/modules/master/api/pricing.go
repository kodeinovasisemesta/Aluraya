package api

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// PricingReference is a minimum owner-approved reference, not a selling price.
// Version is the content revision for catalogs and row version for locations.
type PricingReference struct {
	ID       string
	Kind     string
	Code     string
	Name     string
	Version  int64
	Snapshot json.RawMessage
}

func pricingTransaction(tx *gorm.DB) error {
	if tx == nil || tx.Statement == nil {
		return errors.New("master pricing lookup requires caller transaction")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return errors.New("master pricing lookup requires caller transaction")
	}
	return nil
}

// LookupPricingService accepts a service code, never a patient or encounter ID.
// Historical approved catalog revisions remain eligible at the requested date.
func LookupPricingService(ctx context.Context, tx *gorm.DB, facilityID, kind, code, asOf string) (PricingReference, error) {
	var ref PricingReference
	if err := pricingTransaction(tx); err != nil {
		return ref, err
	}
	if _, err := time.Parse("2006-01-02", asOf); err != nil {
		return ref, gorm.ErrRecordNotFound
	}
	if kind == "room" {
		return lookupPricingNode(ctx, tx, facilityID, "room", "code", strings.TrimSpace(code))
	}
	ownerKind := kind
	if kind == "support" {
		ownerKind = "procedure"
	}
	if ownerKind != "procedure" && ownerKind != "examination" {
		return ref, gorm.ErrRecordNotFound
	}
	var row struct {
		ID, Kind, Code, Name, CodeSystem, CodeVersion string
		Revision, Version                             int64
		EffectiveFrom                                 time.Time
		EffectiveTo                                   *time.Time
	}
	err := tx.WithContext(ctx).Table("master.catalog_entries").Clauses(clause.Locking{Strength: "SHARE"}).
		Select("id,kind,code,name,code_system,code_version,revision,version,effective_from,effective_to").
		Where("facility_id=? AND kind=? AND lower(code)=lower(?) AND status IN ('active','retired') AND effective_from<=?::date AND (effective_to IS NULL OR effective_to>=?::date)", facilityID, ownerKind, strings.TrimSpace(code), asOf, asOf).
		Order("revision DESC,id").Take(&row).Error
	if err != nil {
		return ref, err
	}
	var until *string
	if row.EffectiveTo != nil {
		value := row.EffectiveTo.Format("2006-01-02")
		until = &value
	}
	snapshot, err := json.Marshal(map[string]any{"id": row.ID, "kind": row.Kind, "code": row.Code, "name": row.Name, "code_system": row.CodeSystem, "code_version": row.CodeVersion, "revision": row.Revision, "row_version": row.Version, "effective_from": row.EffectiveFrom.Format("2006-01-02"), "effective_to": until})
	return PricingReference{ID: row.ID, Kind: kind, Code: row.Code, Name: row.Name, Version: row.Revision, Snapshot: snapshot}, err
}

func lookupPricingNode(ctx context.Context, tx *gorm.DB, facilityID, kind, field, value string) (PricingReference, error) {
	var row struct {
		ID, Kind, Code, Name string
		Version              int64
	}
	query := tx.WithContext(ctx).Table("master.organization_nodes").Clauses(clause.Locking{Strength: "SHARE"}).Select("id,kind,code,name,version").
		Where("facility_id=? AND kind=? AND active=true", facilityID, kind)
	if field == "id" {
		query = query.Where("id=?", value)
	} else {
		query = query.Where("lower(code)=lower(?)", value)
	}
	if e := query.Take(&row).Error; e != nil {
		return PricingReference{}, e
	}
	snapshot, e := json.Marshal(map[string]any{"id": row.ID, "kind": row.Kind, "code": row.Code, "name": row.Name, "version": row.Version})
	return PricingReference{ID: row.ID, Kind: row.Kind, Code: row.Code, Name: row.Name, Version: row.Version, Snapshot: snapshot}, e
}

func LookupPricingClass(ctx context.Context, tx *gorm.DB, facilityID, classID string) (PricingReference, error) {
	if err := pricingTransaction(tx); err != nil {
		return PricingReference{}, err
	}
	return lookupPricingNode(ctx, tx, facilityID, "service_class", "id", classID)
}
