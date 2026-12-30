# Quarry roadmap

What may come next, and the check before a release.
What is already built is in the git history and the tags.

**The standing rule:** nothing is built without a measured win behind it.

- As a tool an agent calls in the middle of a session, quarry showed no win.
  The results are in `2026-09-04-toc`, `2026-09-04-breadth` and `2026-09-05-ladder-d`.
- Resolving glyphs into the prompt before the agent starts did win: fewer turns and lower cost.
  The result is in `2026-09-06-kickstart`.
- Quarry's value is therefore in use by programs, such as Loomyard's plan checks, and in such prompt packs.

The results are under `bench/loomyard-eval/ladder/results/`.

## Parked

Nothing here is scheduled.

### Measure prompt packs on edit work

The kick-start result comes from an exploration task.
Whether it carries over to edit work is not measured, and should be before anyone relies on it there.

- **Task:** build a real, already merged Loomyard commit again.
  Each repetition starts from the commit's parent in a throwaway worktree, with one frozen brief.
- **Scoring:** put the commit's own test files over the result and run them.
  Tests, build and lint must pass.
  Turns and cost are compared among successes only, with a success floor set in advance.
- **Pack:** `quarry delta` on the real commit gives the touched symbols, resolved against the parent tree.
- **Arms:** symbol names in prose (control), the full pack, and a plain file list.
  The file list shows how much of the earlier win came from naming the files.
- **Rule:** pack against control, one-sided Mann–Whitney, ten repetitions per arm.
- **Choice of commit:** at least 3 files and 5 symbols, with its own tests, and not a mechanical change.
  It is frozen before any arm runs.
- **Isolation:** the harness uses its own Loomyard clone at one pinned commit, never a live checkout.
- **To build:** a worktree per repetition, sessions that may edit, and the test-overlay scorer.

### A type checker

It would add two queries:

- `impact <glyph>`: every caller, as a glyph and a location.
- `assert-no-callers <glyph>`: an exit code for a plan step that deletes a symbol.

Syntax alone cannot answer these: at `x.Run()` the type of `x` is not in the source text.
This is the exception to the standing rule, since the measurements found no win for quarry as an agent's tool.
It starts only when a function needs it, such as the check on a delete step.
Whether to use gopls or `go/packages` in-process is decided then.

### More languages

One language at a time, when wanted. Each needs:

- its alphabet in `glyph/` and in [`glyph.md`](glyph.md);
- an extractor, described in [`toc-docstring-association.md`](toc-docstring-association.md);
- its `expand` head and its package doc source;
- a round trip over a real repository in which every listed declaration resolves back to its own span.

## Before each version tag

Run `scripts/roundtrip-checkouts.sh`.
Tag on `main` only when every test it runs passes and none is skipped.

- It runs the `internal/engine` tests that need a real checkout, the round trips and the timing test among them.
- The script pins the C#, Python, TypeScript and Rust repositories.
  `loomyardPin` in `internal/engine/loomyard_test.go` pins Loomyard.
- It keeps its clones under `${QUARRY_CHECKOUT_CACHE:-$HOME/.cache/quarry/checkouts}`,
  passes its arguments on to `go test -json`, and exits with its status.
- The logged C#, TypeScript and Rust glyph counts show that the walk was reached.
- The TypeScript and Rust tests fail on a lossy file whose path the unit alphabet spells, and only log any other.
- The C# test fails on every lossy file but `newtonsoftSplitHeadFile`.
  There an `#if` block gives two method heads one body, and only the first gets a glyph.
  On that file it fails when the number of declarations differs from `newtonsoftSplitHeadFileGlyphs`.
