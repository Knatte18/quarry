# Quarry — the design and its decisions

This document says what quarry is and why.

- [`glyph.md`](glyph.md) is the identifier contract.
- [`roadmap.md`](roadmap.md) is what may come next.
- Version 1 is frozen on branch `v1-final`, with its results and the harness that produced them.

The rewrite was decided on 2026-09-03 and is built.
The full plan text and its task table are in this file's git history.

## 1. What quarry is

One identifier, the glyph `unit#member`, and a few queries over a tree-sitter parse:

| query | question |
|---|---|
| `toc` | what is here? |
| `resolve` | where is this, right now? |
| `expand` | what does this type consist of? |
| `delta` | what changed between two versions? |
| `enclose` | which member holds this line? |
| `name` | what will this declaration be called? |

- It covers Go, C#, Python, TypeScript and Rust.
- There is no daemon, index or cache: every answer reads the source as it is at that moment.
- Quarry reads; it never edits.

The surfaces, most important first:

1. The `glyph` package, which any program can import without the engine.
2. The `quarry` Go facade. The main consumer is Go code, not a language model.
3. The CLI: the same queries, JSON output, and exit codes for scripts.

## 2. The measured record

1. **`toc` on a directory** was version 1's one clear win: turns fell from 8 to 4 and `cache_read` from 127k to 83k.
   The clean rerun did not repeat it: with five repetitions no cost metric separated.
   Cite the two together, never the first alone. What made the difference is not known.
   The rerun is in `bench/loomyard-eval/ladder/results/2026-09-04-toc`.
2. **Every tool shaped like a language server** (definition, references, symbol) did no better than grep.
3. **A lossy compact view** cut bytes 4 times and precision from 0.96 to 0.82.
   So extraction is complete, views filter, and no view is forced.
4. **Identity and location are two things.**
   A plan needs a stable name; an implementer needs where that is now, which moves with every edit.
   Version 1 used `{file, line, character}` for both, which is no use to a caller without a cursor.

Three rules hold for every benchmark run:

- Never edit the code under test while a run is going. `provenance.json` records the binary's hash.
- Compare costs only within one results root.
- Prove a harness change with a non-control cell that runs to the end; a control cell does not reach the tool path.

## 3. The glyph

The contract is [`glyph.md`](glyph.md).

- There is one form, `unit#member`, spelled in each language's own names:
  `internal/logger#dualHandler.stderr`, `loomyard.engine.layout#Beta.Inner.handle`,
  `Loomyard.Engine.Layout#Renderer.Draw(int)`.
- A glyph carries no file and no line. Quarry returns those, and they move while the glyph does not.
- There is one implementation: package `glyph`, pure Go with no cgo.

Two outcomes must never be confused:

| outcome | meaning | result |
|---|---|---|
| ambiguous | the glyph matches several *different* symbols | an error with the candidates listed, never a silent pick |
| multipart | the glyph names *one* symbol the language allows in several places, such as a C# `partial` type | success, with every part returned |

## 4. The envelope

- **The wire form** is JSON with two-space indentation, one trailing newline and no HTML escaping.
  The failure envelope alone is compact.
- **`status`** is `found`, `multipart`, `not_found` or `ambiguous`.
  An ambiguous symbol comes with `candidates`, and an ambiguous whole unit with `listings` or `languages`.
- **The failure envelope** is `{"ok":false,"error":...}`. It means that there is no payload to give.
  An answer has no `ok` key.
- **One symbol entry everywhere:**
  - `id`, the glyph, and `kind`, a word;
  - `start`, `sigend` and `end`, 1-based and inclusive;
  - `signature`, verbatim, and `doc`, never truncated;
  - `file`, where entries can span files.
- **One file entry everywhere:** `name` and `header`, and only when they apply
  `test`, `generated`, `package`, `language`, `lossy`, `error` and `symbols`.
- **Shared facts are stated once,** on the directory answer: `dir`, `package`, `language` and the package `doc`.
  Defaults are never written.
- **A directory answer is recursive:** it holds its files and its `dirs`, each a directory answer too.
  - `depth` says how far down `dirs` are filled; the default is 0.
  - `symbols` says whether file entries carry symbols; the default is true for a file and false for a directory.
- **`toc` lists every file git does not ignore, not only source.**
  A file in no known language gets `name`, a `header` when its format has one, and never `symbols`.
- **File and directory entries carry no glyph of their own.**
  Build one from the path with `Self`; never put it together by hand.
- **`--text`** is a lossless text view of the same data.

`internal/cli/testdata/` holds the golden outputs, pinned by the tests in `internal/cli`.

## 5. The queries

**`resolve <glyph>`** answers with the location and the status.

- The CLI takes one glyph per call. The facade's `Resolve` takes many and parses each unit once.
- A bare path is rejected with the fix: append `#`. That is how a whole file can be a target.
- A `not_found` says whether the unit exists.
  A plan step that creates a symbol needs `unit: found`; a typo gives `unit: not_found`.
- `incomplete` lists the unit's files that were not read whole, any of which may hold the name.
- A negative answer is a payload with exit code 1.

**`expand <glyph>`** answers with a type's head and every member, sorted by file and line.

- The glyph must name a type. For any other kind, the error names the kind.
- It is a verb of its own because a Go type's methods can live in other files, and so belong to no one file's `toc`.

**`toc <dir|file> [--view full|glyphs] [--depth N|all] [--symbols|--no-symbols]`** answers with the recursive answer of §4.
A `#` in a path segment is an error; the target is never read as a glyph instead.

**Views.** `--view` filters the finished answer, so it cannot change what is extracted.
The `glyphs` view is flat: one entry per symbol with id, kind, file and span,
and an `incomplete` list of the files not read whole.

- Under `quarry glyphs`, an empty `incomplete` list means that an absent symbol is not in the target.
- That promise needs `--depth all`.
  A `toc --view glyphs --depth N` answer is cut off by design and does not say so in `incomplete`.

**Presets.** `quarry glyphs <target>` is `quarry toc --view glyphs --depth all --symbols <target>`.
The CLI rewrites its arguments and parses again, so the two cannot differ.
A test requires the same bytes and exit code from both.

**`delta <target> --from <rev> [--to <rev>]`** compares the symbol tables of two versions.
Without `--to`, the after side is the working tree. It never parses a textual diff.
Renames come in two tiers:

- **Exact:** the bodies and signatures agree token for token except for the name, and the match is unique on both sides.
  The pair leaves the created and deleted lists.
  A symbol with no body, such as a Go constant, is never paired here.
- **Evidence:** every other pair with the same unit, owner and kind and a different name,
  or in C# the same name with different parameters.
  Each is listed as a candidate with its signals. No threshold decides anything.

**`enclose <location>...`** answers with the innermost member that holds each `path:line`, `path:line-line` or `path:line:col`,
in the working tree or at a revision.
It is the one query that takes a position. It exists for callers that start from a diff, a log or an editor.

**`name <declaration> --unit <unit>`** predicts the id and kind a declaration head will get.

- It parses the head with the extractor the other queries use, so prediction and extraction cannot drift apart.
- It reads no repository.
- The CLI takes one declaration per call; the facade takes a batch.
- For Go it does not answer an interface method,
  nor a `const` or `var` with several names, such as `const a, b = 1, 2`.

**There is no query for references.**
At `x.Run()` the type of `x` is not in the syntax, and guessing is the silent pick §3 forbids.
Callers wait for a type checker; see [`roadmap.md`](roadmap.md).

**Performance** (2026-12-27, Linux, Ryzen AI 7 445 also running other work, Loomyard at `d9c0253`, no cache):
twenty glyphs across five packages take 276 ms with `GOMAXPROCS` at 1, 124 ms at 4 and 84 to 124 ms at 12.
Nearly all of it is cgo into tree-sitter, so the files of one directory are parsed concurrently.

## 6. Languages

[`glyph.md`](glyph.md) specifies each language's names,
and [`toc-docstring-association.md`](toc-docstring-association.md) the parse-tree shapes its extractor reads.
An extractor delivers per symbol the kind, name, owner chain, unit, signature, doc and span.

## 7. How Loomyard uses it

Loomyard imports the `glyph` and `quarry` packages. Quarry never sees a plan, and Loomyard never parses code.

**Plan checks.** Every glyph in a plan must resolve before an agent starts.
The planner copies the glyphs of existing symbols from quarry's answers and never spells one itself.
The check has three layers:

1. **Syntax:** `glyph.Parse`, with no source read.
2. **Structure:** `Resolve`, in one call for the whole plan.
   A symbol to edit, delete, move or use must be `found`; one to create must be `not_found` in a unit that exists or is planned.
   `ambiguous` is always rejected.
3. **The plan itself:** two steps that create one symbol are rejected without asking quarry.

**Other uses the design allows, with no language model:**

- the order of steps, from the symbols each one uses and changes;
- done-checks: a created symbol resolves, and a deleted one does not;
- plan-pack generation: resolved spans put into the prompt at dispatch, never cached;
- a review that reads `delta` in place of a textual diff;
- checks on documentation, such as a doc on every exported symbol.

## 8. The harness

`bench/loomyard-eval/ladder/` is one Go program around headless `claude -p`.

- It pins worktrees, reads metrics from the stream, scores with a model against an answer key, and can resume.
- Two checks are its own, since the CLI cannot make them:
  a cell used the tool it was given,
  and neither a control's prompt nor its transcript gives the tool away.
- Raw run data (`results/**/raw/`) is never committed, since it holds machine paths.
- §2 has the rules for a run.

## 9. Non-goals

- A position as a name: only `enclose` takes one, and it answers with glyphs.
- Fuzzy matching. Unknown is `not_found`; several is `ambiguous`.
- A daemon, an index or a cache.
- A further language before someone wants it.
- Renaming or editing source.
- A compact view by default.

## 10. Open decisions

- Which type checker to use, gopls or `go/packages` in-process: decided when that work starts.
- Whether to cap a C# glyph with many parameters: decided after measuring a real C# repository.
