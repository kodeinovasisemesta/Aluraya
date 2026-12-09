package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Open does not ping automatically: the process can expose liveness while its
// database is unavailable. Readiness is checked separately with a deadline.
func Open(dsn string) (*gorm.DB, *sql.DB, error) {
	gdb, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		DisableAutomaticPing: true,
		Logger:               logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, nil, fmt.Errorf("initialize database driver: %w", err)
	}
	db, err := gdb.DB()
	if err != nil {
		return nil, nil, fmt.Errorf("initialize connection pool: %w", err)
	}
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)
	db.SetConnMaxIdleTime(5 * time.Minute)
	return gdb, db, nil
}

func Ready(ctx context.Context, db *sql.DB, expectedVersion int64) error {
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("database unavailable")
	}
	var applied int64
	if expectedVersion < 1 {
		return fmt.Errorf("invalid expected schema version")
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM platform.schema_migrations WHERE version BETWEEN 1 AND $1`, expectedVersion).Scan(&applied); err != nil {
		return fmt.Errorf("schema unavailable")
	}
	if applied != expectedVersion {
		return fmt.Errorf("required schema migration is missing")
	}
	return nil
}
