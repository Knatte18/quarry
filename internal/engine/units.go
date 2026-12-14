// units.go declares the exported clause-and-unit seam package quarry needs to derive a delta
// batch's units without reaching into this package's unexported memo and unitFor. Every rule
// declared here is the same rule the engine's own extraction applies — the clause vote through
// fileMemo.dirVote, the unit through unitFor — extracted rather than copied, so both sides of a
// comparison — a file read from disk and one read from a git revision — call one implementation
// and never a second. A glyph unit is a directory-level fact no
// single file's own content can establish: it depends on every file in the directory's clause, not
// just one file's, which is why the per-file primitive below returns a clause and the
// directory-level primitive built on it is the one that turns a whole directory's clauses into a
// unit.
//
// A Python unit is a per-file fact instead.
// PythonUnit derives it from the file's path and the __init__.py files above it.
// Each source of files supplies the __init__.py presence callback it reads.
// A TypeScript unit is the file's own path, which TypeScriptUnit checks the TypeScript alphabet spells.
// A Rust unit is the file's own path too, which RustUnit checks the Rust alphabet spells.

package engine

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/Knatte18/quarry/glyph"
	"github.com/Knatte18/quarry/internal/engine/treesitter"
)

// PythonUnit returns the unit of the Python file at relPath: its dotted module path from its source root.
// relPath is repository-relative, uses forward slashes and ends in ".py" in any letter case.
// The source root is the nearest ancestor directory without a counted __init__.py.
// It is the repository root when every ancestor inside the repository has one.
// The unit is the directories below the source root joined with ".", then the base name without its extension.
// A package's own __init__.py adds no name of its own, so "a/b/__init__.py" has its package's unit "a.b".
// hasInit reports whether a repository-relative directory holds an __init__.py that counts.
// It answers for the source being read and is never asked about the repository root.
// ok is false, and the unit "", when a unit segment is not an identifier the Python alphabet accepts.
// It is also false for an __init__.py that hasInit does not count or that sits in the repository root.
// An __init__ file whose extension is spelled in another letter case has no unit either.
func PythonUnit(relPath string, hasInit func(dir string) bool) (unit string, ok bool) {
	dir, base := splitDirBase(relPath)
	var segments []string
	if base == pythonPackageInit {
		if dir == "." || !hasInit(dir) {
			return "", false
		}
	} else {
		module := base[:len(base)-len(path.Ext(base))]
		// Only the exact base name makes a package, so another spelling of it names no module either.
		if module == "__init__" {
			return "", false
		}
		segments = append(segments, module)
	}
	for dir != "." && hasInit(dir) {
		segments = append(segments, path.Base(dir))
		dir = path.Dir(dir)
	}
	// A dot inside a name would read as two segments once joined.
	if slices.ContainsFunc(segments, func(segment string) bool { return strings.Contains(segment, ".") }) {
		return "", false
	}
	slices.Reverse(segments)
	unit = strings.Join(segments, ".")
	if _, err := glyph.Self(glyph.Python, unit); err != nil {
		return "", false
	}
	return unit, true
}

// TypeScriptUnit returns the unit of the TypeScript file at relPath: relPath itself, extension included.
// relPath is repository-relative and uses forward slashes.
// An index.ts file is a unit of its own, never its directory's.
// ok is false, and the unit "", when the TypeScript alphabet cannot spell relPath as a unit,
// such as a path holding a space or one whose extension is spelled in upper case.
// Whether the file counts toward a unit at all is the caller's to decide from its own source of files.
func TypeScriptUnit(relPath string) (unit string, ok bool) {
	if _, err := glyph.Self(glyph.TypeScript, relPath); err != nil {
		return "", false
	}
	return relPath, true
}

// RustUnit returns the unit of the Rust file at relPath: relPath itself, extension included.
// relPath is repository-relative and uses forward slashes.
// A mod.rs, lib.rs or main.rs file is a unit of its own, never its directory's.
// ok is false, and the unit "", when the Rust alphabet cannot spell relPath as a unit,
// such as a path holding a space or one whose extension is spelled in upper case.
// Whether the file counts toward a unit at all is the caller's to decide from its own source of files.
func RustUnit(relPath string) (unit string, ok bool) {
	if _, err := glyph.Self(glyph.Rust, relPath); err != nil {
		return "", false
	}
	return relPath, true
}

// UnitsForClauseMap runs the clause vote fileMemo.dirVote applies per directory over clauses —
// the base-name-to-package-clause map for one directory dirRel — and returns the directory's
// dominant clause dirPkg together with unitOf, a function mapping a file's base name to the glyph
// unit unitFor would derive for it from dirRel, dirPkg and that file's own clause.
//
// The vote: dirPkg is the most common clause among files whose clause does not end in "_test",
// falling back to the most common clause overall when every clause ends in "_test", with the
// lexicographically smallest clause breaking a tie. mostCommonClause's tie-break is preserved
// exactly, which is what keeps a directory's answer independent of directory-read order.
//
// A base name absent from clauses maps to the unit a file with an empty clause would get: unitOf
// reads clauses[base], and a missing key returns "" from a Go map exactly as an explicit empty
// clause would, so the two inputs are indistinguishable to unitOf by construction.
//
// The discriminator unitOf applies is the clause, never the filename — a file belongs to the
// external-test unit only when its clause is exactly dirPkg plus the "_test" suffix — and the
// repository root stays the documented exception returning the empty string for both branches; see
// unitFor's own doc comment for both rules in full.
func UnitsForClauseMap(dirRel string, clauses map[string]string) (dirPkg string, unitOf func(base string) string) {
	counts := make(map[string]int, len(clauses))
	for _, clause := range clauses {
		counts[clause]++
	}

	nonTest := make(map[string]int, len(counts))
	for clause, n := range counts {
		if !strings.HasSuffix(clause, "_test") {
			nonTest[clause] = n
		}
	}
	switch {
	case len(nonTest) > 0:
		dirPkg = mostCommonClause(nonTest)
	case len(counts) > 0:
		dirPkg = mostCommonClause(counts)
	}

	unitOf = func(base string) string {
		return unitFor(dirRel, dirPkg, clauses[base])
	}
	return dirPkg, unitOf
}

// PackageClause returns the package clause a file named base, holding src, declares — the same
// clause the engine's own per-file extraction records for it, and the same clause a caller reading
// this file's bytes from a git revision rather than from disk must compute identically.
//
// buildRecord reads the clause in its own single parse rather than calling PackageClause, so the
// four no-clause conditions below are written in two places; PackageClause keeps its exported
// contract for callers outside the package.
//
// ok is false under exactly the four conditions under which buildRecord records no clause for a
// file: base's extension names no language or no registered strategy (LanguageForExtension
// and StrategyFor), src is not valid UTF-8, a treesitter.WithTree parse of src returns an error, or
// the strategy's own Package result is the empty string.
//
// The UTF-8 check lives here, inside PackageClause, rather than in each caller: this is the one
// place both sides of a directory's clause vote pass through, so a caller-side check would hold
// only for the caller that reads from disk and leave bytes fetched from a revision unchecked,
// letting one file vote on one side of a comparison only.
func PackageClause(base string, src []byte) (clause string, ok bool) {
	lang, hasLang := LanguageForExtension(filepath.Ext(base))
	if !hasLang {
		return "", false
	}
	strategy, hasStrategy := StrategyFor(lang)
	if !hasStrategy {
		return "", false
	}
	if !utf8.Valid(src) {
		return "", false
	}
	if err := treesitter.WithTree(grammarFor(lang, base), src, func(root *ts.Node, _ bool) error {
		clause = strategy.Package(root, src)
		return nil
	}); err != nil {
		return "", false
	}
	if clause == "" {
		return "", false
	}
	return clause, true
}

// ClauseMapForFiles reads each base name in bases from the directory dirRel under the repository
// root and records the clause PackageClause returns for it when PackageClause reports ok. It
// guards on extension, so a base name whose extension names no language is never opened — that
// guard skips only files that could never record a clause — and it does not check UTF-8 validity
// itself: card 6 puts that check inside PackageClause, so this on-disk caller and the
// revision-side caller batch 6 adds both get it from the one place that check now lives.
//
// It takes a caller-supplied file list rather than enumerating dirRel itself, and that is
// deliberate: the caller chooses one enumeration rule and applies it to both sides of a comparison,
// so a directory's dominant clause can never differ between the two sides through a difference in
// which files were counted. For the same reason it does not apply the engine's own ignore set —
// the caller's enumeration rule is what decides which files count, not this method's own filtering.
//
// A base name it cannot read, whose bytes are not valid UTF-8, that fails to parse, or whose clause
// is empty is skipped and records no clause in the returned map — the same rule buildRecord
// applies to a file that casts no vote — and none of those is an error: a base name listed by the
// caller but deleted from the working tree is a routine input for the delta verb, not a failure of
// the whole call. The returned error is reserved for a failure of the call itself, such as dirRel
// naming a directory this process cannot read.
func (r *Repo) ClauseMapForFiles(dirRel string, bases []string) (map[string]string, error) {
	dirPath := r.absDir(dirRel)
	info, err := os.Stat(dirPath)
	if err != nil {
		return nil, fmt.Errorf("engine: read dir %q: %w", dirRel, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("engine: read dir %q: not a directory", dirRel)
	}

	clauses := make(map[string]string, len(bases))
	for _, base := range bases {
		if _, ok := LanguageForExtension(filepath.Ext(base)); !ok {
			continue
		}
		src, err := os.ReadFile(filepath.Join(dirPath, base))
		if err != nil {
			// A base name naming a file absent from the working tree, or one this process cannot
			// read, records no clause — the same rule buildRecord applies.
			continue
		}
		clause, ok := PackageClause(base, src)
		if !ok {
			continue
		}
		clauses[base] = clause
	}
	return clauses, nil
}
