// csharpif.go blanks preprocessor directives in the copy of a C# source the grammar parses.
// The C# grammar takes a conditional block only around whole constructs, such as a declaration or a statement.
// It takes most other directives only when a line break follows them.

package treesitter

import (
	"bytes"
	"slices"
)

// csharpModifiers are the words before a declaration, outside its parameter list, that take no part in its name.
var csharpModifiers = map[string]bool{
	"public": true, "private": true, "protected": true, "internal": true, "file": true,
	"abstract": true, "sealed": true, "virtual": true, "override": true, "new": true, "partial": true,
	"readonly": true, "const": true, "volatile": true, "required": true, "ref": true,
	"unsafe": true, "extern": true, "async": true,
}

// csharpBlock is the kind of block a brace opens, which decides what a conditional directive in it may split.
type csharpBlock int

const (
	// csharpCodeBlock is a block that declares no member, such as a method body or an accessor list.
	csharpCodeBlock csharpBlock = iota
	// csharpDeclarationBlock is the file, a namespace body or the body of a type other than an enum.
	csharpDeclarationBlock
	// csharpEnumBlock is the body of an enum.
	csharpEnumBlock
)

// csharpTypeKeywords maps each word that heads a declaration with a body of declarations to the kind of that body.
var csharpTypeKeywords = map[string]csharpBlock{
	"namespace": csharpDeclarationBlock,
	"class":     csharpDeclarationBlock,
	"struct":    csharpDeclarationBlock,
	"interface": csharpDeclarationBlock,
	"record":    csharpDeclarationBlock,
	"enum":      csharpEnumBlock,
}

// csharpHeader is how far a scan has come into the declaration it stands in.
// Its zero value stands between two declarations.
type csharpHeader struct {
	// started reports that a token of the declaration was read, and named that one outside its leading attributes was.
	started, named bool
	// attribute reports that the scan is inside a leading attribute list, and attributes counts those it is past.
	attribute  bool
	attributes int
	// global reports that the attribute list the scan is inside targets the assembly or the module.
	// Such a list is a whole construct of its own, so it starts no declaration.
	global bool
	// tail reports that the name and parameters are behind the scan: a base list, a constraint or a value has begun.
	// A comma after a value ends the tail, since another declarator may follow.
	tail bool
	// value reports that the declaration holds an initializer or an expression body, which runs to a semicolon.
	value bool
	// depth counts the open parentheses and brackets.
	depth int
	// opens is the kind of block the declaration's brace opens.
	opens csharpBlock
}

// csharpFrame is one open block and the header of the declaration its brace interrupted.
type csharpFrame struct {
	block  csharpBlock
	header csharpHeader
}

// csharpPosition is where in the nesting of declarations a scan stands.
// Its zero value is the start of a file.
type csharpPosition struct {
	frames []csharpFrame
	header csharpHeader
	// enumCommas counts the commas read between enum members, and takes no part in where the scan stands.
	enumCommas int
}

// block returns the kind of the innermost open block.
func (p csharpPosition) block() csharpBlock {
	if len(p.frames) == 0 {
		return csharpDeclarationBlock
	}
	return p.frames[len(p.frames)-1].block
}

// clone returns a copy of p that shares no memory with it.
func (p csharpPosition) clone() csharpPosition {
	p.frames = slices.Clone(p.frames)
	return p
}

// equal reports whether p and q are the same position.
func (p csharpPosition) equal(q csharpPosition) bool {
	return p.header == q.header && slices.Equal(p.frames, q.frames)
}

// betweenDeclarations reports whether p stands between two declarations or two enum members.
func (p csharpPosition) betweenDeclarations() bool {
	return p.block() != csharpCodeBlock && p.header == csharpHeader{}
}

// addsOneAttributeList reports whether the scan from p to q read at most one whole, leading attribute list.
// It reports false when p stands past the declaration's first token outside its attributes.
func (p csharpPosition) addsOneAttributeList(q csharpPosition) bool {
	return p.block() != csharpCodeBlock && slices.Equal(p.frames, q.frames) &&
		!p.header.named && !q.header.named && q.header.depth == 0 && q.header.attributes <= p.header.attributes+1
}

// followsAttributeLists reports whether p stands after whole attribute lists and before the rest of their declaration.
func (p csharpPosition) followsAttributeLists() bool {
	h := p.header
	return p.block() == csharpDeclarationBlock && h.attributes > 0 && !h.named && !h.attribute && h.depth == 0
}

// advance moves p past the token text.
// It reports whether the token helps name a declaration, as a part of its type, its name or its parameters.
func (p *csharpPosition) advance(text string) bool {
	switch {
	case text == "{":
		p.open()
		return false
	case text == "}":
		p.close()
		return false
	case p.block() == csharpCodeBlock:
		return false
	case p.header.depth == 0 && (text == ";" || text == "," && p.block() == csharpEnumBlock):
		if text == "," {
			p.enumCommas++
		}
		p.header = csharpHeader{}
		return false
	}
	return p.header.advance(text)
}

// open moves p into the block a brace opens.
func (p *csharpPosition) open() {
	opened := csharpCodeBlock
	if p.header.depth == 0 {
		opened = p.header.opens
	}
	p.frames = append(p.frames, csharpFrame{block: opened, header: p.header})
	p.header = csharpHeader{}
}

// close moves p out of the innermost open block.
// The brace ends the declaration that opened the block, unless the block stood inside parentheses or a value.
func (p *csharpPosition) close() {
	if len(p.frames) == 0 {
		return
	}
	last := len(p.frames) - 1
	p.header = p.frames[last].header
	p.frames = p.frames[:last]
	if p.header.depth == 0 && !p.header.value {
		p.header = csharpHeader{}
	}
}

// advance moves h past the token text, which is no brace and does not end the declaration.
// It reports whether the token helps name the declaration.
func (h *csharpHeader) advance(text string) bool {
	h.started = true
	if text == "[" && h.depth == 0 && !h.named {
		h.attribute = true
	}
	inAttribute := h.attribute
	if !inAttribute {
		h.named = true
	}
	switch text {
	case "(", "[":
		h.depth++
	case ")", "]":
		h.depth = max(h.depth-1, 0)
		if h.depth == 0 && h.attribute {
			h.attribute = false
			h.attributes++
			if h.global {
				*h = csharpHeader{}
			}
		}
	case "assembly", "module":
		if h.attribute && h.depth == 1 {
			h.global = true
		}
	case "in", "out":
		if h.depth == 0 {
			// Outside parentheses these state a type parameter's variance, which no name carries.
			return false
		}
	}
	if h.depth == 0 && h.value && text == "," {
		h.tail = false
	}
	if h.depth == 0 && !h.tail {
		switch text {
		case "=", "=>":
			h.tail, h.value = true, true
		case ":", "where":
			h.tail = true
		}
		if block, ok := csharpTypeKeywords[text]; ok {
			h.opens = block
		}
	}
	return !inAttribute && !h.tail && (h.depth > 0 || !csharpModifiers[text])
}

// csharpRewriter blanks directives in a copy of a C# source.
type csharpRewriter struct {
	src    []byte
	tokens []csharpToken
	// copied is the rewritten copy, nil until something is blanked.
	copied []byte
	// lost reports that a branch was blanked, or two were joined, where the alternatives may declare different names.
	lost bool
}

// rewriteCSharpDirectives returns src with the directives the C# grammar cannot parse blanked by spaces,
// so every byte offset and line of the copy matches src.
//
// A conditional block stays whole when each branch holds whole declarations, or at most one attribute list.
// So does one between two enum members whose branches each hold at most one whole member with no comma after it.
// Any other between whole enum members loses its directives and keeps every branch.
// One after an attribute list whose branches hold whole declarations does too.
// Any other, such as one inside a method body, loses its directives and every branch but the first.
// lost reports that such a block reaches into a declaration's type, name or parameters,
// so a declaration of src may be missing from the copy.
//
// It returns nil when it blanks nothing.
func rewriteCSharpDirectives(src []byte) (rewritten []byte, lost bool) {
	if !bytes.Contains(src, []byte("#")) {
		return nil, false
	}
	r := &csharpRewriter{src: src, tokens: scanCSharp(src)}
	r.scan(0, csharpPosition{})
	if last := len(r.tokens) - 1; last >= 0 {
		// The grammar ends every directive but a conditional one with a line break, which the last line of a file may lack.
		if t := r.tokens[last]; t.directive != "" && !csharpConditional[t.directive] && t.end == len(src) {
			r.blank(t.start, t.end)
		}
	}
	return r.copied, r.lost
}

// csharpConditional holds the directives that make up a conditional block.
var csharpConditional = map[string]bool{"if": true, "elif": true, "else": true, "endif": true}

// blank overwrites the bytes from start to end with spaces, line breaks excepted.
func (r *csharpRewriter) blank(start, end int) {
	if r.copied == nil {
		r.copied = bytes.Clone(r.src)
	}
	for i := start; i < end; i++ {
		if r.copied[i] != '\n' && r.copied[i] != '\r' {
			r.copied[i] = ' '
		}
	}
}

// scan reads the tokens from index i on, starting at position p, and rewrites every conditional block it meets.
// It stops at the end of the source, or at the directive that ends the branch it started in.
// It returns the index and position it stopped at, and whether a token it read helps name a declaration.
func (r *csharpRewriter) scan(i int, p csharpPosition) (int, csharpPosition, bool) {
	names := false
	for i < len(r.tokens) {
		t := r.tokens[i]
		switch {
		case t.directive == "if":
			var blockNames bool
			i, p, blockNames = r.conditional(i, p)
			names = names || blockNames
			continue
		case csharpConditional[t.directive]:
			return i, p, names
		case t.directive == "":
			names = p.advance(t.text) || names
		}
		i++
	}
	return i, p, names
}

// conditional rewrites the conditional block that opens at token i, met at position p.
// It returns the index after the block and the position the first branch ends at.
// names reports whether a token of the block helps name a declaration.
// A block with no #endif stays as it is.
func (r *csharpRewriter) conditional(i int, p csharpPosition) (after int, first csharpPosition, names bool) {
	var directives []csharpToken
	whole, attributes := p.betweenDeclarations(), true
	// single holds while every branch leaves at most one enum member, with no comma.
	single := p.block() == csharpEnumBlock && p.header == csharpHeader{}
	// completes holds while every branch completes the declaration of the attribute lists before the block, or adds nothing.
	// completed reports that one branch completes it.
	completes, completed := p.followsAttributeLists(), false
	for {
		directives = append(directives, r.tokens[i])
		if r.tokens[i].directive == "endif" {
			i++
			break
		}
		end, position, branchNames := r.scan(i+1, p.clone())
		if len(directives) == 1 {
			first = position
		}
		whole = whole && position.equal(p)
		attributes = attributes && p.addsOneAttributeList(position)
		sameFrames := slices.Equal(p.frames, position.frames)
		single = single && sameFrames && position.enumCommas == p.enumCommas && position.header.depth == 0
		done := position.header == csharpHeader{}
		completes = completes && sameFrames && (done || position.header == p.header)
		completed = completed || done
		names = names || branchNames
		if end == len(r.tokens) {
			return end, first, names
		}
		i = end
	}

	// A completed declaration resets the attribute count, so this is told apart before the attribute case.
	keepsAll := completes && completed
	// A member the branches leave open, such as one whose value follows the block, is not whole.
	single = single && (i == len(r.tokens) || r.tokens[i].directive != "" || r.tokens[i].text == "," || r.tokens[i].text == "}")
	if !keepsAll && (whole && p.block() == csharpDeclarationBlock || !whole && (attributes || single)) {
		return i, first, names
	}
	for _, directive := range directives {
		r.blank(directive.start, directive.end)
	}
	if !whole && !keepsAll {
		r.lost = r.lost || names
		if len(directives) > 2 {
			r.blank(directives[1].end, directives[len(directives)-1].start)
		}
	}
	return i, first, names
}
