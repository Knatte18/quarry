// rust_type.go holds CanonicalRustType, the one canonical spelling of a Rust type or generic argument list,
// and the tokenizer the Rust alphabet also splits a member with.

package glyph

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// rustTokenKind classifies one lexical unit of a Rust type spelling.
type rustTokenKind int

const (
	// rustWord is an identifier, keyword or number.
	rustWord rustTokenKind = iota
	// rustLifetime is a quote followed by an identifier, such as 'a or 'static.
	rustLifetime
	// rustChar is a char literal such as 'x' or '\n', one opaque unit so its content is never read as punctuation.
	rustChar
	// rustPunct is one punctuation unit; "->" and "::" are one unit each.
	rustPunct
)

// rustTypeToken is one lexical unit of a Rust type spelling and the byte offset it starts at.
// A raw identifier is a word whose text omits its "r#" prefix, with raw set and start at the prefix.
type rustTypeToken struct {
	text  string
	kind  rustTokenKind
	start int
	raw   bool
}

// CanonicalRustType returns the canonical spelling of a Rust type or generic argument list.
// Comments and whitespace are removed, except one space between two adjacent words.
// Every lifetime is removed with the "," or "+" that joins it, and a "<>" list left empty is removed too.
// A higher-ranked "for<...>" binder is removed whole.
// A raw identifier is spelled without its "r#" prefix,
// except "r#for" before a "<" list, which would otherwise read as a binder.
// A char literal is kept as written, and everything else, path qualifiers included, is kept as the source writes it.
// The function is total and idempotent: canonicalising a canonical spelling returns it unchanged.
func CanonicalRustType(s string) string {
	return spellRustTokens(dropRustLifetimes(tokenizeRustType(s)))
}

// dropRustLifetimes removes every higher-ranked binder, every lifetime with the "," or "+" joining it,
// and every "<>" list the removals leave empty.
// Inside "{}" no binder or list is removed, since there "<" and ">" are comparison operators.
func dropRustLifetimes(tokens []rustTypeToken) []rustTypeToken {
	kept := make([]rustTypeToken, 0, len(tokens))
	braces := 0
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		last := len(kept) - 1
		switch {
		case tok.kind == rustLifetime:
			if last >= 0 && isRustLifetimeJoiner(kept[last]) {
				kept = kept[:last]
			} else if i+1 < len(tokens) && isRustLifetimeJoiner(tokens[i+1]) {
				i++
			}
			continue
		case tok.text == "{":
			braces++
		case tok.text == "}" && braces > 0:
			braces--
		case braces > 0:
		case tok.text == "<" && last >= 0 && kept[last].kind == rustWord && kept[last].text == "for" && !kept[last].raw:
			kept = kept[:last]
			i = rustClosingAngle(tokens, i)
			continue
		case tok.text == ">" && last >= 0 && kept[last].text == "<":
			kept = kept[:last]
			continue
		}
		kept = append(kept, tok)
	}
	return kept
}

// isRustLifetimeJoiner reports whether tok is the "," or "+" that joins a lifetime to its neighbour.
func isRustLifetimeJoiner(tok rustTypeToken) bool {
	return tok.kind == rustPunct && (tok.text == "," || tok.text == "+")
}

// rustClosingAngle returns the index of the ">" closing the "<" at tokens[open], or the last index when none does.
func rustClosingAngle(tokens []rustTypeToken, open int) int {
	depth := 0
	for i := open; i < len(tokens); i++ {
		switch tokens[i].text {
		case "<":
			depth++
		case ">":
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return len(tokens) - 1
}

// spellRustTokens joins tokens with no space between them,
// except one between two words and one between two tokens that would otherwise read back
// as a comment opener or a raw identifier prefix.
func spellRustTokens(tokens []rustTypeToken) string {
	var out strings.Builder
	for i, tok := range tokens {
		if i > 0 {
			prev := tokens[i-1]
			bothWords := prev.kind == rustWord && tok.kind == rustWord
			commentOpener := prev.text == "/" && (tok.text == "/" || tok.text == "*")
			rawPrefix := prev.text == "r" && tok.text == "#" && i+1 < len(tokens) && startsRustName(tokens[i+1].text)
			if bothWords || commentOpener || rawPrefix {
				out.WriteByte(' ')
			}
		}
		if tok.raw && tok.text == "for" && i+1 < len(tokens) && tokens[i+1].text == "<" {
			out.WriteString("r#")
		}
		out.WriteString(tok.text)
	}
	return out.String()
}

// tokenizeRustType splits s into words, lifetimes, char literals and punctuation units,
// discarding whitespace and comments.
func tokenizeRustType(s string) []rustTypeToken {
	var tokens []rustTypeToken
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case unicode.IsSpace(r):
			i += size
		case strings.HasPrefix(s[i:], "//"):
			end := strings.IndexByte(s[i:], '\n')
			if end < 0 {
				i = len(s)
			} else {
				i += end + 1
			}
		case strings.HasPrefix(s[i:], "/*"):
			i = rustBlockCommentEnd(s, i)
		case strings.HasPrefix(s[i:], "r#") && startsRustName(s[i+2:]):
			end := rustWordEnd(s, i+2)
			tokens = append(tokens, rustTypeToken{text: s[i+2 : end], kind: rustWord, start: i, raw: true})
			i = end
		case isRustWordRune(r):
			end := rustWordEnd(s, i)
			tokens = append(tokens, rustTypeToken{text: s[i:end], kind: rustWord, start: i})
			i = end
		case r == '\'':
			if n := rustCharLiteralLength(s[i:]); n > 0 {
				tokens = append(tokens, rustTypeToken{text: s[i : i+n], kind: rustChar, start: i})
				i += n
				continue
			}
			if startsRustName(s[i+1:]) {
				end := rustWordEnd(s, i+1)
				tokens = append(tokens, rustTypeToken{text: s[i:end], kind: rustLifetime, start: i})
				i = end
				continue
			}
			// A quote that opens neither a lifetime nor a char literal is dropped:
			// kept, it could read back as either once the text after it moves up against it.
			i++
		case strings.HasPrefix(s[i:], "->"), strings.HasPrefix(s[i:], "::"):
			tokens = append(tokens, rustTypeToken{text: s[i : i+2], kind: rustPunct, start: i})
			i += 2
		default:
			tokens = append(tokens, rustTypeToken{text: s[i : i+size], kind: rustPunct, start: i})
			i += size
		}
	}
	return tokens
}

// startsRustName reports whether s opens with a letter or "_".
func startsRustName(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return r == '_' || unicode.IsLetter(r)
}

// rustWordEnd returns the byte offset just past the run of word runes starting at s[start].
func rustWordEnd(s string, start int) int {
	i := start
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		if !isRustWordRune(r) {
			break
		}
		i += size
	}
	return i
}

// rustBlockCommentEnd returns the byte offset just past the block comment opening at s[start],
// counting nested comments as Rust does, or len(s) when the comment never closes.
func rustBlockCommentEnd(s string, start int) int {
	depth := 0
	for i := start; i < len(s); {
		switch {
		case strings.HasPrefix(s[i:], "/*"):
			depth++
			i += 2
		case strings.HasPrefix(s[i:], "*/"):
			depth--
			i += 2
			if depth == 0 {
				return i
			}
		default:
			i++
		}
	}
	return len(s)
}

// rustCharLiteralLength returns the byte length of the char literal rest opens with, or 0 when its quote opens none.
// rest starts with a quote: a literal is one rune and a closing quote, or a backslash escape running to the next quote.
func rustCharLiteralLength(rest string) int {
	body := rest[1:]
	if body == "" {
		return 0
	}
	if body[0] == '\\' {
		_, escaped := utf8.DecodeRuneInString(body[1:])
		if escaped == 0 {
			return 0
		}
		closing := strings.IndexByte(body[1+escaped:], '\'')
		if closing < 0 {
			return 0
		}
		return 1 + 1 + escaped + closing + 1
	}
	_, size := utf8.DecodeRuneInString(body)
	if len(body) > size && body[size] == '\'' {
		return 1 + size + 1
	}
	return 0
}

// isRustWordRune reports whether r can belong to an identifier, keyword or number.
func isRustWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}
