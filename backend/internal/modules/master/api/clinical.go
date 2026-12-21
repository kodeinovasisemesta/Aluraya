package api

import (
	"context"
	"encoding/json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"regexp"
	"strings"
	"time"
)

var clinicalUUID = regexp.MustCompile(`^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}$`)

func clinicalQuery(ctx context.Context, tx *gorm.DB, facility, kind string, at time.Time) (*gorm.DB, error) {
	if err := pricingTransaction(tx); err != nil {
		return nil, err
	}
	if at.IsZero() {
		return nil, gorm.ErrRecordNotFound
	}
	q := tx.WithContext(ctx).Clauses(clause.Locking{Strength: "SHARE"})
	if kind == "unit" {
		return q.Table("master.organization_nodes").Where("facility_id=? AND kind='unit' AND active=true", facility).Select("jsonb_strip_nulls(jsonb_build_object('id',id,'kind',kind,'code',code,'name',name,'version',version,'service_setting',attributes->>'service_setting')) AS snapshot"), nil
	}
	if kind != "diagnosis" && kind != "procedure" && kind != "examination" && kind != "complaint" {
		return nil, gorm.ErrRecordNotFound
	}
	loc, e := time.LoadLocation("Asia/Jakarta")
	if e != nil {
		loc = time.FixedZone("Asia/Jakarta", 7*60*60)
	}
	date := at.In(loc).Format("2006-01-02")
	snapshot := "jsonb_build_object('id',id,'kind',kind,'code',code,'name',name,'code_system',code_system,'code_version',code_version,'revision',revision,'version',version,'effective_from',effective_from,'effective_to',effective_to,'consent_required',COALESCE(mapping->>'consent_required','true')<>'false')"
	if kind == "diagnosis" || kind == "complaint" {
		// Freeze just the approved terminology pair with the clinical document.
		// Other catalog mapping data can contain unrelated integration metadata.
		snapshot += ` || CASE WHEN mapping #>> '{snomed,system}' = 'http://snomed.info/sct'
			AND jsonb_typeof(mapping #> '{snomed,code}') = 'string'
			AND mapping #>> '{snomed,code}' ~ '^[0-9]{6,18}$'
			AND jsonb_typeof(mapping #> '{snomed,display}') = 'string'
			AND length(trim(mapping #>> '{snomed,display}')) BETWEEN 1 AND 200
			AND octet_length(mapping #>> '{snomed,display}') <= 800
			THEN jsonb_build_object('snomed_code',mapping #>> '{snomed,code}','snomed_display',trim(mapping #>> '{snomed,display}'))
			ELSE '{}'::jsonb END`
	}
	return q.Table("master.catalog_entries").Where("facility_id=? AND kind=? AND status='active' AND effective_from<=?::date AND (effective_to IS NULL OR effective_to>=?::date)", facility, kind, date, date).Select(snapshot + " AS snapshot"), nil
}
func LookupClinicalReference(ctx context.Context, tx *gorm.DB, facility, kind, code string, at time.Time) (json.RawMessage, error) {
	q, e := clinicalQuery(ctx, tx, facility, kind, at)
	if e != nil {
		return nil, e
	}
	if kind == "unit" && clinicalUUID.MatchString(code) {
		q = q.Where("id=?", code)
	} else {
		q = q.Where("lower(code)=lower(?)", strings.TrimSpace(code))
	}
	var row struct{ Snapshot json.RawMessage }
	if e = q.Order("code,id").Take(&row).Error; e != nil {
		return nil, e
	}
	return row.Snapshot, nil
}
func ListClinicalReferences(ctx context.Context, tx *gorm.DB, facility, kind string, at time.Time, limit, offset int) ([]json.RawMessage, error) {
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, gorm.ErrInvalidData
	}
	q, e := clinicalQuery(ctx, tx, facility, kind, at)
	if e != nil {
		return nil, e
	}
	var rows []struct{ Snapshot json.RawMessage }
	if e = q.Order("code,id").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		return nil, e
	}
	result := []json.RawMessage{}
	for _, row := range rows {
		result = append(result, row.Snapshot)
	}
	return result, nil
}
