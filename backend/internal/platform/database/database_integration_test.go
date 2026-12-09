package database

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestRuntimeSchemaAndPermissions(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to migrated runtime database")
	}
	_, db, err := Open(dsn)
	if err != nil {
		t.Fatal("open test database failed")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := Ready(ctx, db, 1); err != nil {
		t.Fatal(err)
	}
	var allowed bool
	if err := db.QueryRowContext(ctx, `SELECT has_schema_privilege(current_user, 'platform', 'CREATE')`).Scan(&allowed); err != nil {
		t.Fatal(err)
	}
	if allowed {
		t.Fatal("runtime role unexpectedly has platform DDL permission")
	}
}
