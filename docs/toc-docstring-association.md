# How each language's extractor reads a declaration

This document lists the tree-sitter node shapes the extractors in `internal/engine` read:
which nodes become symbols, and where a symbol's doc, signature and file header come from.
Which declarations get a glyph, and how it is spelled, is defined in [`glyph.md`](glyph.md).

Go, C#, Python, TypeScript and Rust each have a `Strategy`.
`go.mod` pins the grammar versions, and the fixture tests in `internal/engine` pin the shapes.

## Terms

- **Span:** `start` to `end`, 1-based and inclusive.
  A doc comment above the declaration is inside the span.
- **Signature:** the declaration's text up to its body, or its whole text when it has no body.
- **`sigend`:** the last line of the signature.
  For Go and C# it is the line the body starts on, and the key is absent when there is no body.
- **Comment run above:** `comment` siblings directly above a node, found by `CommentBlockAbove`.
  A blank line ends the run, and so does a comment with code before it on its line.
- **Leading blocks:** the comments before the file's first other node, split at blank lines by `LeadingBlocks`.

`toc` shows the first paragraph of a file header.

## Go

- **Symbols:** direct children of `source_file`:
  - `function_declaration` and `method_declaration`;
  - each `type_spec` or `type_alias` of a `type_declaration`;
  - each name of each `const_spec` and `var_spec`;
  - each `method_elem` of a named interface type.
- **Never listed:** a name that is `_`, an embedded interface, and anything inside a function body.
- **Groups:** a grouped declaration holds a literal `(`.
  Its specs are children of the declaration, except that `var ( ... )` wraps them in a `var_spec_list`.
  Each spec has its own span and doc, and its signature gets the `type`, `const` or `var` keyword in front.
- **Doc:** the comment run above the declaration, or above the spec in a group.
- **Body:** the `"body"` field of a function or method.
  For a type, it is the `field_declaration_list` of a struct or the `{` of an interface, found under the spec's `"type"` field.
  Any other type, a const, a var and an interface method have none.
- **File header:** the first leading block that is not a directive block.
  In a directive block every line is a `go:build`, `+build`, `go:generate`, `go:embed` or `nolint` line, or a generated-file banner.
- **Package name:** the `package_identifier` of the `package_clause`.
- **Package doc:** the first paragraph of the comment run above the `package_clause`, when it opens with `Package <name>`.
- **Test file:** a name ending in `_test.go`.
- **Generated file:** the first leading block has a line `Code generated ... DO NOT EDIT.`

## Python

- **Symbols:** `class_definition` and `function_definition`, at module level, in a class and in a def, at any depth.
  Compound statements such as `if`, `try` and `with` are looked through.
- **Decorators:** a `decorated_definition` wraps the definition.
  The signature starts at `class`, `def` or `async`.
- **Span:** starts at the first of the `comment` lines directly above the first decorator, or above the definition.
  - The source lines above are read, not the siblings, since such a comment can stand in another block of the tree.
  - A comment indented deeper than the definition, a comment that trails code and a shebang are not part of it.
- **Overload stubs:** a def decorated `@overload`, or with a dotted decorator ending in `.overload`, is a stub.
  A def `N` that follows only stubs of `N` in its scope is a part of `N`.
- **Accessors:** a def `N` decorated `@N.<attr>`, after a declaration of `N` in the same scope, is a part of `N`.
- **Doc:** the string that is the body's first statement, skipping comments before it.
  - Its indentation is removed the way `inspect.cleandoc` does.
  - A bytes literal or an f-string is not a doc.
  - The doc is inside the body, so it never moves `start`.
- **Signature:** through the `:` before the body, and `sigend` is that colon's line.
- **File header:** the module docstring, and nothing else: a leading `#` comment is never a header.
- **Package name:** always empty, since a Python file declares none.
- **Package doc:** the first paragraph of the module docstring of `__init__.py`.
- **Test file:** a name matching `test_*.py` or `*_test.py`, pytest's defaults.
- **Generated file:** a comment line before the first statement holds both `Code generated` and `DO NOT EDIT`.

## C#

- **Types:** `class_declaration`, `struct_declaration`, `interface_declaration`, `record_declaration`,
  `record_struct_declaration`, `enum_declaration` and `delegate_declaration`, nested types included.
- **Members:**
  - `method_declaration` and `destructor_declaration`;
  - `constructor_declaration`, when it is named like its type;
  - `operator_declaration`, `conversion_operator_declaration` and `indexer_declaration`;
  - `property_declaration` and `event_declaration`;
  - each declarator of a `field_declaration` and an `event_field_declaration`, all with the span of the whole declaration;
  - `enum_member_declaration`.
- **From a type's parameter list:** a class, struct or record gets a primary constructor, whose span is the list.
  A record also gets a property per parameter, unless its body declares a member of that name.
  Neither carries a doc.
- **Containers:** the walk enters namespace bodies, type bodies and every branch of an `#if` block.
  A `class_declaration` whose `class` keyword stands on the source's word `extension` is a C# 14 extension block,
  which owns its members and is no symbol itself.
  A `file_scoped_namespace_declaration` governs the siblings after it.
  The walk never enters the body of a method, accessor, local function or lambda.
- **Doc:** the comment run above the declaration, whether `///`, `//` or `/* */`.
  The delimiters are stripped, and XML tags are kept as written.
- **Body:** the `"body"` field; for a property or an indexer, its accessor list or its `=>` clause; for an event, its accessor list.
  - An expression-bodied member's `sigend` is the line of its `=>`.
  - The signature of a declaration with no body keeps its trailing `;`.
- **File header:** the first leading block without `<auto-generated`, delimiters stripped and XML tags kept.
- **Namespace name:** the first namespace the file declares, whole as in `A.B`, or empty.
- **Package doc:** always empty.
- **Test file:** never, since no file name marks a C# test.
- **Generated file:** the first leading block holds `<auto-generated`.

## TypeScript

- **Grammar:** `.tsx` files use the TSX grammar, and `.ts`, `.mts` and `.cts` files the TypeScript grammar.
  The TSX grammar reads `<T>x` as JSX, so no other extension goes through it.
- **Statements:** the direct statements of the file and of a namespace body,
  looking through `export_statement` and `ambient_declaration`.
  - Types: `class_declaration`, `abstract_class_declaration`, `interface_declaration`, `enum_declaration`,
    `type_alias_declaration` and namespaces (`internal_module`, `module`).
  - Functions: `function_declaration`, `generator_function_declaration`, `function_signature`,
    and a `variable_declarator` whose value is a function.
  - Constants and variables: any other `variable_declarator` named by an identifier.
  - A file-level `namespace` parses as an `expression_statement` holding an `internal_module`.
- **Members:**
  - of a class: `method_definition`, `method_signature`, `abstract_method_signature` and `public_field_definition`;
  - of an interface: `method_signature` and `property_signature`;
  - of an enum: its members.
- **Accessors and constructors:** a `get` or `set` is an anonymous token before the member's name.
  A constructor is a `method_definition` named `constructor`.
- **Never listed:** a declaration inside a function or another block.
- **Decorators:** a statement's or a field's decorators are inside its node.
  A method's decorators are siblings before it, and the first of them opens its span.
- **Doc:** a `/** */` comment that ends on the line before the span, or on its first line.
  - Other comments may stand between it and the span, each on the line after the one before.
  - It stands above `export`, `declare` and any decorator.
  - A plain `/* */` or `//` comment is not a doc, nor is a comment that trails code on the line before.
  - A later declarator of a statement takes no doc.
- **Body:** the `"body"` field of the declaration, or of the function that is a declarator's, field's or enum member's value.
  - Any other initializer is left out: the signature ends before the `=`.
  - With no body, the signature is the whole declaration without its trailing `;`.
- **`sigend`:** always present: the line of the body's opening token, or else the signature's last line.
- **File header:** the first leading `/* */` comment, or run of `//` comments on consecutive lines, that is not a directive.
  A directive is a shebang, a `/// <reference ... />` line,
  or a comment whose text opens with `@ts-`, `eslint-`, `prettier-` or `@jsx`.
- **Package name and package doc:** always empty, since the unit is the file's path.
- **Test file:** a name ending in `.test.<ext>` or `.spec.<ext>`, the jest and vitest defaults.
- **Generated file:** a comment before the first statement holds `@generated`, or both `Code generated` and `DO NOT EDIT`.

## Rust

- **Items:** the direct items of the file, of an inline module body and of an `extern` block (`foreign_mod_item`).
  - Types: `struct_item`, `enum_item`, `union_item`, `type_item`, `trait_item` and a `mod_item` with a body.
  - Functions: `function_item` and `function_signature_item`.
  - Others: `const_item` is a const, `static_item` a var and `macro_definition` a macro.
  - The statics of a `thread_local!` call count as items in the call's place.
    The grammar gives the call a `token_tree`, so it parses a copy in which a `let_declaration` replaces the call's path,
    and a `;` replaces each delimiter.
    A last static without a `;` ends at its `"value"` field, or its `"type"` field when it has none.
- **Members:** a trait body and an `impl_item` body give `function_item`, `function_signature_item`, `const_item`,
  `type_item` and `associated_type`. Functions there are methods.
- **Never listed:** an item inside a function body or another block, an item in any other macro call, and a const named `_`.
- **Owners:** an inline module or a trait owns the items of its body.
  - An impl's items are owned by its self type: the path's last segment.
    It keeps its generic arguments, canonically spelled, unless each is a lifetime or a bare parameter of the impl.
  - A trait impl adds the trait's last segment, with its generic arguments canonically spelled.
  - A trait impl on a `reference_type` to a type path has `&` or `&mut` ahead of the self type.
  - An impl whose self type is any other type, or whose trait is not a type path, gives no symbols.
- **Doc comments:** `///` and `/** */` are outer and document the item after them.
  `//!` and `/*! */` are inner and document the enclosing file or module.
  The grammar tells them apart by the comment node's `outer` and `inner` fields.
- **Span and doc:** the span opens at the first `attribute_item` or outer doc comment of the run above the item.
  - Plain comments and blank lines within the run are read past.
  - The run's doc comments are the doc.
  - A node that trails an earlier item on that item's line is not part of the run, unless the item it belongs to starts on that line too.
- **Signature:** starts at the run's first attribute, or at the item, and holds no comment of the run. It ends:
  - before the `"body"` field of a function, struct, enum, union or trait;
  - after the `"type"` field of a const or static;
  - after the name of an inline module or a macro;
  - at the item's own end otherwise, as for a tuple struct.
- **`sigend`:** always present: the line of the body's `{`, or else the signature's last line.
- **File header:** the first inner doc comment before the first item: one `/*! */`, or a run of `//!` lines.
  Plain comments, a shebang and inner attributes `#![...]` before it are skipped.
- **Package name and package doc:** always empty, since the unit is the file's path.
- **Test file:** never, since Rust marks tests by `#[cfg(test)]` and `tests/` directories.
- **Generated file:** a comment before the first item holds `@generated`, or both `Code generated` and `DO NOT EDIT`.

## Adding a language

- Check every shape above against a real parse tree before you write the strategy.
  Do not infer node kinds or field names from a grammar's documentation or from another language.
- Record the result here as concrete node kinds and field names.
