// enclose_revision_test.go tests EncloseFrom against a map-backed revision fake.

package engine

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// fakeRevision is an in-memory RevisionFiles: paths to bytes, with optional injected failures.
type fakeRevision struct {
	files        map[string]string
	goFilesErr   error
	readErr      error
	readFailPath string
}

func (f fakeRevision) GoFiles(dirRel string) ([]string, error) {
	if f.goFilesErr != nil {
		return nil, f.goFilesErr
	}
	var out []string
	for rel := range f.files {
		dir, _ := splitDirBase(rel)
		if _, registered := LanguageForExtension(filepath.Ext(rel)); dir == dirRel && registered {
			out = append(out, rel)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (f fakeRevision) Read(rel string) ([]byte, error) {
	if f.readErr != nil && (f.readFailPath == "" || f.readFailPath == rel) {
		return nil, f.readErr
	}
	src, ok := f.files[rel]
	if !ok {
		return nil, fmt.Errorf("fake: no such file %s", rel)
	}
	return []byte(src), nil
}

// revisionWorkingTree is the working tree the revision tests deliberately disagree with.
func revisionWorkingTree() map[string]string {
	return map[string]string{
		"pkg/a.go": "package pkg\n\n\n\n\nfunc Moved() {}\n",
		"pkg/b.go": "package pkg\n\nfunc B() {}\n",
	}
}

func TestEncloseFrom_AnswersFromTheRevision(t *testing.T) {
	tree := revisionWorkingTree()
	tree["py/__init__.py"] = ""
	tree["py/sub/__init__.py"] = ""
	r := openScratchRepo(t, "enclose-rev-found", tree)
	rev := fakeRevision{files: map[string]string{
		"pkg/a.go":           "package pkg\n\nfunc Old() {}\n",
		"pkg/b.go":           "package pkg\n\nfunc B() {}\n",
		"pkg/C.cs":           "namespace Ns;\n\npublic class C\n{\n}\n",
		"py/sub/__init__.py": "",
		"py/sub/c.py":        "def f():\n    pass\n",
	}}

	got, err := r.EncloseFrom(rev, []Location{
		loc("pkg/a.go", 3, 3), loc("pkg/C.cs", 4, 4), loc("pkg/C.cs", 2, 2), loc("py/sub/c.py", 2, 2),
	})
	if err != nil {
		t.Fatalf("EncloseFrom: %v", err)
	}
	assertFound(t, got[0], "pkg#Old")
	if got[0].Symbols[0].Start != 3 {
		t.Errorf("symbol Start = %d; want the revision's line 3", got[0].Symbols[0].Start)
	}
	if got[0].Symbols[0].File != "pkg/a.go" {
		t.Errorf("symbol File = %q; want pkg/a.go", got[0].Symbols[0].File)
	}
	assertFound(t, got[1], "Ns#C")
	if got[1].Symbols[0].File != "pkg/C.cs" {
		t.Errorf("symbol File = %q; want pkg/C.cs", got[1].Symbols[0].File)
	}
	if got[2].Status != StatusNotFound || got[2].Unit != "pkg/C.cs#" {
		t.Errorf("result = %+v; want not_found with unit pkg/C.cs#", got[2])
	}
	// The revision lists no py/__init__.py, so py is the source root there though the working tree makes it a package.
	assertFound(t, got[3], "sub.c#f")
}

// enclosePythonModule is a Python module with a decorated method holding a nested def;
// the comments mark the lines the tests locate.
var enclosePythonModule = strings.Join([]string{
	"import functools",       // 1
	"",                       // 2
	"",                       // 3
	"class Widget:",          // 4
	"    @functools.cache",   // 5
	"    def draw(self):",    // 6
	"        def inner():",   // 7
	"            return 1",   // 8
	"        return inner()", // 9
	"",                       // 10
	"",                       // 11
	"VALUE = 1",              // 12
	"",
}, "\n")

// TestEnclose_PythonInWorkingTreeAndRevision answers Python lines on the working tree and at a revision.
// The working tree holds pkg/__init__.py and the revision does not, so the module's unit differs between the two columns.
func TestEnclose_PythonInWorkingTreeAndRevision(t *testing.T) {
	r := openScratchRepo(t, "enclose-python", map[string]string{
		"pkg/__init__.py": "",
		"pkg/mod.py":      enclosePythonModule,
	})
	rev := fakeRevision{files: map[string]string{"pkg/mod.py": enclosePythonModule}}
	tests := []struct {
		name         string
		start, end   int
		wantWorktree []string
		wantRevision []string
		wantUnit     string
	}{
		{"NestedDefLine", 8, 8, []string{"pkg.mod#Widget.draw.inner"}, []string{"mod#Widget.draw.inner"}, ""},
		{"DecoratorLine", 5, 5, []string{"pkg.mod#Widget.draw"}, []string{"mod#Widget.draw"}, ""},
		{"MethodLineAfterNestedDef", 9, 9, []string{"pkg.mod#Widget.draw"}, []string{"mod#Widget.draw"}, ""},
		{"ModuleLevelStatement", 12, 12, nil, nil, "pkg/mod.py#"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := loc("pkg/mod.py", tt.start, tt.end)
			atRev, err := r.EncloseFrom(rev, []Location{l})
			if err != nil {
				t.Fatalf("EncloseFrom: %v", err)
			}
			columns := []struct {
				source string
				got    EncloseResult
				want   []string
			}{
				{"working tree", encloseOne(t, r, l), tt.wantWorktree},
				{"revision", atRev[0], tt.wantRevision},
			}
			for _, column := range columns {
				if tt.wantUnit != "" {
					if column.got.Status != StatusNotFound || column.got.Unit != tt.wantUnit || len(column.got.Symbols) != 0 {
						t.Errorf("%s: result = %+v; want not_found with unit %q", column.source, column.got, tt.wantUnit)
					}
					continue
				}
				assertFound(t, column.got, column.want...)
			}
		})
	}
}

// encloseTypeScriptModule is a TypeScript module with a decorated method of a class in a namespace;
// the comments mark the lines the tests locate.
var encloseTypeScriptModule = strings.Join([]string{
	"namespace Shop {",           // 1
	"  export class Cart {",      // 2
	"    @logged",                // 3
	"    add(x: number): void {", // 4
	"      this.total += x;",     // 5
	"    }",                      // 6
	"  }",                        // 7
	"}",                          // 8
	"",                           // 9
	"console.log(Shop);",         // 10
	"",
}, "\n")

// TestEnclose_TypeScriptInWorkingTreeAndRevision answers TypeScript lines on the working tree and at a revision.
// A TypeScript unit is its path, so both columns answer the same glyphs.
func TestEnclose_TypeScriptInWorkingTreeAndRevision(t *testing.T) {
	r := openScratchRepo(t, "enclose-typescript", map[string]string{"src/shop.ts": encloseTypeScriptModule})
	rev := fakeRevision{files: map[string]string{"src/shop.ts": encloseTypeScriptModule}}
	tests := []struct {
		name       string
		start, end int
		want       []string
		wantUnit   string
	}{
		{"MethodBodyLine", 5, 5, []string{"src/shop.ts#Shop.Cart.add"}, ""},
		{"DecoratorLine", 3, 3, []string{"src/shop.ts#Shop.Cart.add"}, ""},
		{"ClassClosingLine", 7, 7, []string{"src/shop.ts#Shop.Cart"}, ""},
		{"StatementOutsideEveryDeclaration", 10, 10, nil, "src/shop.ts#"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := loc("src/shop.ts", tt.start, tt.end)
			atRev, err := r.EncloseFrom(rev, []Location{l})
			if err != nil {
				t.Fatalf("EncloseFrom: %v", err)
			}
			columns := []struct {
				source string
				got    EncloseResult
			}{
				{"working tree", encloseOne(t, r, l)},
				{"revision", atRev[0]},
			}
			for _, column := range columns {
				if tt.wantUnit != "" {
					if column.got.Status != StatusNotFound || column.got.Unit != tt.wantUnit || len(column.got.Symbols) != 0 {
						t.Errorf("%s: result = %+v; want not_found with unit %q", column.source, column.got, tt.wantUnit)
					}
					continue
				}
				assertFound(t, column.got, tt.want...)
			}
		})
	}
}

// encloseRustModule is a Rust module with a documented, attributed method in an impl block and a thread_local! static;
// the comments mark the lines the tests locate.
var encloseRustModule = strings.Join([]string{
	"pub struct Token;",                  // 1
	"",                                   // 2
	"impl Token {",                       // 3
	"    /// Width in columns.",          // 4
	"    #[inline]",                      // 5
	"    pub fn width(&self) -> usize {", // 6
	"        1",                          // 7
	"    }",                              // 8
	"}",                                  // 9
	"thread_local! {",                    // 10
	"    static COUNT: u8 = 0",           // 11
	"}",                                  // 12
	"",
}, "\n")

// TestEnclose_RustInWorkingTreeAndRevision answers Rust lines on the working tree and at a revision.
// A Rust unit is its path, so both columns answer the same glyphs.
func TestEnclose_RustInWorkingTreeAndRevision(t *testing.T) {
	r := openScratchRepo(t, "enclose-rust", map[string]string{"src/token.rs": encloseRustModule})
	rev := fakeRevision{files: map[string]string{"src/token.rs": encloseRustModule}}
	tests := []struct {
		name       string
		start, end int
		want       []string
		wantUnit   string
	}{
		{"MethodBodyLine", 7, 7, []string{"src/token.rs#Token.width"}, ""},
		{"DocLine", 4, 4, []string{"src/token.rs#Token.width"}, ""},
		{"AttributeLine", 5, 5, []string{"src/token.rs#Token.width"}, ""},
		{"ImplHeaderLine", 3, 3, nil, "src/token.rs#"},
		{"ImplClosingLine", 9, 9, nil, "src/token.rs#"},
		{"ThreadLocalStaticLine", 11, 11, []string{"src/token.rs#COUNT"}, ""},
		{"ThreadLocalClosingLine", 12, 12, nil, "src/token.rs#"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := loc("src/token.rs", tt.start, tt.end)
			atRev, err := r.EncloseFrom(rev, []Location{l})
			if err != nil {
				t.Fatalf("EncloseFrom: %v", err)
			}
			columns := []struct {
				source string
				got    EncloseResult
			}{
				{"working tree", encloseOne(t, r, l)},
				{"revision", atRev[0]},
			}
			for _, column := range columns {
				if tt.wantUnit != "" {
					if column.got.Status != StatusNotFound || column.got.Unit != tt.wantUnit || len(column.got.Symbols) != 0 {
						t.Errorf("%s: result = %+v; want not_found with unit %q", column.source, column.got, tt.wantUnit)
					}
					continue
				}
				assertFound(t, column.got, tt.want...)
			}
		})
	}
}

func TestEncloseFrom_Rejections(t *testing.T) {
	r := openScratchRepo(t, "enclose-rev-rejections", revisionWorkingTree())
	rev := fakeRevision{files: map[string]string{
		"pkg/a.go":   "package pkg\n\nfunc A() {}\n",
		"pkg/bad.go": "package pkg\n\xff\n",
		"root.go":    "package root\n\nfunc R() {}\n",
	}}
	tests := []struct {
		name    string
		loc     Location
		reason  string
		message string
	}{
		{"AbsentFromListing", loc("pkg/b.go", 3, 3), EncloseReasonMissingFile, "file not found: pkg/b.go"},
		{"InvalidUTF8", loc("pkg/bad.go", 1, 1), EncloseReasonUnreadable, "file unreadable: pkg/bad.go: engine: pkg/bad.go: not valid UTF-8"},
		{"RootLevelFile", loc("root.go", 3, 3), EncloseReasonUnaddressable, "file's glyph unit cannot be spelled: root.go"},
		{"UnsupportedLanguage", loc("pkg/README.md", 1, 1), EncloseReasonUnsupportedLanguage, "unsupported language: pkg/README.md"},
		{"PastEOF", loc("pkg/a.go", 3, 4), EncloseReasonPastEOF, "range ends past end of file: end 4, file has 3 lines"},
		{"PreRejected", Location{Target: "x", Reason: EncloseReasonBadLocation, Error: "not a location"}, EncloseReasonBadLocation, "not a location"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.EncloseFrom(rev, []Location{tt.loc})
			if err != nil {
				t.Fatalf("EncloseFrom: %v", err)
			}
			assertRejected(t, got[0], tt.reason, tt.message)
		})
	}
}

func TestEncloseFrom_RootLevelFileMatchesWorkingTree(t *testing.T) {
	files := map[string]string{"root.go": "package root\n\nfunc R() {}\n"}
	r := openScratchRepo(t, "enclose-rev-root", files)
	l := loc("root.go", 3, 3)

	atRev, err := r.EncloseFrom(fakeRevision{files: files}, []Location{l})
	if err != nil {
		t.Fatalf("EncloseFrom: %v", err)
	}
	inTree := encloseOne(t, r, l)
	if atRev[0].Reason != EncloseReasonUnaddressable || atRev[0].Error != inTree.Error || atRev[0].Reason != inTree.Reason {
		t.Errorf("revision = %+v, working tree = %+v; want the same unaddressable rejection", atRev[0], inTree)
	}
}

func TestEncloseFrom_UnitFollowsTheRevisionsVote(t *testing.T) {
	r := openScratchRepo(t, "enclose-rev-vote", map[string]string{
		"d/a.go":      "package alpha\n\nfunc A() {}\n",
		"d/a_test.go": "package alpha_test\n\nfunc TestA() {}\n",
	})
	rev := fakeRevision{files: map[string]string{
		"d/a.go":      "package beta\n\nfunc A() {}\n",
		"d/a_test.go": "package alpha_test\n\nfunc TestA() {}\n",
	}}
	got, err := r.EncloseFrom(rev, []Location{loc("d/a_test.go", 3, 3), loc("d/a.go", 3, 3)})
	if err != nil {
		t.Fatalf("EncloseFrom: %v", err)
	}
	assertFound(t, got[0], "d#TestA")
	assertFound(t, got[1], "d#A")
}

func TestEncloseFrom_WholeCallFailures(t *testing.T) {
	r := openScratchRepo(t, "enclose-rev-failures", revisionWorkingTree())
	files := map[string]string{
		"pkg/a.go": "package pkg\n\nfunc A() {}\n",
		"pkg/b.go": "package pkg\n\nfunc B() {}\n",
	}
	boom := errors.New("boom")
	tests := []struct {
		name string
		rev  fakeRevision
	}{
		{"GoFilesFailure", fakeRevision{files: files, goFilesErr: boom}},
		{"ReadFailure", fakeRevision{files: files, readErr: boom}},
		{"ReadFailureOfSibling", fakeRevision{files: files, readErr: boom, readFailPath: "pkg/b.go"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.EncloseFrom(tt.rev, []Location{loc("pkg/a.go", 3, 3)})
			if !errors.Is(err, boom) || got != nil {
				t.Errorf("EncloseFrom = %v, %v; want a nil slice and the injected error", got, err)
			}
		})
	}
}

func TestEncloseFrom_BatchShapeAndBuildCounts(t *testing.T) {
	files := map[string]string{
		"two/a.go": "package two\n\nfunc A() {}\n",
		"two/b.go": "package two\n\nfunc B() {}\n",
	}
	r := openScratchRepo(t, "enclose-rev-builds", files)
	rev := fakeRevision{files: files}

	for _, in := range [][]Location{nil, {}} {
		got, err := r.EncloseFrom(rev, in)
		if err != nil || got == nil || len(got) != 0 {
			t.Errorf("EncloseFrom(%v) = %v, %v; want an empty non-nil slice and nil error", in, got, err)
		}
	}

	m := newFileMemo(r, true)
	locs := []Location{loc("two/a.go", 3, 3), loc("two/a.go", 1, 3), loc("two/b.go", 3, 3), loc("two/a.go", 3, 3)}
	got, err := r.encloseFrom(rev, locs, m)
	if err != nil {
		t.Fatalf("encloseFrom: %v", err)
	}
	assertFound(t, got[2], "two#B")
	assertBuilds(t, m.builds, []string{"two/a.go", "two/b.go"})
}
