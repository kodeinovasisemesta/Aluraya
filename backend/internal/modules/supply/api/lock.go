package api

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"
)

// LockInventory serializes changes and decisions that depend on the current
// net quantity. It must remain held until the caller's transaction ends.
func LockInventory(ctx context.Context, tx *gorm.DB, facility string) error {
	if tx == nil || tx.Statement == nil || facility == "" {
		return errors.New("invalid inventory transaction")
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return errors.New("active inventory transaction required")
	}
	return tx.WithContext(ctx).Exec(`SELECT pg_advisory_xact_lock(hashtextextended(?,0))`, "supply:"+strings.ToLower(facility)).Error
}
