// rust_test.go covers the Rust alphabet.
// It holds the accept table (rustAccept), the reject table (rustReject),
// and the check that Self builds the self forms the accept table spells.

package glyph

import (
	"errors"
	"reflect"
	"testing"
)

// rustAccept is the Rust alphabet's accept table.
// Every row is driven by TestParse_RustAccept and by string_test.go's round-trip tests.
var rustAccept = []acceptCase{
	{
		name: "file self glyph", input: "src/parser/lexer.rs#",
		want: Glyph{Lang: Rust, Unit: "src/parser/lexer.rs"},
	},
	{
		name: "mod.rs is a unit of its own", input: "src/parser/mod.rs#",
		want: Glyph{Lang: Rust, Unit: "src/parser/mod.rs"},
	},
	{
		name: "root-level file", input: "lib.rs#run",
		want: Glyph{Lang: Rust, Unit: "lib.rs", Name: "run"},
	},
	{
		name: "inline module owner", input: "src/lib.rs#x.Parser.parse",
		want: Glyph{Lang: Rust, Unit: "src/lib.rs", Owner: []string{"x", "Parser"}, Name: "parse"},
	},
	{
		name: "impl self type owner", input: "src/a.rs#Ring.push",
		want: Glyph{Lang: Rust, Unit: "src/a.rs", Owner: []string{"Ring"}, Name: "push"},
	},
	{
		name: "trait qualifier", input: "src/a.rs#Token.Display.fmt",
		want: Glyph{Lang: Rust, Unit: "src/a.rs", Owner: []string{"Token", "Display"}, Name: "fmt"},
	},
	{
		name: "trait qualifier with a path argument", input: "src/a.rs#Error.From<io::Error>.from",
		want: Glyph{Lang: Rust, Unit: "src/a.rs", Owner: []string{"Error", "From<io::Error>"}, Name: "from"},
	},
	{
		name: "trait qualifier with a bare argument", input: "src/a.rs#Error.From<ParseIntError>.from",
		want: Glyph{Lang: Rust, Unit: "src/a.rs", Owner: []string{"Error", "From<ParseIntError>"}, Name: "from"},
	},
	{
		name: "trait qualifier holding an arrow", input: "src/a.rs#Handler.From<Box<dyn Fn(u8)->u8>>.from",
		want: Glyph{Lang: Rust, Unit: "src/a.rs", Owner: []string{"Handler", "From<Box<dyn Fn(u8)->u8>>"}, Name: "from"},
	},
	{
		name: "trait qualifier with an associated type binding", input: "src/a.rs#Buf.From<Box<dyn Iterator<Item=u8>>>.from",
		want: Glyph{Lang: Rust, Unit: "src/a.rs", Owner: []string{"Buf", "From<Box<dyn Iterator<Item=u8>>>"}, Name: "from"},
	},
	{
		name: "trait qualifier with a function pointer", input: "src/a.rs#Cb.From<fn(&u8)>.from",
		want: Glyph{Lang: Rust, Unit: "src/a.rs", Owner: []string{"Cb", "From<fn(&u8)>"}, Name: "from"},
	},
	{
		name: "char literal dot does not split", input: "src/a.rs#Buf.Tr<'.'>.f",
		want: Glyph{Lang: Rust, Unit: "src/a.rs", Owner: []string{"Buf", "Tr<'.'>"}, Name: "f"},
	},
	{
		name: "braced const argument", input: "src/a.rs#Buf.Tr<{N.min(1)}>.f",
		want: Glyph{Lang: Rust, Unit: "src/a.rs", Owner: []string{"Buf", "Tr<{N.min(1)}>"}, Name: "f"},
	},
	{
		name: "self type with a concrete argument", input: "src/a.rs#Slot<u8>.empty",
		want: Glyph{Lang: Rust, Unit: "src/a.rs", Owner: []string{"Slot<u8>"}, Name: "empty"},
	},
	{
		name: "self type with mixed arguments in a module", input: "src/a.rs#x.Pair<T,u8>.swap",
		want: Glyph{Lang: Rust, Unit: "src/a.rs", Owner: []string{"x", "Pair<T,u8>"}, Name: "swap"},
	},
	{
		name: "self type and trait qualifier with arguments", input: "src/a.rs#x.Slot<u8>.From<io::Error>.from",
		want: Glyph{Lang: Rust, Unit: "src/a.rs", Owner: []string{"x", "Slot<u8>", "From<io::Error>"}, Name: "from"},
	},
	{
		name: "reference self type", input: "src/a.rs#&Token.Display.fmt",
		want: Glyph{Lang: Rust, Unit: "src/a.rs", Owner: []string{"&Token", "Display"}, Name: "fmt"},
	},
	{
		name: "mutable reference self type with an argument", input: "src/a.rs#x.&mut Slot<u8>.Display.fmt",
		want: Glyph{Lang: Rust, Unit: "src/a.rs", Owner: []string{"x", "&mut Slot<u8>", "Display"}, Name: "fmt"},
	},
	{
		name: "trait body owner", input: "src/a.rs#Visitor.visit",
		want: Glyph{Lang: Rust, Unit: "src/a.rs", Owner: []string{"Visitor"}, Name: "visit"},
	},
	{
		name: "blanket impl owner", input: "src/a.rs#T.Tr.method",
		want: Glyph{Lang: Rust, Unit: "src/a.rs", Owner: []string{"T", "Tr"}, Name: "method"},
	},
	{
		name: "macro", input: "src/a.rs#vec_of!",
		want: Glyph{Lang: Rust, Unit: "src/a.rs", Name: "vec_of!"},
	},
	{
		name: "macro in an inline module", input: "src/lib.rs#x.helper!",
		want: Glyph{Lang: Rust, Unit: "src/lib.rs", Owner: []string{"x"}, Name: "helper!"},
	},
	{
		name: "reserved word in its bare spelling", input: "src/a.rs#Lexer.type",
		want: Glyph{Lang: Rust, Unit: "src/a.rs", Owner: []string{"Lexer"}, Name: "type"},
	},
	{
		name: "underscore-led identifier", input: "src/a.rs#_private",
		want: Glyph{Lang: Rust, Unit: "src/a.rs", Name: "_private"},
	},
	{
		name: "Unicode identifier", input: "src/a.rs#Größe",
		want: Glyph{Lang: Rust, Unit: "src/a.rs", Name: "Größe"},
	},
}

// TestParse_RustAccept drives rustAccept, asserting each whole Glyph with reflect.DeepEqual.
// It also asserts that Self builds the same Glyph for every self-form row and prints it as the row's input,
// and that UnitPath answers the unit as the file's path.
func TestParse_RustAccept(t *testing.T) {
	t.Parallel()
	for _, tt := range rustAccept {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := Parse(Rust, tt.input)
			if err != nil {
				t.Fatalf("Parse(Rust, %q) error = %v; want nil", tt.input, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Parse(Rust, %q) = %+v; want %+v", tt.input, got, tt.want)
			}
			if path, ok := got.UnitPath(); path != tt.want.Unit || !ok {
				t.Errorf("Parse(Rust, %q).UnitPath() = (%q, %t); want (%q, true)", tt.input, path, ok, tt.want.Unit)
			}
			if tt.want.Name != "" {
				return
			}
			self, err := Self(Rust, tt.want.Unit)
			if err != nil {
				t.Fatalf("Self(Rust, %q) error = %v; want nil", tt.want.Unit, err)
			}
			if !reflect.DeepEqual(self, tt.want) {
				t.Errorf("Self(Rust, %q) = %+v; want %+v", tt.want.Unit, self, tt.want)
			}
			if printed := self.String(); printed != tt.input {
				t.Errorf("Self(Rust, %q).String() = %q; want %q", tt.want.Unit, printed, tt.input)
			}
		})
	}
}

// rustReject is the Rust alphabet's reject table.
var rustReject = []rejectCase{
	{name: "empty unit", lang: Rust, input: "#Token",
		reason: ReasonUnitEmpty, detail: ""},
	{name: "unit with no extension", lang: Rust, input: "src/lexer#Token",
		reason: ReasonUnitExtension, detail: "lexer"},
	{name: "unit with an upper-case extension", lang: Rust, input: "src/lexer.RS#Token",
		reason: ReasonUnitExtension, detail: "lexer.RS"},
	{name: "dot segment in the unit", lang: Rust, input: "src/../a.rs#x",
		reason: ReasonUnitDotSegment, detail: ".."},
	{name: "raw identifier", lang: Rust, input: "src/a.rs#Lexer.r#type",
		reason: ReasonRawIdentifier, detail: "type"},
	{name: "raw identifier in a qualifier argument", lang: Rust, input: "src/a.rs#Foo.From<r#Bar>.from",
		reason: ReasonRawIdentifier, detail: "From<Bar>"},
	{name: "qualifier with a lifetime", lang: Rust, input: "src/a.rs#Error.From<&'a str>.from",
		reason: ReasonNonCanonicalType, detail: "From<&str>"},
	{name: "qualifier with a tab and a newline", lang: Rust, input: "src/a.rs#Error.From<\tu8\n>.from",
		reason: ReasonNonCanonicalType, detail: "From<u8>"},
	{name: "qualifier with spaces around its arrow", lang: Rust, input: "src/a.rs#Cb.From<fn() -> u8>.from",
		reason: ReasonNonCanonicalType, detail: "From<fn()->u8>"},
	{name: "self type with a space before its arguments", lang: Rust, input: "src/a.rs#Ring <u8>.push",
		reason: ReasonNonCanonicalType, detail: "Ring<u8>"},
	{name: "generic arguments before the self type", lang: Rust, input: "src/a.rs#Foo.Tr<u8>.a.Bar.baz",
		reason: ReasonMemberTypeParams, detail: "Tr"},
	{name: "reference with a lifetime", lang: Rust, input: "src/a.rs#&'a mut Token.Display.fmt",
		reason: ReasonNonCanonicalType, detail: "&mut Token"},
	{name: "reference with no trait qualifier", lang: Rust, input: "src/a.rs#&Token.fmt",
		reason: ReasonMemberNotIdentifier, detail: "&Token"},
	{name: "reference to a reference", lang: Rust, input: "src/a.rs#&&Token.Display.fmt",
		reason: ReasonMemberNotIdentifier, detail: "&&Token"},
	{name: "reference to a slice", lang: Rust, input: "src/a.rs#&[u8].Display.fmt",
		reason: ReasonMemberNotIdentifier, detail: "&[u8]"},
	{name: "name with generic arguments", lang: Rust, input: "src/a.rs#Foo.bar<T>",
		reason: ReasonMemberTypeParams, detail: "bar"},
	{name: "qualifier list never closes", lang: Rust, input: "src/a.rs#Foo.Tr<u8.from",
		reason: ReasonUnbalancedBrackets, detail: "Foo.Tr<u8.from"},
	{name: "qualifier brackets close out of order", lang: Rust, input: "src/a.rs#Foo.Tr<u8)>.from",
		reason: ReasonUnbalancedBrackets, detail: "Foo.Tr<u8)>.from"},
	{name: "text after the qualifier list", lang: Rust, input: "src/a.rs#Foo.From<u8>x.from",
		reason: ReasonMemberNotIdentifier, detail: "From<u8>x"},
	{name: "qualifier base not an identifier", lang: Rust, input: "src/a.rs#Foo.Fr-om<u8>.from",
		reason: ReasonMemberNotIdentifier, detail: "Fr-om"},
	{name: "control rune in a qualifier", lang: Rust, input: "src/a.rs#Foo.Tr<u8\x01>.from",
		reason: ReasonMemberBadRune, detail: `'\x01'`},
	{name: "tab in a qualifier's char literal", lang: Rust, input: "src/a.rs#Foo.Tr<'\t'>.from",
		reason: ReasonMemberBadRune, detail: `'\t'`},
	{name: "underscore alone", lang: Rust, input: "src/a.rs#_",
		reason: ReasonMemberNotIdentifier, detail: "_"},
	{name: "macro mark on an owner", lang: Rust, input: "src/a.rs#x!.helper",
		reason: ReasonMemberNotIdentifier, detail: "x!"},
	{name: "two macro marks", lang: Rust, input: "src/a.rs#vec!!",
		reason: ReasonMemberNotIdentifier, detail: "vec!!"},
	{name: "member starts with a digit", lang: Rust, input: "src/a.rs#Foo.1x",
		reason: ReasonMemberNotIdentifier, detail: "1x"},
	{name: "empty member component", lang: Rust, input: "src/a.rs#Foo..bar",
		reason: ReasonMemberEmptyComponent, detail: ""},
	{name: "parameter list", lang: Rust, input: "src/a.rs#run()",
		reason: ReasonMemberParens, detail: `'('`},
	{name: "space in member", lang: Rust, input: "src/a.rs#a b",
		reason: ReasonMemberBadRune, detail: `' '`},
	{name: "string failing both halves reports the unit", lang: Rust, input: "src/a#a()",
		reason: ReasonUnitExtension, detail: "a"},
}

// TestParse_RustReject drives rustReject, asserting each row's Reason, Detail and Lang via errors.As,
// and that the returned Glyph is always the zero value.
func TestParse_RustReject(t *testing.T) {
	t.Parallel()
	for _, tt := range rustReject {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := Parse(tt.lang, tt.input)

			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("Parse(%v, %q) error = %v; want *ParseError", tt.lang, tt.input, err)
			}
			if pe.Reason != tt.reason {
				t.Errorf("Parse(%v, %q) Reason = %v; want %v", tt.lang, tt.input, pe.Reason, tt.reason)
			}
			if pe.Detail != tt.detail {
				t.Errorf("Parse(%v, %q) Detail = %q; want %q", tt.lang, tt.input, pe.Detail, tt.detail)
			}
			if pe.Lang != Rust {
				t.Errorf("Parse(%v, %q) Lang = %v; want %v", tt.lang, tt.input, pe.Lang, Rust)
			}
			if !reflect.DeepEqual(got, Glyph{}) {
				t.Errorf("Parse(%v, %q) Glyph = %+v; want zero value", tt.lang, tt.input, got)
			}
		})
	}
}
