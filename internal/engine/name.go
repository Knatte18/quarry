// name.go implements the glyph maker: predicting the id and kind a declaration head will get once
// it is actually written, by parsing it, in the declaration's language, through the same Strategy the walk itself uses. It
// declares the maker's input shape (Declaration), its answer shape (NameResult), its closed reason
// vocabulary, and the exported batch entry point, Name. Nothing here writes to disk, opens a
// repository, or takes a root — see the plan's "the maker owns no naming logic" and "nothing is
// written to disk" Shared Decisions.

package engine

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/Knatte18/quarry/glyph"
	"github.com/Knatte18/quarry/internal/engine/treesitter"
)

// Declaration is one input to Name: the language the declaration is written in, a unit it will belong to, and the declaration head
// itself, verbatim.
type Declaration struct {
	// Lang is the language the declaration is written in, glyph.Go, glyph.CSharp, glyph.Python, glyph.TypeScript or glyph.Rust.
	// The zero value is rejected rather than defaulted.
	Lang glyph.Language
	// Unit is the glyph unit the declaration will belong to.
	Unit string
	// Owner is the dotted owner chain in glyph spelling.
	// A C# member's is like "Outer.Box<>", or like "Ext.extension(string)" with an extension block last.
	// A Python def's or class's is like "Outer.Inner", and a TypeScript member's is like "Shop.Cart".
	// A Rust item's is like "Token" or "Slot<u8>".
	// With a trait qualifier last it is like "Error.From<io::Error>" or "&Token.Display".
	// A Go declaration carries no owner: a Go method states its receiver in the head.
	Owner string
	// Decl is the declaration head, verbatim.
	Decl string
}

// NameResult is Name's answer to one Declaration, positionally. Unit and Target always echo the
// input's Unit and Decl verbatim. ID and Kind are set only on success; Error and Reason only on
// failure. There is no "ok" key: the failure envelope's own presence is what a caller reads,
// so it can never disagree with an exit code beside it.
type NameResult struct {
	// Unit echoes the input Declaration.Unit verbatim. Always present.
	Unit string `json:"unit"`
	// Target echoes the input Declaration.Decl verbatim. Always present.
	Target string `json:"target"`
	// ID is the predicted glyph id, set only on success.
	ID string `json:"id,omitempty"`
	// Kind is the predicted declaration kind, set only on success.
	Kind Kind `json:"kind,omitempty"`
	// Error is a one-sentence failure message, set only on failure.
	Error string `json:"error,omitempty"`
	// Reason is the plain-word form of the failure, set only on failure. It is a plain string, not
	// a defined type, matching the same field on ResolveResult.
	Reason string `json:"reason,omitempty"`
}

// The reason words the maker itself produces.
// A glyph.Reason word is also propagated verbatim through NameResult.Reason.
// That happens when the extracted id fails glyph.Parse or the declaration's language is unsupported.
// Those words carry no constant of their own here, since glyph.Reasons already enumerates them.
const (
	// NameReasonParse marks a declaration head that still does not parse after the completion retry.
	NameReasonParse = "parse"
	// NameReasonNoDeclaration marks a declaration head that declares no symbol.
	NameReasonNoDeclaration = "no_declaration"
	// NameReasonSeveralDeclarations marks a declaration head that declares more than one symbol.
	NameReasonSeveralDeclarations = "several_declarations"
	// NameReasonInternal marks a failure with no cause in the caller's own input: an unwired
	// grammar, a tree-sitter error, or an extractor invariant violated.
	NameReasonInternal = "internal"
	// NameReasonOwnerNotAllowed marks a Go declaration that carries an owner.
	NameReasonOwnerNotAllowed = "owner_not_allowed"
	// NameReasonInvalidContainer marks a C#, Python, TypeScript or Rust declaration whose unit or owner is not a valid container.
	// It also marks a head that mints an id outside the requested one.
	NameReasonInvalidContainer = "invalid_container"
)

// NameReasons lists all maker-owned reason values, in the same order as the constant block
// above. Go cannot reflect over package-level constants, so this slice is the only way a test can
// enumerate the vocabulary. Adding a constant means adding it here in the same edit, exactly as
// glyph.Reasons does.
var NameReasons = []string{
	NameReasonParse,
	NameReasonNoDeclaration,
	NameReasonSeveralDeclarations,
	NameReasonInternal,
	NameReasonOwnerNotAllowed,
	NameReasonInvalidContainer,
}

// Name predicts the id and kind for every declaration in decls, positionally: the returned slice
// has exactly len(decls) elements, and element i answers decls[i]. It allocates with
// make([]NameResult, 0, len(decls)) so an empty input returns an empty, non-nil slice.
//
// Name returns no error at all: with no I/O there is nothing that can fail batch-wide, and every
// failure mode is a property of one entry's own unit or fragment, carried in that entry's own
// NameResult.
func Name(decls []Declaration) []NameResult {
	results := make([]NameResult, 0, len(decls))
	for _, d := range decls {
		results = append(results, nameOne(d))
	}
	verifyNameCoverage(decls, results)
	return results
}

// verifyNameCoverage guards Name's positional contract: Name answers every declaration
// positionally, with Unit and Target echoing the input's Unit and Decl verbatim on every result —
// failures included, which is exactly what nameFailure exists to guarantee. It panics rather than
// returning an error, and here there is an extra reason beyond the unreachable-by-construction
// argument verifyResolveCoverage documents: Name returns no error at all by design, so an error
// return is not available without a breaking signature change. Unlike resolve, Name has no
// whole-call failure path to exclude — it has exactly one return statement — so the call below is
// unconditional.
//
// The per-index check compares Unit first and only reaches the Target comparison in the else
// branch, when Unit matched. That ordering, and the field name each message carries, are
// load-bearing: without the ordering a result diverging in both fields would have two equally
// valid messages and the choice between them would be arbitrary, and without the field label a
// Target-only divergence would print a bare got/want pair with nothing saying which field it
// described.
func verifyNameCoverage(decls []Declaration, results []NameResult) {
	if len(results) != len(decls) {
		panic(fmt.Sprintf("engine: name returned %d results for %d declarations", len(results), len(decls)))
	}
	for i, d := range decls {
		if results[i].Unit != d.Unit {
			panic(fmt.Sprintf("engine: name result %d echoes unit %q; want %q", i, results[i].Unit, d.Unit))
		} else if results[i].Target != d.Decl {
			panic(fmt.Sprintf("engine: name result %d echoes target %q; want %q", i, results[i].Target, d.Decl))
		}
	}
}

// nameFailure builds the failure NameResult for d, echoing Unit and Target and setting Reason and
// Error. It exists so that echo is written once rather than at each of nameOne's failure sites.
func nameFailure(d Declaration, reason, errMsg string) NameResult {
	return NameResult{Unit: d.Unit, Target: d.Decl, Reason: reason, Error: errMsg}
}

// nameExtract wraps d's synthetic src in treesitter.WithTree(grammar, ...) and records the partial flag.
// grammar is the language's name for every language but TypeScript, whose unit's extension chooses it.
// Only when partial is false, it copies out what strategy.Symbols(unit, root, src) returns.
// That is the symbols and the ids the strategy dropped.
// The callback never retains root; Symbol is a value struct of strings and ints, so copying the slice out is safe.
// A non-nil error from WithTree is returned unchanged.
func nameExtract(strategy Strategy, grammar, unit string, src []byte) (syms []Symbol, dropped []DroppedSymbol, partial bool, err error) {
	err = treesitter.WithTree(grammar, src, func(root *ts.Node, isPartial bool) error {
		partial = isPartial
		if !partial {
			minted, droppedIDs := strategy.Symbols(unit, root, src)
			syms = append(syms, minted...)
			dropped = append(dropped, droppedIDs...)
		}
		return nil
	})
	return syms, dropped, partial, err
}

// nameLanguageFailure builds the unsupported_language failure for d.
// Its error names the language given, or that none was, and the values the maker accepts.
func nameLanguageFailure(d Declaration) NameResult {
	reason := string(glyph.ReasonUnsupportedLanguage)
	if d.Lang == "" {
		return nameFailure(d, reason, `language is unset; set Lang to "go", "csharp", "python", "typescript" or "rust"`)
	}
	return nameFailure(d, reason,
		fmt.Sprintf(`language %q is not supported; set Lang to "go", "csharp", "python", "typescript" or "rust"`, string(d.Lang)))
}

// nameOne predicts the id and kind for one Declaration.
// Its fixed order is:
// gate the language and owner, look up the Go strategy, build the synthetic source, extract, and retry once on a partial parse.
// It then counts the resulting symbols and validates the single symbol's id by round-tripping it through glyph.Parse.
// The gate runs before any source is synthesised.
// A C#, Python, TypeScript or Rust declaration goes to its own maker.
// Any other language but glyph.Go, the zero value included, is never defaulted.
// A Go declaration with an owner is rejected, since a Go method carries its receiver in the head.
func nameOne(d Declaration) NameResult {
	switch d.Lang {
	case glyph.CSharp:
		return nameCSharp(d)
	case glyph.Python:
		return namePython(d)
	case glyph.TypeScript:
		return nameTypeScript(d)
	case glyph.Rust:
		return nameRust(d)
	}
	if d.Lang != glyph.Go {
		return nameLanguageFailure(d)
	}
	if d.Owner != "" {
		return nameFailure(d, NameReasonOwnerNotAllowed,
			`a Go declaration takes no owner: leave Owner empty, since a Go method carries its receiver in the head; for a C# declaration, set Lang to "csharp" (CLI --lang csharp)`)
	}

	strategy, ok := StrategyFor("go")
	if !ok {
		err := fmt.Errorf("engine: no Strategy registered for language %q", "go")
		return nameFailure(d, NameReasonInternal, "internal error: "+err.Error())
	}

	src := []byte("package q\n\n" + d.Decl + "\n")
	syms, _, partial, err := nameExtract(strategy, "go", d.Unit, src)
	if err != nil {
		return nameFailure(d, NameReasonInternal, "internal error: "+err.Error())
	}

	if partial {
		retrySrc := []byte("package q\n\n" + d.Decl + " {}" + "\n")
		syms, _, partial, err = nameExtract(strategy, "go", d.Unit, retrySrc)
		if err != nil {
			return nameFailure(d, NameReasonInternal, "internal error: "+err.Error())
		}
		if partial {
			return nameFailure(d, NameReasonParse, "declaration does not parse")
		}
	}

	switch len(syms) {
	case 0:
		return nameFailure(d, NameReasonNoDeclaration, "declaration declares no symbol")
	case 1:
		// Falls through to the id round trip below.
	default:
		return nameFailure(d, NameReasonSeveralDeclarations,
			fmt.Sprintf("declaration declares %d symbols; exactly one is required", len(syms)))
	}

	sym := syms[0]
	parsed, err := glyph.Parse(glyph.Go, sym.ID)
	if err != nil {
		reason := ""
		var parseErr *glyph.ParseError
		if errors.As(err, &parseErr) {
			reason = string(parseErr.Reason)
		}
		return nameFailure(d, reason, err.Error())
	}
	if roundTripped := parsed.String(); roundTripped != sym.ID {
		internalErr := fmt.Errorf("engine: id round trip mismatch: %q parsed and printed back as %q", sym.ID, roundTripped)
		return nameFailure(d, NameReasonInternal, "internal error: "+internalErr.Error())
	}

	return NameResult{Unit: d.Unit, Target: d.Decl, ID: sym.ID, Kind: sym.Kind}
}

// nameCSharp predicts the id and kind for one C# Declaration.
// It validates the unit and owner chain and synthesises namespace and class shells around the head.
// It then extracts with the C# strategy and answers the one symbol the head declares.
// A head that does not parse whole is completed with ";" and then with " {}" before it is called unparseable.
// One that parses in no class is tried as an enum member.
// The minted id must sit in the requested unit and owner chain, so a head cannot mint outside its container.
func nameCSharp(d Declaration) NameResult {
	owner, err := nameCSharpContainer(d)
	if err != nil {
		return nameFailure(d, NameReasonInvalidContainer, err.Error())
	}

	strategy, ok := StrategyFor("csharp")
	if !ok {
		err := fmt.Errorf("engine: no Strategy registered for language %q", "csharp")
		return nameFailure(d, NameReasonInternal, "internal error: "+err.Error())
	}

	var syms []Symbol
	var dropped []DroppedSymbol
	var headStart, headEnd, completedEnd int
	partial := true
	attempts := []struct{ innermost, completion string }{{"class", ""}, {"class", ";"}, {"class", " {}"}}
	if len(owner) > 0 && !strings.ContainsAny(owner[len(owner)-1], "<(") {
		attempts = append(attempts, struct{ innermost, completion string }{"enum", ""})
	}
	for _, attempt := range attempts {
		var src []byte
		src, headStart, headEnd = csharpShellSource(d.Unit, owner, attempt.innermost, d.Decl, attempt.completion)
		completedEnd = headEnd + len(attempt.completion)
		syms, dropped, partial, err = nameExtract(strategy, "csharp", d.Unit, src)
		if err != nil {
			return nameFailure(d, NameReasonInternal, "internal error: "+err.Error())
		}
		if !partial {
			break
		}
	}
	if partial {
		return nameFailure(d, NameReasonParse, nameOwnerHint(d, "declaration does not parse"))
	}

	for _, drop := range dropped {
		if drop.DeclStart < headStart || drop.DeclStart >= headEnd {
			continue
		}
		reason := ""
		var parseErr *glyph.ParseError
		if errors.As(drop.Err, &parseErr) {
			reason = string(parseErr.Reason)
		}
		return nameFailure(d, reason, drop.Err.Error())
	}

	var kept []Symbol
	for _, sym := range syms {
		if sym.DeclStart >= headStart && sym.DeclStart < headEnd && sym.DeclEnd <= completedEnd {
			kept = append(kept, sym)
		}
	}
	if len(kept) == 0 {
		return nameFailure(d, NameReasonNoDeclaration, nameOwnerHint(d, "declaration declares no symbol"))
	}
	sym, ok := outermostSymbol(kept)
	if !ok {
		return nameFailure(d, NameReasonSeveralDeclarations,
			fmt.Sprintf("declaration declares %d symbols; exactly one is required", len(kept)))
	}

	if err := checkMintedContainer(d, owner, sym); err != nil {
		return nameFailure(d, NameReasonInvalidContainer, err.Error())
	}

	parsed, err := glyph.Parse(glyph.CSharp, sym.ID)
	if err != nil {
		reason := ""
		var parseErr *glyph.ParseError
		if errors.As(err, &parseErr) {
			reason = string(parseErr.Reason)
		}
		return nameFailure(d, reason, err.Error())
	}
	if roundTripped := parsed.String(); roundTripped != sym.ID {
		internalErr := fmt.Errorf("engine: id round trip mismatch: %q parsed and printed back as %q", sym.ID, roundTripped)
		return nameFailure(d, NameReasonInternal, "internal error: "+internalErr.Error())
	}
	return NameResult{Unit: d.Unit, Target: d.Decl, ID: sym.ID, Kind: sym.Kind}
}

// namePython predicts the id and kind for one Python Declaration.
// It validates the unit and owner chain and wraps the head in one class shell per owner component, with a "..." body.
// It then extracts with the Python strategy and answers the outermost declaration the head holds.
// Every owner is shelled as a class,
// so a def whose owner chain ends in a def is predicted a method where extraction says function.
// The predicted id is exact either way.
// The minted owner chain must equal the requested one, so a head cannot mint outside its shells.
func namePython(d Declaration) NameResult {
	owner, err := namePythonContainer(d)
	if err != nil {
		return nameFailure(d, NameReasonInvalidContainer, err.Error())
	}

	strategy, ok := StrategyFor(string(glyph.Python))
	if !ok {
		err := fmt.Errorf("engine: no Strategy registered for language %q", glyph.Python)
		return nameFailure(d, NameReasonInternal, "internal error: "+err.Error())
	}

	src, headStart := pythonShellSource(owner, d.Decl)
	syms, dropped, partial, err := nameExtract(strategy, string(glyph.Python), d.Unit, src)
	if err != nil {
		return nameFailure(d, NameReasonInternal, "internal error: "+err.Error())
	}
	if partial {
		return nameFailure(d, NameReasonParse, "declaration does not parse")
	}

	for _, drop := range dropped {
		if drop.DeclStart < headStart {
			continue
		}
		reason := ""
		var parseErr *glyph.ParseError
		if errors.As(drop.Err, &parseErr) {
			reason = string(parseErr.Reason)
		}
		return nameFailure(d, reason, drop.Err.Error())
	}

	var kept []Symbol
	for _, sym := range syms {
		if sym.DeclStart >= headStart {
			kept = append(kept, sym)
		}
	}
	if len(kept) == 0 {
		return nameFailure(d, NameReasonNoDeclaration, "declaration declares no symbol")
	}
	sym, ok := outermostSymbol(kept)
	if !ok {
		return nameFailure(d, NameReasonSeveralDeclarations,
			fmt.Sprintf("declaration declares %d symbols; exactly one is required", len(kept)))
	}
	if sym.Glyph.Unit != d.Unit || !slices.Equal(sym.Glyph.Owner, owner) {
		return nameFailure(d, NameReasonInvalidContainer, fmt.Sprintf("declaration mints %s outside the requested container %s#%s",
			sym.ID, d.Unit, strings.Join(owner, ".")))
	}

	parsed, err := glyph.Parse(glyph.Python, sym.ID)
	if err != nil {
		reason := ""
		var parseErr *glyph.ParseError
		if errors.As(err, &parseErr) {
			reason = string(parseErr.Reason)
		}
		return nameFailure(d, reason, err.Error())
	}
	if roundTripped := parsed.String(); roundTripped != sym.ID {
		internalErr := fmt.Errorf("engine: id round trip mismatch: %q parsed and printed back as %q", sym.ID, roundTripped)
		return nameFailure(d, NameReasonInternal, "internal error: "+internalErr.Error())
	}
	return NameResult{Unit: d.Unit, Target: d.Decl, ID: sym.ID, Kind: sym.Kind}
}

// namePythonContainer validates d's unit as a Python unit and returns the owner chain's components.
// Each component must be a Python identifier that is not a hard keyword.
// That keeps parentheses and spaces out of the shells' names.
func namePythonContainer(d Declaration) ([]string, error) {
	if _, err := glyph.Parse(glyph.Python, d.Unit+"#"); err != nil {
		return nil, fmt.Errorf("unit %q is not a Python unit: %w", d.Unit, err)
	}
	if d.Owner == "" {
		return nil, nil
	}
	components := strings.Split(d.Owner, ".")
	for _, component := range components {
		parsed, err := glyph.Parse(glyph.Python, "q#"+component)
		if component == "" || err != nil || len(parsed.Owner) != 0 || parsed.Name != component {
			return nil, fmt.Errorf("owner component %q is not a Python identifier", component)
		}
	}
	return components, nil
}

// pythonShellSource builds the source the maker parses a Python head inside:
// one class shell per owner component, outermost first, each four spaces deeper than the one holding it.
// Every line of the head is indented to the innermost shell's body level.
// A colon is appended to the code of the head's last line when it lacks one, ahead of any trailing comment.
// An indented "..." body follows.
// It returns the byte offset in src at which the head's first line starts.
func pythonShellSource(owner []string, head string) (src []byte, headStart int) {
	const level = "    "
	var b strings.Builder
	for depth, component := range owner {
		b.WriteString(strings.Repeat(level, depth) + "class " + component + ":\n")
	}
	indent := strings.Repeat(level, len(owner))
	headStart = b.Len()
	head = strings.TrimRight(head, " \t\r\n")
	lastLineStart := strings.LastIndex(head, "\n") + 1
	code := strings.TrimRight(head[lastLineStart:pythonTrailingCommentStart(head)], " \t")
	if code != "" && !strings.HasSuffix(code, ":") {
		head = head[:lastLineStart] + code + ":" + head[lastLineStart+len(code):]
	}
	for _, line := range strings.Split(head, "\n") {
		b.WriteString(indent + line + "\n")
	}
	b.WriteString(indent + level + "...\n")
	return []byte(b.String()), headStart
}

// pythonTrailingCommentStart returns the byte offset in head at which a "#" comment on head's last line starts.
// It returns len(head) when the last line has none.
// A "#" inside a string literal, single-line or triple-quoted, does not start a comment.
func pythonTrailingCommentStart(head string) int {
	quote := ""
	for i := 0; i < len(head); {
		c := head[i]
		switch {
		case quote != "" && c == '\\':
			i += 2
		case quote != "" && strings.HasPrefix(head[i:], quote):
			i += len(quote)
			quote = ""
		case quote != "" && c == '\n' && len(quote) == 1:
			quote = ""
			i++
		case quote != "":
			i++
		case c == '\'' || c == '"':
			quote = string(c)
			if strings.HasPrefix(head[i:], strings.Repeat(quote, 3)) {
				quote = strings.Repeat(quote, 3)
			}
			i += len(quote)
		case c == '#':
			newline := strings.IndexByte(head[i:], '\n')
			if newline < 0 {
				return i
			}
			i += newline
		default:
			i++
		}
	}
	return len(head)
}

// nameTypeScript predicts the id and kind for one TypeScript Declaration.
// It validates the unit and owner chain and parses the head inside one shell per owner component,
// with the grammar the unit's extension selects.
// The head is completed with " {}", and failing that with ";", taking the first completion that parses whole.
// Every owner but the innermost is shelled as a namespace.
// The innermost is shelled as a class, and as a namespace when the class shell does not parse or declares nothing,
// so an async, abstract or declare member head stays a member.
// No owner is shelled as an interface or an enum,
// so a property head under an interface owner is predicted a field where extraction says property,
// and a member head under an enum owner is predicted a field where extraction says const.
// The predicted id is exact either way.
// The minted owner chain, less the leading components of a dotted namespace head, must equal the requested one,
// so a head cannot mint outside its shells.
func nameTypeScript(d Declaration) NameResult {
	owner, err := nameTypeScriptContainer(d)
	if err != nil {
		return nameFailure(d, NameReasonInvalidContainer, err.Error())
	}

	strategy, ok := StrategyFor(string(glyph.TypeScript))
	if !ok {
		err := fmt.Errorf("engine: no Strategy registered for language %q", glyph.TypeScript)
		return nameFailure(d, NameReasonInternal, "internal error: "+err.Error())
	}

	innermostShells := []string{"class", "namespace"}
	if len(owner) == 0 {
		innermostShells = []string{""}
	}
	parsed := false
	for _, innermost := range innermostShells {
		kept, drop, shellParsed, err := nameCompletedInShell(strategy, TypeScriptGrammar(d.Unit), d.Unit, func(completion string) ([]byte, int, int) {
			return typeScriptShellSource(owner, innermost, d.Decl, completion)
		})
		if err != nil {
			return nameFailure(d, NameReasonInternal, "internal error: "+err.Error())
		}
		if drop != nil {
			reason := ""
			var parseErr *glyph.ParseError
			if errors.As(drop.Err, &parseErr) {
				reason = string(parseErr.Reason)
			}
			return nameFailure(d, reason, drop.Err.Error())
		}
		parsed = parsed || shellParsed
		if len(kept) > 0 {
			return nameTypeScriptAnswer(d, owner, kept)
		}
	}
	if !parsed {
		return nameFailure(d, NameReasonParse, "declaration does not parse")
	}
	return nameFailure(d, NameReasonNoDeclaration, "declaration declares no symbol")
}

// nameCompletedInShell parses a head completed with " {}", and failing that with ";", inside the shell source builds,
// with the grammar named grammar and the unit unit.
// build returns the source for one completion and the head's byte range in it, completion excluded.
// It returns the declarations minted from the head under the first completion that parses whole,
// or the first id the strategy dropped from it.
// parsed is false when no completion parses whole.
func nameCompletedInShell(strategy Strategy, grammar, unit string, build func(completion string) (src []byte, headStart, headEnd int)) (kept []Symbol, drop *DroppedSymbol, parsed bool, err error) {
	for _, completion := range []string{" {}", ";"} {
		src, headStart, headEnd := build(completion)
		completedEnd := headEnd + len(completion)
		syms, dropped, partial, err := nameExtract(strategy, grammar, unit, src)
		if err != nil {
			return nil, nil, false, err
		}
		if partial {
			continue
		}
		fromHead := func(declStart, declEnd int) bool {
			return declStart >= headStart && declStart < headEnd && declEnd <= completedEnd
		}
		for i := range dropped {
			if fromHead(dropped[i].DeclStart, dropped[i].DeclEnd) {
				return nil, &dropped[i], true, nil
			}
		}
		for _, sym := range syms {
			if fromHead(sym.DeclStart, sym.DeclEnd) {
				kept = append(kept, sym)
			}
		}
		return kept, nil, true, nil
	}
	return nil, nil, false, nil
}

// nameTypeScriptAnswer answers d from kept, the declarations minted from its head.
// It fails when the head declares several, when the minted container is not the requested one,
// or when the id does not round-trip through glyph.Parse.
func nameTypeScriptAnswer(d Declaration, owner []string, kept []Symbol) NameResult {
	sym, leading, ok := typeScriptHeadSymbol(kept)
	if !ok {
		return nameFailure(d, NameReasonSeveralDeclarations,
			fmt.Sprintf("declaration declares %d symbols; exactly one is required", len(kept)))
	}
	minted := sym.Glyph.Owner[:len(sym.Glyph.Owner)-leading]
	if sym.Glyph.Unit != d.Unit || !slices.Equal(minted, owner) {
		return nameFailure(d, NameReasonInvalidContainer, fmt.Sprintf("declaration mints %s outside the requested container %s#%s",
			sym.ID, d.Unit, strings.Join(owner, ".")))
	}

	parsed, err := glyph.Parse(glyph.TypeScript, sym.ID)
	if err != nil {
		reason := ""
		var parseErr *glyph.ParseError
		if errors.As(err, &parseErr) {
			reason = string(parseErr.Reason)
		}
		return nameFailure(d, reason, err.Error())
	}
	if roundTripped := parsed.String(); roundTripped != sym.ID {
		internalErr := fmt.Errorf("engine: id round trip mismatch: %q parsed and printed back as %q", sym.ID, roundTripped)
		return nameFailure(d, NameReasonInternal, "internal error: "+internalErr.Error())
	}
	return NameResult{Unit: d.Unit, Target: d.Decl, ID: sym.ID, Kind: sym.Kind}
}

// typeScriptHeadSymbol returns the one declaration a head declares among kept,
// and how many leading components of a dotted namespace name its owner chain carries.
// A dotted namespace A.B mints A and A.B over one span, and the head declares A.B, the one with the longest owner chain.
// It reports false when no declaration's span strictly contains every other's.
func typeScriptHeadSymbol(kept []Symbol) (sym Symbol, leading int, ok bool) {
	type span struct{ start, end int }
	deepest := make(map[span]Symbol)
	sharing := make(map[span]int)
	var distinct []span
	for _, candidate := range kept {
		s := span{candidate.DeclStart, candidate.DeclEnd}
		previous, seen := deepest[s]
		if !seen {
			distinct = append(distinct, s)
		}
		if !seen || len(candidate.Glyph.Owner) > len(previous.Glyph.Owner) {
			deepest[s] = candidate
		}
		sharing[s]++
	}
	candidates := make([]Symbol, len(distinct))
	for i, s := range distinct {
		candidates[i] = deepest[s]
	}
	sym, ok = outermostSymbol(candidates)
	return sym, sharing[span{sym.DeclStart, sym.DeclEnd}] - 1, ok
}

// nameTypeScriptContainer validates d's unit as a TypeScript unit and returns the owner chain's components.
// Each component must be a TypeScript identifier, which keeps braces and spaces out of the shells' names.
func nameTypeScriptContainer(d Declaration) ([]string, error) {
	if _, err := glyph.Parse(glyph.TypeScript, d.Unit+"#"); err != nil {
		return nil, fmt.Errorf("unit %q is not a TypeScript unit: %w", d.Unit, err)
	}
	if d.Owner == "" {
		return nil, nil
	}
	components := strings.Split(d.Owner, ".")
	for _, component := range components {
		parsed, err := glyph.Parse(glyph.TypeScript, d.Unit+"#"+component)
		if component == "" || err != nil || len(parsed.Owner) != 0 || parsed.Name != component {
			return nil, fmt.Errorf("owner component %q is not a TypeScript identifier", component)
		}
	}
	return components, nil
}

// typeScriptShellSource builds the source the maker parses a TypeScript head inside:
// one namespace shell per owner component but the last, and a shell opened by the keyword innermost for the last.
// The head and then the completion are spliced into the innermost body,
// with the completion ahead of any "//" comment on the head's last line, which follows on a line of its own.
// It returns the head's byte range in src, completion and that trailing comment excluded.
func typeScriptShellSource(owner []string, innermost, head, completion string) (src []byte, headStart, headEnd int) {
	var b strings.Builder
	for i, component := range owner {
		keyword := "namespace"
		if i == len(owner)-1 {
			keyword = innermost
		}
		b.WriteString(keyword + " " + component + " {\n")
	}
	headStart = b.Len()
	cut := typeScriptTrailingCommentStart(head)
	b.WriteString(head[:cut])
	headEnd = b.Len()
	b.WriteString(completion + "\n")
	b.WriteString(head[cut:] + "\n")
	b.WriteString(strings.Repeat("}\n", len(owner)))
	return []byte(b.String()), headStart, headEnd
}

// typeScriptTrailingCommentStart returns the byte offset in head at which a "//" comment on head's last line starts.
// It returns len(head) when the last line has none.
// A "//" inside a single-quoted, double-quoted or template string, or inside a block comment, does not start a comment.
func typeScriptTrailingCommentStart(head string) int {
	var quote byte
	for i := 0; i < len(head); {
		c := head[i]
		switch {
		case quote != 0 && c == '\\':
			i += 2
		case quote != 0 && c == quote:
			quote = 0
			i++
		case quote != 0 && c == '\n' && quote != '`':
			quote = 0
			i++
		case quote != 0:
			i++
		case c == '\'' || c == '"' || c == '`':
			quote = c
			i++
		case strings.HasPrefix(head[i:], "/*"):
			closing := strings.Index(head[i+2:], "*/")
			if closing < 0 {
				return len(head)
			}
			i += 2 + closing + 2
		case strings.HasPrefix(head[i:], "//"):
			newline := strings.IndexByte(head[i:], '\n')
			if newline < 0 {
				return i
			}
			i += newline
		default:
			i++
		}
	}
	return len(head)
}

// nameRust predicts the id and kind for one Rust Declaration.
// It validates the unit and owner chain and parses the head inside the shells rustShellOrder lists, in turn,
// completed with " {}", and failing that with ";".
// It answers from the first shell that parses whole and mints a glyphed declaration whose owner chain is the requested one.
// No shell builds a trait body, and the order of the shells follows Rust's naming convention, which is a lint and no rule:
// a fn head under a CamelCase module owner is predicted a method where extraction says function,
// one under a snake_case type owner a function where extraction says method,
// and one under a trait owner gets the kind an impl would mint.
// The predicted id is exact either way.
// An owner's generic arguments are read as concrete, since no shell declares a type parameter.
func nameRust(d Declaration) NameResult {
	owner, err := nameRustContainer(d)
	if err != nil {
		return nameFailure(d, NameReasonInvalidContainer, err.Error())
	}

	strategy, ok := StrategyFor(string(glyph.Rust))
	if !ok {
		err := fmt.Errorf("engine: no Strategy registered for language %q", glyph.Rust)
		return nameFailure(d, NameReasonInternal, "internal error: "+err.Error())
	}

	parsed := false
	var outside *Symbol
	for _, shell := range rustShellOrder(owner) {
		kept, drop, shellParsed, err := nameCompletedInShell(strategy, string(glyph.Rust), d.Unit, func(completion string) ([]byte, int, int) {
			return rustShellSource(owner, shell, d.Decl, completion)
		})
		if err != nil {
			return nameFailure(d, NameReasonInternal, "internal error: "+err.Error())
		}
		if drop != nil {
			return nameGlyphFailure(d, drop.Err)
		}
		parsed = parsed || shellParsed
		if len(kept) == 0 {
			continue
		}
		sym, ok := outermostSymbol(kept)
		if !ok {
			return nameFailure(d, NameReasonSeveralDeclarations,
				fmt.Sprintf("declaration declares %d symbols; exactly one is required", len(kept)))
		}
		if sym.Glyph.Unit == d.Unit && slices.Equal(sym.Glyph.Owner, owner) {
			return nameRustAnswer(d, sym)
		}
		if outside == nil {
			outside = &sym
		}
	}
	switch {
	case outside != nil:
		return nameFailure(d, NameReasonInvalidContainer, fmt.Sprintf("declaration mints %s outside the requested container %s#%s",
			outside.ID, d.Unit, strings.Join(owner, ".")))
	case !parsed:
		return nameFailure(d, NameReasonParse, "declaration does not parse")
	default:
		return nameFailure(d, NameReasonNoDeclaration, "declaration declares no symbol")
	}
}

// nameRustAnswer answers d with sym, failing when sym's id does not round-trip through glyph.Parse.
func nameRustAnswer(d Declaration, sym Symbol) NameResult {
	parsed, err := glyph.Parse(glyph.Rust, sym.ID)
	if err != nil {
		return nameGlyphFailure(d, err)
	}
	if roundTripped := parsed.String(); roundTripped != sym.ID {
		internalErr := fmt.Errorf("engine: id round trip mismatch: %q parsed and printed back as %q", sym.ID, roundTripped)
		return nameFailure(d, NameReasonInternal, "internal error: "+internalErr.Error())
	}
	return NameResult{Unit: d.Unit, Target: d.Decl, ID: sym.ID, Kind: sym.Kind}
}

// nameGlyphFailure builds the failure for d from err, an id's glyph.Parse error, carrying its reason word when it has one.
func nameGlyphFailure(d Declaration, err error) NameResult {
	reason := ""
	var parseErr *glyph.ParseError
	if errors.As(err, &parseErr) {
		reason = string(parseErr.Reason)
	}
	return nameFailure(d, reason, err.Error())
}

// nameRustContainer validates d's unit as a Rust unit and returns the owner chain's components.
// Each component must be an identifier.
// The last two may also carry generic arguments in their canonical spelling.
// The second-to-last, a trait impl's self type, may be a reference.
// That keeps a head's own braces and items out of the shells' names.
func nameRustContainer(d Declaration) ([]string, error) {
	if _, err := glyph.Parse(glyph.Rust, d.Unit+"#"); err != nil {
		return nil, fmt.Errorf("unit %q is not a Rust unit: %w", d.Unit, err)
	}
	if d.Owner == "" {
		return nil, nil
	}
	parsed, err := glyph.Parse(glyph.Rust, d.Unit+"#"+d.Owner+".x")
	if err != nil {
		return nil, fmt.Errorf("owner %q is not a chain of Rust modules, a self type and an optional trait qualifier: %w", d.Owner, err)
	}
	return parsed.Owner, nil
}

// rustShell is a way of opening a Rust owner chain around a head.
type rustShell int

const (
	// rustModuleShell opens every owner as an inline module.
	rustModuleShell rustShell = iota
	// rustImplShell opens every owner but the last as an inline module and the last as an inherent impl.
	rustImplShell
	// rustTraitImplShell opens every owner but the last two as an inline module,
	// and the last two as an impl of the last, a trait, for the second-to-last.
	rustTraitImplShell
)

// rustShellOrder returns the shells the maker tries for owner, in order.
// An innermost owner whose first character is a lower-case letter or "_" names a module by Rust's naming convention,
// so the module shell comes first, then the impl shell and the trait-impl shell;
// any other innermost owner names a type, so the impl shell and the trait-impl shell come first, then the module shell.
// The trait-impl shell is tried only for a chain of at least two owners,
// and a head with no owner is parsed in the module shell alone, which opens nothing.
func rustShellOrder(owner []string) []rustShell {
	if len(owner) == 0 {
		return []rustShell{rustModuleShell}
	}
	impls := []rustShell{rustImplShell}
	if len(owner) >= 2 {
		impls = append(impls, rustTraitImplShell)
	}
	first, _ := utf8.DecodeRuneInString(owner[len(owner)-1])
	if first == '_' || unicode.IsLower(first) {
		return append([]rustShell{rustModuleShell}, impls...)
	}
	return append(impls, rustModuleShell)
}

// rustShellName returns an owner component as a shell spells it:
// with its leading identifier raw, so that a reserved word parses.
// A reference keeps its "&" or "&mut " ahead of that identifier.
// A component that is a word Rust cannot spell raw is returned as it is.
func rustShellName(component string) string {
	for _, reference := range []string{"&mut ", "&"} {
		if referent, ok := strings.CutPrefix(component, reference); ok {
			return reference + rustShellName(referent)
		}
	}
	switch component {
	case "crate", "self", "Self", "super":
		return component
	}
	return "r#" + component
}

// rustShellSource builds the source the maker parses a Rust head inside: owner's components opened as shell says.
// The head and then the completion are spliced into the innermost body,
// with the completion ahead of any "//" comment on the head's last line, which follows on a line of its own.
// It returns the head's byte range in src, completion and that trailing comment excluded.
func rustShellSource(owner []string, shell rustShell, head, completion string) (src []byte, headStart, headEnd int) {
	modules := len(owner)
	switch shell {
	case rustImplShell:
		modules--
	case rustTraitImplShell:
		modules -= 2
	}
	var b strings.Builder
	for _, component := range owner[:modules] {
		b.WriteString("mod " + rustShellName(component) + " {\n")
	}
	closers := modules
	switch shell {
	case rustImplShell:
		b.WriteString("impl " + rustShellName(owner[modules]) + " {\n")
		closers++
	case rustTraitImplShell:
		b.WriteString("impl " + rustShellName(owner[modules+1]) + " for " + rustShellName(owner[modules]) + " {\n")
		closers++
	}
	headStart = b.Len()
	cut := rustTrailingCommentStart(head)
	b.WriteString(head[:cut])
	headEnd = b.Len()
	b.WriteString(completion + "\n")
	b.WriteString(head[cut:] + "\n")
	b.WriteString(strings.Repeat("}\n", closers))
	return []byte(b.String()), headStart, headEnd
}

// rustTrailingCommentStart returns the byte offset in head at which a "//" comment on head's last line starts.
// It returns len(head) when the last line has none.
// A "//" inside a string or character literal, or inside a block comment, which nests, does not start a comment;
// a lifetime's quote opens no literal.
func rustTrailingCommentStart(head string) int {
	for i := 0; i < len(head); {
		if end, ok := rustRawStringEnd(head, i); ok {
			i = end
			continue
		}
		switch {
		case head[i] == '"':
			i++
			for i < len(head) && head[i] != '"' {
				if head[i] == '\\' {
					i++
				}
				i++
			}
			i++
		case head[i] == '\'' && strings.HasPrefix(head[i+1:], `\`):
			// The search starts past the escaped character, which may itself be a quote.
			from := min(i+3, len(head))
			closing := strings.IndexByte(head[from:], '\'')
			if closing < 0 {
				return len(head)
			}
			i = from + closing + 1
		case head[i] == '\'':
			_, size := utf8.DecodeRuneInString(head[i+1:])
			if next := i + 1 + size; next < len(head) && head[next] == '\'' {
				i = next + 1
			} else {
				i++
			}
		case strings.HasPrefix(head[i:], "/*"):
			depth := 0
			for i < len(head) {
				if strings.HasPrefix(head[i:], "/*") {
					depth++
					i += 2
				} else if strings.HasPrefix(head[i:], "*/") {
					depth--
					i += 2
					if depth == 0 {
						break
					}
				} else {
					i++
				}
			}
			if depth > 0 {
				return len(head)
			}
		case strings.HasPrefix(head[i:], "//"):
			newline := strings.IndexByte(head[i:], '\n')
			if newline < 0 {
				return i
			}
			i += newline
		default:
			i++
		}
	}
	return len(head)
}

// rustRawStringOpening matches the opening of a raw, raw byte or raw C string, capturing its "#" run.
var rustRawStringOpening = regexp.MustCompile(`^[bc]?r(#*)"`)

// rustRawStringEnd returns the byte offset just past the raw string literal that opens at head[i:].
// ok is false when none opens there, which includes an "r" inside an identifier.
// An unclosed literal ends at len(head).
func rustRawStringEnd(head string, i int) (end int, ok bool) {
	if i > 0 {
		previous, _ := utf8.DecodeLastRuneInString(head[:i])
		if previous == '_' || unicode.IsLetter(previous) || unicode.IsDigit(previous) {
			return 0, false
		}
	}
	opening := rustRawStringOpening.FindStringSubmatch(head[i:])
	if opening == nil {
		return 0, false
	}
	closing := `"` + opening[1]
	body := i + len(opening[0])
	length := strings.Index(head[body:], closing)
	if length < 0 {
		return len(head), true
	}
	return body + length + len(closing), true
}

// nameOwnerHint appends to message that a C# member head needs an owner, when d carries none.
func nameOwnerHint(d Declaration, message string) string {
	if d.Owner != "" {
		return message
	}
	return message + "; a C# member head needs Owner (CLI --owner)"
}

// nameCSharpContainer validates d's unit and owner chain and returns the owner's components.
// Each component must be a C# identifier with an optional arity suffix and no type arguments.
// The last, after at least one other, may be an extension block such as "extension(string)" instead.
// That keeps braces, spaces and type arguments out of the synthesised shells' names.
func nameCSharpContainer(d Declaration) ([]string, error) {
	if _, err := glyph.Parse(glyph.CSharp, d.Unit+"#"); err != nil {
		return nil, fmt.Errorf("unit %q is not a C# unit: %w", d.Unit, err)
	}
	if d.Owner == "" {
		return nil, nil
	}
	components := splitOutsideBrackets(d.Owner)
	for i, component := range components {
		if i > 0 && i == len(components)-1 && strings.HasSuffix(component, ")") {
			parsed, err := glyph.Parse(glyph.CSharp, "global#C."+component+".m")
			if err != nil {
				return nil, fmt.Errorf("owner component %q is not an extension block: %w", component, err)
			}
			if len(parsed.Owner) != 2 || parsed.Owner[1] != component {
				return nil, fmt.Errorf("owner component %q is not an extension block", component)
			}
			continue
		}
		_, suffix, generic := strings.Cut(component, "<")
		if generic && strings.Trim(strings.TrimSuffix(suffix, ">"), ",") != "" {
			return nil, fmt.Errorf("owner component %q carries type arguments; use an arity suffix such as Box<> or Dict<,>", component)
		}
		parsed, err := glyph.Parse(glyph.CSharp, "global#"+component+".m")
		if err != nil || len(parsed.Owner) != 1 || parsed.Owner[0] != component {
			return nil, fmt.Errorf("owner component %q is not a C# identifier with an optional arity suffix", component)
		}
	}
	return components, nil
}

// splitOutsideBrackets splits s on "." outside "<>", "()" and "[]".
func splitOutsideBrackets(s string) []string {
	var parts []string
	depth, start := 0, 0
	for i, r := range s {
		switch r {
		case '<', '(', '[':
			depth++
		case '>', ')', ']':
			depth--
		case '.':
			if depth == 0 {
				parts = append(parts, s[start:i])
				start = i + 1
			}
		}
	}
	return append(parts, s[start:])
}

// outermostSymbol returns the symbol whose span strictly contains every other symbol's span.
// It reports false when no symbol does, which includes two symbols sharing one span.
func outermostSymbol(symbols []Symbol) (Symbol, bool) {
	for i, candidate := range symbols {
		contains := true
		for j, other := range symbols {
			if i == j {
				continue
			}
			inside := candidate.DeclStart <= other.DeclStart && other.DeclEnd <= candidate.DeclEnd
			sameSpan := candidate.DeclStart == other.DeclStart && candidate.DeclEnd == other.DeclEnd
			if !inside || sameSpan {
				contains = false
				break
			}
		}
		if contains {
			return candidate, true
		}
	}
	return Symbol{}, false
}

// checkMintedContainer reports an error when sym's unit is not d's unit.
// It also reports one when sym's owner chain is not owner followed by the explicit-interface qualifier the head itself spells.
func checkMintedContainer(d Declaration, owner []string, sym Symbol) error {
	mismatch := fmt.Errorf("declaration mints %s outside the requested container %s#%s",
		sym.ID, d.Unit, strings.Join(owner, "."))
	if sym.Glyph.Unit != d.Unit || len(sym.Glyph.Owner) < len(owner) {
		return mismatch
	}
	for i, component := range owner {
		if sym.Glyph.Owner[i] != component {
			return mismatch
		}
	}
	if extra := sym.Glyph.Owner[len(owner):]; len(extra) > 0 {
		qualifier := strings.Join(extra, ".") + "."
		// The raw head is checked too.
		// Canonicalising a whole head can drop words after an unbalanced parenthesis in an attribute's string.
		spelled := strings.Contains(d.Decl, qualifier) || strings.Contains(glyph.CanonicalCSharpType(d.Decl), qualifier)
		if sym.Kind == KindType || !spelled {
			return mismatch
		}
	}
	return nil
}

// csharpShellSource builds the source the maker parses a C# head inside:
// a namespace shell from unit (none for "global") and one shell per owner component.
// An extension block component is shelled as that block.
// Any other is shelled as a class, except that the last takes the type keyword innermost.
// The head and then the completion are spliced into the innermost body.
// An arity suffix on an owner component becomes a declared type-parameter list.
// It returns the head's byte range in src, completion excluded.
func csharpShellSource(unit string, owner []string, innermost, head, completion string) (src []byte, headStart, headEnd int) {
	var b strings.Builder
	closers := 0
	if unit != "global" {
		b.WriteString("namespace " + unit + " {\n")
		closers++
	}
	for i, component := range owner {
		declared, receiver, extension := strings.Cut(component, "(")
		name, suffix, generic := strings.Cut(declared, "<")
		switch {
		case extension:
		case i == len(owner)-1:
			b.WriteString(innermost + " ")
		default:
			b.WriteString("class ")
		}
		b.WriteString(name)
		if generic {
			parameters := make([]string, strings.Count(suffix, ",")+1)
			for i := range parameters {
				parameters[i] = fmt.Sprintf("T%d", i+1)
			}
			b.WriteString("<" + strings.Join(parameters, ",") + ">")
		}
		if extension {
			b.WriteString("(" + receiver)
		}
		b.WriteString(" {\n")
		closers++
	}
	headStart = b.Len()
	b.WriteString(head)
	headEnd = b.Len()
	b.WriteString(completion + "\n")
	b.WriteString(strings.Repeat("}\n", closers))
	return []byte(b.String()), headStart, headEnd
}
