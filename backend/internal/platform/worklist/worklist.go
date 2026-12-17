// Package worklist contains the minimum projection shared by staff dashboards.
// Modules own their selection and authorization rules. No patient identity or
// user-provided link may be returned to a notification surface.
package worklist

import (
	"time"

	"gorm.io/gorm"
)

type Item struct {
	Key       string    `json:"key"`
	Count     int64     `json:"count"`
	UpdatedAt time.Time `json:"updated_at"`
	TargetID  string    `json:"target_id,omitempty"`
}

type List []Item

// Collect summarizes the full set before taking a single link per group.
// Only static owner queries returning key, updated_at and target_id (text)
// are passed here. Bind all request/session values in args.
func (l *List) Collect(tx *gorm.DB, query string, args ...any) error {
	var items []Item
	err := tx.Raw(`SELECT DISTINCT ON (key) key, count(*) OVER (PARTITION BY key) AS count,
        max(updated_at) OVER (PARTITION BY key) AS updated_at, target_id
        FROM (`+query+`) pending ORDER BY key, pending.updated_at, target_id`, args...).Scan(&items).Error
	if err != nil {
		return err
	}
	*l = append(*l, items...)
	return nil
}
