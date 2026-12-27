// csharpscan.go splits a C# source into the tokens and directive lines that finding its conditional blocks needs.
// It looks past comments, strings and characters, so nothing inside one is taken for a brace or a directive.

package treesitter

import (
	"bytes"
	"strings"
)

// csharpToken is one token of a scanned C# source, or one directive line.
type csharpToken struct {
	// text is the token's text, "" for a literal or a directive.
	text string
	// directive is the name of the directive, such as "if", and "" for a token.
	directive string
	// start and end are the byte offsets of the token, or of the directive line without its line break.
	start, end int
}

// csharpOperators are the operators that hold a "=" or ":" that neither starts a value nor a base list.
var csharpOperators = []string{"=>", "==", "!=", "<=", ">=", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "??=", "::"}

// scanCSharp returns the tokens and directive lines of src in source order, comments left out.
func scanCSharp(src []byte) []csharpToken {
	var tokens []csharpToken
	lineStart := true
	for i := 0; i < len(src); {
		rest := src[i:]
		switch c := src[i]; {
		case c == '\n':
			lineStart = true
			i++
			continue
		case c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v':
			i++
			continue
		case bytes.HasPrefix(rest, []byte("\uFEFF")):
			i += len("\uFEFF")
			continue
		case bytes.HasPrefix(rest, []byte("//")):
			i = csharpLineEnd(src, i)
			continue
		case bytes.HasPrefix(rest, []byte("/*")):
			i = csharpEndAfter(src, i+2, "*/")
			continue
		case c == '#' && lineStart:
			end := csharpLineEnd(src, i)
			tokens = append(tokens, csharpToken{directive: csharpDirectiveName(src[i+1 : end]), start: i, end: end})
			i = end
			continue
		}
		lineStart = false
		end, text := csharpTokenEnd(src, i)
		tokens = append(tokens, csharpToken{text: text, start: i, end: end})
		i = end
	}
	return tokens
}

// csharpDirectiveName returns the directive's name from line, the text after its "#".
// A line with no name yields "#", which names no directive.
func csharpDirectiveName(line []byte) string {
	line = bytes.TrimLeft(line, " \t")
	end := 0
	for end < len(line) && csharpWordByte(line[end]) {
		end++
	}
	if end == 0 {
		return "#"
	}
	return string(line[:end])
}

// csharpTokenEnd returns the offset after the token that starts at i, and its text, "" for a literal.
func csharpTokenEnd(src []byte, i int) (end int, text string) {
	if end, ok := csharpStringEnd(src, i); ok {
		return end, ""
	}
	if src[i] == '\'' {
		return csharpQuotedEnd(src, i+1, '\''), ""
	}
	end = i
	if src[i] == '@' {
		end++
	}
	for end < len(src) && csharpWordByte(src[end]) {
		end++
	}
	if end > i {
		return end, string(src[i:end])
	}
	for _, operator := range csharpOperators {
		if bytes.HasPrefix(src[i:], []byte(operator)) {
			return i + len(operator), operator
		}
	}
	return i + 1, string(src[i : i+1])
}

// csharpWordByte reports whether c is part of an identifier, a keyword or a number.
// Every byte of a character outside ASCII counts.
func csharpWordByte(c byte) bool {
	return c == '_' || c >= 0x80 || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// csharpLineEnd returns the offset of the line break that ends the line i is on, or the end of src.
func csharpLineEnd(src []byte, i int) int {
	if n := bytes.IndexAny(src[i:], "\r\n"); n >= 0 {
		return i + n
	}
	return len(src)
}

// csharpEndAfter returns the offset after the next closing at or after i, or the end of src.
func csharpEndAfter(src []byte, i int, closing string) int {
	if n := bytes.Index(src[min(i, len(src)):], []byte(closing)); n >= 0 {
		return i + n + len(closing)
	}
	return len(src)
}

// csharpQuotedEnd returns the offset after the quote that closes a character or a string whose text starts at i.
// A backslash escapes the character after it.
// An unclosed one ends with its line.
func csharpQuotedEnd(src []byte, i int, quote byte) int {
	for ; i < len(src); i++ {
		switch src[i] {
		case quote:
			return i + 1
		case '\n':
			return i
		case '\\':
			i++
		}
	}
	return len(src)
}

// csharpStringEnd returns the offset after the string that starts at i, of any form C# has.
// ok is false when no string starts there.
func csharpStringEnd(src []byte, i int) (end int, ok bool) {
	open := i
	for open < len(src) && (src[open] == '$' || src[open] == '@') {
		open++
	}
	if open == len(src) || src[open] != '"' {
		return 0, false
	}
	prefix := src[i:open]
	quotes := 0
	for open+quotes < len(src) && src[open+quotes] == '"' {
		quotes++
	}
	verbatim, interpolated := bytes.ContainsRune(prefix, '@'), bytes.ContainsRune(prefix, '$')
	switch {
	case quotes >= 3 && !verbatim:
		return csharpEndAfter(src, open+quotes, strings.Repeat(`"`, quotes)), true
	case interpolated:
		return csharpInterpolatedEnd(src, open+1, verbatim), true
	case verbatim:
		return csharpVerbatimEnd(src, open+1), true
	}
	return csharpQuotedEnd(src, open+1, '"'), true
}

// csharpVerbatimEnd returns the offset after the quote that closes a verbatim string whose text starts at i.
func csharpVerbatimEnd(src []byte, i int) int {
	for ; i < len(src); i++ {
		if src[i] != '"' {
			continue
		}
		if i+1 == len(src) || src[i+1] != '"' {
			return i + 1
		}
		i++
	}
	return len(src)
}

// csharpInterpolatedEnd returns the offset after the quote that closes an interpolated string whose text starts at i.
// An unclosed one that is not verbatim ends with its line.
func csharpInterpolatedEnd(src []byte, i int, verbatim bool) int {
	for i < len(src) {
		next := byte(0)
		if i+1 < len(src) {
			next = src[i+1]
		}
		switch c := src[i]; {
		case c == '{' && next == '{', c == '"' && verbatim && next == '"', c == '\\' && !verbatim:
			i += 2
		case c == '{':
			i = csharpHoleEnd(src, i+1)
		case c == '"':
			return i + 1
		case c == '\n' && !verbatim:
			return i
		default:
			i++
		}
	}
	return len(src)
}

// csharpHoleEnd returns the offset after the brace that closes an interpolation whose expression starts at i.
func csharpHoleEnd(src []byte, i int) int {
	depth, grouped := 1, 0
	for i < len(src) {
		end, text := csharpTokenEnd(src, i)
		i = end
		switch text {
		case "(", "[":
			grouped++
		case ")", "]":
			grouped--
		case ":":
			// A colon outside every group starts the format clause, which holds text and not tokens.
			if depth == 1 && grouped == 0 {
				return csharpEndAfter(src, i, "}")
			}
		case "{":
			depth++
		case "}":
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return len(src)
}
