// typescript_test.go covers the TypeScript alphabet.
// It holds the accept table (typeScriptAccept), the reject table (typeScriptReject),
// and the check that Self builds the self forms the accept table spells.

package glyph

import (
	"errors"
	"reflect"
	"testing"
)

// typeScriptAccept is the TypeScript alphabet's accept table.
// Every row is driven by TestParse_TypeScriptAccept and by string_test.go's round-trip tests.
var typeScriptAccept = []acceptCase{
	{
		name: "class method", input: "src/app/cart.ts#Cart.add", section: "3",
		want: Glyph{Lang: TypeScript, Unit: "src/app/cart.ts", Owner: []string{"Cart"}, Name: "add"},
	},
	{
		name: "tsx component", input: "src/ui/Button.tsx#Button", section: "3",
		want: Glyph{Lang: TypeScript, Unit: "src/ui/Button.tsx", Name: "Button"},
	},
	{
		name: "declaration file", input: "types/env.d.ts#Env", section: "3",
		want: Glyph{Lang: TypeScript, Unit: "types/env.d.ts", Name: "Env"},
	},
	{
		name: "ES module extension", input: "lib/a.mts#run", section: "2",
		want: Glyph{Lang: TypeScript, Unit: "lib/a.mts", Name: "run"},
	},
	{
		name: "CommonJS extension", input: "lib/b.cts#run", section: "2",
		want: Glyph{Lang: TypeScript, Unit: "lib/b.cts", Name: "run"},
	},
	{
		name: "bracketed route segment", input: "app/blog/[slug]/page.tsx#Page", section: "2",
		want: Glyph{Lang: TypeScript, Unit: "app/blog/[slug]/page.tsx", Name: "Page"},
	},
	{
		name: "route group and slot segments", input: "app/(shop)/@modal/page.tsx#", section: "2",
		want: Glyph{Lang: TypeScript, Unit: "app/(shop)/@modal/page.tsx"},
	},
	{
		name: "dollar identifier", input: "src/a.ts#$store", section: "3",
		want: Glyph{Lang: TypeScript, Unit: "src/a.ts", Name: "$store"},
	},
	{
		name: "reserved word member", input: "src/a.ts#Store.delete", section: "3",
		want: Glyph{Lang: TypeScript, Unit: "src/a.ts", Owner: []string{"Store"}, Name: "delete"},
	},
	{
		name: "namespace chain", input: "src/shapes.ts#Shapes.Circle.area", section: "3",
		want: Glyph{Lang: TypeScript, Unit: "src/shapes.ts", Owner: []string{"Shapes", "Circle"}, Name: "area"},
	},
	{
		name: "root-level file", input: "cart.ts#Cart", section: "5",
		want: Glyph{Lang: TypeScript, Unit: "cart.ts", Name: "Cart"},
	},
	{
		name: "file self glyph", input: "src/app/cart.ts#", section: "2",
		want: Glyph{Lang: TypeScript, Unit: "src/app/cart.ts"},
	},
}

// TestParse_TypeScriptAccept drives typeScriptAccept, asserting each whole Glyph with reflect.DeepEqual.
// It also asserts that Self builds the same Glyph for every self-form row and prints it as the row's input,
// and that UnitPath answers the unit as the file's path.
func TestParse_TypeScriptAccept(t *testing.T) {
	t.Parallel()
	for _, tt := range typeScriptAccept {
		t.Run(tt.name+"/"+tt.section, func(t *testing.T) {
			t.Parallel()
			got, err := Parse(TypeScript, tt.input)
			if err != nil {
				t.Fatalf("Parse(TypeScript, %q) error = %v; want nil", tt.input, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Parse(TypeScript, %q) = %+v; want %+v", tt.input, got, tt.want)
			}
			if path, ok := got.UnitPath(); path != tt.want.Unit || !ok {
				t.Errorf("Parse(TypeScript, %q).UnitPath() = (%q, %t); want (%q, true)", tt.input, path, ok, tt.want.Unit)
			}
			if tt.want.Name != "" {
				return
			}
			self, err := Self(TypeScript, tt.want.Unit)
			if err != nil {
				t.Fatalf("Self(TypeScript, %q) error = %v; want nil", tt.want.Unit, err)
			}
			if !reflect.DeepEqual(self, tt.want) {
				t.Errorf("Self(TypeScript, %q) = %+v; want %+v", tt.want.Unit, self, tt.want)
			}
			if printed := self.String(); printed != tt.input {
				t.Errorf("Self(TypeScript, %q).String() = %q; want %q", tt.want.Unit, printed, tt.input)
			}
		})
	}
}

// typeScriptReject is the TypeScript alphabet's reject table.
var typeScriptReject = []rejectCase{
	{name: "empty unit", lang: TypeScript, input: "#Cart",
		reason: ReasonUnitEmpty, detail: ""},
	{name: "unit with no TypeScript extension", lang: TypeScript, input: "src/app/cart#Cart",
		reason: ReasonUnitExtension, detail: "cart"},
	{name: "unit with a JavaScript extension", lang: TypeScript, input: "src/app/cart.js#Cart",
		reason: ReasonUnitExtension, detail: "cart.js"},
	{name: "unit naming a directory", lang: TypeScript, input: "src/app.ts/#",
		reason: ReasonUnitEmptySegment, detail: ""},
	{name: "space in a unit segment", lang: TypeScript, input: "src/my app/cart.ts#Cart",
		reason: ReasonUnitBadRune, detail: `' '`},
	{name: "backslash in the unit", lang: TypeScript, input: `src\cart.ts#Cart`,
		reason: ReasonUnitBadRune, detail: `'\\'`},
	{name: "dot segment in the unit", lang: TypeScript, input: "src/../cart.ts#Cart",
		reason: ReasonUnitDotSegment, detail: ".."},
	{name: "parameter list", lang: TypeScript, input: "src/cart.ts#Cart.add(item)",
		reason: ReasonMemberParens, detail: `'('`},
	{name: "empty member component", lang: TypeScript, input: "src/cart.ts#Cart..add",
		reason: ReasonMemberEmptyComponent, detail: ""},
	{name: "space in member", lang: TypeScript, input: "src/cart.ts#Cart.a dd",
		reason: ReasonMemberBadRune, detail: `' '`},
	{name: "member starts with a digit", lang: TypeScript, input: "src/cart.ts#Cart.1x",
		reason: ReasonMemberNotIdentifier, detail: "1x"},
	{name: "member with a hyphen", lang: TypeScript, input: "src/cart.ts#my-name",
		reason: ReasonMemberNotIdentifier, detail: "my-name"},
	{name: "string failing both halves reports the unit", lang: TypeScript, input: "src/cart#a(b)",
		reason: ReasonUnitExtension, detail: "cart"},
}

// TestParse_TypeScriptReject drives typeScriptReject, asserting each row's Reason, Detail and Lang via errors.As,
// and that the returned Glyph is always the zero value.
func TestParse_TypeScriptReject(t *testing.T) {
	t.Parallel()
	for _, tt := range typeScriptReject {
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
			if pe.Lang != TypeScript {
				t.Errorf("Parse(%v, %q) Lang = %v; want %v", tt.lang, tt.input, pe.Lang, TypeScript)
			}
			if !reflect.DeepEqual(got, Glyph{}) {
				t.Errorf("Parse(%v, %q) Glyph = %+v; want zero value", tt.lang, tt.input, got)
			}
		})
	}
}
