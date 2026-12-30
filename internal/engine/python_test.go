// python_test.go covers PythonUnit over in-memory __init__.py presence.
// It also covers the Python Strategy over in-memory source:
// its heads, docstrings, generated-file rule, overload stubs, property accessors and leading comments.

package engine

import (
	"fmt"
	"reflect"
	"testing"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/Knatte18/quarry/internal/engine/treesitter"
)

func TestPythonUnit(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		relPath  string
		inits    []string
		wantUnit string
		wantOK   bool
	}{
		{"NestedPackages", "a/b/c.py", []string{"a", "a/b"}, "a.b.c", true},
		{"PackageInitTakesThePackageUnit", "a/b/__init__.py", []string{"a", "a/b"}, "a.b", true},
		{"SourceRootIsTheNearestDirectoryWithoutInit", "a/b/c.py", []string{"a/b"}, "b.c", true},
		{"SrcLayout", "src/shop/cart.py", []string{"src/shop"}, "shop.cart", true},
		{"ScriptBesideNoInit", "scripts/tool.py", nil, "tool", true},
		{"FileAtTheRepositoryRoot", "tool.py", nil, "tool", true},
		{"InitAtTheRepositoryRootHasNoUnit", "__init__.py", nil, "", false},
		{"UncountedInitHasNoUnit", "pkg/__init__.py", nil, "", false},
		{"HyphenatedModuleHasNoUnit", "scripts/my-script.py", nil, "", false},
		{"HyphenatedPackageHasNoUnit", "my-pkg/x.py", []string{"my-pkg"}, "", false},
		{"HyphenatedSourceRootIsNotASegment", "my-pkg/x.py", nil, "x", true},
		{"KeywordPackageHasNoUnit", "class/x.py", []string{"class"}, "", false},
		{"DottedBaseHasNoUnit", "scripts/foo.bar.py", nil, "", false},
		{"DottedPackageHasNoUnit", "a.b/x.py", []string{"a.b"}, "", false},
		{"UpperCaseExtension", "scripts/Mod.PY", nil, "Mod", true},
		{"UpperCaseExtensionInitHasNoUnit", "a/__init__.PY", []string{"a"}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			counted := make(map[string]bool, len(tt.inits))
			for _, dir := range tt.inits {
				counted[dir] = true
			}
			hasInit := func(dir string) bool {
				if dir == "." {
					t.Errorf("PythonUnit(%q) asked about the repository root", tt.relPath)
				}
				return counted[dir]
			}
			gotUnit, gotOK := PythonUnit(tt.relPath, hasInit)
			if gotUnit != tt.wantUnit || gotOK != tt.wantOK {
				t.Errorf("PythonUnit(%q) = (%q, %v); want (%q, %v)", tt.relPath, gotUnit, gotOK, tt.wantUnit, tt.wantOK)
			}
		})
	}
}

// extractPython parses src as Python and runs the Python strategy over it with the given unit.
// It returns the minted symbols, the dropped declarations and whether the strategy reports the file generated.
func extractPython(t *testing.T, unit, src string) ([]Symbol, []DroppedSymbol, bool) {
	t.Helper()
	strategy, ok := StrategyFor("python")
	if !ok {
		t.Fatal(`StrategyFor("python") reported ok == false; want the registered Python strategy`)
	}
	var symbols []Symbol
	var dropped []DroppedSymbol
	var generated bool
	b := []byte(src)
	err := treesitter.WithTree("python", b, func(root *ts.Node, partial bool) error {
		if partial {
			t.Errorf("parse of %q is partial; want a clean parse", src)
		}
		symbols, dropped = strategy.Symbols(unit, root, b)
		generated = strategy.Generated(root, b)
		return nil
	})
	if err != nil {
		t.Fatalf(`treesitter.WithTree("python", ...) returned error: %v`, err)
	}
	return symbols, dropped, generated
}

func TestPythonStrategy_StubsAndAccessors(t *testing.T) {
	t.Parallel()
	const property = "class C:\n    @property\n    def x(self):\n        pass\n\n    @x.setter\n    def x(self, v):\n        pass\n\n    @x.deleter\n    def x(self):\n        pass\n"
	tests := []struct {
		name string
		src  string
		// wantSymbols is each minted symbol's id and line, with "+part" appended to a part.
		wantSymbols []string
	}{
		{
			"OverloadStubsBesideTheirImplementation",
			"@overload\ndef f(x: int) -> int: ...\n@typing.overload\ndef f(x: str) -> str: ...\ndef f(x):\n    pass\n",
			[]string{"m#f 1", "m#f 3+part", "m#f 5+part"},
		},
		{
			"StubsWithoutAnImplementation",
			"@overload\ndef f(x: int) -> int: ...\n@overload\ndef f(x: str) -> str: ...\ndef g():\n    pass\n",
			[]string{"m#f 1", "m#f 3+part", "m#g 5"},
		},
		{
			"SecondImplementationAfterStubsIsNoPart",
			"@overload\ndef f(x: int) -> int: ...\nif X:\n    def f(x):\n        pass\nelse:\n    def f(x):\n        pass\n",
			[]string{"m#f 1", "m#f 4+part", "m#f 7"},
		},
		{"PropertyAccessorsAreParts", property, []string{"m#C 1", "m#C.x 2", "m#C.x 6+part", "m#C.x 10+part"}},
		{"AccessorWithoutAnEarlierDeclarationIsNoPart", "@x.setter\ndef x(v):\n    pass\n", []string{"m#x 1"}},
		{"AccessorOfAnotherNameIsNoPart", "def x():\n    pass\n@x.setter\ndef y():\n    pass\n", []string{"m#x 1", "m#y 3"}},
		{"RedefinitionIsNoPart", "if X:\n    def f():\n        pass\nelse:\n    def f():\n        pass\n", []string{"m#f 2", "m#f 5"}},
		{
			"CommentBlockDirectlyAboveOpensTheSpan",
			"#!/usr/bin/env python\n# Above f.\n# Two lines.\n@deco\ndef f():\n    pass\n    # Ends the body of f.\ndef g():\n    pass\n" +
				"x = 1  # Trails x.\ndef h():\n    pass\n\n# Apart.\n\nclass C:\n    # Above m.\n    def m(self):\n        pass\n" +
				"y = \"\"\"\n# Text.\"\"\"\ndef k():\n    pass\n# Above l.\ndef l():\n    pass\n",
			[]string{"m#f 2", "m#g 8", "m#h 11", "m#C 16", "m#C.m 17", "m#k 22", "m#l 24"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			symbols, dropped, _ := extractPython(t, "m", tt.src)
			var gotSymbols []string
			for _, sym := range symbols {
				entry := fmt.Sprintf("%s %d", sym.ID, sym.Start)
				if sym.Part {
					entry += "+part"
				}
				gotSymbols = append(gotSymbols, entry)
			}
			if !reflect.DeepEqual(gotSymbols, tt.wantSymbols) {
				t.Errorf("Symbols(%q) = %v; want %v", tt.src, gotSymbols, tt.wantSymbols)
			}
			if len(dropped) != 0 {
				t.Errorf("Symbols(%q) dropped = %+v; want none", tt.src, dropped)
			}
		})
	}
}

func TestPythonStrategy_HeadsAndDocstrings(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		src           string
		wantSignature string
		wantDoc       string
		wantGenerated bool
	}{
		{"CommentAfterTheColonIsNotInTheHead", "def f():  # note\n    pass\n", "def f():", "", false},
		{"BytesLiteralIsNoDocstring", "def f():\n    b\"\"\"No.\"\"\"\n", "def f():", "", false},
		{"FormattedLiteralIsNoDocstring", "def f():\n    f\"No {x}.\"\n", "def f():", "", false},
		{"RawLiteralIsADocstring", "def f():\n    r'''Raw \\d.'''\n", "def f():", "Raw \\d.", false},
		{"DocstringIndentationIsCleaned", "def f():\n    \"\"\"\n    Title.\n\n      Indented.\n    \"\"\"\n", "def f():", "Title.\n\n  Indented.", false},
		{"ZeroMarginKeepsRelativeIndentation", "def f():\n    \"\"\"Title.\nUsage:\n    run()\n\"\"\"\n", "def f():", "Title.\nUsage:\n    run()", false},
		{"CRLFBlankLineKeepsTheSharedMargin", "def f():\r\n    \"\"\"\r\n    Title.\r\n\r\n      Indented.\r\n    \"\"\"\r\n", "def f():", "Title.\n\n  Indented.", false},
		{"CommentBeforeTheDocstringIsSkipped", "def f():\n    # c\n    \"\"\"Doc.\"\"\"\n", "def f():", "Doc.", false},
		{"LateStringIsNoDocstring", "def f():\n    x = 1\n    \"\"\"Late.\"\"\"\n", "def f():", "", false},
		{"OneLineBody", "def f(): return 1\n", "def f():", "", false},
		{"TypeStatementsAssignmentsAndLambdasAreNotGlyphed", "type Alias = int\nx = lambda: 0\nclass Box[T]:\n    pass\n", "class Box[T]:", "", false},
		{"BannerBeforeTheFirstStatement", "#!/usr/bin/env python\n\n# Code generated by gen. DO NOT EDIT.\nimport os\ndef f():\n    pass\n", "def f():", "", true},
		{"BannerAfterTheFirstStatement", "import os\n# Code generated by gen. DO NOT EDIT.\ndef f():\n    pass\n", "def f():", "", false},
		{"BannerInTheDocstring", "\"\"\"Code generated by gen. DO NOT EDIT.\"\"\"\ndef f():\n    pass\n", "def f():", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			symbols, _, generated := extractPython(t, "m", tt.src)
			if generated != tt.wantGenerated {
				t.Errorf("Generated(%q) = %v; want %v", tt.src, generated, tt.wantGenerated)
			}
			if len(symbols) != 1 {
				t.Fatalf("Symbols(%q) minted %d symbols; want 1", tt.src, len(symbols))
			}
			if got := symbols[0].Signature; got != tt.wantSignature {
				t.Errorf("Symbols(%q) signature = %q; want %q", tt.src, got, tt.wantSignature)
			}
			if got := symbols[0].Doc; got != tt.wantDoc {
				t.Errorf("Symbols(%q) doc = %q; want %q", tt.src, got, tt.wantDoc)
			}
		})
	}
}
