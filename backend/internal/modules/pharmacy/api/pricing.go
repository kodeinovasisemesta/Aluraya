// Package api exposes owner-controlled references without granting stock or
// dispensing authority to Revenue.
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

type PricingReference struct {
	ID, Kind, Code, Name string
	Version              int64
	Snapshot             json.RawMessage
}

func LookupPricingFormulary(ctx context.Context, tx *gorm.DB, facilityID, code, asOf string) (PricingReference, error) {
	var ref PricingReference
	if tx == nil || tx.Statement == nil {
		return ref, errors.New("formulary pricing lookup requires caller transaction")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return ref, errors.New("formulary pricing lookup requires caller transaction")
	}
	if _, e := time.Parse("2006-01-02", asOf); e != nil {
		return ref, gorm.ErrRecordNotFound
	}
	var row struct {
		ID, Code, Name, DosageForm, Strength, BaseUnit, DispenseUnit, ConversionFactor, CodeSystem, CodeVersion string
		Revision, Version                                                                                       int64
		EffectiveFrom                                                                                           time.Time
		EffectiveTo                                                                                             *time.Time
	}
	err := tx.WithContext(ctx).Table("pharmacy.formulary").Clauses(clause.Locking{Strength: "SHARE"}).
		Select("id,code,name,dosage_form,strength,base_unit,dispense_unit,conversion_factor,code_system,code_version,revision,version,effective_from,effective_to").
		Where("facility_id=? AND lower(code)=lower(?) AND status IN ('active','retired') AND effective_from<=?::date AND (effective_to IS NULL OR effective_to>=?::date)", facilityID, strings.TrimSpace(code), asOf, asOf).Order("revision DESC,id").Take(&row).Error
	if err != nil {
		return ref, err
	}
	var until *string
	if row.EffectiveTo != nil {
		value := row.EffectiveTo.Format("2006-01-02")
		until = &value
	}
	snapshot, err := json.Marshal(map[string]any{"id": row.ID, "code": row.Code, "name": row.Name, "revision": row.Revision, "row_version": row.Version, "code_system": row.CodeSystem, "code_version": row.CodeVersion, "dosage_form": row.DosageForm, "strength": row.Strength, "base_unit": row.BaseUnit, "dispense_unit": row.DispenseUnit, "conversion_factor": row.ConversionFactor, "effective_from": row.EffectiveFrom.Format("2006-01-02"), "effective_to": until})
	return PricingReference{ID: row.ID, Kind: "drug", Code: row.Code, Name: row.Name, Version: row.Revision, Snapshot: snapshot}, err
}
