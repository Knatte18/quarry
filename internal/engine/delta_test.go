// delta_test.go covers (*Repo).Delta's per-entry dispositions and its created, deleted and modified
// arrays. Every case is built from string literals inline in this file: the pure core takes byte
// slices, so no fixture tree and no repository is needed anywhere in this file.

package engine

import (
	"slices"
	"strings"
	"testing"

	"github.com/Knatte18/quarry/glyph"
)

// deltaRepo returns a *Repo suitable for calling Delta on. Delta reads nothing outside its own
// arguments, so a zero-value Repo (no root at all) is a legitimate receiver for every test in this
// file and the next two.
func deltaRepo() *Repo {
	return &Repo{}
}

// mustDelta calls Delta and fails the test immediately on a non-nil error, which Delta's own
// contract says only a failure of the call as a whole — never a single entry's own extraction
// failure — can produce.
func mustDelta(t *testing.T, entries []DeltaEntry) DeltaAnswer {
	t.Helper()
	ans, err := deltaRepo().Delta(entries)
	if err != nil {
		t.Fatalf("Delta(...) returned error: %v", err)
	}
	return ans
}

// uid builds the expected package-level glyph id for name under testUnit.
func uid(name string) string {
	return testUnit + "#" + name
}

// umid builds the expected method or interface-method glyph id for name owned by owner under
// testUnit.
func umid(owner, name string) string {
	g := glyph.Glyph{Lang: glyph.Go, Unit: testUnit, Owner: []string{owner}, Name: name}
	return g.String()
}

// containsID reports whether syms holds a symbol whose ID equals id.
func containsID(syms []Symbol, id string) bool {
	for _, s := range syms {
		if s.ID == id {
			return true
		}
	}
	return false
}

// findModified returns the ModifiedSymbol in mods whose ID equals id, failing the test if none
// matches.
func findModified(t *testing.T, mods []ModifiedSymbol, id string) ModifiedSymbol {
	t.Helper()
	for _, m := range mods {
		if m.ID == id {
			return m
		}
	}
	t.Fatalf("no modified entry with id %q found in %+v", id, mods)
	return ModifiedSymbol{}
}

// hasChanged reports whether m's Changed array names dim.
func hasChanged(m ModifiedSymbol, dim ChangedDimension) bool {
	for _, c := range m.Changed {
		if c == dim {
			return true
		}
	}
	return false
}

// changedEquals reports whether m's Changed array is exactly want, in order.
func changedEquals(m ModifiedSymbol, want ...ChangedDimension) bool {
	if len(m.Changed) != len(want) {
		return false
	}
	for i := range want {
		if m.Changed[i] != want[i] {
			return false
		}
	}
	return true
}

func TestDelta_Dispositions(t *testing.T) {
	t.Run("Added", func(t *testing.T) {
		ans := mustDelta(t, []DeltaEntry{{
			Path: "a.go", After: []byte("package p\n\nfunc F() {}\n"), AfterUnit: testUnit,
		}})
		if len(ans.Files) != 1 || ans.Files[0].Disposition != DispositionAdded {
			t.Fatalf("Files = %+v; want one added entry", ans.Files)
		}
		if !containsID(ans.Created, uid("F")) {
			t.Errorf("Created = %+v; want %q", ans.Created, uid("F"))
		}
	})

	t.Run("Removed", func(t *testing.T) {
		ans := mustDelta(t, []DeltaEntry{{
			Path: "a.go", Before: []byte("package p\n\nfunc F() {}\n"), BeforeUnit: testUnit,
		}})
		if len(ans.Files) != 1 || ans.Files[0].Disposition != DispositionRemoved {
			t.Fatalf("Files = %+v; want one removed entry", ans.Files)
		}
		if !containsID(ans.Deleted, uid("F")) {
			t.Errorf("Deleted = %+v; want %q", ans.Deleted, uid("F"))
		}
	})

	t.Run("Changed", func(t *testing.T) {
		src := "package p\n\nfunc F() {}\n"
		ans := mustDelta(t, []DeltaEntry{{
			Path: "a.go", Before: []byte(src), After: []byte(src),
			BeforeUnit: testUnit, AfterUnit: testUnit,
		}})
		if len(ans.Files) != 1 || ans.Files[0].Disposition != DispositionChanged {
			t.Fatalf("Files = %+v; want one changed entry", ans.Files)
		}
		if len(ans.Created) != 0 || len(ans.Deleted) != 0 || len(ans.Modified) != 0 {
			t.Errorf("identical content reported a difference: created=%v deleted=%v modified=%v",
				ans.Created, ans.Deleted, ans.Modified)
		}
	})

	t.Run("UnsupportedExtension", func(t *testing.T) {
		ans := mustDelta(t, []DeltaEntry{{
			Path: "a.txt", After: []byte("def f():\n    pass\n"),
		}})
		f := ans.Files[0]
		if f.Disposition != DispositionUnsupported || f.Error != "" {
			t.Errorf("Files[0] = %+v; want unsupported with no error", f)
		}
		if len(ans.Created) != 0 {
			t.Errorf("Created = %v; want none", ans.Created)
		}
	})

	t.Run("PreSetRefusalSkipsExtraction", func(t *testing.T) {
		ans := mustDelta(t, []DeltaEntry{{
			Path: "a.go", Refusal: "unmerged path",
		}})
		f := ans.Files[0]
		if f.Disposition != DispositionError || f.Error != "unmerged path" {
			t.Errorf("Files[0] = %+v; want disposition error with message %q", f, "unmerged path")
		}
	})

	t.Run("InvalidUTF8_OtherEntryStillContributes", func(t *testing.T) {
		ans := mustDelta(t, []DeltaEntry{
			{Path: "bad.go", After: []byte{0xff, 0xfe}, AfterUnit: testUnit},
			{Path: "good.go", After: []byte("package p\n\nfunc G() {}\n"), AfterUnit: testUnit},
		})
		if ans.Files[0].Disposition != DispositionError || ans.Files[0].Error == "" {
			t.Errorf("Files[0] = %+v; want disposition error with a message", ans.Files[0])
		}
		if ans.Files[1].Disposition != DispositionAdded {
			t.Errorf("Files[1] = %+v; want disposition added", ans.Files[1])
		}
		if !containsID(ans.Created, uid("G")) {
			t.Errorf("Created = %+v; want %q despite the other entry's failure", ans.Created, uid("G"))
		}
	})

	t.Run("EmptyBatch", func(t *testing.T) {
		ans := mustDelta(t, nil)
		if len(ans.Files) != 0 || len(ans.Created) != 0 || len(ans.Deleted) != 0 ||
			len(ans.Modified) != 0 || len(ans.Renamed) != 0 || len(ans.RenameCandidates) != 0 {
			t.Errorf("Delta(nil) = %+v; want an entirely empty answer", ans)
		}
	})

	t.Run("BrokenAfterSideStillLossyAndSymbolic", func(t *testing.T) {
		before := "package p\n\nfunc Other() {}\n"
		after := "package p\n\nfunc Broken(\n\nfunc Recovered() {}\n"
		ans := mustDelta(t, []DeltaEntry{{
			Path: "a.go", Before: []byte(before), After: []byte(after),
			BeforeUnit: testUnit, AfterUnit: testUnit,
		}})
		f := ans.Files[0]
		if !f.LossyAfter || f.LossyBefore {
			t.Errorf("LossyBefore=%v LossyAfter=%v; want only LossyAfter set", f.LossyBefore, f.LossyAfter)
		}
		if len(ans.Created) == 0 {
			t.Errorf("Created = %+v; want the surviving symbol(s) the partial parse still recovered", ans.Created)
		}
		if !containsID(ans.Deleted, uid("Other")) {
			t.Errorf("Deleted = %+v; want %q", ans.Deleted, uid("Other"))
		}
	})
}

func TestDelta_CreatedDeletedModified(t *testing.T) {
	t.Run("CreatedOnly", func(t *testing.T) {
		ans := mustDelta(t, []DeltaEntry{{
			Path: "a.go", After: []byte("package p\n\nfunc F() {}\n"), AfterUnit: testUnit,
		}})
		if !containsID(ans.Created, uid("F")) || len(ans.Deleted) != 0 || len(ans.Modified) != 0 {
			t.Errorf("Created=%+v Deleted=%+v Modified=%+v; want F created only", ans.Created, ans.Deleted, ans.Modified)
		}
	})

	t.Run("DeletedOnly", func(t *testing.T) {
		ans := mustDelta(t, []DeltaEntry{{
			Path: "a.go", Before: []byte("package p\n\nfunc F() {}\n"), BeforeUnit: testUnit,
		}})
		if !containsID(ans.Deleted, uid("F")) || len(ans.Created) != 0 || len(ans.Modified) != 0 {
			t.Errorf("Created=%+v Deleted=%+v Modified=%+v; want F deleted only", ans.Created, ans.Deleted, ans.Modified)
		}
	})

	t.Run("ModifiedOnly", func(t *testing.T) {
		before := "package p\n\nfunc F() {\n\tx := 1\n\t_ = x\n}\n"
		after := "package p\n\nfunc F() {\n\tx := 2\n\t_ = x\n}\n"
		ans := mustDelta(t, []DeltaEntry{{
			Path: "a.go", Before: []byte(before), After: []byte(after),
			BeforeUnit: testUnit, AfterUnit: testUnit,
		}})
		if len(ans.Created) != 0 || len(ans.Deleted) != 0 {
			t.Errorf("Created=%+v Deleted=%+v; want neither for a modified-only case", ans.Created, ans.Deleted)
		}
		m := findModified(t, ans.Modified, uid("F"))
		if !changedEquals(m, ChangedBody) {
			t.Errorf("Changed = %v; want [body]", m.Changed)
		}
		if len(m.Before) != 1 || len(m.After) != 1 {
			t.Errorf("Before=%+v After=%+v; want length 1 each for an ordinary symbol", m.Before, m.After)
		}
	})

	t.Run("LineShiftOnly_AbsentEverywhere", func(t *testing.T) {
		before := "package p\n\nfunc F() {\n\treturn\n}\n"
		after := "package p\n\n\nfunc F() {\n\treturn\n}\n"
		ans := mustDelta(t, []DeltaEntry{{
			Path: "a.go", Before: []byte(before), After: []byte(after),
			BeforeUnit: testUnit, AfterUnit: testUnit,
		}})
		if containsID(ans.Created, uid("F")) || containsID(ans.Deleted, uid("F")) {
			t.Errorf("Created=%+v Deleted=%+v; want F absent — it only moved lines", ans.Created, ans.Deleted)
		}
		for _, m := range ans.Modified {
			if m.ID == uid("F") {
				t.Errorf("Modified contains %q; want it absent — a line-only shift is not a change", uid("F"))
			}
		}
	})

	t.Run("ChangedDimensions", func(t *testing.T) {
		t.Run("BodyOnly", func(t *testing.T) {
			before := "package p\n\nfunc F(a int) {\n\tx := 1\n\t_ = x\n}\n"
			after := "package p\n\nfunc F(a int) {\n\tx := 2\n\t_ = x\n}\n"
			ans := mustDelta(t, []DeltaEntry{{
				Path: "a.go", Before: []byte(before), After: []byte(after),
				BeforeUnit: testUnit, AfterUnit: testUnit,
			}})
			m := findModified(t, ans.Modified, uid("F"))
			if !changedEquals(m, ChangedBody) {
				t.Errorf("Changed = %v; want [body]", m.Changed)
			}
		})

		t.Run("SignatureOnly", func(t *testing.T) {
			before := "package p\n\nfunc F(a int) {}\n"
			after := "package p\n\nfunc F(a, b int) {}\n"
			ans := mustDelta(t, []DeltaEntry{{
				Path: "a.go", Before: []byte(before), After: []byte(after),
				BeforeUnit: testUnit, AfterUnit: testUnit,
			}})
			m := findModified(t, ans.Modified, uid("F"))
			if !changedEquals(m, ChangedSignature) {
				t.Errorf("Changed = %v; want [signature]", m.Changed)
			}
		})

		t.Run("DocOnly", func(t *testing.T) {
			before := "package p\n\n// Old doc.\nfunc F() {}\n"
			after := "package p\n\n// New doc.\nfunc F() {}\n"
			ans := mustDelta(t, []DeltaEntry{{
				Path: "a.go", Before: []byte(before), After: []byte(after),
				BeforeUnit: testUnit, AfterUnit: testUnit,
			}})
			m := findModified(t, ans.Modified, uid("F"))
			if !changedEquals(m, ChangedDoc) {
				t.Errorf("Changed = %v; want [doc]", m.Changed)
			}
		})

		t.Run("FileOnly_MovedWithinOneUnit", func(t *testing.T) {
			src := "package p\n\nfunc F() {}\n"
			ans := mustDelta(t, []DeltaEntry{
				{Path: "a.go", Before: []byte(src), BeforeUnit: testUnit},
				{Path: "b.go", After: []byte(src), AfterUnit: testUnit},
			})
			m := findModified(t, ans.Modified, uid("F"))
			if !changedEquals(m, ChangedFile) {
				t.Errorf("Changed = %v; want [file]", m.Changed)
			}
			if len(m.Before) != 1 || m.Before[0].File != "a.go" {
				t.Errorf("Before = %+v; want one location in a.go", m.Before)
			}
			if len(m.After) != 1 || m.After[0].File != "b.go" {
				t.Errorf("After = %+v; want one symbol in b.go", m.After)
			}
		})

		t.Run("Combination_BodyAndSignature", func(t *testing.T) {
			before := "package p\n\nfunc F(a int) {\n\tx := 1\n\t_ = x\n}\n"
			after := "package p\n\nfunc F(a, b int) {\n\tx := 2\n\t_ = x\n}\n"
			ans := mustDelta(t, []DeltaEntry{{
				Path: "a.go", Before: []byte(before), After: []byte(after),
				BeforeUnit: testUnit, AfterUnit: testUnit,
			}})
			m := findModified(t, ans.Modified, uid("F"))
			if !changedEquals(m, ChangedBody, ChangedSignature) {
				t.Errorf("Changed = %v; want [body signature] in that declared order", m.Changed)
			}
		})
	})

	t.Run("ReformattedBody_WhitespaceOnly_NotModified", func(t *testing.T) {
		before := "package p\n\nfunc F() {\n\tx := 1\n\t_ = x\n}\n"
		after := "package p\n\nfunc F() {\n    x := 1\n    _ = x\n}\n"
		ans := mustDelta(t, []DeltaEntry{{
			Path: "a.go", Before: []byte(before), After: []byte(after),
			BeforeUnit: testUnit, AfterUnit: testUnit,
		}})
		for _, m := range ans.Modified {
			if m.ID == uid("F") {
				t.Errorf("Modified contains %q; want it absent — only whitespace changed", uid("F"))
			}
		}
	})

	t.Run("AnonymousTokenRegression", func(t *testing.T) {
		t.Run("IncrementVsDecrement", func(t *testing.T) {
			before := "package p\n\nfunc F() {\n\tx := 0\n\tx++\n\t_ = x\n}\n"
			after := "package p\n\nfunc F() {\n\tx := 0\n\tx--\n\t_ = x\n}\n"
			ans := mustDelta(t, []DeltaEntry{{
				Path: "a.go", Before: []byte(before), After: []byte(after),
				BeforeUnit: testUnit, AfterUnit: testUnit,
			}})
			m := findModified(t, ans.Modified, uid("F"))
			if !hasChanged(m, ChangedBody) {
				t.Errorf("Changed = %v; want body — an anonymous ++/-- token differs", m.Changed)
			}
		})

		t.Run("PlusVsMinus", func(t *testing.T) {
			before := "package p\n\nfunc F() {\n\tx := 1 + 1\n\t_ = x\n}\n"
			after := "package p\n\nfunc F() {\n\tx := 1 - 1\n\t_ = x\n}\n"
			ans := mustDelta(t, []DeltaEntry{{
				Path: "a.go", Before: []byte(before), After: []byte(after),
				BeforeUnit: testUnit, AfterUnit: testUnit,
			}})
			m := findModified(t, ans.Modified, uid("F"))
			if !hasChanged(m, ChangedBody) {
				t.Errorf("Changed = %v; want body — an anonymous +/- token differs", m.Changed)
			}
		})
	})

	t.Run("StructFieldChanged", func(t *testing.T) {
		before := "package p\n\ntype S struct {\n\tX int\n}\n"
		after := "package p\n\ntype S struct {\n\tX string\n}\n"
		ans := mustDelta(t, []DeltaEntry{{
			Path: "a.go", Before: []byte(before), After: []byte(after),
			BeforeUnit: testUnit, AfterUnit: testUnit,
		}})
		m := findModified(t, ans.Modified, uid("S"))
		if !hasChanged(m, ChangedBody) {
			t.Errorf("Changed = %v; want body — a struct field's type changed", m.Changed)
		}
	})

	t.Run("TypeAliasUnderlyingTypeChanged", func(t *testing.T) {
		// A type alias has no body-bearing child at all: BodyStart == DeclEnd on both sides, so the
		// nil-body branch must not collapse this into an empty, always-equal comparison — the change
		// must still surface through the signature dimension.
		before := "package p\n\ntype Alias = int\n"
		after := "package p\n\ntype Alias = string\n"
		ans := mustDelta(t, []DeltaEntry{{
			Path: "a.go", Before: []byte(before), After: []byte(after),
			BeforeUnit: testUnit, AfterUnit: testUnit,
		}})
		m := findModified(t, ans.Modified, uid("Alias"))
		if !changedEquals(m, ChangedSignature) {
			t.Errorf("Changed = %v; want [signature] — the underlying type is part of the signature, "+
				"not a body neither side has", m.Changed)
		}
	})

	t.Run("AddedInterfaceMethod", func(t *testing.T) {
		before := "package p\n\ntype I interface {\n\tA()\n}\n"
		after := "package p\n\ntype I interface {\n\tA()\n\tB()\n}\n"
		ans := mustDelta(t, []DeltaEntry{{
			Path: "a.go", Before: []byte(before), After: []byte(after),
			BeforeUnit: testUnit, AfterUnit: testUnit,
		}})
		if !containsID(ans.Created, umid("I", "B")) {
			t.Errorf("Created = %+v; want the new method %q", ans.Created, umid("I", "B"))
		}
		m := findModified(t, ans.Modified, uid("I"))
		if !hasChanged(m, ChangedBody) {
			t.Errorf("Changed = %v; want the interface type itself modified (body) too", m.Changed)
		}
	})

	t.Run("ConstReplacedByVar_CreateAndDeleteNeverModify", func(t *testing.T) {
		before := "package p\n\nconst X = 1\n"
		after := "package p\n\nvar X = 1\n"
		ans := mustDelta(t, []DeltaEntry{{
			Path: "a.go", Before: []byte(before), After: []byte(after),
			BeforeUnit: testUnit, AfterUnit: testUnit,
		}})
		if !containsID(ans.Created, uid("X")) || !containsID(ans.Deleted, uid("X")) {
			t.Errorf("Created=%+v Deleted=%+v; want X both created (var) and deleted (const)", ans.Created, ans.Deleted)
		}
		for _, m := range ans.Modified {
			if m.ID == uid("X") {
				t.Errorf("Modified contains %q; want a kind change reported as create+delete, never a modification", uid("X"))
			}
		}
	})

	t.Run("TwoInits_DocOnlyDifference", func(t *testing.T) {
		before := "package p\n\nfunc init() {}\n\n// Doc A.\nfunc init() {}\n"
		after := "package p\n\nfunc init() {}\n\n// Doc B.\nfunc init() {}\n"
		ans := mustDelta(t, []DeltaEntry{{
			Path: "a.go", Before: []byte(before), After: []byte(after),
			BeforeUnit: testUnit, AfterUnit: testUnit,
		}})
		m := findModified(t, ans.Modified, uid("init"))
		if !changedEquals(m, ChangedDoc) {
			t.Errorf("Changed = %v; want [doc] only", m.Changed)
		}
		if len(m.Before) != 2 || len(m.After) != 2 {
			t.Errorf("Before=%+v After=%+v; want length 2 each for a two-occurrence key", m.Before, m.After)
		}
	})

	t.Run("TwoInits_SignatureOnlyDifference", func(t *testing.T) {
		before := "package p\n\nfunc init() {}\n\nfunc init() {}\n"
		after := "package p\n\nfunc init() {}\n\nfunc init(a int) {}\n"
		ans := mustDelta(t, []DeltaEntry{{
			Path: "a.go", Before: []byte(before), After: []byte(after),
			BeforeUnit: testUnit, AfterUnit: testUnit,
		}})
		m := findModified(t, ans.Modified, uid("init"))
		if !changedEquals(m, ChangedSignature) {
			t.Errorf("Changed = %v; want [signature] only", m.Changed)
		}
	})

	t.Run("UnspellableUnit_NoSymbols", func(t *testing.T) {
		ans := mustDelta(t, []DeltaEntry{{
			Path: "a.go", Before: []byte("package p\n\nfunc F() {}\n"), BeforeUnit: "bad unit",
		}})
		if len(ans.Files) != 1 || ans.Files[0].Disposition != DispositionRemoved || ans.Files[0].Error != "" {
			t.Errorf("Files[0] = %+v; want disposition removed with no error", ans.Files[0])
		}
		if len(ans.Deleted) != 0 {
			t.Errorf("Deleted = %+v; want none — the supplied unit is unspellable", ans.Deleted)
		}
	})

	t.Run("CSharp_CreatedDeletedModified", func(t *testing.T) {
		before := "namespace N\n{\n    public class C\n    {\n        public int Keep() { return 1; }\n        public void Gone() { Console.Write(1); }\n    }\n}\n"
		after := "namespace N\n{\n    public class C\n    {\n        public int Keep() { return 2; }\n        public void Fresh() { Console.Write(2); }\n    }\n}\n"
		ans := mustDelta(t, []DeltaEntry{{Path: "a.cs", Before: []byte(before), After: []byte(after)}})
		if !containsID(ans.Created, "N#C.Fresh()") || len(ans.Created) != 1 {
			t.Errorf("Created = %+v; want only N#C.Fresh()", ans.Created)
		}
		if !containsID(ans.Deleted, "N#C.Gone()") || len(ans.Deleted) != 1 {
			t.Errorf("Deleted = %+v; want only N#C.Gone()", ans.Deleted)
		}
		m := findModified(t, ans.Modified, "N#C.Keep()")
		if !changedEquals(m, ChangedBody) {
			t.Errorf("Changed = %v; want [body]", m.Changed)
		}
		if f := ans.Files[0]; f.LossyBefore || f.LossyAfter {
			t.Errorf("Files[0] = %+v; want neither side lossy", f)
		}

		// The grammar never sees the #else branch below, since the block splits a statement.
		split := "class C\n{\n    int Same() { return 1; }\n    int Split(int x)\n    {\n#if A\n        if (x == 1) {\n#else\n        if (x == %s) {\n#endif\n            return 1;\n        }\n        return 0;\n    }\n}\n"
		ans = mustDelta(t, []DeltaEntry{{
			Path: "b.cs", Before: []byte(strings.Replace(split, "%s", "2", 1)), After: []byte(strings.Replace(split, "%s", "3", 1)),
		}})
		if !changedEquals(findModified(t, ans.Modified, "global#C.Split(int)"), ChangedBody) {
			t.Errorf("Modified = %+v; want global#C.Split(int) with [body]", ans.Modified)
		}
		if containsID(ans.Created, "global#C.Same()") || len(ans.Created)+len(ans.Deleted) != 0 {
			t.Errorf("Created/Deleted = %+v/%+v; want none", ans.Created, ans.Deleted)
		}
	})

	t.Run("CSharp_SuppliedUnitChangesNoID", func(t *testing.T) {
		src := "namespace N\n{\n    public class C\n    {\n        public void M() { }\n    }\n}\n"
		ans := mustDelta(t, []DeltaEntry{{
			Path: "a.cs", After: []byte(src), AfterUnit: "not a spellable unit",
		}})
		if !containsID(ans.Created, "N#C.M()") {
			t.Errorf("Created = %+v; want N#C.M() whatever AfterUnit the entry supplies", ans.Created)
		}
	})

	t.Run("Python_SuppliedUnit", func(t *testing.T) {
		const stub = "from typing import overload\n\n@overload\ndef f(x: int) -> int: ...\n"
		tests := []struct {
			name      string
			unit      string
			src       string
			wantIDs   []string
			wantLossy bool
		}{
			{"SpelledUnitMintsSymbols", "app.mod", "class C:\n    def m(self):\n        return 1\n", []string{"app.mod#C", "app.mod#C.m"}, false},
			{"EmptyUnitContributesNothing", "", "def f():\n    return 1\n", nil, true},
			{"UnspellableUnitContributesNothing", "app/mod", "def f():\n    return 1\n", nil, true},
			{"StubWithoutImplementationKeepsSideWhole", "app.mod", stub, []string{"app.mod#f"}, false},
			{"StubAndImplementationAreBothCreated", "app.mod", stub + "\ndef f(x):\n    return x\n", []string{"app.mod#f", "app.mod#f"}, false},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				ans := mustDelta(t, []DeltaEntry{{Path: "app/mod.py", After: []byte(tt.src), AfterUnit: tt.unit}})
				f := ans.Files[0]
				if f.Disposition != DispositionAdded || f.LossyAfter != tt.wantLossy {
					t.Errorf("Files[0] = %+v; want added with LossyAfter %v", f, tt.wantLossy)
				}
				var ids []string
				for _, sym := range ans.Created {
					ids = append(ids, sym.ID)
				}
				if !slices.Equal(ids, tt.wantIDs) {
					t.Errorf("Created ids = %v; want %v", ids, tt.wantIDs)
				}
			})
		}
	})

	t.Run("TypeScript", func(t *testing.T) {
		const cart = "export class Cart {\n  add(x: number): number {\n    return x + 1;\n  }\n}\n"

		t.Run("RenamedMethodAndDroppedAccessorKeyword", func(t *testing.T) {
			renamed := "export class Cart {\n  plus(x: number): number {\n    return x + 1;\n  }\n}\n"
			ans := mustDelta(t, []DeltaEntry{{Path: "src/cart.ts", Before: []byte(cart), After: []byte(renamed)}})
			if !renamedContains(ans.Renamed, "src/cart.ts#Cart.add", "src/cart.ts#Cart.plus") {
				t.Errorf("Renamed = %+v; want src/cart.ts#Cart.add renamed to src/cart.ts#Cart.plus", ans.Renamed)
			}
			if len(ans.Created) != 0 || len(ans.Deleted) != 0 {
				t.Errorf("Created = %+v, Deleted = %+v; want both empty after the exact-tier pair", ans.Created, ans.Deleted)
			}

			// The tree of the first side leaves the accessor keyword out.
			before := "export class Cart {\n  static accessor size = 1;\n}\n"
			after := "export class Cart {\n  static count = 1;\n}\n"
			ans = mustDelta(t, []DeltaEntry{{Path: "src/cart.ts", Before: []byte(before), After: []byte(after)}})
			if len(ans.Renamed) != 0 || !containsID(ans.Deleted, "src/cart.ts#Cart.size") {
				t.Errorf("Renamed = %+v, Deleted = %+v; want no rename and src/cart.ts#Cart.size deleted", ans.Renamed, ans.Deleted)
			}
		})

		t.Run("RenamedFileDeletesAndCreates", func(t *testing.T) {
			ans := mustDelta(t, []DeltaEntry{
				{Path: "src/cart.ts", Before: []byte(cart)},
				{Path: "src/basket.ts", After: []byte(cart)},
			})
			if !containsID(ans.Deleted, "src/cart.ts#Cart.add") || !containsID(ans.Created, "src/basket.ts#Cart.add") {
				t.Errorf("Deleted = %+v, Created = %+v; want src/cart.ts#Cart.add deleted and src/basket.ts#Cart.add created",
					ans.Deleted, ans.Created)
			}
			if len(ans.Renamed) != 0 || len(ans.RenameCandidates) != 0 || len(ans.Modified) != 0 {
				t.Errorf("Renamed = %+v, RenameCandidates = %+v, Modified = %+v; want none across a unit change",
					ans.Renamed, ans.RenameCandidates, ans.Modified)
			}
		})

		t.Run("SideUnits", func(t *testing.T) {
			tests := []struct {
				name      string
				path      string
				unit      string
				src       string
				checkIDs  bool
				wantIDs   []string
				wantLossy bool
			}{
				{"SuppliedUnitIgnored", "src/cart.ts", "bogus", cart, true, []string{"src/cart.ts#Cart", "src/cart.ts#Cart.add"}, false},
				{"ParseErrorLeavesSideLossy", "src/cart.ts", "", "export class Cart {\n  add(x: number {\n}\n", false, nil, true},
				{
					"ParseErrorInFunctionBodyLeavesSideWhole", "src/cart.ts", "",
					"export function load() {\n  return f<typeof import(\"./a\")>();\n}\n", true, []string{"src/cart.ts#load"}, false,
				},
				{"UnspellablePathContributesNothing", "src/my cart.ts", "", cart, true, nil, true},
			}
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					ans := mustDelta(t, []DeltaEntry{{Path: tt.path, After: []byte(tt.src), AfterUnit: tt.unit}})
					f := ans.Files[0]
					if f.Disposition != DispositionAdded || f.LossyAfter != tt.wantLossy {
						t.Errorf("Files[0] = %+v; want added with LossyAfter %v", f, tt.wantLossy)
					}
					if !tt.checkIDs {
						return
					}
					var ids []string
					for _, sym := range ans.Created {
						ids = append(ids, sym.ID)
					}
					if !slices.Equal(ids, tt.wantIDs) {
						t.Errorf("Created ids = %v; want %v", ids, tt.wantIDs)
					}
				})
			}
		})
	})

	t.Run("Rust", func(t *testing.T) {
		tests := []struct {
			name      string
			path      string
			unit      string
			wantIDs   []string
			wantLossy bool
		}{
			{"SuppliedUnitIgnored", "src/x.rs", "bogus", []string{"src/x.rs#f"}, false},
			{"UnspellablePathContributesNothing", "src/my x.rs", "", nil, true},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				ans := mustDelta(t, []DeltaEntry{{Path: tt.path, After: []byte("pub fn f() {}\n"), AfterUnit: tt.unit}})
				f := ans.Files[0]
				if f.Disposition != DispositionAdded || f.LossyAfter != tt.wantLossy {
					t.Errorf("Files[0] = %+v; want added with LossyAfter %v", f, tt.wantLossy)
				}
				var ids []string
				for _, sym := range ans.Created {
					ids = append(ids, sym.ID)
				}
				if !slices.Equal(ids, tt.wantIDs) {
					t.Errorf("Created ids = %v; want %v", ids, tt.wantIDs)
				}
			})
		}

		t.Run("DocUnderAnAttributeLeavesTheSignatureTokens", func(t *testing.T) {
			before := "#[inline]\n/// Old.\n// Old remark.\nfn one() -> u8 { 1 }\n"
			after := "#[inline]\n/// New.\n// New remark, longer.\nfn uno() -> u8 { 1 }\n"
			ans := mustDelta(t, []DeltaEntry{{Path: "src/x.rs", Before: []byte(before), After: []byte(after)}})
			if !renamedContains(ans.Renamed, "src/x.rs#one", "src/x.rs#uno") {
				t.Errorf("Renamed = %+v; want src/x.rs#one renamed to src/x.rs#uno", ans.Renamed)
			}
		})

		t.Run("ParseErrorInFunctionBodyLeavesSideWhole", func(t *testing.T) {
			src := "pub fn load() -> usize {\n    let names: &[&str] = &[@\"a\"];\n    names.len()\n}\n"
			ans := mustDelta(t, []DeltaEntry{{Path: "src/x.rs", After: []byte(src)}})
			if f := ans.Files[0]; f.Disposition != DispositionAdded || f.LossyAfter {
				t.Errorf("Files[0] = %+v; want added and whole", f)
			}
			if !containsID(ans.Created, "src/x.rs#load") {
				t.Errorf("Created = %+v; want src/x.rs#load", ans.Created)
			}
		})

		t.Run("ChangedTraitQualifierDeletesAndCreates", func(t *testing.T) {
			before := "pub struct E;\n\nimpl From<u8> for E {\n    fn from(_: u8) -> Self {\n        E\n    }\n}\n"
			after := "pub struct E;\n\nimpl From<u16> for E {\n    fn from(_: u16) -> Self {\n        E\n    }\n}\n"
			ans := mustDelta(t, []DeltaEntry{{Path: "src/x.rs", Before: []byte(before), After: []byte(after)}})
			if !containsID(ans.Deleted, "src/x.rs#E.From<u8>.from") || !containsID(ans.Created, "src/x.rs#E.From<u16>.from") {
				t.Errorf("Deleted = %+v, Created = %+v; want src/x.rs#E.From<u8>.from deleted and src/x.rs#E.From<u16>.from created",
					ans.Deleted, ans.Created)
			}
			if len(ans.Renamed) != 0 || len(ans.RenameCandidates) != 0 {
				t.Errorf("Renamed = %+v, RenameCandidates = %+v; want none across an owner chain change", ans.Renamed, ans.RenameCandidates)
			}
		})

		t.Run("RenamedMacroAndThreadLocalStaticAreExactTier", func(t *testing.T) {
			before := "macro_rules! one {\n    () => { 1 };\n}\n"
			after := "macro_rules! uno {\n    () => { 1 };\n}\n"
			ans := mustDelta(t, []DeltaEntry{{Path: "src/x.rs", Before: []byte(before), After: []byte(after)}})
			if !renamedContains(ans.Renamed, "src/x.rs#one!", "src/x.rs#uno!") {
				t.Errorf("Renamed = %+v; want src/x.rs#one! renamed to src/x.rs#uno!", ans.Renamed)
			}

			before = "thread_local!(static ONE: u8 = 1);\n"
			after = "thread_local! {\n    static UNO: u8 = 1\n}\n"
			ans = mustDelta(t, []DeltaEntry{{Path: "src/x.rs", Before: []byte(before), After: []byte(after)}})
			if !renamedContains(ans.Renamed, "src/x.rs#ONE", "src/x.rs#UNO") {
				t.Errorf("Renamed = %+v; want src/x.rs#ONE renamed to src/x.rs#UNO", ans.Renamed)
			}
		})
	})

	t.Run("CSharp_DroppedDeclarationLeavesSideLossy", func(t *testing.T) {
		src := "namespace N\n{\n    public class Café { }\n    public class Fine { }\n}\n"
		ans := mustDelta(t, []DeltaEntry{{Path: "a.cs", After: []byte(src)}})
		if !ans.Files[0].LossyAfter || ans.Files[0].LossyBefore {
			t.Errorf("Files[0] = %+v; want only LossyAfter set", ans.Files[0])
		}
		if !containsID(ans.Created, "N#Fine") {
			t.Errorf("Created = %+v; want N#Fine", ans.Created)
		}
	})
}
