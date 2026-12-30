// csharpcompound.go blanks the "=" of C# compound assignment operator declarations in the copy the grammar parses.
// The C# grammar knows no operator declaration of C# 14 such as "operator +=".

package treesitter

import "bytes"

// csharpCompoundOperators are the compound assignment operators a C# type may declare.
var csharpCompoundOperators = []string{"+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "<<=", ">>=", ">>>="}

// rewriteCSharpCompoundOperators returns src with a space for the "=" of every compound assignment operator it declares.
// "operator +=" becomes "operator + ", and every byte offset still matches src.
// It returns src itself when src declares none, and a copy otherwise.
func rewriteCSharpCompoundOperators(src []byte) []byte {
	if !bytes.Contains(src, []byte("operator")) {
		return src
	}
	tokens := scanCSharp(src)
	var rewritten []byte
	for i, t := range tokens {
		if t.text != "operator" {
			continue
		}
		next := i + 1
		if next < len(tokens) && tokens[next].text == "checked" {
			next++
		}
		if next == len(tokens) {
			break
		}
		for _, operator := range csharpCompoundOperators {
			if !bytes.HasPrefix(src[tokens[next].start:], []byte(operator)) {
				continue
			}
			if rewritten == nil {
				rewritten = bytes.Clone(src)
			}
			rewritten[tokens[next].start+len(operator)-1] = ' '
		}
	}
	if rewritten == nil {
		return src
	}
	return rewritten
}
