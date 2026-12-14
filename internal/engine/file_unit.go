// file_unit.go finds the units of the TypeScript and Rust alphabets for resolve and expand.
// Such a unit is the one file its path names, so a lookup reads that file alone, through the call's record memo,
// and needs no listing or scan of the tree.

package engine

import (
	"errors"
	"sort"
)

// fileUnitSymbols is the lookup of a unit that is one file's path: it returns the symbols of the file unit names, ordered by start line.
// Each symbol's File is unit.
// A file that does not count, or does not exist, has no symbols and is never read.
// The file is read through m, so it is parsed at most once per call.
func fileUnitSymbols(unit string, m *fileMemo) []Symbol {
	if !m.fileCounts(unit) {
		return []Symbol{}
	}
	dir, base := splitDirBase(unit)
	symbols := stampSymbols(m.record(dir, base, true).symbols, "", unit)
	sort.SliceStable(symbols, func(i, j int) bool {
		return symbols[i].Start < symbols[j].Start
	})
	return symbols
}

// fileUnitSelfTarget answers a self glyph whose unit is the file unit names.
// A file that counts is found with its listing, the answer toc gives for the file without symbols;
// any other is not_found.
func (r *Repo) fileUnitSelfTarget(unit string, m *unitMemo) (ResolveResult, error) {
	if !m.files.fileCounts(unit) {
		return ResolveResult{Target: unit, Status: StatusNotFound}, nil
	}
	symbolsOff := false
	answer, err := r.toc(unit, TOCOptions{Depth: 0, Symbols: &symbolsOff}, m.files)
	if errors.Is(err, ErrTargetNotFound) {
		return ResolveResult{Target: unit, Status: StatusNotFound}, nil
	}
	if err != nil {
		return ResolveResult{}, err
	}
	return ResolveResult{Target: unit, Status: StatusFound, Listing: &answer}, nil
}
