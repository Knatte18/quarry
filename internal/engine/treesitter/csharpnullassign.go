// csharpnullassign.go blanks the "?" of C# null-conditional assignments in the copy the grammar parses.
// The C# grammar takes a null-conditional access such as "p?.T" only as a value, where C# 14 also assigns to one.

package treesitter

import "bytes"

// csharpAssignments are the assignment operators, the longest first where one starts another.
var csharpAssignments = append([]string{"??="}, csharpCompoundOperators...)

// rewriteCSharpNullAssignments returns src with a space for each "?" of an assignment's null-conditional target:
// "p?.T = 1" becomes "p .T = 1", and every byte offset still matches src.
// It returns nil when src holds none, and a copy otherwise.
func rewriteCSharpNullAssignments(src []byte) []byte {
	if !bytes.Contains(src, []byte("?.")) && !bytes.Contains(src, []byte("?[")) {
		return nil
	}
	tokens := scanCSharp(src)
	var rewritten []byte
	for i, t := range tokens {
		if t.text != "?" || !csharpAssignsThrough(src, tokens, i) {
			continue
		}
		if rewritten == nil {
			rewritten = bytes.Clone(src)
		}
		rewritten[t.start] = ' '
	}
	return rewritten
}

// csharpAssignsThrough reports whether the "?" at token i is part of a chain of accesses an assignment operator follows.
func csharpAssignsThrough(src []byte, tokens []csharpToken, i int) bool {
	for i < len(tokens) {
		switch tokens[i].text {
		case "?":
			next := i + 1
			if next == len(tokens) || tokens[next].start != tokens[i].end ||
				tokens[next].text != "." && tokens[next].text != "[" {
				return csharpAssignsAt(src, tokens[i].start)
			}
			i = next
		case ".":
			if i+1 == len(tokens) || !csharpIsWord(tokens[i+1].text) {
				return false
			}
			i += 2
		case "!":
			i++
		case "[", "(", "<":
			if csharpAssignsAt(src, tokens[i].start) {
				return true
			}
			end, ok := csharpGroupEnd(tokens, i)
			if !ok {
				return false
			}
			i = end + 1
		default:
			return csharpAssignsAt(src, tokens[i].start)
		}
	}
	return false
}

// csharpAssignsAt reports whether an assignment operator starts at offset start of src.
func csharpAssignsAt(src []byte, start int) bool {
	rest := src[start:]
	for _, operator := range csharpAssignments {
		if bytes.HasPrefix(rest, []byte(operator)) {
			return true
		}
	}
	return bytes.HasPrefix(rest, []byte("=")) && !bytes.HasPrefix(rest, []byte("==")) && !bytes.HasPrefix(rest, []byte("=>"))
}
