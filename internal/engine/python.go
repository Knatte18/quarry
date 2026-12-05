// python.go implements the Python Strategy and the Python header, generated-file and test-file rules.
// The strategy extracts classes and defs through class bodies, def bodies and compound-statement blocks.
// It registers itself under the canonical language name "python" from this file's own init.

package engine

import (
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
// An id that fails glyph.Parse is left out of the symbol slice and reported in the dropped list.
// With unit "" every id fails.
func (pythonStrategy) Symbols(unit string, root *ts.Node, src []byte) ([]Symbol, []DroppedSymbol) {
	w := &pythonWalker{unit: unit, src: src, symbols: make([]Symbol, 0)}
	w.walkScope(root, nil, false)
	return w.symbols, w.dropped
}

// walkScope visits the named children of n, which sits in the scope whose owner chain is owners;
// inClass reports that the scope is a class body.
// It descends through every node that is not a class or def, since only compound statements below a scope can hold one.
func (w *pythonWalker) walkScope(n *ts.Node, owners []string, inClass bool) {
	for i := uint(0); i < n.NamedChildCount(); i++ {
		child := n.NamedChild(i)
		switch child.Kind() {
		case "decorated_definition":
			if definition := child.ChildByFieldName("definition"); definition != nil {
				w.declare(child, definition, owners, inClass)
			}
		case "class_definition", "function_definition":
			w.declare(child, child, owners, inClass)
		default:
			w.walkScope(child, owners, inClass)
		}
	}
}

// declare mints the symbol of definition, a class or def, and walks its body as the scope it opens.
// span is the decorated definition holding definition when it has decorators, and definition itself otherwise.
func (w *pythonWalker) declare(span, definition *ts.Node, owners []string, inClass bool) {
	name := ""
	if nameNode := definition.ChildByFieldName("name"); nameNode != nil {
		name = NodeText(nameNode, w.src)
	}
	isClass := definition.Kind() == "class_definition"
	kind := KindFunction
	switch {
	case isClass:
		kind = KindType
	case inClass:
		kind = KindMethod
	}
	body := definition.ChildByFieldName("body")
	w.mint(kind, span, definition, body, owners, name)

	if body != nil {
		chain := append(append([]string(nil), owners...), name)
		w.walkScope(body, chain, isClass)
	}
}

// mint builds the Symbol for one class or def, or records it as dropped when its id does not parse.
func (w *pythonWalker) mint(kind Kind, span, definition, body *ts.Node, owners []string, name string) {
	g := glyph.Glyph{Lang: glyph.Python, Unit: w.unit, Name: name}
	if len(owners) > 0 {
		g.Owner = append([]string(nil), owners...)
	}
	id := g.String()
	declStart, bodyStart, declEnd := goDeclOffsets(span, body)
	if _, err := glyph.Parse(glyph.Python, id); err != nil {
		w.dropped = append(w.dropped, DroppedSymbol{ID: id, Err: err, DeclStart: declStart, DeclEnd: declEnd})
		return
	}

	signature, sigEnd := pythonHead(definition, body, w.src)
	start, end := Line(span)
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
