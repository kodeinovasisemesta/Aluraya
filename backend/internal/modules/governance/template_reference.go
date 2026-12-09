package governance

import (
	"context"
	"encoding/json"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

func clinicalTemplateQuery(ctx context.Context, tx *gorm.DB, facility string) (*gorm.DB, error) {
	if tx == nil || tx.Statement == nil {
		return nil, errors.New("template reference requires transaction")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return nil, errors.New("template reference requires transaction")
	}
	return tx.WithContext(ctx).Model(&Document{}).Clauses(clause.Locking{Strength: "SHARE"}).Where("facility_id=? AND type='clinical_template' AND status='active' AND published_at IS NOT NULL AND effective_at<=?", facility, time.Now().UTC()), nil
}
func clinicalTemplateSnapshot(row Document) (json.RawMessage, error) {
	if row.ContentHash == "" || hashDocument(row) != row.ContentHash {
		return nil, errors.New("published template content hash mismatch")
	}
	return json.Marshal(map[string]any{"id": row.ID, "stream_id": row.StreamID, "type": row.Type, "code": row.Code, "name": row.Title, "title": row.Title, "body": row.Body, "content_type": row.ContentType, "revision": row.Revision, "version": row.Version, "effective_at": row.EffectiveAt, "content_hash": row.ContentHash})
}
func LookupClinicalTemplate(ctx context.Context, tx *gorm.DB, facility, id string) (json.RawMessage, error) {
	q, e := clinicalTemplateQuery(ctx, tx, facility)
	if e != nil {
		return nil, e
	}
	var row Document
	if e = q.Where("id=?", id).Take(&row).Error; e != nil {
		return nil, e
	}
	return clinicalTemplateSnapshot(row)
}
func ListClinicalTemplates(ctx context.Context, tx *gorm.DB, facility string, limit, offset int) ([]json.RawMessage, error) {
	if limit < 1 || limit > 100 || offset < 0 || offset > 100000 {
		return nil, gorm.ErrInvalidData
	}
	q, e := clinicalTemplateQuery(ctx, tx, facility)
	if e != nil {
		return nil, e
	}
	var rows []Document
	if e = q.Order("code,id").Limit(limit).Offset(offset).Find(&rows).Error; e != nil {
		return nil, e
	}
	items := []json.RawMessage{}
	for _, row := range rows {
		snapshot, e := clinicalTemplateSnapshot(row)
		if e != nil {
			return nil, e
		}
		items = append(items, snapshot)
	}
	return items, nil
}
