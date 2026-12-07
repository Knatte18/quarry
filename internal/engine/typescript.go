// typescript.go implements the TypeScript Strategy and the choice of grammar a TypeScript file is parsed with.
// The strategy extracts the declarations of a file and of its namespaces,
// and the members of their classes, interfaces and enums.
// It marks the declarations of one name that merge into one symbol as parts.
// It decides which parse errors leave a file's symbols complete.
// It registers itself under the canonical language name "typescript" from this file's own init.

package engine

import (
	"path/filepath"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"

	"github.com/Knatte18/quarry/glyph"
)

// typeScriptTSXGrammar is the name of the grammar a .tsx file is parsed with.
const typeScriptTSXGrammar = "tsx"

// TypeScriptGrammar returns the name of the grammar the TypeScript file named name is parsed with:
// "tsx" for a .tsx file, in any letter case, and "typescript" for every other.
// The TSX grammar reads <T>x as JSX, so a file of any other extension must not go through it.
func TypeScriptGrammar(name string) string {
	if strings.EqualFold(filepath.Ext(name), ".tsx") {
		return typeScriptTSXGrammar
	}
	return string(glyph.TypeScript)
}

// grammarFor returns the name of the grammar a file named name, of the language lang, is parsed with.
func grammarFor(lang, name string) string {
	if lang == string(glyph.TypeScript) {
		return TypeScriptGrammar(name)
	}
	return lang
}

// typeScriptStrategy implements Strategy for TypeScript source parsed by the linked tree-sitter-typescript grammars.
type typeScriptStrategy struct{}

func init() {
	Register(typeScriptStrategy{})
}

// Language implements Strategy by returning "typescript".
func (typeScriptStrategy) Language() string {
	return string(glyph.TypeScript)
}

// typeScriptWalker accumulates the symbols and dropped ids of one Symbols call.
type typeScriptWalker struct {
	unit    string
	src     []byte
	symbols []Symbol
	// parts holds the merge facts of each symbol, index for index.
	parts   []typeScriptPart
	dropped []DroppedSymbol
}

// typeScriptForm is the form of a glyphed declaration, which decides what other declarations of its name it merges with.
type typeScriptForm int

// The forms of glyphed TypeScript declarations.
const (
	// typeScriptScope is the owner form of a statement of the file or of a namespace body, and no declaration's form.
	typeScriptScope typeScriptForm = iota
	typeScriptClass
	typeScriptInterface
	typeScriptEnum
	typeScriptAlias
	typeScriptNamespace
	// typeScriptFunctionSignature is a function declared with no body, an overload signature or an ambient function.
	typeScriptFunctionSignature
	// typeScriptFunction is a function declared with a body, an implementation.
	typeScriptFunction
	// typeScriptDeclarator is one declarator of a const, let or var statement.
	typeScriptDeclarator
	// typeScriptMethodSignature is a method or constructor declared with no body.
	typeScriptMethodSignature
	// typeScriptMethod is a class method or constructor declared with a body.
	typeScriptMethod
	typeScriptGetter
	typeScriptSetter
	typeScriptField
	typeScriptPropertySignature
	typeScriptEnumMember
)

// typeScriptOwner is the class, interface or enum declaration whose body holds a member.
// Its zero value, of form typeScriptScope, owns a statement of the file or of a namespace body.
type typeScriptOwner struct {
	form typeScriptForm
	// start is the declaration's first byte, which tells apart two declarations of one owner name.
	start uint
}

// typeScriptPart is what deciding whether several declarations of one name merge reads of each of them.
type typeScriptPart struct {
	form  typeScriptForm
	owner typeScriptOwner
}

// typeScriptDeclaration is one declaration that gets a glyph, read before it is minted.
type typeScriptDeclaration struct {
	kind   Kind
	owners []string
	name   string
	// start is the node whose first byte opens the declaration:
	// the statement holding it, a member's first decorator, or a later declarator's name.
	start *ts.Node
	// node is the declaration itself, whose last byte ends it.
	node *ts.Node
	// headEnd is the byte the head ends at, and headEndLine the line that byte sits on.
	headEnd     uint
	headEndLine int
	// keywords opens a later declarator's head: its statement's export, declare and const, let or var keywords.
	keywords string
	// docAnchor is the node a doc comment sits directly above, or nil for a declaration that takes none.
	docAnchor *ts.Node
	part      typeScriptPart
}

// Symbols implements Strategy.
// It mints one Symbol for every declaration that is a direct statement of the file or of a namespace body,
// looking through export and declare,
// and for every member of the classes, interfaces and enums those declare.
// Every symbol's unit is unit, the file's repository-relative path.
// Classes, interfaces, type aliases, enums and namespaces are kind type; a dotted namespace A.B mints both A and A.B.
// Functions and function signatures are kind function, and so is a declarator whose value is a function or arrow function.
// Any other declarator is kind const for const and var for let and var.
// Class and interface methods are kind method, a class constructor is kind constructor,
// get and set accessors and interface property signatures are kind property, class fields are kind field,
// and enum members are kind const.
//
// No body is descended into except a namespace's: a declaration inside a function, a method or a block such as an if is never minted.
// Destructuring declarators, class and object expressions' members, object type members,
// call, construct and index signatures, constructor parameter properties, members named by a private name,
// a computed key, a string or a number, an anonymous export default,
// and declare module "x" and declare global blocks are never minted.
//
// A span opens at the statement's first decorator, export or declare keyword, or a member's first decorator,
// and a later declarator of a statement declaring several opens at its own name.
// A /** */ comment directly above the span is the symbol's doc and moves its start up to the comment.
// The head runs from the span's first byte through the signature, up to a body or a non-function initializer.
//
// Several declarations of one glyph in the file are parts of one symbol when TypeScript merges them:
// overload signatures with at most one implementation, a get and a set accessor,
// several declarations of one interface, namespace or enum,
// one class with interfaces and namespaces, a function's overloads or an enum with namespaces,
// one interface or type alias with namespaces, and one declarator beside one type alias or interfaces.
// Members merge as overloads, as accessors, as property signatures in several parts of a merged interface,
// or as one member of a class beside one member of the interfaces merged with it.
// A member merges only when its owner is declared once or its owner's declarations merge too.
// Every such declaration after the first is marked Part; any other set of several declarations is not.
//
// An id that fails glyph.Parse is left out of the symbol slice and reported in the dropped list.
// With unit "" every id fails.
func (typeScriptStrategy) Symbols(unit string, root *ts.Node, src []byte) ([]Symbol, []DroppedSymbol) {
	w := &typeScriptWalker{unit: unit, src: src, symbols: make([]Symbol, 0)}
	w.walkStatements(root, nil)
	w.markParts()
	return w.symbols, w.dropped
}

// markParts marks as a part every declaration after the first of a name whose declarations in the file merge into one symbol.
// A member is never marked when its owner is declared several times without merging.
func (w *typeScriptWalker) markParts() {
	byID := make(map[string][]int)
	for i, sym := range w.symbols {
		byID[sym.ID] = append(byID[sym.ID], i)
	}
	merges := make(map[string]bool)
	for id, indices := range byID {
		if len(indices) < 2 {
			continue
		}
		parts := make([]typeScriptPart, len(indices))
		for j, i := range indices {
			parts[j] = w.parts[i]
		}
		merges[id] = typeScriptMerges(parts)
	}
	for id, indices := range byID {
		if !merges[id] {
			continue
		}
		if w.parts[indices[0]].owner.form != typeScriptScope {
			if ownerMerges, declaredSeveralTimes := merges[w.ownerID(indices[0])]; declaredSeveralTimes && !ownerMerges {
				continue
			}
		}
		for _, i := range indices[1:] {
			w.symbols[i].Part = true
		}
	}
}

// ownerID returns the id of the declaration that owns the member symbol i.
func (w *typeScriptWalker) ownerID(i int) string {
	g := w.symbols[i].Glyph
	last := len(g.Owner) - 1
	owner := glyph.Glyph{Lang: glyph.TypeScript, Unit: g.Unit, Name: g.Owner[last]}
	if last > 0 {
		owner.Owner = append([]string(nil), g.Owner[:last]...)
	}
	return owner.String()
}

// typeScriptMerges reports whether parts, several declarations of one glyph in one file, merge into one symbol.
func typeScriptMerges(parts []typeScriptPart) bool {
	statements := 0
	for _, p := range parts {
		if p.owner.form == typeScriptScope {
			statements++
		}
	}
	switch statements {
	case len(parts):
		return typeScriptStatementsMerge(parts)
	case 0:
		return typeScriptMembersMerge(parts)
	default:
		return false
	}
}

// typeScriptFormCounts counts declarations by form.
type typeScriptFormCounts map[typeScriptForm]int

// countTypeScriptForms counts parts by form.
func countTypeScriptForms(parts []typeScriptPart) typeScriptFormCounts {
	counts := make(typeScriptFormCounts)
	for _, p := range parts {
		counts[p.form]++
	}
	return counts
}

// only reports whether every counted declaration has one of forms.
func (c typeScriptFormCounts) only(forms ...typeScriptForm) bool {
	allowed := 0
	for _, form := range forms {
		allowed += c[form]
	}
	total := 0
	for _, n := range c {
		total += n
	}
	return allowed == total
}

// typeScriptStatementsMerge reports whether parts, statements of the file or of namespace bodies, merge into one symbol.
func typeScriptStatementsMerge(parts []typeScriptPart) bool {
	c := countTypeScriptForms(parts)
	switch {
	case c[typeScriptClass] == 1:
		return c.only(typeScriptClass, typeScriptInterface, typeScriptNamespace)
	case c[typeScriptFunctionSignature]+c[typeScriptFunction] > 0:
		return c[typeScriptFunction] <= 1 && c.only(typeScriptFunctionSignature, typeScriptFunction, typeScriptNamespace)
	case c[typeScriptEnum] > 0:
		return c.only(typeScriptEnum, typeScriptNamespace)
	case c[typeScriptDeclarator] == 1:
		return c.only(typeScriptDeclarator, typeScriptAlias, typeScriptInterface) && (c[typeScriptAlias] == 1) != (c[typeScriptInterface] > 0)
	case c[typeScriptAlias] == 1:
		return c.only(typeScriptAlias, typeScriptNamespace)
	case c[typeScriptInterface] > 0:
		return c.only(typeScriptInterface, typeScriptNamespace)
	default:
		return c.only(typeScriptNamespace)
	}
}

// typeScriptMembersMerge reports whether parts, members of classes, interfaces or enums, merge into one member.
// The class members must sit in one class declaration; enum members never merge.
func typeScriptMembersMerge(parts []typeScriptPart) bool {
	var inClass, inInterface []typeScriptPart
	for _, p := range parts {
		switch p.owner.form {
		case typeScriptClass:
			if len(inClass) > 0 && inClass[0].owner.start != p.owner.start {
				return false
			}
			inClass = append(inClass, p)
		case typeScriptInterface:
			inInterface = append(inInterface, p)
		default:
			return false
		}
	}
	if len(inClass) > 0 && len(inInterface) > 0 {
		return typeScriptOneMember(inClass) && typeScriptOneMember(inInterface)
	}
	return typeScriptOneMember(parts)
}

// typeScriptOneMember reports whether parts, declarations of one name in one class or in merged interfaces, are one member:
// a single declaration, overload signatures with at most one implementation, at most one get and one set accessor,
// or property signatures each in its own part of a merged interface.
func typeScriptOneMember(parts []typeScriptPart) bool {
	if len(parts) == 1 {
		return true
	}
	c := countTypeScriptForms(parts)
	switch {
	case c.only(typeScriptMethodSignature, typeScriptMethod):
		return c[typeScriptMethod] <= 1
	case c.only(typeScriptGetter, typeScriptSetter):
		return c[typeScriptGetter] <= 1 && c[typeScriptSetter] <= 1
	case c.only(typeScriptPropertySignature):
		owners := make(map[uint]bool, len(parts))
		for _, p := range parts {
			if owners[p.owner.start] {
				return false
			}
			owners[p.owner.start] = true
		}
		return true
	default:
		return false
	}
}

// walkStatements mints the declarations among the statements of block, which is the file or a namespace body.
// owners is the owner chain of the namespace, nil at file level.
func (w *typeScriptWalker) walkStatements(block *ts.Node, owners []string) {
	for i := uint(0); i < block.NamedChildCount(); i++ {
		statement := block.NamedChild(i)
		declaration, keywords := typeScriptUnwrap(statement)
		if declaration == nil {
			continue
		}
		w.declare(statement, declaration, owners, keywords)
	}
}

// typeScriptUnwrap returns the declaration statement holds, looking through export and declare,
// and through the expression statement a file-level namespace parses as.
// It also returns the export and declare keywords it looked through, in source order.
// It returns nil for a statement wrapping no declaration, such as an anonymous export default or a re-export.
// Any other statement is returned unchanged, for the caller to mint nothing from.
func typeScriptUnwrap(statement *ts.Node) (*ts.Node, []string) {
	var keywords []string
	n := statement
	for n != nil {
		switch n.Kind() {
		case "export_statement":
			keywords = append(keywords, "export")
			n = n.ChildByFieldName("declaration")
		case "ambient_declaration":
			keywords = append(keywords, "declare")
			n = firstNamedNonComment(n)
		case "expression_statement":
			if inner := firstNamedNonComment(n); inner != nil && inner.Kind() == "internal_module" {
				return inner, keywords
			}
			return nil, nil
		default:
			return n, keywords
		}
	}
	return nil, nil
}

// firstNamedNonComment returns n's first named child that is not a comment, or nil when it has none.
func firstNamedNonComment(n *ts.Node) *ts.Node {
	for i := uint(0); i < n.NamedChildCount(); i++ {
		if child := n.NamedChild(i); child.Kind() != "comment" {
			return child
		}
	}
	return nil
}

// declare mints the declaration that statement holds, and the members or statements it opens.
// keywords are the export and declare keywords statement wraps declaration in.
func (w *typeScriptWalker) declare(statement, declaration *ts.Node, owners []string, keywords []string) {
	switch declaration.Kind() {
	case "class_declaration", "abstract_class_declaration":
		if name, body := w.declareStatement(KindType, typeScriptClass, statement, declaration, owners); body != nil {
			w.walkClassBody(body, typeScriptChain(owners, name), typeScriptOwner{form: typeScriptClass, start: declaration.StartByte()})
		}
	case "interface_declaration":
		if name, body := w.declareStatement(KindType, typeScriptInterface, statement, declaration, owners); body != nil {
			w.walkInterfaceBody(body, typeScriptChain(owners, name), typeScriptOwner{form: typeScriptInterface, start: declaration.StartByte()})
		}
	case "enum_declaration":
		if name, body := w.declareStatement(KindType, typeScriptEnum, statement, declaration, owners); body != nil {
			w.walkEnumBody(body, typeScriptChain(owners, name), typeScriptOwner{form: typeScriptEnum, start: declaration.StartByte()})
		}
	case "type_alias_declaration":
		w.declareStatement(KindType, typeScriptAlias, statement, declaration, owners)
	case "function_declaration", "generator_function_declaration":
		w.declareStatement(KindFunction, typeScriptFunction, statement, declaration, owners)
	case "function_signature":
		w.declareStatement(KindFunction, typeScriptFunctionSignature, statement, declaration, owners)
	case "internal_module", "module":
		w.declareNamespace(statement, declaration, owners)
	case "lexical_declaration", "variable_declaration":
		w.declareVariables(statement, declaration, owners, keywords)
	}
}

// typeScriptChain returns a new owner chain: owners followed by name.
func typeScriptChain(owners []string, name string) []string {
	return append(append([]string(nil), owners...), name)
}

// declareStatement mints the named declaration statement holds, whose head runs up to its body.
// It returns the declaration's name and body, or "" and nil when it has no name to mint.
func (w *typeScriptWalker) declareStatement(kind Kind, form typeScriptForm, statement, declaration *ts.Node, owners []string) (string, *ts.Node) {
	nameNode := declaration.ChildByFieldName("name")
	if nameNode == nil {
		return "", nil
	}
	name := NodeText(nameNode, w.src)
	body := declaration.ChildByFieldName("body")
	headEnd, headEndLine := typeScriptBodyHeadEnd(declaration, body)
	w.mint(typeScriptDeclaration{
		kind: kind, owners: owners, name: name,
		start: statement, node: declaration,
		headEnd: headEnd, headEndLine: headEndLine,
		docAnchor: statement,
		part:      typeScriptPart{form: form},
	})
	return name, body
}

// declareNamespace mints a namespace or module named by an identifier or a dotted name, and walks its body.
// A dotted name A.B mints A and then A.B, both spanning the whole statement, and its body's owners are A and B.
// A module named by a string, an ambient module, is never minted, and nor is anything inside it.
func (w *typeScriptWalker) declareNamespace(statement, declaration *ts.Node, owners []string) {
	nameNode := declaration.ChildByFieldName("name")
	if nameNode == nil || nameNode.Kind() == "string" {
		return
	}
	body := declaration.ChildByFieldName("body")
	headEnd, headEndLine := typeScriptBodyHeadEnd(declaration, body)
	chain := owners
	for _, name := range typeScriptDottedName(nameNode, w.src) {
		w.mint(typeScriptDeclaration{
			kind: KindType, owners: chain, name: name,
			start: statement, node: declaration,
			headEnd: headEnd, headEndLine: headEndLine,
			docAnchor: statement,
			part:      typeScriptPart{form: typeScriptNamespace},
		})
		chain = typeScriptChain(chain, name)
	}
	if body != nil {
		w.walkStatements(body, chain)
	}
}

// typeScriptDottedName returns the components of a namespace name, outermost first.
func typeScriptDottedName(n *ts.Node, src []byte) []string {
	switch n.Kind() {
	case "identifier", "property_identifier":
		return []string{NodeText(n, src)}
	}
	var components []string
	for i := uint(0); i < n.NamedChildCount(); i++ {
		if child := n.NamedChild(i); child.Kind() != "comment" {
			components = append(components, typeScriptDottedName(child, src)...)
		}
	}
	return components
}

// declareVariables mints every declarator of a const, let or var statement whose name is an identifier.
// The first declarator opens at the statement; each later one opens at its own name,
// and its head starts with the statement's keywords so it reads as a declaration of its own.
func (w *typeScriptWalker) declareVariables(statement, declaration *ts.Node, owners []string, keywords []string) {
	keyword := "var"
	if kind := declaration.ChildByFieldName("kind"); kind != nil {
		keyword = NodeText(kind, w.src)
	}
	valueKind := KindVar
	if keyword == "const" {
		valueKind = KindConst
	}
	prefix := strings.Join(append(append([]string(nil), keywords...), keyword), " ") + " "

	first := true
	for i := uint(0); i < declaration.NamedChildCount(); i++ {
		declarator := declaration.NamedChild(i)
		if declarator.Kind() != "variable_declarator" {
			continue
		}
		isFirst := first
		first = false
		nameNode := declarator.ChildByFieldName("name")
		if nameNode == nil || nameNode.Kind() != "identifier" {
			continue
		}
		kind := valueKind
		if typeScriptIsFunction(declarator.ChildByFieldName("value")) {
			kind = KindFunction
		}
		headEnd, headEndLine := typeScriptInitializedHeadEnd(declarator)
		d := typeScriptDeclaration{
			kind: kind, owners: owners, name: NodeText(nameNode, w.src),
			node: declarator, headEnd: headEnd, headEndLine: headEndLine,
			part: typeScriptPart{form: typeScriptDeclarator},
		}
		if isFirst {
			d.start = statement
			d.docAnchor = statement
		} else {
			d.start = nameNode
			d.keywords = prefix
		}
		w.mint(d)
	}
}

// typeScriptIsFunction reports whether value is a function expression, a generator function or an arrow function.
func typeScriptIsFunction(value *ts.Node) bool {
	if value == nil {
		return false
	}
	switch value.Kind() {
	case "arrow_function", "function_expression", "generator_function":
		return true
	}
	return false
}

// walkClassBody mints the methods, constructors, accessors and fields of a class body.
// owner is the class declaration holding body.
// A method's decorators are siblings before it in the body, so the first of them opens its span.
func (w *typeScriptWalker) walkClassBody(body *ts.Node, owners []string, owner typeScriptOwner) {
	var decorator *ts.Node
	for i := uint(0); i < body.NamedChildCount(); i++ {
		member := body.NamedChild(i)
		switch member.Kind() {
		case "comment":
			continue
		case "decorator":
			if decorator == nil {
				decorator = member
			}
			continue
		case "method_definition", "method_signature", "abstract_method_signature":
			start := member
			if decorator != nil {
				start = decorator
			}
			w.declareMethod(member, start, owners, owner)
		case "public_field_definition":
			w.declareMember(KindField, typeScriptField, member, owners, owner)
		}
		decorator = nil
	}
}

// walkInterfaceBody mints the method and property signatures of an interface body.
// owner is the interface declaration holding body.
func (w *typeScriptWalker) walkInterfaceBody(body *ts.Node, owners []string, owner typeScriptOwner) {
	for i := uint(0); i < body.NamedChildCount(); i++ {
		member := body.NamedChild(i)
		switch member.Kind() {
		case "method_signature":
			w.declareMethod(member, member, owners, owner)
		case "property_signature":
			w.declareMember(KindProperty, typeScriptPropertySignature, member, owners, owner)
		}
	}
}

// walkEnumBody mints the members of an enum body.
// owner is the enum declaration holding body.
func (w *typeScriptWalker) walkEnumBody(body *ts.Node, owners []string, owner typeScriptOwner) {
	for i := uint(0); i < body.NamedChildCount(); i++ {
		member := body.NamedChild(i)
		switch member.Kind() {
		case "property_identifier":
			headEnd, headEndLine := typeScriptBodyHeadEnd(member, nil)
			w.mint(typeScriptDeclaration{
				kind: KindConst, owners: owners, name: NodeText(member, w.src),
				start: member, node: member,
				headEnd: headEnd, headEndLine: headEndLine,
				docAnchor: member,
				part:      typeScriptPart{form: typeScriptEnumMember, owner: owner},
			})
		case "enum_assignment":
			w.declareMember(KindConst, typeScriptEnumMember, member, owners, owner)
		}
	}
}

// declareMethod mints a method, constructor or accessor of a class or interface, named by an identifier.
// start is the node opening its span: its first decorator, or member itself.
// owner is the class or interface declaration holding member.
// A get or set accessor is kind property, and in a class a member named constructor is kind constructor.
func (w *typeScriptWalker) declareMethod(member, start *ts.Node, owners []string, owner typeScriptOwner) {
	nameNode := member.ChildByFieldName("name")
	if nameNode == nil || nameNode.Kind() != "property_identifier" {
		return
	}
	name := NodeText(nameNode, w.src)
	kind := KindMethod
	form := typeScriptMethodSignature
	if member.Kind() == "method_definition" {
		form = typeScriptMethod
	}
	switch accessor := typeScriptAccessor(member, nameNode); {
	case accessor == "get":
		kind, form = KindProperty, typeScriptGetter
	case accessor == "set":
		kind, form = KindProperty, typeScriptSetter
	case owner.form == typeScriptClass && name == "constructor":
		kind = KindConstructor
	}
	headEnd, headEndLine := typeScriptBodyHeadEnd(member, member.ChildByFieldName("body"))
	w.mint(typeScriptDeclaration{
		kind: kind, owners: owners, name: name,
		start: start, node: member,
		headEnd: headEnd, headEndLine: headEndLine,
		docAnchor: start,
		part:      typeScriptPart{form: form, owner: owner},
	})
}

// typeScriptAccessor returns the get or set keyword member carries before its name, or "" when it carries neither.
func typeScriptAccessor(member, nameNode *ts.Node) string {
	for i := uint(0); i < member.ChildCount(); i++ {
		child := member.Child(i)
		if child.StartByte() >= nameNode.StartByte() {
			return ""
		}
		if !child.IsNamed() && (child.Kind() == "get" || child.Kind() == "set") {
			return child.Kind()
		}
	}
	return ""
}

// declareMember mints a class field, an interface property signature or an enum member named by an identifier.
// owner is the class, interface or enum declaration holding member.
// Its head never takes in a non-function initializer.
func (w *typeScriptWalker) declareMember(kind Kind, form typeScriptForm, member *ts.Node, owners []string, owner typeScriptOwner) {
	nameNode := member.ChildByFieldName("name")
	if nameNode == nil || nameNode.Kind() != "property_identifier" {
		return
	}
	headEnd, headEndLine := typeScriptInitializedHeadEnd(member)
	w.mint(typeScriptDeclaration{
		kind: kind, owners: owners, name: NodeText(nameNode, w.src),
		start: member, node: member,
		headEnd: headEnd, headEndLine: headEndLine,
		docAnchor: member,
		part:      typeScriptPart{form: form, owner: owner},
	})
}

// typeScriptBodyHeadEnd returns where the head of declaration ends: at the start of body, or at its own end when it has none.
func typeScriptBodyHeadEnd(declaration, body *ts.Node) (uint, int) {
	if body != nil {
		line, _ := Line(body)
		return body.StartByte(), line
	}
	_, line := Line(declaration)
	return declaration.EndByte(), line
}

// typeScriptInitializedHeadEnd returns where the head of n ends, n being a declarator, field or enum member that may carry an initializer.
// A function value's head runs through the function's parameters and return type, up to its body.
// Any other initializer is never part of the head, which ends before the "=".
// With no initializer the head is the whole of n.
func typeScriptInitializedHeadEnd(n *ts.Node) (uint, int) {
	value := n.ChildByFieldName("value")
	if value == nil {
		return typeScriptBodyHeadEnd(n, nil)
	}
	if typeScriptIsFunction(value) {
		if body := value.ChildByFieldName("body"); body != nil {
			return typeScriptBodyHeadEnd(n, body)
		}
	}
	for i := uint(0); i < n.ChildCount(); i++ {
		if equals := n.Child(i); !equals.IsNamed() && equals.Kind() == "=" && i > 0 {
			return typeScriptBodyHeadEnd(n.Child(i-1), nil)
		}
	}
	return typeScriptBodyHeadEnd(n, nil)
}

// mint builds the Symbol for d, or records it as dropped when its id does not parse.
func (w *typeScriptWalker) mint(d typeScriptDeclaration) {
	g := glyph.Glyph{Lang: glyph.TypeScript, Unit: w.unit, Name: d.name}
	if len(d.owners) > 0 {
		g.Owner = append([]string(nil), d.owners...)
	}
	id := g.String()
	declStart, bodyStart, declEnd := int(d.start.StartByte()), int(d.headEnd), int(d.node.EndByte())
	if _, err := glyph.Parse(glyph.TypeScript, id); err != nil {
		w.dropped = append(w.dropped, DroppedSymbol{ID: id, Err: err, DeclStart: declStart, DeclEnd: declEnd})
		return
	}

	start, _ := Line(d.start)
	_, end := Line(d.node)
	doc := ""
	if d.docAnchor != nil {
		if comment := typeScriptDocComment(d.docAnchor, w.src); comment != nil {
			start, _ = Line(comment)
			doc = StripComment(NodeText(comment, w.src), "//")
		}
	}
	signature := strings.TrimSpace(string(w.src[declStart:bodyStart]))
	if bodyStart == declEnd {
		// The grammar keeps the optional ";" of an overload or alias inside its node,
		// so it is cut here and a declaration written with or without it has one signature.
		signature = strings.TrimSpace(strings.TrimSuffix(signature, ";"))
	}
	sym := Symbol{
		Glyph:     g,
		ID:        id,
		Kind:      d.kind,
		Signature: d.keywords + signature,
		Doc:       doc,
		Start:     start,
		SigEnd:    d.headEndLine,
		End:       end,
		DeclStart: declStart,
		BodyStart: bodyStart,
		DeclEnd:   declEnd,
	}
	if d.kind == KindType {
		sym.HeadStart = start
		sym.HeadEnd = d.headEndLine
	}
	w.symbols = append(w.symbols, sym)
	w.parts = append(w.parts, d.part)
}

// typeScriptFunctionKinds are the kinds of node whose body field holds the body of a function,
// a method, an accessor, a constructor or an arrow function.
var typeScriptFunctionKinds = map[string]bool{
	"function_declaration":           true,
	"generator_function_declaration": true,
	"function_expression":            true,
	"generator_function":             true,
	"arrow_function":                 true,
	"method_definition":              true,
}

// typeScriptErrorOutsideBodies reports whether the tree under n holds a parse error outside every intact function body.
// A function body is the block of a function, method, accessor, constructor or arrow function,
// or an arrow function's parenthesized expression, and it is intact when both its delimiters parsed.
// No declaration is read from such a body, so an error confined to one leaves the file's symbols complete.
func typeScriptErrorOutsideBodies(n *ts.Node) bool {
	if n.IsError() || n.IsMissing() {
		return true
	}
	if !n.HasError() {
		return false
	}
	var body *ts.Node
	if typeScriptFunctionKinds[n.Kind()] {
		body = n.ChildByFieldName("body")
	}
	for i := uint(0); i < n.ChildCount(); i++ {
		child := n.Child(i)
		if body != nil && child.Id() == body.Id() && typeScriptIntactBody(child) {
			continue
		}
		if typeScriptErrorOutsideBodies(child) {
			return true
		}
	}
	return false
}

// typeScriptBodyDelimiters holds the opening and closing delimiters of each kind of node a function body can be.
var typeScriptBodyDelimiters = map[string][2]string{
	"statement_block":          {"{", "}"},
	"parenthesized_expression": {"(", ")"},
}

// typeScriptIntactBody reports whether body, a function's body, is a block or a parenthesized expression
// whose opening and closing delimiters both parsed.
func typeScriptIntactBody(body *ts.Node) bool {
	delimiters, ok := typeScriptBodyDelimiters[body.Kind()]
	count := body.ChildCount()
	if !ok || count < 2 {
		return false
	}
	opening, closing := body.Child(0), body.Child(count-1)
	return opening.Kind() == delimiters[0] && !opening.IsMissing() && closing.Kind() == delimiters[1] && !closing.IsMissing()
}

// typeScriptDocComment returns the /** */ comment directly above anchor, ending on the line before it or on its own first line.
// It returns nil when anchor has none.
func typeScriptDocComment(anchor *ts.Node, src []byte) *ts.Node {
	prev := anchor.PrevSibling()
	if prev == nil || prev.Kind() != "comment" || anchor.StartPosition().Row > prev.EndPosition().Row+1 {
		return nil
	}
	text := NodeText(prev, src)
	if !strings.HasPrefix(text, "/**") || strings.HasPrefix(text, "/**/") {
		return nil
	}
	return prev
}

// Header implements Strategy by returning the file's first leading comment block that is not a directive, delimiters stripped.
// A block is one /* */ comment or a run of // comments on consecutive lines.
// A shebang, a /// <reference/> line and a comment whose text opens @ts-, eslint-, prettier- or @jsx are directives, skipped.
func (typeScriptStrategy) Header(root *ts.Node, src []byte) string {
	var run []string
	var lastRow uint
	for i := uint(0); i < root.ChildCount(); i++ {
		child := root.Child(i)
		if child.Kind() == "hash_bang_line" {
			continue
		}
		if child.Kind() != "comment" {
			break
		}
		text := NodeText(child, src)
		block := strings.HasPrefix(text, "/*")
		directive := typeScriptDirective(text)
		if len(run) > 0 && (block || directive || child.StartPosition().Row != lastRow+1) {
			break
		}
		if directive {
			continue
		}
		if block {
			return StripComment(text, "//")
		}
		run = append(run, text)
		lastRow = child.EndPosition().Row
	}
	return StripComment(strings.Join(run, "\n"), "//")
}

// typeScriptDirectivePrefixes open the text of a comment that directs a tool rather than documents the file.
var typeScriptDirectivePrefixes = []string{"@ts-", "eslint-", "prettier-", "@jsx"}

// typeScriptDirective reports whether comment, a comment's source text, is a directive:
// a /// <reference/> line, or a comment whose stripped text opens one of typeScriptDirectivePrefixes.
func typeScriptDirective(comment string) bool {
	if strings.HasPrefix(comment, "///") && strings.HasPrefix(strings.TrimSpace(comment[len("///"):]), "<reference") {
		return true
	}
	text := StripComment(comment, "//")
	for _, prefix := range typeScriptDirectivePrefixes {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}

// Package implements Strategy by returning "": a TypeScript file declares no package, and its unit is its path.
func (typeScriptStrategy) Package(root *ts.Node, src []byte) string {
	return ""
}

// PackageDoc implements Strategy by returning "": a TypeScript file carries no package documentation.
func (typeScriptStrategy) PackageDoc(root *ts.Node, src []byte) string {
	return ""
}

// Generated implements Strategy by delegating each comment before the file's first statement,
// delimiters stripped, to GeneratedByBanner("typescript", ...).
func (typeScriptStrategy) Generated(root *ts.Node, src []byte) bool {
	for i := uint(0); i < root.ChildCount(); i++ {
		child := root.Child(i)
		if child.Kind() == "hash_bang_line" {
			continue
		}
		if child.Kind() != "comment" {
			return false
		}
		if generated, _ := GeneratedByBanner(string(glyph.TypeScript), StripComment(NodeText(child, src), "//")); generated {
			return true
		}
	}
	return false
}

// TestFile implements Strategy by delegating to TestFileByName("typescript", base).
func (typeScriptStrategy) TestFile(base string) bool {
	isTest, _ := TestFileByName(string(glyph.TypeScript), base)
	return isTest
}
