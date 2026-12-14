// treesitter_test.go covers grammar loading for every wired language and the parser/tree release
// behaviour WithTree guarantees on every route out of the function.

package treesitter

import (
	"errors"
	"strings"
	"testing"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// TestWithTree_ParsesEachWiredLanguage is the canary for a grammar-module version bump that
// renames or removes an API: each case parses a trivial valid source and asserts the resolved
// root node's kind matches the language's documented root production.
func TestWithTree_ParsesEachWiredLanguage(t *testing.T) {
	tests := []struct {
		name     string
		lang     string
		src      string
		wantKind string
	}{
		{"Go", "go", "package main\n", "source_file"},
		{"CSharp", "csharp", "namespace N { class C {} }\n", "compilation_unit"},
		{"Python", "python", "def f():\n    pass\n", "module"},
		{"TypeScriptTypeAssertion", "typescript", "let n = <number>value;\nconst f = <T>(x: T) => x;\n", "program"},
		{"TSX", "tsx", "const e = <div>{label}</div>;\n", "program"},
		{"RustLetChainAndGenBlock", "rust", "fn f() {\n    if let Some(x) = a && b {}\n    gen { yield (); }\n}\n", "source_file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotKind string
			var gotPartial bool
			var sawRoot bool
			err := WithTree(tt.lang, []byte(tt.src), func(root *ts.Node, partial bool) error {
				sawRoot = root != nil
				gotKind = root.Kind()
				gotPartial = partial
				return nil
			})
			if err != nil {
				t.Fatalf("WithTree(%q, ...) returned error: %v", tt.lang, err)
			}
			if !sawRoot {
				t.Fatalf("WithTree(%q, ...) handed the callback a nil root node", tt.lang)
			}
			if gotPartial {
				t.Errorf("WithTree(%q, ...) partial = true; want false for valid source", tt.lang)
			}
			if gotKind != tt.wantKind {
				t.Errorf("WithTree(%q, ...) root.Kind() = %q; want %q", tt.lang, gotKind, tt.wantKind)
			}
		})
	}
}

// TestWithTree_ReleasesParserAndTreeOnEveryRoute uses the onRelease test seam to assert the
// release counter advances exactly once on each of the three routes out of WithTree: success,
// the route where the callback itself returns an error, and the route where the parse is only
// partial. It also asserts the callback's own error is returned unchanged on the middle route.
func TestWithTree_ReleasesParserAndTreeOnEveryRoute(t *testing.T) {
	t.Cleanup(func() { onRelease = nil })

	t.Run("Success", func(t *testing.T) {
		releases := 0
		onRelease = func() { releases++ }
		t.Cleanup(func() { onRelease = nil })

		err := WithTree("go", []byte("package main\n"), func(root *ts.Node, partial bool) error {
			return nil
		})
		if err != nil {
			t.Fatalf("WithTree returned error: %v", err)
		}
		if releases != 1 {
			t.Errorf("release count = %d; want 1", releases)
		}
	})

	t.Run("CallbackError", func(t *testing.T) {
		releases := 0
		onRelease = func() { releases++ }
		t.Cleanup(func() { onRelease = nil })

		wantErr := errors.New("callback failed")
		err := WithTree("go", []byte("package main\n"), func(root *ts.Node, partial bool) error {
			return wantErr
		})
		if !errors.Is(err, wantErr) {
			t.Errorf("WithTree returned %v; want %v unchanged", err, wantErr)
		}
		if releases != 1 {
			t.Errorf("release count = %d; want 1", releases)
		}
	})

	t.Run("Partial", func(t *testing.T) {
		releases := 0
		onRelease = func() { releases++ }
		t.Cleanup(func() { onRelease = nil })

		var gotPartial bool
		// A deliberately broken fixture: an unclosed brace forces tree-sitter's error recovery,
		// so the resulting tree's root node reports HasError() == true.
		err := WithTree("go", []byte("package main\nfunc f() {\n"), func(root *ts.Node, partial bool) error {
			gotPartial = partial
			return nil
		})
		if err != nil {
			t.Fatalf("WithTree returned error: %v", err)
		}
		if !gotPartial {
			t.Fatal("partial = false for a deliberately broken fixture; want true")
		}
		if releases != 1 {
			t.Errorf("release count = %d; want 1", releases)
		}
	})
}

// TestWithTree_UnknownLanguage asserts an unresolvable language name returns a non-nil error
// naming the language.
func TestWithTree_UnknownLanguage(t *testing.T) {
	err := WithTree("cobol", []byte("IDENTIFICATION DIVISION.\n"), func(root *ts.Node, partial bool) error {
		return nil
	})
	if err == nil {
		t.Fatal("WithTree(\"cobol\", ...) returned nil error; want a non-nil error")
	}
	if got := err.Error(); !strings.Contains(got, "cobol") {
		t.Errorf("WithTree(\"cobol\", ...) error = %q; want it to name the unresolved language", got)
	}
}

// TestRewriteGoNewCalls_RenamesOnlyBuiltinCallsWithExpressionOperands pins which new tokens the Go parse renames.
func TestRewriteGoNewCalls_RenamesOnlyBuiltinCallsWithExpressionOperands(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		src  string
		want string
	}{
		{"SelectorChainOperand", "p := new(in.Hub.MaxRuns)", "p := neW(in.Hub.MaxRuns)"},
		{"LiteralOperand", "p := new(123.0)", "p := neW(123.0)"},
		{"StringConcatenationOperand", `p := new("see " + name)`, `p := neW("see " + name)`},
		{"NamedTypeOperand", "p := new(T)", "p := neW(T)"},
		{"PointerTypeOperand", "p := new(*T)", "p := neW(*T)"},
		{"SpaceBeforeParenthesis", "p := new (1)", "p := neW (1)"},
		{"EveryCallInOneLine", "f(new(1), new([]int), new(2))", "f(neW(1), new([]int), neW(2))"},
		{"SliceTypeOperand", "p := new([]int)", "p := new([]int)"},
		{"ArrayTypeOperand", "p := new([4]int)", "p := new([4]int)"},
		{"MapTypeOperand", "p := new(map[string]int)", "p := new(map[string]int)"},
		{"StructTypeOperand", "p := new(struct{ x int })", "p := new(struct{ x int })"},
		{"ChanTypeOperand", "p := new(chan int)", "p := new(chan int)"},
		{"ReceiveChanTypeOperand", "p := new(<-chan int)", "p := new(<-chan int)"},
		{"FuncTypeOperand", "p := new(func())", "p := new(func())"},
		{"InterfaceTypeOperand", "p := new(interface{})", "p := new(interface{})"},
		{"PointerToSliceTypeOperand", "p := new(*[]int)", "p := new(*[]int)"},
		{"PointerToMapTypeOperand", "p := new(*map[string]int)", "p := new(*map[string]int)"},
		{"ParenthesizedSliceTypeOperand", "p := new(([]int))", "p := new(([]int))"},
		{"ParenthesizedSelectorOperand", "p := new((in.Hub))", "p := neW((in.Hub))"},
		{"ParenthesizedTypeConversionOperand", "p := new((*[4]byte)(b))", "p := neW((*[4]byte)(b))"},
		{"DereferencedReceiveOperand", "p := new(*<-ch)", "p := neW(*<-ch)"},
		{"SelectorNamedNew", "x.new(1)", "x.new(1)"},
		{"IdentifierNotCalled", "new := 1", "new := 1"},
		{"InComment", "// new(1)\nx := 1", "// new(1)\nx := 1"},
		{"InStringLiteral", `s := "new(1)"`, `s := "new(1)"`},
		{"NoNew", "x := 1", "x := 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := string(rewriteGoNewCalls([]byte(tt.src))); got != tt.want {
				t.Errorf("rewriteGoNewCalls(%q) = %q; want %q", tt.src, got, tt.want)
			}
		})
	}
}
