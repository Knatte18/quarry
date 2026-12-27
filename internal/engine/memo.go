// memo.go holds the per-call record memo every extraction path reads.
// A memo is a local of one exported call and dies with it, which keeps the engine inside its no-cache rule.
// Each file is read and parsed at most once per call, and the files of one directory are parsed concurrently.

package engine

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/Knatte18/quarry/glyph"
	"github.com/Knatte18/quarry/internal/engine/treesitter"
)

// fileRecord is everything one read and parse of a file yields.
// Go symbols carry the placeholder unit "" and no File, Python, TypeScript and Rust symbols carry the unit of the file's path,
// and a language that spells units by declaration mints its own units;
// consumers stamp a copy through stampSymbols, never the record itself.
type fileRecord struct {
	// err is the read, UTF-8 or parse failure text; every other field except lines is then unset.
	err string
	// lines is the file's line count, set on every record whose read succeeded.
	lines int
	// header is the file's final header text.
	header string
	// parsed reports that a registered strategy parsed the file without a treesitter.WithTree error.
	parsed bool
	// lang is the file's language, set only when parsed.
	lang string
	// test and generated are the strategy's flags.
	// lossy is set when a parse error may have cost declarations, as parseLossy decides,
	// and when the strategy dropped a declaration it minted an id for.
	// A C# file is also lossy when a conditional branch left out of the parse may declare another name.
	test, generated, lossy bool
	// clause is the file's package clause; hasClause reports it is non-empty.
	clause    string
	hasClause bool
	// packageDoc is the file's package documentation.
	packageDoc string
	// namespaces are the namespaces the file declares and every prefix of them, set only for a language whose strategy implements namespaceDeclarer.
	namespaces []string
	// symbols are the file's symbols, extracted only when withSymbols.
	symbols []Symbol
	// withSymbols records whether symbols were requested when the record was built, whatever the
	// outcome: a file that could not yield symbols is never rebuilt for them.
	withSymbols bool
}

// incomplete reports whether the file may hold a declaration symbols lacks: it was not read whole, or its parse is lossy.
func (rec *fileRecord) incomplete() bool {
	return rec.err != "" || rec.lossy
}

// dirVote is a directory's clause vote.
// pkg is the Go vote, the dominant clause among the Go records, and clauses is the base-name-to-clause map of every Go record that has one;
// the unit derivations, the directory's package documentation and the Go unit collection read these.
// answerPkg and answerLang are the directory answer's package and language, taken from the language with the most files;
// answerLang is empty whenever answerPkg is.
type dirVote struct {
	pkg                   string
	clauses               map[string]string
	answerPkg, answerLang string
}

// fileMemo memoises one fileRecord per file and one dirVote per directory for the length of one
// exported call.
type fileMemo struct {
	repo       *Repo
	allSymbols bool
	// records is keyed by repository-relative file path.
	records map[string]*fileRecord
	// votes is keyed by repository-relative directory path.
	votes map[string]dirVote
	// builds is the test seam for the parse-once guarantee: it counts record builds per file,
	// incremented before each build (builds started, not builds that succeeded), read by tests and
	// never by production code.
	// Each build performs at most one tree-sitter parse, so a count of at most 1 per file means at
	// most one parse per file.
	builds map[string]int
	// read is the byte source every record build reads through, keyed by repository-relative file path.
	read func(rel string) ([]byte, error)
	// hasInit reports whether a repository-relative directory's __init__.py counts toward a Python unit.
	// It answers for the same source of files read reads from.
	hasInit func(dir string) bool
	// inits memoises the working-tree answer of hasInit per repository-relative directory.
	inits map[string]bool
	// fileCounts reports whether a repository-relative file counts toward a TypeScript or Rust unit.
	// It answers for the same source of files read reads from.
	fileCounts func(rel string) bool
}

// newFileMemo builds an empty fileMemo for r, reading files, __init__.py presence and which files count from the working tree.
// With allSymbols true every record build extracts symbols;
// otherwise a build extracts them only when the requesting consumer wants that file's symbols.
func newFileMemo(r *Repo, allSymbols bool) *fileMemo {
	m := &fileMemo{
		repo:       r,
		allSymbols: allSymbols,
		records:    make(map[string]*fileRecord),
		votes:      make(map[string]dirVote),
		builds:     make(map[string]int),
		read: func(rel string) ([]byte, error) {
			dir, base := splitDirBase(rel)
			return os.ReadFile(filepath.Join(r.absDir(dir), base))
		},
		inits: make(map[string]bool),
	}
	m.hasInit = m.worktreeHasInit
	m.fileCounts = r.fileCountsOnDisk
	return m
}

// worktreeHasInit reports whether dir's __init__.py counts on the working tree.
// The answer is memoised per directory for the length of the call.
func (m *fileMemo) worktreeHasInit(dir string) bool {
	if counts, ok := m.inits[dir]; ok {
		return counts
	}
	counts := m.repo.initCountsOnDisk(dir)
	m.inits[dir] = counts
	return counts
}

// initCountsOnDisk reports whether dir's __init__.py counts on the working tree, as fileCountsOnDisk decides.
// The repository root's __init__.py never counts.
func (r *Repo) initCountsOnDisk(dir string) bool {
	return dir != "." && r.fileCountsOnDisk(joinRel(dir, pythonPackageInit))
}

// fileCountsOnDisk reports whether the repository-relative file rel counts on the working tree:
// it is a regular file, not a symlink, no directory on its path is a symlink,
// and the ignore rules the walk applies match neither it nor a directory on its path.
// It reads the file's metadata only, never its bytes, and a .gitignore it cannot read counts the file absent.
func (r *Repo) fileCountsOnDisk(rel string) bool {
	info, err := os.Lstat(filepath.Join(r.root, filepath.FromSlash(rel)))
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	dir, _ := splitDirBase(rel)
	ig := newIgnoreSet(r.root)
	for _, d := range append(ancestorChain(dir), dir) {
		if d != "." {
			if ig.match(d, true) {
				return false
			}
			dirInfo, err := os.Lstat(r.absDir(d))
			if err != nil || dirInfo.Mode()&fs.ModeSymlink != 0 {
				return false
			}
		}
		if _, err := ig.extend(d); err != nil {
			return false
		}
	}
	return !ig.match(rel, false)
}

// parseLossy reports whether the parse of a file of the language lang, partial when its tree holds an error,
// may have cost the file declarations.
// A Go, TypeScript or Rust parse costs none when every error lies inside a function body whose delimiters parsed,
// since no declaration is read from such a body; any other partial parse may.
func parseLossy(lang string, root *ts.Node, partial bool) bool {
	bodies, ok := lossFreeBodies[lang]
	if !ok {
		return partial
	}
	return partial && errorOutsideBodies(root, bodies)
}

// lossFreeBodies holds, per language, the function bodies a parse error may lie in without costing the file declarations.
var lossFreeBodies = map[string]functionBodies{
	string(glyph.Go):         goFunctionBodies,
	string(glyph.TypeScript): typeScriptFunctionBodies,
	string(glyph.Rust):       rustFunctionBodies,
}

// functionBodies names the bodies of one language's functions:
// the kinds of node whose body field holds one, and the delimiters each kind of body opens and closes with.
type functionBodies struct {
	functions  map[string]bool
	delimiters map[string][2]string
}

// errorOutsideBodies reports whether the tree under n holds a parse error outside every intact function body bodies names.
// A body is intact when both its delimiters parsed.
// No declaration is read from a function body, so an error confined to one leaves the file's symbols complete.
func errorOutsideBodies(n *ts.Node, bodies functionBodies) bool {
	if n.IsError() || n.IsMissing() {
		return true
	}
	if !n.HasError() {
		return false
	}
	var body *ts.Node
	if bodies.functions[n.Kind()] {
		body = n.ChildByFieldName("body")
	}
	for i := uint(0); i < n.ChildCount(); i++ {
		child := n.Child(i)
		if body != nil && child.Id() == body.Id() && intactBody(child, bodies) {
			continue
		}
		if errorOutsideBodies(child, bodies) {
			return true
		}
	}
	return false
}

// intactBody reports whether body, a function's body, is of a kind bodies names
// and opens and closes with that kind's delimiters, both of which parsed.
func intactBody(body *ts.Node, bodies functionBodies) bool {
	delimiters, ok := bodies.delimiters[body.Kind()]
	count := body.ChildCount()
	if !ok || count < 2 {
		return false
	}
	opening, closing := body.Child(0), body.Child(count-1)
	return opening.Kind() == delimiters[0] && !opening.IsMissing() && closing.Kind() == delimiters[1] && !closing.IsMissing()
}

// lineCount returns the number of lines in src:
// each newline ends one, and a non-empty final line without a newline counts as one more.
// An empty src has zero lines.
func lineCount(src []byte) int {
	count := bytes.Count(src, []byte{'\n'})
	if len(src) > 0 && src[len(src)-1] != '\n' {
		count++
	}
	return count
}

// recordParse is the parse a file's record still needs once the file is read and its unit decided.
// Separate recordParses may run concurrently.
type recordParse struct {
	// rec is the record run completes.
	rec *fileRecord
	// base is the file's base name and src its bytes, which are valid UTF-8.
	base     string
	src      []byte
	lang     string
	strategy Strategy
	// unit is the unit handed to the strategy; hasUnit is false for a file that must have one and has none.
	unit    string
	hasUnit bool
}

// run parses the file and completes its record with everything extraction needs:
// header, flags, package clause, package doc, declared namespaces and, when the record's withSymbols is set, symbols.
// A TypeScript file is parsed with the grammar its extension calls for.
// A parse error makes the record lossy unless it lies wholly inside an intact Go, TypeScript or Rust function body.
// A strategy that dropped a declaration makes the record lossy, whether or not symbols were requested.
// An id the strategy could not spell is one such drop.
// A Python, TypeScript or Rust file with no unit is lossy too.
// A failed parse leaves the record holding only err and lines.
func (p *recordParse) run() {
	rec := p.rec
	err := treesitter.WithTree(grammarFor(p.lang, p.base), p.src, func(root *ts.Node, partial bool) error {
		rec.header = FirstParagraph(p.strategy.Header(root, p.src))
		rec.test = p.strategy.TestFile(p.base)
		rec.generated = p.strategy.Generated(root, p.src)
		rec.clause = p.strategy.Package(root, p.src)
		rec.hasClause = rec.clause != ""
		rec.packageDoc = p.strategy.PackageDoc(root, p.src)
		if declarer, ok := p.strategy.(namespaceDeclarer); ok {
			rec.namespaces = declarer.Namespaces(root, p.src)
		}
		symbols, dropped := p.strategy.Symbols(p.unit, root, p.src)
		rec.lossy = parseLossy(p.lang, root, partial) || len(dropped) > 0 || !p.hasUnit
		if rec.withSymbols {
			rec.symbols = symbols
		}
		rec.parsed = true
		rec.lang = p.lang
		return nil
	})
	if err != nil {
		rec.err = err.Error()
	}
}

// runParses runs every parse in parses, at most GOMAXPROCS of them at a time, and returns when all are done.
func runParses(parses []*recordParse) {
	var next atomic.Int64
	var workers sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), len(parses)) {
		workers.Go(func() {
			for i := next.Add(1) - 1; i < int64(len(parses)); i = next.Add(1) - 1 {
				parses[i].run()
			}
		})
	}
	workers.Wait()
}

// buildRecord reads base inside dirRel once and returns its record together with the parse that completes it.
// The parse is nil when the record is already complete:
// a read failure or invalid UTF-8 yields a record holding only err (and lines, when the bytes were read),
// and a file with no language or strategy yields a record holding only its header and lines.
// The bytes come from read, called with the file's repository-relative path.
// A Python file's unit is computed from its path with hasInit;
// a Python file whose path spells no unit has every id dropped.
// A TypeScript or Rust file's unit is its path when fileCounts counts the file;
// such a file whose path spells no unit, or that does not count, has every id dropped.
// read, hasInit and fileCounts are called only before buildRecord returns.
func (r *Repo) buildRecord(dirRel, base string, withSymbols bool, read func(rel string) ([]byte, error), hasInit func(dir string) bool, fileCounts func(rel string) bool) (*fileRecord, *recordParse) {
	rec := &fileRecord{withSymbols: withSymbols}

	rel := joinRel(dirRel, base)
	src, err := read(rel)
	if err != nil {
		rec.err = err.Error()
		return rec, nil
	}
	rec.lines = lineCount(src)
	if !utf8.Valid(src) {
		rec.err = fmt.Sprintf("engine: %s: not valid UTF-8", rel)
		return rec, nil
	}

	lang, hasLang := LanguageForExtension(filepath.Ext(base))
	strategy, hasStrategy := StrategyFor(lang)
	if !hasLang || !hasStrategy {
		rec.header = HeaderForFile(base, src)
		return rec, nil
	}

	unit, hasUnit := "", true
	switch lang {
	case string(glyph.Python):
		unit, hasUnit = PythonUnit(rel, hasInit)
	case string(glyph.TypeScript):
		unit, hasUnit = TypeScriptUnit(rel)
	case string(glyph.Rust):
		unit, hasUnit = RustUnit(rel)
	}
	if (lang == string(glyph.TypeScript) || lang == string(glyph.Rust)) && hasUnit && !fileCounts(rel) {
		unit, hasUnit = "", false
	}

	return rec, &recordParse{rec: rec, base: base, src: src, lang: lang, strategy: strategy, unit: unit, hasUnit: hasUnit}
}

// startRecord returns the memoised record for base inside dirRel, and the parse the caller must run before reading it.
// The parse is nil when the record is already complete.
// A record built without symbols is rebuilt, and counted again, when symbols are later wanted.
func (m *fileMemo) startRecord(dirRel, base string, wantSymbols bool) (*fileRecord, *recordParse) {
	path := joinRel(dirRel, base)
	if rec, ok := m.records[path]; ok && (!wantSymbols || rec.withSymbols) {
		return rec, nil
	}
	m.builds[path]++
	rec, parse := m.repo.buildRecord(dirRel, base, m.allSymbols || wantSymbols, m.read, m.hasInit, m.fileCounts)
	m.records[path] = rec
	return rec, parse
}

// record returns the memoised, complete record for base inside dirRel, with symbols when wantSymbols.
func (m *fileMemo) record(dirRel, base string, wantSymbols bool) *fileRecord {
	rec, parse := m.startRecord(dirRel, base, wantSymbols)
	if parse != nil {
		parse.run()
	}
	return rec
}

// dirRecords returns the record of every base in dirRel keyed by base name,
// requesting symbols for the bases wantSymbols accepts.
func (m *fileMemo) dirRecords(dirRel string, bases []string, wantSymbols func(base string) bool) map[string]*fileRecord {
	recs := make(map[string]*fileRecord, len(bases))
	var parses []*recordParse
	for _, base := range bases {
		rec, parse := m.startRecord(dirRel, base, wantSymbols(base))
		recs[base] = rec
		if parse != nil {
			parses = append(parses, parse)
		}
	}
	runParses(parses)
	return recs
}

// nonVotingLanguages holds the languages whose files cast no vote for a directory's answer language.
var nonVotingLanguages = map[string]bool{
	string(glyph.Python):     true,
	string(glyph.TypeScript): true,
	string(glyph.Rust):       true,
}

// dirVote computes dirRel's clause vote from recs, the records of the files that vote.
// The vote reads records and never parses.
// memoise is false only for a vote set extended by an explicitly named, gitignored target,
// which must not leak into the directory's plain vote.
//
// The Go vote counts the clauses of Go records only.
// The answer's language is the one with the most files in recs, and the smaller language name breaks a tie.
// Every file whose extension maps to a language other than Python, TypeScript and Rust counts, parsed or not.
// Python, TypeScript and Rust files never count: the vote exists for a package clause, which none of them has a counterpart to.
// The answer's package is the Go vote when that language is Go, and otherwise the clause most of that language's files declare, the smallest breaking a tie.
func (m *fileMemo) dirVote(dirRel string, recs map[string]*fileRecord, memoise bool) dirVote {
	if memoise {
		if v, ok := m.votes[dirRel]; ok {
			return v
		}
	}

	clauses := make(map[string]string, len(recs))
	otherClauseCounts := make(map[string]map[string]int)
	fileCounts := make(map[string]int)
	for base, rec := range recs {
		if lang, ok := LanguageForExtension(filepath.Ext(base)); ok && !nonVotingLanguages[lang] {
			fileCounts[lang]++
		}
		if !rec.hasClause {
			continue
		}
		if rec.lang == "go" {
			clauses[base] = rec.clause
			continue
		}
		if otherClauseCounts[rec.lang] == nil {
			otherClauseCounts[rec.lang] = make(map[string]int)
		}
		otherClauseCounts[rec.lang][rec.clause]++
	}
	pkg, _ := UnitsForClauseMap(dirRel, clauses)

	majority := ""
	for lang, count := range fileCounts {
		if majority == "" || count > fileCounts[majority] || (count == fileCounts[majority] && lang < majority) {
			majority = lang
		}
	}
	answerPkg := ""
	switch {
	case majority == "go":
		answerPkg = pkg
	case majority != "" && len(otherClauseCounts[majority]) > 0:
		answerPkg = mostCommonClause(otherClauseCounts[majority])
	}
	answerLang := ""
	if answerPkg != "" {
		answerLang = majority
	}

	v := dirVote{pkg: pkg, clauses: clauses, answerPkg: answerPkg, answerLang: answerLang}
	if memoise {
		m.votes[dirRel] = v
	}
	return v
}

// stampSymbols returns a new slice holding a copy of each symbol in syms with its File set to file.
// A Go symbol also has its unit set to unit and its ID recomputed from the glyph:
// the Go strategy uses its unit argument only to build Glyph and ID,
// so stamping after the directory's vote yields symbols identical to extracting with the unit.
// A symbol of any other language keeps the unit and ID its strategy minted.
// The returned slice is never nil, so an empty list still encodes as [].
func stampSymbols(syms []Symbol, unit, file string) []Symbol {
	stamped := make([]Symbol, 0, len(syms))
	for _, sym := range syms {
		if sym.Glyph.Lang == glyph.Go {
			sym.Glyph.Unit = unit
			sym.ID = sym.Glyph.String()
		}
		sym.File = file
		stamped = append(stamped, sym)
	}
	return stamped
}
