// rust.go implements the Rust Strategy.
// The strategy extracts the items of a file, of its inline modules and of its extern blocks,
// and the items of its trait bodies and impl blocks.
// An impl block's items are owned by the impl's self type and, for a trait impl, by the trait as a qualifier.
// It names the function bodies a parse error may lie in and leave a file's symbols complete,
// and registers itself under the canonical language name "rust" from this file's own init.

package engine

import (
	"bytes"
	"slices"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/Knatte18/quarry/glyph"
)

// rustStrategy implements Strategy for Rust source parsed by the linked tree-sitter-rust grammar.
type rustStrategy struct{}

func init() {
	Register(rustStrategy{})
}

// Language implements Strategy by returning "rust".
func (rustStrategy) Language() string {
	return string(glyph.Rust)
}

// rustWalker accumulates the symbols and dropped ids of one Symbols call.
type rustWalker struct {
	unit    string
	src     []byte
	symbols []Symbol
	dropped []DroppedSymbol
}

// rustScope is the kind of block a walk reads items from, which decides what each item is minted as.
type rustScope int

const (
	// rustModuleScope is the file, an inline module body or an extern block.
	rustModuleScope rustScope = iota
	// rustMemberScope is a trait body or an impl block.
	rustMemberScope
)

// Symbols implements Strategy.
// It mints one Symbol for every item of the file, of an inline module body and of an extern block,
// looking through visibility:
// a struct, enum, union, trait, type alias or inline module is kind type,
// a function or a function signature kind function, a const kind const, a static kind var,
// and a macro_rules! macro kind macro, its name followed by "!".
// In a trait body or an impl block a function or function signature is kind method,
// an associated const kind const, and an associated type kind type; no other item there is minted.
// Every symbol's unit is unit, the file's repository-relative path.
//
// An inline module or a trait owns the items of its body.
// An impl block's items are owned by its self type, the last segment of the type's path with its generic arguments dropped,
// followed for a trait impl by the trait's last path segment with its generic arguments in their canonical spelling.
// An impl whose self type is not a type path, such as a reference, a slice or a trait object, mints none of its items.
//
// No function body or other block expression is descended into.
// A mod declaration without a body, use and extern crate declarations, macro invocations, an anonymous const _,
// enum variants and struct and union fields are never minted.
//
// A span opens at the first outer attribute or outer doc comment of the run above the item.
// The doc comments of that run are its doc.
// Plain comments and blank lines may stand within the run and between it and the item.
// A doc comment or attribute that trails an earlier item on that item's line is no part of the run,
// unless the item it belongs to starts on that line too.
// The head runs from the run's first attribute, or the item itself when it has none, through the signature, up to the body:
// a const or static through its type, an inline module through its name and a macro through its name.
// A signature holds no comment written between the attributes and the item.
//
// An id that fails glyph.Parse is left out of the symbol slice and reported in the dropped list.
// With unit "" every id fails.
func (rustStrategy) Symbols(unit string, root *ts.Node, src []byte) ([]Symbol, []DroppedSymbol) {
	w := &rustWalker{unit: unit, src: src, symbols: make([]Symbol, 0)}
	w.walkItems(root, nil, rustModuleScope)
	return w.symbols, w.dropped
}

// walkItems mints the items among the children of block, whose owner chain is owners.
func (w *rustWalker) walkItems(block *ts.Node, owners []string, scope rustScope) {
	for i := uint(0); i < block.NamedChildCount(); i++ {
		item := block.NamedChild(i)
		if scope == rustMemberScope {
			w.declareMember(item, owners)
		} else {
			w.declareItem(item, owners)
		}
	}
}

// declareItem mints item, an item of the file, of an inline module body or of an extern block,
// and walks the body it opens.
func (w *rustWalker) declareItem(item *ts.Node, owners []string) {
	switch item.Kind() {
	case "struct_item", "enum_item", "union_item", "type_item":
		w.declareNamed(KindType, item, owners)
	case "trait_item":
		if name, ok := w.declareNamed(KindType, item, owners); ok {
			if body := item.ChildByFieldName("body"); body != nil {
				w.walkItems(body, rustChain(owners, name), rustMemberScope)
			}
		}
	case "mod_item":
		body := item.ChildByFieldName("body")
		if body == nil {
			return
		}
		if name, ok := w.declareNamed(KindType, item, owners); ok {
			w.walkItems(body, rustChain(owners, name), rustModuleScope)
		}
	case "function_item", "function_signature_item":
		w.declareNamed(KindFunction, item, owners)
	case "const_item":
		w.declareNamed(KindConst, item, owners)
	case "static_item":
		w.declareNamed(KindVar, item, owners)
	case "macro_definition":
		w.declareNamed(KindMacro, item, owners)
	case "foreign_mod_item":
		if body := item.ChildByFieldName("body"); body != nil {
			w.walkItems(body, owners, rustModuleScope)
		}
	case "impl_item":
		w.declareImpl(item, owners)
	}
}

// declareMember mints item, an item of a trait body or an impl block.
func (w *rustWalker) declareMember(item *ts.Node, owners []string) {
	switch item.Kind() {
	case "function_item", "function_signature_item":
		w.declareNamed(KindMethod, item, owners)
	case "const_item":
		w.declareNamed(KindConst, item, owners)
	case "type_item", "associated_type":
		w.declareNamed(KindType, item, owners)
	}
}

// declareImpl walks the items of an impl block under the owner chain its header spells.
// It walks nothing when the impl has no body, or when its self type or trait is not a type path.
func (w *rustWalker) declareImpl(item *ts.Node, owners []string) {
	body := item.ChildByFieldName("body")
	if body == nil {
		return
	}
	self, ok := rustPathName(item.ChildByFieldName("type"), w.src)
	if !ok {
		return
	}
	chain := rustChain(owners, self)
	if trait := item.ChildByFieldName("trait"); trait != nil {
		qualifier, ok := rustQualifier(trait, w.src)
		if !ok {
			return
		}
		chain = append(chain, qualifier)
	}
	w.walkItems(body, chain, rustMemberScope)
}

// rustPathName returns the last segment of the type path n with its generic arguments dropped, and a raw identifier's "r#" prefix.
// ok is false when n is nil or not a type path.
func rustPathName(n *ts.Node, src []byte) (name string, ok bool) {
	if n == nil {
		return "", false
	}
	switch n.Kind() {
	case "type_identifier", "identifier", "primitive_type":
		return rustIdentifier(NodeText(n, src)), true
	case "scoped_type_identifier":
		return rustPathName(n.ChildByFieldName("name"), src)
	case "generic_type":
		return rustPathName(n.ChildByFieldName("type"), src)
	}
	return "", false
}

// rustQualifier returns the trait qualifier of a trait impl whose trait is n:
// the trait path's last segment followed by its generic arguments, spelled by glyph.CanonicalRustType.
// ok is false when n is not a type path.
func rustQualifier(n *ts.Node, src []byte) (qualifier string, ok bool) {
	name, ok := rustPathName(n, src)
	if !ok {
		return "", false
	}
	if n.Kind() != "generic_type" {
		return name, true
	}
	arguments := n.ChildByFieldName("type_arguments")
	if arguments == nil {
		return name, true
	}
	return glyph.CanonicalRustType(name + NodeText(arguments, src)), true
}

// rustIdentifier returns identifier without its raw "r#" prefix: Rust reads r#type and type as one identifier.
func rustIdentifier(identifier string) string {
	return strings.TrimPrefix(identifier, "r#")
}

// rustChain returns a new owner chain: owners followed by name.
func rustChain(owners []string, name string) []string {
	return append(append([]string(nil), owners...), name)
}

// declareNamed mints item under its name, a macro's followed by "!".
// It returns the bare name and true, or "" and false when item has no name to mint:
// none at all, a macro metavariable, or the "_" of an anonymous const.
func (w *rustWalker) declareNamed(kind Kind, item *ts.Node, owners []string) (string, bool) {
	nameNode := item.ChildByFieldName("name")
	if nameNode == nil || nameNode.Kind() == "metavariable" {
		return "", false
	}
	name := rustIdentifier(NodeText(nameNode, w.src))
	if name == "_" {
		return "", false
	}
	minted := name
	if kind == KindMacro {
		minted += "!"
	}
	headEnd, headEndLine := rustHeadEnd(item, nameNode)
	w.mint(kind, owners, minted, item, headEnd, headEndLine)
	return name, true
}

// rustHeadEnd returns the byte item's head ends at and the line that byte sits on.
// A function, struct, enum, union or trait ends its head at its body,
// and a tuple or unit struct, a function signature, a type alias and an associated type at their own end.
// A const or static ends it after its type, and an inline module or a macro after its name.
func rustHeadEnd(item, nameNode *ts.Node) (uint, int) {
	switch item.Kind() {
	case "function_item", "struct_item", "enum_item", "union_item", "trait_item":
		if body := item.ChildByFieldName("body"); body != nil && body.Kind() != "ordered_field_declaration_list" {
			line, _ := Line(body)
			return body.StartByte(), line
		}
	case "const_item", "static_item":
		if valueType := item.ChildByFieldName("type"); valueType != nil {
			return rustEnd(valueType)
		}
	case "mod_item", "macro_definition":
		return rustEnd(nameNode)
	}
	return rustEnd(item)
}

// rustEnd returns n's last byte and the line it ends on.
func rustEnd(n *ts.Node) (uint, int) {
	return n.EndByte(), rustLastRow(n) + 1
}

// rustLastRow returns the 0-based row n's text ends on.
// A line doc comment's node takes in its newline and so ends at column 0 of the next row, which this reads as the row before.
func rustLastRow(n *ts.Node) int {
	end := n.EndPosition()
	if end.Column == 0 && end.Row > n.StartPosition().Row {
		return int(end.Row) - 1
	}
	return int(end.Row)
}

// mint builds the Symbol for an item, or records it as dropped when its id does not parse.
// headEnd is the byte its head ends at, and headEndLine the line that byte sits on.
func (w *rustWalker) mint(kind Kind, owners []string, name string, item *ts.Node, headEnd uint, headEndLine int) {
	g := glyph.Glyph{Lang: glyph.Rust, Unit: w.unit, Name: name}
	if len(owners) > 0 {
		g.Owner = append([]string(nil), owners...)
	}
	id := g.String()
	first, signatureStart, comments := rustLeadingRun(item)
	declStart, declEnd := int(signatureStart.StartByte()), int(item.EndByte())
	if _, err := glyph.Parse(glyph.Rust, id); err != nil {
		w.dropped = append(w.dropped, DroppedSymbol{ID: id, Err: err, DeclStart: declStart, DeclEnd: declEnd})
		return
	}

	start, _ := Line(first)
	_, end := Line(item)
	var docTexts []string
	for _, comment := range comments {
		if rustOuterDoc(comment) {
			docTexts = append(docTexts, rustCommentText(comment, w.src))
		}
	}
	sym := Symbol{
		Glyph:     g,
		ID:        id,
		Kind:      kind,
		Signature: rustSignature(w.src, declStart, int(headEnd), comments),
		Doc:       strings.TrimSpace(strings.Join(docTexts, "\n")),
		Start:     start,
		SigEnd:    headEndLine,
		End:       end,
		DeclStart: declStart,
		BodyStart: int(headEnd),
		DeclEnd:   declEnd,
	}
	if kind == KindType {
		sym.HeadStart = start
		sym.HeadEnd = headEndLine
	}
	w.symbols = append(w.symbols, sym)
}

// rustSignature returns src[from:to] trimmed, with each of comments that starts inside it cut out.
// A comment that has its lines to itself takes them with it.
// One ahead of code on its line leaves that line's indentation.
func rustSignature(src []byte, from, to int, comments []*ts.Node) string {
	var signature strings.Builder
	for _, comment := range comments {
		start := int(comment.StartByte())
		if start < from {
			continue
		}
		end := start + len(strings.TrimRight(NodeText(comment, src), "\r\n"))
		blanks := start
		for blanks > from && (src[blanks-1] == ' ' || src[blanks-1] == '\t') {
			blanks--
		}
		rest := bytes.TrimLeft(src[end:to], " \t\r")
		switch {
		case src[blanks-1] != '\n':
			start = blanks
		case len(rest) > 0 && rest[0] == '\n':
			start, end = blanks, to-len(rest)+1
		default:
			end = to - len(rest)
		}
		signature.Write(src[from:start])
		from = end
	}
	signature.Write(src[from:to])
	return strings.TrimSpace(signature.String())
}

// rustLeadingRun reads the run above item, from its topmost outer attribute or outer doc comment down.
// Plain comments and blank lines may stand between the run's nodes and below them.
// A node that trails an earlier item's line, above the line item starts on, ends the run.
// first is the run's first node, or item when the run is empty.
// signatureStart is the run's first attribute, or item when the run holds none.
// comments are the run's comments, doc comments and plain ones, in source order.
func rustLeadingRun(item *ts.Node) (first, signatureStart *ts.Node, comments []*ts.Node) {
	var run []*ts.Node
	// length is how much of run reaches up to its topmost attribute or doc comment.
	length := 0
	for prev := item.PrevSibling(); prev != nil; prev = prev.PrevSibling() {
		attached := prev.Kind() == "attribute_item" || rustOuterDoc(prev)
		if !attached && (!rustIsComment(prev) || rustInnerDoc(prev)) {
			break
		}
		if rustLastRow(prev) < int(item.StartPosition().Row) && rustTrails(prev) {
			break
		}
		run = append(run, prev)
		if attached {
			length = len(run)
		}
	}
	run = run[:length]
	slices.Reverse(run)

	first, signatureStart = item, item
	if len(run) > 0 {
		first = run[0]
	}
	for _, n := range run {
		if n.Kind() == "attribute_item" {
			if signatureStart == item {
				signatureStart = n
			}
			continue
		}
		comments = append(comments, n)
	}
	return first, signatureStart, comments
}

// rustFunctionBodies names the bodies no Rust item is read from: the block of a function or method.
var rustFunctionBodies = functionBodies{
	functions:  map[string]bool{"function_item": true},
	delimiters: map[string][2]string{"block": {"{", "}"}},
}

// rustTrails reports whether an item ends on the line n starts on, ahead of n.
// Attributes and comments on that line are looked past, and an opening brace is no item.
func rustTrails(n *ts.Node) bool {
	row := int(n.StartPosition().Row)
	for prev := n.PrevSibling(); prev != nil && prev.IsNamed() && rustLastRow(prev) == row; prev = prev.PrevSibling() {
		if prev.Kind() != "attribute_item" && prev.Kind() != "inner_attribute_item" && !rustIsComment(prev) {
			return true
		}
	}
	return false
}

// rustOuterDoc reports whether n is an outer doc comment, /// or /** */, which documents the item after it.
func rustOuterDoc(n *ts.Node) bool {
	return rustIsComment(n) && n.ChildByFieldName("outer") != nil
}

// rustInItemComment reports whether leaf is a token of an outer doc comment, or of a plain comment beside an item.
func rustInItemComment(leaf *ts.Node) bool {
	// The deepest token, the marker's own, sits two levels below its comment.
	node := leaf
	for range 3 {
		if node == nil {
			return false
		}
		if rustOuterDoc(node) {
			return true
		}
		if rustIsComment(node) {
			parent := node.Parent()
			return parent != nil && (parent.Kind() == "source_file" || parent.Kind() == "declaration_list")
		}
		node = node.Parent()
	}
	return false
}

// rustInnerDoc reports whether n is an inner doc comment, //! or /*! */, which documents the file or module holding it.
func rustInnerDoc(n *ts.Node) bool {
	return rustIsComment(n) && n.ChildByFieldName("inner") != nil
}

// rustIsComment reports whether n is a line or block comment.
func rustIsComment(n *ts.Node) bool {
	return n.Kind() == "line_comment" || n.Kind() == "block_comment"
}

// rustCommentText returns the prose of comment, a line or block comment, its delimiters and doc markers stripped.
func rustCommentText(comment *ts.Node, src []byte) string {
	text := strings.TrimRight(NodeText(comment, src), "\r\n")
	if comment.Kind() == "block_comment" {
		if rest, ok := strings.CutPrefix(text, "/*!"); ok {
			text = "/*" + rest
		}
		return StripComment(text, "")
	}
	for _, prefix := range []string{"///", "//!", "//"} {
		if strings.HasPrefix(text, prefix) {
			return StripLineComment(text, prefix)
		}
	}
	return StripLineComment(text, "")
}

// Header implements Strategy by returning the file's first inner doc comment, delimiters stripped:
// one /*! */ comment, or a run of //! comments on consecutive lines.
// A shebang, inner attributes and plain comments before it are skipped,
// and a file whose first item comes before any inner doc comment has no header.
func (rustStrategy) Header(root *ts.Node, src []byte) string {
	var lines []string
	var last *ts.Node
	for i := uint(0); i < root.ChildCount(); i++ {
		child := root.Child(i)
		inner := rustInnerDoc(child)
		if last != nil && (!inner || child.Kind() != "line_comment" || rustLastRow(last)+1 != int(child.StartPosition().Row)) {
			break
		}
		switch {
		case inner && child.Kind() == "block_comment":
			return rustCommentText(child, src)
		case inner:
			lines = append(lines, rustCommentText(child, src))
			last = child
		case rustIsComment(child), child.Kind() == "shebang", child.Kind() == "inner_attribute_item":
			continue
		default:
			return ""
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// Package implements Strategy by returning "": a Rust file declares no package, and its unit is its path.
func (rustStrategy) Package(root *ts.Node, src []byte) string {
	return ""
}

// PackageDoc implements Strategy by returning "": a Rust file carries no package documentation.
func (rustStrategy) PackageDoc(root *ts.Node, src []byte) string {
	return ""
}

// Generated implements Strategy by delegating each comment of the file's leading run, delimiters stripped,
// to GeneratedByBanner("rust", ...).
// The leading run is every comment, shebang and inner attribute before the file's first item.
func (rustStrategy) Generated(root *ts.Node, src []byte) bool {
	for i := uint(0); i < root.ChildCount(); i++ {
		child := root.Child(i)
		switch {
		case child.Kind() == "shebang", child.Kind() == "inner_attribute_item":
			continue
		case !rustIsComment(child):
			return false
		}
		if generated, _ := GeneratedByBanner(string(glyph.Rust), rustCommentText(child, src)); generated {
			return true
		}
	}
	return false
}

// TestFile implements Strategy by delegating to TestFileByName("rust", base).
func (rustStrategy) TestFile(base string) bool {
	isTest, _ := TestFileByName(string(glyph.Rust), base)
	return isTest
}
