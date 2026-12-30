// repo.go declares Repo, the facade's entry point, Open, which constructs one, the GitRunner option
// Open takes, the TOC query that
// delegates to the engine unchanged, the Glyphs query composing TOC with a projection, and
// GlyphsOptions, the frozen option value Glyphs queries under and internal/cli's own preset
// compares itself against.

package quarry

import (
	"fmt"

	"github.com/Knatte18/quarry/internal/engine"
	"github.com/Knatte18/quarry/internal/gitsrc"
)

// Repo is an opened repository handle wrapping the engine's own, plus the repository root the
// constructor was given and the GitRunner its git-backed methods run git through. It is safe for
// concurrent use by multiple goroutines when its GitRunner is: the engine field holds only the
// repository root string and reads the filesystem fresh on every query, and root and the runner
// are read-only after construction, so no field changes once Open returns.
type Repo struct {
	engine    *engine.Repo
	root      string
	gitRunner GitRunner
}

// GitRunner runs one git invocation against the repository at root, with args as git's arguments,
// and returns git's standard output.
// On failure it returns an error carrying git's stderr.
// A Repo's git-backed methods, DeltaGit and EncloseAt, send every git call through it,
// so a caller can run git under its own configuration, environment or sandbox.
// When it fails the top-level check that the root is a repository, the git-backed methods report ErrNotARepository,
// and when it fails a revision check they report *UnknownRevisionError;
// the runner's own error is not kept on those two paths.
type GitRunner func(root string, args ...string) ([]byte, error)

// OpenOption configures the Repo that Open returns.
type OpenOption func(*Repo)

// WithGitRunner makes the Repo run every git call through run.
// run must not be nil.
// Without it, a Repo starts the git binary itself, as "git -C <root> <args>".
func WithGitRunner(run GitRunner) OpenOption {
	return func(r *Repo) {
		r.gitRunner = run
	}
}

// Open returns a Repo rooted at root, configured by opts. root must be an absolute path naming an
// existing directory.
// Open performs no git discovery and no cwd resolution, because the engine performs neither and the
// facade adds no behaviour of its own — with one exception, the git-backed convenience methods
// (DeltaGit and EncloseAt): caller-facing conveniences over the git layer, not query behaviour,
// which exist so the primary Go consumer is not forced to reimplement the one thing that layer
// exists to hold. root discovery is the CLI's job
// (internal/cli, batch 3).
func Open(root string, opts ...OpenOption) (*Repo, error) {
	er, err := engine.Open(root)
	if err != nil {
		return nil, fmt.Errorf("quarry: open %q: %w", root, err)
	}
	r := &Repo{engine: er, root: root, gitRunner: gitsrc.ExecGit}
	for _, opt := range opts {
		opt(r)
	}
	return r, nil
}

// openGit opens the git layer against r's root, running git through r's GitRunner.
func (r *Repo) openGit() (*gitsrc.Repo, error) {
	return gitsrc.Open(r.root, gitsrc.Runner(r.gitRunner))
}

// TOC answers a table-of-contents query for target, a repository-relative path with "" and "." both
// meaning the root, per opts. TOC applies no filtering, no re-shaping and no defaulting beyond what
// TOCOptions already encodes: it returns the engine's own answer and the engine's own error
// unchanged, so errors.Is(err, ErrTargetNotFound) and errors.Is(err, ErrTargetOutsideRepo) succeed
// against the facade's sentinels for a caller that never imports the engine.
func (r *Repo) TOC(target string, opts TOCOptions) (DirAnswer, error) {
	return r.engine.TOC(target, opts)
}

// GlyphsOptions returns the frozen options the glyphs preset expands to: Depth: DepthAll and
// Symbols pointing to a true. It returns a fresh value on each call — including a fresh *bool for
// Symbols — so a caller cannot mutate a shared one through the returned pointer.
//
// GlyphsOptions is exported rather than unexported because internal/cli's own drift test parses
// the CLI's preset tokens and compares that parse against this value, and that test cannot live in
// this package: internal/cli imports quarry, and the reverse import would be a cycle. See the
// overview's glyphs-options-is-exported Shared Decision.
func GlyphsOptions() TOCOptions {
	symbols := true
	return TOCOptions{Depth: DepthAll, Symbols: &symbols}
}

// Glyphs answers a glyphs query for target, a repository-relative path with "" and "." both
// meaning the root: it maps an empty target to ".", queries TOC under GlyphsOptions, and projects
// the result through GlyphView. On a non-nil error it returns the zero GlyphsAnswer and that error
// unchanged, so errors.Is(err, ErrTargetNotFound) keeps working through it exactly as it does
// through TOC.
//
// The normalisation happens here, not in GlyphView, because TOC accepts "" and "." as the same
// query: without normalising here, one query would have two spellings in its own answer's Target
// field, and GlyphView is deliberately a verbatim echo of what it is handed.
func (r *Repo) Glyphs(target string) (GlyphsAnswer, error) {
	normalised := target
	if normalised == "" {
		normalised = "."
	}
	a, err := r.TOC(normalised, GlyphsOptions())
	if err != nil {
		return GlyphsAnswer{}, err
	}
	return GlyphView(normalised, a), nil
}

// Resolve answers every target in targets, positionally, exactly as the engine's own Resolve does:
// it returns the engine's own result slice and the engine's own error unchanged — no filtering, no
// re-shaping, no defaulting.
//
// Resolve keeps the engine's multi-target signature rather than the command line's one-target rule:
// a Go caller batches many glyphs in one call and pays one parse per unit, which is the performance
// property this facade exists to preserve.
func (r *Repo) Resolve(targets []string) ([]ResolveResult, error) {
	return r.engine.Resolve(targets)
}

// Expand answers target — the target type's own head, plus every member whose owner chain begins
// with it.
// A Rust owner is compared without its generic arguments.
// It answers exactly as the engine's own Expand does: it returns the engine's own answer and the
// engine's own error unchanged. errors.As(err, &notType) against *NotATypeError therefore succeeds
// for a caller that never imports the engine.
func (r *Repo) Expand(target string) (ExpandAnswer, error) {
	return r.engine.Expand(target)
}
