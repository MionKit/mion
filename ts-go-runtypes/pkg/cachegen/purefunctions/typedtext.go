package purefunctions

import (
	"slices"
	"strconv"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/parser"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/microsoft/typescript-go/shim/tspath"
	vfspkg "github.com/microsoft/typescript-go/shim/vfs"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/tsannotate"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/comptimeargs"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/marker"
)

// publicRunTypesName answers only for run-types' own type, never a user's type of the same name.
func publicRunTypesName(symbol *ast.Symbol, fs vfspkg.FS) (codenode.TypeName, bool) {
	name, public := entrymodules.RuntimeTypeName(symbol.Name)
	if !public || len(symbol.Declarations) == 0 || marker.DeclaringModuleOfNode(symbol.Declarations[0], fs) != marker.DefaultModule {
		return codenode.TypeName{}, false
	}
	return name, true
}

// typeCopier renders a pure fn's body with its types kept: a module-level alias or interface the body names is
// copied in as a body-local declaration, so the text needs no import and survives the `mion-pure-fns/` artifact.
type typeCopier struct {
	typeChecker *checker.Checker
	fs          vfspkg.FS
	// names maps a copied symbol to its local name; copies holds dependencies first.
	names  map[*ast.Symbol]string
	taken  map[string]bool
	copies []string
	// copied lists each copied symbol's local name, in copy order.
	copied []string
	// declarations are the copied ones, dependencies first.
	declarations []*ast.Node
	// kept holds each symbol the text names as written, type parameters too.
	kept map[*ast.Symbol]bool
	// typeNames are the run-types types the text spells.
	typeNames codenode.NameList
	// anyNodes are the type nodes the text writes as `any`; anyAliases the copied aliases that are only that.
	anyNodes   map[*ast.Node]bool
	anyAliases map[*ast.Symbol]bool
	// judging holds the type parameters whose limit is being read, which ends a circular one.
	judging map[*ast.Symbol]bool
	notes   *copyNotes
}

// copyNotes is what one round of writing learned for the next. The rounds end: first refused only grows, then reserved
// does, each entry is a type or a name the sources hold, and a round that adds nothing is the last.
type copyNotes struct {
	// reserved are names a text keeps as written that a copy had taken.
	reserved map[string]bool
	// refused are types whose copy does not compile, so they ship as `any`.
	refused map[*ast.Symbol]bool
}

func newCopyNotes() *copyNotes {
	return &copyNotes{reserved: map[string]bool{}, refused: map[*ast.Symbol]bool{}}
}

func newTypeCopier(typeChecker *checker.Checker, fs vfspkg.FS, root *ast.Node, notes *copyNotes) *typeCopier {
	copier := &typeCopier{typeChecker: typeChecker, fs: fs, names: map[*ast.Symbol]string{}, taken: map[string]bool{}, kept: map[*ast.Symbol]bool{},
		anyNodes: map[*ast.Node]bool{}, anyAliases: map[*ast.Symbol]bool{}, judging: map[*ast.Symbol]bool{}, notes: notes}
	for _, name := range entrymodules.RuntimeTypeNames() {
		copier.taken[name.ID] = true
	}
	for name := range notes.reserved {
		copier.taken[name] = true
	}
	// A type name the body declares or keeps as written stays the body's: no copy may shadow it.
	var collect ast.Visitor
	collect = func(node *ast.Node) bool {
		copier.reserveTypeName(root, node)
		node.ForEachChild(collect)
		return false
	}
	root.ForEachChild(collect)
	return copier
}

// reserveTypeName is the collect walk's one switch: it reports whether node's kind has an arm.
func (copier *typeCopier) reserveTypeName(root, node *ast.Node) bool {
	switch node.Kind {
	case ast.KindTypeAliasDeclaration, ast.KindInterfaceDeclaration, ast.KindClassDeclaration, ast.KindEnumDeclaration, ast.KindTypeParameter:
		if name := node.Name(); name != nil && name.Kind == ast.KindIdentifier {
			copier.taken[name.Text()] = true
		}
		return true
	case ast.KindTypeReference:
		typeName := node.AsTypeReferenceNode().TypeName
		if typeName.Kind == ast.KindIdentifier && copier.keeps(copier.symbolOf(typeName), root) {
			copier.taken[typeName.Text()] = true
		}
		return true
	}
	return false
}

func (copier *typeCopier) symbolOf(typeName *ast.Node) *ast.Symbol {
	return comptimeargs.ResolveImportAlias(copier.typeChecker, copier.typeChecker.GetSymbolAtLocation(typeName))
}

// typedLowerings brand each lowered dep id, which getPureFn's parameter type asks for.
func (copier *typeCopier) typedLowerings(lowerings []textRange) []textRange {
	out := make([]textRange, len(lowerings))
	for i, lowering := range lowerings {
		out[i] = lowering
		out[i].Text = lowering.Text + " as " + copier.typeNames.Spell(codenode.PureFnId)
	}
	return out
}

// typedPureFnCode is pureFnCode with the types kept, empty without a checker; copied feeds purefn-too-many-copied-types.
func typedPureFnCode(typeChecker *checker.Checker, fs vfspkg.FS, sourceFile *ast.SourceFile, fnNode *ast.Node, wrap bool, lowerings []textRange) (text string, copied []string, typeNames []codenode.TypeName) {
	if typeChecker == nil {
		return "", nil, nil
	}
	node, isBlock := fnNode, false
	if !wrap {
		node = fnNode.Body()
		if node == nil {
			return "", nil, nil
		}
		isBlock = node.Kind == ast.KindBlock
	}
	copier, text := writeTyped(typeChecker, fs, sourceFile, node, lowerings)
	if isBlock {
		text = trimOuterBraces(text)
	} else {
		text = "return " + strings.TrimSpace(text) + ";"
	}
	if len(copier.copies) == 0 {
		return text, nil, copier.typeNames.All()
	}
	return strings.Join(copier.copies, "\n") + "\n" + text, copier.copied, copier.typeNames.All()
}

// writeTyped writes node and its copies again until a round notes nothing new.
func writeTyped(typeChecker *checker.Checker, fs vfspkg.FS, sourceFile *ast.SourceFile, node *ast.Node, lowerings []textRange) (*typeCopier, string) {
	notes := newCopyNotes()
	for {
		reserved, refused := len(notes.reserved), len(notes.refused)
		copier := newTypeCopier(typeChecker, fs, node, notes)
		text := copier.render(sourceFile, node, copier.typedLowerings(lowerings))
		copier.refuseBroken()
		if len(notes.refused) > refused {
			// A refused copy may be what kept a name, so names are noted once no copy is refused.
			clear(notes.reserved)
		} else if len(notes.reserved) == reserved {
			return copier, text
		}
	}
}

// TypedStripsToCode reports whether typedCode, types stripped, is code: the id hashes one, scriptc compiles the other.
func TypedStripsToCode(code, typedCode string) bool {
	const path = "/typed.ts"
	sourceFile := parser.ParseSourceFile(ast.SourceFileParseOptions{FileName: path, Path: tspath.Path(path)}, "function f(){"+typedCode+"}", core.ScriptKindTS)
	if len(sourceFile.Diagnostics()) > 0 || len(sourceFile.Statements.Nodes) != 1 {
		return false
	}
	stripped := stripTypesFromBlock(sourceFile, sourceFile.Statements.Nodes[0].Body(), nil)
	return strings.Join(strings.Fields(stripped), "") == strings.Join(strings.Fields(code), "")
}

// render returns node's text, comments dropped, extra ranges applied and every type name it holds resolved.
func (copier *typeCopier) render(sourceFile *ast.SourceFile, node *ast.Node, extra []textRange) string {
	ranges := append([]textRange(nil), extra...)
	copier.visitTypeNames(sourceFile, node, node, extra, &ranges)
	if ast.IsTypeAliasDeclaration(node) || ast.IsInterfaceDeclaration(node) {
		copier.markUnusedTypeParameters(sourceFile, node.TypeParameters(), &ranges)
	}
	appendCommentRanges(sourceFile, node, &ranges)
	return spliceRanges(sourceFile.Text()[node.Pos():node.End()], ranges, node.Pos())
}

// visitTypeNames skips gone ranges, whose names are never rendered; a node an arm replaced whole keeps no child range.
func (copier *typeCopier) visitTypeNames(sourceFile *ast.SourceFile, root, node *ast.Node, gone []textRange, ranges *[]textRange) {
	if slices.ContainsFunc(gone, func(span textRange) bool { return span.Start <= node.Pos() && node.End() <= span.End }) {
		return
	}
	if _, replaced := copier.transformTypeName(sourceFile, root, node, ranges); replaced {
		return
	}
	node.ForEachChild(func(child *ast.Node) bool {
		copier.visitTypeNames(sourceFile, root, child, gone, ranges)
		return false
	})
}

// transformTypeName is the walk's one switch: visited says an arm answered, replaced that it rewrote the whole node.
func (copier *typeCopier) transformTypeName(sourceFile *ast.SourceFile, root, node *ast.Node, ranges *[]textRange) (visited, replaced bool) {
	switch node.Kind {
	case ast.KindTypeReference:
		return true, copier.transformTypeReference(sourceFile, root, node, node.AsTypeReferenceNode().TypeName, ranges)
	case ast.KindExpressionWithTypeArguments:
		if !ast.IsHeritageClause(node.Parent) {
			return false, false
		}
		return true, copier.transformTypeReference(sourceFile, root, node, node.AsExpressionWithTypeArguments().Expression, ranges)
	case ast.KindTypeQuery:
		return true, copier.transformTypeQuery(sourceFile, root, node, ranges)
	case ast.KindImportType:
		return true, copier.transformImportType(sourceFile, root, node, ranges)
	case ast.KindTypeLiteral:
		return true, copier.transformTypeLiteral(sourceFile, root, node, ranges)
	case ast.KindParameter:
		copier.transformParameter(root, node, ranges)
		return true, false
	case ast.KindTypeParameter:
		// The root's own are left to markUnusedTypeParameters, which may rename them.
		if node.Parent != root {
			copier.keepName(node.Name().Text())
		}
		return true, false
	}
	return false, false
}

// transformTypeReference keeps a local or global name, copies a module alias or interface, and types anything else `any`.
func (copier *typeCopier) transformTypeReference(sourceFile *ast.SourceFile, root, reference, typeName *ast.Node, ranges *[]textRange) bool {
	symbol := copier.symbolOf(typeName)
	nameStart := scanner.SkipTrivia(sourceFile.Text(), typeName.Pos())
	written := sourceFile.Text()[nameStart:typeName.End()]
	name, keep := copier.localName(symbol, root)
	switch {
	case keep:
		copier.keepName(written)
		copier.kept[symbol] = true
	case name != "":
		if name != written {
			*ranges = append(*ranges, textRange{Start: nameStart, End: typeName.End(), Text: name})
		}
	default:
		copier.writeAny(sourceFile, reference, ranges)
		return true
	}
	return false
}

// keepName reserves a name the text keeps as written; a copy that has it already must be written again under another.
func (copier *typeCopier) keepName(written string) {
	if slices.Contains(copier.copied, written) {
		copier.notes.reserved[written] = true
	}
	copier.taken[written] = true
}

func (copier *typeCopier) writeAny(sourceFile *ast.SourceFile, node *ast.Node, ranges *[]textRange) {
	copier.anyNodes[node] = true
	*ranges = append(*ranges, textRange{Start: scanner.SkipTrivia(sourceFile.Text(), node.Pos()), End: node.End(), Text: "any"})
}

// transformImportType names `import('./x').T` by its copy: the specifier is relative to a file the module is not in.
func (copier *typeCopier) transformImportType(sourceFile *ast.SourceFile, root, importType *ast.Node, ranges *[]textRange) bool {
	start := scanner.SkipTrivia(sourceFile.Text(), importType.Pos())
	data := importType.AsImportTypeNode()
	if !data.IsTypeOf && data.Qualifier != nil {
		if name, keep := copier.localName(copier.symbolOf(data.Qualifier), root); name != "" && !keep {
			*ranges = append(*ranges, textRange{Start: start, End: data.Qualifier.End(), Text: name})
			return false
		}
	}
	copier.writeAny(sourceFile, importType, ranges)
	return true
}

// transformTypeLiteral types `{[brand]: 1}` `any`: the module it ships in does not declare `brand`.
func (copier *typeCopier) transformTypeLiteral(sourceFile *ast.SourceFile, root, literal *ast.Node, ranges *[]textRange) bool {
	if !slices.ContainsFunc(literal.Members(), func(member *ast.Node) bool { return copier.isModuleKey(root, member.Name()) }) {
		return false
	}
	copier.writeAny(sourceFile, literal, ranges)
	return true
}

// transformParameter writes the `any` an untyped parameter has where nothing types it: the module checks under noImplicitAny.
func (copier *typeCopier) transformParameter(root, param *ast.Node, ranges *[]textRange) {
	decl := param.AsParameterDeclaration()
	if decl.Type != nil || param.Parent == nil || param.Parent.Kind == ast.KindSetAccessor {
		return
	}
	// A default value types it; so does a context, `arr.map((x) => …)`.
	if decl.Initializer != nil || copier.contextuallyTyped(root, param.Parent) {
		return
	}
	at := decl.Name().End()
	if decl.QuestionToken != nil {
		at = decl.QuestionToken.End()
	}
	if tsannotate.IsBareArrowParameter(param) {
		start := scanner.SkipTrivia(ast.GetSourceFileOfNode(param).Text(), param.Pos())
		*ranges = append(*ranges, textRange{Start: start, End: start, Text: "("}, textRange{Start: at, End: at, Text: ": any)"})
		return
	}
	*ranges = append(*ranges, textRange{Start: at, End: at, Text: ": any"})
}

// contextuallyTyped: a function expression typed by where it is written, inside the span; the registration call
// that types the pure fn itself is not shipped.
func (copier *typeCopier) contextuallyTyped(root, fn *ast.Node) bool {
	if fn.Kind != ast.KindFunctionExpression && fn.Kind != ast.KindArrowFunction || fn == root || returnedBy(root, fn) {
		return false
	}
	return checker.Checker_getContextualType(copier.typeChecker, fn, checker.ContextFlagsNone) != nil
}

// returnedBy: fn is what the factory body root returns.
func returnedBy(root, fn *ast.Node) bool {
	node := fn
	for node.Parent != nil && node.Parent.Kind == ast.KindParenthesizedExpression {
		node = node.Parent
	}
	if node == root {
		return true
	}
	if node.Parent == nil || node.Parent.Kind != ast.KindReturnStatement {
		return false
	}
	owner := ast.GetContainingFunction(node.Parent)
	return owner != nil && owner.Body() == root
}

// transformTypeQuery keeps `typeof x` for an x the span or the platform declares, else prints x's type when it names
// nothing (an `as const` list), else `any`.
func (copier *typeCopier) transformTypeQuery(sourceFile *ast.SourceFile, root, query *ast.Node, ranges *[]textRange) bool {
	exprName := query.AsTypeQueryNode().ExprName
	symbol := copier.typeChecker.GetSymbolAtLocation(exprName)
	if symbol != nil && (declaredInside(symbol, root) || isGlobalSymbol(symbol)) {
		return false
	}
	queried := copier.typeChecker.GetTypeAtLocation(query)
	if typeNode := copier.typeChecker.TypeToTypeNode(queried, nil, typeNodeFlags, nil); typeNode != nil && namesNothing(typeNode) {
		if printed := copier.typeChecker.TypeToStringEx(queried, nil, checker.TypeFormatFlagsNoTruncation, nil); underPrinterCut(printed) {
			if query.Parent.Kind != ast.KindParenthesizedType {
				printed = "(" + printed + ")"
			}
			*ranges = append(*ranges, textRange{Start: scanner.SkipTrivia(sourceFile.Text(), query.Pos()), End: query.End(), Text: printed})
			return true
		}
	}
	copier.writeAny(sourceFile, query, ranges)
	return true
}

// markUnusedTypeParameters runs after the walk marks the reads; the unused checks accept `_T`.
// Merged interfaces must spell a parameter alike, so theirs stay.
func (copier *typeCopier) markUnusedTypeParameters(sourceFile *ast.SourceFile, params []*ast.Node, ranges *[]textRange) {
	for _, param := range params {
		written, symbol := param.Name().Text(), copier.symbolOf(param.Name())
		if strings.HasPrefix(written, "_") || copier.kept[symbol] || len(symbol.Declarations) > 1 {
			copier.keepName(written)
			continue
		}
		name := "_" + written
		for copier.taken[name] || slices.ContainsFunc(params, func(other *ast.Node) bool { return other.Name().Text() == name }) {
			name = "_" + name
		}
		*ranges = append(*ranges, textRange{Start: scanner.SkipTrivia(sourceFile.Text(), param.Name().Pos()), End: param.Name().End(), Text: name})
	}
}

// typeNodeFlags match what TypeToStringEx passes with NoTruncation, so the walked tree is the printed one:
// NoTruncation (1<<0) plus IgnoreErrors, the Allow… bits 15-19, 21, 26. Untyped: the shim does not export the type.
const typeNodeFlags = 1<<0 | 1<<15 | 1<<16 | 1<<17 | 1<<18 | 1<<19 | 1<<21 | 1<<26

// printerCut: TypeToStringEx cuts text this long and ends it with `...`, even with NoTruncation.
const printerCut = 2_000_000

// underPrinterCut: a printed type at the cut is half a type, which the walked tree cannot tell.
func underPrinterCut(printed string) bool {
	return len(printed) < printerCut
}

// typeKeywords are the identifiers a type may spell and still name nothing.
var typeKeywords = map[string]bool{
	"readonly": true, "string": true, "number": true, "boolean": true, "bigint": true, "symbol": true, "true": true,
	"false": true, "null": true, "undefined": true, "unknown": true, "never": true, "object": true, "void": true,
}

// namesNothing: a tree of keywords, literals and structure only prints text valid in any module.
func namesNothing(node *ast.Node) bool {
	if typeNodeNamesSomething(node) {
		return false
	}
	return !node.ForEachChild(func(child *ast.Node) bool { return !namesNothing(child) })
}

// typeNodeNamesSomething: true stops the walk. Any identifier, even a property or parameter name, counts unless a
// type keyword; an unlisted kind names something, so a new one ships `any` until it gets a row.
func typeNodeNamesSomething(node *ast.Node) bool {
	switch node.Kind {
	case ast.KindStringKeyword, ast.KindNumberKeyword, ast.KindBooleanKeyword, ast.KindBigIntKeyword, ast.KindSymbolKeyword,
		ast.KindNullKeyword, ast.KindUndefinedKeyword, ast.KindUnknownKeyword, ast.KindNeverKeyword, ast.KindObjectKeyword,
		ast.KindVoidKeyword, ast.KindTrueKeyword, ast.KindFalseKeyword, ast.KindReadonlyKeyword, ast.KindQuestionToken,
		ast.KindStringLiteral, ast.KindLiteralType, ast.KindArrayType, ast.KindTupleType, ast.KindOptionalType,
		ast.KindNamedTupleMember, ast.KindUnionType, ast.KindIntersectionType, ast.KindParenthesizedType,
		ast.KindIndexedAccessType, ast.KindTypeLiteral, ast.KindPropertySignature, ast.KindMethodSignature,
		ast.KindCallSignature, ast.KindIndexSignature, ast.KindFunctionType, ast.KindParameter, ast.KindTypeReference,
		ast.KindQualifiedName:
		return false
	case ast.KindIdentifier:
		return !typeKeywords[node.Text()]
	case ast.KindNumericLiteral:
		// An exponent, `Infinity` or `NaN` spells a word: kept as today's answer.
		return holdsLetter(node.Text())
	case ast.KindTypeOperator:
		return node.AsTypeOperatorNode().Operator != ast.KindReadonlyKeyword
	case ast.KindPrefixUnaryExpression:
		return node.AsPrefixUnaryExpression().Operator != ast.KindMinusToken
	}
	return true
}

func holdsLetter(text string) bool {
	for _, char := range text {
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' {
			return true
		}
	}
	return false
}

// localName answers keep for a name valid as written; else the name of its body-local copy, empty when none can exist.
// A copy's own name comes first, so a self-referencing declaration reads its copy, not a same-named body type.
func (copier *typeCopier) localName(symbol *ast.Symbol, root *ast.Node) (string, bool) {
	if symbol != nil {
		if name, ok := copier.names[symbol]; ok {
			return name, false
		}
	}
	if copier.keeps(symbol, root) {
		return "", true
	}
	if name, public := publicRunTypesName(symbol, copier.fs); public {
		return copier.typeNames.Spell(name), false
	}
	if !copier.standsAlone(symbol, map[*ast.Symbol]bool{}) {
		return "", false
	}
	name := symbol.Name
	for i := 1; copier.taken[name]; i++ {
		name = symbol.Name + "_" + strconv.Itoa(i)
	}
	copier.taken[name] = true
	copier.names[symbol] = name
	copier.copied = append(copier.copied, name)
	for _, declaration := range symbol.Declarations {
		// Rendered first: it appends the copies it depends on.
		copy := copier.renderDeclaration(declaration, name)
		copier.copies = append(copier.copies, copy)
		if ast.IsTypeAliasDeclaration(declaration) && copier.limitsNothing(declaration.Type()) {
			copier.anyAliases[symbol] = true
		}
		copier.declarations = append(copier.declarations, declaration)
	}
	return name, false
}

// keeps: a name valid as written; an outer type parameter is not, the factory is emitted without it.
func (copier *typeCopier) keeps(symbol *ast.Symbol, root *ast.Node) bool {
	if symbol == nil || declaredInside(symbol, root) {
		return true
	}
	return symbol.Flags&ast.SymbolFlagsTypeParameter == 0 && isGlobalSymbol(symbol)
}

// renderDeclaration copies one alias or interface declaration under name, without its export / declare modifiers.
func (copier *typeCopier) renderDeclaration(declaration *ast.Node, name string) string {
	sourceFile := ast.GetSourceFileOfNode(declaration)
	var ranges []textRange
	if modifiers := declaration.Modifiers(); modifiers != nil {
		for _, modifier := range modifiers.Nodes {
			ranges = append(ranges, textRange{Start: scanner.SkipTrivia(sourceFile.Text(), modifier.Pos()), End: modifier.End()})
		}
	}
	nameNode := declaration.Name()
	if nameNode.Text() != name {
		ranges = append(ranges, textRange{Start: scanner.SkipTrivia(sourceFile.Text(), nameNode.Pos()), End: nameNode.End(), Text: name})
	}
	return strings.TrimSpace(copier.render(sourceFile, declaration, ranges))
}

// standsAlone is false for a type an earlier round refused, and when a base would ship as `any`, which TypeScript refuses to extend; seen ends a base cycle.
func (copier *typeCopier) standsAlone(symbol *ast.Symbol, seen map[*ast.Symbol]bool) bool {
	if seen[symbol] {
		return true
	}
	seen[symbol] = true
	return copyable(symbol) && !copier.notes.refused[symbol] && !slices.ContainsFunc(symbol.Declarations, func(declaration *ast.Node) bool {
		return copier.holdsModuleKey(declaration, declaration) || slices.ContainsFunc(ast.GetExtendsHeritageClauseElements(declaration), func(base *ast.Node) bool {
			baseSymbol := copier.symbolOf(base.Expression())
			if copier.keeps(baseSymbol, declaration) {
				return false
			}
			_, public := publicRunTypesName(baseSymbol, copier.fs)
			return !public && !copier.standsAlone(baseSymbol, seen)
		})
	})
}

func (copier *typeCopier) holdsModuleKey(root, node *ast.Node) bool {
	return copier.isModuleKey(root, node) || node.ForEachChild(func(child *ast.Node) bool { return copier.holdsModuleKey(root, child) })
}

// isModuleKey: name is a computed key read from a module's value, `Kind` in `[Kind.A]`.
func (copier *typeCopier) isModuleKey(root, name *ast.Node) bool {
	if name == nil || name.Kind != ast.KindComputedPropertyName || !ast.IsEntityNameExpression(name.Expression()) {
		return false
	}
	symbol := copier.symbolOf(ast.GetFirstIdentifier(name.Expression()))
	// `globalThis` has no declaration.
	return !copier.keeps(symbol, root) && len(symbol.Declarations) > 0
}

// copyable: every declaration is a type alias or interface at the top level of a module, so its text stands alone.
func copyable(symbol *ast.Symbol) bool {
	if len(symbol.Declarations) == 0 {
		return false
	}
	for _, declaration := range symbol.Declarations {
		if declaration.Kind != ast.KindTypeAliasDeclaration && declaration.Kind != ast.KindInterfaceDeclaration {
			return false
		}
		if declaration.Parent == nil || declaration.Parent.Kind != ast.KindSourceFile {
			return false
		}
	}
	return true
}

func declaredInside(symbol *ast.Symbol, root *ast.Node) bool {
	rootFile := ast.GetSourceFileOfNode(root)
	for _, declaration := range symbol.Declarations {
		if ast.GetSourceFileOfNode(declaration) == rootFile && declaration.Pos() >= root.Pos() && declaration.End() <= root.End() {
			return true
		}
	}
	return false
}

// isGlobalSymbol: declared by the bundled lib or in a global scope, so the generated module sees it by name too.
func isGlobalSymbol(symbol *ast.Symbol) bool {
	for _, declaration := range symbol.Declarations {
		sourceFile := ast.GetSourceFileOfNode(declaration)
		if sourceFile == nil {
			continue
		}
		if typeid.IsBundledLibFile(sourceFile.FileName()) || typeid.InsideGlobalAugmentation(declaration) ||
			(!ast.IsExternalModule(sourceFile) && !insideAmbientModule(declaration)) {
			return true
		}
	}
	return false
}

// insideAmbientModule: in `declare module "x"`, which a script file may hold, so the name needs an import.
func insideAmbientModule(declaration *ast.Node) bool {
	for node := declaration.Parent; node != nil; node = node.Parent {
		if node.Kind == ast.KindModuleDeclaration && node.Name() != nil && ast.IsStringLiteral(node.Name()) {
			return true
		}
	}
	return false
}
