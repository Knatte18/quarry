// treesitter.go is the parsing backend for the engine package: grammar loading, parser
// construction, and nothing else. It is the only place in the tree that constructs a *ts.Parser or
// a *ts.Tree — every other package that needs a parse tree goes through WithTree.

// Package treesitter wraps the tree-sitter C bindings behind a single parse-and-release seam,
// WithTree. It resolves a canonical language name to its compiled grammar, builds the parser and
// tree, hands the caller the parsed root node, and releases both underlying C allocations before
// returning — on the success route, the route where the caller's callback errors, and the route
// where the parse is merely partial (HasError()) alike. Callers must never retain the *ts.Node
// WithTree hands them past their own callback's return: the node is invalidated the moment
// WithTree closes the tree that owns it.
package treesitter

import (
	"fmt"
	"sort"

	ts "github.com/tree-sitter/go-tree-sitter"
	tscsharp "github.com/tree-sitter/tree-sitter-c-sharp/bindings/go"
	tsgo "github.com/tree-sitter/tree-sitter-go/bindings/go"
	tspython "github.com/tree-sitter/tree-sitter-python/bindings/go"
	tsrust "github.com/tree-sitter/tree-sitter-rust/bindings/go"
	tstypescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"

	// Blank-imported so cgoguard is a build-graph dependency of every package that links
	// tree-sitter: this makes the CGO_ENABLED=0 guard fire before this package's own cgo imports
	// would otherwise hit the raw linker error.
	_ "github.com/Knatte18/quarry/internal/cgoguard"
)

// grammars maps each grammar name this package wires to the unsafe.Pointer its grammar module
// exports. A grammar name is a canonical language name, or for a language parsed by more than one
// grammar, the name of its extra grammar: TypeScript's "tsx" reads the JSX a .tsx file holds.
// NewLanguage is called lazily, once per WithTree call, rather than once at package init.
var grammars = map[string]func() *ts.Language{
	"go":         func() *ts.Language { return ts.NewLanguage(tsgo.Language()) },
	"csharp":     func() *ts.Language { return ts.NewLanguage(tscsharp.Language()) },
	"python":     func() *ts.Language { return ts.NewLanguage(tspython.Language()) },
	"typescript": func() *ts.Language { return ts.NewLanguage(tstypescript.LanguageTypescript()) },
	"tsx":        func() *ts.Language { return ts.NewLanguage(tstypescript.LanguageTSX()) },
	"rust":       func() *ts.Language { return ts.NewLanguage(tsrust.Language()) },
}

// onRelease is an unexported test seam: nil in production, and invoked from WithTree after both
// the parser's and the tree's Close calls have run. It exists solely so a test can observe that
// both C allocations were released on every route; production code must never assign it.
var onRelease func()

// Supported reports whether a grammar is wired under the name lang.
func Supported(lang string) bool {
	_, ok := grammars[lang]
	return ok
}

// Languages returns the sorted grammar names this package has a wired grammar for.
func Languages() []string {
	names := make([]string, 0, len(grammars))
	for name := range grammars {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// WithTree parses src with the grammar named lang and calls fn with the resulting tree's root node
// and whether the parse was partial (tree.RootNode().HasError()).
//
// WithTree owns the whole parse lifecycle: it resolves the grammar, constructs a *ts.Parser,
// releases it with a deferred Close, sets the language, parses src, constructs the resulting
// *ts.Tree, and releases it with a deferred Close. Both defers are registered immediately after
// their allocation succeeds, so both C allocations are released on every route out of this
// function — fn returning nil, fn returning an error, and a partial parse alike. fn's error is
// returned unchanged.
//
// fn must never retain root beyond its own return: root is invalidated the moment WithTree closes
// the tree that owns it.
//
// The grammar named "go" takes only a type as the operand of the builtin new.
// It therefore parses a copy of src in which each call of new is renamed to an ordinary call of the same length.
// A call whose operand is a type only new's own rule parses, such as `[]int` or `*map[string]int`, keeps new.
// Every byte offset in the tree still matches src, so fn reads all text from src.
//
// The grammar named "csharp" knows no declaration of a compound assignment operator, such as `operator +=`.
// It parses a copy of src in which a space replaces the "=" of each, so the tree holds the operator without it.
// It knows no extension block either, so in that copy a class declaration of the same length opens each:
// its class keyword starts where the source holds the word extension.
// The class has no parameter list when the block's receiver has no name.
//
// The grammar named "rust" gives a macro call's arguments as unparsed tokens.
// It therefore parses a copy of a src that holds a thread_local! call at the top of the file or of an inline module body.
// In the copy, the call's statics are items beside the call's neighbours.
// A let declaration stands where the call's path is, and a ";" where each of its delimiters is.
// A last static written without a ";" therefore ends at the closing delimiter.
//
// The rules below apply only when src does not parse whole.
// fn then gets the tree of a copy whose offsets still match src.
//
// The grammar named "csharp" cannot parse an assignment to a null-conditional access, such as `p?.T = 1`.
// In the copy, a space replaces each "?" of the assignment's target.
//
// The grammars named "typescript" and "tsx" take the keyword accessor after another modifier for the field's name.
// In the copy, spaces replace the keyword.
//
// The grammar named "csharp" also cannot parse a preprocessor block that splits a declaration or a statement.
// In the copy, spaces replace such a block's directives and every branch but the first.
// A block between whole enum members loses its directives alone, as does one of whole members after an attribute list.
// One whose branches each hold a single enum member with no comma stays as it is.
// Spaces replace a directive on a last line without a line break too.
// The parse then also counts as partial when a branch left out may declare something the first does not.
//
// An unknown lang returns a plain, unwrapped error naming lang and the wired set.
func WithTree(lang string, src []byte, fn func(root *ts.Node, partial bool) error) error {
	newLanguage, ok := grammars[lang]
	if !ok {
		return fmt.Errorf("treesitter: no grammar wired for language %q; wired languages: %v", lang, Languages())
	}

	// Registered before either Close defer below, so it runs last — LIFO defer ordering is what
	// guarantees onRelease observes both allocations already released, on every route out of this
	// function.
	defer func() {
		if onRelease != nil {
			onRelease()
		}
	}()

	parser := ts.NewParser()
	defer parser.Close()

	if err := parser.SetLanguage(newLanguage()); err != nil {
		return fmt.Errorf("treesitter: set language %q: %w", lang, err)
	}

	parsed := src
	switch lang {
	case "go":
		parsed = rewriteGoNewCalls(src)
	case "csharp":
		parsed = rewriteCSharpExtensions(rewriteCSharpCompoundOperators(src))
	}
	tree := parser.Parse(parsed, nil)
	if tree == nil {
		// Parse can return nil on a genuine parser failure; report it rather than let the caller
		// dereference a nil *ts.Tree.
		return fmt.Errorf("treesitter: parse produced no tree for language %q", lang)
	}
	defer tree.Close()

	root := tree.RootNode()
	lost := false
	for _, repair := range repairs[lang] {
		if !root.HasError() && !repair.wholeToo {
			continue
		}
		rewritten, loses := repair.rewrite(root, parsed)
		if rewritten == nil {
			continue
		}
		rewrittenTree := parser.Parse(rewritten, nil)
		if rewrittenTree == nil {
			return fmt.Errorf("treesitter: parse produced no tree for language %q", lang)
		}
		defer rewrittenTree.Close()
		parsed, root, lost = rewritten, rewrittenTree.RootNode(), loses
	}
	return fn(root, lost || root.HasError())
}

// repair removes from a source some syntax its grammar cannot read.
type repair struct {
	// rewrite returns a copy of src, of the same length, without that syntax, and nil when src holds none.
	// root is the root of src's parse.
	// lost reports that a declaration of src may be missing from the copy.
	rewrite func(root *ts.Node, src []byte) (rewritten []byte, lost bool)
	// wholeToo is set when the grammar passes over the syntax without a parse error,
	// so the repair is tried on a source that parses whole too.
	wholeToo bool
}

// repairs holds, per grammar name, the repairs tried in turn on a source.
var repairs = map[string][]repair{
	"csharp": {
		{rewrite: func(_ *ts.Node, src []byte) ([]byte, bool) { return rewriteCSharpNullAssignments(src), false }},
		{rewrite: func(_ *ts.Node, src []byte) ([]byte, bool) { return rewriteCSharpDirectives(src) }},
	},
	"typescript": {{rewrite: repairTypeScriptAccessors}},
	"tsx":        {{rewrite: repairTypeScriptAccessors}},
	"rust": {{
		rewrite:  func(root *ts.Node, src []byte) ([]byte, bool) { return rewriteRustThreadLocals(root, src), false },
		wholeToo: true,
	}},
}

// repairTypeScriptAccessors is the repair that blanks the accessor keywords the TypeScript grammars take for a name.
func repairTypeScriptAccessors(root *ts.Node, src []byte) ([]byte, bool) {
	return rewriteTypeScriptAccessors(root, src), false
}
