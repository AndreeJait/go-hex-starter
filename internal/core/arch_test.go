package core_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestDependencyRule fails if a file in internal/core (tests included)
// imports anything but the standard library and internal/core itself.
// golangci-lint's depguard checks the same rule; this test reads the module
// path from go.mod, so it keeps working after gonew renames the module.
func TestDependencyRule(t *testing.T) {
	mod := modulePath(t, "../../go.mod")
	core := mod + "/internal/core"

	fset := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if !isStd(p) && p != core && !strings.HasPrefix(p, core+"/") {
				t.Errorf("%s: imports %q; internal/core may import only the standard library and internal/core "+
					"(define a port in internal/core/service and implement it in internal/adapter)",
					fset.Position(imp.Pos()), p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func modulePath(t *testing.T, gomod string) string {
	t.Helper()
	b, err := os.ReadFile(gomod)
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(b)) {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.Trim(strings.TrimSpace(rest), `"`)
		}
	}
	t.Fatalf("%s: no module line", gomod)
	return ""
}

// isStd reports whether p is a standard library package: its first path
// element has no dot, unlike every module path on a domain.
func isStd(p string) bool {
	first, _, _ := strings.Cut(p, "/")
	return !strings.Contains(first, ".")
}
