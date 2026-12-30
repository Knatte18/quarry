// glyph.go declares Language, Glyph, and the total String printer that turns a Glyph back into its
// canonical string form.

package glyph

import "strings"

// Language is the closed set of languages a Glyph can name a symbol in. The zero value is
// deliberately not a valid language, so a forgotten argument is an error at the first call rather
// than a silent Go.
type Language string

// Go is the Language of the Go alphabet: units are package directories and members are at most a type and a name.
const Go Language = "go"

// CSharp is the Language of the C# alphabet: units are namespaces, and members carry owner chains, arity suffixes and parameter lists.
const CSharp Language = "csharp"

// Python is the Language of the Python alphabet: units are dotted modules.
// Its members are dotted owner chains and never carry a parameter list.
const Python Language = "python"

// TypeScript is the Language of the TypeScript alphabet: units are repository-relative file paths with their extension.
// Its members are dotted owner chains and never carry a parameter list.
const TypeScript Language = "typescript"

// Rust is the Language of the Rust alphabet: units are repository-relative file paths ending in ".rs".
// Its members are dotted owner chains.
// In one, an impl's self type and its trait qualifier may each carry generic arguments,
// and the self type of a trait impl may be a reference such as "&Token".
// A macro's name ends in "!", and a member never carries a parameter list.
const Rust Language = "rust"

// Glyph is the parsed form of a glyph string: a symbol's unit and member, split into their
// components. A Glyph built by hand rather than by Parse or Self is the builder's responsibility —
// Self is the one constructor this package exports, there is no Validate method, and String does
// not check the value it is given.
type Glyph struct {
	// Lang is the language whose alphabet this Glyph's Unit and member were parsed against.
	Lang Language
	// Unit is the unit half of the glyph: the Go package directory, the Python module, the C#
	// namespace, or the TypeScript or Rust file, per docs/glyph.md §2.
	Unit string
	// Owner is the enclosing chain, outermost first, and is nil for a package-level or module-level name.
	// A Rust self type or trait qualifier with its generic arguments is one component.
	// So is a Rust reference such as "&mut Token".
	// So is a C# extension block with its receiver type.
	Owner []string
	// Name is the symbol's own name.
	Name string
	// Params is nil for Go, Python, TypeScript and Rust always, and for a C# member written without a parameter list.
	// Its nil-versus-non-nil state, not its length, is what decides whether String prints parentheses.
	// A non-nil empty slice prints "()".
	Params []string
}

// IsSelf reports whether g is the self form: a glyph naming its unit's whole directory or file
// rather than a member within it. All three of Owner, Name and Params are tested, not merely Owner
// and Name, because String prints "()" for a non-nil empty Params: its nil-versus-non-nil state,
// not its length, decides the parentheses, so a hand-built Glyph{Unit: "a", Params: []string{}}
// would report true here while printing "a#()", breaking the property that removing the trailing
// "#" yields the plain path.
func (g Glyph) IsSelf() bool {
	return len(g.Owner) == 0 && g.Name == "" && g.Params == nil
}

// String is a total pure printer: it never returns an error, never panics, and never validates. It
// prints Unit, "#", the Owner chain and Name joined by ".", and Params in parentheses when Params
// is non-nil — including when Params is a non-nil empty slice, which prints "()".
// A C# indexer, whose Name is "this", prints its Params in square brackets instead.
func (g Glyph) String() string {
	// Build parts with a fresh allocation rather than append(g.Owner, g.Name): the latter can write
	// into the caller's backing array and corrupt a Glyph the caller still holds.
	parts := make([]string, 0, len(g.Owner)+1)
	parts = append(parts, g.Owner...)
	parts = append(parts, g.Name)

	params := ""
	if g.Params != nil {
		open, closer := "(", ")"
		if g.Lang == CSharp && g.Name == "this" {
			open, closer = "[", "]"
		}
		params = open + strings.Join(g.Params, ",") + closer
	}

	return g.Unit + "#" + strings.Join(parts, ".") + params
}
