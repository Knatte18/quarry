// python.go implements the Python alphabet.
// It holds the syntax parsePython checks a unit and member half against when Lang is Python, per docs/glyph.md §2 and §3.

package glyph

import (
	"fmt"
	"strings"
	"unicode"
)

// pythonKeywords holds Python's hard keywords, as the Python 3.13 language reference lists them.
// A unit segment or member component that spells one of these is rejected.
// Soft keywords such as match, case, type and _ are not in this set: they are identifiers wherever a glyph names them.
var pythonKeywords = map[string]struct{}{
	"False": {}, "None": {}, "True": {}, "and": {}, "as": {}, "assert": {}, "async": {},
	"await": {}, "break": {}, "class": {}, "continue": {}, "def": {}, "del": {}, "elif": {},
	"else": {}, "except": {}, "finally": {}, "for": {}, "from": {}, "global": {}, "if": {},
	"import": {}, "in": {}, "is": {}, "lambda": {}, "nonlocal": {}, "not": {}, "or": {},
	"pass": {}, "raise": {}, "return": {}, "try": {}, "while": {}, "with": {}, "yield": {},
}

// parsePython checks unit and member against the Python alphabet and, on success, returns the Glyph they name.
// input is the original whole string, carried through so every *ParseError has Input set to it.
// The unit is validated first and the member second, so a string failing both reports the unit's reason.
// An empty member is the self form.
// Params is always nil: Python has no overloading, so a member never carries a parameter list.
func parsePython(input, unit, member string) (Glyph, error) {
	if err := checkPythonUnit(input, unit); err != nil {
		return Glyph{}, err
	}
	if member == "" {
		return Glyph{Lang: Python, Unit: unit}, nil
	}
	owner, name, err := checkPythonMember(input, member)
	if err != nil {
		return Glyph{}, err
	}
	return Glyph{Lang: Python, Unit: unit, Owner: owner, Name: name}, nil
}

// pythonError builds the *ParseError every Python check returns.
func pythonError(input string, reason Reason, detail string) error {
	return &ParseError{Lang: Python, Input: input, Reason: reason, Detail: detail}
}

// checkPythonUnit validates unit as a dotted module path: identifiers that are not hard keywords, joined by ".".
// A "/" is rejected on its own, since a file path given where a module belongs is the likeliest mistake.
func checkPythonUnit(input, unit string) error {
	if unit == "" {
		return pythonError(input, ReasonUnitEmpty, "")
	}
	if strings.ContainsRune(unit, '/') {
		return pythonError(input, ReasonUnitBadRune, fmt.Sprintf("%q", '/'))
	}
	for _, segment := range strings.Split(unit, ".") {
		if segment == "" {
			return pythonError(input, ReasonUnitEmptySegment, "")
		}
		if _, keyword := pythonKeywords[segment]; keyword || !isPythonIdentifier(segment) {
			return pythonError(input, ReasonUnitNotIdentifier, segment)
		}
	}
	return nil
}

// checkPythonMember validates member as identifiers joined by "." and splits it into the owner chain and the name.
// The owner chain is nil for a module-level name.
func checkPythonMember(input, member string) (owner []string, name string, err error) {
	if r, ok := firstOccurrence(member, '(', ')'); ok {
		return nil, "", pythonError(input, ReasonMemberParens, fmt.Sprintf("%q", r))
	}
	components := strings.Split(member, ".")
	for _, c := range components {
		if c == "" {
			return nil, "", pythonError(input, ReasonMemberEmptyComponent, "")
		}
	}
	for _, c := range components {
		if r, ok := firstBadMemberComponentRune(c); ok {
			return nil, "", pythonError(input, ReasonMemberBadRune, fmt.Sprintf("%q", r))
		}
		if _, keyword := pythonKeywords[c]; keyword {
			return nil, "", pythonError(input, ReasonMemberKeyword, c)
		}
		if !isPythonIdentifier(c) {
			return nil, "", pythonError(input, ReasonMemberNotIdentifier, c)
		}
	}
	last := len(components) - 1
	if last > 0 {
		owner = components[:last]
	}
	return owner, components[last], nil
}

// isPythonIdentifier reports whether c is an identifier: a letter or "_" followed by letters, digits and "_".
// c is never empty when this is called.
func isPythonIdentifier(c string) bool {
	for i, r := range c {
		if r == '_' || unicode.IsLetter(r) || (i > 0 && unicode.IsDigit(r)) {
			continue
		}
		return false
	}
	return true
}
