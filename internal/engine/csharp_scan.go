// csharp_scan.go resolves C# units, which are namespaces and so have no directory to look up.
// A scan of every .cs file under the root finds the namespaces and symbols a C# glyph can name,
// and the self-glyph answer lists the directories those symbols sit in.
// A scan is a local of one exported call and dies with it.

package engine

import (
	"path/filepath"
	"slices"
	"sort"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// csharpGlobalUnit is the unit of a declaration outside any namespace.
const csharpGlobalUnit = "global"

// namespaceDeclarer is implemented by a strategy whose language spells units by declaration.
type namespaceDeclarer interface {
	// Namespaces returns every namespace the file declares and every prefix of it.
	Namespaces(root *ts.Node, src []byte) []string
}

// csharpScan is everything one walk over the tree's .cs files yields.
type csharpScan struct {
	// symbols holds each unit's symbols ordered by file, then start line.
	symbols map[string][]Symbol
	// declared holds every namespace some file declares or is a prefix of, plus "global" when any .cs file exists.
	declared map[string]struct{}
	// dirFiles holds, per unit, the base names of the files with a symbol in it, keyed by their repository-relative directory.
	dirFiles map[string]map[string][]string
	// incomplete holds, per unit, the sorted paths of the files that may hold a declaration symbols lacks.
	// A file whose namespace was read counts toward the units it declares in and every namespace it declares.
	// Any other counts toward every unit the .cs files beside it declare in, since nothing in it names its own.
	// Such a file could not be parsed, or is lossy with no namespace read.
	incomplete map[string][]string
}

// declares reports whether some file declares unit.
func (s *csharpScan) declares(unit string) bool {
	_, ok := s.declared[unit]
	return ok
}

// scanCSharp walks the tree from the root and collects the namespaces and symbols of its .cs files.
// It applies the ignore rules walkDir applies and never follows a symlink.
// Every .cs file is requested through m, so a file is parsed at most once per call, and a file that declares no namespace is read like any other.
// ig must carry the root's own patterns and nothing below them, as newUnitMemo's does.
func (r *Repo) scanCSharp(ig *ignoreSet, m *fileMemo) (*csharpScan, error) {
	scan := &csharpScan{
		symbols:    make(map[string][]Symbol),
		declared:   make(map[string]struct{}),
		dirFiles:   make(map[string]map[string][]string),
		incomplete: make(map[string][]string),
	}
	unitsByDir := make(map[string][]string)
	unreadByDir := make(map[string][]string)
	err := r.visitTreeFiles(".", ig, func(dirRel, base string) {
		if lang, ok := LanguageForExtension(filepath.Ext(base)); !ok || lang != "csharp" {
			return
		}
		rec := m.record(dirRel, base, true)
		scan.add(dirRel, base, rec)
		namespaceLost := rec.lossy && len(rec.namespaces) == 0
		if rec.err != "" || namespaceLost {
			unreadByDir[dirRel] = append(unreadByDir[dirRel], joinRel(dirRel, base))
		}
		if rec.err != "" {
			return
		}
		units := csharpFileUnits(rec)
		unitsByDir[dirRel] = sortedUnion(unitsByDir[dirRel], units)
		if rec.lossy && !namespaceLost {
			for _, unit := range sortedUnion(units, rec.namespaces) {
				scan.incomplete[unit] = append(scan.incomplete[unit], joinRel(dirRel, base))
			}
		}
	})
	if err != nil {
		return nil, err
	}
	for dirRel, unread := range unreadByDir {
		for _, unit := range unitsByDir[dirRel] {
			scan.incomplete[unit] = append(scan.incomplete[unit], unread...)
		}
	}
	for _, files := range scan.incomplete {
		sort.Strings(files)
	}
	for _, symbols := range scan.symbols {
		sort.SliceStable(symbols, func(i, j int) bool {
			if symbols[i].File != symbols[j].File {
				return symbols[i].File < symbols[j].File
			}
			return symbols[i].Start < symbols[j].Start
		})
	}
	return scan, nil
}

// csharpFileUnits returns, in order, the units the parsed file rec declares in.
// They are the unit of each symbol and each innermost namespace.
// A file with no namespace declares in the global one.
func csharpFileUnits(rec *fileRecord) []string {
	var units []string
	for _, sym := range rec.symbols {
		units = append(units, sym.Glyph.Unit)
	}
	for _, namespace := range rec.namespaces {
		if !slices.ContainsFunc(rec.namespaces, func(other string) bool { return strings.HasPrefix(other, namespace+".") }) {
			units = append(units, namespace)
		}
	}
	if len(rec.namespaces) == 0 {
		units = append(units, csharpGlobalUnit)
	}
	slices.Sort(units)
	return slices.Compact(units)
}

// add records the file base inside dirRel, as read into rec.
func (s *csharpScan) add(dirRel, base string, rec *fileRecord) {
	s.declared[csharpGlobalUnit] = struct{}{}
	for _, namespace := range rec.namespaces {
		s.declared[namespace] = struct{}{}
	}
	listed := make(map[string]struct{})
	for _, sym := range stampSymbols(rec.symbols, "", joinRel(dirRel, base)) {
		unit := sym.Glyph.Unit
		s.symbols[unit] = append(s.symbols[unit], sym)
		if _, done := listed[unit]; done {
			continue
		}
		listed[unit] = struct{}{}
		if s.dirFiles[unit] == nil {
			s.dirFiles[unit] = make(map[string][]string)
		}
		s.dirFiles[unit][dirRel] = append(s.dirFiles[unit][dirRel], base)
	}
}

// csharp returns the call's C# scan, building it on the first call.
// A call with no C# target never calls it.
func (m *unitMemo) csharp() (*csharpScan, error) {
	if m.scan != nil {
		return m.scan, nil
	}
	m.scans++
	scan, err := m.repo.scanCSharp(m.ig, m.files)
	if err != nil {
		return nil, err
	}
	m.scan = scan
	return scan, nil
}

// csharpSelfTarget answers a C# self glyph: found exactly when some file declares unit.
// A found answer carries one listing per directory holding a file with a symbol in unit, in path order.
// Each listing is that directory's depth-0, symbols-off answer reduced to those files and without subdirectories.
// A declared unit with no such file carries an empty list.
func (r *Repo) csharpSelfTarget(unit string, m *unitMemo) (ResolveResult, error) {
	scan, err := m.csharp()
	if err != nil {
		return ResolveResult{}, err
	}
	if !scan.declares(unit) {
		return ResolveResult{Target: unit, Status: StatusNotFound}, nil
	}

	dirs := make([]string, 0, len(scan.dirFiles[unit]))
	for dirRel := range scan.dirFiles[unit] {
		dirs = append(dirs, dirRel)
	}
	sort.Strings(dirs)

	symbolsOff := false
	listings := make([]DirAnswer, 0, len(dirs))
	for _, dirRel := range dirs {
		answer, err := r.toc(dirRel, TOCOptions{Depth: 0, Symbols: &symbolsOff}, m.files)
		if err != nil {
			return ResolveResult{}, err
		}
		keep := make(map[string]struct{}, len(scan.dirFiles[unit][dirRel]))
		for _, base := range scan.dirFiles[unit][dirRel] {
			keep[base] = struct{}{}
		}
		files := make([]FileEntry, 0, len(keep))
		for _, entry := range answer.Files {
			if _, ok := keep[entry.Name]; ok {
				files = append(files, entry)
			}
		}
		answer.Files = files
		answer.Dirs = nil
		listings = append(listings, answer)
	}
	return ResolveResult{Target: unit, Status: StatusFound, Listings: &listings}, nil
}
