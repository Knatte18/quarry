// typescript_test.go covers the two pure TypeScript path rules: the grammar a file is parsed with, and the unit its path spells.

package engine

import "testing"

func TestTypeScriptGrammar(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		file string
		want string
	}{
		{"Plain", "src/cart.ts", "typescript"},
		{"ESModule", "src/cart.mts", "typescript"},
		{"CommonJSModule", "src/cart.cts", "typescript"},
		{"DeclarationFile", "types/env.d.ts", "typescript"},
		{"JSX", "src/Button.tsx", "tsx"},
		{"JSXUpperCase", "src/Button.TSX", "tsx"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := TypeScriptGrammar(tt.file); got != tt.want {
				t.Errorf("TypeScriptGrammar(%q) = %q; want %q", tt.file, got, tt.want)
			}
		})
	}
}

func TestTypeScriptUnit(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		relPath  string
		wantUnit string
		wantOK   bool
	}{
		{"FileInADirectory", "src/app/cart.ts", "src/app/cart.ts", true},
		{"IndexIsItsOwnUnit", "src/app/index.ts", "src/app/index.ts", true},
		{"DeclarationFile", "types/env.d.ts", "types/env.d.ts", true},
		{"RouteSegments", "app/(shop)/@modal/[slug]/page.tsx", "app/(shop)/@modal/[slug]/page.tsx", true},
		{"RootLevelFile", "cart.ts", "cart.ts", true},
		{"SpaceInADirectory", "my app/cart.ts", "", false},
		{"UpperCaseExtension", "src/Cart.TS", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if unit, ok := TypeScriptUnit(tt.relPath); unit != tt.wantUnit || ok != tt.wantOK {
				t.Errorf("TypeScriptUnit(%q) = (%q, %v); want (%q, %v)", tt.relPath, unit, ok, tt.wantUnit, tt.wantOK)
			}
		})
	}
}
