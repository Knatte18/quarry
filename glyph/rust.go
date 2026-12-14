// rust.go implements the Rust alphabet.
// It holds the syntax parseRust checks a unit and member half against when Lang is Rust.

package glyph

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// rustExtension is the file extension a Rust unit's last segment ends in.
const rustExtension = ".rs"

// parseRust checks unit and member against the Rust alphabet and, on success, returns the Glyph they name.
// input is the original whole string, carried through so every *ParseError has Input set to it.
// The unit is validated first and the member second, so a string failing both reports the unit's reason.
// An empty member is the self form.
// Params is always nil: a trait qualifier's generic arguments are one Owner component, never a parameter list.
func parseRust(input, unit, member string) (Glyph, error) {
	if err := checkRustUnit(input, unit); err != nil {
		return Glyph{}, err
	}
	if member == "" {
		return Glyph{Lang: Rust, Unit: unit}, nil
	}
	owner, name, err := checkRustMember(input, member)
	if err != nil {
		return Glyph{}, err
	}
	return Glyph{Lang: Rust, Unit: unit, Owner: owner, Name: name}, nil
}

// rustError builds the *ParseError every Rust check returns.
func rustError(input string, reason Reason, detail string) error {
	return &ParseError{Lang: Rust, Input: input, Reason: reason, Detail: detail}
}

// checkRustRawIdentifiers rejects a member component holding a raw identifier,
// naming the component's canonical spelling, which drops the "r#" prefix.
// A glyph spells r#type as type, since Rust reads both as one identifier.
// It runs on the whole input before the separator count, which would otherwise report the raw prefix's "#".
// A member whose brackets do not close in order passes.
func checkRustRawIdentifiers(input string) error {
	_, member, _ := strings.Cut(input, "#")
	components, ok := splitRustMember(member)
	if !ok {
		return nil
	}
	for _, c := range components {
		if slices.ContainsFunc(tokenizeRustType(c), func(tok rustTypeToken) bool { return tok.raw }) {
			return rustError(input, ReasonRawIdentifier, CanonicalRustType(c))
		}
	}
	return nil
}

// checkRustUnit validates unit as a repository-relative file path:
// the Go unit rules for every "/"-separated segment, and a last segment ending in ".rs", lower case.
func checkRustUnit(input, unit string) error {
	if err := checkGoUnit(Rust, input, unit); err != nil {
		return err
	}
	last := unit[strings.LastIndexByte(unit, '/')+1:]
	if !strings.HasSuffix(last, rustExtension) {
		return rustError(input, ReasonUnitExtension, last)
	}
	return nil
}

// checkRustMember validates member as "."-joined components and splits it into the owner chain and the name.
// Every component is an identifier, except that the last may end in one "!" marking a macro,
// and the second-to-last, after at least one owner, may be a trait qualifier carrying generic arguments.
// The owner chain is nil for a file-level name.
func checkRustMember(input, member string) (owner []string, name string, err error) {
	components, ok := splitRustMember(member)
	if !ok {
		return nil, "", rustError(input, ReasonUnbalancedBrackets, member)
	}
	for _, c := range components {
		if c == "" {
			return nil, "", rustError(input, ReasonMemberEmptyComponent, "")
		}
	}
	last := len(components) - 1
	for i, c := range components {
		if strings.ContainsRune(c, '<') {
			err = checkRustQualifier(input, c, i >= 1 && i == last-1)
		} else {
			err = checkRustNameComponent(input, c, i == last)
		}
		if err != nil {
			return nil, "", err
		}
	}
	if last > 0 {
		owner = components[:last]
	}
	return owner, components[last], nil
}

// splitRustMember splits member on every "." outside "<>", "()", "[]" and "{}".
// Inside "{}" only braces are counted, and a char literal is one opaque token.
// ok is false when the brackets do not close in order.
func splitRustMember(member string) (components []string, ok bool) {
	var open []string
	start := 0
	for _, tok := range tokenizeRustType(member) {
		inBraces := len(open) > 0 && open[len(open)-1] == "{"
		switch tok.text {
		case "{":
			open = append(open, tok.text)
		case "}":
			if !inBraces {
				return nil, false
			}
			open = open[:len(open)-1]
		case "<", "(", "[":
			if !inBraces {
				open = append(open, tok.text)
			}
		case ">", ")", "]":
			if inBraces {
				continue
			}
			if len(open) == 0 || open[len(open)-1] != rustOpeningBracket[tok.text] {
				return nil, false
			}
			open = open[:len(open)-1]
		case ".":
			if len(open) == 0 {
				components = append(components, member[start:tok.start])
				start = tok.start + 1
			}
		}
	}
	if len(open) > 0 {
		return nil, false
	}
	return append(components, member[start:]), true
}

// rustOpeningBracket maps each closing bracket a member split counts outside braces to its opening bracket.
var rustOpeningBracket = map[string]string{">": "<", ")": "(", "]": "["}

// checkRustQualifier validates c, a component holding "<", as a trait qualifier:
// an identifier followed by one generic argument list in its canonical spelling.
// A component holding "<" anywhere but the qualifier position is rejected with its bare name as the fix,
// since an impl's self type and every other owner drop their generic arguments.
func checkRustQualifier(input, c string, qualifierPosition bool) error {
	base := c[:strings.IndexByte(c, '<')]
	if !qualifierPosition {
		return rustError(input, ReasonMemberTypeParams, CanonicalRustType(base))
	}
	canonical := CanonicalRustType(c)
	// Only a control rune the canonical spelling keeps is rejected here:
	// a tab or newline it drops gets that spelling as the fix.
	for _, r := range canonical {
		if isASCIIControl(r) {
			return rustError(input, ReasonMemberBadRune, fmt.Sprintf("%q", r))
		}
	}
	if canonical != c {
		return rustError(input, ReasonNonCanonicalType, canonical)
	}
	if !isRustIdentifier(base) {
		return rustError(input, ReasonMemberNotIdentifier, base)
	}
	if !rustListClosesAtEnd(c[len(base):]) {
		return rustError(input, ReasonMemberNotIdentifier, c)
	}
	return nil
}

// rustListClosesAtEnd reports whether the "<" list opens with closes at list's last token.
// list starts with "<" and its brackets close in order.
func rustListClosesAtEnd(list string) bool {
	tokens := tokenizeRustType(list)
	depth, braces := 0, 0
	for i, tok := range tokens {
		switch {
		case tok.text == "{":
			braces++
		case tok.text == "}":
			braces--
		case braces > 0:
		case tok.text == "<":
			depth++
		case tok.text == ">":
			depth--
			if depth == 0 {
				return i == len(tokens)-1
			}
		}
	}
	return false
}

// checkRustNameComponent validates c as an identifier; when c is the member's last component it may end in one "!".
func checkRustNameComponent(input, c string, last bool) error {
	if r, ok := firstBadMemberComponentRune(c); ok {
		return rustError(input, ReasonMemberBadRune, fmt.Sprintf("%q", r))
	}
	if r, ok := firstOccurrence(c, '(', ')'); ok {
		return rustError(input, ReasonMemberParens, fmt.Sprintf("%q", r))
	}
	identifier := c
	if last {
		identifier = strings.TrimSuffix(c, "!")
	}
	if !isRustIdentifier(identifier) {
		return rustError(input, ReasonMemberNotIdentifier, c)
	}
	return nil
}

// isRustIdentifier reports whether c is an identifier:
// a letter or "_" followed by letters, digits and "_", and not "_" alone.
// Reserved words are identifiers, since a raw identifier admits them.
func isRustIdentifier(c string) bool {
	if c == "" || c == "_" {
		return false
	}
	for i, r := range c {
		if r == '_' || unicode.IsLetter(r) || (i > 0 && unicode.IsDigit(r)) {
			continue
		}
		return false
	}
	return true
}
