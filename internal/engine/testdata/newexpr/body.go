// body.go writes new with an expression operand inside a function, a method and a function literal.

package newexpr

type Hub struct{ MaxRuns int }

type Settings struct{ Hub Hub }

// Limit returns a pointer to a copy of the settings' run limit.
func Limit(in Settings) *int {
	return new(in.Hub.MaxRuns)
}

// Doubled returns a pointer to twice the hub's run limit.
func (h Hub) Doubled() *int {
	return new(h.MaxRuns * 2)
}

// Fallback returns a pointer to the default run limit.
var Fallback = func() *int {
	return new(42)
}

// Cases holds one row per body, each built from a string or a float operand.
func Cases(name string) []struct {
	body   *string
	number *float64
} {
	return []struct {
		body   *string
		number *float64
	}{
		{new("details"), new(123.0)},
		{new("see " + name), new(123.0)},
		{new(""), new(123.0)},
	}
}

// After follows the rows of Cases.
func After() {}
