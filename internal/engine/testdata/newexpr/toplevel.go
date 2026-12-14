// toplevel.go writes new in package-level initializers, with an expression operand and with type operands.

package newexpr

// Start points at the first run number.
var Start = new(42)

// Names points at an empty list of names.
var Names = new([]string)

// Counts points at a nil map of counts.
var Counts = new(map[string]int)
