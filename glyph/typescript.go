// typescript.go implements the TypeScript alphabet.
// It holds the syntax parseTypeScript checks a unit and member half against when Lang is TypeScript.

package glyph

import (
	"fmt"
	"strings"
	"unicode"
)

// typeScriptExtensions are the file extensions a TypeScript unit's last segment ends in.
// A declaration file such as env.d.ts ends in .ts, so it needs no entry of its own.
var typeScriptExtensions = []string{".ts", ".tsx", ".mts", ".cts"}

// parseTypeScript checks unit and member against the TypeScript alphabet and, on success, returns the Glyph they name.
// input is the original whole string, carried through so every *ParseError has Input set to it.
// The unit is validated first and the member second, so a string failing both reports the unit's reason.
// An empty member is the self form.
// Params is always nil: an overloaded TypeScript name is one runtime symbol, so a member never carries a parameter list.
func parseTypeScript(input, unit, member string) (Glyph, error) {
	if err := checkTypeScriptUnit(input, unit); err != nil {
		return Glyph{}, err
	}
	if member == "" {
		return Glyph{Lang: TypeScript, Unit: unit}, nil
	}
	owner, name, err := checkTypeScriptMember(input, member)
	if err != nil {
		return Glyph{}, err
	}
	return Glyph{Lang: TypeScript, Unit: unit, Owner: owner, Name: name}, nil
}

// typeScriptError builds the *ParseError every TypeScript check returns.
func typeScriptError(input string, reason Reason, detail string) error {
	return &ParseError{Lang: TypeScript, Input: input, Reason: reason, Detail: detail}
}

// checkTypeScriptUnit validates unit as a repository-relative file path:
// the Go unit rules for every "/"-separated segment, and a last segment ending in a TypeScript extension.
func checkTypeScriptUnit(input, unit string) error {
	if err := checkGoUnit(TypeScript, input, unit); err != nil {
		return err
	}
	last := unit[strings.LastIndexByte(unit, '/')+1:]
	for _, extension := range typeScriptExtensions {
		if strings.HasSuffix(last, extension) {
			return nil
		}
	}
	return typeScriptError(input, ReasonUnitExtension, last)
}

// checkTypeScriptMember validates member as identifiers joined by "." and splits it into the owner chain and the name.
// The owner chain is nil for a file-level name.
// Reserved words are identifiers here, since TypeScript admits them as member names.
func checkTypeScriptMember(input, member string) (owner []string, name string, err error) {
	if r, ok := firstOccurrence(member, '(', ')'); ok {
		return nil, "", typeScriptError(input, ReasonMemberParens, fmt.Sprintf("%q", r))
	}
	components := strings.Split(member, ".")
	for _, c := range components {
		if c == "" {
			return nil, "", typeScriptError(input, ReasonMemberEmptyComponent, "")
		}
	}
	for _, c := range components {
		if r, ok := firstBadMemberComponentRune(c); ok {
			return nil, "", typeScriptError(input, ReasonMemberBadRune, fmt.Sprintf("%q", r))
		}
		if !isTypeScriptIdentifier(c) {
			return nil, "", typeScriptError(input, ReasonMemberNotIdentifier, c)
		}
	}
	last := len(components) - 1
	if last > 0 {
		owner = components[:last]
	}
	return owner, components[last], nil
}

// isTypeScriptIdentifier reports whether c is an identifier: a letter, "$" or "_" followed by letters, digits, "$" and "_".
// c is never empty when this is called.
func isTypeScriptIdentifier(c string) bool {
	for i, r := range c {
		if r == '_' || r == '$' || unicode.IsLetter(r) || (i > 0 && unicode.IsDigit(r)) {
			continue
		}
		return false
	}
	return true
}
