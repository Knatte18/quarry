// rust_fixture_test.go covers the Rust strategy, walk, resolve and expand over the fixture tree testdata/rust/tree.
// It checks the tree's glyphs, kinds, spans, docs, heads, headers and flags, which files are lossy,
// and the directory vote beside Go files.
// The fixture round trip resolves every Rust symbol the walk lists back to its own span and kind.
// The round trip over a real Rust checkout, named by QUARRY_RUST_REPO, runs here too.
// Paths a committed tree cannot carry, a symlinked directory, a path with a space and an upper-case extension,
// are built under .scratch/, and so is the merge with the C# alphabet.

package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Knatte18/quarry/glyph"
)

// rustFixtureRepo opens the fixture tree testdata/rust/tree.
func rustFixtureRepo(t *testing.T) *Repo {
	t.Helper()
	return openRepo(t, filepath.Join(repoModuleRoot(t), "internal", "engine", "testdata", "rust", "tree"))
}

func TestRustFixture_TOC(t *testing.T) {
	t.Parallel()
	r := rustFixtureRepo(t)
	root, err := r.TOC(".", TOCOptions{Depth: DepthAll, Symbols: boolPtr(true)})
	if err != nil {
		t.Fatalf(`TOC(".") returned error: %v`, err)
	}

	t.Run("Items", func(t *testing.T) {
		t.Parallel()
		lib := entryByName(t, pythonFixtureDir(t, root, "src").Files, "lib.rs")
		const u = "src/lib.rs#"
		assertSymbolRows(t, lib, []symbolRow{
			{u + "Token", KindType, 10, 12, 14},
			{u + "Token.new", KindMethod, 17, 18, 20},
			{u + "Token.WIDTH", KindConst, 22, 22, 22},
			{u + "Token.type", KindMethod, 24, 24, 26},
			{u + "Token.Display.fmt", KindMethod, 30, 30, 32},
			{u + "Pair", KindType, 35, 38, 41},
			{u + "Meters", KindType, 43, 43, 43},
			{u + "Marker", KindType, 45, 45, 45},
			{u + "Shape", KindType, 47, 47, 50},
			{u + "Bits", KindType, 52, 52, 55},
			{u + "Result", KindType, 57, 57, 57},
			{u + "LIMIT", KindConst, 59, 59, 59},
			{u + "COUNTER", KindVar, 61, 61, 61},
			{u + "Error", KindType, 65, 66, 69},
			{u + "Error.From<io::Error>.from", KindMethod, 72, 72, 74},
			{u + "Error.From<ParseIntError>.from", KindMethod, 78, 78, 80},
			{u + "Visitor", KindType, 83, 83, 90},
			{u + "Visitor.Output", KindType, 84, 84, 84},
			{u + "Visitor.DEPTH", KindConst, 85, 85, 85},
			{u + "Visitor.visit", KindMethod, 86, 86, 86},
			{u + "Visitor.done", KindMethod, 87, 87, 89},
			{u + "T.Visitor.Output", KindType, 93, 93, 93},
			{u + "T.Visitor.DEPTH", KindConst, 94, 94, 94},
			{u + "T.Visitor.visit", KindMethod, 95, 95, 95},
			{u + "&Token.Visitor.Output", KindType, 99, 99, 99},
			{u + "&Token.Visitor.DEPTH", KindConst, 100, 100, 100},
			{u + "&Token.Visitor.visit", KindMethod, 101, 101, 103},
			{u + "parse", KindFunction, 106, 109, 111},
			{u + "platform", KindFunction, 113, 114, 116},
			{u + "platform", KindFunction, 118, 119, 121},
			{u + "vec_of!", KindMacro, 123, 123, 125},
			{u + "S", KindFunction, 131, 131, 131},
			{u + "S", KindType, 133, 133, 133},
			{u + "x", KindType, 135, 135, 151},
			{u + "x.Parser", KindType, 138, 138, 138},
			{u + "x.Parser.parse", KindMethod, 141, 141, 141},
			{u + "x.helper!", KindMacro, 144, 144, 146},
			{u + "x.deep", KindType, 148, 148, 150},
			{u + "x.deep.leaf", KindFunction, 149, 149, 149},
			{u + "Parser.reset", KindMethod, 154, 154, 154},
			{u + "abs", KindFunction, 158, 158, 158},
			{u + "errno", KindVar, 159, 159, 159},
			{u + "Callback", KindType, 164, 164, 164},
			{u + "Callback.From<fn(&u8)>.from", KindMethod, 167, 167, 169},
			{u + "Callback.From<fn(&u8)>.from", KindMethod, 173, 173, 175},
			{u + "outer", KindFunction, 178, 178, 181},
			{u + "inlined", KindFunction, 183, 185, 185},
			{u + "noted", KindFunction, 187, 188, 188},
			{u + "Prev", KindType, 190, 190, 190},
			{u + "after_trailing", KindFunction, 191, 191, 191},
			{u + "Prev.nested", KindMethod, 194, 196, 196},
			{u + "Prev.beside", KindMethod, 197, 198, 198},
			{u + "tests", KindType, 201, 202, 202},
			{u + "remarked", KindFunction, 204, 206, 206},
			{u + "spaced", KindFunction, 208, 210, 210},
			{u + "documented", KindFunction, 213, 215, 215},
			{u + "plain", KindFunction, 218, 218, 218},
			{u + "Tail", KindType, 220, 220, 220},
			{u + "last", KindFunction, 221, 221, 221},
		})
		if lib.Lossy || lib.Header != "Token model for the fixture crate." || lib.Language != "rust" || lib.Test || lib.Generated {
			t.Errorf("lib.rs lossy/header/language/test/generated = %v/%q/%q/%v/%v; want false, the first paragraph of the crate doc, rust, false and false",
				lib.Lossy, lib.Header, lib.Language, lib.Test, lib.Generated)
		}

		heads := []struct {
			id, signature, doc string
		}{
			{u + "Token", "#[derive(Debug, Clone)]\npub struct Token", "A lexical token."},
			{u + "Token.new", "pub fn new(kind: u8) -> Self", "Builds a token."},
			{u + "Token.WIDTH", "pub const WIDTH: usize", ""},
			{u + "Pair", "pub struct Pair<K, V>\nwhere\n    K: Ord,", ""},
			{u + "Meters", "pub struct Meters(pub f64);", ""},
			{u + "Result", "pub type Result<T> = std::result::Result<T, Error>;", ""},
			{u + "COUNTER", "pub static mut COUNTER: u32", ""},
			{u + "Visitor.visit", "fn visit(&mut self, token: &Token) -> Self::Output;", ""},
			{u + "parse", "pub fn parse<T>(text: &str) -> Option<T>\nwhere\n    T: std::str::FromStr,", ""},
			{u + "vec_of!", "macro_rules! vec_of", ""},
			{u + "x", "pub mod x", ""},
			{u + "abs", "pub fn abs(input: i32) -> i32;", ""},
			{u + "inlined", "#[inline]\npub fn inlined()", "Inlined."},
			{u + "noted", "#[cold]\npub fn noted()", ""},
			{u + "after_trailing", "pub fn after_trailing()", ""},
			{u + "Prev.nested", "#[inline]\n    pub fn nested(&self)", "Nested."},
			{u + "Prev.beside", "#[inline]\n    pub fn beside(&self)", "Beside."},
			{u + "tests", "#[cfg(test)]\nmod tests", ""},
			{u + "remarked", "#[inline]\npub fn remarked()", ""},
			{u + "documented", "pub fn documented()", "Documented."},
		}
		for _, h := range heads {
			sym := entrySymbol(t, lib, h.id)
			if sym.Signature != h.signature || sym.Doc != h.doc {
				t.Errorf("%s signature/doc = %q/%q; want %q/%q", h.id, sym.Signature, sym.Doc, h.signature, h.doc)
			}
		}

		impls := entryByName(t, pythonFixtureDir(t, root, "src").Files, "impls.rs")
		const v = "src/impls.rs#"
		assertSymbolRows(t, impls, []symbolRow{
			{v + "Slot", KindType, 3, 3, 3},
			{v + "Slot<u8>.empty", KindMethod, 6, 6, 6},
			{v + "Slot<String>.empty", KindMethod, 10, 10, 10},
			{v + "Slot.get", KindMethod, 14, 14, 14},
			{v + "Slot<u8>.Display.fmt", KindMethod, 18, 18, 18},
			{v + "Pair<T,u8>.swap", KindMethod, 22, 22, 22},
			{v + "Buf.len", KindMethod, 26, 26, 26},
			{v + "&mut Slot<u8>.Display.fmt", KindMethod, 30, 30, 30},
			{v + "COUNT", KindVar, 37, 38, 38},
			{v + "NAMES", KindVar, 40, 41, 41},
			{v + "local", KindType, 44, 44, 46},
			{v + "local.DEPTH", KindVar, 45, 45, 45},
			{v + "scoped", KindFunction, 52, 52, 54},
		})
		if count := entrySymbol(t, impls, v+"COUNT"); count.Signature != "static COUNT: Cell<u32>" || count.Doc != "Calls so far." {
			t.Errorf("COUNT signature/doc = %q/%q; want static COUNT: Cell<u32> and its doc comment", count.Signature, count.Doc)
		}
	})

	t.Run("FileUnits", func(t *testing.T) {
		t.Parallel()
		files := map[string][]string{
			"src/other.rs":      {"src/other.rs#Token.extra"},
			"src/parser/mod.rs": {"src/parser/mod.rs#Lexer"},
			"src/ring.rs":       {"src/ring.rs#Ring", "src/ring.rs#Ring.push"},
		}
		for file, want := range files {
			dir, base := splitDirBase(file)
			entry := entryByName(t, pythonFixtureDir(t, root, dir).Files, base)
			if ids := entrySymbolIDs(entry); entry.Lossy || entry.Language != "rust" || !reflect.DeepEqual(ids, want) {
				t.Errorf("%s lossy/language/ids = %v/%q/%v; want false/rust/%v", file, entry.Lossy, entry.Language, ids, want)
			}
		}
	})

	t.Run("GeneratedByAnyLeadingComment", func(t *testing.T) {
		t.Parallel()
		gen := entryByName(t, pythonFixtureDir(t, root, "src").Files, "gen.rs")
		if !gen.Generated || gen.Header != "" {
			t.Errorf("gen.rs generated/header = %v/%q; want true and no header, its leading comments holding no inner doc comment", gen.Generated, gen.Header)
		}
	})

	t.Run("HeaderSkipsLicenceCommentAndInnerAttribute", func(t *testing.T) {
		t.Parallel()
		licensed := entryByName(t, pythonFixtureDir(t, root, "src").Files, "licensed.rs")
		if licensed.Header != "Licensed module of the fixture crate." || licensed.Language != "rust" || licensed.Test || licensed.Generated || licensed.Lossy {
			t.Errorf("licensed.rs header/language/test/generated/lossy = %q/%q/%v/%v/%v; want the first paragraph of its //! lines, rust and false three times",
				licensed.Header, licensed.Language, licensed.Test, licensed.Generated, licensed.Lossy)
		}
	})

	t.Run("OnlyParseErrorsOutsideFunctionBodiesAreLossy", func(t *testing.T) {
		t.Parallel()
		var visit func(d DirAnswer)
		seen := 0
		visit = func(d DirAnswer) {
			for _, entry := range d.Files {
				file := joinRel(d.Dir, entry.Name)
				if lang, _ := LanguageForExtension(filepath.Ext(file)); lang != "rust" {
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
			t.Fatal("the walk listed no Rust file")
		}

		// The body of listed and of loose each holds an array element the grammar cannot parse.
		bodies := entryByName(t, pythonFixtureDir(t, root, "src").Files, "bodies.rs")
		const u = "src/bodies.rs#"
		assertSymbolRows(t, bodies, []symbolRow{
			{u + "Names", KindType, 3, 3, 3},
			{u + "Names.listed", KindMethod, 6, 6, 9},
			{u + "loose", KindFunction, 12, 12, 15},
			{u + "AFTER", KindConst, 17, 17, 17},
		})
	})

	t.Run("DecoysKeepTheirOwnLanguages", func(t *testing.T) {
		t.Parallel()
		decoys := pythonFixtureDir(t, root, "decoys").Files
		want := map[string][]string{
			"real.rs":  {"decoys/real.rs#real"},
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

	t.Run("GoDirectoryKeepsItsPackage", func(t *testing.T) {
		t.Parallel()
		gopkg := pythonFixtureDir(t, root, "gopkg")
		if gopkg.Package != "gopkg" || gopkg.Language != "go" {
			t.Errorf("gopkg package/language = %q/%q; want gopkg/go", gopkg.Package, gopkg.Language)
		}
		a := entryByName(t, gopkg.Files, "a.rs")
		if ids := entrySymbolIDs(a); a.Language != "rust" || a.Package != "" || !reflect.DeepEqual(ids, []string{"gopkg/a.rs#a"}) {
			t.Errorf("a.rs language/package/ids = %q/%q/%v; want rust, no package and [gopkg/a.rs#a]", a.Language, a.Package, ids)
		}
	})

	t.Run("IgnoredFileCountsAbsent", func(t *testing.T) {
		t.Parallel()
		for _, entry := range pythonFixtureDir(t, root, "src").Files {
			if entry.Name == "ignored.rs" {
				t.Errorf("the walk listed the gitignored src/ignored.rs")
			}
		}
		named := tocWithSymbols(t, r, "src/ignored.rs").Files[0]
		if ids := entrySymbolIDs(named); !named.Lossy || !reflect.DeepEqual(ids, []string{}) {
			t.Errorf("src/ignored.rs named explicitly lossy/ids = %v/%v; want true and no ids", named.Lossy, ids)
		}
	})
}

func TestRustUnit_UncountedAndUnspellableFilesAreLossy(t *testing.T) {
	t.Parallel()
	root := writeScratchTree(t, "rust-uncounted", map[string]string{
		"real/x.rs":     "pub fn x() {}\n",
		"my app/y.rs":   "pub fn y() {}\n",
		"upper/Z.RS":    "pub fn z() {}\n",
		"plain/fine.rs": "pub fn fine() {}\n",
	})
	if err := os.Symlink("real", filepath.Join(root, "link")); err != nil {
		t.Fatalf("os.Symlink: %v", err)
	}
	r := openRepo(t, root)

	for _, target := range []string{"link/x.rs", "my app/y.rs", "upper/Z.RS"} {
		entry := tocWithSymbols(t, r, target).Files[0]
		if ids := entrySymbolIDs(entry); !entry.Lossy || !reflect.DeepEqual(ids, []string{}) {
			t.Errorf("TOC(%q) lossy/ids = %v/%v; want true and no ids", target, entry.Lossy, ids)
		}
	}
	fine := tocWithSymbols(t, r, "plain/fine.rs").Files[0]
	if ids := entrySymbolIDs(fine); fine.Lossy || !reflect.DeepEqual(ids, []string{"plain/fine.rs#fine"}) {
		t.Errorf("TOC(plain/fine.rs) lossy/ids = %v/%v; want false/[plain/fine.rs#fine]", fine.Lossy, ids)
	}
}

// TestRoundTrip_RustFixture resolves every Rust symbol the walk lists over the fixture tree in one call.
// A found answer carries exactly the walked span and kind,
// and an ambiguous one carries exactly one candidate with them.
func TestRoundTrip_RustFixture(t *testing.T) {
	t.Parallel()
	r := rustFixtureRepo(t)

	var walked []roundTripSymbol
	for _, sym := range harvestWalkSymbols(t, r) {
		if sym.lang == glyph.Rust {
			walked = append(walked, sym)
		}
	}
	if len(walked) == 0 {
		t.Fatal("the walk listed no Rust symbol; the round trip checked no Rust glyph")
	}
	targets := make([]string, len(walked))
	for i, sym := range walked {
		targets[i] = sym.id
	}
	results, err := r.Resolve(targets)
	if err != nil {
		t.Fatalf("Resolve returned error: %v", err)
	}

	for i, sym := range walked {
		res := results[i]
		var matches []Symbol
		switch res.Status {
		case StatusFound:
			matches = res.Symbols
		case StatusAmbiguous:
			matches = res.Candidates
		default:
			t.Errorf("Resolve(%q) status = %q; want found or ambiguous", sym.id, res.Status)
			continue
		}
		own := 0
		for _, match := range matches {
			tuple := spanTuple{File: match.File, Start: match.Start, SigEnd: match.SigEnd, End: match.End}
			if tuple == sym.tuple && match.Kind == sym.kind {
				own++
			}
		}
		if own != 1 || (res.Status == StatusFound && len(matches) != 1) {
			t.Errorf("Resolve(%q) = %s with %d matches, %d of them at %+v as %s; want exactly one", sym.id, res.Status, len(matches), own, sym.tuple, sym.kind)
		}
	}
}

// rustCheckout returns the root of the Rust checkout named by QUARRY_RUST_REPO.
// It never reads a tracked machine-specific path.
// It skips, with the reason, when the variable is unset or names no directory.
func rustCheckout(t testing.TB) string {
	t.Helper()

	repo := os.Getenv("QUARRY_RUST_REPO")
	if repo == "" {
		t.Skip("QUARRY_RUST_REPO is unset; this machine has no Rust checkout")
	}
	info, err := os.Stat(repo)
	if err != nil || !info.IsDir() {
		t.Skipf("QUARRY_RUST_REPO %q is not an existing directory; this machine has no Rust checkout", repo)
	}
	return repo
}

// TestRoundTrip_RustCheckout runs the round trip over a real Rust checkout named by QUARRY_RUST_REPO.
// For every Rust glyph the walk lists, the unit lookup's spans equal the walk's, whatever the resolve status,
// and the id round-trips through glyph.Parse and String.
// It fails when the walk lists no Rust symbol, and logs how many Rust glyphs it checked.
// The span comparison reads both sides from one extraction, so a file the grammar cannot parse passes it;
// the test therefore also fails on every lossy Rust file whose path the unit alphabet spells, naming its path.
// A lossy file whose path the alphabet cannot spell is lossy by design, so it is logged and never fails the run.
func TestRoundTrip_RustCheckout(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("skipping the Rust checkout round trip in -short mode")
	}
	r := openRepo(t, rustCheckout(t))

	walked := assertSymbolRoundTrip(t, r)
	checked := 0
	for _, sym := range walked {
		if sym.lang != glyph.Rust {
			continue
		}
		checked++
		parsed, err := glyph.Parse(glyph.Rust, sym.id)
		if err != nil {
			t.Errorf("glyph.Parse(rust, %q) returned error: %v", sym.id, err)
		} else if printed := parsed.String(); printed != sym.id {
			t.Errorf("glyph.Parse(rust, %q).String() = %q; want the id back", sym.id, printed)
		}
	}
	if checked == 0 {
		t.Fatal("the walk listed no Rust symbol; the round trip checked no Rust glyph")
	}
	t.Logf("checked %d Rust glyphs", checked)

	for _, file := range lossyFilesOf(t, r, glyph.Rust) {
		if _, spellable := RustUnit(file); spellable {
			t.Errorf("%s is lossy; a Rust file whose path the unit alphabet spells must parse whole", file)
		} else {
			t.Logf("%s is lossy: the unit alphabet cannot spell its path", file)
		}
	}
}

func TestResolve_Rust(t *testing.T) {
	t.Parallel()
	r := rustFixtureRepo(t)
	const lib = "src/lib.rs"

	tests := []struct {
		name   string
		target string
		want   resolveSummary
	}{
		{"ItemIsFound", lib + "#Token", resolveSummary{Status: StatusFound, Matches: []string{lib + ":10"}}},
		{"RawIdentifierIsSpelledBare", lib + "#Token.type", resolveSummary{Status: StatusFound, Matches: []string{lib + ":24"}}},
		{"TraitQualifiedMethodIsFound", lib + "#Token.Display.fmt", resolveSummary{Status: StatusFound, Matches: []string{lib + ":30"}}},
		{"QualifierWithGenericArgumentsIsFound", lib + "#Error.From<io::Error>.from", resolveSummary{Status: StatusFound, Matches: []string{lib + ":72"}}},
		{"BlanketImplIsOwnedByItsTypeParameter", lib + "#T.Visitor.visit", resolveSummary{Status: StatusFound, Matches: []string{lib + ":95"}}},
		{"ConcreteArgumentsKeepImplsApart", "src/impls.rs#Slot<u8>.empty", resolveSummary{Status: StatusFound, Matches: []string{"src/impls.rs:6"}}},
		{"ReferenceImplIsFound", lib + "#&Token.Visitor.visit", resolveSummary{Status: StatusFound, Matches: []string{lib + ":101"}}},
		{"ThreadLocalStaticIsFound", "src/impls.rs#local.DEPTH", resolveSummary{Status: StatusFound, Matches: []string{"src/impls.rs:45"}}},
		{"StaticInAnotherMacroIsNotFound", "src/impls.rs#HIDDEN", resolveSummary{Status: StatusNotFound, Unit: StatusFound}},
		{"MacroInInlineModuleIsFound", lib + "#x.helper!", resolveSummary{Status: StatusFound, Matches: []string{lib + ":144"}}},
		{"ImplInAnotherFileIsThatFilesGlyph", "src/other.rs#Token.extra", resolveSummary{Status: StatusFound, Matches: []string{"src/other.rs:4"}}},
		{"ModRsIsAUnitOfItsOwn", "src/parser/mod.rs#Lexer", resolveSummary{Status: StatusFound, Matches: []string{"src/parser/mod.rs:1"}}},
		{"CfgDuplicatesAreAmbiguous", lib + "#platform", resolveSummary{Status: StatusAmbiguous, Matches: []string{lib + ":113", lib + ":118"}}},
		{"QualifiersSpelledAlikeAreAmbiguous", lib + "#Callback.From<fn(&u8)>.from", resolveSummary{Status: StatusAmbiguous, Matches: []string{lib + ":167", lib + ":173"}}},
		{"TypeAndFunctionOfOneNameAreAmbiguous", lib + "#S", resolveSummary{Status: StatusAmbiguous, Matches: []string{lib + ":131", lib + ":133"}}},
		{"MissingItemOfAFile", lib + "#Nope", resolveSummary{Status: StatusNotFound, Unit: StatusFound}},
		{"ItemInAFunctionBodyIsNotFound", lib + "#inner", resolveSummary{Status: StatusNotFound, Unit: StatusFound}},
		{"MissingFile", "src/missing.rs#Token", resolveSummary{Status: StatusNotFound, Unit: StatusNotFound}},
		{"GitignoredFileIsNotFound", "src/ignored.rs#ignored", resolveSummary{Status: StatusNotFound, Unit: StatusNotFound}},
		{"SelfGlyphAnswersTheGoFileListingOnce", lib + "#", resolveSummary{Status: StatusFound, Listing: []string{lib}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := summarizeResolve(resolveOne(t, r, tt.target)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Resolve(%q) = %+v; want %+v", tt.target, got, tt.want)
			}
		})
	}

	t.Run("ReadsOnlyTheNamedFiles", func(t *testing.T) {
		t.Parallel()
		m, err := newUnitMemo(r)
		if err != nil {
			t.Fatalf("newUnitMemo returned error: %v", err)
		}
		if _, err := r.resolve([]string{lib + "#Token", lib + "#x.Parser", "src/other.rs#Token.extra"}, m); err != nil {
			t.Fatalf("resolve returned error: %v", err)
		}
		assertBuilds(t, m.files.builds, []string{lib, "src/other.rs"})
		if m.pythonListings != 0 || m.scans != 0 {
			t.Errorf("pythonListings/scans = %d/%d; want 0/0", m.pythonListings, m.scans)
		}
	})
}

func TestResolve_RustBesideOtherAlphabets(t *testing.T) {
	t.Parallel()
	root := writeScratchTree(t, "rust-resolve-merge", map[string]string{
		"a.rs":  "pub struct Cart;\n",
		"Ns.cs": "namespace a.rs\n{\n    class Cart {}\n}\n",
	})
	r := openRepo(t, root)

	t.Run("RootLevelUnitBesideCSharpNamespaceIsAmbiguous", func(t *testing.T) {
		t.Parallel()
		want := resolveSummary{Status: StatusAmbiguous, Matches: []string{"csharp Ns.cs:3", "rust a.rs:1"}}
		if got := summarizeResolve(resolveOne(t, r, "a.rs#Cart")); !reflect.DeepEqual(got, want) {
			t.Errorf("Resolve(a.rs#Cart) = %+v; want %+v", got, want)
		}
	})

	t.Run("RustUnitTakesRustsRejectionReason", func(t *testing.T) {
		t.Parallel()
		reasons := map[string]glyph.Reason{
			"src/a.rs#Ring.push<T>": glyph.ReasonMemberTypeParams,
			"a.rs#Lexer.r#type":     glyph.ReasonRawIdentifier,
		}
		for target, want := range reasons {
			res := resolveOne(t, r, target)
			if res.Status != "" || res.Reason != string(want) {
				t.Errorf("Resolve(%q) status/reason = %q/%q; want a rejection with %q", target, res.Status, res.Reason, want)
			}
		}
	})
}

func TestExpand_Rust(t *testing.T) {
	t.Parallel()
	r := rustFixtureRepo(t)
	const u = "src/lib.rs#"

	tests := []struct {
		name        string
		target      string
		wantHead    [2]int
		wantMembers []string
	}{
		{"TypeListsInherentAndTraitQualifiedItemsOfItsFile", u + "Token", [2]int{10, 12},
			[]string{u + "Token.new", u + "Token.WIDTH", u + "Token.type", u + "Token.Display.fmt"}},
		{"TypeListsImplsWithConcreteArguments", "src/impls.rs#Slot", [2]int{3, 3},
			[]string{"src/impls.rs#Slot<u8>.empty", "src/impls.rs#Slot<String>.empty", "src/impls.rs#Slot.get", "src/impls.rs#Slot<u8>.Display.fmt"}},
		{"StructWithWhereClause", u + "Pair", [2]int{35, 38}, nil},
		{"TraitListsItsItems", u + "Visitor", [2]int{83, 83},
			[]string{u + "Visitor.Output", u + "Visitor.DEPTH", u + "Visitor.visit", u + "Visitor.done"}},
		{"InlineModuleListsItsItemsAndNestedModules", u + "x", [2]int{135, 135},
			[]string{u + "x.Parser", u + "x.Parser.parse", u + "x.helper!", u + "x.deep", u + "x.deep.leaf"}},
		{"ModuleTypeLeavesOutAnImplOutsideTheModule", u + "x.Parser", [2]int{138, 138}, []string{u + "x.Parser.parse"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := r.Expand(tt.target)
			if err != nil {
				t.Fatalf("Expand(%q) returned error: %v", tt.target, err)
			}
			if got.Status != StatusFound || got.Head == nil || [2]int{got.Head.Start, got.Head.End} != tt.wantHead {
				t.Fatalf("Expand(%q) = %+v; want found with the head on lines %v", tt.target, got, tt.wantHead)
			}
			if ids := idsOf(got.Members); !reflect.DeepEqual(ids, tt.wantMembers) {
				t.Errorf("Expand(%q) member ids = %v; want %v", tt.target, ids, tt.wantMembers)
			}
		})
	}

	t.Run("HeadsCarryTheSignature", func(t *testing.T) {
		t.Parallel()
		got, err := r.Expand(u + "Token")
		if err != nil {
			t.Fatalf("Expand(%sToken) returned error: %v", u, err)
		}
		heads := map[string]string{
			u + "Token.new":   "pub fn new(kind: u8) -> Self",
			u + "Token.WIDTH": "pub const WIDTH: usize",
		}
		for _, member := range got.Members {
			if want, ok := heads[member.ID]; ok && member.Signature != want {
				t.Errorf("member %s signature = %q; want %q", member.ID, member.Signature, want)
			}
		}
		if got.Head.Signature != "#[derive(Debug, Clone)]\npub struct Token" {
			t.Errorf("head signature = %q; want the derive attribute and the struct up to its body", got.Head.Signature)
		}
	})
}
