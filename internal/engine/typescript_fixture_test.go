// typescript_fixture_test.go covers the table of contents over the fixture tree testdata/typescript/tree.
// It checks the tree's glyphs, kinds, spans, docs, headers and flags, and which files are lossy.
// It also checks that a Go directory keeps its package beside more TypeScript files than Go files.
// Paths a committed tree cannot carry, a symlinked directory and a path with a space, are built under .scratch/.
// The round trip over a real TypeScript checkout, named by QUARRY_TYPESCRIPT_REPO, runs here too.

package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Knatte18/quarry/glyph"
)

// typeScriptCheckout returns the root of the TypeScript checkout named by QUARRY_TYPESCRIPT_REPO.
// It never reads a tracked machine-specific path.
// It skips, with the reason, when the variable is unset or names no directory.
func typeScriptCheckout(t testing.TB) string {
	t.Helper()

	repo := os.Getenv("QUARRY_TYPESCRIPT_REPO")
	if repo == "" {
		t.Skip("QUARRY_TYPESCRIPT_REPO is unset; this machine has no TypeScript checkout")
	}
	info, err := os.Stat(repo)
	if err != nil || !info.IsDir() {
		t.Skipf("QUARRY_TYPESCRIPT_REPO %q is not an existing directory; this machine has no TypeScript checkout", repo)
	}
	return repo
}

// TestRoundTrip_TypeScriptCheckout runs the round trip over a real TypeScript checkout named by QUARRY_TYPESCRIPT_REPO.
// For every TypeScript glyph the walk lists, the unit lookup's spans equal the walk's, whatever the resolve status.
// It fails when the walk lists no TypeScript symbol, and logs how many TypeScript glyphs it checked.
// The span comparison reads both sides from one extraction, so a file the grammar cannot parse passes it;
// the test therefore also fails on every lossy TypeScript file whose path the unit alphabet spells, naming its path.
// A lossy file whose path the alphabet cannot spell is lossy by design, so it is logged and never fails the run.
func TestRoundTrip_TypeScriptCheckout(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("skipping the TypeScript checkout round trip in -short mode")
	}
	r := openRepo(t, typeScriptCheckout(t))

	walked := assertSymbolRoundTrip(t, r)
	checked := 0
	for _, sym := range walked {
		if sym.lang == glyph.TypeScript {
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("the walk listed no TypeScript symbol; the round trip checked no TypeScript glyph")
	}
	t.Logf("checked %d TypeScript glyphs", checked)

	root, err := r.TOC(".", TOCOptions{Depth: DepthAll, Symbols: boolPtr(false)})
	if err != nil {
		t.Fatalf(`TOC(".", {Depth: DepthAll, Symbols: false}) failed: %v`, err)
	}
	var visit func(d DirAnswer)
	visit = func(d DirAnswer) {
		for _, entry := range d.Files {
			file := joinRel(d.Dir, entry.Name)
			if lang, _ := LanguageForExtension(filepath.Ext(file)); lang != string(glyph.TypeScript) || !entry.Lossy {
				continue
			}
			if _, spellable := TypeScriptUnit(file); spellable {
				t.Errorf("%s is lossy; a TypeScript file whose path the unit alphabet spells must parse whole", file)
			} else {
				t.Logf("%s is lossy: the unit alphabet cannot spell its path", file)
			}
		}
		for _, child := range d.Dirs {
			visit(child)
		}
	}
	visit(root)
}

// typeScriptRow is one symbol's id, kind and span as a table of contents lists it.
type typeScriptRow struct {
	id                 string
	kind               Kind
	start, sigEnd, end int
}

// typeScriptRows returns the id, kind and span of every symbol entry lists.
func typeScriptRows(entry FileEntry) []typeScriptRow {
	if entry.Symbols == nil {
		return nil
	}
	rows := make([]typeScriptRow, len(*entry.Symbols))
	for i, sym := range *entry.Symbols {
		rows[i] = typeScriptRow{id: sym.ID, kind: sym.Kind, start: sym.Start, sigEnd: sym.SigEnd, end: sym.End}
	}
	return rows
}

// assertTypeScriptRows fails the test, row by row, when entry's symbols differ from want.
func assertTypeScriptRows(t *testing.T, entry FileEntry, want []typeScriptRow) {
	t.Helper()
	got := typeScriptRows(entry)
	if len(got) != len(want) {
		t.Fatalf("%s symbol ids = %v; want %d symbols", entry.Name, entrySymbolIDs(entry), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s symbol %d = %+v; want %+v", entry.Name, i, got[i], want[i])
		}
	}
}

// typeScriptSymbol returns the first symbol entry lists under id, failing the test when it lists none.
func typeScriptSymbol(t *testing.T, entry FileEntry, id string) Symbol {
	t.Helper()
	for _, sym := range *entry.Symbols {
		if sym.ID == id {
			return sym
		}
	}
	t.Fatalf("%s lists no symbol %q", entry.Name, id)
	return Symbol{}
}

func TestTypeScriptFixture_TOC(t *testing.T) {
	t.Parallel()
	r := openRepo(t, filepath.Join(repoModuleRoot(t), "internal", "engine", "testdata", "typescript", "tree"))
	root, err := r.TOC(".", TOCOptions{Depth: DepthAll, Symbols: boolPtr(true)})
	if err != nil {
		t.Fatalf(`TOC(".") returned error: %v`, err)
	}

	t.Run("Declarations", func(t *testing.T) {
		t.Parallel()
		cart := entryByName(t, pythonFixtureDir(t, root, "src/app").Files, "cart.ts")
		const u = "src/app/cart.ts#"
		assertTypeScriptRows(t, cart, []typeScriptRow{
			{u + "Cart", KindType, 9, 10, 46},
			{u + "Cart.items", KindField, 11, 12, 12},
			{u + "Cart.limit", KindField, 13, 13, 13},
			{u + "Cart.constructor", KindConstructor, 19, 19, 21},
			{u + "Cart.add", KindMethod, 23, 25, 27},
			{u + "Cart.size", KindProperty, 29, 29, 31},
			{u + "Cart.size", KindProperty, 33, 33, 33},
			{u + "Cart.remove", KindMethod, 35, 35, 35},
			{u + "Cart.remove", KindMethod, 36, 36, 36},
			{u + "Cart.remove", KindMethod, 37, 37, 37},
			{u + "Cart.lines", KindMethod, 39, 39, 39},
			{u + "Cart.delete", KindMethod, 41, 41, 41},
			{u + "Shape", KindType, 48, 49, 55},
			{u + "Shape.area", KindMethod, 50, 50, 50},
			{u + "Shape.sides", KindField, 51, 51, 51},
			{u + "Shape.describe", KindMethod, 52, 52, 54},
			{u + "Item", KindType, 57, 57, 66},
			{u + "Item.id", KindProperty, 58, 58, 58},
			{u + "Item.price", KindProperty, 59, 59, 59},
			{u + "Item.total", KindMethod, 60, 60, 60},
			{u + "Item.label", KindProperty, 61, 61, 61},
			{u + "Money", KindType, 68, 68, 68},
			{u + "Color", KindType, 70, 70, 74},
			{u + "Color.Red", KindConst, 71, 71, 71},
			{u + "Color.Green", KindConst, 72, 72, 72},
			{u + "Direction", KindType, 76, 76, 76},
			{u + "Direction.Up", KindConst, 76, 76, 76},
			{u + "Direction.Down", KindConst, 76, 76, 76},
			{u + "total", KindFunction, 78, 78, 81},
			{u + "ids", KindFunction, 83, 83, 83},
			{u + "checkout", KindFunction, 85, 87, 89},
			{u + "parse", KindFunction, 91, 91, 91},
			{u + "parse", KindFunction, 92, 92, 92},
			{u + "parse", KindFunction, 93, 93, 95},
			{u + "boot", KindFunction, 97, 97, 97},
			{u + "format", KindFunction, 99, 99, 99},
			{u + "render", KindFunction, 101, 101, 103},
			{u + "TAX", KindConst, 105, 105, 105},
			{u + "discount", KindFunction, 106, 106, 106},
			{u + "label", KindConst, 107, 107, 107},
			{u + "counter", KindVar, 108, 108, 108},
			{u + "legacy", KindVar, 109, 109, 109},
			{u + "shopper", KindConst, 113, 113, 113},
			{u + "Anonymous", KindConst, 114, 114, 114},
			{u + "Store", KindType, 129, 129, 131},
		})
		if cart.Lossy || cart.Header != "Shopping cart model." {
			t.Errorf("cart.ts lossy/header = %v/%q; want false and the JSDoc block's first paragraph", cart.Lossy, cart.Header)
		}

		heads := []struct {
			id, signature, doc string
		}{
			{u + "Cart.items", "items: Item[]", "The lines in the cart."},
			{u + "Cart.add", "@logged\n  @traced()\n  add(item: Item): void", ""},
			{u + "Shape", "export abstract class Shape", "A shape with an area."},
			{u + "Color.Green", "Green", ""},
			{u + "TAX", "export const TAX", ""},
			{u + "discount", "export const discount = (price: number) =>", ""},
			{u + "label", "export const label: string", ""},
			{u + "parse", "export function parse(text: string): Item", ""},
		}
		for _, h := range heads {
			sym := typeScriptSymbol(t, cart, h.id)
			if sym.Signature != h.signature || sym.Doc != h.doc {
				t.Errorf("%s signature/doc = %q/%q; want %q/%q", h.id, sym.Signature, sym.Doc, h.signature, h.doc)
			}
		}
	})

	t.Run("NamespacesAndMergedDeclarations", func(t *testing.T) {
		t.Parallel()
		shapes := entryByName(t, pythonFixtureDir(t, root, "src/app").Files, "shapes.ts")
		const u = "src/app/shapes.ts#"
		assertTypeScriptRows(t, shapes, []typeScriptRow{
			{u + "Shapes", KindType, 3, 3, 16},
			{u + "Shapes.Circle", KindType, 4, 4, 8},
			{u + "Shapes.Circle.area", KindMethod, 5, 5, 7},
			{u + "Shapes.PI", KindConst, 9, 9, 9},
			{u + "Shapes.Inner", KindType, 10, 10, 12},
			{u + "Shapes.Inner.helper", KindFunction, 11, 11, 11},
			{u + "Shapes.local", KindFunction, 13, 13, 15},
			{u + "Shapes", KindType, 18, 18, 22},
			{u + "Shapes.Options", KindType, 19, 19, 21},
			{u + "Shapes.Options.radius", KindProperty, 20, 20, 20},
			{u + "Legacy", KindType, 24, 24, 26},
			{u + "Legacy.version", KindVar, 25, 25, 25},
			{u + "Geo", KindType, 28, 28, 30},
			{u + "Geo.Units", KindType, 28, 28, 30},
			{u + "Geo.Units.Meter", KindConst, 29, 29, 29},
			{u + "Geo", KindType, 32, 32, 34},
			{u + "Geo.Origin", KindConst, 33, 33, 33},
			{u + "Album", KindType, 36, 36, 38},
			{u + "Album.title", KindField, 37, 37, 37},
			{u + "Album", KindType, 39, 39, 41},
			{u + "Album.Kind", KindConst, 40, 40, 40},
			{u + "build", KindFunction, 43, 43, 43},
			{u + "build", KindType, 44, 44, 46},
			{u + "build.version", KindConst, 45, 45, 45},
			{u + "Level", KindType, 48, 48, 48},
			{u + "Level.Low", KindConst, 48, 48, 48},
			{u + "Level", KindType, 49, 49, 49},
			{u + "Level.High", KindConst, 49, 49, 49},
			{u + "Point", KindType, 51, 51, 51},
			{u + "Point.x", KindProperty, 51, 51, 51},
			{u + "Point", KindType, 52, 52, 52},
			{u + "Point.y", KindProperty, 52, 52, 52},
			{u + "Pair", KindType, 54, 54, 54},
			{u + "Pair", KindFunction, 55, 55, 55},
		})
	})

	t.Run("DeclarationFileAndAmbientModules", func(t *testing.T) {
		t.Parallel()
		env := entryByName(t, pythonFixtureDir(t, root, "types").Files, "env.d.ts")
		const u = "types/env.d.ts#"
		want := []string{
			u + "VERSION", u + "boot", u + "App", u + "App.Config", u + "App.Config.debug",
			u + "Env", u + "Env.NODE_ENV", u + "Plugins", u + "Plugins.load",
		}
		if ids := entrySymbolIDs(env); env.Lossy || env.Header != "" || !reflect.DeepEqual(ids, want) {
			t.Errorf("env.d.ts lossy/header/ids = %v/%q/%v; want false, no header past the reference directive, and %v", env.Lossy, env.Header, ids, want)
		}
	})

	t.Run("ExtensionsAndIndex", func(t *testing.T) {
		t.Parallel()
		files := map[string][]string{
			"src/app/index.ts": {"src/app/index.ts#main"},
			"lib/esm.mts":      {"lib/esm.mts#esm"},
			"lib/cjs.cts":      {"lib/cjs.cts#cjs"},
			"scripts/cli.ts":   {"scripts/cli.ts#value", "scripts/cli.ts#size", "scripts/cli.ts#twice"},
		}
		for file, want := range files {
			dir, base := splitDirBase(file)
			entry := entryByName(t, pythonFixtureDir(t, root, dir).Files, base)
			if ids := entrySymbolIDs(entry); entry.Lossy || entry.Language != "typescript" || !reflect.DeepEqual(ids, want) {
				t.Errorf("%s lossy/language/ids = %v/%q/%v; want false/typescript/%v", file, entry.Lossy, entry.Language, ids, want)
			}
		}

		button := entryByName(t, pythonFixtureDir(t, root, "src/ui").Files, "Button.tsx")
		const u = "src/ui/Button.tsx#"
		assertTypeScriptRows(t, button, []typeScriptRow{
			{u + "ButtonProps", KindType, 3, 3, 6},
			{u + "ButtonProps.label", KindProperty, 4, 4, 4},
			{u + "ButtonProps.onClick", KindProperty, 5, 5, 5},
			{u + "Button", KindFunction, 8, 9, 11},
			{u + "App", KindFunction, 13, 13, 16},
		})
		if doc := typeScriptSymbol(t, button, u+"Button").Doc; button.Lossy || doc != "A clickable button." {
			t.Errorf("Button.tsx lossy/Button doc = %v/%q; want false and its JSDoc", button.Lossy, doc)
		}
	})

	t.Run("HeadersAndFlags", func(t *testing.T) {
		t.Parallel()
		cli := entryByName(t, pythonFixtureDir(t, root, "scripts").Files, "cli.ts")
		if cli.Header != "The command-line entry point." {
			t.Errorf("cli.ts header = %q; want the JSDoc block after the shebang and the @ts-nocheck directive", cli.Header)
		}
		for _, file := range []string{"gen/schema.ts", "gen/proto.ts"} {
			dir, base := splitDirBase(file)
			if entry := entryByName(t, pythonFixtureDir(t, root, dir).Files, base); !entry.Generated {
				t.Errorf("%s generated = false; want true", file)
			}
		}
		tests := map[string]bool{
			"src/app/cart.test.ts":   true,
			"src/ui/Button.spec.tsx": true,
			"src/app/cart.ts":        false,
			"src/ui/Button.tsx":      false,
		}
		for file, want := range tests {
			dir, base := splitDirBase(file)
			if entry := entryByName(t, pythonFixtureDir(t, root, dir).Files, base); entry.Test != want || entry.Generated {
				t.Errorf("%s test/generated = %v/%v; want %v/false", file, entry.Test, entry.Generated, want)
			}
		}
	})

	t.Run("OnlyParseErrorsOutsideFunctionBodiesAreLossy", func(t *testing.T) {
		t.Parallel()
		var visit func(d DirAnswer)
		seen := 0
		visit = func(d DirAnswer) {
			for _, entry := range d.Files {
				file := joinRel(d.Dir, entry.Name)
				if lang, _ := LanguageForExtension(filepath.Ext(file)); lang != "typescript" {
					continue
				}
				seen++
				if want := filepath.Dir(file) == "broken"; entry.Lossy != want || entry.Error != "" {
					t.Errorf("%s lossy/error = %v/%q; want %v and no error", file, entry.Lossy, entry.Error, want)
				}
			}
			for _, child := range d.Dirs {
				visit(child)
			}
		}
		visit(root)
		if seen == 0 {
			t.Fatal("the walk listed no TypeScript file")
		}

		// Every function body in mocks.ts holds a call whose type argument is an import type,
		// which the grammar cannot parse.
		mocks := entryByName(t, pythonFixtureDir(t, root, "src/app").Files, "mocks.ts")
		const u = "src/app/mocks.ts#"
		assertTypeScriptRows(t, mocks, []typeScriptRow{
			{u + "importOriginal", KindFunction, 1, 1, 1},
			{u + "loadCart", KindFunction, 12, 12, 14},
			{u + "Loader", KindType, 16, 16, 20},
			{u + "Loader.load", KindMethod, 17, 17, 19},
			{u + "loaded", KindConst, 22, 22, 22},
		})
	})

	t.Run("GoDirectoryKeepsItsPackage", func(t *testing.T) {
		t.Parallel()
		gopkg := pythonFixtureDir(t, root, "gopkg")
		if gopkg.Package != "gopkg" || gopkg.Language != "go" ||
			gopkg.Doc != "Package gopkg is the Go side of a directory holding more TypeScript files than Go files." {
			t.Errorf("gopkg package/language/doc = %q/%q/%q; want the Go package and its documentation", gopkg.Package, gopkg.Language, gopkg.Doc)
		}
		a := entryByName(t, gopkg.Files, "a.ts")
		if ids := entrySymbolIDs(a); a.Language != "typescript" || a.Package != "" || !reflect.DeepEqual(ids, []string{"gopkg/a.ts#a"}) {
			t.Errorf("a.ts language/package/ids = %q/%q/%v; want typescript, no package and [gopkg/a.ts#a]", a.Language, a.Package, ids)
		}
	})

	t.Run("DecoysKeepTheirOwnLanguages", func(t *testing.T) {
		t.Parallel()
		decoys := pythonFixtureDir(t, root, "decoys").Files
		want := map[string][]string{
			"real.ts":  {"decoys/real.ts#real"},
			"Decoy.cs": {"Fixture.Decoys#Decoy"},
			"decoy.py": {"decoy#decoy"},
			"decoy.go": {"decoys#Decoy"},
		}
		for base, wantIDs := range want {
			if ids := entrySymbolIDs(entryByName(t, decoys, base)); !reflect.DeepEqual(ids, wantIDs) {
				t.Errorf("decoys/%s ids = %v; want %v", base, ids, wantIDs)
			}
		}
	})

	t.Run("IgnoredFileCountsAbsent", func(t *testing.T) {
		t.Parallel()
		for _, entry := range pythonFixtureDir(t, root, "src").Files {
			if entry.Name == "ignored.ts" {
				t.Errorf("the walk listed the gitignored src/ignored.ts")
			}
		}
		named := tocWithSymbols(t, r, "src/ignored.ts").Files[0]
		if ids := entrySymbolIDs(named); !named.Lossy || !reflect.DeepEqual(ids, []string{}) {
			t.Errorf("src/ignored.ts named explicitly lossy/ids = %v/%v; want true and no ids", named.Lossy, ids)
		}
	})
}

func TestTypeScriptUnit_UncountedAndUnspellableFilesAreLossy(t *testing.T) {
	t.Parallel()
	root := writeScratchTree(t, "typescript-uncounted", map[string]string{
		"real/x.ts":     "export const x = 1;\n",
		"my app/y.ts":   "export const y = 1;\n",
		"upper/Z.TS":    "export const z = 1;\n",
		"plain/fine.ts": "export const fine = 1;\n",
	})
	if err := os.Symlink("real", filepath.Join(root, "link")); err != nil {
		t.Fatalf("os.Symlink: %v", err)
	}
	r := openRepo(t, root)

	for _, target := range []string{"link/x.ts", "my app/y.ts", "upper/Z.TS"} {
		entry := tocWithSymbols(t, r, target).Files[0]
		if ids := entrySymbolIDs(entry); !entry.Lossy || !reflect.DeepEqual(ids, []string{}) {
			t.Errorf("TOC(%q) lossy/ids = %v/%v; want true and no ids", target, entry.Lossy, ids)
		}
	}
	fine := tocWithSymbols(t, r, "plain/fine.ts").Files[0]
	if ids := entrySymbolIDs(fine); fine.Lossy || !reflect.DeepEqual(ids, []string{"plain/fine.ts#fine"}) {
		t.Errorf("TOC(plain/fine.ts) lossy/ids = %v/%v; want false/[plain/fine.ts#fine]", fine.Lossy, ids)
	}
}
