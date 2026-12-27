// resolve.go implements the internal span lookup and the exported resolve verb built on it.
// A target is parsed under the Go, C#, Python, TypeScript and Rust alphabets.
// Each accepting alphabet answers on its own, and the answers merge into the target's one answer.
// Repo.unitDirs maps a Go unit back to the directory or directories that hold it.
// Repo.symbolsOfUnit reads those directories' files once, through the per-call record memo.
// A C# unit comes from the call's namespace scan and a Python unit from the call's .py listing.
// A TypeScript or Rust unit is the one file its path names.
// Resolve and Expand read every unit through the per-call unitMemo.
// Its record memo is shared by their self and member targets, so each file is read once per call.
// Repo.SpansOf is the single-glyph convenience the round trip is written against, and it has no status vocabulary.

package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Knatte18/quarry/glyph"
)

// unitDirs maps a glyph unit back to the directory or directories that hold it, resolved
// literal-first:
//
//  1. If the directory named exactly by unit exists under the root, it is a hit, and the search in
//     it is restricted to files belonging to unit itself — excluding any file whose clause is that
//     directory package's own "_test" sibling, which belongs to unit+"_test" instead.
//  2. If unit ends in "_test" and the directory named by unit with that suffix trimmed exists, it is
//     a second hit, and the search in it is restricted to files whose clause is exactly that
//     directory package's "_test" sibling.
//  3. Neither existing means no directory at all: dirs is nil.
//
// When both exist, both are returned and collision is true. SpansOf ignores collision and returns
// the union of both directories' symbols; Resolve, in this same file, reads the flag through
// unitMemo.dirsOf and promotes it into an "ambiguous" status. The status type it promotes into
// lives in internal/engine/answer.go, not here.
//
// The literal-first order is the point of this function, not an implementation detail: a directory
// literally named "foo_test/" is legal Go, and the walk gives its own declarations the unit
// ".../foo_test" via unitFor, exactly as it would for the external-test sibling of a directory
// literally named "foo/". An unconditional strip of the "_test" suffix would therefore send the
// lookup into a "foo/" directory that need not exist, and one glyph string would silently name two
// different units depending on which branch ran first. docs/glyph.md §2 gives the external test
// unit its pseudo-path without saying what happens when a real directory spells the same string —
// that is a gap in the identifier contract, not one this engine closes; quarry's chosen behaviour is
// to check both and report the collision rather than pick one silently. Neither repository this
// engine's tests run against has such a directory, which is exactly why this rule must be right by
// construction rather than by test.
func (r *Repo) unitDirs(unit string) (dirs []string, collision bool) {
	if r.dirExists(unit) {
		dirs = append(dirs, unit)
	}
	if base, ok := strings.CutSuffix(unit, "_test"); ok && r.dirExists(base) {
		dirs = append(dirs, base)
	}
	return dirs, len(dirs) == 2
}

// dirExists reports whether dirRel names an existing directory under the repository root. It uses
// os.Lstat, never os.Stat, so a path whose final component is a symlink to a directory is not
// treated as a hit: the walk never descends a symlink (see walkDir's own doc comment), so no file's
// glyph unit can ever equal a path that resolves through one, and unitDirs must agree with the walk
// it inverts.
func (r *Repo) dirExists(dirRel string) bool {
	info, err := os.Lstat(r.absDir(dirRel))
	if err != nil {
		return false
	}
	return info.IsDir()
}

// unitDirsResult is one memoised unitDirs answer. It carries no error because unitDirs itself
// returns none — unitDirs is two dirExists calls, each an os.Lstat whose failure is reported as
// "not a directory", never as a read error the caller must handle.
type unitDirsResult struct {
	dirs      []string
	collision bool
}

// goUnit is what the files of one Go unit yield.
type goUnit struct {
	// symbols are the unit's symbols, ordered by file then start line.
	symbols []Symbol
	// incomplete are the repository-relative paths, in order, of the unit's files that may hold a declaration symbols lacks.
	incomplete []string
}

// unitMemo is the per-call memo Resolve and Expand build once and discard when their call returns:
// it turns repeated lookups of the same unit across many targets into one extraction and one
// unitDirs call per unit, rather than one per target, and it shares one record per file across
// every self and member target in the call. unitMemo is a local of the exported entry point and
// dies with it — nothing is stored on Repo, because a memo that cannot outlive the call it was
// built in cannot go stale, which is what keeps this inside the engine's no-cache rule. goUnitOf
// is the only site in either verb that calls symbolsOfUnit; SpansOf is deliberately not used by
// either verb, because it is the per-glyph wrapper and calling it per target would repeat each
// unit's extraction once per target.
type unitMemo struct {
	repo *Repo
	ig   *ignoreSet
	// files holds the per-file records shared by every self and member target in the call.
	files *fileMemo
	// goUnits memoises symbolsOfUnit's result per unit.
	goUnits map[string]goUnit
	// dirs memoises unitDirs' result per unit.
	dirs map[string]unitDirsResult
	// extractions counts the unit extractions requested (symbolsOfUnit calls), not parses;
	// files.builds is the only measure of parsing.
	// It is the seam that makes the "each unit is extracted once" grouping guarantee observable:
	// read by tests and never by production code.
	extractions int
	// scan is the call's C# scan, nil until a target parsing under glyph.CSharp first needs it.
	scan *csharpScan
	// scans counts the C# scans requested, a test seam like extractions: read by tests and never by production code.
	scans int
	// pyListing is the call's Python listing, nil until a target parsing under glyph.Python first needs it.
	pyListing *pythonListing
	// pythonListings counts the Python listings requested, a test seam like scans.
	pythonListings int
}

// newUnitMemo builds an empty unitMemo for r, with an ignore set carrying the repository root's own
// patterns and nothing below them — newIgnoreSet(r.root) followed by one extend(".") — exactly as
// SpansOf builds its own. That is precisely what symbolsOfUnit's doc comment requires of its
// caller; symbolsOfUnit extends and trims per directory itself.
func newUnitMemo(r *Repo) (*unitMemo, error) {
	ig := newIgnoreSet(r.root)
	if _, err := ig.extend("."); err != nil {
		return nil, fmt.Errorf("engine: read .gitignore for %q: %w", ".", err)
	}
	return &unitMemo{
		repo:    r,
		ig:      ig,
		files:   newFileMemo(r, true),
		goUnits: make(map[string]goUnit),
		dirs:    make(map[string]unitDirsResult),
	}, nil
}

// goUnitOf returns what the files of the Go unit yield, extracting it on the first call and returning
// the memoised value on every later one. extractions is incremented before the underlying call, not after a
// successful return, so the counter means what its doc comment says: calls made, not calls that
// succeeded. The extraction builds into the memo's shared record memo, never a fresh one, so a
// self target in the same call reuses those records.
func (m *unitMemo) goUnitOf(unit string) (goUnit, error) {
	if extracted, ok := m.goUnits[unit]; ok {
		return extracted, nil
	}
	m.extractions++
	extracted, err := m.repo.symbolsOfUnit(unit, m.ig, m.files)
	if err != nil {
		return goUnit{}, err
	}
	m.goUnits[unit] = extracted
	return extracted, nil
}

// dirsOf returns unit's directory list and collision flag, memoising m.repo.unitDirs(unit). It
// returns no error, for the reason recorded on unitDirsResult.
func (m *unitMemo) dirsOf(unit string) unitDirsResult {
	if res, ok := m.dirs[unit]; ok {
		return res
	}
	dirs, collision := m.repo.unitDirs(unit)
	res := unitDirsResult{dirs: dirs, collision: collision}
	m.dirs[unit] = res
	return res
}

// unitExists reports whether g's unit exists under g's own alphabet:
// a Go directory, a namespace some C# file declares, a module some Python file mints, or a TypeScript or Rust file that counts.
// collision reports that a Go unit's glyph string names two directories, as unitDirs describes.
func (m *unitMemo) unitExists(g glyph.Glyph) (exists, collision bool, err error) {
	switch g.Lang {
	case glyph.TypeScript, glyph.Rust:
		return m.files.fileCounts(g.Unit), false, nil
	case glyph.CSharp:
		scan, err := m.csharp()
		if err != nil {
			return false, false, err
		}
		return scan.declares(g.Unit), false, nil
	case glyph.Python:
		listing, err := m.python()
		if err != nil {
			return false, false, err
		}
		return listing.mints(g.Unit), false, nil
	default:
		res := m.dirsOf(g.Unit)
		return len(res.dirs) > 0, res.collision, nil
	}
}

// unitSymbols returns every symbol of g's unit under g's own alphabet, ordered by file then start line.
func (m *unitMemo) unitSymbols(g glyph.Glyph) ([]Symbol, error) {
	switch g.Lang {
	case glyph.TypeScript, glyph.Rust:
		return fileUnitSymbols(g.Unit, m.files), nil
	case glyph.CSharp:
		scan, err := m.csharp()
		if err != nil {
			return nil, err
		}
		return scan.symbols[g.Unit], nil
	case glyph.Python:
		listing, err := m.python()
		if err != nil {
			return nil, err
		}
		return listing.symbols(g.Unit, m.files), nil
	default:
		extracted, err := m.goUnitOf(g.Unit)
		return extracted.symbols, err
	}
}

// incompleteFiles returns the sorted paths of the files of g's unit that may hold a declaration unitSymbols lacks.
// Such a file could not be read or parsed at all, or its parse is lossy.
// It returns nil when the unit was read whole.
func (m *unitMemo) incompleteFiles(g glyph.Glyph) ([]string, error) {
	var files []string
	switch g.Lang {
	case glyph.TypeScript, glyph.Rust:
		if m.files.fileCounts(g.Unit) {
			files = []string{g.Unit}
		}
	case glyph.CSharp:
		scan, err := m.csharp()
		if err != nil {
			return nil, err
		}
		return scan.incomplete[g.Unit], nil
	case glyph.Python:
		listing, err := m.python()
		if err != nil {
			return nil, err
		}
		files = listing.files[g.Unit]
	default:
		extracted, err := m.goUnitOf(g.Unit)
		return extracted.incomplete, err
	}

	var incomplete []string
	for _, rel := range files {
		dir, base := splitDirBase(rel)
		if m.files.record(dir, base, true).incomplete() {
			incomplete = append(incomplete, rel)
		}
	}
	return incomplete, nil
}

// sortedUnion returns the strings of a and b in order, each once, or nil when there are none.
func sortedUnion(a, b []string) []string {
	merged := slices.Concat(a, b)
	slices.Sort(merged)
	return slices.Compact(merged)
}

// resolvedLanguages are the alphabets a target is parsed under, in the order their answers are gathered.
var resolvedLanguages = []glyph.Language{glyph.Go, glyph.CSharp, glyph.Python, glyph.TypeScript, glyph.Rust}

// parseTarget returns target's parse under every alphabet in resolvedLanguages that accepts it, in that order.
// When Python accepts target and no alphabet but TypeScript or Rust accepts it too, Python's parse counts only when the repository holds a .py file.
// In a repository with none it is dropped:
// a target only Python accepts keeps the rejection it has without Python, and one TypeScript or Rust accepts is answered without Python.
// Telling the cases apart costs the call its Python listing.
// An empty result means target is rejected, with the error rejectionFor selects.
// The error is an engine failure building the listing.
func (m *unitMemo) parseTarget(target string) ([]glyph.Glyph, error) {
	var parsed []glyph.Glyph
	for _, lang := range resolvedLanguages {
		if g, err := glyph.Parse(lang, target); err == nil {
			parsed = append(parsed, g)
		}
	}
	isPython := func(g glyph.Glyph) bool { return g.Lang == glyph.Python }
	outsidePythonGate := func(g glyph.Glyph) bool {
		return g.Lang != glyph.Python && g.Lang != glyph.TypeScript && g.Lang != glyph.Rust
	}
	if !slices.ContainsFunc(parsed, isPython) || slices.ContainsFunc(parsed, outsidePythonGate) {
		return parsed, nil
	}
	listing, err := m.python()
	if err != nil {
		return nil, err
	}
	if listing.hasFiles {
		return parsed, nil
	}
	return slices.DeleteFunc(parsed, isPython), nil
}

// statusForMatches is the whole decision Resolve and Expand turn on, expressed once so the two
// verbs can never disagree about what a glyph resolves to. Its rows, checked in this exact order:
//
//  1. Zero matches is StatusNotFound. Checked first, so a unit collision with no match in either
//     directory is not_found rather than an ambiguous with nothing to be ambiguous between — and
//     that not_found carries unit: found, which is what a plan card creating the first declaration
//     of an existing unit needs.
//  2. A collision is StatusAmbiguous. Checked before every row below, so a single match under a
//     collision is ambiguous rather than found: a found whose glyph string names two different
//     units is exactly the failure the literal-first unit lookup exists to prevent. Several init
//     under a collision is ambiguous too, not multipart — the glyph does not unambiguously name one
//     unit, and multipart would assert that it does.
//  3. Exactly one match is StatusFound.
//  4. For a Go glyph, an owner-less "init" name is StatusMultipart. This is the only Go glyph that
//     names one symbol the language lets be declared in several places, and the discriminator is the
//     glyph's own name rather than any property of the declarations — decidable without reading
//     build tags, which the engine has no business interpreting. A build-tagged pair of init
//     functions is still init and still multipart.
//  5. For a C# glyph, a set whose every match carries the partial modifier and has one kind is
//     StatusMultipart: the parts of a partial type or method are one declaration in several places.
//  6. For a Python or TypeScript glyph, one first declaration followed by matches that are all marked Part is StatusMultipart:
//     a Python property and its accessors are one declaration in several places,
//     and so are the TypeScript declarations that merge into one symbol, such as overloads or a class and a namespace.
//  7. Everything else is StatusAmbiguous.
//
// statusForMatches does not evaluate build constraints: doing so would make the answer depend on a
// GOOS and GOARCH the engine does not know and the caller did not state, and reporting both
// candidates with their files is the honest answer where guessing one is a silent pick. The caller
// places the matches — Symbols for found and multipart, Candidates for ambiguous, neither for
// not_found — so the status and the placement have one source.
func statusForMatches(g glyph.Glyph, matches []Symbol, collision bool) Status {
	switch {
	case len(matches) == 0:
		return StatusNotFound
	case collision:
		return StatusAmbiguous
	case len(matches) == 1:
		return StatusFound
	case g.Lang == glyph.Go && len(g.Owner) == 0 && g.Name == "init":
		return StatusMultipart
	case g.Lang == glyph.CSharp && partsOfOneDeclaration(matches):
		return StatusMultipart
	case (g.Lang == glyph.Python || g.Lang == glyph.TypeScript) && partsOfFirstDeclaration(matches):
		return StatusMultipart
	default:
		return StatusAmbiguous
	}
}

// partsOfFirstDeclaration reports whether the first symbol in matches is no part and every later one is.
func partsOfFirstDeclaration(matches []Symbol) bool {
	if matches[0].Part {
		return false
	}
	for _, sym := range matches[1:] {
		if !sym.Part {
			return false
		}
	}
	return true
}

// partsOfOneDeclaration reports whether every symbol in matches carries the partial modifier and all share one kind.
func partsOfOneDeclaration(matches []Symbol) bool {
	for _, sym := range matches {
		if !sym.Partial || sym.Kind != matches[0].Kind {
			return false
		}
	}
	return true
}

// matchesFor returns every symbol in symbols whose owner chain, name and parameter list equal g's.
// It preserves symbols' own order, and therefore the file-then-line order symbolsOfUnit established.
// Parameter lists compare element by element:
// a nil list matches only a nil list, and an empty non-nil list matches only an empty non-nil list.
// Go glyphs and Go symbols both carry a nil list, so Go matching reads owner chain and name alone.
func matchesFor(symbols []Symbol, g glyph.Glyph) []Symbol {
	matches := make([]Symbol, 0, len(symbols))
	for _, sym := range symbols {
		if sameOwner(sym.Glyph.Owner, g.Owner) && sym.Glyph.Name == g.Name && sameParams(sym.Glyph.Params, g.Params) {
			matches = append(matches, sym)
		}
	}
	return matches
}

// sameParams reports whether a and b are the same parameter list: both nil, or both non-nil and equal element by element.
func sameParams(a, b []string) bool {
	if (a == nil) != (b == nil) {
		return false
	}
	return sameOwner(a, b)
}

// resolveGlyphTarget answers one glyph target — every target, now that the engine no longer
// classifies a target as a path before reaching here.
//
// It parses target through parseTarget.
// Each alphabet that accepts it answers on its own through resolveIn, and mergeResolve combines the answers into the one the target gets.
// A self glyph's answers pass through foldPackageInit and foldFileUnit first.
// A call that offers no C# target never builds the C# scan, and one that offers no Python target never lists .py files.
// A TypeScript or Rust target reads only the file its unit names.
//
// When no alphabet accepts target, it returns a ResolveResult whose Target is the argument and whose Status is left empty.
// Its Error is the error rejectionFor selects, and its Reason is that error's *glyph.ParseError reason.
// Its own error is nil, so the call continues and the other targets are still answered.
// The four statuses are resolution outcomes, and a string that is not a glyph was never searched for;
// answering not_found would tell a validator the name is free when the truth is that it is unspellable.
// A bare repository-relative path with no "#" lands on this shape too, with ReasonNoSeparator.
// Should errors.As ever fail — glyph.Parse returns nothing else, so it cannot — Reason is left empty rather than panicking on a nil pointer.
//
// An error from parseTarget or resolveIn is returned as this function's error and fails the whole call:
// an engine read failure is not an answer about a glyph,
// and a unit that failed to read would otherwise answer not_found for every glyph in it, which a done-check reads as success.
func (r *Repo) resolveGlyphTarget(target string, m *unitMemo) (ResolveResult, error) {
	parsed, err := m.parseTarget(target)
	if err != nil {
		return ResolveResult{}, err
	}
	if len(parsed) == 0 {
		err := rejectionFor(target)
		reason := ""
		var parseErr *glyph.ParseError
		if errors.As(err, &parseErr) {
			reason = string(parseErr.Reason)
		}
		return ResolveResult{Target: target, Error: err.Error(), Reason: reason}, nil
	}

	answers := make([]alphabetAnswer, 0, len(parsed))
	for _, g := range parsed {
		answer, err := r.resolveIn(g, target, m)
		if err != nil {
			return ResolveResult{}, err
		}
		answers = append(answers, answer)
	}
	if parsed[0].IsSelf() {
		answers = foldPackageInit(parsed[0].Unit, answers)
		answers = foldFileUnit(parsed[0].Unit, answers)
	}
	return mergeResolve(target, answers), nil
}

// foldPackageInit drops the Python answer to the self glyph unit# when the Go answer already covers it:
// the Go alphabet found unit as a directory, and the one file minting the Python unit is that directory's __init__.py.
// A flat-layout package's directory self glyph thereby keeps answering the directory listing.
// Every other answer is returned as it came.
func foldPackageInit(unit string, answers []alphabetAnswer) []alphabetAnswer {
	goDirectory := slices.ContainsFunc(answers, func(answer alphabetAnswer) bool {
		return answer.lang == glyph.Go && answer.res.Status == StatusFound && answer.res.Listing != nil && answer.res.Listing.Dir == unit
	})
	if !goDirectory {
		return answers
	}
	packageInit := []string{joinRel(unit, pythonPackageInit)}
	return slices.DeleteFunc(answers, func(answer alphabetAnswer) bool {
		return answer.lang == glyph.Python && slices.Equal(answer.minters, packageInit)
	})
}

// foldFileUnit drops the TypeScript and Rust answers to the self glyph unit# when the Go answer already lists its file:
// the Go alphabet read unit as a path and found the one file whose path equals the file unit.
// Every other answer is returned as it came.
func foldFileUnit(unit string, answers []alphabetAnswer) []alphabetAnswer {
	goFile := slices.ContainsFunc(answers, func(answer alphabetAnswer) bool {
		listing := answer.res.Listing
		return answer.lang == glyph.Go && answer.res.Status == StatusFound && listing != nil &&
			listing.Dir != unit && len(listing.Files) == 1 && joinRel(listing.Dir, listing.Files[0].Name) == unit
	})
	if !goFile {
		return answers
	}
	return slices.DeleteFunc(answers, func(answer alphabetAnswer) bool {
		return answer.lang == glyph.TypeScript || answer.lang == glyph.Rust
	})
}

// rejectionFor returns the parse error to report for target, which no alphabet accepts.
// The error is returned unchanged, so errors.As still reaches its *glyph.ParseError.
// Python and TypeScript add no reason of their own: the error is Rust's, C#'s or Go's.
// It is Rust's error when the target's unit half, before its first "#", is a valid Rust unit:
// the target then reads as a Rust glyph spelled wrongly, even where its unit is a valid C# unit too.
// It is C#'s error when the target's unit half is a valid C# unit and its member holds a character outside the Go member alphabet ("(", "[", "<", "~", "@" or a space).
// The target then reads as a C# glyph spelled wrongly.
// Otherwise it is Go's error.
func rejectionFor(target string) error {
	if unit, _, found := strings.Cut(target, "#"); found {
		if _, err := glyph.Self(glyph.Rust, unit); err == nil {
			_, rustErr := glyph.Parse(glyph.Rust, target)
			return rustErr
		}
	}
	_, goErr := glyph.Parse(glyph.Go, target)
	_, csharpErr := glyph.Parse(glyph.CSharp, target)
	var parseErr *glyph.ParseError
	if !errors.As(csharpErr, &parseErr) {
		return goErr
	}
	unit, member, _ := strings.Cut(parseErr.Input, "#")
	if _, err := glyph.Parse(glyph.CSharp, unit+"#"); err == nil && strings.ContainsAny(member, "([<~@ ") {
		return csharpErr
	}
	return goErr
}

// alphabetAnswer is one alphabet's answer to a target it accepts.
type alphabetAnswer struct {
	lang glyph.Language
	// self reports that the target is a self glyph.
	self bool
	// res carries Target, ID, Status, the matches and the alphabet's own Incomplete, and no Unit: mergeResolve decides it.
	res ResolveResult
	// unitFound reports that the alphabet's unit exists: a Go directory, a declared C# namespace, a minted Python module or a TypeScript or Rust file that counts.
	unitFound bool
	// minters lists the files minting a Python self glyph's unit, in path order.
	minters []string
}

// resolveIn answers g, the parse of target under one alphabet.
// Go answers through the unit's directories and C# through the call's namespace scan.
// Python answers through the call's .py listing, and TypeScript and Rust through the one file the unit names.
// A self glyph is answered by resolveSelfTarget for Go, csharpSelfTarget for C#, pythonSelfTarget for Python
// and fileUnitSelfTarget for TypeScript and Rust.
// A member glyph is answered by matching the unit's symbols with matchesFor and statusForMatches.
// A Go unit whose "_test" suffix strips to a real directory that holds no external test package still reports its unit found.
// The directory is there, and a card creating that package's first file is exactly the case that wants it.
// dirExists uses os.Lstat, which refuses a symlink only in the path's final component;
// a unit reached through an intermediate symlinked directory resolves while the walk never lists its declarations.
// That behaviour is inherited unchanged.
func (r *Repo) resolveIn(g glyph.Glyph, target string, m *unitMemo) (alphabetAnswer, error) {
	answer := alphabetAnswer{lang: g.Lang, self: g.IsSelf()}
	res := ResolveResult{Target: target, ID: g.String()}

	exists, collision, err := m.unitExists(g)
	if err != nil {
		return alphabetAnswer{}, err
	}
	answer.unitFound = exists

	if answer.self {
		var self ResolveResult
		switch g.Lang {
		case glyph.CSharp:
			self, err = r.csharpSelfTarget(g.Unit, m)
		case glyph.Python:
			self, answer.minters, err = r.pythonSelfTarget(g.Unit, m)
		case glyph.TypeScript, glyph.Rust:
			self, err = r.fileUnitSelfTarget(g.Unit, m)
		default:
			self, err = r.resolveSelfTarget(g.Unit, m)
		}
		if err != nil {
			return alphabetAnswer{}, err
		}
		self.Target = target
		self.ID = res.ID
		answer.res = self
		return answer, nil
	}

	symbols, err := m.unitSymbols(g)
	if err != nil {
		return alphabetAnswer{}, err
	}
	matches := matchesFor(symbols, g)
	res.Status = statusForMatches(g, matches, collision)
	switch res.Status {
	case StatusFound, StatusMultipart:
		res.Symbols = matches
	case StatusAmbiguous:
		res.Candidates = matches
	case StatusNotFound:
		if res.Incomplete, err = m.incompleteFiles(g); err != nil {
			return alphabetAnswer{}, err
		}
	}
	answer.res = res
	return answer, nil
}

// mergeResolve combines the answers of the alphabets that accepted target into its one answer.
// Unit is set on a not_found answer and on nothing else:
// found when an accepting alphabet found its unit, not_found otherwise.
// Incomplete is set on a not_found answer alone too, and holds the files of every accepting alphabet.
//
//   - One alphabet matches: its answer stands.
//   - Several match a member glyph: ambiguous, with the candidates of each, each carrying its language.
//   - Several match a self glyph: ambiguous, with no candidates or listings and Languages naming each.
//   - None matches: not_found.
func mergeResolve(target string, answers []alphabetAnswer) ResolveResult {
	var matched []alphabetAnswer
	unitFound := false
	for _, answer := range answers {
		unitFound = unitFound || answer.unitFound
		if answer.res.Status != "" && answer.res.Status != StatusNotFound {
			matched = append(matched, answer)
		}
	}

	var res ResolveResult
	switch len(matched) {
	case 0:
		res = answers[0].res
		for _, answer := range answers {
			if answer.res.Status != "" {
				res = answer.res
				break
			}
		}
		if res.Status == StatusNotFound {
			res.Unit = StatusNotFound
			if unitFound {
				res.Unit = StatusFound
			}
			for _, answer := range answers {
				res.Incomplete = sortedUnion(res.Incomplete, answer.res.Incomplete)
			}
		}
	case 1:
		res = matched[0].res
	default:
		res = ResolveResult{Target: target, ID: matched[0].res.ID, Status: StatusAmbiguous}
		for _, answer := range matched {
			if answer.self {
				res.Languages = append(res.Languages, string(answer.lang))
				continue
			}
			candidates := answer.res.Symbols
			if len(candidates) == 0 {
				candidates = answer.res.Candidates
			}
			for _, sym := range candidates {
				sym.Language = string(answer.lang)
				res.Candidates = append(res.Candidates, sym)
			}
		}
		sort.Strings(res.Languages)
		sort.SliceStable(res.Candidates, func(i, j int) bool {
			if res.Candidates[i].File != res.Candidates[j].File {
				return res.Candidates[i].File < res.Candidates[j].File
			}
			return res.Candidates[i].Start < res.Candidates[j].Start
		})
	}
	res.Target = target
	return res
}

// resolveSelfTarget answers a self glyph — one whose member is empty, naming its unit's whole
// directory or file rather than anything within it — by calling r.toc, the memo-aware TOC, with
// TOCOptions{Depth: 0, Symbols: &symbolsOff} where symbolsOff is a local false and m.files as the
// record memo. The argument is unit, the self glyph's Unit half, never the glyph string with its
// trailing "#" still attached; resolveGlyphTarget is the only caller and it overwrites the returned
// result's Target and ID itself. Reusing the directory answer rather than restating the rule is
// what makes the explicitly-named-gitignored-target rule, the never-follow-a-symlink rule and the
// empty-string-and-dot-mean-the-root rule hold here for free and keeps them from drifting — they
// are TOC's rules, inherited rather than restated. The parse cost per self target is a memo lookup
// for every file already built in the call.
//
// Disposition, in this order: a nil error sets Status to StatusFound and Listing to the address of
// the returned DirAnswer; errors.Is(err, ErrTargetNotFound) sets Status to StatusNotFound with
// Listing absent; errors.Is(err, ErrTargetOutsideRepo) returns an entry with Status empty and Error
// set to the error's text and Reason empty, the second and last member of the per-entry error
// domain; any other error is returned as this function's error and fails the whole call. TOC's two
// sentinels are the only errors this verb converts into an answer. The ErrTargetOutsideRepo arm is
// unreachable in practice: checkGoUnit rejects a "." or ".." segment before a Glyph naming one can
// ever exist, so unit can never escape the repository by the time it reaches here. It is kept
// deliberately, as a defensive sentinel translation, rather than deleted — TOC's contract still
// documents the sentinel, and this verb's job is to translate whatever TOC can return.
//
// Symbols are switched off explicitly rather than left to the per-target default, which would turn
// them on for a file target: a self glyph answers where a thing is, not what is inside it, so its
// listing carries no symbols. A file target's answer is its enclosing directory's answer holding
// exactly that one file entry — the shape TOC already produces — so the caller can read the
// package and language a bare file entry would not carry.
func (r *Repo) resolveSelfTarget(unit string, m *unitMemo) (ResolveResult, error) {
	symbolsOff := false
	dir, err := r.toc(unit, TOCOptions{Depth: 0, Symbols: &symbolsOff}, m.files)
	switch {
	case err == nil:
		return ResolveResult{Target: unit, Status: StatusFound, Listing: &dir}, nil
	case errors.Is(err, ErrTargetNotFound):
		return ResolveResult{Target: unit, Status: StatusNotFound}, nil
	case errors.Is(err, ErrTargetOutsideRepo):
		return ResolveResult{Target: unit, Error: err.Error()}, nil
	default:
		return ResolveResult{}, err
	}
}

// Resolve answers every target in targets, positionally: the returned slice has exactly
// len(targets) elements, and element i answers targets[i]. A target repeated twice is answered
// twice. That positional 1:1 mapping is what a caller resolving every glyph of a draft in one call
// needs to map each answer back to the card that asked for it, and it is the only shape where a
// duplicate or a malformed target cannot silently vanish.
//
// A ResolveResult expresses either a resolution outcome or a pre-resolution rejection of the target
// string, never an engine failure: every engine error other than the two TOC sentinels
// resolveSelfTarget converts fails the whole call, and losing the other answers is right precisely
// because an engine failure makes the whole answer untrustworthy, unlike a malformed target, which
// taints only itself.
//
// "Grouped by unit" is an execution property, not the output shape — the answer is flat, each file
// is parsed at most once per call and each distinct unit is extracted once by the memo. The output
// is not grouped because a per-unit group's natural key is "unit" holding a path, and
// docs/glyph.md §5 already spells "unit" as a key holding "found" or "not_found".
//
// Ordering: results come back in argument order, and within a result Symbols and Candidates are
// ordered by file then by start line, file comparison being the raw repository-relative
// forward-slash string under sort.Strings semantics with no case folding and no locale. No caller
// sorts.
//
// Resolve builds one unitMemo with newUnitMemo, returning that error if it fails, and delegates to
// the unexported resolve.
func (r *Repo) Resolve(targets []string) ([]ResolveResult, error) {
	m, err := newUnitMemo(r)
	if err != nil {
		return nil, err
	}
	return r.resolve(targets, m)
}

// resolve is Resolve's unexported worker. It takes the memo, rather than building its own, so a
// test can construct one, pass it in, and read extractions and files.builds afterwards; Resolve
// itself never exposes it.
//
// resolve allocates a result slice of exactly len(targets), and for each target in order calls
// resolveGlyphTarget — every target, unconditionally, since the grammar is the only classifier and
// a bare path with no "#" is simply a glyph glyph.Parse rejects with ReasonNoSeparator. Any error
// from resolveGlyphTarget fails the whole call: it returns a nil slice and that error, unwrapped
// further only if it does not already name the target or unit it was reading. A nil targets slice
// yields an empty, non-nil result slice and a nil error.
func (r *Repo) resolve(targets []string, m *unitMemo) ([]ResolveResult, error) {
	results := make([]ResolveResult, len(targets))
	for i, target := range targets {
		res, err := r.resolveGlyphTarget(target, m)
		if err != nil {
			return nil, err
		}
		results[i] = res
	}
	verifyResolveCoverage(targets, results)
	return results, nil
}

// verifyResolveCoverage guards resolve's positional contract: resolve answers every target
// positionally, one answer per target in argument order, with Target echoed verbatim on every
// answer — rejections included, since a rejection is still an answer about the target string, not
// an engine failure. It panics rather than returning an error, because the violation is
// unreachable by construction: resolve itself builds results with make([]ResolveResult,
// len(targets)) and fills every index in order, so a divergence here means the engine is broken
// and every answer in the batch is untrustworthy, not that this one call had a bad input. An error
// return would hand the caller exactly the condition this task exists to stop callers from having
// to check. internal/engine/strategy.go's Register panics on a duplicate Strategy registration for
// the same reason: an invariant that cannot fail by any caller input, so a panic is the honest
// signal rather than a manufactured error path. The failure path — resolveGlyphTarget returning a
// non-nil error — is deliberately not verified here: a nil slice with a non-nil error is resolve's
// documented whole-call failure shape, not a coverage violation, and verifying there would panic
// on every legitimate engine failure.
func verifyResolveCoverage(targets []string, results []ResolveResult) {
	if len(results) != len(targets) {
		panic(fmt.Sprintf("engine: resolve returned %d results for %d targets", len(results), len(targets)))
	}
	for i, target := range targets {
		if results[i].Target != target {
			panic(fmt.Sprintf("engine: resolve result %d answers %q; want %q", i, results[i].Target, target))
		}
	}
}

// dirChainBelowRoot splits the repository-relative directory dirRel into the chain of directories
// from the first one below the root down to dirRel itself, inclusive: "a/b/c" becomes
// ["a", "a/b", "a/b/c"]. It never includes "." — the root is extended once by SpansOf's caller and
// is never extended a second time.
func dirChainBelowRoot(dirRel string) []string {
	if dirRel == "." {
		return nil
	}
	segments := strings.Split(dirRel, "/")
	chain := make([]string, 0, len(segments))
	cur := ""
	for _, seg := range segments {
		if cur == "" {
			cur = seg
		} else {
			cur = cur + "/" + seg
		}
		chain = append(chain, cur)
	}
	return chain
}

// symbolsOfUnit is the unit-level extraction primitive: it reads each of unit's files' records once
// per call through m, rather than parsing them itself, and returns every symbol in all of them,
// each with File set to the declaration's repository-relative, forward-slash path, ordered by file
// then start line. It is the primitive and SpansOf the thin wrapper, rather than the other way
// round, because a per-glyph lookup repeats the whole unit directory's extraction and nothing is
// cached beyond one call's memo: grouping by unit is what keeps a whole-repository check in seconds
// rather than minutes, and Resolve needs the same grouping for the many glyphs one call can name —
// the grouping is realised in unitMemo, above.
//
// symbolsOfUnit resolves its directories through unitDirs and, when both exist, returns the union.
// In every directory the .go files are filtered through ig — the same ignore set the walk uses —
// before being parsed: without that filter a gitignored .go file beside listed ones would
// contribute spans the walk never listed.
//
// ig must already carry the repository root's own patterns and nothing below them — the caller's
// newIgnoreSet(root) followed by one extend("."). For each directory unitDirs returns, symbolsOfUnit
// extends ig down dirChainBelowRoot — from the first directory below the root to that directory
// inclusive, one extend per intervening directory — and trims them all back in reverse before
// moving to the next directory. The target directory's own .gitignore is included in that chain,
// unlike the walk, where walkDir owns that last step on descent; nothing descends here, so the last
// step is symbolsOfUnit's own. Doing this per directory rather than once is what makes the
// two-directory collision case correct: the literal directory and the suffix-stripped one sit under
// different chains, and one set built for either would filter the other wrongly.
//
// A file that cannot be read, is not valid UTF-8, or belongs to a directory whose unit is
// unspellable contributes nothing — exactly as it contributes no symbols to a walk answer, which is
// what keeps the two readings equal. A parse the grammar reports an error on still contributes its
// surviving symbols, for the same reason.
// Every such .go file is named in the result's incomplete list, as symbolsOfDir assigns files to units.
func (r *Repo) symbolsOfUnit(unit string, ig *ignoreSet, m *fileMemo) (goUnit, error) {
	dirs, _ := r.unitDirs(unit)

	symbols := make([]Symbol, 0)
	var incomplete []string
	for _, dirRel := range dirs {
		chain := dirChainBelowRoot(dirRel)
		counts := make([]int, 0, len(chain))
		var extendErr error
		for _, seg := range chain {
			n, err := ig.extend(seg)
			if err != nil {
				extendErr = fmt.Errorf("engine: read .gitignore for %q: %w", seg, err)
				break
			}
			counts = append(counts, n)
		}

		var inDir goUnit
		var dirErr error
		if extendErr == nil {
			inDir, dirErr = r.symbolsOfDir(unit, dirRel, ig, m)
		}

		// Trim exactly what was extended, in reverse, regardless of whether extending or reading this
		// directory failed partway through — an early return here would leave ig holding this
		// directory's patterns for every later call, corrupting every subsequent lookup in this
		// process.
		for i := len(counts) - 1; i >= 0; i-- {
			ig.trim(counts[i])
		}

		if extendErr != nil {
			return goUnit{}, extendErr
		}
		if dirErr != nil {
			return goUnit{}, dirErr
		}
		symbols = append(symbols, inDir.symbols...)
		incomplete = sortedUnion(incomplete, inDir.incomplete)
	}

	sort.SliceStable(symbols, func(i, j int) bool {
		if symbols[i].File != symbols[j].File {
			return symbols[i].File < symbols[j].File
		}
		return symbols[i].Start < symbols[j].Start
	})
	return goUnit{symbols: symbols, incomplete: incomplete}, nil
}

// symbolsOfDir is the Go alphabet's unit collection: it admits Go records only.
// An incomplete file whose package clause was read counts toward the clause's unit.
// One whose clause was not read counts toward the directory's own unit.
// It counts toward the external test unit too when its name ends in "_test.go".
//
// It returns every symbol in dirRel whose glyph unit (per unitFor) is exactly unit. It
// reads dirRel once with os.ReadDir, drops every entry ig.match excludes and every directory and
// symlink entry, then reuses the call's directory vote, built from the files' records in m, to
// learn each file's own package clause before deciding, file by file, whether that file's unitFor
// result is the unit being searched for. Matching files contribute their recorded symbols stamped
// with unit and the file's path.
func (r *Repo) symbolsOfDir(unit, dirRel string, ig *ignoreSet, m *fileMemo) (goUnit, error) {
	osEntries, err := os.ReadDir(r.absDir(dirRel))
	if err != nil {
		return goUnit{}, fmt.Errorf("engine: read dir %q: %w", dirRel, err)
	}

	var fileEntries []os.DirEntry
	for _, entry := range osEntries {
		if entry.IsDir() || entry.Type()&fs.ModeSymlink != 0 {
			continue
		}
		childRel := joinRel(dirRel, entry.Name())
		if ig.match(childRel, false) {
			continue
		}
		fileEntries = append(fileEntries, entry)
	}

	bases := make([]string, 0, len(fileEntries))
	for _, entry := range fileEntries {
		bases = append(bases, entry.Name())
	}
	recs := m.dirRecords(dirRel, bases, func(string) bool { return true })
	v := m.dirVote(dirRel, recs, true)

	var found goUnit
	for _, base := range bases {
		rec := recs[base]
		if !rec.hasClause {
			// The record holds no clause for this file: an unknown extension, an unreadable file,
			// invalid UTF-8, an unparseable file, or an empty package clause. None of those
			// contribute a vote to the directory's tie-break, and none of them contribute a symbol
			// here either — the same rule the walk applies.
			inUnit := unit == dirRel || strings.HasSuffix(base, "_test.go")
			if filepath.Ext(base) == ".go" && inUnit && rec.incomplete() {
				found.incomplete = append(found.incomplete, joinRel(dirRel, base))
			}
			continue
		}
		if rec.lang != "go" {
			continue
		}
		if unitFor(dirRel, v.pkg, rec.clause) != unit {
			continue
		}
		found.symbols = append(found.symbols, stampSymbols(rec.symbols, unit, joinRel(dirRel, base))...)
		if rec.incomplete() {
			found.incomplete = append(found.incomplete, joinRel(dirRel, base))
		}
	}
	return found, nil
}

// sameOwner reports whether a and b name the same owner chain: both nil (a package-level name), or
// equal element by element. Owner is always either nil or a non-nil one-element slice for Go, per
// docs/glyph.md §3, so this simple comparison never needs to treat a nil slice and an empty one as
// different.
func sameOwner(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// SpansOf returns every declaration g names: an empty slice, never nil, when nothing matches, and a
// nil error alongside it — there is no status vocabulary here, unlike Resolve's
// found/multipart/ambiguous/not_found.
// It returns ErrLanguageUnsupported, wrapped, when g.Lang is not glyph.Go, glyph.CSharp, glyph.Python, glyph.TypeScript or glyph.Rust,
// so the error names the real cause rather than surfacing as a directory that happens to not exist.
//
// SpansOf then validates g by round-tripping it through glyph.Parse(g.Lang, g.String()), returning
// the resulting parse error wrapped on failure. A Glyph is a plain struct any caller can build by
// hand, so this one check — calling the one implementation of the grammar rather than restating its
// rules here — covers the empty unit, a dot segment, a member that is too deep, and every other
// alphabet violation alike. It is also what makes the walk's claim that no root span is ever
// produced true rather than aspirational: a hand-built Glyph naming the empty root unit is rejected
// here before any directory is ever read.
//
// It then reads the unit's symbols through a fresh unitMemo, as Resolve does, and discards the memo.
// A Go glyph goes through symbolsOfUnit, a C# glyph through a C# scan, a Python glyph through a .py listing,
// and a TypeScript or Rust glyph through the one file its unit names.
// The result is filtered with matchesFor, the filter Resolve applies.
//
// A self glyph reaches this function's own inline owner-and-name filter exactly like any other
// glyph, matching nothing — its Owner is nil and its Name is "", and no real declaration is ever
// extracted with that empty a name — so it returns the existing empty slice with a nil error.
// SpansOf has no status vocabulary, and "nothing matches" is exactly what an empty slice with a nil
// error means here; a self glyph needs no branch of its own.
func (r *Repo) SpansOf(g glyph.Glyph) ([]Symbol, error) {
	if !slices.Contains(resolvedLanguages, g.Lang) {
		return nil, fmt.Errorf("engine: spans of %q: %w", g.String(), ErrLanguageUnsupported)
	}
	if _, err := glyph.Parse(g.Lang, g.String()); err != nil {
		return nil, fmt.Errorf("engine: spans of %q: %w", g.String(), err)
	}

	m, err := newUnitMemo(r)
	if err != nil {
		return nil, err
	}
	symbols, err := m.unitSymbols(g)
	if err != nil {
		return nil, err
	}
	return matchesFor(symbols, g), nil
}
