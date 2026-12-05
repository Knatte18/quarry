// python_test.go covers the Python alphabet.
// It holds the accept table (pythonAccept), the reject table (pythonReject),
// and the check that Self builds the self forms the accept table spells.

package glyph

import (
	"errors"
	"reflect"
	"testing"
)

// pythonAccept is the Python alphabet's accept table.
// Every row is driven by TestParse_PythonAccept and by string_test.go's round-trip tests.
var pythonAccept = []acceptCase{
	{
		name: "module function", input: "loomyard.engine.layout#render", section: "3",
		want: Glyph{Lang: Python, Unit: "loomyard.engine.layout", Name: "render"},
	},
	{
		name: "method", input: "loomyard.engine.layout#Beta.handle", section: "3",
		want: Glyph{Lang: Python, Unit: "loomyard.engine.layout", Owner: []string{"Beta"}, Name: "handle"},
	},
	{
		name: "method on a nested class", input: "loomyard.engine.layout#Beta.Inner.handle", section: "1",
		want: Glyph{Lang: Python, Unit: "loomyard.engine.layout", Owner: []string{"Beta", "Inner"}, Name: "handle"},
	},
	{
		name: "def nested in a def", input: "tools#build.step", section: "3",
		want: Glyph{Lang: Python, Unit: "tools", Owner: []string{"build"}, Name: "step"},
	},
	{
		name: "soft keywords are identifiers", input: "match.case#type._", section: "3",
		want: Glyph{Lang: Python, Unit: "match.case", Owner: []string{"type"}, Name: "_"},
	},
	{
		name: "dunder name", input: "pkg#Widget.__init__", section: "3",
		want: Glyph{Lang: Python, Unit: "pkg", Owner: []string{"Widget"}, Name: "__init__"},
	},
	{
		name: "package self glyph", input: "a.b#", section: "2",
		want: Glyph{Lang: Python, Unit: "a.b"},
	},
}

// TestParse_PythonAccept drives pythonAccept, asserting each whole Glyph with reflect.DeepEqual.
// It also asserts that Self builds the same Glyph for every self-form row and prints it as the row's input.
func TestParse_PythonAccept(t *testing.T) {
	t.Parallel()
	for _, tt := range pythonAccept {
		t.Run(tt.name+"/"+tt.section, func(t *testing.T) {
			t.Parallel()
			got, err := Parse(Python, tt.input)
			if err != nil {
				t.Fatalf("Parse(Python, %q) error = %v; want nil", tt.input, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Parse(Python, %q) = %+v; want %+v", tt.input, got, tt.want)
			}
			if tt.want.Name != "" {
				return
			}
			self, err := Self(Python, tt.want.Unit)
			if err != nil {
				t.Fatalf("Self(Python, %q) error = %v; want nil", tt.want.Unit, err)
			}
			if !reflect.DeepEqual(self, tt.want) {
				t.Errorf("Self(Python, %q) = %+v; want %+v", tt.want.Unit, self, tt.want)
			}
			if printed := self.String(); printed != tt.input {
				t.Errorf("Self(Python, %q).String() = %q; want %q", tt.want.Unit, printed, tt.input)
			}
		})
	}
}

// pythonReject is the Python alphabet's reject table.
var pythonReject = []rejectCase{
	{name: "empty unit", lang: Python, input: "#render",
		reason: ReasonUnitEmpty, detail: ""},
	{name: "slash in unit", lang: Python, input: "loomyard/engine#render",
		reason: ReasonUnitBadRune, detail: `'/'`},
	{name: "file path as unit", lang: Python, input: "loomyard/engine/layout.py#",
		reason: ReasonUnitBadRune, detail: `'/'`},
	{name: "empty unit segment", lang: Python, input: "a..b#f",
		reason: ReasonUnitEmptySegment, detail: ""},
	{name: "hard keyword unit segment", lang: Python, input: "a.import#f",
		reason: ReasonUnitNotIdentifier, detail: "import"},
	{name: "unit segment starts with a digit", lang: Python, input: "a.1b#f",
		reason: ReasonUnitNotIdentifier, detail: "1b"},
	{name: "parameter list", lang: Python, input: "a#Beta.handle(self)",
		reason: ReasonMemberParens, detail: `'('`},
	{name: "empty parameter list", lang: Python, input: "a#handle()",
		reason: ReasonMemberParens, detail: `'('`},
	{name: "empty member component", lang: Python, input: "a#Beta..handle",
		reason: ReasonMemberEmptyComponent, detail: ""},
	{name: "hard keyword member", lang: Python, input: "a#def",
		reason: ReasonMemberKeyword, detail: "def"},
	{name: "capitalised hard keyword member", lang: Python, input: "a#Beta.None",
		reason: ReasonMemberKeyword, detail: "None"},
	{name: "space in member", lang: Python, input: "a#Beta.han dle",
		reason: ReasonMemberBadRune, detail: `' '`},
	{name: "member starts with a digit", lang: Python, input: "a#Beta.1x",
		reason: ReasonMemberNotIdentifier, detail: "1x"},
	{name: "string failing both halves reports the unit", lang: Python, input: "a/b#def",
		reason: ReasonUnitBadRune, detail: `'/'`},
}

// TestParse_PythonReject drives pythonReject, asserting each row's Reason and Detail via errors.As,
// and that the returned Glyph is always the zero value.
func TestParse_PythonReject(t *testing.T) {
	t.Parallel()
	for _, tt := range pythonReject {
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
			if !reflect.DeepEqual(got, Glyph{}) {
				t.Errorf("Parse(%v, %q) Glyph = %+v; want zero value", tt.lang, tt.input, got)
			}
		})
	}
}
