// name_test.go covers Name directly: every accepted declaration kind, the completion retry, every
// failure reason the maker itself produces, propagated glyph.Reason words for a bad unit, the
// reason vocabulary's completeness, and the batch's positional semantics. No fixture on disk, no
// repository — Name reads nothing but its own argument. It also covers verifyNameCoverage
// directly, white-box: the passing, no-op, arity-mismatch and echo-mismatch (Unit and Target,
// including the both-diverge tie-break) panic message shapes.

package engine

import (
	"strings"
	"testing"

	"github.com/Knatte18/quarry/glyph"
)

// nameUnit is the fixed glyph unit every fixture in this file is named under, unless a test is
// specifically exercising unit independence.
const nameUnit = "u"

// nameID builds the expected package-level glyph id under nameUnit.
func nameID(name string) string {
	g := glyph.Glyph{Lang: glyph.Go, Unit: nameUnit, Name: name}
	return g.String()
}

// nameMethodID builds the expected method glyph id under nameUnit.
func nameMethodID(owner, name string) string {
	g := glyph.Glyph{Lang: glyph.Go, Unit: nameUnit, Owner: []string{owner}, Name: name}
	return g.String()
}

// TestName_AcceptedKinds covers one case per declaration kind the maker accepts, each asserting
// the produced id and kind.
func TestName_AcceptedKinds(t *testing.T) {
	tests := []struct {
		name     string
		decl     string
		wantID   string
		wantKind Kind
	}{
		{"FreeFunction", "func F() {}", nameID("F"), KindFunction},
		{"Method", "func (t T) M() {}", nameMethodID("T", "M"), KindMethod},
		{"StructType", "type S struct { F int }", nameID("S"), KindType},
		{"InterfaceType", "type I interface{}", nameID("I"), KindType},
		{"TypeAlias", "type A = int", nameID("A"), KindType},
		{"NamedType", "type N int", nameID("N"), KindType},
		{"UngroupedConst", "const X = 1", nameID("X"), KindConst},
		{"UngroupedVar", "var Y = 1", nameID("Y"), KindVar},
		{"GroupedConstMember", "const (\n\tX = 1\n)", nameID("X"), KindConst},
		{"GroupedVarMember", "var (\n\tY = 1\n)", nameID("Y"), KindVar},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Name([]Declaration{{Lang: glyph.Go, Unit: nameUnit, Decl: tt.decl}})
			if len(got) != 1 {
				t.Fatalf("Name(%q) returned %d results; want 1", tt.decl, len(got))
			}
			if got[0].Error != "" {
				t.Fatalf("Name(%q)[0].Error = %q; want no error", tt.decl, got[0].Error)
			}
			if got[0].ID != tt.wantID {
				t.Errorf("Name(%q)[0].ID = %q; want %q", tt.decl, got[0].ID, tt.wantID)
			}
			if got[0].Kind != tt.wantKind {
				t.Errorf("Name(%q)[0].Kind = %q; want %q", tt.decl, got[0].Kind, tt.wantKind)
			}
		})
	}
}

// TestName_IotaContinuation covers a bare iota-continuation const member — "const B", the shape
// goGroupedConstOrVarSymbols emits for a continuation spec in an iota block — as its own case: an
// iota enum is the most common grouped shape in the pinned Loomyard checkout, and a regression here
// must be attributable to this one named test rather than to a whole-repository walk.
func TestName_IotaContinuation(t *testing.T) {
	got := Name([]Declaration{{Lang: glyph.Go, Unit: nameUnit, Decl: "const B"}})
	if len(got) != 1 {
		t.Fatalf("Name(\"const B\") returned %d results; want 1", len(got))
	}
	if got[0].Error != "" {
		t.Fatalf("Name(\"const B\")[0].Error = %q; want no error", got[0].Error)
	}
	if want := nameID("B"); got[0].ID != want {
		t.Errorf("Name(\"const B\")[0].ID = %q; want %q", got[0].ID, want)
	}
	if got[0].Kind != KindConst {
		t.Errorf("Name(\"const B\")[0].Kind = %q; want %q", got[0].Kind, KindConst)
	}
}

// TestName_UnitIndependence proves the synthetic package clause is inert: a unit unrelated to it
// produces a glyph carrying that unit, never "q".
func TestName_UnitIndependence(t *testing.T) {
	const unit = "internal/reedengine"
	got := Name([]Declaration{{Lang: glyph.Go, Unit: unit, Decl: "func F() {}"}})
	if len(got) != 1 {
		t.Fatalf("Name(...) returned %d results; want 1", len(got))
	}
	want := glyph.Glyph{Lang: glyph.Go, Unit: unit, Name: "F"}.String()
	if got[0].ID != want {
		t.Errorf("Name(...)[0].ID = %q; want %q", got[0].ID, want)
	}
	if got[0].Unit != unit {
		t.Errorf("Name(...)[0].Unit = %q; want %q", got[0].Unit, unit)
	}
}

// TestName_NonexistentReceiver pins that the maker never type-checks: a method on a type declared
// nowhere still answers normally, since tree-sitter parses syntax only.
func TestName_NonexistentReceiver(t *testing.T) {
	const decl = "func (f *Focus) Reset() error"
	got := Name([]Declaration{{Lang: glyph.Go, Unit: nameUnit, Decl: decl}})
	if len(got) != 1 {
		t.Fatalf("Name(%q) returned %d results; want 1", decl, len(got))
	}
	if got[0].Error != "" {
		t.Fatalf("Name(%q)[0].Error = %q; want no error", decl, got[0].Error)
	}
	if want := nameMethodID("Focus", "Reset"); got[0].ID != want {
		t.Errorf("Name(%q)[0].ID = %q; want %q", decl, got[0].ID, want)
	}
	if got[0].Kind != KindMethod {
		t.Errorf("Name(%q)[0].Kind = %q; want %q", decl, got[0].Kind, KindMethod)
	}
}

// TestName_CompletionRetry covers the retry-on-partial-parse path: a struct or interface head with
// no body answers with the same id its empty-bodied form produces, and a populated struct agrees
// with its own head form too — pinning that the asymmetry with a populated interface (see
// TestName_PopulatedInterfaceRejected) is a property of the interface shape, not of every type
// completed this way.
func TestName_CompletionRetry(t *testing.T) {
	tests := []struct {
		name string
		head string
		full string
	}{
		{"Struct", "type T struct", "type T struct {}"},
		{"Interface", "type T interface", "type T interface {}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			head := Name([]Declaration{{Lang: glyph.Go, Unit: nameUnit, Decl: tt.head}})[0]
			full := Name([]Declaration{{Lang: glyph.Go, Unit: nameUnit, Decl: tt.full}})[0]
			if head.Error != "" {
				t.Fatalf("Name(%q)[0].Error = %q; want no error", tt.head, head.Error)
			}
			if full.Error != "" {
				t.Fatalf("Name(%q)[0].Error = %q; want no error", tt.full, full.Error)
			}
			if head.ID != full.ID {
				t.Errorf("Name(%q)[0].ID = %q; Name(%q)[0].ID = %q; want equal", tt.head, head.ID, tt.full, full.ID)
			}
			if head.Kind != full.Kind {
				t.Errorf("Name(%q)[0].Kind = %q; Name(%q)[0].Kind = %q; want equal", tt.head, head.Kind, tt.full, full.Kind)
			}
		})
	}

	t.Run("PopulatedStructAgreesWithHead", func(t *testing.T) {
		head := Name([]Declaration{{Lang: glyph.Go, Unit: nameUnit, Decl: "type S struct"}})[0]
		populated := Name([]Declaration{{Lang: glyph.Go, Unit: nameUnit, Decl: "type S struct { F int }"}})[0]
		if head.Error != "" {
			t.Fatalf("Name(\"type S struct\")[0].Error = %q; want no error", head.Error)
		}
		if populated.Error != "" {
			t.Fatalf("Name(\"type S struct { F int }\")[0].Error = %q; want no error", populated.Error)
		}
		if head.ID != populated.ID {
			t.Errorf("head ID = %q; populated ID = %q; want equal", head.ID, populated.ID)
		}
		if head.Kind != populated.Kind {
			t.Errorf("head Kind = %q; populated Kind = %q; want equal", head.Kind, populated.Kind)
		}
	})
}

// TestName_PopulatedInterfaceRejected covers a populated interface: its own type symbol plus its
// method symbol are two, so it is rejected as several_declarations even though a reader of the
// accepted-forms list would expect it to work.
func TestName_PopulatedInterfaceRejected(t *testing.T) {
	const decl = "type R interface { Read() error }"
	got := Name([]Declaration{{Lang: glyph.Go, Unit: nameUnit, Decl: decl}})[0]
	if got.Reason != NameReasonSeveralDeclarations {
		t.Errorf("Name(%q)[0].Reason = %q; want %q", decl, got.Reason, NameReasonSeveralDeclarations)
	}
	if got.ID != "" || got.Kind != "" {
		t.Errorf("Name(%q)[0] = %+v; want no ID and no Kind on failure", decl, got)
	}
}

// TestName_Malformed covers a fragment that still fails to parse after the completion retry.
func TestName_Malformed(t *testing.T) {
	tests := []struct {
		name  string
		lang  glyph.Language
		owner string
		decl  string
	}{
		{"Go", glyph.Go, "", "const"},
		{"CSharp", glyph.CSharp, "Renderer", "public void Draw("},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Name([]Declaration{{Lang: tt.lang, Unit: nameUnit, Owner: tt.owner, Decl: tt.decl}})[0]
			if got.Reason != NameReasonParse {
				t.Errorf("Name(%q)[0].Reason = %q; want %q", tt.decl, got.Reason, NameReasonParse)
			}
			if got.Error != "declaration does not parse" {
				t.Errorf("Name(%q)[0].Error = %q; want %q", tt.decl, got.Error, "declaration does not parse")
			}
		})
	}
}

// TestName_ZeroSymbols covers two shapes that parse cleanly but declare no listable symbol: a
// blank-named function, and a comment-only fragment.
func TestName_ZeroSymbols(t *testing.T) {
	tests := []struct {
		name  string
		lang  glyph.Language
		owner string
		decl  string
	}{
		{"BlankFunction", glyph.Go, "", "func _() {}"},
		{"CommentOnly", glyph.Go, "", "// just a comment"},
		{"CSharpCommentOnly", glyph.CSharp, "Renderer", "// just a comment"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Name([]Declaration{{Lang: tt.lang, Unit: nameUnit, Owner: tt.owner, Decl: tt.decl}})[0]
			if got.Reason != NameReasonNoDeclaration {
				t.Errorf("Name(%q)[0].Reason = %q; want %q", tt.decl, got.Reason, NameReasonNoDeclaration)
			}
			if got.Error != "declaration declares no symbol" {
				t.Errorf("Name(%q)[0].Error = %q; want %q", tt.decl, got.Error, "declaration declares no symbol")
			}
		})
	}
}

// TestName_SeveralSymbols covers two shapes that declare more than one symbol: an ungrouped const
// spec naming two identifiers, and two declarations in one fragment. Both assert the error sentence
// carries the actual count.
func TestName_SeveralSymbols(t *testing.T) {
	tests := []struct {
		name  string
		lang  glyph.Language
		owner string
		decl  string
		want  string
	}{
		{"TwoNamesOneSpec", glyph.Go, "", "const X, Y = 1, 2", "declaration declares 2 symbols; exactly one is required"},
		{"TwoDeclarations", glyph.Go, "", "func F() {}\nfunc G() {}", "declaration declares 2 symbols; exactly one is required"},
		{"CSharpTwoMembers", glyph.CSharp, "Renderer", "public void A() {}\npublic void B()", "declaration declares 2 symbols; exactly one is required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Name([]Declaration{{Lang: tt.lang, Unit: nameUnit, Owner: tt.owner, Decl: tt.decl}})[0]
			if got.Reason != NameReasonSeveralDeclarations {
				t.Errorf("Name(%q)[0].Reason = %q; want %q", tt.decl, got.Reason, NameReasonSeveralDeclarations)
			}
			if got.Error != tt.want {
				t.Errorf("Name(%q)[0].Error = %q; want %q", tt.decl, got.Error, tt.want)
			}
		})
	}
}

// TestName_BadUnit covers three unit shapes glyph.Parse rejects, each propagating the grammar's
// own reason word verbatim — compared against the corresponding glyph.Reason constant converted to
// a string, never against a literal.
func TestName_BadUnit(t *testing.T) {
	tests := []struct {
		name string
		unit string
		want glyph.Reason
	}{
		{"HashInUnit", "bad#unit", glyph.ReasonMultipleSeparators},
		{"EmptySegment", "a//b", glyph.ReasonUnitEmptySegment},
		{"DotSegment", "a/../b", glyph.ReasonUnitDotSegment},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Name([]Declaration{{Lang: glyph.Go, Unit: tt.unit, Decl: "func F() {}"}})[0]
			if got.Reason != string(tt.want) {
				t.Errorf("Name(unit=%q)[0].Reason = %q; want %q", tt.unit, got.Reason, string(tt.want))
			}
			if got.ID != "" || got.Kind != "" {
				t.Errorf("Name(unit=%q)[0] = %+v; want no ID and no Kind on failure", tt.unit, got)
			}
		})
	}
}

// TestName_LanguageAndOwner covers the gate nameOne runs before any source is synthesised.
// It rejects a language other than the supported ones, the zero value included, and a Go declaration that carries an owner.
func TestName_LanguageAndOwner(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		decl       Declaration
		wantReason string
		wantError  string
	}{
		{
			"ZeroLang",
			Declaration{Unit: nameUnit, Decl: "func F() {}"},
			string(glyph.ReasonUnsupportedLanguage),
			`language is unset; set Lang to "go", "csharp", "python", "typescript" or "rust"`,
		},
		{
			"UnknownLang",
			Declaration{Lang: glyph.Language("ruby"), Unit: nameUnit, Decl: "func F() {}"},
			string(glyph.ReasonUnsupportedLanguage),
			`language "ruby" is not supported; set Lang to "go", "csharp", "python", "typescript" or "rust"`,
		},
		{
			"GoWithOwner",
			Declaration{Lang: glyph.Go, Unit: nameUnit, Owner: "Widget", Decl: "func F() {}"},
			NameReasonOwnerNotAllowed,
			`a Go declaration takes no owner: leave Owner empty, since a Go method carries its receiver in the head; for a C# declaration, set Lang to "csharp" (CLI --lang csharp)`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := Name([]Declaration{tt.decl})[0]
			if got.ID != "" || got.Reason != tt.wantReason || got.Error != tt.wantError {
				t.Errorf("Name(%+v) = %+v; want reason %q, error %q and no id", tt.decl, got, tt.wantReason, tt.wantError)
			}
		})
	}
}

// TestName_CSharp covers the C# maker path.
// It pins ids predicted inside synthesised shells and the completion retries.
// It also pins the container gate, the minted-container check and the owner hint.
func TestName_CSharp(t *testing.T) {
	t.Parallel()
	const ownerHint = "--owner"
	tests := []struct {
		name       string
		unit       string
		owner      string
		decl       string
		wantID     string
		wantKind   Kind
		wantReason string
		wantHint   bool
	}{
		{"MethodInOwner", "Loomyard.Engine", "Renderer", "public void Draw(int x)", "Loomyard.Engine#Renderer.Draw(int)", KindMethod, "", false},
		{"GenericOwnerArity", "Geo", "Box<>", "public void Put(int x)", "Geo#Box<>.Put(int)", KindMethod, "", false},
		{"TwoParameterArity", "Geo", "Dict<,>", "public int count", "Geo#Dict<,>.count", KindField, "", false},
		{"RecordType", "Geo", "", "public record Point(int X, int Y)", "Geo#Point", KindType, "", false},
		{"FieldInOwner", "Geo", "Renderer", "public int count", "Geo#Renderer.count", KindField, "", false},
		{"ExplicitInterfaceProperty", "Geo", "Renderer", "int IProvider<A>.Value { get; }", "Geo#Renderer.IProvider<A>.Value", KindProperty, "", false},
		{
			"ExplicitInterfaceOperatorWithSpacedQualifier", "Geo", "Box",
			"static Box IAdd<Box, Box>.operator +(Box a, Box b)",
			"Geo#Box.IAdd<Box,Box>.operator +(Box,Box)", KindOperator, "", false,
		},
		{"GlobalUnitHasNoNamespaceShell", "global", "Renderer", "public void Draw()", "global#Renderer.Draw()", KindMethod, "", false},
		{"TypeHeadCompletedByBraces", "Geo", "", "public interface IShape", "Geo#IShape", KindType, "", false},
		{"EnumMember", "Geo", "Color", "Blue", "Geo#Color.Blue", KindConst, "", false},
		{"EnumMemberWithValue", "Geo", "Shape.Color", "[Obsolete] Blue = 2", "Geo#Shape.Color.Blue", KindConst, "", false},
		{"ExtensionMember", "Geo", "Ext.extension(string)", "public int Len()", "Geo#Ext.extension(string).Len()", KindMethod, "", false},
		{
			"GenericExtensionMember", "Geo", "Ext.extension<>(System.List<T>)", "public bool Empty { get; }",
			"Geo#Ext.extension<>(System.List<T>).Empty", KindProperty, "", false,
		},
		{"OwnerWithoutReceiver", "Geo", "Ext.extension()", "public int Len()", "", "", NameReasonInvalidContainer, false},
		{"OwnerWithBrace", "Geo", "Ren{derer", "public void Draw()", "", "", NameReasonInvalidContainer, false},
		{"OwnerWithTypeArguments", "Geo", "Box<int>", "public void Draw()", "", "", NameReasonInvalidContainer, false},
		{"UnitNotCSharp", "a/b", "Renderer", "public void Draw()", "", "", NameReasonInvalidContainer, false},
		{
			"HeadOpensOwnNamespace", "Loomyard.Engine", "Renderer",
			"} } namespace Other { class Renderer { public void Draw()",
			"", "", NameReasonInvalidContainer, false,
		},
		{
			"HeadOpensOwnType", "Loomyard.Engine", "Renderer",
			"} class Other { public void Draw()",
			"", "", NameReasonInvalidContainer, false,
		},
		{"DroppedIDReason", "Geo", "Renderer", "public void Café()", "", "", string(glyph.ReasonMemberNotIdentifier), false},
		{"OwnerlessUsing", "Geo", "", "using System;", "", "", NameReasonNoDeclaration, true},
		{"OwnerlessMember", "Geo", "", "public void Draw()", "", "", NameReasonNoDeclaration, true},
		{"OwnerlessExplicitInterface", "Geo", "", "int IProvider<A>.Value { get; }", "", "", NameReasonNoDeclaration, true},
		{"OwnerlessUnparseable", "Geo", "", "public void Draw(", "", "", NameReasonParse, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := Name([]Declaration{{Lang: glyph.CSharp, Unit: tt.unit, Owner: tt.owner, Decl: tt.decl}})[0]
			if got.ID != tt.wantID || got.Kind != tt.wantKind || got.Reason != tt.wantReason {
				t.Errorf("Name(%+v) = %+v; want id %q, kind %q, reason %q", tt, got, tt.wantID, tt.wantKind, tt.wantReason)
			}
			if tt.wantHint && !strings.Contains(got.Error, ownerHint) {
				t.Errorf("Name(%+v).Error = %q; want it to name %s", tt, got.Error, ownerHint)
			}
			if tt.wantReason == "" && got.Error != "" {
				t.Errorf("Name(%+v).Error = %q; want no error", tt, got.Error)
			}
		})
	}
}

// TestName_Python covers the Python maker path.
// It pins ids and kinds predicted inside class shells and the container gate.
// It also pins the overload stub head and the parse and count failures.
func TestName_Python(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		unit       string
		owner      string
		decl       string
		wantID     string
		wantKind   Kind
		wantReason string
	}{
		{"ModuleFunction", "app.shapes", "", "def area(w, h)", "app.shapes#area", KindFunction, ""},
		{"AsyncFunctionWithColon", "app.shapes", "", "async def load(path: str) -> bytes:", "app.shapes#load", KindFunction, ""},
		{"MethodUnderOneOwner", "app.shapes", "Widget", "def draw(self)", "app.shapes#Widget.draw", KindMethod, ""},
		{"ClassUnderTwoOwners", "app.shapes", "Outer.Inner", "class Leaf(Base)", "app.shapes#Outer.Inner.Leaf", KindType, ""},
		{"DecoratedMethod", "app.shapes", "Widget", "@property\ndef size(self)", "app.shapes#Widget.size", KindMethod, ""},
		{"MultiLineHead", "app.shapes", "Widget", "def resize(\n    self,\n    width,\n)", "app.shapes#Widget.resize", KindMethod, ""},
		{"DefUnderDefPredictedMethod", "app.shapes", "run", "def helper()", "app.shapes#run.helper", KindMethod, ""},
		{"TrailingComment", "app.shapes", "", "def area(w, h)  # note", "app.shapes#area", KindFunction, ""},
		{"TrailingCommentAfterColon", "app.shapes", "", "def area(w, h):  # note", "app.shapes#area", KindFunction, ""},
		{"HashInsideStringDefault", "app.shapes", "", "def area(w, h='#')", "app.shapes#area", KindFunction, ""},
		{"HashLineInsideTripleQuotedDefault", "app.shapes", "", "def area(w, h=\"\"\"a\n#b\"\"\")", "app.shapes#area", KindFunction, ""},
		{"OwnerNotIdentifier", "app.shapes", "A(B)", "def draw(self)", "", "", NameReasonInvalidContainer},
		{"OwnerKeyword", "app.shapes", "class", "def draw(self)", "", "", NameReasonInvalidContainer},
		{"OwnerEmptyComponent", "app.shapes", "Outer..Inner", "def draw(self)", "", "", NameReasonInvalidContainer},
		{"UnitNotPython", "app/shapes", "", "def area(w, h)", "", "", NameReasonInvalidContainer},
		{"OverloadHead", "app.shapes", "", "@overload\ndef area(w: int) -> int", "app.shapes#area", KindFunction, ""},
		{"DottedOverloadHeadInOwner", "app.shapes", "Widget", "@typing.overload\ndef draw(self, x: int)", "app.shapes#Widget.draw", KindMethod, ""},
		{"AssignmentOnly", "app.shapes", "", "VALUE = 1", "", "", NameReasonParse},
		{"Unparseable", "app.shapes", "", "def area(", "", "", NameReasonParse},
		{"TwoDeclarations", "app.shapes", "", "def a(): ...\ndef b()", "", "", NameReasonSeveralDeclarations},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := Name([]Declaration{{Lang: glyph.Python, Unit: tt.unit, Owner: tt.owner, Decl: tt.decl}})[0]
			if got.ID != tt.wantID || got.Kind != tt.wantKind || got.Reason != tt.wantReason {
				t.Errorf("Name(%+v) = %+v; want id %q, kind %q, reason %q", tt, got, tt.wantID, tt.wantKind, tt.wantReason)
			}
			if tt.wantReason == "" && got.Error != "" {
				t.Errorf("Name(%+v).Error = %q; want no error", tt, got.Error)
			}
		})
	}
}

// TestName_TypeScript covers the TypeScript maker path.
// It pins ids and kinds predicted inside class and namespace shells, the completions and the TSX grammar.
// It also pins the interface and enum owner bound, the container gate, a head escaping its shell,
// and the parse and count failures.
func TestName_TypeScript(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		unit       string
		owner      string
		decl       string
		wantID     string
		wantKind   Kind
		wantReason string
	}{
		{"MethodInOwner", "src/a.ts", "Cart", "add(x: number): void", "src/a.ts#Cart.add", KindMethod, ""},
		{"AsyncMethod", "src/a.ts", "Cart", "async load(): Promise<void>", "src/a.ts#Cart.load", KindMethod, ""},
		{"AbstractMethodCompletedBySemicolon", "src/a.ts", "Cart", "abstract area(): number", "src/a.ts#Cart.area", KindMethod, ""},
		{"Constructor", "src/a.ts", "Cart", "constructor(items: string[])", "src/a.ts#Cart.constructor", KindConstructor, ""},
		{"Function", "src/a.ts", "", "export function f(): void", "src/a.ts#f", KindFunction, ""},
		{"ArrowFunctionDeclarator", "src/a.ts", "", "export const Button = (p: Props): JSX.Element =>", "src/a.ts#Button", KindFunction, ""},
		{"TSXUnit", "src/ui/button.tsx", "", "export const Button = (p: Props): JSX.Element =>", "src/ui/button.tsx#Button", KindFunction, ""},
		{"Class", "src/a.ts", "", "export class Cart", "src/a.ts#Cart", KindType, ""},
		{"ClassWithTrailingComment", "src/a.ts", "", "export class Cart // note", "src/a.ts#Cart", KindType, ""},
		{"BlockCommentHoldingSlashes", "src/a.ts", "", "/** see http://x */ export function f(): void", "src/a.ts#f", KindFunction, ""},
		{"DottedNamespace", "src/a.ts", "", "namespace A.B", "src/a.ts#A.B", KindType, ""},
		{"DottedNamespaceInOwner", "src/a.ts", "Shop", "export namespace A.B", "src/a.ts#Shop.A.B", KindType, ""},
		{"NamespaceMemberFallsBackFromClassShell", "src/a.ts", "Shop", "export function total(): number", "src/a.ts#Shop.total", KindFunction, ""},
		{"OuterOwnerIsNamespace", "src/a.ts", "Shop.Cart", "add(x: number): void", "src/a.ts#Shop.Cart.add", KindMethod, ""},
		{"InterfaceOwnerPredictedField", "src/a.ts", "Shape", "name: string", "src/a.ts#Shape.name", KindField, ""},
		{"EnumOwnerPredictedField", "src/a.ts", "Color", "Red = 1", "src/a.ts#Color.Red", KindField, ""},
		{"UnitNotTypeScript", "a.b", "", "export function f(): void", "", "", NameReasonInvalidContainer},
		{"OwnerNotIdentifier", "src/a.ts", "Cart-x", "add(): void", "", "", NameReasonInvalidContainer},
		{"OwnerEmptyComponent", "src/a.ts", "Shop..Cart", "add(): void", "", "", NameReasonInvalidContainer},
		{"HeadEscapesShell", "src/a.ts", "Cart", "} class Other { add(): void", "", "", NameReasonInvalidContainer},
		{"NoDeclaration", "src/a.ts", "", "console.log(1)", "", "", NameReasonNoDeclaration},
		{"Unparseable", "src/a.ts", "", "export function f(", "", "", NameReasonParse},
		{"TwoDeclarators", "src/a.ts", "", "export const a = 1, b = 2", "", "", NameReasonSeveralDeclarations},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := Name([]Declaration{{Lang: glyph.TypeScript, Unit: tt.unit, Owner: tt.owner, Decl: tt.decl}})[0]
			if got.ID != tt.wantID || got.Kind != tt.wantKind || got.Reason != tt.wantReason {
				t.Errorf("Name(%+v) = %+v; want id %q, kind %q, reason %q", tt, got, tt.wantID, tt.wantKind, tt.wantReason)
			}
			if tt.wantReason == "" && got.Error != "" {
				t.Errorf("Name(%+v).Error = %q; want no error", tt, got.Error)
			}
		})
	}
}

// TestName_Rust covers the Rust maker path.
// It pins ids and kinds predicted inside impl, trait-impl and module shells, the completions,
// a trailing comment after a lifetime or a raw string, a reserved-word owner and the naming-convention bound.
// It also pins the container gate, a head escaping its shell, and the parse, no-declaration and count failures.
func TestName_Rust(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		unit       string
		owner      string
		decl       string
		wantID     string
		wantKind   Kind
		wantReason string
	}{
		{"MethodUnderTypeOwner", "src/a.rs", "Token", "fn fmt(&self, f: &mut fmt::Formatter) -> fmt::Result", "src/a.rs#Token.fmt", KindMethod, ""},
		{"TraitQualifiedMethod", "src/a.rs", "Error.From<io::Error>", "fn from(e: io::Error) -> Self", "src/a.rs#Error.From<io::Error>.from", KindMethod, ""},
		{"ConstUnderTypeOwnerCompletedBySemicolon", "src/a.rs", "Token", "pub const WIDTH: usize", "src/a.rs#Token.WIDTH", KindConst, ""},
		{"FunctionUnderModuleOwners", "src/a.rs", "x.deep", "pub fn leaf()", "src/a.rs#x.deep.leaf", KindFunction, ""},
		{"Function", "src/a.rs", "", "pub fn parse<T>(text: &str) -> Option<T>", "src/a.rs#parse", KindFunction, ""},
		{"Struct", "src/a.rs", "", "pub struct Token", "src/a.rs#Token", KindType, ""},
		{"TupleStructCompletedBySemicolon", "src/a.rs", "", "pub struct Meters(pub f64)", "src/a.rs#Meters", KindType, ""},
		{"Macro", "src/a.rs", "", "macro_rules! vec_of", "src/a.rs#vec_of!", KindMacro, ""},
		{"TrailingCommentAfterLifetime", "src/a.rs", "", "pub fn f(x: &'a str) // note", "src/a.rs#f", KindFunction, ""},
		{"TrailingCommentAfterRawString", "src/a.rs", "", "#[doc = r#\"a\"b\"#] pub fn f() // note", "src/a.rs#f", KindFunction, ""},
		{"ReservedWordModuleOwner", "src/a.rs", "type", "fn f()", "src/a.rs#type.f", KindFunction, ""},
		{"CamelCaseModuleOwnerPredictedMethod", "src/a.rs", "Parser", "fn helper()", "src/a.rs#Parser.helper", KindMethod, ""},
		{"SnakeCaseTypeOwnerPredictedFunction", "src/a.rs", "token", "fn width(&self)", "src/a.rs#token.width", KindFunction, ""},
		{"UnitNotRust", "src/a.ts", "", "pub fn f()", "", "", NameReasonInvalidContainer},
		{"OwnerNotIdentifier", "src/a.rs", "Token-x", "fn f()", "", "", NameReasonInvalidContainer},
		{"ConcreteSelfTypeOwner", "src/a.rs", "Slot<u8>", "fn empty()", "src/a.rs#Slot<u8>.empty", KindMethod, ""},
		{"TraitImplOnMixedSelfTypeInModule", "src/a.rs", "x.Pair<T,u8>.Display", "fn fmt(&self)", "src/a.rs#x.Pair<T,u8>.Display.fmt", KindMethod, ""},
		{"TraitImplOnReference", "src/a.rs", "&Token.Display", "fn fmt(&self)", "src/a.rs#&Token.Display.fmt", KindMethod, ""},
		{"TraitImplOnMutableReference", "src/a.rs", "&mut Slot<u8>.Display", "fn fmt(&self)", "src/a.rs#&mut Slot<u8>.Display.fmt", KindMethod, ""},
		{"ThreadLocalStatic", "src/a.rs", "x", "thread_local! { static COUNT: u8 = 0 }", "src/a.rs#x.COUNT", KindVar, ""},
		{"GenericOwnerAheadOfTheImpl", "src/a.rs", "Error.From<u8>.a.Inner", "fn f()", "", "", NameReasonInvalidContainer},
		{"ReferenceOwnerWithNoTrait", "src/a.rs", "&Token", "fn f()", "", "", NameReasonInvalidContainer},
		{"HeadEscapesShell", "src/a.rs", "Token", "} impl Other { fn f()", "", "", NameReasonInvalidContainer},
		{"ImplHeadDeclaresNothing", "src/a.rs", "", "impl Token", "", "", NameReasonNoDeclaration},
		{"Unparseable", "src/a.rs", "", "pub fn f(", "", "", NameReasonParse},
		{"TwoFunctions", "src/a.rs", "", "fn a() {} fn b()", "", "", NameReasonSeveralDeclarations},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := Name([]Declaration{{Lang: glyph.Rust, Unit: tt.unit, Owner: tt.owner, Decl: tt.decl}})[0]
			if got.ID != tt.wantID || got.Kind != tt.wantKind || got.Reason != tt.wantReason {
				t.Errorf("Name(%+v) = %+v; want id %q, kind %q, reason %q", tt, got, tt.wantID, tt.wantKind, tt.wantReason)
			}
			if tt.wantReason == "" && got.Error != "" {
				t.Errorf("Name(%+v).Error = %q; want no error", tt, got.Error)
			}
		})
	}
}

// TestName_ReasonCompleteness mirrors the glyph package's own completeness test: NameReasons
// contains each maker-owned reason constant exactly once and nothing else.
func TestName_ReasonCompleteness(t *testing.T) {
	want := map[string]bool{
		NameReasonParse:               true,
		NameReasonNoDeclaration:       true,
		NameReasonSeveralDeclarations: true,
		NameReasonInternal:            true,
		NameReasonOwnerNotAllowed:     true,
		NameReasonInvalidContainer:    true,
	}
	if len(NameReasons) != len(want) {
		t.Fatalf("len(NameReasons) = %d; want %d", len(NameReasons), len(want))
	}
	seen := make(map[string]bool, len(NameReasons))
	for _, r := range NameReasons {
		if seen[r] {
			t.Errorf("NameReasons contains %q more than once", r)
		}
		seen[r] = true
		if !want[r] {
			t.Errorf("NameReasons contains unexpected value %q", r)
		}
	}
	for r := range want {
		if !seen[r] {
			t.Errorf("NameReasons is missing %q", r)
		}
	}
}

// TestName_BatchSemantics covers Name's batch behaviour: a mixed batch preserves length and order,
// every entry's Unit and Target echo its input byte-identically, and a nil or empty input returns
// an empty, non-nil slice.
func TestName_BatchSemantics(t *testing.T) {
	decls := []Declaration{
		{Lang: glyph.Go, Unit: "u1", Decl: "func F() {}"},
		{Lang: glyph.Go, Unit: "u2", Decl: "const"},
		{Lang: glyph.Go, Unit: "u3", Decl: "type T int"},
	}
	got := Name(decls)
	if len(got) != len(decls) {
		t.Fatalf("len(Name(decls)) = %d; want %d", len(got), len(decls))
	}
	for i, d := range decls {
		if got[i].Unit != d.Unit {
			t.Errorf("Name(decls)[%d].Unit = %q; want %q", i, got[i].Unit, d.Unit)
		}
		if got[i].Target != d.Decl {
			t.Errorf("Name(decls)[%d].Target = %q; want %q", i, got[i].Target, d.Decl)
		}
	}
	if got[0].Error != "" {
		t.Errorf("Name(decls)[0].Error = %q; want no error", got[0].Error)
	}
	if got[1].Error == "" {
		t.Errorf("Name(decls)[1].Error = %q; want an error", got[1].Error)
	}
	if got[2].Error != "" {
		t.Errorf("Name(decls)[2].Error = %q; want no error", got[2].Error)
	}

	t.Run("Nil", func(t *testing.T) {
		got := Name(nil)
		if got == nil {
			t.Fatal("Name(nil) = nil; want an empty, non-nil slice")
		}
		if len(got) != 0 {
			t.Errorf("len(Name(nil)) = %d; want 0", len(got))
		}
	})
	t.Run("Empty", func(t *testing.T) {
		got := Name([]Declaration{})
		if got == nil {
			t.Fatal("Name([]Declaration{}) = nil; want an empty, non-nil slice")
		}
		if len(got) != 0 {
			t.Errorf("len(Name([]Declaration{})) = %d; want 0", len(got))
		}
	})
}

// assertNoPanicName calls fn and fails the test if it panics — the house style's mirror image,
// used for verifyNameCoverage's passing and zero-length no-op cases.
func assertNoPanicName(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("unexpected panic: %v", r)
		}
	}()
	fn()
}

// assertPanicMessageName calls fn, which must panic, and asserts the recovered value is a string
// equal to want. It follows TestRegister_PanicsOnDuplicateLanguage's deferred-recover house style
// in classify_test.go, taken one step further: the recovered value is asserted to be a string via
// a type assertion — failing the test when the assertion does not hold — and compared against the
// full expected message with != rather than a substring match, so a reworded message is caught
// rather than tolerated.
func assertPanicMessageName(t *testing.T, want string, fn func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected a panic; got none")
		}
		msg, ok := r.(string)
		if !ok {
			t.Fatalf("recovered value = %v (%T); want a string", r, r)
		}
		if msg != want {
			t.Errorf("panic message = %q; want %q", msg, want)
		}
	}()
	fn()
}

// TestVerifyNameCoverage_Passing asserts a correct slice — same length, every element echoing its
// own Unit and Decl — does not panic.
func TestVerifyNameCoverage_Passing(t *testing.T) {
	decls := []Declaration{
		{Lang: glyph.Go, Unit: "u1", Decl: "func F() {}"},
		{Lang: glyph.Go, Unit: "u2", Decl: "type T int"},
	}
	results := []NameResult{
		{Unit: "u1", Target: "func F() {}"},
		{Unit: "u2", Target: "type T int"},
	}
	assertNoPanicName(t, func() { verifyNameCoverage(decls, results) })
}

// TestVerifyNameCoverage_ZeroLength asserts a zero-length decls slice is a no-op, not a trip.
func TestVerifyNameCoverage_ZeroLength(t *testing.T) {
	assertNoPanicName(t, func() { verifyNameCoverage(nil, nil) })
}

// TestVerifyNameCoverage_ShortSlice asserts a results slice shorter than decls panics with the
// exact arity message, naming the verb and the got/want lengths and no index.
func TestVerifyNameCoverage_ShortSlice(t *testing.T) {
	decls := []Declaration{
		{Lang: glyph.Go, Unit: "u1", Decl: "func F() {}"},
		{Lang: glyph.Go, Unit: "u2", Decl: "type T int"},
	}
	results := []NameResult{{Unit: "u1", Target: "func F() {}"}}
	want := "engine: name returned 1 results for 2 declarations"
	assertPanicMessageName(t, want, func() { verifyNameCoverage(decls, results) })
}

// TestVerifyNameCoverage_LongSlice asserts a results slice longer than decls panics with the exact
// arity message, naming the verb and the got/want lengths and no index.
func TestVerifyNameCoverage_LongSlice(t *testing.T) {
	decls := []Declaration{{Lang: glyph.Go, Unit: "u1", Decl: "func F() {}"}}
	results := []NameResult{
		{Unit: "u1", Target: "func F() {}"},
		{Unit: "u2", Target: "type T int"},
	}
	want := "engine: name returned 2 results for 1 declarations"
	assertPanicMessageName(t, want, func() { verifyNameCoverage(decls, results) })
}

// TestVerifyNameCoverage_UnitMismatch asserts a Unit divergence at a non-zero index panics with
// the exact echo message naming Unit, the index, and both quoted values.
func TestVerifyNameCoverage_UnitMismatch(t *testing.T) {
	decls := []Declaration{
		{Lang: glyph.Go, Unit: "u1", Decl: "func F() {}"},
		{Lang: glyph.Go, Unit: "u2", Decl: "type T int"},
	}
	results := []NameResult{
		{Unit: "u1", Target: "func F() {}"},
		{Unit: "wrong", Target: "type T int"},
	}
	want := `engine: name result 1 echoes unit "wrong"; want "u2"`
	assertPanicMessageName(t, want, func() { verifyNameCoverage(decls, results) })
}

// TestVerifyNameCoverage_TargetMismatch asserts a Target divergence at a non-zero index, with Unit
// matching, panics with the exact echo message naming Target, the index, and both quoted values.
func TestVerifyNameCoverage_TargetMismatch(t *testing.T) {
	decls := []Declaration{
		{Lang: glyph.Go, Unit: "u1", Decl: "func F() {}"},
		{Lang: glyph.Go, Unit: "u2", Decl: "type T int"},
	}
	results := []NameResult{
		{Unit: "u1", Target: "func F() {}"},
		{Unit: "u2", Target: "wrong decl"},
	}
	want := `engine: name result 1 echoes target "wrong decl"; want "type T int"`
	assertPanicMessageName(t, want, func() { verifyNameCoverage(decls, results) })
}

// TestVerifyNameCoverage_BothDivergeReportsUnitAlone asserts that when a result diverges in both
// Unit and Target at once, the panic message reports Unit alone — the Unit-first tie-break that
// makes a two-field divergence produce one deterministic message. Without it, this case would have
// two equally valid messages and the assertion would be non-deterministic.
func TestVerifyNameCoverage_BothDivergeReportsUnitAlone(t *testing.T) {
	decls := []Declaration{
		{Lang: glyph.Go, Unit: "u1", Decl: "func F() {}"},
		{Lang: glyph.Go, Unit: "u2", Decl: "type T int"},
	}
	results := []NameResult{
		{Unit: "u1", Target: "func F() {}"},
		{Unit: "wrong-unit", Target: "wrong decl"},
	}
	want := `engine: name result 1 echoes unit "wrong-unit"; want "u2"`
	assertPanicMessageName(t, want, func() { verifyNameCoverage(decls, results) })
}
