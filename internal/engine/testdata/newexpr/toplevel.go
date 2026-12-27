// toplevel.go writes new in package-level initializers, with an expression operand and with type operands.

package newexpr

// Start points at the first run number.
var Start = new(42)

// Names points at an empty list of names.
var Names = new([]string)

// Counts points at a nil map of counts.
var Counts = new(map[string]int)

// SizesPointer points at a nil pointer to a list of sizes.
var SizesPointer = new(*[]int)

// CountsPointer points at a nil pointer to a map of counts.
var CountsPointer = new(*map[string]int)

// HookPointer points at a nil pointer to a function.
var HookPointer = new(*func())
