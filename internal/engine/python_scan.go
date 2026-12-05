// python_scan.go finds Python units, which a file's path spells and no directory lookup can find.
// A unit's files sit under whatever source root their __init__.py files give them,
// and a module and a package can mint one unit.
// A listing of every .py path under the root maps each unit to the files minting it without parsing any of them.
// A lookup parses only the files of the unit it names.
// A listing is a local of one exported call and dies with it.

package engine

import (
	"path/filepath"
	"slices"
	"sort"

	"github.com/Knatte18/quarry/glyph"
)

// pythonListing is everything one walk over the tree's .py paths yields.
type pythonListing struct {
	// files holds, per unit, the repository-relative paths of the files minting it, in path order.
	files map[string][]string
	// hasFiles reports that the tree holds a .py file, whether or not its path spells a unit.
	hasFiles bool
}

// listPython walks the tree from the root and computes the unit of every .py file under it with PythonUnit.
// It applies the ignore rules walkDir applies and never follows a symlink.
// It reads no file: __init__.py presence comes from m's hasInit, which m's record builds hand PythonUnit too,
// so a listed file's unit is the unit its symbols carry.
// ig must carry the root's own patterns and nothing below them, as newUnitMemo's does.
func (r *Repo) listPython(ig *ignoreSet, m *fileMemo) (*pythonListing, error) {
	listing := &pythonListing{files: make(map[string][]string)}
	err := r.visitTreeFiles(".", ig, func(dirRel, base string) {
		if lang, ok := LanguageForExtension(filepath.Ext(base)); !ok || lang != string(glyph.Python) {
			return
		}
		listing.hasFiles = true
		rel := joinRel(dirRel, base)
		if unit, ok := PythonUnit(rel, m.hasInit); ok {
			listing.files[unit] = append(listing.files[unit], rel)
		}
	})
	if err != nil {
		return nil, err
	}
	for _, files := range listing.files {
		sort.Strings(files)
	}
	return listing, nil
}

// mints reports whether some file mints unit.
func (l *pythonListing) mints(unit string) bool {
	return len(l.files[unit]) > 0
}

// symbols is the Python unit lookup: it returns the symbols of every file minting unit.
// Each symbol's File is its file's path.
// Only those files are read, through m, so each is parsed at most once per call.
// The symbols are ordered by file, then start line.
func (l *pythonListing) symbols(unit string, m *fileMemo) []Symbol {
	symbols := make([]Symbol, 0)
	for _, rel := range l.files[unit] {
		dirRel, base := splitDirBase(rel)
		symbols = append(symbols, stampSymbols(m.record(dirRel, base, true).symbols, "", rel)...)
	}
	return symbols
}

// python returns the call's Python listing, building it on the first call.
// A call with no target parsing under glyph.Python never calls it.
func (m *unitMemo) python() (*pythonListing, error) {
	if m.pyListing != nil {
		return m.pyListing, nil
	}
	m.pythonListings++
	listing, err := m.repo.listPython(m.ig, m.files)
	if err != nil {
		return nil, err
	}
	m.pyListing = listing
	return listing, nil
}

// pythonSelfTarget answers a Python self glyph from the files minting unit, and returns those files beside the answer.
// No file is not_found.
// One file is found with that file's listing, the answer toc gives for the file without symbols.
// Several files are ambiguous with one such listing per file, in path order.
func (r *Repo) pythonSelfTarget(unit string, m *unitMemo) (ResolveResult, []string, error) {
	listing, err := m.python()
	if err != nil {
		return ResolveResult{}, nil, err
	}
	files := listing.files[unit]
	if len(files) == 0 {
		return ResolveResult{Target: unit, Status: StatusNotFound}, nil, nil
	}

	symbolsOff := false
	answers := make([]DirAnswer, 0, len(files))
	for _, rel := range files {
		answer, err := r.toc(rel, TOCOptions{Depth: 0, Symbols: &symbolsOff}, m.files)
		if err != nil {
			return ResolveResult{}, nil, err
		}
		answers = append(answers, answer)
	}
	if len(answers) == 1 {
		return ResolveResult{Target: unit, Status: StatusFound, Listing: &answers[0]}, slices.Clone(files), nil
	}
	return ResolveResult{Target: unit, Status: StatusAmbiguous, Listings: &answers}, slices.Clone(files), nil
}
