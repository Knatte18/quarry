// rustthreadlocal.go opens the thread_local! calls of a Rust source in the copy the grammar parses.
// The Rust grammar gives a macro call's arguments as a token tree, so the statics declared in one are no items to it.

package treesitter

import (
	"bytes"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// rustThreadLocalPaths are the spellings of the standard library's thread_local macro.
var rustThreadLocalPaths = map[string]bool{
	"thread_local":        true,
	"std::thread_local":   true,
	"::std::thread_local": true,
}

// rewriteRustThreadLocals returns src with the statics of each thread_local! call as items beside the call's neighbours.
// "thread_local!{static A: u8 = 1}" becomes "let xxxxxxxx ;static A: u8 = 1;", and every byte offset still matches src.
// Only a call at the top of the file or of an inline module body is opened, since no item is read from any other block.
// The let declaration, which Rust allows in no such place, marks where a call opens.
// root is the root of src's parse.
// It returns nil when src holds no such call, and a copy otherwise.
func rewriteRustThreadLocals(root *ts.Node, src []byte) []byte {
	if !bytes.Contains(src, []byte("thread_local")) {
		return nil
	}
	var rewritten []byte
	var visit func(block *ts.Node)
	visit = func(block *ts.Node) {
		for i := uint(0); i < block.NamedChildCount(); i++ {
			item := block.NamedChild(i)
			if item.Kind() == "expression_statement" && item.NamedChildCount() > 0 {
				item = item.NamedChild(0)
			}
			switch item.Kind() {
			case "mod_item":
				if body := item.ChildByFieldName("body"); body != nil {
					visit(body)
				}
			case "macro_invocation":
				path := item.ChildByFieldName("macro")
				if path == nil || !rustThreadLocalPaths[string(src[path.StartByte():path.EndByte()])] {
					continue
				}
				if rewritten == nil {
					rewritten = bytes.Clone(src)
				}
				openRustCall(rewritten, item, path)
			}
		}
	}
	visit(root)
	return rewritten
}

// openRustCall overwrites, in dst, everything of the macro call but its arguments:
// its path with a let declaration's opening, its "!" with a space, and each of its two delimiters with ";".
func openRustCall(dst []byte, call, path *ts.Node) {
	start, end := int(path.StartByte()), int(path.EndByte())
	name := start + copy(dst[start:], "let ")
	copy(dst[name:end], bytes.Repeat([]byte{'x'}, end-name))
	for i := uint(0); i < call.ChildCount(); i++ {
		child := call.Child(i)
		switch child.Kind() {
		case "!":
			dst[child.StartByte()] = ' '
		case "token_tree":
			dst[child.StartByte()] = ';'
			dst[child.EndByte()-1] = ';'
		}
	}
}
