# Glyph — a stable name for a source symbol

A glyph names one symbol in a repository so that a plan, a document, or a program can refer to it,
and quarry can turn it back into exactly where that symbol is right now. It is the identity; quarry
supplies the location. The word is from Greek *glyphein*, to carve: a glyph is a mark cut into
stone, which is where quarry's names come from.

This document is the contract. `docs/rewrite-plan.md` says why quarry is built on it, and Loomyard's
plans name their targets with it. Anything not stated here is not part of the contract.

Go, C#, Python, TypeScript and Rust are implemented, for every verb.
Python reads `.py` files only; `.pyi` stubs are not read.
TypeScript reads `.ts`, `.mts`, `.cts` and `.tsx` files, declaration files such as `env.d.ts` included.
Rust reads `.rs` files only.

## 1. One form, five alphabets

```
glyph = unit "#" member
```

The form is the same for every language. What may appear in `unit` and in `member` is defined per
language (§2, §3), because each language already has its own compiler-guaranteed way of naming a
namespace and a symbol uniquely, and those ways differ. A glyph borrows the language's own
uniqueness instead of inventing one. `#` is the only separator with a fixed meaning; `.`, `/`, `(`
and `,` mean whatever the language's alphabet says. `member` may be empty: a glyph with nothing
after its `#` is the self form, naming the unit itself rather than a symbol inside it (§3).

Structurally, a glyph contains exactly one `#` and splits there.
Whether the two halves are well-formed is checked against one language's alphabet by `Parse` (§6), and the language is the caller's to say:
the string alone cannot tell a Python module path from a C# namespace, and a symbol a plan is about to create has no source to look at yet.
For an existing symbol the language is what `toc` reported for its file; for a new one, the plan card carries it.

The alphabet is chosen per file, not per repository.
A repository that holds Python parsers inside a C# tree has Python glyphs and C# glyphs side by side;
nothing in the form says which is which, and nothing needs to (§5 says what happens on the rare textual collision).

Glyphs are case-sensitive and each symbol has exactly one glyph. No short form, no alias.

| glyph | language | names |
|---|---|---|
| `internal/logger#stderrHandlerSnapshot` | Go | package-level function in `internal/logger` |
| `internal/logger#dualHandler.stderr` | Go | method `stderr` on `dualHandler` |
| `internal/reedengine/render#Renderer.Draw` | Go | method `Draw` on `Renderer` |
| `cmd/lyx#run` | Go | function `run` in a `package main` |
| `internal/reedengine/render#` | Go | the package `internal/reedengine/render` itself |
| `internal/reedengine/render/focus.go#` | Go | the file `internal/reedengine/render/focus.go` itself |
| `loomyard.engine.layout#Beta.Inner.handle` | Python | method on class `Inner` nested in `Beta`, module `loomyard/engine/layout.py` |
| `src/app/cart.ts#Cart.add` | TypeScript | method `add` on class `Cart`, file `src/app/cart.ts` |
| `src/app/cart.ts#` | TypeScript | the file `src/app/cart.ts` itself |
| `src/ring.rs#Ring.push` | Rust | method `push` in an `impl` block of `Ring`, file `src/ring.rs` |
| `src/token.rs#Token.Display.fmt` | Rust | method `fmt` in `impl Display for Token` |
| `src/token.rs#&Token.Display.fmt` | Rust | method `fmt` in `impl Display for &Token` |
| `src/slot.rs#Slot<u8>.empty` | Rust | function `empty` in `impl Slot<u8>` |
| `src/ring.rs#` | Rust | the file `src/ring.rs` itself |
| `Loomyard.Engine.Layout#Renderer.Draw(int)` | C# | the `Draw` overload taking one `int` |
| `Loomyard.Engine.Layout#Renderer.Title` | C# | property `Title` |

## 2. The unit, per language

| language | unit | spelled as |
|---|---|---|
| Go | the package directory | its path relative to the repository root: `internal/logger`, `cmd/lyx`. For a single-module repository this is the import path without the module prefix, which is what `go doc` accepts |
| Python | the module | its dotted path from the source root, which is what `__module__` holds: `loomyard.engine.layout`; a package's own `__init__.py` symbols use the package: `loomyard.engine` |
| C# | the namespace | as declared: `Loomyard.Engine.Layout` |
| TypeScript | the file | its path relative to the repository root, extension included: `src/app/cart.ts` |
| Rust | the file | its path relative to the repository root, extension included: `src/ring.rs` |

Unique by construction in each language: two Go directories cannot share a path, two TypeScript
or Rust files cannot share a path, two Python
modules cannot share a dotted path, and C# types are unique within a namespace by the compiler's
rules. Nothing is enforced by quarry and nothing depends on a repository's naming discipline.
The C# guarantee is per assembly, not per repository: a repository holding several assemblies can
declare one namespace, and one type name in it, more than once. Such a glyph resolves `ambiguous`
(§5), and nothing is chosen.

Unit corner cases:

- **Go, the repository root.** A Go package in the root directory has no unit, so its declarations get no glyph.
- **Go, external test package.** `package logger_test` shares the directory with `package logger`
  and is a second unit. Its unit name is the directory path with `_test` appended,
  `internal/logger_test`, the pseudo-path `go doc` and gopls already use. `_test.go` files in the
  package itself belong to the package's own unit.
  A real directory `internal/logger_test` beside `internal/logger` spells the same unit, whether or not that external test package exists,
  and every member glyph of it that matches anything is then `ambiguous`.
- **Python, the source root.** The nearest ancestor directory without a counted `__init__.py`, or the repository root;
  `src/`-layout and flat-layout repositories both satisfy this.
  The unit is the directories below the source root joined with `.`, then the base name, and a package's `__init__.py` takes the package's unit.
  `a/b/c.py` under the packages `a` and `a/b` is `a.b.c`, its package `a/b/__init__.py` is `a.b`, and `scripts/tool.py` is `tool`.
  A file with no unit gets no glyphs and its record is lossy: an `__init__.py` in the repository root, an `__init__` file whose extension differs in letter case,
  and a file with a segment that is not an identifier under §3's rule (`my-script.py`, or a file below `my-pkg/`).
  Its path self glyph, spelled by the Go unit alphabet, still addresses it.
  Two files can mint one unit, `a/b.py` beside `a/b/__init__.py`.
- **Python, which `__init__.py` counts.** Presence comes from a listing of the source being read, never from reading the file.
  On the working tree it counts when it is a regular file, no symlink is on its path, and the ignore set matches neither it nor a directory above it.
  At a revision it counts when the revision's tree lists it, with no ignore set.
  On `delta`'s working-tree side it counts when git's working-tree listing, tracked plus untracked-not-ignored files, holds it.
  Bound: a unit computed at a revision can differ from the working-tree unit when a tracked gitignored, symlinked or unstaged-deleted `__init__.py` is involved,
  so a glyph minted on one side may not resolve on the other.
- **Python, no namespace packages.** PEP 420 is not supported and no source root is declared.
  A directory without `__init__.py` is always a source root, so the modules below a namespace package take their units from below it.
- **C#, the global namespace.** A type declared outside any namespace has the unit `global`, as in
  C#'s own `global::`.
- **C#, nested and file-scoped namespaces.** `namespace A { namespace B {} }` and `namespace A.B;`
  both give the unit `A.B`, the enclosing names joined with `.`. A unit segment that is a reserved
  keyword is written with the C# escape, `@class`, and a `@` before any other identifier is
  rejected: `@Foo` is `Foo`.
- **C#, no directory rule.** C# does not tie a namespace to a directory, so a namespace may span
  directories and a directory may hold several. The unit comes from the declarations in the
  source, never from the path.
- **TypeScript, the unit is the path.** The unit is the file's repository-relative path with its extension,
  which is `.ts`, `.mts`, `.cts` or `.tsx` in lower case: `src/app/cart.ts`.
  `index.ts` is a unit of its own, never its directory's, and `foo.ts` and `foo.d.ts` are two units.
  Every segment follows the Go unit rules, and the last must end in one of the four extensions:
  `src/cart#Cart` and `src/cart.TS#Cart` are rejected.
  A file whose path the alphabet cannot spell, such as one with a space in a segment or an upper-case extension,
  gets no glyphs and its record is lossy; its path self glyph, spelled by the Go unit alphabet, still addresses it.
  A file counts when it is regular, no symlink is on its path and the ignore set does not match it.
  TypeScript files take no part in the vote that picks a Go package for a directory.
- **Rust, the unit is the path.** The unit is the file's repository-relative path with its extension,
  which is `.rs` in lower case: `src/ring.rs`.
  `mod.rs`, `lib.rs` and `main.rs` are units of their own, never their directory's or crate's, so `src/parser/mod.rs#` is a file, not the module `parser`.
  Every segment follows the Go unit rules, and the last must end in `.rs`:
  `src/ring#Ring` and `src/ring.RS#Ring` are rejected.
  A file whose path the alphabet cannot spell, such as one with a space in a segment or an upper-case extension,
  gets no glyphs and its record is lossy; its path self glyph, spelled by the Go unit alphabet, still addresses it.
  A file counts when it is regular, no symlink is on its path and the ignore set does not match it.
  Rust files take no part in the vote that picks a Go package for a directory.

In the self form (§3) the left half is the thing's own repository-relative path or unit name,
whichever the language spells, and what a trailing `#` means differs per language:

| language | a trailing `#` means |
|---|---|
| Go | a package directory or a file, both spelled as their repository-relative path — Go's unit already is one |
| Python | the module or package itself, which is the file; Python has no separate file self glyph |
| C# | the namespace itself; the C# alphabet has no file-level unit, so it has no file self glyph |
| TypeScript | the file itself, which is the unit; the Go alphabet spells the same string as the path self glyph of that file |
| Rust | the file itself, which is the unit; the Go alphabet spells the same string as the path self glyph of that file |

A `.cs` file is still addressable as a whole: its path self glyph, such as `Norce.Models/Foo.cs#`,
is spelled by the Go unit alphabet, which spells any repository-relative path. The C# alphabet
itself never produces it.
A TypeScript file's self glyph, `src/app/cart.ts#`, is spelled by the TypeScript alphabet,
and the Go alphabet spells the same string as that file's path self glyph (§5).
A Rust file's self glyph, `src/ring.rs#`, is spelled the same way.

The external test unit's self glyph is well-formed and parses like any other.
It resolves `not_found`, since the pseudo-unit `internal/logger_test` has no directory of its own,
with `unit: found` when `internal/logger`, the directory it borrows its symbols from, exists.
Only a real directory of that path makes it `found`.

The price is that a Go glyph carries `internal/` where Go's own name does. Shorter schemes were
considered and rejected, each for the same reason — the glyph would change without the symbol
changing:

- *directory basename with a uniqueness invariant* — fails on any repository with `internal/logger`
  and `loomyard/logger`, which large repositories have;
- *shortest unique suffix of the path* — a glyph's spelling changes when an unrelated package is
  added elsewhere;
- *numbered or tagged collisions, `logger[1]`, `logger[loomyard]`* — the same drift, plus an
  ordering nothing defines;
- *source roots declared in a repository config file* — makes a glyph's meaning depend on a file
  beside the code, and a config edit silently renames every glyph.

## 3. The member, per language

The member is the symbol's own name, preceded by the names of the types that enclose it, outermost
first, joined with `.`.

An empty member is the self form (§1), in every alphabet: that much is shared. For Go, TypeScript and Rust,
and only for them, removing the trailing `#` yields the plain repository-relative path in both directions with no
other conversion — this holds only because their unit is itself spelled as a repository-relative
path (§2). It does not hold unscoped: a Python dotted module and a C# namespace are not
repository-relative paths, so stripping the trailing `#` from a Python or C# self glyph does not
yield one. This direction is exposed as `UnitPath()` on the parsed `Glyph`, which answers the path
from the unit half and reports whether the glyph's alphabet spells units as paths at all, so no
consumer performs the strip itself.
A TypeScript or Rust glyph's path is the file, where a Go glyph's is a directory.

**Go.** `Name` for a package-level `func`, `type`, `const` or `var`; `Type.Name` for a method or an
interface method. The receiver type is half the key — `dualHandler.Handle` and
`durableHandler.Handle` are two glyphs — and whether it is a pointer receiver is not part of it.
Go has no nesting and no overloading, so a member never has more than one `.` and never has
parentheses. Type parameters are not part of a glyph: `Box[T]` is `Box` (Go does not allow `Box`
and `Box[T]` to coexist). `func init()` may occur many times per package and Go gives them no
individual identity, only an order: `internal/logger#init` is one glyph, and with several `init`
functions it resolves `multipart`, every one returned in run order (file order, then line).

**Python.** `name` for a module-level `def`, `async def` or `class`; `Class.name` for a method.
The owner chain runs outermost first through classes and defs, so nested classes chain, `Beta.Inner.handle`,
and a def nested in a def or a method is a symbol too: `run.helper`, `Widget.draw.inner`.
Compound-statement blocks (`if`, `elif`, `else`, `try`, `except`, `finally`, `with`, `for`, `while`, `match`) are transparent to scope.
Every unit segment and member component is an identifier that is not a hard keyword:
`Widget.class` and a unit `app.def` are rejected, while the soft keywords `match`, `case`, `type` and `_` are identifiers (`app.shapes#match.case`).
No overloading, so no parentheses. A `def` decorated with
`@typing.overload` is a typing declaration of the implementation that follows it, not a second
symbol: the stubs and the implementation are parts of one symbol and resolve `multipart`.
A decorator `@overload`, or a dotted one ending in `.overload`, marks a stub.
Stubs with no implementation in their scope are the symbol by themselves.
A second implementation after the stubs makes the name `ambiguous`.
A `def` named `N` decorated `@N.<attr>`, such as `@N.setter` or `@N.deleter`, after a declaration of `N` in its scope is a part of `N`,
so a property and its accessors resolve `multipart`.
Both rules read the decorator's spelling only: a user decorator named `overload` makes a stub, and `@N.register` on a `def` named `N` makes a part.
Any other redefinition of a name in one scope, such as the two branches of an `if`, is `ambiguous`.

**TypeScript.** `Name` for a `class`, `interface`, `type`, `enum`, `namespace`, `function` or a `const`, `let` or `var` declarator
at the top of a file or in a namespace body, with `export` and `declare` looked through.
`Owner.Name` for a member of a class, an interface or an enum: `src/a.ts#Cart.add`.
The owner chain runs outermost first through namespaces, classes, interfaces and enums.
A dotted `namespace A.B` is two symbols, `A` and `A.B`, each spanning the whole statement: `src/a.ts#A.B` is the inner one.
Every unit segment follows §2 and every member component is an identifier:
a letter, `$` or `_`, then letters, digits, `$` and `_`.
Reserved words are identifiers, since TypeScript admits them as member names: `src/a.ts#Store.default`, `src/a.ts#$store`.
No parentheses: overloads are one runtime symbol, so a glyph never carries a parameter list or type parameters,
and `src/a.ts#Cart.add(number)` and `src/a.ts#Cart.2d` are rejected.
Declarations TypeScript merges into one symbol share one glyph and resolve `multipart` (§5).

**Rust.** `name` for an item at the top of a file or in an `extern` block there;
`mod.name` for one in an inline `mod` body;
`Owner.name` for an item of a trait or an `impl` block.
The owner chain runs outermost first through inline modules, traits and impl self types: `src/lib.rs#x.Parser.parse`, `src/ring.rs#Ring.push`.
An `impl` block's items are owned by its self type, the last segment of the type's path.
The self type drops its generic arguments when each is a lifetime or the bare name of a type or const parameter the `impl` declares:
`impl<T> crate::buf::Ring<T>` owns its items as `Ring`.
Otherwise it keeps the whole list in its canonical spelling, parameters included:
`impl Slot<u8>` owns its items as `Slot<u8>`, `impl<T> Pair<T, u8>` as `Pair<T,u8>`, and `impl<T> Slot<Vec<T>>` as `Slot<Vec<T>>`.
A parameter kept this way is spelled as written, so `src/a.rs#Pair<T,u8>.swap` renames with it.
The spelling follows from the `impl` header alone, never from what else the file declares.
A trait impl appends the trait, the last segment of its path, as a qualifier after the self type: `src/token.rs#Token.Display.fmt`.
The self type follows the same rule there: `impl Display for Slot<u8>` gives `src/a.rs#Slot<u8>.Display.fmt`.
The qualifier always keeps its generic arguments in their canonical spelling, `src/a.rs#Error.From<io::Error>.from`, which keeps `From<io::Error>` and `From<ParseIntError>` apart.
A trait impl on a reference has the reference in its self type, without its lifetime:
`impl Display for &Token` gives `src/token.rs#&Token.Display.fmt`, and `impl Display for &'a mut Token` gives `src/a.rs#&mut Token.Display.fmt`.
Generic arguments stand only in the two components before the name, the self type and the qualifier;
a `<` in any other component is rejected, with the bare name as the fix.
A `&` stands only at the start of a self type that a qualifier follows, since Rust allows an impl on a reference only for a trait.
The canonical spelling, `CanonicalRustType` (§6), removes comments and whitespace except one space between two adjacent words,
removes every lifetime with the `,` or `+` that joins it, removes a `for<...>` binder and a `<>` list left empty,
spells a raw identifier without its `r#`, and keeps everything else as the source writes it:
`From<&'a str>` is `From<&str>`, and `From<fn() -> u8>` is `From<fn()->u8>`.
`Parse` rejects a self type or a qualifier not in this spelling and names the canonical spelling as the fix.
It reads no source, so it accepts `src/a.rs#Ring<T>.push`, which only an `impl` that declares no parameter `T` gives.
A blanket `impl<T: Bound> Tr for T` is owned by `T` as written, so `src/a.rs#T.Tr.method` renames with the type parameter.
An impl on a type that is neither a type path nor a reference to one, such as a slice, a tuple, `&[u8]` or `&&Token`, has no glyphs.
An impl in another file than its type keeps its items in its own file's unit.
A static in a `thread_local!` call is named as one standing in the call's place: `src/a.rs#COUNT`, `src/lib.rs#x.COUNT`.
A `macro_rules!` macro's name ends in `!`, and only the last component may: `src/a.rs#vec_of!`, `src/lib.rs#x.helper!`.
A raw identifier is never part of a glyph, since Rust reads `r#type` and `type` as one identifier:
`src/a.rs#Lexer.type` is the glyph, and `src/a.rs#Lexer.r#type` is rejected with the bare spelling as the fix.
Every unit segment follows §2 and every member component is an identifier: a letter or `_`, then letters, digits and `_`, and not `_` alone.
Reserved words are identifiers, since a raw identifier admits them.
No parentheses and no type parameters on a name: `src/a.rs#run()` and `src/a.rs#Ring.push<T>` are rejected.
Rust has no overloading and no merging, so several declarations of one glyph are `ambiguous` (§5).

**C#.** `Type.Name` for members, nested types chain, `Outer.Inner.Name`. **A method, constructor,
finalizer, operator or indexer always carries its parameter types**, in parentheses (brackets for an
indexer), comma-separated, no spaces: `Renderer.Draw(int)`, `Renderer.Draw(int,string)`,
`Renderer.Draw()`, `Renderer.Renderer(Box)` for a constructor. Parameter *names*, default values
and attributes are never included; parameter modifiers are, since they distinguish overloads:
`Draw(ref int)`, `Draw(out Box)`, `Draw(params string[])`, `Draw(scoped ref Span<int>)`.
Properties, fields, events and types have no parentheses, since they cannot be overloaded.

Every parameter type is written in one canonical spelling, so that the files of a partial method
and two authors of one call cannot spell one signature two ways:

- whitespace is removed, except one space between two adjacent word tokens (`ref int`, `this Box`);
- every modifier is kept (`ref`, `out`, `in`, `params`, `this`, `scoped`, `ref readonly`);
- the `global::` qualifier is removed;
- a built-in type alias is replaced by its keyword, bare or `System.`-qualified, at any depth
  (`Int32` and `System.Int32` become `int`, `String` becomes `string`, `List<System.Int32>`
  becomes `List<int>`); only a whole dotted name is replaced, so `MyInt32`, `Foo.Int32`,
  `Outer<int>.String` and `Ext::Int32` stay,
  and a name with an arity suffix or type arguments is no alias, so `Single<>` and `Single<T>` stay;
- tuple element names are dropped: `(int a, string b)` is `(int,string)`;
- everything else is as the source writes it: no qualification is added or removed, and a nullable
  `?` is kept (`List<Pane>`, not `System.Collections.Generic.List<Pane>`).

`Parse` rejects a type that is not in this spelling, `Draw(Int32)`, and names the canonical
spelling as the fix; a parameter that still carries its name or default value, `Draw(int a)`, is
rejected the same way. A spelling no strategy mints is a syntax error with its fix, never a silent
`not_found`.

Generic arity is part of the name, because `Foo`, `Foo<T>` and `Foo<T,U>` are three types in one
namespace. It is written the way C#'s own `typeof` writes an open generic type — commas only, no
parameter names: `List<>`, `Dictionary<,>`, and `Draw<>(T)` for a generic method, whose parameter
types are written as declared. The other members C# can declare are spelled as C# spells them:

- an indexer, `Renderer.this[int]`, with its parameter list in brackets;
- an operator, `Box.operator +(Box,Box)`, the operator token taken verbatim (`operator <`,
  `operator >>`, `operator ==`), and `Box.operator checked +(Box,Box)` for a checked one;
  the compound assignment operators of C# 14 are covered too, `Box.operator +=(int)` and `Box.operator checked +=(int)`;
- a conversion operator, `Box.implicit operator int(Box)` or `Box.explicit operator int(Box)`,
  with `checked` after the keyword for a checked one and the target type canonical, qualified or
  not (`implicit operator System.Text.Rune(Box)`);
- a finalizer, `Renderer.~Renderer()`;
- a static constructor, `Renderer.static Renderer()`, beside the instance constructors
  `Renderer.Renderer()`, so the two parameterless constructors are two glyphs.

A `@` is written only where C# needs it: before a reserved keyword (`Renderer.@class`). A `@`
before any other identifier is rejected, and the bare spelling is the glyph.
The same holds inside a type: `void Draw(@Foo f)` is `Draw(Foo)`.

An **explicit interface implementation** carries its interface as a qualifier. The interface type,
canonicalised with its type arguments, is appended to the owner chain as its dotted components:
`int IProvider<A>.Value { get; }` inside `Renderer` is `Renderer.IProvider<A>.Value`, and
`void System.IDisposable.Dispose()` is `Renderer.System.IDisposable.Dispose()`. The type arguments
keep `IProvider<A>.Value` and `IProvider<B>.Value` apart.
An operator takes the qualifier too:
`static Box IAdd<Box>.operator +(Box a, Box b)` inside `Box` is `Box.IAdd<Box>.operator +(Box,Box)`.
*Known:* the qualifier reads like a nested type, so the two can collide. When `Renderer` declares a
nested interface `IHandler` with a method `Handle()` and also implements `IHandler.Handle()`
explicitly, both spell `Renderer.IHandler.Handle()`. The glyph resolves `ambiguous` and nothing is
chosen; `expand` of `Renderer.IHandler` lists both. quarry produces each string unambiguously
from the grammar, but a reader of the string cannot tell which is meant.

A member of a C# 14 **extension block** carries the block as the last component of its owner chain:
`extension`, the block's arity suffix, and its receiver's type in parentheses, spelled as a parameter type.
`int Len() => s.Length` in `extension(string s)` inside `Ext` is `Ext.extension(string).Len()`,
and `int Count()` in `extension<T>(List<T> list)` is `Ext.extension<>(List<T>).Count()`.
The receiver's name is left out, so the members of `extension(string)` and `extension(string s)` share one owner chain.
The block itself has no glyph.

The parentheses are always present, not only when an overload exists, because a name-only glyph
would stop being unique the day someone else adds an overload — and then nothing says which of the
two the old glyph meant. With the parameter types always present, `Draw(int)` is the same glyph
before and after `Draw(double)` appears.

*Open, C# only:* a method with many parameters yields a long glyph. Measured against a real C#
repository's parameter-count distribution before anything is done about it. If a cap is ever
adopted it is the first N parameter types plus a short hash of the complete canonical list,
with N fixed by this document — never abbreviations of type names, which are unreadable and not
unique. Since the full list is what any hash would be computed from, adopting a cap later changes
nothing already written.

Which declarations get a glyph:

| language | glyphed | not glyphed (today) |
|---|---|---|
| Go | package-level `func`, `type`, `const`, `var`; methods; interface methods | struct fields, local declarations, declarations named `_` |
| Python | `class`, `def` and `async def` at module level, in a class and in a def, nested defs and overload stubs included, through compound-statement blocks | assignments, class-level attributes, lambdas, comprehensions, `type` statements |
| TypeScript | `class`, `interface`, `type`, `enum`, `namespace` and `module` named by an identifier or a dotted name, functions and function signatures, and `const`, `let` and `var` declarators named by an identifier, at the top of a file or in a namespace body; methods, constructors, accessors and fields of a class, method and property signatures of an interface, and enum members, named by an identifier | declarations inside function bodies and non-namespace blocks, destructuring declarators, class and object expression members, object-literal type members, call, construct and index signatures, constructor parameter properties, private-name, computed, string and numeric member names, an anonymous `export default`, and `declare module "x"` and `declare global` blocks |
| Rust | `struct`, `enum`, `union`, `trait`, `type` alias and inline `mod` with a body, functions and function signatures, `const`, `static` and `macro_rules!` macros, at the top of a file, in an inline module body or in an `extern` block; functions, function signatures, associated `const` and associated types of a trait body or an `impl` block; the statics of a `thread_local!` call at the top of a file or in an inline module body | declarations inside function bodies and other blocks, items in or generated by any other macro call, `mod x;` without a body, `use` and `extern crate` declarations, enum variants, struct and union fields, an anonymous `const _`, and the items of an impl whose self type is neither a type path nor a reference to one |
| C# | types at any nesting depth (class, struct, interface, enum, record, record struct, delegate); methods, finalizers, instance, static and primary constructors, properties and a record's positional parameters, fields (one per declarator), constants and enum members, events, indexers, operators and conversion operators, the members of a C# 14 `extension` block included | locals, lambdas, local functions, accessors, an `extension` block itself, a class or struct primary constructor's parameters, and any member declared in a namespace body or the compilation unit outside a type |

A Go parse error lying wholly inside the block body of a function, method or function literal, whose own braces parsed,
leaves the file whole, since no glyph comes from such a body; any other parse error makes the file `lossy`.
The pinned grammar, tree-sitter-go v0.25.0, takes only a type as `new`'s operand, where Go 1.26 admits any expression, as in `new(in.Hub.MaxRuns)`.
The grammar therefore parses a copy of the file in which each call of the builtin `new` is renamed to an ordinary call of the same length,
unless its operand is a type that only `new`'s own rule parses, such as `*[]int`.
Such an operand opens with `[`, `map`, `struct`, `chan`, `func`, `interface` or `<-chan`,
after any leading `*` and any `(` that encloses the rest of it.
A `new` whose operand is an expression that opens that way, such as `new(func() int { return 1 }())`, still raises a parse error.

A Python glyph's kind is `type` for a class, `method` for a def in a class body and `function` for any other def.
A span starts at the first decorator, or at the `#` comment block directly above it, or above the `def` or `class` when it has none.
A blank line ends the block, and so does a comment that trails code, a comment indented deeper than the declaration, or a shebang.
Such a comment is not the symbol's doc, which is its docstring.
Any parse error makes a Python file `lossy`, one inside a function body included.

A TypeScript glyph's kind is `type` for a class, interface, type alias, enum and namespace, and `function` for a function,
a function signature, and a declarator whose value is a function expression or an arrow function.
A class or interface method is `method`, a class `constructor` is `constructor`,
and a `get` or `set` accessor and an interface property signature are `property`.
A class field is `field`.
Any other declarator is `const` for `const` and `var` for `let` and `var`, and an enum member is `const`.
A span starts at the first decorator, or at the `export` or `declare` keyword, and a later declarator of one statement starts at its own name.
A `/** */` comment directly above the span is the symbol's doc and moves its start up to the comment.
Other comments may stand between the two, such as an `// eslint-disable-next-line`, but no blank line.
A later declarator of one statement takes no doc.
A parse error lying wholly inside the body of a function, method, accessor, constructor or arrow function,
whose own braces or parentheses parsed, leaves the file whole, since no glyph comes from such a body;
any other parse error makes the file `lossy`.
The pinned grammar, tree-sitter-typescript v0.23.2, cannot parse an import type as a call's type argument,
as in `importOriginal<typeof import("./a")>()`, so a file writing one outside a function body is `lossy`.
It takes `accessor` after another modifier, as in `static accessor s = 1`, for the field's name.
When a file does not parse whole, it therefore parses a copy in which spaces replace that keyword, and the file stays whole.

A Rust glyph's kind is `type` for a struct, enum, union, trait, type alias and inline `mod`, and for an associated type,
and `function` for a function and a function signature, which is `method` in a trait body or an `impl` block.
A `const` is `const`, a `static` is `var`, and a `macro_rules!` macro is `macro`, the kind word only Rust emits.
A span starts at the first outer attribute or outer doc comment of the run above the item, whichever comes first,
and the doc comments of that run are the symbol's doc.
Plain comments and blank lines may stand within the run and between it and the item, since Rust reads past them;
a plain comment above the run is outside the span.
A parse error lying wholly inside the block body of a function or method, whose own braces parsed, leaves the file whole,
since no glyph comes from such a body; any other parse error makes the file `lossy`.
A path the unit alphabet cannot spell, and a minted id that does not parse, make it `lossy` too.
A macro invocation's arguments and a `macro_rules!` definition's rules are token trees to the grammar, so unexpanded macro syntax raises no parse error.
A `thread_local!` call, also spelled `std::thread_local!` or `::std::thread_local!`, is the exception:
the grammar parses a copy in which its statics stand as items, with every offset unmoved,
so a parse error in one makes the file `lossy` as in any other static.
The pinned grammar, tree-sitter-rust v0.24.2, cannot parse `safe fn` or `safe static` in an `extern` block,
so a file writing one is `lossy`.

A C# glyph's kind is one of `type`, `method`, `constructor`, `property`, `field`, `const`, `event`,
`indexer` or `operator`.
A Go glyph's kind is one of `function`, `method`, `type`, `const` or `var`.
The parameter list of a class, struct, record or record struct is its primary `constructor`,
so `record Pair(int Left, int Right)` has the glyph `Pair.Pair(int,int)`.
A record's positional parameter, a `params` one included, is also a `property` unless the declaring part of the record declares a member of the same
name, and one inherited from a base record is still listed. A declaration whose minted glyph does
not parse, such as a type named with a combining mark, which C# admits and the alphabet's letter,
digit and `_` rule does not, gets no glyph, and its file is reported `lossy`.

Every branch of a C# `#if` block that holds whole declarations, attributes or enum members counts, whatever its condition.
The pinned grammar, tree-sitter-c-sharp v0.23.5, cannot parse a block that splits a declaration or a statement,
nor a directive such as `#pragma` on a last line without a line break.
When a file does not parse whole, the grammar therefore parses a copy in which such a block has its directives,
and every branch but the first, replaced by spaces of the same length.
A block inside a member's body, a base list, an attribute or a modifier list costs no glyph, and the file stays whole.
One around `static` leaves the file `lossy`, because `static` is part of a static constructor's glyph.
A block that reaches into a declaration's type, name or parameters, such as two alternative method heads over one body,
gives the glyph of its first branch alone, and the file is reported `lossy`.
The pinned grammar cannot parse the declaration of a compound assignment operator either, such as `operator +=`,
so it parses a copy in which a space replaces the `=`.
The glyph takes the operator from the file itself, and the file stays whole.
It knows no `extension` block, so the copy opens one as a class of the same length,
unless the file declares a type named `extension`, whose constructor is spelled like such a block.
It cannot parse a null-conditional assignment such as `p?.T = 1`,
so when a file does not parse whole, a space replaces the `?` in the copy.
The file stays whole in both cases.

## 4. What a glyph does not carry

File, line, column, kind, return type, visibility, build tags, doc. All of those are answers, not
addresses: quarry returns them for a glyph, and they change while the glyph does not.

A glyph survives every edit that does not rename the symbol, move it out of its unit, or (C#)
change its parameter types. In Go that includes moving a method to another file in the same
package. A rename is a new glyph, by design: the glyph is the name, and a plan's `Rename` card is a
pair of glyphs, old and new. Moving a symbol to another unit is likewise a new glyph.

A glyph may name a symbol that does not exist yet. `resolve` answers `not_found` until it is
written, then `found`; a `Create` card's done-check is exactly that transition.

Every element of every alphabet is chosen to be syntactic: a directory, a `package` or
`namespace` declaration, a receiver or enclosing type as declared, a parameter type in its
canonical spelling.
Nothing requires a type checker, which is what lets a tree-sitter parse produce every glyph in a
repository. That is tested: the `TestRoundTrip` tests in `internal/engine` walk a whole repository per
language and check that every declaration `toc` lists resolves back to exactly its own span.

## 5. Resolution

Given a glyph, quarry parses the unit's source as it is at that moment — no index, no cache, no
daemon — and returns every declaration whose unit, owner chain, name and (C#) parameter types
match. Results are ordered by file and then by start line, so the answer is deterministic.

A C# glyph needs one more step, because C# does not tie a namespace to a directory. Each call that
holds a target parsing as a C# glyph scans the repository's `.cs` files once, under the same ignore
set the walk applies and never following a symlink, so a gitignored file's namespace and symbols
are left out. The scan is a local of that call: each file is read at most once and nothing is kept
afterwards. A call with no C# target scans nothing. A C# unit is found when some file declares it,
and a declared namespace declares every prefix of itself: `namespace A.B;` declares `A.B` and `A`.
The unit `global` is found whenever the scan sees a `.cs` file.

A Python glyph needs a listing instead, because a module's unit comes from its path and the `__init__.py` files above it (§2).
Each call that holds a target parsing as a Python glyph lists the repository's `.py` paths once, under the same ignore set and never following a symlink,
and computes each path's unit.
It parses only the files whose unit a target names, each at most once, and keeps nothing afterwards.
A call with no Python target lists nothing.
A Python unit is found when some file mints it; a module and a package, `a/b.py` beside `a/b/__init__.py`, can both mint `a.b`.

A TypeScript glyph needs no listing, because its unit is the file's path: a lookup parses the one named file and nothing else.
It is answered in every repository, whether or not the repository holds TypeScript files.
A unit is found when its file counts (§2).
A member glyph of a gitignored file, or of one behind a symlink, answers `not_found` with `unit: not_found`.
That file's self glyph is still answered, as its Go path self glyph.

TypeScript merges the declarations of one name in one file into one symbol in these forms, and the glyph resolves `multipart`:

- overloads with at most one implementation, and a `get` and a `set` accessor;
- several declarations of one interface, namespace or enum;
- a class, a function or an enum merged with namespaces, and a class merged with interfaces;
- a class beside functions declared with no body, as `declare class Widget` and `declare function Widget(): Widget`;
- an interface or a type alias merged with namespaces;
- a function, or a `const`, `let` or `var` declarator, beside a type alias or an interface, since a type and a value never collide;
- members declared in several parts of a merged interface, or in both a class and an interface merged with it;
- a static and an instance member of one class, since the two live on different objects.

Any other set of several matches, such as two implementations of one function or of one instance method, is `ambiguous`.
A member of an owner that is declared several times without merging is not a part.

A Rust glyph needs no listing either: a lookup parses the one named file and nothing else, and answers in every repository, whether or not it holds Rust files.
A unit is found when its file counts (§2), and a file that does not count is answered as for TypeScript.
Rust has no declaration merging, so a Rust glyph is never `multipart`: it answers `found`, `ambiguous` or `not_found`.
An item repeated in one file under different `#[cfg]` attributes is `ambiguous`.
So is a method name declared by two impls whose self types and traits spell one glyph,
because they differ only in a path prefix, a lifetime or the bounds on a parameter:
`impl a::Ring` and `impl b::Ring` both own `Ring.push`.
`expand` of a type, a trait or an inline module lists the members declared in that file only, trait-qualified ones included.
A type's members include those of its impls with concrete generic arguments, so `Slot` lists `Slot<u8>.empty`,
but not those of an impl on a reference to it.

| status | meaning |
|---|---|
| `found` | exactly one declaration |
| `multipart` | one symbol the language lets be declared in several places: Go `init`, a C# `partial` type or member, a Python property and its accessors, a Python `def` and its overload stubs. Every part is returned. In C#, this holds for types, methods, properties, indexers, events and constructors when every match carries the `partial` modifier and all are of one kind. In Python, it holds when the matches are one first declaration and its `@N.<attr>` parts, or overload stubs with at most one implementation after them (§3). In TypeScript, it holds when they are one first declaration and the declarations merged with it (above) |
| `ambiguous` | several *different* declarations match: Go build-tag duplicates, a C# non-partial duplicate such as the two branches of an `#if`/`#else`, a C# member glyph that an explicit interface qualifier and a nested type both spell (§3), a Python name defined twice in one scope or in both files minting one unit, a TypeScript name declared several times without merging, a Rust item declared several times in one file such as under different `#[cfg]` attributes, any match in a Go unit `p_test` when the directories `p` and `p_test` both exist (§2), or a match in several alphabets (below). The candidates are returned, with their files; nothing is chosen |
| `not_found` | no declaration matches. A C# method glyph without parentheses is `not_found`, not "all overloads". The answer also says whether the unit exists: `unit: found` when the directory, module, namespace or file is there and only the member is missing, `unit: not_found` otherwise. A Create card needs the first; a misspelled unit gives the second |

C# parameters are part of the match. A glyph without parentheses matches only a declaration that
has no parameter list (a type, property, field or event), so `Renderer.Draw` matches no method; a
glyph with empty parentheses, `Renderer.Draw()`, matches only a parameterless declaration; and a
parameter list matches element by element. Go glyphs carry no parameters, so Go matching is
unchanged.

A member glyph's `not_found` with `unit: found` carries `incomplete` when some file of the unit was not read whole:
the repository-relative paths, in order, of the unit's files that are `lossy`, not valid UTF-8 or unreadable.
A self glyph's answer never carries the key.
Any of them may declare the target, so the name is free only when the key is absent.
`expand` carries the key as `resolve` does.
The files of a unit are those of its Go directory, its Python module or its TypeScript or Rust path,
and for C# the files declaring something in the namespace.
A `lossy` C# file counts toward every namespace it declares and each prefix of one.
A file whose package or namespace could not be read counts by where it stands:
a Go file toward its directory's package, and toward the external test package too when it is a `_test.go` file,
and a C# file toward the namespaces of the `.cs` files in its directory.
A `.cs` file that is unreadable or not valid UTF-8, with no parsed `.cs` file in its directory belongs to no unit and is not listed.

The four statuses above are a closed vocabulary a caller can check, not a set of strings to compare
against ad hoc. An absent status names a pre-resolution rejection of the target string itself,
never a resolution outcome.

Resolution never guesses. There is no fuzzy matching, no case folding, no "did you mean". A glyph
that does not resolve is `not_found`; a caller that wants to see what exists asks `toc` or
`expand`.

In a repository with more than one language the glyph is tried against every alphabet that parses it, Go, C#, Python, TypeScript and Rust, and each accepting alphabet answers on its own.
A Go unit that is a single path segment can spell the same string as a C# namespace: the directory `Norce.Models` and the namespace `Norce.Models` both give `Norce.Models#Foo`.
A Python module can spell it too.
If one alphabet matches, its answer stands, exactly as it would in a repository of one language.
If several match a member glyph, the answer is `ambiguous` with the candidates of each, each marked by `language`.
If several match a self glyph, the answer is `ambiguous` with no candidates or listings and a `languages` list naming them in name order.
If none matches, the answer is `not_found`, with `unit: found` when any accepting alphabet found the unit.
There is no language prefix in the glyph to prevent this: the case is rare, and a prefix would be a second spelling.
`expand` applies the same rule to its target, with the raw match sets of the matching alphabets as the candidates.

One exception keeps a package's directory addressable.
When the Go alphabet finds the self glyph `p#` as the directory `p` and the one file minting the Python unit `p` is `p/__init__.py`, the Python answer drops out,
so a flat-layout package's `mypkg#` answers the directory listing.
The other alphabets still merge: a C# namespace `p` makes `p#` `ambiguous` with `languages`.
A package self glyph the Go alphabet does not find as that directory, such as a nested `a.b#` or a `src/`-layout `mypkg#`, answers its `__init__.py` listing.

A target only the Python alphabet parses, such as `a#A.B.int`, is answered by Python alone in a repository holding a `.py` file, so it can be `not_found` with `unit: not_found`.
In a repository with no `.py` file it is rejected as it would be without Python.
Two bounds follow.
In a repository holding `.py` files, a target only Python spells answers `not_found` where it would be rejected without them.
In a repository with no `.py` file, a Create of the first Python module whose glyph only Python spells is rejected until a `.py` file exists.

A unit holding a `/` is parsed by both Go and TypeScript, so `src/cart.ts#Cart` is also read as a member of the Go directory `src/cart.ts`.
No such directory exists, and TypeScript's answer stands.
A root-level unit such as `cart.ts` is also a valid C# namespace and Python module, so `cart.ts#Cart` beside a C# namespace `cart.ts` is `ambiguous`,
with each candidate's `language`.
The TypeScript self glyph `src/cart.ts#` and the Go path self glyph of the same file are one file:
when the Go alphabet lists exactly that file, the TypeScript answer drops out, so the file answers once.

A target only the TypeScript alphabet parses, such as `src/a.ts#$store` or `internal/x.ts#A.B.C`, is answered by TypeScript alone in every repository,
so it can be `not_found` with `unit: not_found`, where it would be rejected without TypeScript.
When Python and TypeScript are the only alphabets that parse a target and no `.py` file counts, Python's answer is dropped:
`cart.ts#Store.default` answers `not_found` from TypeScript alone.

A unit holding a `/` is parsed by Go and Rust too, so `src/ring.rs#Ring` is also read as a member of the Go directory `src/ring.rs`.
No such directory exists, and Rust's answer stands.
A root-level unit such as `lib.rs` is also a valid C# namespace and Python module, so `lib.rs#run` beside a C# namespace `lib.rs` is `ambiguous`,
with each candidate's `language`.
The Rust self glyph `src/ring.rs#` and the Go path self glyph of the same file are one file:
when the Go alphabet lists exactly that file, the Rust answer drops out, so the file answers once.
A target only the Rust alphabet parses, such as `src/a.rs#vec_of!`, is answered by Rust alone in every repository,
so it can be `not_found` with `unit: not_found`, where it would be rejected without Rust.
When Python and Rust are the only alphabets that parse a target and no `.py` file counts, Python's answer is dropped, as for TypeScript.

A target that no alphabet parses is rejected with one parse error; Python and TypeScript add no reason of their own.
It is Rust's when the unit half is a valid Rust unit, ahead of C#'s, so `a.rs#run(Int32)` is told that a Rust member has no parameter list.
Otherwise it is C#'s when the unit half is a valid C# unit and the member holds a character outside Go's member alphabet (`(`, `[`, `<`, `~`, `@` or a space), so `Foo.Bar#Draw(Int32)` is told its canonical spelling.
It is Go's otherwise, so `a/b#Draw(int)` keeps Go's reason.

`toc` takes paths; `resolve` takes glyphs. A bare repository-relative path handed to `resolve` is
rejected pre-resolution, with a message naming the fix — append the trailing `#` to make it a self
glyph. A self glyph answers with the listing `toc` gives for that path, without symbols, and the
same four statuses above: `found` with the listing, or `not_found`. That is how a whole file — an
HTML viewer, a Markdown page — is a plan target with the same checks as a symbol.

A C# self glyph names a namespace, which spans directories, so its listing is a list.
`Ns#` is `found` exactly when some file declares `Ns`, and the answer carries `listings`: one directory answer per directory with a file holding a symbol in `Ns`, in path order, each reduced to those files and listed without symbols.
A declared namespace with no symbol directly in it, such as `A` when only `A.B` holds symbols, is `found` with `listings: []`.
The `listing` key is absent.
An undeclared namespace is `not_found` with `unit: not_found`.

A Python self glyph names a module, which is a file.
`a.b#` is `found` with the `listing` of the one file minting `a.b`, the answer `toc` gives for that file without symbols.
When several files mint it, the answer is `ambiguous` with `listings`, one file answer per minting file in path order.

A directory named like a namespace makes the self glyph collide: `Norce.Models#` is both the Go path self glyph of the directory `Norce.Models` and the C# self glyph of the namespace, so it resolves `ambiguous`.
The way out is to name the file or a member: a path self glyph spelled with the file, `Norce.Models/Foo.cs#`, which only the Go unit alphabet spells, or a member glyph such as `Norce.Models#Foo`.

`name` is the maker verb: given a unit plus a declaration head, it predicts the id and kind that
declaration will get once it is actually written, without reading the repository. On a call to
`resolve` or `name` that returns answers at all, there is one answer per input, in argument order,
with the input echoed verbatim on every answer — including a rejection — and a repeated input is
answered once per occurrence. `resolve` can fail the entire call instead of answering: an engine
failure then returns no answers at all, never a partial or padded slice, while a malformed target
taints only its own answer; `name` has no such path and never fails batch-wide.

`name --lang csharp` takes a unit that parses as a C# unit, an owner chain and a head, and reads no repository.
It shells the head in its unit's namespace and one `class` per owner component, or one `extension` block for a last component that names one.
It completes the head by appending nothing, then `;`, then ` {}`, taking the first completion that parses without error.
When none does, it tries the innermost owner as an `enum`, so owner `Color` and head `Blue = 2` give `Color.Blue`, kind `const`.
Bound: `int Blue` is a field head, so it is predicted `field` under an enum owner too.

`name --lang python` takes a unit that parses as a Python unit and a head, and reads no repository.
It shells the head in one `class <owner>:` per owner component, outermost first, indenting every line of the head four spaces per level.
It appends the colon when the head's last line lacks one and gives the head a `...` body.
Decorator lines stay in the shelled text, and an `@overload` head answers the glyph its stub shares with the implementation.
It answers `invalid_container` for a unit that is not a Python unit, for an owner component that is not an identifier (`A(B)`),
and when the minted owner chain differs from the requested one.
It answers `parse` for a head that does not parse in its shell, and `several_declarations` for one that declares several.
Bound: an owner is always shelled as a class, so a def whose owner is a def is predicted kind `method` where extraction says `function`; the id is exact.

`name --lang typescript` takes a unit that parses as a TypeScript unit, an owner chain and a head, and reads no repository.
It completes the head by appending ` {}`, and failing that `;`, taking the first completion that parses without error.
A completion goes ahead of a `//` comment on the head's last line.
It shells the completed head in its owners: each owner but the innermost as `namespace <owner> { }`.
The innermost is tried as `class <owner> { }` first, and as `namespace <owner> { }` when the class shell yields a parse error or no glyphed declaration.
A `.tsx` unit parses with the TSX grammar, any other with the TypeScript grammar.
It answers `invalid_container` for a unit that is not a TypeScript unit, for an owner component that is not an identifier,
and when the minted owner chain differs from the requested one once the components a dotted `namespace` or `module` head's name holds before its last are dropped from the chain's end;
`several_declarations` for a head that declares several, the names of one dotted head not counting as several;
`parse` when no shell parses with either completion;
and `no_declaration` when one parses but yields no glyphed declaration.
Owner `Cart`, head `add(x: number): void` and unit `src/a.ts` give `src/a.ts#Cart.add`, kind `method`;
head `namespace A.B` with no owner gives `src/a.ts#A.B`, kind `type`.
Bound: an owner is shelled as a class or a namespace, never an interface or an enum,
so a property head under an interface owner is predicted `field` where extraction says `property`,
a `constructor` head there is predicted `constructor` where extraction says `method`,
and a member head under an enum owner is predicted `field` where extraction says `const`; the id is exact.

`name --lang rust` takes a unit that parses as a Rust unit, an owner chain and a head, and reads no repository.
It completes the head by appending ` {}`, and failing that `;`, taking the first completion that parses without error.
A completion goes ahead of a `//` comment on the head's last line.
A head with no owner is parsed as completed, with no shell.
Otherwise it tries these shells, and answers from the first that parses without error and mints a glyphed declaration whose owner chain equals the requested one:

- the impl shell: the outer owners as `mod <owner> { }` and the innermost as `impl <owner> { }`;
- the trait-impl shell, tried only when the chain has at least two owners: the outer owners as `mod`, and the last two as `impl <last> for <second-to-last> { }`;
- the module shell: every owner as `mod <owner> { }`.

The order follows Rust's lint-enforced naming convention for the innermost owner.
An owner whose first character is a lower-case letter or `_` is tried with the module shell first, then the impl shell and the trait-impl shell.
Any other owner is tried with the impl shell, the trait-impl shell and then the module shell.
It answers `invalid_container` for a unit that is not a Rust unit, for an owner chain §3 does not spell, such as one with generic arguments ahead of its last two components or a reference with no trait after it,
and when a head mints its declarations only outside the requested owner;
`several_declarations` for a head that declares several;
`parse` when no shell parses;
and `no_declaration` when no shell mints a glyphed declaration.
Owner `Token`, head `fn fmt(&self, f: &mut fmt::Formatter) -> fmt::Result` and unit `src/a.rs` give `src/a.rs#Token.fmt`, kind `method`;
owner chain `Error.From<io::Error>` and head `fn from(e: io::Error) -> Self` give `src/a.rs#Error.From<io::Error>.from`.
Owner `Slot<u8>` is shelled as `impl Slot<u8> { }`, and owner chain `&Token.Display` as `impl Display for &Token { }`.
No shell declares a type parameter, so an owner's generic arguments are read as concrete:
the owner of an item in `impl<T> Slot<T>` is given as `Slot`.
A head that is a whole `thread_local!` call with one static gives that static's glyph.
Bound: the naming convention is a lint, not a rule, and no shell builds a trait body.
A `fn` head under a CamelCase module owner is predicted `method` where extraction says `function`,
one under a snake_case type owner is predicted `function` where extraction says `method`,
and a head under a trait owner gets the kind an impl would mint; the id is exact.

A `#` in any path segment is an explicit error at both verbs — `toc` and `resolve` alike reject it,
never reclassifying the target as the other kind. This sits beside an asymmetry that is not a
contradiction: the contract above governs what a caller may *name*, while the walk's own
spellability rule (§2's unit corner cases; `internal/engine/walk.go`'s `unitSpellable`) governs
what it may *mint* — so a directory whose own name happens to carry a `#` is still listed when it is
encountered below a listed target, even though naming it directly as a resolve or expand target is
rejected. Its files whose unit comes from their path are listed without symbols; a C# file keeps its
symbols, since its unit is its namespace.

The repository root cannot be addressed by `resolve` at all: a lone `#` fails as an empty unit, and
a `.` segment is rejected as a dot segment. `toc` on the root remains the way to ask what is there.

`expand` of a type lists its members: every symbol of the unit whose owner chain starts with the type's own chain followed by its name, so `Ns#Outer.Inner` lists the members of the nested type and never those of a top-level `Inner`.
A Rust owner is compared without its generic arguments, so `Slot` lists `Slot<u8>.empty`.
A Python class's members include the defs nested in its methods.
Its head runs from its span's start to the line of the colon, and its signature from `class` through that colon.
A C# type's head is its declaration through its base list and constraints, and the whole declaration when it has no body.
A C# `partial` type resolves `multipart`, and its `expand` answers `parts`, one head per part, instead of `head`, with the members of every part sorted by file and line.
A TypeScript declaration's head runs from its first decorator or keyword through its signature, up to its body:
the type parameters, parameters, return type and heritage clauses, a type alias's type, and a field's or property's type annotation.
For a declarator whose value is an arrow function or a function expression it runs through that function's parameters and return type, and an arrow function's `=>`.
A head never includes an initializer that is not a function:
a non-function declarator's head runs through its type annotation, or through its name when it has none,
an enum member's head is its name, and a field's head ends after its type annotation, or after its name when it has none.
A later declarator's head opens with its statement's `export`, `declare` and `const`, `let` or `var` keywords, then its own text from its name:
the second declarator of `export const a = 1, y = (a: number) => a` has the head `export const y = (a: number) =>`.
A TypeScript `multipart` type, such as a class merged with a namespace, answers `parts` in the same way as C#.
The set may also hold a part that is not a type, such as a function beside its namespace, whose head is its signature lines.
A Rust declaration's head runs from its span's start through its signature, up to its body:
a function's through its parameters, return type and `where` clause,
and a struct's, enum's, union's or trait's through its generics, supertraits and `where` clause, up to the `{`.
A tuple or unit struct, a `type` alias and a function signature are their whole item,
a `const` or `static` runs through its type annotation, an inline `mod` is `mod x` with its visibility, and a macro is `macro_rules! name`.

`enclose` and `delta` read every implemented language.
In every language, `delta`'s two rename tiers pair only symbols declared once on their side,
and the exact tier never pairs a symbol with no body, such as a Go constant, or one from a lossy side.
Whatever follows the type of a Rust `const` or `static` counts as its body, the closing `;` included,
and so does the initializer of a TypeScript declarator, class field or enum member.
`delta` applies no ignore set, so a tracked file that is gitignored still reports its symbols.

A `.py` file is enclosed on the working tree and at a revision, with §2's unit computed from that source's `__init__.py` listing.
A line inside nested glyphed declarations answers the innermost one,
and a decorator line, or one of the comment block above it, answers its declaration.
A line outside every glyphed declaration answers `not_found`, with the file's path self glyph as `unit` when the Go unit alphabet spells the path, and with no `unit` when it does not.
`delta` computes each `.py` entry's unit for each side from that side's `__init__.py` listing:
the revision's tree listing at a revision, and git's working-tree listing on the working-tree side.
A side is lossy when its record would be: a parse error, a file with no unit, or an id that does not parse.
Its exact rename tier substitutes the identifier, and its evidence tier pairs symbols with the same unit, owner chain and kind and a different name.
A changed file whose unit changes between sides reports deletes and creates, never renames.
Two bounds follow.
`delta` reports the symbols of changed files only, so an added or removed `__init__.py` that changes the units of untouched files reports no change for them.
Renaming a def or class changes the owner chain of every symbol nested in it, and neither tier pairs symbols whose owner chains differ,
so each nested symbol reports a delete and a create.

A `.ts`, `.mts`, `.cts` or `.tsx` file is enclosed on the working tree and at a revision.
A line inside nested glyphed declarations answers the innermost one, and a decorator line answers its decorated declaration.
A line outside every glyphed declaration answers `not_found`, with the file's path self glyph, such as `src/a.ts#`, as `unit`
when the Go unit alphabet spells the path, and with no `unit` when it does not.
`delta` takes each TypeScript entry's unit from its path on each side, with no listing,
and ignores a unit the caller supplies for it, as for a `.cs` entry.
A side is lossy when its record would be: a parse error outside every intact function body, a path the unit alphabet cannot spell, or an id that does not parse.
Its exact rename tier substitutes the identifier, and its evidence tier pairs symbols with the same unit, owner chain and kind and a different name.
A renamed or moved file changes its unit, so its symbols report deletes and creates, never renames.
Renaming an owner changes the owner chain of every symbol in it, so each reports a delete and a create.

A `.rs` file is enclosed on the working tree and at a revision.
A line inside nested glyphed declarations answers the innermost one, and an attribute or doc comment line answers its item.
A line outside every glyphed declaration, an `impl` header included, answers `not_found`, with the file's path self glyph, such as `src/a.rs#`, as `unit`
when the Go unit alphabet spells the path, and with no `unit` when it does not.
`delta` takes each Rust entry's unit from its path on each side, with no listing, and ignores a unit the caller supplies for it.
A side is lossy when its record would be for its parse, for its path or for an id that does not parse.
Its exact rename tier substitutes the identifier, without a macro's `!`, and its evidence tier pairs symbols with the same unit, owner chain and kind and a different name.
A renamed file, a renamed owner, a changed trait qualifier and a changed concrete argument of a self type change the glyph, so each affected symbol reports a delete and a create.

A `.cs` file is enclosed on the working tree and at a revision like a Go file, and a line outside every member answers `not_found` with the file's path self glyph as `unit` when the Go unit alphabet spells the path, and with no `unit` when it does not.
`delta` extracts a `.cs` file's symbols with their own namespaces as units, so a unit the caller supplies for a `.cs` entry is ignored, and a side holding a declaration that got no glyph is reported lossy.
Its exact rename tier substitutes the identifier without its arity suffix (`Draw<>` as `Draw`) and never pairs an operator, conversion operator, indexer, finalizer or static constructor, since no identifier names them.
Its evidence tier reports a pair with the same unit, owner chain and kind and either a different name or, for C#, the same name with different parameters, since a parameter change is a new glyph (§4).

The measured cost of a lookup is the performance note in `docs/rewrite-plan.md` §5.

## 6. Writing glyphs down, and the one implementation

- In prose: the glyph `internal/reedengine/render#Renderer.Draw`.
- In JSON: the key is `id`; the value is the glyph. Short on purpose, since it repeats per symbol.
- In quarry's text view: the glyph stands alone, no key.
- On a command line: positional arguments.
- In YAML: safe unquoted inside a token (`- cmd/lyx#run`); a YAML comment needs whitespace before
  its `#`. In Markdown: safe anywhere but the first column of a line. C# and Rust glyphs can
  contain `(`, `,`, `<` and spaces, and Rust ones `!` and `&`;
  quote them where a format or a shell cares.
  A trailing `#` is safe in every format already listed
  here, and it is never optional: the canonical form keeps it, so a self glyph is never printed or
  accepted with it stripped.
- In Go: package `github.com/Knatte18/quarry/glyph` — pure Go, no cgo, no dependencies, so that
  any program can import it without the engine. `type Language`, with `Go`, `CSharp`, `Python`, `TypeScript` and `Rust`;
  `type Glyph struct { Lang Language; Unit string; Owner []string; Name string; Params []string }`,
  where `Params` is nil for a glyph without parentheses and non-nil, possibly empty, for one with;
  `Parse(lang Language, s string) (Glyph, error)`; `Glyph.String()`;
  `Self(lang Language, path string) (Glyph, error)`, the compose constructor for the self form;
  `Glyph.IsSelf() bool`, reporting whether a Glyph is one;
  `Glyph.UnitPath() (string, bool)`, the path direction of §3;
  `ParseError`, which every failed `Parse` returns, with a `Reason` from the closed list `Reasons`;
  `CanonicalCSharpType(s string) string`, the canonical spelling of §3 for one parameter type,
  total and idempotent; and
  `CanonicalRustType(s string) string`, the canonical spelling of §3 for a type or for the generic arguments of a self type or a trait qualifier,
  likewise total and idempotent. `Parse` is the syntactic
  check: it reads no source and accepts exactly the alphabet of `lang`. The string form is
  canonical; the struct is a view of it.

**There is one implementation of the glyph grammar, and it is this package.** Loomyard's plan
parser imports it; it does not re-implement parsing, printing or canonicalisation. That is what
makes any later refinement of the alphabet — a C# parameter cap, say — a change in one place.

## 7. Relationship to other names

- **Go's own names** (`render.Renderer` in source, `internal/reedengine/render.Renderer` in
  `go doc`) are not glyphs and are not accepted where a glyph is expected: the `.` there is
  ambiguous between path, package, type and member, and quarry does not try alternatives.
  In a glyph, `#` splits unit from member, so no parser needs a package list to read it.
- **C# XML documentation IDs** (`M:Loomyard.Engine.Layout.Renderer.Draw(System.Int32)`) solve the
  same problem for the same reason and differ only in spelling: a kind prefix, fully qualified
  types, and no unit separator. A C# glyph is the readable form of the same key.
- **File paths** are not glyphs, but every path has one: `toc` takes the plain path, and `resolve`
  takes that path's self glyph — the same path with a trailing `#` appended (§1, §3). A plan card
  whose deliverable is a whole file names the path; the self glyph is how `resolve` checks it.
- **LSP** addresses by file + position. From an LSP location to a glyph: `toc` on that file, take
  the enclosing declaration's glyph. From a glyph to a position: `resolve`. Both directions are
  mechanical, and the glyph never depended on the position.
