// csharpextension.go turns C# 14 extension blocks into class declarations in the copy the grammar parses.
// The C# grammar knows no extension block and reads one as a constructor.
// It also reads the receiver type of a block whose receiver has no name.

package treesitter

import (
	"bytes"
	"slices"
	"strings"
)

// csharpExtensionKeyword opens an extension block.
const csharpExtensionKeyword = "extension"

// csharpExtensionPlaceholder opens the class declaration an extension block becomes.
// It has the length of csharpExtensionKeyword, so every byte offset of the parse matches the source the caller holds.
const csharpExtensionPlaceholder = "class ext"

// csharpReceiverModifiers are the words a receiver parameter may carry before its type.
var csharpReceiverModifiers = map[string]bool{"ref": true, "in": true, "scoped": true, "readonly": true}

// rewriteCSharpExtensions returns src with every extension block opened as a class of the same length:
// "extension<T>(List<T> s) {" becomes "class ext<T>(List<T> s) {".
// Spaces replace a receiver written without a name, as in "extension(string) {".
// It returns src itself when src holds no extension block or declares a type named extension, and a copy otherwise.
func rewriteCSharpExtensions(src []byte) []byte {
	if !bytes.Contains(src, []byte(csharpExtensionKeyword)) {
		return src
	}
	tokens := scanCSharp(src)
	rewritten := bytes.Clone(src)
	found := false
	for i, t := range tokens {
		if t.text != csharpExtensionKeyword || i == 0 {
			continue
		}
		previous := tokens[i-1]
		if _, declaresType := csharpTypeKeywords[previous.text]; declaresType && previous.text != "namespace" {
			// Such a type's constructor is spelled like an extension block.
			return src
		}
		if previous.directive == "" && previous.text != "{" && previous.text != "}" && previous.text != ";" {
			continue
		}
		open, closing, ok := csharpExtensionReceiver(tokens, i)
		if !ok {
			continue
		}
		found = true
		copy(rewritten[t.start:], csharpExtensionPlaceholder)
		if !csharpNamesReceiver(tokens[open+1 : closing]) {
			blankBytes(rewritten, tokens[open].start, tokens[closing].end)
		}
	}
	if !found {
		return src
	}
	return rewritten
}

// csharpExtensionReceiver returns the indices of the parentheses around an extension block's receiver.
// Token i is the block's keyword.
// ok is false when no extension block opens there.
func csharpExtensionReceiver(tokens []csharpToken, i int) (open, closing int, ok bool) {
	open = i + 1
	if open < len(tokens) && tokens[open].text == "<" {
		end, closed := csharpGroupEnd(tokens, open)
		if !closed {
			return 0, 0, false
		}
		open = end + 1
	}
	if open >= len(tokens) || tokens[open].text != "(" {
		return 0, 0, false
	}
	closing, closed := csharpGroupEnd(tokens, open)
	if !closed || closing+1 >= len(tokens) {
		return 0, 0, false
	}
	next := tokens[closing+1].text
	return open, closing, next == "{" || next == "where"
}

// csharpClosers maps each token that opens a group to the one that closes it.
var csharpClosers = map[string]string{"<": ">", "(": ")", "[": "]"}

// csharpGroupEnd returns the index of the token that closes the group token open opens.
// ok is false when the group holds a brace or a semicolon, or never closes.
func csharpGroupEnd(tokens []csharpToken, open int) (end int, ok bool) {
	opener, closer := tokens[open].text, csharpClosers[tokens[open].text]
	depth := 0
	for i := open; i < len(tokens); i++ {
		switch tokens[i].text {
		case opener:
			depth++
		case closer:
			depth--
			if depth == 0 {
				return i, true
			}
		case "{", "}", ";":
			return 0, false
		}
	}
	return 0, false
}

// CSharpReceiverType returns head's first parenthesized text, without comments and leading attribute lists.
// head is the source of an extension block from after its name and type parameters up to its body,
// and its receiver has no name.
func CSharpReceiverType(head []byte) string {
	tokens := scanCSharp(head)
	open := slices.IndexFunc(tokens, func(t csharpToken) bool { return t.text == "(" })
	if open < 0 {
		return ""
	}
	closing, ok := csharpGroupEnd(tokens, open)
	if !ok {
		return ""
	}
	var receiver strings.Builder
	end := 0
	for _, t := range csharpWithoutAttributes(tokens[open+1 : closing]) {
		if t.start > end {
			receiver.WriteByte(' ')
		}
		receiver.Write(head[t.start:t.end])
		end = t.end
	}
	return strings.TrimSpace(receiver.String())
}

// csharpWithoutAttributes returns receiver, the tokens of a receiver parameter, without its leading attribute lists.
func csharpWithoutAttributes(receiver []csharpToken) []csharpToken {
	for len(receiver) > 0 && receiver[0].text == "[" {
		end, ok := csharpGroupEnd(receiver, 0)
		if !ok {
			return nil
		}
		receiver = receiver[end+1:]
	}
	return receiver
}

// csharpNamesReceiver reports whether receiver, the tokens of a receiver parameter, holds a name after its type.
func csharpNamesReceiver(receiver []csharpToken) bool {
	receiver = csharpWithoutAttributes(receiver)
	if len(receiver) < 2 || !csharpIsWord(receiver[len(receiver)-1].text) {
		return false
	}
	switch before := receiver[len(receiver)-2].text; before {
	case ">", "]", ")", "?", "*":
		return true
	default:
		return csharpIsWord(before) && !csharpReceiverModifiers[before]
	}
}

// csharpIsWord reports whether text is an identifier, a keyword or a number.
func csharpIsWord(text string) bool {
	return text != "" && (text[0] == '@' || csharpWordByte(text[0]))
}

// blankBytes overwrites the bytes of src from start to end with spaces, line breaks excepted.
func blankBytes(src []byte, start, end int) {
	for i := start; i < end; i++ {
		if src[i] != '\n' && src[i] != '\r' {
			src[i] = ' '
		}
	}
}
