package architecture_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// Every future module inherits this guard: implementation imports may not reach
// across another module; cross-module calls must use its exported api boundary.
func TestModuleImportBoundaries(t *testing.T) {
	_, filename, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(filename), "..", "modules")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		own := strings.Split(filepath.ToSlash(rel), "/")[0]
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range file.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			const prefix = "aluraya/backend/internal/modules/"
			if strings.HasPrefix(p, prefix) {
				parts := strings.Split(strings.TrimPrefix(p, prefix), "/")
				if parts[0] != own && (len(parts) < 2 || parts[1] != "api") {
					t.Errorf("%s imports another module implementation %s; use its api contract", rel, p)
				}
			}
			if strings.Contains(filepath.ToSlash(rel), "/domain/") && (strings.HasPrefix(p, "gorm.io/") || strings.HasPrefix(p, "net/http")) {
				t.Errorf("domain file %s imports infrastructure %s", rel, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
