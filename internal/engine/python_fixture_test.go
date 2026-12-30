// python_fixture_test.go covers the table of contents over the fixture tree testdata/python/tree.
// It checks the tree's flags, headers, package docs, units and glyphs.
// It also checks that a Go directory keeps its package beside more Python files than Go files.
// A symlinked __init__.py, which a committed tree cannot carry, is built under .scratch/.

package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Knatte18/quarry/glyph"
)

// pythonCheckout returns the root of the Python checkout named by QUARRY_PYTHON_REPO.
// It never reads a tracked machine-specific path.
// It skips, with the reason, when the variable is unset or names no directory.
func pythonCheckout(t testing.TB) string {
	t.Helper()

	repo := os.Getenv("QUARRY_PYTHON_REPO")
	if repo == "" {
		t.Skip("QUARRY_PYTHON_REPO is unset; this machine has no Python checkout")
	}
	info, err := os.Stat(repo)
	if err != nil || !info.IsDir() {
		t.Skipf("QUARRY_PYTHON_REPO %q is not an existing directory; this machine has no Python checkout", repo)
	}
	return repo
}

// TestRoundTrip_PythonCheckout runs the round trip over a real Python checkout named by QUARRY_PYTHON_REPO.
// For every Python glyph the walk lists, the unit lookup's spans equal the walk's, whatever the resolve status.
// Every Python id also round-trips through glyph.Parse and String.
// It fails when the walk lists no Python symbol, and logs how many Python glyphs it checked.
func TestRoundTrip_PythonCheckout(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("skipping the Python checkout round trip in -short mode")
	}
	r := openRepo(t, pythonCheckout(t))

	walked := assertSymbolRoundTrip(t, r)

	checked := 0
	for _, sym := range walked {
		if sym.lang != glyph.Python {
			continue
		}
		checked++
		parsed, err := glyph.Parse(glyph.Python, sym.id)
		if err != nil {
			t.Errorf("glyph.Parse(Python, %q) failed: %v", sym.id, err)
			continue
		}
		if got := parsed.String(); got != sym.id {
			t.Errorf("glyph.Parse(Python, %q).String() = %q; want %q", sym.id, got, sym.id)
		}
	}
	if checked == 0 {
		t.Fatal("the walk listed no Python symbol; the round trip checked no Python glyph")
	}
	t.Logf("checked %d Python glyphs", checked)
}

// pythonFixtureDir returns the answer for the repository-relative directory dir inside answer.
// It fails the test when answer holds none.
func pythonFixtureDir(t *testing.T, answer DirAnswer, dir string) DirAnswer {
	t.Helper()
	if answer.Dir == dir {
		return answer
	}
	for _, child := range answer.Dirs {
		if child.Dir == dir || len(dir) > len(child.Dir) && dir[:len(child.Dir)+1] == child.Dir+"/" {
			return pythonFixtureDir(t, child, dir)
		}
	}
	t.Fatalf("no directory answer for %q below %q", dir, answer.Dir)
	return DirAnswer{}
}

func TestPythonFixture_TOC(t *testing.T) {
	t.Parallel()
	r := openRepo(t, filepath.Join(repoModuleRoot(t), "internal", "engine", "testdata", "python", "tree"))
	root, err := r.TOC(".", TOCOptions{Depth: DepthAll, Symbols: boolPtr(true)})
	if err != nil {
		t.Fatalf(`TOC(".") returned error: %v`, err)
	}

	t.Run("SourceLayoutPackage", func(t *testing.T) {
		t.Parallel()
		shop := pythonFixtureDir(t, root, "src/shop")
		if shop.Doc != "The shop package." || shop.Package != "" || shop.Language != "" {
			t.Errorf("src/shop doc/package/language = %q/%q/%q; want the __init__.py docstring and no package", shop.Doc, shop.Package, shop.Language)
		}
		init := entryByName(t, shop.Files, "__init__.py")
		if ids := entrySymbolIDs(init); !reflect.DeepEqual(ids, []string{"shop#open_shop"}) {
			t.Errorf("__init__.py symbol ids = %v; want [shop#open_shop]", ids)
		}
		if init.Header != "The shop package." || init.Language != "python" {
			t.Errorf("__init__.py header/language = %q/%q; want the docstring's first paragraph and python", init.Header, init.Language)
		}
		test := entryByName(t, shop.Files, "test_cart.py")
		if ids := entrySymbolIDs(test); !test.Test || !reflect.DeepEqual(ids, []string{"shop.test_cart#test_total"}) {
			t.Errorf("test_cart.py test/ids = %v/%v; want true/[shop.test_cart#test_total]", test.Test, ids)
		}
		generated := entryByName(t, shop.Files, "cart_pb2.py")
		if ids := entrySymbolIDs(generated); !generated.Generated || generated.Header != "Generated protocol buffer code." ||
			!reflect.DeepEqual(ids, []string{"shop.cart_pb2#Message"}) {
			t.Errorf("cart_pb2.py generated/header/ids = %v/%q/%v; want true, its docstring and [shop.cart_pb2#Message]", generated.Generated, generated.Header, ids)
		}
	})

	t.Run("Declarations", func(t *testing.T) {
		t.Parallel()
		cart := entryByName(t, pythonFixtureDir(t, root, "src/shop").Files, "cart.py")
		if cart.Header != "Shopping cart model." || cart.Lossy {
			t.Errorf("cart.py header/lossy = %q/%v; want the docstring's first paragraph and false", cart.Header, cart.Lossy)
		}
		want := []struct {
			id        string
			kind      Kind
			start     int
			sigEnd    int
			end       int
			signature string
			doc       string
		}{
			{"shop.cart#total", KindFunction, 10, 10, 16, "def total(items):", "Return the sum of item prices."},
			{"shop.cart#total.price", KindFunction, 13, 13, 14, "def price(item):", ""},
			{"shop.cart#Cart", KindType, 19, 19, 44, "class Cart:", "A cart of items.\n\nHolds lines."},
			{"shop.cart#Cart.size", KindMethod, 25, 27, 28, "def size(self) -> int:", ""},
			{"shop.cart#Cart.checkout", KindMethod, 30, 32, 36, "async def checkout(\n        self, *, retries: int = 3\n    ) -> bool:", ""},
			{"shop.cart#Cart.checkout.attempt", KindFunction, 33, 33, 34, "def attempt():", ""},
			{"shop.cart#Cart.dump", KindMethod, 39, 39, 40, "def dump(self):", ""},
			{"shop.cart#Cart.Line", KindType, 42, 42, 44, "class Line(Base, metaclass=Meta):", ""},
			{"shop.cart#Cart.Line.cost", KindMethod, 43, 43, 44, "def cost(self):", ""},
		}
		got := *cart.Symbols
		if len(got) != len(want) {
			t.Fatalf("cart.py symbol ids = %v; want %d symbols", entrySymbolIDs(cart), len(want))
		}
		for i, w := range want {
			g := got[i]
			if g.ID != w.id || g.Kind != w.kind || g.Start != w.start || g.SigEnd != w.sigEnd || g.End != w.end ||
				g.Signature != w.signature || g.Doc != w.doc {
				t.Errorf("cart.py symbol %d = %s %s %d-%d-%d %q %q; want %s %s %d-%d-%d %q %q", i,
					g.ID, g.Kind, g.Start, g.SigEnd, g.End, g.Signature, g.Doc,
					w.id, w.kind, w.start, w.sigEnd, w.end, w.signature, w.doc)
			}
		}
	})

	t.Run("MixedDirectoryKeepsItsGoPackage", func(t *testing.T) {
		t.Parallel()
		flat := pythonFixtureDir(t, root, "flat")
		if flat.Package != "flat" || flat.Language != "go" || flat.Doc != "Package flat is the Go side of the mixed directory." {
			t.Errorf("flat package/language/doc = %q/%q/%q; want the Go package and its documentation", flat.Package, flat.Language, flat.Doc)
		}
		lib := entryByName(t, flat.Files, "lib.go")
		if lib.Package != "" || lib.Language != "" {
			t.Errorf("lib.go package/language = %q/%q; want no deviation keys", lib.Package, lib.Language)
		}
		core := entryByName(t, flat.Files, "core.py")
		if ids := entrySymbolIDs(core); core.Language != "python" || !reflect.DeepEqual(ids, []string{"flat.core#helper"}) {
			t.Errorf("core.py language/ids = %q/%v; want python/[flat.core#helper]", core.Language, ids)
		}
		helpers := entryByName(t, flat.Files, "helpers_test.py")
		if ids := entrySymbolIDs(helpers); !helpers.Test || !reflect.DeepEqual(ids, []string{"flat.helpers_test#test_helper"}) {
			t.Errorf("helpers_test.py test/ids = %v/%v; want true/[flat.helpers_test#test_helper]", helpers.Test, ids)
		}
	})

	t.Run("IgnoredInitCountsAbsent", func(t *testing.T) {
		t.Parallel()
		hidden := pythonFixtureDir(t, root, "flat/hidden")
		if hidden.Doc != "" || len(hidden.Files) != 1 {
			t.Errorf("flat/hidden doc/files = %q/%+v; want no doc and only mod.py", hidden.Doc, hidden.Files)
		}
		mod := entryByName(t, hidden.Files, "mod.py")
		if ids := entrySymbolIDs(mod); !reflect.DeepEqual(ids, []string{"mod#visible"}) {
			t.Errorf("mod.py symbol ids = %v; want [mod#visible] from the source root flat/hidden", ids)
		}

		named := tocWithSymbols(t, r, "flat/hidden/__init__.py").Files[0]
		if ids := entrySymbolIDs(named); !named.Lossy || !reflect.DeepEqual(ids, []string{}) || named.Header != "Hidden package." {
			t.Errorf("flat/hidden/__init__.py lossy/ids/header = %v/%v/%q; want true, no ids and its docstring", named.Lossy, ids, named.Header)
		}
	})

	t.Run("OverloadStubs", func(t *testing.T) {
		t.Parallel()
		pkgs := pythonFixtureDir(t, root, "pkgs")
		overloads := entryByName(t, pkgs.Files, "overloads.py")
		wantOverloads := []string{
			"overloads#parse", "overloads#parse", "overloads#parse",
			"overloads#Temperature", "overloads#Temperature.celsius", "overloads#Temperature.celsius",
			"overloads#Temperature.celsius", "overloads#pick", "overloads#pick",
		}
		if ids := entrySymbolIDs(overloads); overloads.Lossy || !reflect.DeepEqual(ids, wantOverloads) {
			t.Errorf("overloads.py lossy/ids = %v/%v; want false/%v", overloads.Lossy, ids, wantOverloads)
		}
		stubs := entryByName(t, pkgs.Files, "stubs.py")
		if ids := entrySymbolIDs(stubs); stubs.Lossy || !reflect.DeepEqual(ids, []string{"stubs#only", "stubs#only", "stubs#kept"}) {
			t.Errorf("stubs.py lossy/ids = %v/%v; want false/[stubs#only stubs#only stubs#kept]", stubs.Lossy, ids)
		}
	})

	t.Run("ScriptsBesideNoInit", func(t *testing.T) {
		t.Parallel()
		scripts := pythonFixtureDir(t, root, "scripts")
		if scripts.Package != "Fixture.Scripts" || scripts.Language != "csharp" {
			t.Errorf("scripts package/language = %q/%q; want the C# namespace", scripts.Package, scripts.Language)
		}
		tool := entryByName(t, scripts.Files, "tool.py")
		if ids := entrySymbolIDs(tool); tool.Header != "A command-line tool." || !reflect.DeepEqual(ids, []string{"tool#main"}) {
			t.Errorf("tool.py header/ids = %q/%v; want its docstring and [tool#main]", tool.Header, ids)
		}
		hyphenated := entryByName(t, scripts.Files, "my-script.py")
		if ids := entrySymbolIDs(hyphenated); !hyphenated.Lossy || !reflect.DeepEqual(ids, []string{}) {
			t.Errorf("my-script.py lossy/ids = %v/%v; want true and no ids", hyphenated.Lossy, ids)
		}
		if ids := entrySymbolIDs(entryByName(t, scripts.Files, "Tool.cs")); !reflect.DeepEqual(ids, []string{"Fixture.Scripts#Tool"}) {
			t.Errorf("Tool.cs symbol ids = %v; want [Fixture.Scripts#Tool]", ids)
		}
	})
}

func TestPythonUnit_SymlinkedInitCountsAbsent(t *testing.T) {
	t.Parallel()
	root := writeScratchTree(t, "python-symlinked-init", map[string]string{
		"lib/pkg/mod.py":  "def f():\n    pass\n",
		"lib/pkg/real.py": "\"\"\"Real.\"\"\"\n",
	})
	if err := os.Symlink("real.py", filepath.Join(root, "lib", "pkg", "__init__.py")); err != nil {
		t.Fatalf("os.Symlink: %v", err)
	}
	r := openRepo(t, root)

	got := tocWithSymbols(t, r, "lib/pkg")
	if ids := entrySymbolIDs(entryByName(t, got.Files, "mod.py")); !reflect.DeepEqual(ids, []string{"mod#f"}) {
		t.Errorf("mod.py symbol ids = %v; want [mod#f] beside a symlinked __init__.py", ids)
	}
	if got.Doc != "" {
		t.Errorf("lib/pkg doc = %q; want none from a symlinked __init__.py", got.Doc)
	}
}
