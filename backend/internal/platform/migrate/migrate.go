// Package migrate applies immutable, checksum-checked PostgreSQL SQL migrations.
package migrate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"time"
)

const advisoryLockID int64 = 518996319032

type Migration struct {
	Version             int64
	Name, Checksum, SQL string
	// LineEndingChecksums are the checksums of the same file with LF and with
	// CRLF line endings. A migration applied from a Windows checkout (CRLF) is
	// not "modified" when the file is later read with LF; any other change is.
	LineEndingChecksums []string
}
type Applied struct {
	Version        int64
	Name, Checksum string
}

var filePattern = regexp.MustCompile(`^([0-9]+)_[a-z0-9_]+\.up\.sql$`)

func Read(dir string) ([]Migration, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, errors.New("read migration directory failed")
	}
	var result []Migration
	seen := map[int64]bool{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		matches := filePattern.FindStringSubmatch(e.Name())
		if matches == nil {
			continue
		}
		version, err := strconv.ParseInt(matches[1], 10, 64)
		if err != nil || version < 1 || seen[version] {
			return nil, fmt.Errorf("invalid or duplicate migration version: %s", e.Name())
		}
		seen[version] = true
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("read migration %s failed", e.Name())
		}
		if len(data) == 0 {
			return nil, fmt.Errorf("migration %s is empty", e.Name())
		}
		hash := sha256.Sum256(data)
		result = append(result, Migration{Version: version, Name: e.Name(), Checksum: hex.EncodeToString(hash[:]), SQL: string(data), LineEndingChecksums: lineEndingChecksums(data)})
	}
	if len(result) == 0 {
		return nil, errors.New("no versioned .up.sql migrations found")
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Version < result[j].Version })
	return result, nil
}

func lineEndingChecksums(data []byte) []string {
	lf := bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	crlf := bytes.ReplaceAll(lf, []byte("\n"), []byte("\r\n"))
	a, b := sha256.Sum256(lf), sha256.Sum256(crlf)
	return []string{hex.EncodeToString(a[:]), hex.EncodeToString(b[:])}
}

func sameMigration(applied string, f Migration) bool {
	if applied == f.Checksum {
		return true
	}
	for _, c := range f.LineEndingChecksums {
		if applied == c {
			return true
		}
	}
	return false
}

func Validate(applied []Applied, files []Migration) error {
	byVersion := map[int64]Migration{}
	for _, f := range files {
		byVersion[f.Version] = f
	}
	for i, a := range applied {
		f, ok := byVersion[a.Version]
		if !ok {
			return fmt.Errorf("applied migration version %d is missing from source", a.Version)
		}
		if a.Name != f.Name || !sameMigration(a.Checksum, f) {
			return fmt.Errorf("applied migration version %d was modified", a.Version)
		}
		if i >= len(files) || files[i].Version != a.Version {
			return errors.New("applied migration history is not an ordered prefix of source")
		}
	}
	return nil
}

func Run(ctx context.Context, db *sql.DB, dir string) (int, error) {
	files, err := Read(dir)
	if err != nil {
		return 0, err
	}
	conn, err := db.Conn(ctx)
	if err != nil {
		return 0, errors.New("migration database connection failed")
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, advisoryLockID); err != nil {
		return 0, errors.New("acquire migration lock failed")
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(unlockCtx, `SELECT pg_advisory_unlock($1)`, advisoryLockID)
	}()
	_, err = conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS platform.schema_migrations (version bigint PRIMARY KEY, name text NOT NULL, checksum text NOT NULL, applied_at timestamptz NOT NULL DEFAULT now())`)
	if err != nil {
		return 0, errors.New("create migration history failed; bootstrap platform schema and migrator role first")
	}
	rows, err := conn.QueryContext(ctx, `SELECT version,name,checksum FROM platform.schema_migrations ORDER BY version`)
	if err != nil {
		return 0, errors.New("read migration history failed")
	}
	var applied []Applied
	seen := map[int64]bool{}
	for rows.Next() {
		var a Applied
		if err := rows.Scan(&a.Version, &a.Name, &a.Checksum); err != nil {
			rows.Close()
			return 0, errors.New("decode migration history failed")
		}
		applied = append(applied, a)
		seen[a.Version] = true
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, errors.New("read migration history failed")
	}
	if err := Validate(applied, files); err != nil {
		return 0, err
	}
	count := 0
	for _, f := range files {
		if seen[f.Version] {
			continue
		}
		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return count, errors.New("begin migration transaction failed")
		}
		if _, err = tx.ExecContext(ctx, f.SQL); err != nil {
			_ = tx.Rollback()
			return count, fmt.Errorf("migration %d failed; transaction rolled back", f.Version)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO platform.schema_migrations(version,name,checksum) VALUES($1,$2,$3)`, f.Version, f.Name, f.Checksum); err != nil {
			_ = tx.Rollback()
			return count, fmt.Errorf("record migration %d failed; transaction rolled back", f.Version)
		}
		if err = tx.Commit(); err != nil {
			return count, fmt.Errorf("commit migration %d failed; inspect history before retry", f.Version)
		}
		count++
	}
	return count, nil
}
