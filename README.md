# quarry

Quarry answers questions about the symbols in a source repository.
It names every symbol with one identifier, the glyph, spelled `unit#member`,
such as `glyph#Parse` or `quarry#Repo.DeltaGit`.
A glyph carries no file and no line: those are what quarry returns for it.

Extraction is tree-sitter only, and covers five languages:

| language | extensions |
|---|---|
| Go | `.go` |
| C# | `.cs` |
| Python | `.py` |
| TypeScript | `.ts`, `.tsx`, `.mts`, `.cts` |
| Rust | `.rs` |

Every answer reads the source as it is at that moment: there is no daemon, index or cache.
Quarry reads code; it never edits it.

The latest release is `v0.6.0`.
Version 1, with its seven-verb CLI, its MCP server and its language-server layer, is frozen on branch `v1-final`;
nothing is merged from it.

## Documentation

- [`docs/glyph.md`](docs/glyph.md) — the glyph contract: each language's alphabet for units and members.
- [`docs/rewrite-plan.md`](docs/rewrite-plan.md) — what quarry is and why:
  the queries, the output envelope and the decisions behind them.
- [`docs/roadmap.md`](docs/roadmap.md) — what happens next.
- [`docs/toc-docstring-association.md`](docs/toc-docstring-association.md) —
  how each language's extractor finds a declaration's doc comment.

## Building

Quarry needs the Go version `go.mod` names.
The tree-sitter backend is a cgo binding,
so `go build`, `go run`, `go install` and `go test` need `CGO_ENABLED=1` and a C toolchain;
a `CGO_ENABLED=0` build fails with an error naming that requirement.

Install the CLI and the MCP server from a checkout into your Go bin directory:

```
go install ./cmd/quarry ./cmd/quarry-mcp
```

`go build ./cmd/quarry` fails at the repository root,
because the binary's name collides with the `quarry/` package directory there.

`go test ./...` runs the module's tests.
Tests over real checkouts of other repositories run only when their environment variable names a checkout:
`QUARRY_CSHARP_REPO`, `QUARRY_PYTHON_REPO`, `QUARRY_TYPESCRIPT_REPO`, `QUARRY_RUST_REPO` and `LADDER_LOOMYARD_REPO`.
[`docs/roadmap.md`](docs/roadmap.md) gives the Python, TypeScript and Rust commands.

## Command line

```
quarry toc <target> [--view <name>] [--depth N|all] [--symbols|--no-symbols] [--text] [--root <path>]
quarry glyphs <target> [--text] [--root <path>]
quarry resolve <glyph> [--text] [--root <path>]
quarry expand <glyph> [--text] [--root <path>]
quarry delta <target> --from <rev> [--to <rev>] [--text] [--root <path>]
quarry enclose (<location>... | --stdin) [--rev <rev>] [--root <path>]
quarry name <declaration> --unit <unit> [--lang go|csharp|python|typescript|rust] [--owner <chain>] [--text]
```

| verb | answers |
|---|---|
| `toc` | a table of contents for a directory or a file: its package, its files, each file's header comment and each file's symbols, by default for a file target and on request for a directory |
| `glyphs` | every symbol below a path, one entry each; it is `toc --view glyphs --depth all --symbols` |
| `resolve` | where a glyph is now: its file, span, signature and doc, or `not_found` or `ambiguous` |
| `expand` | a type's head and every member it owns, across files |
| `delta` | the symbols created, deleted, modified and renamed under a path between two revisions, or a revision and the working tree |
| `enclose` | the members that enclose each `path:line`, `path:line-line` or `path:line:col` location, in the working tree or at a revision |
| `name` | the glyph and kind a declaration head will get once it is written into a unit |

`quarry --help` prints every flag.
Examples, run at the root of this repository:

```
quarry toc glyph --text
quarry resolve 'glyph#Parse'
quarry expand 'glyph#Glyph' --text
quarry delta glyph --from v0.5.0 --to v0.6.0
quarry enclose glyph/parse.go:14
quarry name 'func Parse(lang Language, s string) (Glyph, error)' --unit glyph
```

A path target is relative to the working directory, or to the root when `--root` is given;
an `enclose` location's path is relative to the repository root.
The repository root is the nearest directory upward holding a `.git` file or directory, unless `--root` names one.

Output is JSON by default, and `--text` selects a lossless text view.
The exit code is 0 for an answer, 1 for a negative answer such as `not_found` or `ambiguous`,
2 for a usage error and 3 for an internal error.
`delta` and `enclose` exit 0 whenever they return a payload,
even when an `enclose` location is rejected or a `delta` entry carries an error.

`resolve`, `expand` and `name` write a negative answer as a payload on standard output,
carrying its status word or, for a rejected `resolve` glyph or `name` declaration, an `error` and a `reason`.
Some exit-1 cases write the failure envelope, `{"ok":false,"error":...}`, to standard output instead:
a `toc` or `glyphs` target that is not found,
a `toc`, `glyphs` or `delta` target outside the repository,
and an `expand` glyph that is malformed or names something other than a type.
A usage or internal error writes the envelope too.

## MCP server

`cmd/quarry-mcp` is a stdio MCP server over the same engine.
It exposes one tool, `toc`, with three arguments:
`target`, a repository-relative path, where `""` or `.` is the root;
`depth`, where `-1` recurses to the bottom of the tree;
and `symbols`.
The server discovers the repository root from its working directory, the way the CLI does,
and `--root <path>` overrides that.

The repository ships a configuration at `.mcp.json`,
so a client that reads project-scope MCP configuration needs no setup.
That configuration starts the server with `go run ./cmd/quarry-mcp`, which recompiles on every start;
because the binary links tree-sitter through cgo, a start after a change takes seconds rather than milliseconds.

For a faster start, build the binary once:

```
go build -o quarry-mcp ./cmd/quarry-mcp
```

and point the configuration at it instead of `go run`:

```json
"command": "./quarry-mcp"
```

Once `go install` has put `quarry-mcp` on your `PATH`, `"command": "quarry-mcp"` works from any repository.

## Go API

Two packages are importable from other modules:

- `github.com/Knatte18/quarry/glyph` parses and prints glyphs.
  It is pure Go with no cgo and no dependencies.
  `glyph.Parse(lang, s)` checks a string against one language's alphabet,
  and `glyph.Self` builds the glyph that names a whole unit or file.
- `github.com/Knatte18/quarry/quarry` is the facade over the engine, returning the typed answers the CLI renders.
  `quarry.Open(root)` takes an absolute repository root and does no discovery of its own.
  The `Repo` it returns answers `TOC`, `Glyphs`, `Resolve`, `Expand`, `Delta` and `Enclose`;
  `Resolve` takes many glyphs in one call and parses each unit once.
  `Repo.DeltaGit` and `Repo.EncloseAt` read revisions through git.
  By default they start the git binary;
  `quarry.Open(root, quarry.WithGitRunner(run))` sends every git call they make through `run` instead,
  a `quarry.GitRunner` that takes the root and git's arguments and returns git's standard output.
  `quarry.Name` predicts glyphs for a batch of declarations and needs no repository.
