// bodyerror.go holds a parse error inside a function body, outside every declaration.

package newexpr

// Broken holds an operator Go does not have.
func Broken() int {
	return 1 @ 2
}

// Whole follows Broken.
func Whole() {}
