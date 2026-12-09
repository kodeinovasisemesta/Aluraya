package api

import (
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

func prescribingQuery(ctx context.Context, tx *gorm.DB, facility string, at time.Time) (*gorm.DB, error) {
	if tx == nil || tx.Statement == nil {
		return nil, errors.New("prescribing reference requires transaction")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return nil, errors.New("prescribing reference requires transaction")
	}
	if at.IsZero() {
		return nil, gorm.ErrInvalidData
	}
	loc, e := time.LoadLocation("Asia/Jakarta")
	if e != nil {
		loc = time.FixedZone("Asia/Jakarta", 7*60*60)
	}
	date := at.In(loc).Format("2006-01-02")
	return tx.WithContext(ctx).Table("pharmacy.formulary").Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND status='active' AND effective_from<=?::date AND (effective_to IS NULL OR effective_to>=?::date) AND length(dosage_form)>0 AND length(strength)>0 AND length(base_unit)>0 AND length(dispense_unit)>0 AND conversion_factor>0 AND conversion_factor<'Infinity'::numeric", facility, date, date).Select("jsonb_build_object('id',id,'kind','drug','code',code,'name',name,'revision',revision,'version',version,'row_version',version,'code_system',code_system,'code_version',code_version,'dosage_form',dosage_form,'control_class',control_class,'strength',strength,'base_unit',base_unit,'dispense_unit',dispense_unit,'conversion_factor',conversion_factor::text,'effective_from',effective_from,'effective_to',effective_to) AS snapshot"), nil
}

// Prescribing accepts active verified references, never retired price history.
func LookupPrescribingFormulary(ctx context.Context, tx *gorm.DB, facility, code string, at time.Time) (json.RawMessage, error) {
	q, e := prescribingQuery(ctx, tx, facility, at)
	if e != nil {
		return nil, e
	}
	var row struct{ Snapshot json.RawMessage }
	e = q.Where("lower(code)=lower(?)", strings.TrimSpace(code)).Order("revision DESC,id").Take(&row).Error
	return row.Snapshot, e
}
func ListPrescribingFormulary(ctx context.Context, tx *gorm.DB, facility string, at time.Time, limit, offset int) ([]json.RawMessage, error) {
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, gorm.ErrInvalidData
	}
	q, e := prescribingQuery(ctx, tx, facility, at)
	if e != nil {
		return nil, e
	}
	var rows []struct{ Snapshot json.RawMessage }
	if e = q.Order("code,id").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		return nil, e
	}
	items := []json.RawMessage{}
	for _, r := range rows {
		items = append(items, r.Snapshot)
	}
	return items, nil
}
