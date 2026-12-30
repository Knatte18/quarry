// typescriptaccessor.go blanks the accessor keyword of TypeScript class fields in the copy the grammar parses.
// The TypeScript grammars take the keyword only where no other modifier stands before it.

package treesitter

import (
	"bytes"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// typeScriptAccessorKeyword makes a class field an accessor field.
const typeScriptAccessorKeyword = "accessor"

// typeScriptFieldModifiers are the modifiers after which the grammars read the accessor keyword as the field's name.
var typeScriptFieldModifiers = map[string]bool{
	"static": true, "abstract": true, "override": true, "readonly": true, "declare": true,
}

// rewriteTypeScriptAccessors returns src with spaces for each accessor keyword after another modifier:
// "static accessor s" becomes "static          s", and every byte offset still matches src.
// root is the root of src's parse.
// It returns nil when src holds none, and a copy otherwise.
func rewriteTypeScriptAccessors(root *ts.Node, src []byte) []byte {
	if !bytes.Contains(src, []byte(typeScriptAccessorKeyword)) {
		return nil
	}
	var rewritten []byte
	previous := ""
	var visit func(n *ts.Node)
	visit = func(n *ts.Node) {
		if n.ChildCount() > 0 {
			for i := uint(0); i < n.ChildCount(); i++ {
				visit(n.Child(i))
			}
			return
		}
		start, end := int(n.StartByte()), int(n.EndByte())
		if start == end {
			return
		}
		text := string(src[start:end])
		if text == typeScriptAccessorKeyword && typeScriptFieldModifiers[previous] && typeScriptNameFollows(src[end:]) {
			if rewritten == nil {
				rewritten = bytes.Clone(src)
			}
			blankBytes(rewritten, start, end)
		}
		previous = text
	}
	visit(root)
	return rewritten
}

// typeScriptNameFollows reports whether rest opens with a member's name on its first line.
// Block comments may stand before the name.
// A line break, one inside a comment too, ends a field named accessor.
func typeScriptNameFollows(rest []byte) bool {
	rest = bytes.TrimLeft(rest, " \t")
	for bytes.HasPrefix(rest, []byte("/*")) {
		comment, after, closed := bytes.Cut(rest[2:], []byte("*/"))
		if !closed || bytes.ContainsAny(comment, "\r\n") {
			return false
		}
		rest = bytes.TrimLeft(after, " \t")
	}
	if len(rest) == 0 {
		return false
	}
	c := rest[0]
	return c >= 0x80 || c == '_' || c == '$' || c == '#' || c == '[' || c == '"' || c == '\'' ||
		'0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}
