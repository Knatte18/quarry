// gonew.go renames calls of Go's builtin new in the copy of a Go source the grammar parses.
// The Go grammar takes only a type as new's operand, where Go 1.26 admits any expression.

package treesitter

import (
	"bytes"
	"go/scanner"
	"go/token"
)

// goNewPlaceholder is the identifier a renamed new becomes.
// It has new's length, so every byte offset of the parse matches the source the caller holds.
const goNewPlaceholder = "neW"

// goTypeOnlyOpeners are the tokens that open an operand the grammar parses only as a type, never as a call argument.
// "<-" opens one only before "chan", so it is not listed.
var goTypeOnlyOpeners = map[token.Token]bool{
	token.LBRACK:    true,
	token.MAP:       true,
	token.STRUCT:    true,
	token.CHAN:      true,
	token.FUNC:      true,
	token.INTERFACE: true,
}

// goToken is one token of a scanned Go source: its kind, its text and its byte offset.
type goToken struct {
	kind   token.Token
	text   string
	offset int
}

// opensGoTypeOnlyOperand reports whether operand, the tokens after new's '(', opens a type only new's own rule parses.
// It looks past any leading '*' and any '(' that encloses the rest of the operand.
func opensGoTypeOnlyOperand(operand []goToken) bool {
	for i, t := range operand {
		switch t.kind {
		case token.MUL:
		case token.LPAREN:
			// A group with more of the operand after it, as in (*[4]byte)(b), starts an expression.
			if !goParenEndsOperand(operand[i:]) {
				return false
			}
		case token.ARROW:
			return i+1 < len(operand) && operand[i+1].kind == token.CHAN
		default:
			return goTypeOnlyOpeners[t.kind]
		}
	}
	return false
}

// goParenEndsOperand reports whether the '(' that starts tokens closes right before a ')' or a ','.
func goParenEndsOperand(tokens []goToken) bool {
	depth := 0
	for i, t := range tokens {
		switch t.kind {
		case token.LPAREN:
			depth++
		case token.RPAREN:
			depth--
			if depth == 0 {
				return i+1 < len(tokens) && (tokens[i+1].kind == token.RPAREN || tokens[i+1].kind == token.COMMA)
			}
		}
	}
	return false
}

// rewriteGoNewCalls returns src with every call of the builtin new renamed to goNewPlaceholder,
// so the Go grammar parses the call as an ordinary call.
// A call whose operand is a type only new's own rule parses, such as *[]int, keeps new.
// A new after a '.', or not followed by '(', is no builtin call and stays, and so does new in a comment or a literal.
// It returns src itself when it renames nothing, and a copy otherwise.
func rewriteGoNewCalls(src []byte) []byte {
	if !bytes.Contains(src, []byte("new")) {
		return src
	}
	fileSet := token.NewFileSet()
	file := fileSet.AddFile("", fileSet.Base(), len(src))
	var s scanner.Scanner
	s.Init(file, src, nil, 0)
	var tokens []goToken
	for {
		pos, kind, text := s.Scan()
		if kind == token.EOF {
			break
		}
		tokens = append(tokens, goToken{kind: kind, text: text, offset: file.Offset(pos)})
	}

	var rewritten []byte
	for i := 0; i+2 < len(tokens); i++ {
		call := tokens[i].kind == token.IDENT && tokens[i].text == "new" && tokens[i+1].kind == token.LPAREN
		afterSelector := i > 0 && tokens[i-1].kind == token.PERIOD
		if !call || afterSelector || opensGoTypeOnlyOperand(tokens[i+2:]) {
			continue
		}
		if rewritten == nil {
			rewritten = bytes.Clone(src)
		}
		copy(rewritten[tokens[i].offset:], goNewPlaceholder)
	}
	if rewritten == nil {
		return src
	}
	return rewritten
}
