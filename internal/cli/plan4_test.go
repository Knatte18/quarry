// plan4_test.go pins a file-target answer of the docs/rewrite-plan.md §4 envelope at the CLI level:
// "toc internal/reedengine/render/types.go".
// The engine pins the same answer in internal/engine/testdata/loomyard/render-types-file.json.
// Repeating it here runs it through Run's full request pipeline and RenderJSON's actual encoder bytes.
// That proves the rendering layer added nothing and dropped nothing between the engine's answer and the CLI's stdout.
//
// The assertion decodes stdout into a quarry.DirAnswer and checks fields rather than bytes,
// so the envelope's shape and each symbol's location are what fail the test, not its doc prose.

package cli

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/Knatte18/quarry/quarry"
)

// TestPlan4Example pins the CLI's answer to "toc internal/reedengine/render/types.go" against every symbol it declares.
func TestPlan4Example(t *testing.T) {
	repo := loomyardRepo(t)

	args := []string{"toc", "--root", repo, "internal/reedengine/render/types.go"}
	var stdout, stderr bytes.Buffer
	code := Run(args, &stdout, &stderr)
	if code != exitOK {
		t.Fatalf("Run(%v) code = %d, stderr = %q; want %d", args, code, stderr.String(), exitOK)
	}
	if stderr.Len() != 0 {
		t.Fatalf("Run(%v) stderr = %q; want empty", args, stderr.String())
	}

	raw := stdout.Bytes()
	if bytes.Contains(raw, []byte(`"ok"`)) {
		t.Errorf("stdout contains an \"ok\" key on the success path: %s", raw)
	}
	if !bytes.Contains(raw, []byte("\n  \"")) {
		t.Errorf("stdout does not appear to use two-space indentation: %s", raw)
	}
	if !bytes.HasSuffix(raw, []byte("\n")) || bytes.HasSuffix(raw, []byte("\n\n")) {
		t.Errorf("stdout = %q; want exactly one trailing newline", raw)
	}

	var answer quarry.DirAnswer
	if err := json.Unmarshal(raw, &answer); err != nil {
		t.Fatalf("json.Unmarshal(%s): %v", raw, err)
	}

	if answer.Dir != "internal/reedengine/render" {
		t.Errorf("Dir = %q; want %q", answer.Dir, "internal/reedengine/render")
	}
	if answer.Package != "render" {
		t.Errorf("Package = %q; want %q", answer.Package, "render")
	}
	if answer.Language != "go" {
		t.Errorf("Language = %q; want %q", answer.Language, "go")
	}
	if len(answer.Files) != 1 {
		t.Fatalf("len(Files) = %d; want 1", len(answer.Files))
	}
	fe := answer.Files[0]
	if fe.Name != "types.go" {
		t.Fatalf("Files[0].Name = %q; want %q", fe.Name, "types.go")
	}
	if fe.Symbols == nil {
		t.Fatalf("Files[0].Symbols is nil; want non-nil")
	}
	syms := *fe.Symbols

	// A zero sigEnd is a symbol with no body, such as `type Anchor string` or a const, so the answer omits it.
	want := []struct {
		id        string
		kind      quarry.Kind
		start     int
		sigEnd    int
		end       int
		signature string
	}{
		{
			id: "internal/reedengine/render#Anchor", kind: quarry.KindType,
			start: 18, end: 20,
			signature: "type Anchor string",
		},
		{
			id: "internal/reedengine/render#AnchorOwnWindow", kind: quarry.KindConst,
			start: 23, end: 24,
			signature: `const AnchorOwnWindow Anchor = "own-window"`,
		},
		{
			id: "internal/reedengine/render#AnchorOverview", kind: quarry.KindConst,
			start: 25, end: 26,
			signature: `const AnchorOverview Anchor = "overview"`,
		},
		{
			id: "internal/reedengine/render#AnchorHidden", kind: quarry.KindConst,
			start: 27, end: 29,
			signature: `const AnchorHidden Anchor = "hidden"`,
		},
		{
			id: "internal/reedengine/render#Anchor.UnmarshalJSON", kind: quarry.KindMethod,
			start: 32, sigEnd: 36, end: 48,
			signature: "func (a *Anchor) UnmarshalJSON(data []byte) error",
		},
		{
			id: "internal/reedengine/render#Display", kind: quarry.KindType,
			start: 50, sigEnd: 53, end: 75,
			signature: "type Display struct",
		},
	}
	if len(syms) != len(want) {
		t.Fatalf("len(Symbols) = %d; want %d", len(syms), len(want))
	}

	for i, w := range want {
		got := syms[i]
		if got.ID != w.id {
			t.Errorf("Symbols[%d].ID = %q; want %q", i, got.ID, w.id)
		}
		if got.Kind != w.kind {
			t.Errorf("Symbols[%d].Kind = %q; want %q", i, got.Kind, w.kind)
		}
		if got.Start != w.start {
			t.Errorf("Symbols[%d].Start = %d; want %d", i, got.Start, w.start)
		}
		if got.SigEnd != w.sigEnd {
			t.Errorf("Symbols[%d].SigEnd = %d; want %d", i, got.SigEnd, w.sigEnd)
		}
		if got.End != w.end {
			t.Errorf("Symbols[%d].End = %d; want %d", i, got.End, w.end)
		}
		if got.Signature != w.signature {
			t.Errorf("Symbols[%d].Signature = %q; want %q", i, got.Signature, w.signature)
		}
	}
}
