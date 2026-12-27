// text.go declares RenderText, the lossless text view the CLI prints under --text:
// the same information as RenderJSON, with no keys, no defaults, and prose left intact.
// The grammar this file implements is fixed in full by _mill/discussion.md's text-view-grammar decision.
// This file follows that decision to the character.

package quarry

import (
	"strconv"
	"strings"
)

// RenderText renders a as the lossless text view. targetIsFile selects the file form (one block,
// the target file's own line and symbols) over the directory form (one block per DirAnswer,
// depth-first, blocks separated by exactly one blank line). targetIsFile is authoritative and is
// never inferred from a's shape, because a directory holding exactly one file and no subdirectories
// is indistinguishable from a file target by shape alone — the caller, which knows what it asked
// for, must say. RenderText cannot fail and returns no error; the returned string has no trailing
// whitespace on any line and ends with exactly one "\n".
func RenderText(a DirAnswer, targetIsFile bool) string {
	if targetIsFile {
		var b strings.Builder
		writeFileForm(&b, a)
		return b.String()
	}
	return strings.Join(dirBlocks(a), "\n")
}

// dirBlocks returns one string per DirAnswer in a's tree, in depth-first order — a itself, then
// each entry of a.Dirs in order, recursively. Each returned block already ends with its own single
// trailing "\n"; joining the slice with "\n" (an extra blank line between elements) reproduces the
// grammar's "blocks separated by exactly one blank line, none before the first or after the last".
func dirBlocks(a DirAnswer) []string {
	var b strings.Builder
	writeDirLine1(&b, a)
	if a.Doc != "" {
		b.WriteString(normalizeProse(a.Doc))
		b.WriteString("\n")
	}
	for _, fe := range a.Files {
		writeFileLine(&b, fe)
		writeSymbolLines(&b, fe)
	}
	blocks := []string{b.String()}
	for _, child := range a.Dirs {
		blocks = append(blocks, dirBlocks(child)...)
	}
	return blocks
}

// normalizeProse collapses s's internal newlines and runs of whitespace to single spaces. It is
// applied to every Doc, Header, Signature and FileEntry.Error value before printing. Error is in
// this list because it is an arbitrary os or UTF-8 message quarry does not author, emitted inside a
// bracketed tag, so a multi-line value would break the one-record-per-line property the whole format
// rests on. "Prose intact" means nothing is truncated or dropped, not that source line breaks
// survive.
func normalizeProse(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// joinRel joins the repository-relative directory parent with child's base name, using forward
// slashes and treating "." as the repository root. This is the same rule as
// internal/engine/walk.go's own unexported joinRel, re-declared here because that one is unexported
// and this task does not modify the engine.
func joinRel(parent, child string) string {
	if parent == "." {
		return child
	}
	return parent + "/" + child
}

// writeDirLine1 writes a directory block's line 1: a.Dir, then " (package <Package>, <Language>)"
// only when Package is non-empty, with ", <Language>" inside those parentheses only when Language is
// also non-empty, then ", <N> files" only when a.Files is non-empty, using the singular "1 file"
// when there is exactly one.
func writeDirLine1(b *strings.Builder, a DirAnswer) {
	b.WriteString(a.Dir)
	writePackageParen(b, a.Package, a.Language)
	if n := len(a.Files); n > 0 {
		b.WriteString(", ")
		b.WriteString(strconv.Itoa(n))
		if n == 1 {
			b.WriteString(" file")
		} else {
			b.WriteString(" files")
		}
	}
	b.WriteString("\n")
}

// writePackageParen writes " (package <pkg>, <lang>)" when pkg is non-empty, with ", <lang>" inside
// the parentheses only when lang is also non-empty; it writes nothing when pkg is empty. This is the
// one package-facts clause both the directory form's line 1 and the file form's line share.
func writePackageParen(b *strings.Builder, pkg, lang string) {
	if pkg == "" {
		return
	}
	b.WriteString(" (package ")
	b.WriteString(pkg)
	if lang != "" {
		b.WriteString(", ")
		b.WriteString(lang)
	}
	b.WriteString(")")
}

// writeFileLine writes one file entry's line in the directory form: the bare Name, then fileTags,
// then ": " + normalizeProse(Header) when Header is non-empty.
func writeFileLine(b *strings.Builder, fe FileEntry) {
	b.WriteString(fe.Name)
	b.WriteString(fileTags(fe))
	if fe.Header != "" {
		b.WriteString(": ")
		b.WriteString(normalizeProse(fe.Header))
	}
	b.WriteString("\n")
}

// fileTags returns a space-separated run of bracketed markers for fe, each emitted only when its
// underlying field is present, in this fixed order: [test], [generated], [package <Package>],
// [language <Language>], [lossy], [error <normalizeProse(Error)>]. When at least one tag is emitted
// the run is preceded by a single space; when none is, fileTags returns "".
func fileTags(fe FileEntry) string {
	var tags []string
	if fe.Test {
		tags = append(tags, "[test]")
	}
	if fe.Generated {
		tags = append(tags, "[generated]")
	}
	if fe.Package != "" {
		tags = append(tags, "[package "+fe.Package+"]")
	}
	if fe.Language != "" {
		tags = append(tags, "[language "+fe.Language+"]")
	}
	if fe.Lossy {
		tags = append(tags, "[lossy]")
	}
	if fe.Error != "" {
		tags = append(tags, "[error "+normalizeProse(fe.Error)+"]")
	}
	if len(tags) == 0 {
		return ""
	}
	return " " + strings.Join(tags, " ")
}

// writeSymbolLines writes fe's symbol lines, one per element of *fe.Symbols in order, immediately
// after fe's own line and before the next file's line. A nil Symbols writes nothing.
func writeSymbolLines(b *strings.Builder, fe FileEntry) {
	if fe.Symbols == nil {
		return
	}
	for _, sym := range *fe.Symbols {
		writeSymbolLine(b, sym)
	}
}

// writeSymbolLine writes one symbol's line, identical in both the directory and file forms: a
// leading "<File>:" only when sym.File is non-empty, then "<Start>-<End>", then " (sig
// <Start>-<SigEnd>)" only when SigEnd != 0 — the engine's documented marker for a symbol with no
// body, such as a Go type alias, never line zero, since every real line number is 1-based — then
// " <ID>" with " [language <Language>]" after it only when Language is non-empty, then ": " + normalizeProse(Signature). When Doc is non-empty, a following line of exactly four
// spaces then normalizeProse(Doc); when it is empty, no line at all.
//
// The file prefix is invisible to the existing table-of-contents view: inside a toc answer the
// symbol's File field is always empty, because the symbol already sits in its own file's entry in
// that view. Resolve and Expand entries span files, so their symbol lines need the prefix to stay
// self-describing outside that context. This is one grammar with one implementation, not two: the
// same writeSymbolLine serves both, and File's emptiness is what selects the toc-compatible form.
func writeSymbolLine(b *strings.Builder, sym Symbol) {
	if sym.File != "" {
		b.WriteString(sym.File)
		b.WriteString(":")
	}
	b.WriteString(strconv.Itoa(sym.Start))
	b.WriteString("-")
	b.WriteString(strconv.Itoa(sym.End))
	if sym.SigEnd != 0 {
		b.WriteString(" (sig ")
		b.WriteString(strconv.Itoa(sym.Start))
		b.WriteString("-")
		b.WriteString(strconv.Itoa(sym.SigEnd))
		b.WriteString(")")
	}
	b.WriteString(" ")
	b.WriteString(sym.ID)
	if sym.Language != "" {
		b.WriteString(" [language ")
		b.WriteString(sym.Language)
		b.WriteString("]")
	}
	b.WriteString(": ")
	b.WriteString(normalizeProse(sym.Signature))
	b.WriteString("\n")
	if sym.Doc != "" {
		b.WriteString("    ")
		b.WriteString(normalizeProse(sym.Doc))
		b.WriteString("\n")
	}
}

// RenderDeltaText renders a, the git-wrapped delta answer, as the lossless text view of a delta
// batch. Like RenderText, it cannot fail and returns no error, and the returned string has no
// trailing whitespace on any line and ends with exactly one "\n". This is the one shape in the delta
// path whose text form has no existing precedent among RenderText, RenderResolveText and
// RenderExpandText, so its grammar is fixed here to the character rather than left to a future
// reader to infer from the code.
//
// The whole output is a fixed sequence of blocks, in this order — a revisions line, then one block
// per non-empty section of files, created, deleted, modified, renamed and rename_candidates, in that
// order, each block joined the same way dirBlocks joins directory blocks: one blank line between
// consecutive blocks, none before the first or after the last. A section whose underlying slice is
// empty contributes no block at all, rather than a header with nothing under it.
//
//  1. Revisions line, always present: "from <From> to <To>", where <To> is the literal words
//     "working tree" when a.To is nil, and *a.To otherwise. This is the one line with no header word
//     of its own.
//  2. "files:" then one line per a.Files, in order: "<Path> <Disposition>", followed by
//     " [lossy_before]" when LossyBefore is true, " [lossy_after]" when LossyAfter is true, and
//     " [error <normalizeProse(Error)>]" when Error is non-empty — the same bracketed-tag
//     convention writeFileLine's own fileTags helper uses for the toc view, so a reader who already
//     knows that convention reads this line the same way.
//  3. "created:" then one line per a.Created, in order: the symbol's own Kind, a space, then its
//     ordinary symbol line exactly as writeSymbolLine renders it (and its doc line, when the symbol
//     has one) — the Kind prefix is this renderer's own addition, since writeSymbolLine never emits
//     it, and a delta is the one view where two symbols can share an identifier and differ only in
//     kind (a const replaced by a var of the same name renders as one created and one deleted entry
//     with an identical identifier, so the kind is what keeps the two lines distinguishable).
//  4. "deleted:" then one line per a.Deleted, in the same "<Kind> " + symbol-line form point 3
//     describes.
//  5. "modified:" then, per entry of a.Modified in order: one header line "<ID> <Kind>
//     changed:<dims>", where <dims> is m.Changed's elements joined by "," in their own declared
//     order (empty when Changed is empty, leaving a trailing "changed:" with nothing after it); then
//     one "before <location>" line per element of m.Before, in order, where <location> is the same
//     file/span/sig-end grammar a symbol line uses — "<File>:<Start>-<End>", then " (sig
//     <Start>-<SigEnd>)" only when SigEnd != 0 — but with no identifier, signature or doc clause,
//     since a SymbolLocation carries none of those; then one "after <Kind> <symbol line>" line per
//     element of m.After, in order, in the same "<Kind> " + symbol-line form points 3 and 4 use. The
//     entry's own ID and Kind are printed once, on the header line, and never repeated on a before or
//     after line, which is what keeps a many-occurrence before/after array (several func init() in
//     one package, for instance) from repeating the key on every line.
//  6. "renamed:" then, per pair of a.Renamed in order, two lines: "from <Kind> <symbol line>" for
//     From, then "to <Kind> <symbol line>" for To, in the same "<Kind> " + symbol-line form points 3
//     and 4 use — so a pair always contributes exactly two consecutive lines, keeping the pairing
//     recoverable without a nesting marker.
//  7. "rename_candidates:" then, per entry of a.RenameCandidates in order: one header line "<ID>
//     <Kind>" for the deleted symbol, then one "candidate <Kind> <ID> <File> signals
//     sig_identical=<bool> body_similarity=<float> body_tokens_before=<int>
//     body_tokens_after=<int> doc_identical=<bool>" line per element of Candidates, in order, naming
//     every field of RenameSignals by name so no signal is left for a reader to guess at.
//     <float> is strconv.FormatFloat(v, 'f', -1, 64) — decimal, never scientific notation, the
//     shortest representation that round-trips — since BodyTokenSimilarity is a Jaccard coefficient
//     in [0, 1] and scientific notation would only cost readability for no gain in this range.
//
// Every array above is walked in the answer's own order; this renderer sorts nothing, which is what
// keeps it from defeating the total ordering the core establishes.
func RenderDeltaText(a GitDeltaAnswer) string {
	blocks := []string{deltaRevisionsBlock(a)}
	if b := deltaFilesBlock(a.Files); b != "" {
		blocks = append(blocks, b)
	}
	if b := deltaSymbolsBlock("created:", a.Created); b != "" {
		blocks = append(blocks, b)
	}
	if b := deltaSymbolsBlock("deleted:", a.Deleted); b != "" {
		blocks = append(blocks, b)
	}
	if b := deltaModifiedBlock(a.Modified); b != "" {
		blocks = append(blocks, b)
	}
	if b := deltaRenamedBlock(a.Renamed); b != "" {
		blocks = append(blocks, b)
	}
	if b := deltaCandidatesBlock(a.RenameCandidates); b != "" {
		blocks = append(blocks, b)
	}
	return strings.Join(blocks, "\n")
}

// deltaRevisionsBlock writes the delta text view's one line with no header word: "from <From> to
// <To>", where <To> is "working tree" for a nil a.To.
func deltaRevisionsBlock(a GitDeltaAnswer) string {
	to := "working tree"
	if a.To != nil {
		to = *a.To
	}
	return "from " + a.From + " to " + to + "\n"
}

// deltaFilesBlock writes the "files:" section: one line per files, in order, following
// RenderDeltaText's own point 2. It returns "" when files is empty, so an empty section contributes
// no block.
func deltaFilesBlock(files []DeltaFile) string {
	if len(files) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("files:\n")
	for _, df := range files {
		writeDeltaFileLine(&b, df)
	}
	return b.String()
}

// writeDeltaFileLine writes one DeltaFile's line: "<Path> <Disposition>", then the bracketed
// lossy_before, lossy_after and error tags, in that order, each present only when its field is set.
func writeDeltaFileLine(b *strings.Builder, df DeltaFile) {
	b.WriteString(df.Path)
	b.WriteString(" ")
	b.WriteString(string(df.Disposition))
	var tags []string
	if df.LossyBefore {
		tags = append(tags, "[lossy_before]")
	}
	if df.LossyAfter {
		tags = append(tags, "[lossy_after]")
	}
	if df.Error != "" {
		tags = append(tags, "[error "+normalizeProse(df.Error)+"]")
	}
	if len(tags) > 0 {
		b.WriteString(" ")
		b.WriteString(strings.Join(tags, " "))
	}
	b.WriteString("\n")
}

// deltaSymbolsBlock writes a header-plus-kinded-symbol-lines section shared by "created:" and
// "deleted:", following RenderDeltaText's own points 3 and 4. It returns "" when syms is empty.
func deltaSymbolsBlock(header string, syms []Symbol) string {
	if len(syms) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(header)
	b.WriteString("\n")
	for _, sym := range syms {
		writeKindedSymbolLine(&b, sym)
	}
	return b.String()
}

// writeKindedSymbolLine writes sym's own Kind, a space, then its ordinary symbol line exactly as
// writeSymbolLine renders it. This is the one place this file adds a kind to a symbol line that
// writeSymbolLine itself never emits — see RenderDeltaText's own doc comment for why the delta path
// needs it and the shared writer does not.
func writeKindedSymbolLine(b *strings.Builder, sym Symbol) {
	b.WriteString(string(sym.Kind))
	b.WriteString(" ")
	writeSymbolLine(b, sym)
}

// deltaModifiedBlock writes the "modified:" section, following RenderDeltaText's own point 5. It
// returns "" when entries is empty.
func deltaModifiedBlock(entries []ModifiedSymbol) string {
	if len(entries) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("modified:\n")
	for _, m := range entries {
		writeModifiedEntry(&b, m)
	}
	return b.String()
}

// writeModifiedEntry writes one ModifiedSymbol's block: its header line, then one "before <location>"
// line per Before element, then one "after <Kind> <symbol line>" line per After element.
func writeModifiedEntry(b *strings.Builder, m ModifiedSymbol) {
	b.WriteString(m.ID)
	b.WriteString(" ")
	b.WriteString(string(m.Kind))
	b.WriteString(" changed:")
	dims := make([]string, len(m.Changed))
	for i, d := range m.Changed {
		dims[i] = string(d)
	}
	b.WriteString(strings.Join(dims, ","))
	b.WriteString("\n")
	for _, loc := range m.Before {
		b.WriteString("before ")
		writeLocationLine(b, loc)
	}
	for _, sym := range m.After {
		b.WriteString("after ")
		writeKindedSymbolLine(b, sym)
	}
}

// writeLocationLine writes one SymbolLocation's line: "<File>:<Start>-<End>", then " (sig
// <Start>-<SigEnd>)" only when SigEnd != 0 — the same file/span/sig-end conventions writeSymbolLine
// applies to a symbol's own line, but with no identifier, signature or doc clause, since a
// SymbolLocation carries none of those. The File field is guarded exactly as writeSymbolLine guards
// Symbol.File, even though a modified entry's before-side location always carries one (the core fills
// it on both sides): the guard keeps this helper correct for a hand-built, externally constructed
// value too.
func writeLocationLine(b *strings.Builder, loc SymbolLocation) {
	if loc.File != "" {
		b.WriteString(loc.File)
		b.WriteString(":")
	}
	b.WriteString(strconv.Itoa(loc.Start))
	b.WriteString("-")
	b.WriteString(strconv.Itoa(loc.End))
	if loc.SigEnd != 0 {
		b.WriteString(" (sig ")
		b.WriteString(strconv.Itoa(loc.Start))
		b.WriteString("-")
		b.WriteString(strconv.Itoa(loc.SigEnd))
		b.WriteString(")")
	}
	b.WriteString("\n")
}

// deltaRenamedBlock writes the "renamed:" section, following RenderDeltaText's own point 6. It
// returns "" when pairs is empty.
func deltaRenamedBlock(pairs []RenamedPair) string {
	if len(pairs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("renamed:\n")
	for _, p := range pairs {
		b.WriteString("from ")
		writeKindedSymbolLine(&b, p.From)
		b.WriteString("to ")
		writeKindedSymbolLine(&b, p.To)
	}
	return b.String()
}

// deltaCandidatesBlock writes the "rename_candidates:" section, following RenderDeltaText's own
// point 7. It returns "" when entries is empty.
func deltaCandidatesBlock(entries []RenameCandidateEntry) string {
	if len(entries) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("rename_candidates:\n")
	for _, e := range entries {
		writeCandidateEntry(&b, e)
	}
	return b.String()
}

// writeCandidateEntry writes one RenameCandidateEntry's block: its header line "<ID> <Kind>" for the
// deleted symbol, then one "candidate ..." line per element of Candidates, naming every RenameSignals
// field by name.
func writeCandidateEntry(b *strings.Builder, e RenameCandidateEntry) {
	b.WriteString(e.ID)
	b.WriteString(" ")
	b.WriteString(string(e.Kind))
	b.WriteString("\n")
	for _, c := range e.Candidates {
		b.WriteString("candidate ")
		b.WriteString(string(c.Kind))
		b.WriteString(" ")
		b.WriteString(c.ID)
		b.WriteString(" ")
		b.WriteString(c.File)
		b.WriteString(" signals sig_identical=")
		b.WriteString(strconv.FormatBool(c.Signals.SignatureIdenticalModuloName))
		b.WriteString(" body_similarity=")
		b.WriteString(strconv.FormatFloat(c.Signals.BodyTokenSimilarity, 'f', -1, 64))
		b.WriteString(" body_tokens_before=")
		b.WriteString(strconv.Itoa(c.Signals.BodyTokensBefore))
		b.WriteString(" body_tokens_after=")
		b.WriteString(strconv.Itoa(c.Signals.BodyTokensAfter))
		b.WriteString(" doc_identical=")
		b.WriteString(strconv.FormatBool(c.Signals.DocIdentical))
		b.WriteString("\n")
	}
}

// RenderResolveText renders r as the lossless text view of one resolve result. Like RenderText, it
// cannot fail and returns no error, and the returned string has no trailing whitespace on any line
// and ends with exactly one "\n".
//
// RenderResolveText has five branches, checked in this order:
//
//  1. r.Rejected() — the engine's own name for a pre-resolution rejection carried by the error
//     field, so the renderer and the engine read one spelling rather than two. One line: the target
//     as given, then " error", then " "+r.Reason only when Reason is non-empty, then ": "+the
//     normalised error string only when that normalised string is non-empty. An empty Reason
//     degenerates the line to "<target> error: <message>"; an empty Error degenerates it to
//     "<target> error" with no trailing colon or space — a shape the engine never produces, spelled
//     only so an external caller's zero-ish value still satisfies the no-trailing-whitespace
//     invariant this renderer promises for every input.
//  2. r.Listing != nil — a self glyph or a directory target carrying a listing. This branch is
//     checked before the glyph branch below because a self glyph's ID is non-empty too, and would
//     otherwise fall into branch 3 and print a bare status line with no listing at all. Line 1 is
//     r.ID, a space, and the status word, falling back to r.Target when r.ID is empty — the same
//     external-caller courtesy branch 1's empty-error guard already extends, keeping line 1 from
//     ever beginning with a space. The directory-form block for *r.Listing follows immediately,
//     produced by joining dirBlocks(*r.Listing) with a newline (the same join RenderText's own
//     directory form uses), but only when r.Status == StatusFound — that guard is written
//     explicitly, since a hand-built not_found value carrying a non-nil Listing would otherwise
//     print a directory block under a negative status, a shape the engine itself never produces.
//  3. r.Listings != nil — a found C# self glyph. Line 1 is the same as branch 2's, and the directory
//     blocks of every listing follow in order, joined with a newline as branch 2 joins them, only
//     when r.Status == StatusFound. A declared namespace with no listing prints line 1 alone.
//  4. r.ID != "" — a glyph target with no listing: a member glyph, or a self glyph whose status is
//     not_found, which always carries a nil Listing. On StatusNotFound, one line: the identifier,
//     " not_found", then " (unit found)" or " (unit not_found)" only when the unit field is
//     non-empty — the engine always sets it here, so the guard exists only to keep an external
//     caller's empty-unit value from emitting a dangling space; for a not_found self glyph the unit
//     field is always set, so the suffix is always present.
//     One line per path of r.Incomplete follows, spelled "[incomplete] <path>".
//     On any other status, one line — the
//     identifier, a space, the status word, and " (languages <name>, <name>)" when r.Languages is
//     non-empty — followed by one symbol line per entry, in order: the symbols slice for found and
//     multipart, the candidates slice for ambiguous.
//  5. otherwise — the guard for an externally constructed value with neither an ID nor a listing;
//     the engine itself can no longer produce this shape, since every target it resolves is a glyph
//     and every non-rejection result carries an ID. One line: r.Target, a space, the status word.
//
// The directory form renders a file path target too: the engine answers a file target with its
// enclosing directory's answer holding exactly one file entry, which the directory form renders
// losslessly, so this renderer plumbs no separate file-versus-directory flag.
func RenderResolveText(r ResolveResult) string {
	var b strings.Builder
	switch {
	case r.Rejected():
		b.WriteString(r.Target)
		b.WriteString(" error")
		if r.Reason != "" {
			b.WriteString(" ")
			b.WriteString(r.Reason)
		}
		if msg := normalizeProse(r.Error); msg != "" {
			b.WriteString(": ")
			b.WriteString(msg)
		}
		b.WriteString("\n")
	case r.Listing != nil:
		line1 := r.ID
		if line1 == "" {
			line1 = r.Target
		}
		b.WriteString(line1)
		b.WriteString(" ")
		b.WriteString(string(r.Status))
		b.WriteString("\n")
		if r.Status == StatusFound {
			b.WriteString(strings.Join(dirBlocks(*r.Listing), "\n"))
		}
	case r.Listings != nil:
		line1 := r.ID
		if line1 == "" {
			line1 = r.Target
		}
		b.WriteString(line1)
		b.WriteString(" ")
		b.WriteString(string(r.Status))
		b.WriteString("\n")
		if r.Status == StatusFound {
			var blocks []string
			for _, listing := range *r.Listings {
				blocks = append(blocks, dirBlocks(listing)...)
			}
			b.WriteString(strings.Join(blocks, "\n"))
		}
	case r.ID != "":
		if r.Status == StatusNotFound {
			b.WriteString(r.ID)
			b.WriteString(" not_found")
			if r.Unit != "" {
				b.WriteString(" (unit ")
				b.WriteString(string(r.Unit))
				b.WriteString(")")
			}
			b.WriteString("\n")
			writeIncompleteLines(&b, r.Incomplete)
			break
		}
		b.WriteString(r.ID)
		b.WriteString(" ")
		b.WriteString(string(r.Status))
		if len(r.Languages) > 0 {
			b.WriteString(" (languages ")
			b.WriteString(strings.Join(r.Languages, ", "))
			b.WriteString(")")
		}
		b.WriteString("\n")
		entries := r.Symbols
		if r.Status == StatusAmbiguous {
			entries = r.Candidates
		}
		for _, sym := range entries {
			writeSymbolLine(&b, sym)
		}
	default:
		b.WriteString(r.Target)
		b.WriteString(" ")
		b.WriteString(string(r.Status))
		b.WriteString("\n")
	}
	return b.String()
}

// writeIncompleteLines writes one line "[incomplete] <path>" to b for each of paths, in order.
func writeIncompleteLines(b *strings.Builder, paths []string) {
	for _, path := range paths {
		b.WriteString("[incomplete] ")
		b.WriteString(path)
		b.WriteString("\n")
	}
}

// RenderExpandText renders a as the lossless text view of one expand answer. Like RenderText, it
// cannot fail and returns no error, and the returned string has no trailing whitespace on any line
// and ends with exactly one "\n". There is no text rendering of a *NotATypeError failure: that case
// takes the error path and produces no payload, exactly as the existing rule that there is no text
// rendering of a failure already covers.
//
// RenderExpandText has five branches:
//
//  1. StatusNotFound — one line: the identifier, a space, "not_found", a space, and "(unit found)"
//     or "(unit not_found)"; then one line "[incomplete] <path>" per path of a.Incomplete.
//  2. StatusFound — one line: the identifier, a space, "found". a.Head is a pointer field; when it
//     is nil — a shape the engine never produces for a found answer, spelled for the same
//     external-caller reason as the resolve renderer's own nil-pointer guards — line 1 is emitted
//     alone, with no head line and no members. Otherwise the head's own symbol line follows, then,
//     only when Members is non-empty, one blank line — the same block separator dirBlocks already
//     uses, so no new marker is invented — followed by one symbol line per member in order.
//  3. StatusMultipart — one line: the identifier, a space, "multipart"; then one symbol line per part in order,
//     and, only when Members is non-empty, one blank line followed by one symbol line per member.
//  4. StatusAmbiguous — one line: the identifier, a space, "ambiguous"; then one symbol line per
//     candidate in order, with no blank line.
//  5. otherwise — a fall-through for any other status value, including the empty status of a zero
//     answer. One line: the identifier,
//     then a space and the status word only when the status is non-empty — the guard that keeps a
//     zero ExpandAnswer's empty identifier and empty status from leaving a dangling space, under the
//     same no-trailing-whitespace invariant the other branches' guards serve. This branch is
//     unreachable for any value the engine produces; it exists because this is an exported renderer
//     an external caller can hand a zero value to, and the invariant must hold for every input.
func RenderExpandText(a ExpandAnswer) string {
	var b strings.Builder
	switch a.Status {
	case StatusNotFound:
		b.WriteString(a.ID)
		b.WriteString(" not_found")
		if a.Unit == StatusFound {
			b.WriteString(" (unit found)")
		} else {
			b.WriteString(" (unit not_found)")
		}
		b.WriteString("\n")
		writeIncompleteLines(&b, a.Incomplete)
	case StatusFound:
		b.WriteString(a.ID)
		b.WriteString(" found\n")
		if a.Head == nil {
			break
		}
		writeSymbolLine(&b, *a.Head)
		if len(a.Members) > 0 {
			b.WriteString("\n")
			for _, m := range a.Members {
				writeSymbolLine(&b, m)
			}
		}
	case StatusMultipart:
		b.WriteString(a.ID)
		b.WriteString(" multipart\n")
		for _, part := range a.Parts {
			writeSymbolLine(&b, part)
		}
		if len(a.Members) > 0 {
			b.WriteString("\n")
			for _, m := range a.Members {
				writeSymbolLine(&b, m)
			}
		}
	case StatusAmbiguous:
		b.WriteString(a.ID)
		b.WriteString(" ambiguous\n")
		for _, c := range a.Candidates {
			writeSymbolLine(&b, c)
		}
	default:
		b.WriteString(a.ID)
		if a.Status != "" {
			b.WriteString(" ")
			b.WriteString(string(a.Status))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// RenderNameText renders r, one glyph-maker prediction, as the lossless text view of a single CLI
// call. Like the other text renderers it cannot fail and returns no error; the returned string has
// no trailing whitespace on any line and ends with exactly one "\n". There is no text rendering of a
// whole batch: this is a CLI view of one result.
//
// RenderNameText has two branches:
//
//  1. r.ID is non-empty — success. One line: r.ID, a space, and the kind. The target is dropped
//     because the existing resolve renderer's success branches already drop it in favour of the id,
//     and for a one-per-call CLI the input is on the command line beside the output.
//  2. otherwise — failure. One line, built from normalizeProse(r.Target) followed by the literal
//     " error" with no trailing space, then — only when r.Reason is non-empty — a space followed by
//     r.Reason, then — only when normalizeProse(r.Error) is non-empty — ": " followed by that
//     normalised message. Spelling the segments this way, rather than as a trailing-space " error ",
//     is what keeps an empty-reason value from emitting trailing whitespace; it is the exact segment
//     split RenderResolveText's own empty-status branch already uses. The same degenerate-value
//     guards apply here: this renderer promises the no-trailing-whitespace invariant for every input,
//     including an externally constructed zero-ish value the facade never produces.
//
// The echoed target goes through normalizeProse too, not only the message: a declaration head
// legitimately spans lines — an ungrouped var's signature is the whole declaration text — so echoing
// it raw would break the one-record-per-line invariant the whole text format rests on. This is not a
// new rule: normalizeProse's own doc comment already states it is applied to every signature before
// printing, and the echoed target is a signature. The JSON view, RenderNameJSON, deliberately keeps
// the byte-verbatim echo with its newlines intact, because a JSON string has no line invariant to
// protect.
func RenderNameText(r NameResult) string {
	var b strings.Builder
	if r.ID != "" {
		b.WriteString(r.ID)
		b.WriteString(" ")
		b.WriteString(string(r.Kind))
		b.WriteString("\n")
		return b.String()
	}
	b.WriteString(normalizeProse(r.Target))
	b.WriteString(" error")
	if r.Reason != "" {
		b.WriteString(" ")
		b.WriteString(r.Reason)
	}
	if msg := normalizeProse(r.Error); msg != "" {
		b.WriteString(": ")
		b.WriteString(msg)
	}
	b.WriteString("\n")
	return b.String()
}

// writeFileForm writes the file-form block: joinRel(a.Dir, fe.Name), then " (package <Package>,
// <Language>)" under the same presence rules writePackageParen applies — these are the enclosing
// directory's own facts, taken from a, not from the entry — then the entry's tags, then ": " +
// normalizeProse(fe.Header) when the header is non-empty, then the entry's symbol lines. fe is
// a.Files[0]. When a.Files is empty — which the engine never produces for a file target —
// writeFileForm emits the directory form's line 1 alone rather than panicking.
func writeFileForm(b *strings.Builder, a DirAnswer) {
	if len(a.Files) == 0 {
		writeDirLine1(b, a)
		return
	}
	fe := a.Files[0]
	b.WriteString(joinRel(a.Dir, fe.Name))
	writePackageParen(b, a.Package, a.Language)
	b.WriteString(fileTags(fe))
	if fe.Header != "" {
		b.WriteString(": ")
		b.WriteString(normalizeProse(fe.Header))
	}
	b.WriteString("\n")
	writeSymbolLines(b, fe)
}
