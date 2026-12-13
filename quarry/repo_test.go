// repo_test.go covers Open's error and success paths, the git runner option, TOC's delegation to
// the engine on a directory and a file target, the sentinel transitivity that is this batch's whole
// point, and the compile-time proof that the facade's answer types are aliases, not defined types.

package quarry

import (
	"errors"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/Knatte18/quarry/internal/engine"
	"github.com/Knatte18/quarry/internal/gitsrc"
)

// var _ DirAnswer = engine.DirAnswer{} and var _ engine.TOCOptions = TOCOptions{} are compile-time
// proof that the facade's aliases are aliases, not defined types: a value of the engine's type is
// directly assignable to the facade's spelling and back, with no conversion. This is what fails
// loudly, as a build error rather than a test failure, if a later edit turns an alias into a
// defined type.
var (
	_ DirAnswer         = engine.DirAnswer{}
	_ engine.TOCOptions = TOCOptions{}
)

// TestOpen covers Open's error and success paths over an absolute root, a relative root, a
// non-existent root, and a root naming a file rather than a directory.
func TestOpen(t *testing.T) {
	root := writeScratchTree(t, "open", map[string]string{"file.txt": "x"})
	filePath := filepath.Join(root, "file.txt")
	missingPath := filepath.Join(root, "does-not-exist")

	tests := []struct {
		name    string
		root    string
		wantErr bool
	}{
		{"RelativeRoot", "relative/path", true},
		{"NonExistentRoot", missingPath, true},
		{"FileRoot", filePath, true},
		{"AbsoluteExistingDirectory", root, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := Open(tt.root)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("Open(%q) returned nil error; want an error", tt.root)
				}
				const wantPrefix = "quarry: open"
				if len(err.Error()) < len(wantPrefix) || err.Error()[:len(wantPrefix)] != wantPrefix {
					t.Errorf("Open(%q) error = %q; want it to begin with %q", tt.root, err.Error(), wantPrefix)
				}
				return
			}
			if err != nil {
				t.Fatalf("Open(%q) returned error: %v", tt.root, err)
			}
			if r == nil {
				t.Fatalf("Open(%q) returned nil *Repo with a nil error", tt.root)
			}
		})
	}
}

// recordingGitRunner records every git invocation it receives and starts git for it.
type recordingGitRunner struct {
	mu    sync.Mutex
	roots []string
	calls [][]string
}

// run records root and args, then runs git.
func (rec *recordingGitRunner) run(root string, args ...string) ([]byte, error) {
	rec.mu.Lock()
	rec.roots = append(rec.roots, root)
	rec.calls = append(rec.calls, slices.Clone(args))
	rec.mu.Unlock()
	return gitsrc.ExecGit(root, args...)
}

// callCounts returns how many calls rec received for each git subcommand.
func (rec *recordingGitRunner) callCounts() map[string]int {
	counts := make(map[string]int)
	for _, call := range rec.calls {
		counts[call[0]]++
	}
	return counts
}

// TestWithGitRunner_SendsEveryGitCallThroughTheRunner opens one Repo with a recording runner and
// one without, over the same fixture, and asserts each git-backed method answers the same through
// both while the recording runner received the top-level probe first, only the fixture root, and
// as many calls of each git subcommand as the method makes.
// A runner that fails every call makes each method fail as a non-repository,
// which git started any other way would not.
func TestWithGitRunner_SendsEveryGitCallThroughTheRunner(t *testing.T) {
	t.Parallel()
	f := newDeltaFixture(t)
	base := f.writeAndCommit("pkg/a.go", "package pkg\n\nfunc A() {}\n", "base")
	head := f.writeAndCommit("pkg/a.go", "package pkg\n\nfunc A() {}\n\nfunc B() {}\n", "add B")
	f.leaveUntracked("pkg/n.go", "package pkg\n\nfunc N() {}\n")

	tests := []struct {
		name      string
		call      func(r *Repo) (any, error)
		wantCalls map[string]int
	}{
		{
			"DeltaGitBetweenRevisions",
			func(r *Repo) (any, error) { return r.DeltaGit(base, head, ".") },
			// The probe and one check per revision; one diff; per side, the changed file's bytes,
			// its directory's listing and the listed file's bytes for the package clause.
			map[string]int{"rev-parse": 3, "diff": 1, "show": 4, "ls-tree": 2},
		},
		{
			"DeltaGitAgainstWorkingTree",
			func(r *Repo) (any, error) { return r.DeltaGit(base, "", ".") },
			// The content and unmerged diffs; the untracked paths and the working-tree directory listing;
			// only the before side reads from a revision.
			map[string]int{"rev-parse": 2, "diff": 2, "ls-files": 2, "show": 2, "ls-tree": 1},
		},
		{
			"EncloseAtRevision",
			func(r *Repo) (any, error) { return r.EncloseAt("HEAD", []string{"pkg/a.go:3"}) },
			map[string]int{"rev-parse": 2, "ls-tree": 1, "show": 1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			want, err := tt.call(openDeltaRepo(t, f.root))
			if err != nil {
				t.Fatalf("%s without a runner: error = %v", tt.name, err)
			}

			rec := &recordingGitRunner{}
			r, err := Open(f.root, WithGitRunner(rec.run))
			if err != nil {
				t.Fatalf("Open(%q, WithGitRunner) returned error: %v", f.root, err)
			}
			got, err := tt.call(r)
			if err != nil {
				t.Fatalf("%s through the runner: error = %v", tt.name, err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s through the runner = %+v; want %+v", tt.name, got, want)
			}
			if len(rec.calls) == 0 || !slices.Equal(rec.calls[0], []string{"rev-parse", "--show-toplevel"}) {
				t.Errorf("first git call = %v; want [rev-parse --show-toplevel]", rec.calls)
			}
			for _, root := range rec.roots {
				if root != f.root {
					t.Errorf("git call root = %q; want %q", root, f.root)
				}
			}
			if got := rec.callCounts(); !maps.Equal(got, tt.wantCalls) {
				t.Errorf("git calls per subcommand = %v; want %v", got, tt.wantCalls)
			}

			failing, err := Open(f.root, WithGitRunner(func(string, ...string) ([]byte, error) {
				return nil, errors.New("git refused")
			}))
			if err != nil {
				t.Fatalf("Open(%q, WithGitRunner) returned error: %v", f.root, err)
			}
			if _, err := tt.call(failing); !errors.Is(err, ErrNotARepository) {
				t.Errorf("%s through a failing runner: error = %v; want ErrNotARepository", tt.name, err)
			}
		})
	}
}

// TestRepoTOC_DirectoryTarget asserts a directory target answers with the directory's own Dir and
// its files.
func TestRepoTOC_DirectoryTarget(t *testing.T) {
	root := writeScratchTree(t, "toc-directory", map[string]string{
		"sub/a.go": "package sub\n",
		"sub/b.go": "package sub\n",
	})
	r, err := Open(root)
	if err != nil {
		t.Fatalf("Open(%q) returned error: %v", root, err)
	}

	got, err := r.TOC("sub", TOCOptions{})
	if err != nil {
		t.Fatalf("TOC(%q, ...) returned error: %v", "sub", err)
	}
	if got.Dir != "sub" {
		t.Errorf("Dir = %q; want %q", got.Dir, "sub")
	}
	if len(got.Files) != 2 {
		t.Errorf("len(Files) = %d; want 2", len(got.Files))
	}
}

// TestRepoTOC_FileTarget asserts a file target answers with exactly one entry in Files.
func TestRepoTOC_FileTarget(t *testing.T) {
	root := writeScratchTree(t, "toc-file", map[string]string{
		"sub/a.go": "package sub\n",
	})
	r, err := Open(root)
	if err != nil {
		t.Fatalf("Open(%q) returned error: %v", root, err)
	}

	got, err := r.TOC("sub/a.go", TOCOptions{})
	if err != nil {
		t.Fatalf("TOC(%q, ...) returned error: %v", "sub/a.go", err)
	}
	if len(got.Files) != 1 || got.Files[0].Name != "a.go" {
		t.Errorf("Files = %+v; want a single entry named %q", got.Files, "a.go")
	}
}

// TestRepoTOC_MissingTargetIsNotFound asserts a missing target's error satisfies
// errors.Is(err, ErrTargetNotFound) against the facade's own sentinel, never the engine's, which is
// the sentinel transitivity this batch exists to prove.
func TestRepoTOC_MissingTargetIsNotFound(t *testing.T) {
	root := writeScratchTree(t, "toc-missing", map[string]string{"a.go": "package p\n"})
	r, err := Open(root)
	if err != nil {
		t.Fatalf("Open(%q) returned error: %v", root, err)
	}

	_, err = r.TOC("does-not-exist.go", TOCOptions{})
	if !errors.Is(err, ErrTargetNotFound) {
		t.Errorf("TOC(%q, ...) error = %v; want errors.Is(err, ErrTargetNotFound)", "does-not-exist.go", err)
	}
}

// TestRepoTOC_AbsoluteTargetIsOutsideRepo asserts an absolute target's error satisfies
// errors.Is(err, ErrTargetOutsideRepo) against the facade's own sentinel.
func TestRepoTOC_AbsoluteTargetIsOutsideRepo(t *testing.T) {
	root := writeScratchTree(t, "toc-absolute", map[string]string{"a.go": "package p\n"})
	r, err := Open(root)
	if err != nil {
		t.Fatalf("Open(%q) returned error: %v", root, err)
	}

	_, err = r.TOC("/etc/passwd", TOCOptions{})
	if !errors.Is(err, ErrTargetOutsideRepo) {
		t.Errorf("TOC(\"/etc/passwd\", ...) error = %v; want errors.Is(err, ErrTargetOutsideRepo)", err)
	}
}

// resolveExpandFixture is the source used by every Resolve and Expand test in this file. Its one Go
// file sits under the nested "sub" package directory, not the fixture root: a file at the fixture
// root has the empty unit, which no glyph can spell, so a glyph case built against the root could
// never resolve. Foo is a free function; Thing is a type with one member method.
const resolveExpandFixture = "package sub\n\nfunc Foo() {}\n\ntype Thing struct{}\n\nfunc (t Thing) Method() {}\n"

// TestRepoResolve_GlyphFound asserts a glyph naming a free function resolves to StatusFound with
// that one declaration in Symbols.
func TestRepoResolve_GlyphFound(t *testing.T) {
	root := writeScratchTree(t, "resolve-glyph-found", map[string]string{"sub/a.go": resolveExpandFixture})
	r, err := Open(root)
	if err != nil {
		t.Fatalf("Open(%q) returned error: %v", root, err)
	}

	results, err := r.Resolve([]string{"sub#Foo"})
	if err != nil {
		t.Fatalf("Resolve([%q]) returned error: %v", "sub#Foo", err)
	}
	if len(results) != 1 {
		t.Fatalf("len(Resolve([%q])) = %d; want 1", "sub#Foo", len(results))
	}
	got := results[0]
	if got.Status != StatusFound {
		t.Errorf("Status = %q; want %q", got.Status, StatusFound)
	}
	if len(got.Symbols) != 1 {
		t.Fatalf("len(Symbols) = %d; want 1", len(got.Symbols))
	}
	if got.Symbols[0].ID != "sub#Foo" {
		t.Errorf("Symbols[0].ID = %q; want %q", got.Symbols[0].ID, "sub#Foo")
	}
}

// TestRepoResolve_GlyphMemberMissingIsNotFound asserts a glyph whose unit exists but whose member
// does not resolves to StatusNotFound with Unit == StatusFound.
func TestRepoResolve_GlyphMemberMissingIsNotFound(t *testing.T) {
	root := writeScratchTree(t, "resolve-glyph-missing-member", map[string]string{"sub/a.go": resolveExpandFixture})
	r, err := Open(root)
	if err != nil {
		t.Fatalf("Open(%q) returned error: %v", root, err)
	}

	results, err := r.Resolve([]string{"sub#DoesNotExist"})
	if err != nil {
		t.Fatalf("Resolve([%q]) returned error: %v", "sub#DoesNotExist", err)
	}
	if len(results) != 1 {
		t.Fatalf("len(Resolve([%q])) = %d; want 1", "sub#DoesNotExist", len(results))
	}
	got := results[0]
	if got.Status != StatusNotFound {
		t.Errorf("Status = %q; want %q", got.Status, StatusNotFound)
	}
	if got.Unit != StatusFound {
		t.Errorf("Unit = %q; want %q", got.Unit, StatusFound)
	}
}

// TestRepoResolve_SelfTarget asserts a self glyph naming a repository-relative directory resolves
// to StatusFound with a non-nil listing. The bare path "sub" this test resolved before card 12 is
// now a no_separator rejection with an empty status, not a resolution at all — the self glyph
// "sub#" is that path's own address under the new contract.
func TestRepoResolve_SelfTarget(t *testing.T) {
	root := writeScratchTree(t, "resolve-self", map[string]string{"sub/a.go": resolveExpandFixture})
	r, err := Open(root)
	if err != nil {
		t.Fatalf("Open(%q) returned error: %v", root, err)
	}

	results, err := r.Resolve([]string{"sub#"})
	if err != nil {
		t.Fatalf("Resolve([%q]) returned error: %v", "sub#", err)
	}
	if len(results) != 1 {
		t.Fatalf("len(Resolve([%q])) = %d; want 1", "sub#", len(results))
	}
	got := results[0]
	if got.Status != StatusFound {
		t.Errorf("Status = %q; want %q", got.Status, StatusFound)
	}
	if got.Listing == nil {
		t.Fatalf("Listing = nil; want a non-nil directory answer")
	}
}

// TestRepoResolve_TwoTargetsPositional asserts a two-element target slice returns exactly two
// results, positionally.
func TestRepoResolve_TwoTargetsPositional(t *testing.T) {
	root := writeScratchTree(t, "resolve-two-targets", map[string]string{"sub/a.go": resolveExpandFixture})
	r, err := Open(root)
	if err != nil {
		t.Fatalf("Open(%q) returned error: %v", root, err)
	}

	results, err := r.Resolve([]string{"sub#Foo", "sub#Thing"})
	if err != nil {
		t.Fatalf("Resolve(...) returned error: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("len(Resolve(...)) = %d; want 2", len(results))
	}
	if results[0].Target != "sub#Foo" {
		t.Errorf("results[0].Target = %q; want %q", results[0].Target, "sub#Foo")
	}
	if results[1].Target != "sub#Thing" {
		t.Errorf("results[1].Target = %q; want %q", results[1].Target, "sub#Thing")
	}
}

// TestRepoExpand_TypeFound asserts a glyph naming a type expands to StatusFound with a non-nil head.
func TestRepoExpand_TypeFound(t *testing.T) {
	root := writeScratchTree(t, "expand-type-found", map[string]string{"sub/a.go": resolveExpandFixture})
	r, err := Open(root)
	if err != nil {
		t.Fatalf("Open(%q) returned error: %v", root, err)
	}

	got, err := r.Expand("sub#Thing")
	if err != nil {
		t.Fatalf("Expand(%q) returned error: %v", "sub#Thing", err)
	}
	if got.Status != StatusFound {
		t.Errorf("Status = %q; want %q", got.Status, StatusFound)
	}
	if got.Head == nil {
		t.Fatalf("Head = nil; want a non-nil head")
	}
}

// TestRepoExpand_FunctionIsNotAType is the transitivity test, the analogue of the sentinel tests
// above: it asserts a glyph naming a free function returns a non-nil error for which
// errors.As(err, &notType) against *NotATypeError succeeds, with ID and Kind readable, for a caller
// that never imports the engine.
func TestRepoExpand_FunctionIsNotAType(t *testing.T) {
	root := writeScratchTree(t, "expand-function-not-a-type", map[string]string{"sub/a.go": resolveExpandFixture})
	r, err := Open(root)
	if err != nil {
		t.Fatalf("Open(%q) returned error: %v", root, err)
	}

	_, err = r.Expand("sub#Foo")
	if err == nil {
		t.Fatalf("Expand(%q) returned nil error; want a non-nil error", "sub#Foo")
	}
	var notType *NotATypeError
	if !errors.As(err, &notType) {
		t.Fatalf("Expand(%q) error = %v; want errors.As(err, &notType) against *NotATypeError to succeed", "sub#Foo", err)
	}
	if notType.ID != "sub#Foo" {
		t.Errorf("notType.ID = %q; want %q", notType.ID, "sub#Foo")
	}
	if notType.Kind != KindFunction {
		t.Errorf("notType.Kind = %q; want %q", notType.Kind, KindFunction)
	}
}
