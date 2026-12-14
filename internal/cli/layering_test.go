// layering_test.go checks that this package reaches git error identity through the quarry facade alone.

package cli_test

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

const forbiddenGitsrcImport = "github.com/Knatte18/quarry/internal/gitsrc"

// TestLayering_NoDirectGitsrcImport fails on a direct import of the git plumbing package or its subpackages.
// It parses every .go file of this package, test files included.
// It catches a direct import only: the facade itself imports the plumbing package.
func TestLayering_NoDirectGitsrcImport(t *testing.T) {
	t.Parallel()

	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("filepath.Glob(*.go): %v", err)
	}
	if len(paths) == 0 {
		t.Fatal("filepath.Glob(*.go) found no files; the check would pass without checking anything")
	}

	fset := token.NewFileSet()
	for _, path := range paths {
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parser.ParseFile(%q, ImportsOnly): %v", path, err)
		}
		for _, imp := range f.Imports {
			importPath := strings.Trim(imp.Path.Value, `"`)
			if importPath == forbiddenGitsrcImport || strings.HasPrefix(importPath, forbiddenGitsrcImport+"/") {
				t.Errorf("%s imports %q; reach it through github.com/Knatte18/quarry/quarry", path, importPath)
			}
		}
	}
}
