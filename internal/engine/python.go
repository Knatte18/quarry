// python.go implements the Python Strategy and the Python header, generated-file and test-file rules.
// The strategy extracts classes and defs through class bodies, def bodies and compound-statement blocks.
// It marks a def and its overload stubs as parts of one symbol, and a property and its accessors too.
// It registers itself under the canonical language name "python" from this file's own init.

package engine

import (
	"bytes"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/Knatte18/quarry/glyph"
)

// pythonPackageInit is the base name of the file that makes a directory a Python package.
const pythonPackageInit = "__init__.py"

// pythonStrategy implements Strategy for Python source parsed by the linked tree-sitter-python grammar.
type pythonStrategy struct{}

func init() {
	Register(pythonStrategy{})
}

// Language implements Strategy by returning "python".
func (pythonStrategy) Language() string {
	return string(glyph.Python)
}

// pythonWalker accumulates the symbols and dropped ids of one Symbols call.
type pythonWalker struct {
	unit    string
	root    *ts.Node
	src     []byte
	symbols []Symbol
	dropped []DroppedSymbol
}

// Symbols implements Strategy.
// It mints one Symbol for every class, def and async def reachable from the module through classes and defs.
// Every symbol's unit is unit, the file's dotted module path.
// A compound-statement block such as an if, try, with, for, while or match body belongs to the scope holding it.
// A def inside an if in a class body is therefore a method.
// Assignments, lambdas, comprehensions and type statements are never glyphed.
//
// A def decorated @overload, or with a dotted decorator ending in ".overload", is a stub.
// A def whose name only stubs declare before it in its scope is marked Part, whether it is a stub or the implementation.
// A def named N decorated @N.<attr>, such as @N.setter, after a declaration of N in its scope is marked Part too.
// Both rules read the decorator's spelling only, so a user decorator named overload makes a stub too.
//
// A span opens at the comment lines directly above the first decorator, or above the def or class when it has none.
//
// An id that fails glyph.Parse is left out of the symbol slice and reported in the dropped list.
// With unit "" every id fails.
func (pythonStrategy) Symbols(unit string, root *ts.Node, src []byte) ([]Symbol, []DroppedSymbol) {
	w := &pythonWalker{unit: unit, root: root, src: src, symbols: make([]Symbol, 0)}
	w.walkScope(root, nil, false)
	return w.symbols, w.dropped
}

// pythonDeclaration is one class or def of a scope, read before any of the scope's declarations is minted.
type pythonDeclaration struct {
	// span is the decorated definition holding definition when it has decorators, and definition itself otherwise.
	span, definition *ts.Node
	name             string
	// stub reports a def decorated as an overload.
	stub bool
	// accessorOf is N for a def carrying a decorator @N.<attr>, and "" otherwise.
	accessorOf string
}

// walkScope mints the declarations of the scope whose body is n, in source order.
// It walks each one's body as the scope that declaration opens.
// owners is the scope's owner chain, and inClass reports that the scope is a class body.
func (w *pythonWalker) walkScope(n *ts.Node, owners []string, inClass bool) {
	var declarations []pythonDeclaration
	w.collectScope(n, &declarations)

	declared := make(map[string]bool)
	// implemented holds the names a declaration that is no stub has declared.
	implemented := make(map[string]bool)
	for _, d := range declarations {
		overload := d.definition.Kind() == "function_definition" && !implemented[d.name]
		part := declared[d.name] && (overload || d.accessorOf == d.name)
		declared[d.name] = true
		implemented[d.name] = implemented[d.name] || !d.stub
		w.declare(d, owners, inClass, part)
	}
}

// collectScope appends every class and def of the scope n belongs to, in source order.
// It descends through every node that is not a class or def, since only compound statements below a scope can hold one.
func (w *pythonWalker) collectScope(n *ts.Node, declarations *[]pythonDeclaration) {
	for i := uint(0); i < n.NamedChildCount(); i++ {
		child := n.NamedChild(i)
		switch child.Kind() {
		case "decorated_definition":
			if definition := child.ChildByFieldName("definition"); definition != nil {
				*declarations = append(*declarations, w.readDeclaration(child, definition))
			}
		case "class_definition", "function_definition":
			*declarations = append(*declarations, w.readDeclaration(child, child))
		default:
			w.collectScope(child, declarations)
		}
	}
}

// readDeclaration reads the name of definition and, for a def, what its decorators make it.
// A decorator is read in its identifier form (@overload) and its attribute form (@typing.overload, @x.setter) only.
func (w *pythonWalker) readDeclaration(span, definition *ts.Node) pythonDeclaration {
	d := pythonDeclaration{span: span, definition: definition}
	if nameNode := definition.ChildByFieldName("name"); nameNode != nil {
		d.name = NodeText(nameNode, w.src)
	}
	if span == definition || definition.Kind() != "function_definition" {
		return d
	}
	for i := uint(0); i < span.NamedChildCount(); i++ {
		decorator := span.NamedChild(i)
		if decorator.Kind() != "decorator" || decorator.NamedChildCount() == 0 {
			continue
		}
		expression := decorator.NamedChild(0)
		switch expression.Kind() {
		case "identifier":
			if NodeText(expression, w.src) == "overload" {
				d.stub = true
			}
		case "attribute":
			object := expression.ChildByFieldName("object")
			attribute := expression.ChildByFieldName("attribute")
			switch {
			case attribute != nil && NodeText(attribute, w.src) == "overload":
				d.stub = true
			case object != nil && object.Kind() == "identifier":
				d.accessorOf = NodeText(object, w.src)
			}
		}
	}
	return d
}

// declare mints the symbol of d and walks its body as the scope it opens.
// part reports that d is a part of an earlier declaration of its name in its scope.
func (w *pythonWalker) declare(d pythonDeclaration, owners []string, inClass, part bool) {
	isClass := d.definition.Kind() == "class_definition"
	kind := KindFunction
	switch {
	case isClass:
		kind = KindType
	case inClass:
		kind = KindMethod
	}
	body := d.definition.ChildByFieldName("body")
	w.mint(kind, d, body, owners, part)

	if body != nil {
		chain := append(append([]string(nil), owners...), d.name)
		w.walkScope(body, chain, isClass)
	}
}

// glyphOf returns the glyph of the name declared in the scope whose owner chain is owners.
func (w *pythonWalker) glyphOf(owners []string, name string) glyph.Glyph {
	g := glyph.Glyph{Lang: glyph.Python, Unit: w.unit, Name: name}
	if len(owners) > 0 {
		g.Owner = append([]string(nil), owners...)
	}
	return g
}

// spanStart returns the first of the comment lines directly above span, or span's own first line when there is none.
// A comment line indented deeper than span belongs to the body before it, and a shebang belongs to the file.
func (w *pythonWalker) spanStart(span *ts.Node) int {
	line, _ := Line(span)
	column := int(span.StartPosition().Column)
	lineStart := bytes.LastIndexByte(w.src[:span.StartByte()], '\n') + 1
	for lineStart > 0 {
		above := bytes.LastIndexByte(w.src[:lineStart-1], '\n') + 1
		text := w.src[above:lineStart]
		indent := len(text) - len(bytes.TrimLeft(text, " \t"))
		if indent > column || text[indent] != '#' || above == 0 && bytes.HasPrefix(text, []byte("#!")) {
			break
		}
		// A line of a multi-line string may open with "#" too.
		start := uint(above + indent)
		if node := w.root.DescendantForByteRange(start, start+1); node == nil || node.Kind() != "comment" {
			break
		}
		lineStart = above
		line--
	}
	return line
}

// mint builds the Symbol for d, or records it as dropped when its id does not parse.
func (w *pythonWalker) mint(kind Kind, d pythonDeclaration, body *ts.Node, owners []string, part bool) {
	span, definition := d.span, d.definition
	g := w.glyphOf(owners, d.name)
	id := g.String()
	declStart, bodyStart, declEnd := goDeclOffsets(span, body)
	if _, err := glyph.Parse(glyph.Python, id); err != nil {
		w.dropped = append(w.dropped, DroppedSymbol{ID: id, Err: err, DeclStart: declStart, DeclEnd: declEnd})
		return
	}

	signature, sigEnd := pythonHead(definition, body, w.src)
	start := w.spanStart(span)
	_, end := Line(span)
	sym := Symbol{
		Glyph:     g,
		ID:        id,
		Kind:      kind,
		Signature: signature,
		Doc:       pythonDocstring(body, w.src),
		Start:     start,
		SigEnd:    sigEnd,
		End:       end,
		DeclStart: declStart,
		BodyStart: bodyStart,
		DeclEnd:   declEnd,
		Part:      part,
	}
	if kind == KindType {
		sym.HeadStart = start
		sym.HeadEnd = sigEnd
	}
	w.symbols = append(w.symbols, sym)
}

// pythonHead returns the head of a class or def and the line its colon sits on.
// The head runs from the "async", "def" or "class" keyword through the colon before the body.
// It keeps parameters, annotations, the return annotation and the base list as written.
// A comment after the colon is never part of it.
// A declaration the parser recovered without its colon cuts its head at its body instead.
func pythonHead(definition, body *ts.Node, src []byte) (string, int) {
	for i := uint(0); i < definition.ChildCount(); i++ {
		child := definition.Child(i)
		if child.Kind() == ":" && !child.IsNamed() {
			line, _ := Line(child)
			return strings.TrimSpace(string(src[definition.StartByte():child.EndByte()])), line
		}
	}
	return SignatureCut(definition, body, src), SigEnd(definition, body)
}

// pythonDocstring returns the cleaned docstring of block, which is a module or a class or def body.
// The docstring is the string literal that is the block's first statement.
// A comment before that statement is skipped.
// A bytes or formatted string literal, or a first statement that is not a lone string literal, gives "".
func pythonDocstring(block *ts.Node, src []byte) string {
	if block == nil {
		return ""
	}
	for i := uint(0); i < block.NamedChildCount(); i++ {
		statement := block.NamedChild(i)
		if statement.Kind() == "comment" {
			continue
		}
		if statement.Kind() != "expression_statement" || statement.NamedChildCount() != 1 {
			return ""
		}
		literal := statement.NamedChild(0)
		if literal.Kind() != "string" || literal.ChildCount() < 2 {
			return ""
		}
		open := literal.Child(0)
		closer := literal.Child(literal.ChildCount() - 1)
		prefix := strings.ToLower(strings.TrimRight(NodeText(open, src), `"'`))
		if strings.Trim(prefix, "ru") != "" {
			return ""
		}
		return pythonCleanDocstring(string(src[open.EndByte():closer.StartByte()]))
	}
	return ""
}

// pythonCleanDocstring removes a docstring's indentation the way Python's inspect.cleandoc does.
// The first line loses its leading whitespace.
// Every later line loses the indentation that the non-blank later lines share.
// Leading and trailing blank lines are dropped, as is the carriage return of a CRLF line ending.
func pythonCleanDocstring(raw string) string {
	lines := strings.Split(raw, "\n")
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	indent := -1
	for _, line := range lines[1:] {
		content := strings.TrimLeft(line, " \t")
		if content == "" {
			continue
		}
		if n := len(line) - len(content); indent < 0 || n < indent {
			indent = n
		}
	}
	lines[0] = strings.TrimLeft(lines[0], " \t")
	for i := 1; i < len(lines); i++ {
		if indent >= 0 && len(lines[i]) >= indent {
			lines[i] = lines[i][indent:]
		} else {
			lines[i] = strings.TrimLeft(lines[i], " \t")
		}
	}
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t")
	}
	first, last := 0, len(lines)
	for first < last && lines[first] == "" {
		first++
	}
	for last > first && lines[last-1] == "" {
		last--
	}
	return strings.Join(lines[first:last], "\n")
}

// Header implements Strategy by returning the module docstring, or "" when the module has none.
func (pythonStrategy) Header(root *ts.Node, src []byte) string {
	return pythonDocstring(root, src)
}

// Package implements Strategy by returning "": a Python file declares no package, and its unit comes from its path.
func (pythonStrategy) Package(root *ts.Node, src []byte) string {
	return ""
}

// PackageDoc implements Strategy by returning the first paragraph of the module docstring.
// It is the package documentation only for a package's __init__.py, which the directory answer selects by name.
func (pythonStrategy) PackageDoc(root *ts.Node, src []byte) string {
	return FirstParagraph(pythonDocstring(root, src))
}

// Generated implements Strategy by delegating to GeneratedByBanner("python", ...).
// It passes the comment lines before the module's first statement, with "#" stripped.
func (pythonStrategy) Generated(root *ts.Node, src []byte) bool {
	var comments []string
	for _, block := range LeadingBlocks(root, src) {
		comments = append(comments, StripLineComment(block.Raw, "#"))
	}
	generated, _ := GeneratedByBanner(string(glyph.Python), strings.Join(comments, "\n"))
	return generated
}

// TestFile implements Strategy by delegating to TestFileByName("python", base).
func (pythonStrategy) TestFile(base string) bool {
	isTest, _ := TestFileByName(string(glyph.Python), base)
	return isTest
}
