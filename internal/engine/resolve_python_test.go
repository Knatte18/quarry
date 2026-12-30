// resolve_python_test.go covers Resolve and Expand for Python glyphs over the fixture tree testdata/python/tree.
// The rows cover overload groups, property accessors, redefinitions, a unit two files mint and self glyphs.
// They also cover the package-directory fold, the merge with the Go and C# alphabets, and a target only Python parses.

package engine

import (
	"fmt"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Knatte18/quarry/glyph"
)

// pythonFixtureRepo opens the fixture tree testdata/python/tree.
func pythonFixtureRepo(t *testing.T) *Repo {
	t.Helper()
	return openRepo(t, filepath.Join(repoModuleRoot(t), "internal", "engine", "testdata", "python", "tree"))
}

// resolveSummary is the part of a ResolveResult the Python resolve table compares.
type resolveSummary struct {
	Status Status
	Unit   Status
	// Matches is each symbol, then each candidate, as "file:start", prefixed by its language and a space when it carries one.
	Matches []string
	// Languages is the answer's Languages.
	Languages []string
	// Listing is each file of the answer's Listing as "dir/name".
	Listing []string
	// Listings is each file of every listing in the answer's Listings as "dir/name".
	Listings []string
}

// listingFiles appends each file of answer to out as "dir/name".
func listingFiles(out []string, answer DirAnswer) []string {
	for _, file := range answer.Files {
		out = append(out, joinRel(answer.Dir, file.Name))
	}
	return out
}

// summarizeResolve reduces res to its resolveSummary.
func summarizeResolve(res ResolveResult) resolveSummary {
	summary := resolveSummary{Status: res.Status, Unit: res.Unit, Languages: res.Languages}
	for _, sym := range append(append([]Symbol(nil), res.Symbols...), res.Candidates...) {
		match := fmt.Sprintf("%s:%d", sym.File, sym.Start)
		if sym.Language != "" {
			match = sym.Language + " " + match
		}
		summary.Matches = append(summary.Matches, match)
	}
	if res.Listing != nil {
		summary.Listing = listingFiles(summary.Listing, *res.Listing)
	}
	if res.Listings != nil {
		for _, listing := range *res.Listings {
			summary.Listings = listingFiles(summary.Listings, listing)
		}
	}
	return summary
}

func TestResolve_Python(t *testing.T) {
	t.Parallel()
	r := pythonFixtureRepo(t)

	tests := []struct {
		name   string
		target string
		want   resolveSummary
	}{
		{
			"OverloadStubsAndTheirImplementationAreMultipart", "overloads#parse",
			resolveSummary{Status: StatusMultipart, Matches: []string{"pkgs/overloads.py:7", "pkgs/overloads.py:11", "pkgs/overloads.py:15"}},
		},
		{"OverloadStubsAloneAreMultipart", "stubs#only", resolveSummary{Status: StatusMultipart, Matches: []string{"pkgs/stubs.py:4", "pkgs/stubs.py:8"}}},
		{
			"PropertyAccessorsAreMultipart", "overloads#Temperature.celsius",
			resolveSummary{Status: StatusMultipart, Matches: []string{"pkgs/overloads.py:20", "pkgs/overloads.py:24", "pkgs/overloads.py:28"}},
		},
		{"BranchRedefinitionIsAmbiguous", "overloads#pick", resolveSummary{Status: StatusAmbiguous, Matches: []string{"pkgs/overloads.py:34", "pkgs/overloads.py:37"}}},
		{"UnitTwoFilesMintIsAmbiguous", "a.b#", resolveSummary{Status: StatusAmbiguous, Listings: []string{"pkgs/a/b.py", "pkgs/a/b/__init__.py"}}},
		{"MemberBothFilesDeclareIsAmbiguous", "a.b#both", resolveSummary{Status: StatusAmbiguous, Matches: []string{"pkgs/a/b.py:1", "pkgs/a/b/__init__.py:1"}}},
		{"MemberOneFileDeclaresIsFound", "a.b#left", resolveSummary{Status: StatusFound, Matches: []string{"pkgs/a/b.py:5"}}},
		{"ModuleSelfGlyphListsItsFile", "overloads#", resolveSummary{Status: StatusFound, Listing: []string{"pkgs/overloads.py"}}},
		{
			"TopLevelPackageAnswersItsDirectory", "flat#",
			resolveSummary{Status: StatusFound, Listing: []string{"flat/__init__.py", "flat/core.py", "flat/helpers_test.py", "flat/lib.go"}},
		},
		{"PackageBesideCSharpNamespaceIsAmbiguous", "shared#", resolveSummary{Status: StatusAmbiguous, Languages: []string{"csharp", "go"}}},
		{"SourceLayoutPackageAnswersItsInit", "shop#", resolveSummary{Status: StatusFound, Listing: []string{"src/shop/__init__.py"}}},
		{
			"ModuleAndCSharpNamespaceSpelledAlike", "shared#Thing",
			resolveSummary{Status: StatusAmbiguous, Matches: []string{"csharp cs/Shared.cs:3", "python shared/__init__.py:4"}},
		},
		{"MissingMemberOfAModule", "overloads#nope", resolveSummary{Status: StatusNotFound, Unit: StatusFound}},
		{"TargetOnlyPythonParses", "nomod#A.B.int", resolveSummary{Status: StatusNotFound, Unit: StatusNotFound}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := summarizeResolve(resolveOne(t, r, tt.target)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Resolve(%q) = %+v; want %+v", tt.target, got, tt.want)
			}
		})
	}

	t.Run("TargetOnlyPythonParsesIsRejectedWithoutPythonFiles", func(t *testing.T) {
		t.Parallel()
		csharpTree := openRepo(t, filepath.Join(repoModuleRoot(t), "internal", "engine", "testdata", "csharp", "tree"))
		res := resolveOne(t, csharpTree, "nomod#A.B.int")
		if !res.Rejected() || res.Reason != string(glyph.ReasonMemberTooDeep) {
			t.Errorf("Resolve(nomod#A.B.int) = %+v; want a rejection with reason %q", res, glyph.ReasonMemberTooDeep)
		}
	})

	t.Run("ReadsOnlyTheFilesOfTheNamedUnit", func(t *testing.T) {
		t.Parallel()
		m, err := newUnitMemo(r)
		if err != nil {
			t.Fatalf("newUnitMemo returned error: %v", err)
		}
		if _, err := r.resolve([]string{"overloads#parse", "overloads#pick"}, m); err != nil {
			t.Fatalf("resolve returned error: %v", err)
		}
		assertBuilds(t, m.files.builds, []string{"cs/Shared.cs", "pkgs/overloads.py", "scripts/Tool.cs"})
		if m.pythonListings != 1 {
			t.Errorf("pythonListings = %d; want 1", m.pythonListings)
		}
	})
}

func TestExpand_Python(t *testing.T) {
	t.Parallel()
	r := pythonFixtureRepo(t)
	got, err := r.Expand("shop.cart#Cart")
	if err != nil {
		t.Fatalf("Expand(shop.cart#Cart) returned error: %v", err)
	}
	if got.Status != StatusFound || got.Head == nil || got.Head.Start != 19 || got.Head.End != 19 || got.Head.File != "src/shop/cart.py" {
		t.Fatalf("Expand(shop.cart#Cart) = %+v; want found with the head on line 19 of src/shop/cart.py", got)
	}
	want := []string{
		"shop.cart#Cart.size", "shop.cart#Cart.checkout", "shop.cart#Cart.checkout.attempt",
		"shop.cart#Cart.dump", "shop.cart#Cart.Line", "shop.cart#Cart.Line.cost",
	}
	if ids := idsOf(got.Members); !reflect.DeepEqual(ids, want) {
		t.Errorf("member ids = %v; want %v", ids, want)
	}
}
