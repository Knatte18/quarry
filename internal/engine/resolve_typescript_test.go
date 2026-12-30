// resolve_typescript_test.go covers Resolve and Expand for TypeScript glyphs.
// The fixture rows cover merged declarations, overloads, accessors, collisions, heads and a gitignored file.
// Trees built under .scratch/ cover a symlinked directory and the merge with the C# alphabet.

package engine

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// typeScriptFixtureRepo opens the fixture tree testdata/typescript/tree.
func typeScriptFixtureRepo(t *testing.T) *Repo {
	t.Helper()
	return openRepo(t, filepath.Join(repoModuleRoot(t), "internal", "engine", "testdata", "typescript", "tree"))
}

func TestResolve_TypeScript(t *testing.T) {
	t.Parallel()
	r := typeScriptFixtureRepo(t)
	const cart, shapes, merged = "src/app/cart.ts", "src/app/shapes.ts", "src/app/merged.ts"

	tests := []struct {
		name   string
		target string
		want   resolveSummary
	}{
		{"OverloadsWithTheirImplementationAreMultipart", cart + "#parse", resolveSummary{Status: StatusMultipart, Matches: []string{cart + ":91", cart + ":92", cart + ":93"}}},
		{"MethodOverloadsAreMultipart", cart + "#Cart.remove", resolveSummary{Status: StatusMultipart, Matches: []string{cart + ":35", cart + ":36", cart + ":37"}}},
		{"GetterAndSetterAreMultipart", cart + "#Cart.size", resolveSummary{Status: StatusMultipart, Matches: []string{cart + ":29", cart + ":33"}}},
		{"TwiceDeclaredInterfaceIsMultipart", shapes + "#Point", resolveSummary{Status: StatusMultipart, Matches: []string{shapes + ":51", shapes + ":52"}}},
		{"ClassMergedWithInterfaceIsMultipart", merged + "#Widget", resolveSummary{Status: StatusMultipart, Matches: []string{merged + ":3", merged + ":7"}}},
		{"MemberOfClassAndMergedInterfaceIsMultipart", merged + "#Widget.size", resolveSummary{Status: StatusMultipart, Matches: []string{merged + ":4", merged + ":8"}}},
		{"ClassMergedWithNamespaceIsMultipart", shapes + "#Album", resolveSummary{Status: StatusMultipart, Matches: []string{shapes + ":36", shapes + ":39"}}},
		{"FunctionMergedWithNamespaceIsMultipart", shapes + "#build", resolveSummary{Status: StatusMultipart, Matches: []string{shapes + ":43", shapes + ":44"}}},
		{"InterfaceMergedWithNamespaceIsMultipart", merged + "#Config", resolveSummary{Status: StatusMultipart, Matches: []string{merged + ":12", merged + ":15"}}},
		{"PropertyInSeveralInterfacePartsIsMultipart", merged + "#Panel.width", resolveSummary{Status: StatusMultipart, Matches: []string{merged + ":20", merged + ":23"}}},
		{"ConstBesideTypeAliasIsMultipart", shapes + "#Pair", resolveSummary{Status: StatusMultipart, Matches: []string{shapes + ":54", shapes + ":55"}}},
		{"FunctionBesideTypeAliasIsMultipart", merged + "#Post", resolveSummary{Status: StatusMultipart, Matches: []string{merged + ":38", merged + ":39"}}},
		{"TwoTypesBesideAFunctionAreAmbiguous", merged + "#Both", resolveSummary{Status: StatusAmbiguous, Matches: []string{merged + ":41", merged + ":42", merged + ":43"}}},
		{"TwoImplementationsAreAmbiguous", merged + "#twice", resolveSummary{Status: StatusAmbiguous, Matches: []string{merged + ":26", merged + ":27"}}},
		{"ClassDeclaredTwiceIsAmbiguous", merged + "#Duplicate", resolveSummary{Status: StatusAmbiguous, Matches: []string{merged + ":29", merged + ":30"}}},
		{"SingleDeclarationIsFound", cart + "#Shape", resolveSummary{Status: StatusFound, Matches: []string{cart + ":48"}}},
		{"DocCommentTrailingThePreviousStatementIsLeftOut", merged + "#second", resolveSummary{Status: StatusFound, Matches: []string{merged + ":46"}}},
		{"DocCommentAboveOtherCommentsOpensTheSpan", merged + "#sum", resolveSummary{Status: StatusFound, Matches: []string{merged + ":64"}}},
		{"StaticAndInstanceMethodAreMultipart", merged + "#Factory.create", resolveSummary{Status: StatusMultipart, Matches: []string{merged + ":49", merged + ":50"}}},
		{"TwoInstanceImplementationsAreAmbiguous", merged + "#Factory.build", resolveSummary{Status: StatusAmbiguous, Matches: []string{merged + ":51", merged + ":52"}}},
		{"TwoStaticFieldsAreAmbiguous", merged + "#Factory.count", resolveSummary{Status: StatusAmbiguous, Matches: []string{merged + ":53", merged + ":54"}}},
		{"StaticAccessorFieldIsFound", merged + "#Factory.made", resolveSummary{Status: StatusFound, Matches: []string{merged + ":55"}}},
		{"AbstractAccessorFieldIsFound", merged + "#Factory.label", resolveSummary{Status: StatusFound, Matches: []string{merged + ":56"}}},
		{"AmbientClassBesideAFunctionIsMultipart", merged + "#Gadget", resolveSummary{Status: StatusMultipart, Matches: []string{merged + ":59", merged + ":62"}}},
		{"MissingMemberOfAFile", cart + "#Nope", resolveSummary{Status: StatusNotFound, Unit: StatusFound}},
		{"GitignoredFileIsNotFound", "src/ignored.ts#ignored", resolveSummary{Status: StatusNotFound, Unit: StatusNotFound}},
		{"SelfGlyphAnswersTheGoFileListingOnce", cart + "#", resolveSummary{Status: StatusFound, Listing: []string{cart}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := summarizeResolve(resolveOne(t, r, tt.target)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Resolve(%q) = %+v; want %+v", tt.target, got, tt.want)
			}
		})
	}

	t.Run("HeadsCarryTheSignature", func(t *testing.T) {
		t.Parallel()
		heads := map[string]string{
			merged + "#Registry.lookup": "lookup<T extends object>(key: string, fallback?: T): T | undefined",
			cart + "#format":            "export const format = (money: Money): string =>",
			cart + "#discount":          "export const discount = (price: number) =>",
			cart + "#label":             "export const label: string",
			merged + "#Factory.made":    "static accessor made",
			merged + "#Factory.label":   "protected abstract accessor /* the display label */ label: string",
		}
		for target, want := range heads {
			res := resolveOne(t, r, target)
			if res.Status != StatusFound || res.Symbols[0].Signature != want {
				t.Errorf("Resolve(%q) = %+v; want found with signature %q", target, res, want)
			}
		}
	})

	t.Run("ReadsOnlyTheNamedFiles", func(t *testing.T) {
		t.Parallel()
		m, err := newUnitMemo(r)
		if err != nil {
			t.Fatalf("newUnitMemo returned error: %v", err)
		}
		if _, err := r.resolve([]string{cart + "#Cart", cart + "#parse", shapes + "#Album"}, m); err != nil {
			t.Fatalf("resolve returned error: %v", err)
		}
		assertBuilds(t, m.files.builds, []string{cart, shapes})
		if m.pythonListings != 0 || m.scans != 0 {
			t.Errorf("pythonListings/scans = %d/%d; want 0/0", m.pythonListings, m.scans)
		}
	})

	t.Run("TargetsOnlyTypeScriptAnswersWithoutTypeScriptFiles", func(t *testing.T) {
		t.Parallel()
		csharpTree := openRepo(t, filepath.Join(repoModuleRoot(t), "internal", "engine", "testdata", "csharp", "tree"))
		for _, target := range []string{"src/a.ts#$store", "cart.ts#Store.default"} {
			want := resolveSummary{Status: StatusNotFound, Unit: StatusNotFound}
			if got := summarizeResolve(resolveOne(t, csharpTree, target)); !reflect.DeepEqual(got, want) {
				t.Errorf("Resolve(%q) = %+v; want %+v", target, got, want)
			}
		}
	})
}

func TestResolve_TypeScriptBesideOtherAlphabets(t *testing.T) {
	t.Parallel()
	root := writeScratchTree(t, "typescript-resolve-merge", map[string]string{
		"cart.ts":   "export class Cart {}\n",
		"Ns.cs":     "namespace cart.ts\n{\n    class Cart {}\n}\n",
		"real/x.ts": "export class X {}\n",
	})
	if err := os.Symlink("real", filepath.Join(root, "link")); err != nil {
		t.Fatalf("os.Symlink: %v", err)
	}
	r := openRepo(t, root)

	tests := []struct {
		name   string
		target string
		want   resolveSummary
	}{
		{"RootLevelUnitBesideCSharpNamespaceIsAmbiguous", "cart.ts#Cart", resolveSummary{Status: StatusAmbiguous, Matches: []string{"csharp Ns.cs:3", "typescript cart.ts:1"}}},
		{"FileReachedThroughSymlinkIsNotFound", "link/x.ts#X", resolveSummary{Status: StatusNotFound, Unit: StatusNotFound}},
		{"FileItsTargetNamesIsFound", "real/x.ts#X", resolveSummary{Status: StatusFound, Matches: []string{"real/x.ts:1"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := summarizeResolve(resolveOne(t, r, tt.target)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Resolve(%q) = %+v; want %+v", tt.target, got, tt.want)
			}
		})
	}
}

func TestExpand_TypeScript(t *testing.T) {
	t.Parallel()
	r := typeScriptFixtureRepo(t)

	t.Run("ClassMergedWithNamespaceAnswersParts", func(t *testing.T) {
		t.Parallel()
		got, err := r.Expand("src/app/shapes.ts#Album")
		if err != nil {
			t.Fatalf("Expand(src/app/shapes.ts#Album) returned error: %v", err)
		}
		var spans [][2]int
		for _, part := range got.Parts {
			spans = append(spans, [2]int{part.Start, part.End})
		}
		if wantSpans := [][2]int{{36, 36}, {39, 39}}; got.Status != StatusMultipart || got.Head != nil || !reflect.DeepEqual(spans, wantSpans) {
			t.Errorf("Expand(src/app/shapes.ts#Album) status/head/part spans = %s/%v/%v; want multipart, no head and %v", got.Status, got.Head, spans, wantSpans)
		}
		if ids, want := idsOf(got.Members), []string{"src/app/shapes.ts#Album.title", "src/app/shapes.ts#Album.Kind"}; !reflect.DeepEqual(ids, want) {
			t.Errorf("member ids = %v; want %v", ids, want)
		}
	})

	t.Run("FunctionMergedWithNamespaceAnswersParts", func(t *testing.T) {
		t.Parallel()
		got, err := r.Expand("src/app/shapes.ts#build")
		if err != nil {
			t.Fatalf("Expand(src/app/shapes.ts#build) returned error: %v", err)
		}
		var spans [][2]int
		for _, part := range got.Parts {
			spans = append(spans, [2]int{part.Start, part.End})
		}
		if wantSpans := [][2]int{{43, 43}, {44, 44}}; got.Status != StatusMultipart || got.Head != nil || !reflect.DeepEqual(spans, wantSpans) {
			t.Errorf("Expand(src/app/shapes.ts#build) status/head/part spans = %s/%v/%v; want multipart, no head and %v", got.Status, got.Head, spans, wantSpans)
		}
		if ids, want := idsOf(got.Members), []string{"src/app/shapes.ts#build.version"}; !reflect.DeepEqual(ids, want) {
			t.Errorf("member ids = %v; want %v", ids, want)
		}
	})

	t.Run("ClassAnswersItsHeadAndMemberHeads", func(t *testing.T) {
		t.Parallel()
		got, err := r.Expand("src/app/merged.ts#Registry")
		if err != nil {
			t.Fatalf("Expand(src/app/merged.ts#Registry) returned error: %v", err)
		}
		if got.Status != StatusFound || got.Head == nil || got.Head.Start != 32 || got.Head.End != 32 || got.Head.Signature != "export class Registry" {
			t.Fatalf("Expand(src/app/merged.ts#Registry) = %+v; want found with the head export class Registry on line 32", got)
		}
		want := "lookup<T extends object>(key: string, fallback?: T): T | undefined"
		if len(got.Members) != 1 || got.Members[0].Signature != want {
			t.Errorf("members = %+v; want the one member lookup with signature %q", got.Members, want)
		}
	})
}
