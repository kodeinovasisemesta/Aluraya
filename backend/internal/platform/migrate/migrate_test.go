package migrate

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestReadSortsVersionsAndChecksums(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"000002_two.up.sql": "SELECT 2;", "000001_one.up.sql": "SELECT 1;", "README.md": "ignored"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	files, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0].Version != 1 || len(files[0].Checksum) != 64 {
		t.Fatalf("unexpected migrations: %+v", files)
	}
}
func TestReadRejectsDuplicateVersion(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"001_one.up.sql", "0001_duplicate.up.sql"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("SELECT 1;"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Read(dir); err == nil {
		t.Fatal("duplicate version accepted")
	}
}
func TestAppliedMigrationCannotChangeOrDisappear(t *testing.T) {
	files := []Migration{{Version: 1, Name: "000001_one.up.sql", Checksum: "original"}}
	if err := Validate([]Applied{{Version: 1, Name: files[0].Name, Checksum: "original"}}, files); err != nil {
		t.Fatal(err)
	}
	for _, a := range []Applied{{Version: 1, Name: files[0].Name, Checksum: "modified"}, {Version: 2, Name: "missing", Checksum: "missing"}} {
		if err := Validate([]Applied{a}, files); err == nil {
			t.Fatal("tampered history accepted")
		}
	}
}

func TestAppliedHistoryCannotHaveAGap(t *testing.T) {
	files := []Migration{{Version: 1, Name: "one", Checksum: "one"}, {Version: 2, Name: "two", Checksum: "two"}, {Version: 3, Name: "three", Checksum: "three"}}
	if err := Validate([]Applied{{Version: 1, Name: "one", Checksum: "one"}, {Version: 3, Name: "three", Checksum: "three"}}, files); err == nil {
		t.Fatal("history gap was accepted")
	}
}

func TestLineEndingOnlyDifferenceIsNotAModification(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "000001_one.up.sql"), []byte("SELECT 1;\nSELECT 2;\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	files, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	crlf := sha256.Sum256([]byte("SELECT 1;\r\nSELECT 2;\r\n"))
	if err := Validate([]Applied{{Version: 1, Name: "000001_one.up.sql", Checksum: hex.EncodeToString(crlf[:])}}, files); err != nil {
		t.Fatalf("migration applied from a CRLF checkout rejected: %v", err)
	}
	changed := sha256.Sum256([]byte("SELECT 1;\r\nSELECT 3;\r\n"))
	if err := Validate([]Applied{{Version: 1, Name: "000001_one.up.sql", Checksum: hex.EncodeToString(changed[:])}}, files); err == nil {
		t.Fatal("a real content change was accepted")
	}
}
