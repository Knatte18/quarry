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
// Params is always nil: the generic arguments of a self type or a trait qualifier belong to its Owner component.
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
// and that either of the two before it, an impl's self type and its trait, may carry generic arguments.
// The third-to-last, the self type of a trait impl, may also be a reference.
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
		switch {
		case strings.HasPrefix(c, "&"):
			err = checkRustReference(input, c, i == last-2)
		case strings.ContainsRune(c, '<'):
			err = checkRustGenericComponent(input, c, i == last-1 || i == last-2)
		default:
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

// checkRustReference validates c, a component starting with "&", as the self type of a trait impl on a reference:
// "&" or "&mut ", then an identifier with an optional generic argument list, in the canonical spelling.
// It is rejected anywhere but selfTypePosition, since Rust allows an impl on a reference only for a trait.
func checkRustReference(input, c string, selfTypePosition bool) error {
	if !selfTypePosition {
		return rustError(input, ReasonMemberNotIdentifier, c)
	}
	if err := checkRustCanonical(input, c); err != nil {
		return err
	}
	referent, mutable := strings.CutPrefix(c, "&mut ")
	if !mutable {
		referent = strings.TrimPrefix(c, "&")
	}
	base, _, generic := strings.Cut(referent, "<")
	if !isRustIdentifier(base) || (generic && !rustListClosesAtEnd(referent[len(base):])) {
		return rustError(input, ReasonMemberNotIdentifier, c)
	}
	return nil
}

// checkRustGenericComponent validates c, a component holding "<", as an impl's self type or trait:
// an identifier followed by one generic argument list in its canonical spelling.
// No module, trait body or name carries generic arguments.
// Anywhere but implPosition it is therefore rejected with its bare name as the fix.
func checkRustGenericComponent(input, c string, implPosition bool) error {
	base := c[:strings.IndexByte(c, '<')]
	if !implPosition {
		return rustError(input, ReasonMemberTypeParams, CanonicalRustType(base))
	}
	if err := checkRustCanonical(input, c); err != nil {
		return err
	}
	if !isRustIdentifier(base) {
		return rustError(input, ReasonMemberNotIdentifier, base)
	}
	if !rustListClosesAtEnd(c[len(base):]) {
		return rustError(input, ReasonMemberNotIdentifier, c)
	}
	return nil
}

// checkRustCanonical rejects c when its canonical spelling holds a control rune.
// It also rejects c when it is not in that spelling, and names the spelling as the fix.
func checkRustCanonical(input, c string) error {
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
