// rust_type_test.go covers CanonicalRustType.
// It checks the whitespace, comment, lifetime, binder, char literal, arrow and raw identifier rules,
// and idempotence.

package glyph

import "testing"

func TestCanonicalRustType(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"ReferenceLifetime", "From<&'a str>", "From<&str>"},
		{"LeadingLifetimeArgument", "Tr<'a, T>", "Tr<T>"},
		{"TrailingLifetimeArgument", "Tr<T, 'a>", "Tr<T>"},
		{"LifetimeBound", "Box<dyn Error + 'static>", "Box<dyn Error>"},
		{"LeadingLifetimeBound", "Box<dyn 'a + Error>", "Box<dyn Error>"},
		{"ListLeftEmpty", "Tr<'a>", "Tr"},
		{"ListOfLifetimesLeftEmpty", "Tr<'a, 'b>", "Tr"},
		{"AnonymousLifetime", "Tr<'_>", "Tr"},
		{"HigherRankedBinder", "Box<dyn for<'a> Fn(&'a u8)>", "Box<dyn Fn(&u8)>"},
		{"StaticFunctionPointer", "From<fn(&'static u8)>", "From<fn(&u8)>"},
		{"HigherRankedFunctionPointer", "From<for<'a> fn(&'a u8)>", "From<fn(&u8)>"},
		{"MutableReferenceWithLifetime", "&'a mut T", "&mut T"},
		{"CharLiteralKept", "Tr<'a'>", "Tr<'a'>"},
		{"EscapedCharLiteralKept", `Tr<'\''>`, `Tr<'\''>`},
		{"CharLiteralInBracesKept", "Tr<{ '<' }>", "Tr<{'<'}>"},
		{"ArrowIsOneToken", "Fn() -> T", "Fn()->T"},
		{"AssociatedTypeBinding", "Iterator<Item = u8>", "Iterator<Item=u8>"},
		{"SpaceBetweenWords", "dyn  Error", "dyn Error"},
		{"MutableReference", "& mut T", "&mut T"},
		{"ImplTrait", "impl Fn(u8)", "impl Fn(u8)"},
		{"WhitespaceInList", "From< u8 >", "From<u8>"},
		{"BlockComment", "Vec</* bytes */ u8>", "Vec<u8>"},
		{"NestedBlockComment", "Vec</* a /* b */ c */u8>", "Vec<u8>"},
		{"LineComment", "Vec<u8 // bytes\n>", "Vec<u8>"},
		{"ShortPathKept", "From<io::Error>", "From<io::Error>"},
		{"LongPathKept", "From<std::io::Error>", "From<std::io::Error>"},
		{"RawIdentifier", "From<r#Bar>", "From<Bar>"},
		{"RawPrefixKeptApart", "r#r#x", "r #x"},
		{"RawForKeepsItsList", "From<r#for<u8>>", "From<r#for<u8>>"},
		{"NestedGenerics", "From<Box<dyn Iterator<Item = u8>>>", "From<Box<dyn Iterator<Item=u8>>>"},
		{"SlashesKeptApart", "a / / b", "a/ /b"},
		{"StrayQuoteDropped", "' x", "x"},
		{"UnclosedBlockComment", "Vec<u8 /* bytes", "Vec<u8"},
		{"Empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := CanonicalRustType(tt.input)
			if got != tt.want {
				t.Errorf("CanonicalRustType(%q) = %q; want %q", tt.input, got, tt.want)
			}
			if again := CanonicalRustType(got); again != got {
				t.Errorf("CanonicalRustType(%q) = %q; want idempotent %q", got, again, got)
			}
		})
	}
}
