// roundtrip_test.go is this task's headline criterion made a test: every declaration Repo.TOC lists
// has a glyph, and Repo.SpansOf's own primitive, symbolsOfUnit, returns exactly the span the walk
// listed for it — zero misses, zero extras. The walk and the lookup run the same extraction code
// over separately built records, so the round trip proves the two consumers' filter and stamping
// layers agree rather than comparing two independent extractions. TestRoundTrip_QuarryItself runs this over this
// repository's own tree and needs no environment, so it always runs; TestRoundTrip_Loomyard runs
// the same assertion, factored into assertSymbolRoundTrip so neither case copies the other, over a
// whole Loomyard checkout, gated by loomyard_test.go's environment helper and skipped under
// -short.
//
// harvestWalkSymbols is the harvest half of assertSymbolRoundTrip, extracted so
// TestRoundTrip_LoomyardNaming (naming_roundtrip_test.go) can consume the one walk collector without
// also paying for assertSymbolRoundTrip's per-unit span lookup, which answers a question that test
// does not ask. collectWalkSymbols carries each symbol's signature, kind and enclosing file's lossy
// flag alongside its id and unit, for that same consumer.

package engine

import (
	"path/filepath"
	"testing"

	"github.com/Knatte18/quarry/glyph"
)

// spanTuple is the (File, Start, SigEnd, End) span identity the round trip compares: what a walk
// answer's FileEntry.Symbols carries for one declaration against what symbolsOfUnit returns for the
// same glyph. File is always the repository-relative, forward-slash path — composed for the walk
// side, since a symbol inside a toc answer leaves its own File field empty on purpose (it already
// sits inside its file entry), and read directly from the lookup side, which fills File itself.
type spanTuple struct {
	File   string
	Start  int
	SigEnd int
	End    int
}

// roundTripSymbol is one glyph's span as the walk listed it, with the glyph unit carried alongside
// so the caller can group by unit before looking anything up. signature and kind are the walked
// symbol's own Signature and Kind, and lossy is the enclosing FileEntry's own Lossy flag — carried
// for TestRoundTrip_LoomyardNaming (naming_roundtrip_test.go), which predicts an id and kind from
// signature and unit alone and uses lossy to assert that no symbol harvested from a partially parsed
// file is present, rather than letting one silently fail its zero-misses check. The two existing
// round trips ignore all three fields.
// lang is the symbol's language, which decides how the lookup side finds its unit.
type roundTripSymbol struct {
	id        string
	lang      glyph.Language
	unit      string
	tuple     spanTuple
	signature string
	kind      Kind
	lossy     bool
}

// collectWalkSymbols recursively appends every symbol in d's tree to out, composing each one's File
// as the enclosing DirAnswer.Dir joined with its FileEntry.Name via joinRel — the root's "."
// contributing no prefix, exactly as joinRel already does for the walk's own internal use. A
// FileEntry whose Symbols is nil (not requested, or the file's unit is unspellable) contributes
// nothing, matching what toc itself reports for it.
func collectWalkSymbols(d DirAnswer, out *[]roundTripSymbol) {
	for _, fe := range d.Files {
		if fe.Symbols == nil {
			continue
		}
		file := joinRel(d.Dir, fe.Name)
		for _, sym := range *fe.Symbols {
			*out = append(*out, roundTripSymbol{
				id:   sym.ID,
				lang: sym.Glyph.Lang,
				unit: sym.Glyph.Unit,
				tuple: spanTuple{
					File:   file,
					Start:  sym.Start,
					SigEnd: sym.SigEnd,
					End:    sym.End,
				},
				signature: sym.Signature,
				kind:      sym.Kind,
				lossy:     fe.Lossy,
			})
		}
	}
	for _, child := range d.Dirs {
		collectWalkSymbols(child, out)
	}
}

// harvestWalkSymbols is the harvest half of assertSymbolRoundTrip: it calls TOC on r's root with
// DepthAll and symbols on, fatal on error, runs collectWalkSymbols over the result, and fatals when
// the walk collected zero symbols. It exists so a caller that wants the one walk collector's output
// without assertSymbolRoundTrip's own per-unit span lookup — TestRoundTrip_LoomyardNaming
// (naming_roundtrip_test.go) is the one such caller — has a single place to get it, keeping this
// package to exactly one walk collector rather than two that could drift apart.
func harvestWalkSymbols(t *testing.T, r *Repo) []roundTripSymbol {
	t.Helper()

	root, err := r.TOC(".", TOCOptions{Depth: DepthAll, Symbols: boolPtr(true)})
	if err != nil {
		t.Fatalf(`TOC(".", {Depth: DepthAll, Symbols: true}) failed: %v`, err)
	}

	var walked []roundTripSymbol
	collectWalkSymbols(root, &walked)
	if len(walked) == 0 {
		t.Fatal("collected zero symbols from the walk; the round trip has nothing to check")
	}
	return walked
}

// lossyFilesOf returns the repository-relative path of every file of the language lang that r's walk marks lossy.
func lossyFilesOf(t *testing.T, r *Repo, lang glyph.Language) []string {
	t.Helper()

	root, err := r.TOC(".", TOCOptions{Depth: DepthAll, Symbols: boolPtr(false)})
	if err != nil {
		t.Fatalf(`TOC(".", {Depth: DepthAll, Symbols: false}) failed: %v`, err)
	}
	var lossy []string
	var visit func(d DirAnswer)
	visit = func(d DirAnswer) {
		for _, entry := range d.Files {
			fileLang, _ := LanguageForExtension(filepath.Ext(entry.Name))
			if entry.Lossy && fileLang == string(lang) {
				lossy = append(lossy, joinRel(d.Dir, entry.Name))
			}
		}
		for _, child := range d.Dirs {
			visit(child)
		}
	}
	visit(root)
	return lossy
}

// tupleSetDiff reports the multiset difference between want and got: missing holds every tuple want
// has that got lacks, extra holds every tuple got has that want lacks. Set equality rather than a
// one-to-one positional match is what the round trip needs — several func init() declarations in
// one package are one glyph with several spans, and so are build-tag duplicates, so a one-to-one
// check would be unsatisfiable by construction even for a perfectly correct engine. A plain map
// dedup would be wrong in the other direction, silently collapsing two genuinely distinct
// declarations that happen to share a span; counting occurrences keeps both directions honest.
func tupleSetDiff(want, got []spanTuple) (missing, extra []spanTuple) {
	counts := make(map[spanTuple]int, len(want))
	for _, tp := range want {
		counts[tp]++
	}
	for _, tp := range got {
		if counts[tp] > 0 {
			counts[tp]--
		} else {
			extra = append(extra, tp)
		}
	}
	for tp, n := range counts {
		for i := 0; i < n; i++ {
			missing = append(missing, tp)
		}
	}
	return missing, extra
}

// assertSymbolRoundTrip runs this task's headline criterion against r: it calls TOC on the
// repository root with DepthAll and symbols on, collecting every listed symbol. It then groups the
// listed glyphs by unit and calls symbolsOfUnit once per unit — never once per glyph — handing it a
// fresh ignoreSet built the same way SpansOf builds its own: newIgnoreSet(root) plus one
// extend("."), with symbolsOfUnit owning every step below the root, and one record memo shared by
// every unit's call. Grouping by unit is required, not an optimisation: a per-glyph lookup repeats
// the whole unit directory's extraction for every glyph in it, nothing is cached beyond one call's
// memo (see the "nothing is cached" Shared Decision), and a whole-repository check done that way
// would cost one extraction pass per glyph rather than one per unit — a difference a small
// repository's own size keeps affordable but which a Loomyard-scale run would land inside minutes
// and outside go test's default timeout.
//
// The walk (through exported TOC, with its own memo) and the member lookup now run the same
// extraction code, recordParse.run, over separately built records, so the round trip no longer compares
// two independent extractions. It proves the two consumers' filter and stamping layers agree — every
// walked symbol is found by the member path and vice versa — and that each ID round-trips through
// glyph.Parse; extraction correctness stays guarded by the TOC goldens, the Loomyard goldens and the
// strategy tests in golang_test.go.
//
// Per glyph — that is, per distinct id within a unit — it then asserts that the set of
// (File, Start, SigEnd, End) tuples symbolsOfUnit returned for that id equals the set toc listed for
// it: zero misses, zero extras. It returns every symbol the walk collected, so a caller that needs
// to check something further about each one (TestRoundTrip_Loomyard's glyph.Parse round trip) does
// not have to re-walk the tree to get it.
//
// Units are grouped by language as well, and each language has its own lookup.
// A Go unit is looked up through symbolsOfUnit as above.
// A C# unit is looked up through one scanCSharp result shared by every C# unit, built on first need.
// A Python unit is looked up through the Python unit lookup over one listPython result, built the same way.
// A TypeScript or Rust unit is its file, looked up through the file unit lookup.
func assertSymbolRoundTrip(t *testing.T, r *Repo) []roundTripSymbol {
	t.Helper()

	walked := harvestWalkSymbols(t, r)

	type languageUnit struct {
		lang glyph.Language
		unit string
	}
	byUnit := make(map[languageUnit][]roundTripSymbol)
	for _, sym := range walked {
		key := languageUnit{lang: sym.lang, unit: sym.unit}
		byUnit[key] = append(byUnit[key], sym)
	}

	files := newFileMemo(r, true)
	var scan *csharpScan
	var listing *pythonListing
	for key, walkSyms := range byUnit {
		unit := key.unit
		ig := newIgnoreSet(r.root)
		if _, err := ig.extend("."); err != nil {
			t.Fatalf("read .gitignore for %q: %v", ".", err)
		}
		var lookupSyms []Symbol
		switch key.lang {
		case glyph.CSharp:
			if scan == nil {
				var err error
				if scan, err = r.scanCSharp(ig, files); err != nil {
					t.Fatalf("scanCSharp failed: %v", err)
				}
			}
			lookupSyms = scan.symbols[unit]
		case glyph.Python:
			if listing == nil {
				var err error
				if listing, err = r.listPython(ig, files); err != nil {
					t.Fatalf("listPython failed: %v", err)
				}
			}
			lookupSyms = listing.symbols(unit, files)
		case glyph.TypeScript, glyph.Rust:
			lookupSyms = fileUnitSymbols(unit, files)
		default:
			extracted, err := r.symbolsOfUnit(unit, ig, files)
			if err != nil {
				t.Fatalf("symbolsOfUnit(%q) failed: %v", unit, err)
			}
			lookupSyms = extracted.symbols
		}

		wantByID := make(map[string][]spanTuple)
		for _, sym := range walkSyms {
			wantByID[sym.id] = append(wantByID[sym.id], sym.tuple)
		}
		gotByID := make(map[string][]spanTuple)
		for _, sym := range lookupSyms {
			gotByID[sym.ID] = append(gotByID[sym.ID], spanTuple{
				File: sym.File, Start: sym.Start, SigEnd: sym.SigEnd, End: sym.End,
			})
		}

		ids := make(map[string]bool, len(wantByID)+len(gotByID))
		for id := range wantByID {
			ids[id] = true
		}
		for id := range gotByID {
			ids[id] = true
		}
		for id := range ids {
			missing, extra := tupleSetDiff(wantByID[id], gotByID[id])
			if len(missing) > 0 || len(extra) > 0 {
				t.Errorf("glyph %q (unit %q): symbolsOfUnit spans mismatch; missing=%v extra=%v", id, unit, missing, extra)
			}
		}
	}

	return walked
}

// TestRoundTrip_QuarryItself is this task's headline criterion, run over this repository, with no
// environment needed so it always runs on every machine and in CI. It resolves the module root from
// the package directory and opens it before handing off to assertSymbolRoundTrip.
func TestRoundTrip_QuarryItself(t *testing.T) {
	moduleRoot := filepath.Dir(filepath.Dir(packageDir(t)))

	r, err := Open(moduleRoot)
	if err != nil {
		t.Fatalf("Open(%q) failed: %v", moduleRoot, err)
	}

	assertSymbolRoundTrip(t, r)
}

// TestRoundTrip_PythonFixture runs the round trip over the Python fixture tree.
// The tree holds source roots, a unit two files mint, overload stubs and property accessors.
func TestRoundTrip_PythonFixture(t *testing.T) {
	t.Parallel()
	walked := assertSymbolRoundTrip(t, pythonFixtureRepo(t))
	pythonSymbols := 0
	for _, sym := range walked {
		if sym.lang == glyph.Python {
			pythonSymbols++
		}
	}
	if pythonSymbols == 0 {
		t.Error("the walk collected no Python symbols; the round trip checked no Python glyph")
	}
}

// TestRoundTrip_TypeScriptFixture runs the round trip over the TypeScript fixture tree.
// The tree holds every extension, merged declarations, a gitignored file and Go, C# and Python decoys.
func TestRoundTrip_TypeScriptFixture(t *testing.T) {
	t.Parallel()
	walked := assertSymbolRoundTrip(t, typeScriptFixtureRepo(t))
	typeScriptSymbols := 0
	for _, sym := range walked {
		if sym.lang == glyph.TypeScript {
			typeScriptSymbols++
		}
	}
	if typeScriptSymbols == 0 {
		t.Error("the walk collected no TypeScript symbols; the round trip checked no TypeScript glyph")
	}
}

// TestRoundTrip_Loomyard runs the same assertion over a whole Loomyard checkout, gated by
// loomyardRepo and skipped under -short — a whole-repository, no-cache walk-then-lookup pass is
// exactly the kind of test -short exists to let a developer skip.
//
// It additionally asserts, for every symbol the walk collected, that the id round-trips through
// glyph.Parse and back through String unchanged. This is what "every declaration toc lists has a
// glyph" means operationally: it is the one assertion in this suite that would catch an id the
// grammar itself would reject, which a span comparison alone cannot, since a rejected id would never
// reach SpansOf's own caller in the first place.
func TestRoundTrip_Loomyard(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping the Loomyard round trip in -short mode")
	}
	repoRoot := loomyardRepo(t)
	r := openRepo(t, repoRoot)

	walked := assertSymbolRoundTrip(t, r)

	for _, sym := range walked {
		parsed, err := glyph.Parse(sym.lang, sym.id)
		if err != nil {
			t.Errorf("glyph.Parse(%s, %q) failed: %v", sym.lang, sym.id, err)
			continue
		}
		if got := parsed.String(); got != sym.id {
			t.Errorf("glyph.Parse(%s, %q).String() = %q; want %q", sym.lang, sym.id, got, sym.id)
		}
	}
}
