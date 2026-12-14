// extension_test.go table-drives LanguageForExtension over the extension set plus its edge cases,
// and pins ExtensionLanguages/ExtensionsForLanguage against the same map.

package engine

import (
	"reflect"
	"testing"
)

func TestLanguageForExtension(t *testing.T) {
	tests := []struct {
		name   string
		ext    string
		want   string
		wantOK bool
	}{
		{name: "go", ext: ".go", want: "go", wantOK: true},
		{name: "csharp", ext: ".cs", want: "csharp", wantOK: true},
		{name: "csharp uppercase", ext: ".CS", want: "csharp", wantOK: true},
		{name: "csharp project file is not source", ext: ".csproj", want: "", wantOK: false},
		{name: "python", ext: ".py", want: "python", wantOK: true},
		{name: "python stub is not source", ext: ".pyi", want: "", wantOK: false},
		{name: "typescript", ext: ".ts", want: "typescript", wantOK: true},
		{name: "typescript jsx", ext: ".tsx", want: "typescript", wantOK: true},
		{name: "typescript ES module", ext: ".mts", want: "typescript", wantOK: true},
		{name: "typescript CommonJS module", ext: ".cts", want: "typescript", wantOK: true},
		{name: "typescript uppercase", ext: ".TS", want: "typescript", wantOK: true},
		{name: "javascript is not typescript", ext: ".js", want: "", wantOK: false},
		{name: "rust", ext: ".rs", want: "rust", wantOK: true},
		{name: "rust uppercase", ext: ".RS", want: "rust", wantOK: true},
		{name: "unknown", ext: ".java", want: "", wantOK: false},
		{name: "dotless", ext: "go", want: "go", wantOK: true},
		{name: "uppercase", ext: ".GO", want: "go", wantOK: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := LanguageForExtension(tt.ext)
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("LanguageForExtension(%q) = (%q, %v); want (%q, %v)", tt.ext, got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestExtensionLanguages(t *testing.T) {
	want := []string{"csharp", "go", "python", "rust", "typescript"}
	got := ExtensionLanguages()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ExtensionLanguages() = %v; want %v", got, want)
	}
}

func TestExtensionsForLanguage(t *testing.T) {
	tests := []struct {
		name string
		lang string
		want []string
	}{
		{name: "go has one extension", lang: "go", want: []string{".go"}},
		{name: "csharp has one extension", lang: "csharp", want: []string{".cs"}},
		{name: "python has one extension", lang: "python", want: []string{".py"}},
		{name: "typescript has four extensions", lang: "typescript", want: []string{".cts", ".mts", ".ts", ".tsx"}},
		{name: "rust has one extension", lang: "rust", want: []string{".rs"}},
		{name: "unknown language returns nil", lang: "cobol", want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ExtensionsForLanguage(tt.lang)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ExtensionsForLanguage(%q) = %v; want %v", tt.lang, got, tt.want)
			}
		})
	}
}
