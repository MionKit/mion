// Package metastrip rewrites a project source's type nodes to drop format brands and type metadata, for a
// compiler that cannot read them (scriptc). Only types written in source change: values, imports and type
// ids stay, since the scan read the original program before any rewrite.
package metastrip

import (
	"errors"
	"fmt"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/compiler"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/marker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// IsProjectSource reports a file the project authored: not a lib file nor an installed package.
func IsProjectSource(program *compiler.Program, sourceFile *ast.SourceFile) bool {
	return !program.IsSourceFileDefaultLibrary(sourceFile.Path()) && !program.IsSourceFileFromExternalLibrary(sourceFile)
}

// Stripper keeps the per-program alias answers, so one instance serves every file of a transform.
type Stripper struct {
	program    *compiler.Program
	checker    *checker.Checker
	aliasPlain map[*ast.Symbol]bool
	problems   []error
}

// New returns a Stripper over the program the scan read.
func New(program *compiler.Program, typeChecker *checker.Checker) *Stripper {
	return &Stripper{program: program, checker: typeChecker, aliasPlain: map[*ast.Symbol]bool{}}
}

// Replacements strips a file's type nodes in source order; a kept node stays in place, so the source map stays exact.
func (stripper *Stripper) Replacements(sourceFile *ast.SourceFile, file string) ([]protocol.Replacement, error) {
	stripper.problems = nil
	edits := stripper.editsIn(sourceFile, sourceFile.AsNode())
	for i := range edits {
		edits[i].File = file
	}
	return edits, errors.Join(stripper.problems...)
}

// piece is one part of a rewritten type node: a descendant node kept in place, or single-line text.
type piece struct {
	node *ast.Node
	text string
}

// editsIn walks root's descendants, never root itself, and stops at each node it rewrites.
func (stripper *Stripper) editsIn(sourceFile *ast.SourceFile, root *ast.Node) []protocol.Replacement {
	var edits []protocol.Replacement
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if pieces, ok := stripper.replacement(sourceFile, node); ok {
			edits = append(edits, stripper.piecesEdits(sourceFile, node, pieces)...)
			return false
		}
		node.ForEachChild(visit)
		return false
	}
	root.ForEachChild(visit)
	return edits
}

// nodeEdits are the edits inside node, node itself included.
func (stripper *Stripper) nodeEdits(sourceFile *ast.SourceFile, node *ast.Node) []protocol.Replacement {
	if pieces, ok := stripper.replacement(sourceFile, node); ok {
		return stripper.piecesEdits(sourceFile, node, pieces)
	}
	return stripper.editsIn(sourceFile, node)
}

// piecesEdits edits the gaps around kept nodes. Out of source order: one whole edit, or, if that spans lines
// (a rewrite edit is single-line), the node as written with its descendants still stripped.
func (stripper *Stripper) piecesEdits(sourceFile *ast.SourceFile, node *ast.Node, pieces []piece) []protocol.Replacement {
	start, end := scanner.GetTokenPosOfNode(node, sourceFile, false), node.End()
	var edits []protocol.Replacement
	cursor, pending := start, ""
	for _, part := range pieces {
		if part.node == nil {
			pending += part.text
			continue
		}
		partStart := scanner.GetTokenPosOfNode(part.node, sourceFile, false)
		if partStart < cursor {
			return stripper.wholeEdit(sourceFile, node, pieces)
		}
		if partStart > cursor || pending != "" {
			edits = append(edits, protocol.Replacement{Start: cursor, End: partStart, Text: pending})
		}
		edits = append(edits, stripper.nodeEdits(sourceFile, part.node)...)
		cursor, pending = part.node.End(), ""
	}
	if end > cursor || pending != "" {
		edits = append(edits, protocol.Replacement{Start: cursor, End: end, Text: pending})
	}
	return edits
}

func (stripper *Stripper) wholeEdit(sourceFile *ast.SourceFile, node *ast.Node, pieces []piece) []protocol.Replacement {
	var text strings.Builder
	for _, part := range pieces {
		if part.node == nil {
			text.WriteString(part.text)
		} else {
			text.WriteString(stripper.sanitized(sourceFile, part.node))
		}
	}
	if strings.ContainsAny(text.String(), "\r\n") {
		return stripper.editsIn(sourceFile, node)
	}
	return []protocol.Replacement{{Start: scanner.GetTokenPosOfNode(node, sourceFile, false), End: node.End(), Text: text.String()}}
}

// sanitized is node's own text with its metadata stripped.
func (stripper *Stripper) sanitized(sourceFile *ast.SourceFile, node *ast.Node) string {
	start := scanner.GetTokenPosOfNode(node, sourceFile, false)
	source := sourceFile.Text()
	var out strings.Builder
	cursor := start
	for _, edit := range stripper.nodeEdits(sourceFile, node) {
		out.WriteString(source[cursor:edit.Start])
		out.WriteString(edit.Text)
		cursor = edit.End
	}
	out.WriteString(source[cursor:node.End()])
	return out.String()
}

// replacement is the strip rule's one switch: the pieces a type node becomes, ok=false to keep it and walk on.
// `typeof` a project value and an indexed access on a project type read declarations the walk strips already.
func (stripper *Stripper) replacement(sourceFile *ast.SourceFile, node *ast.Node) ([]piece, bool) {
	switch node.Kind {
	case ast.KindIntersectionType:
		return stripper.stripIntersection(node)
	case ast.KindTypeReference:
		return stripper.stripReference(node, node.AsTypeReferenceNode().TypeArguments, stripper.referencedAlias(node.AsTypeReferenceNode().TypeName))
	case ast.KindImportType:
		return stripper.stripReference(node, node.AsImportTypeNode().TypeArguments, nil)
	case ast.KindTypeQuery:
		if stripper.queriesProject(node) {
			return nil, false
		}
		return stripper.stripReference(node, node.AsTypeQueryNode().TypeArguments, nil)
	case ast.KindIndexedAccessType:
		if stripper.readsProject(node.AsIndexedAccessTypeNode().ObjectType) {
			return nil, false
		}
		return stripper.stripReference(node, nil, nil)
	}
	return nil, false
}

// stripIntersection keeps the constituents that are not metadata.
func (stripper *Stripper) stripIntersection(node *ast.Node) ([]piece, bool) {
	arms, ok := stripper.metadataArms(stripper.typeOf(node))
	if !ok {
		return nil, false
	}
	metadata := map[*checker.Type]bool{}
	for _, arm := range arms {
		for _, member := range arm.metadata {
			metadata[member] = true
		}
	}
	// `(string | {a}) & {x?}`: x is metadata on the string arm, data on the object arm. No written edit means both.
	for _, arm := range arms {
		for _, kept := range arm.kept {
			if kept.Flags()&checker.TypeFlagsIntersection == 0 {
				continue
			}
			for _, member := range kept.AsUnionOrIntersectionType().Types() {
				if metadata[member] {
					stripper.problems = append(stripper.problems, stripper.mixedArmsError(node))
					return nil, false
				}
			}
		}
	}
	var pieces []piece
	for _, constituent := range node.AsIntersectionTypeNode().Types.Nodes {
		if stripper.allMetadata(stripper.typeOf(constituent), metadata) {
			continue
		}
		if len(pieces) > 0 {
			pieces = append(pieces, piece{text: " & "})
		}
		pieces = append(pieces, piece{node: constituent})
	}
	return pieces, len(pieces) > 0
}

// mixedArmsError names a type whose intersected object is metadata on a primitive or class arm and data on an
// object arm.
func (stripper *Stripper) mixedArmsError(node *ast.Node) error {
	sourceFile := ast.GetSourceFileOfNode(node)
	start := scanner.GetTokenPosOfNode(node, sourceFile, false)
	line, character := scanner.GetECMALineAndUTF16CharacterOfPosition(sourceFile, start)
	return fmt.Errorf("%s:%d:%d: scriptc cannot build `%s`: the object it intersects is metadata on one union arm and "+
		"a property on an object arm; write the arms apart, e.g. `string | {a: number; x?: number}`",
		sourceFile.FileName(), line+1, int(character)+1, sourceFile.Text()[start:node.End()])
}

// allMetadata reports a constituent made only of metadata members of the whole intersection.
func (stripper *Stripper) allMetadata(tsType *checker.Type, metadata map[*checker.Type]bool) bool {
	if tsType == nil {
		return false
	}
	if tsType.Flags()&checker.TypeFlagsIntersection == 0 {
		return metadata[tsType]
	}
	for _, member := range tsType.AsUnionOrIntersectionType().Types() {
		if !metadata[member] {
			return false
		}
	}
	return true
}

// stripReference spells a reference to a metadata type as its base, unless the alias it names is stripped itself.
func (stripper *Stripper) stripReference(node *ast.Node, typeArguments *ast.NodeList, alias *ast.Symbol) ([]piece, bool) {
	arms, ok := stripper.metadataArms(stripper.typeOf(node))
	if !ok || (alias != nil && stripper.isPlainAlias(alias)) {
		return nil, false
	}
	var argumentNodes []*ast.Node
	if typeArguments != nil {
		argumentNodes = typeArguments.Nodes
	}
	var pieces []piece
	grouped := len(arms) > 1
	for armIndex, arm := range arms {
		if armIndex > 0 {
			pieces = append(pieces, piece{text: " | "})
		}
		grouped = grouped || len(arm.kept) > 1
		for memberIndex, member := range arm.kept {
			part, spelled := stripper.spell(member, argumentNodes)
			if !spelled {
				return nil, false
			}
			if memberIndex > 0 {
				pieces = append(pieces, piece{text: " & "})
			}
			pieces = append(pieces, part)
		}
	}
	if grouped {
		pieces = append(append([]piece{{text: "("}}, pieces...), piece{text: ")"})
	}
	return pieces, true
}

// spell writes a kept member as the type argument that is it, else as a printed primitive, literal or global class.
func (stripper *Stripper) spell(member *checker.Type, argumentNodes []*ast.Node) (piece, bool) {
	for _, argument := range argumentNodes {
		if stripper.typeOf(argument) == member {
			return piece{node: argument}, true
		}
	}
	flags := member.Flags()
	if flags&(checker.TypeFlagsPrimitive|checker.TypeFlagsLiteral) != 0 && flags&checker.TypeFlagsEnumLike == 0 {
		return piece{text: stripper.checker.TypeToString(member)}, true
	}
	name, ok := stripper.globalClassName(member)
	return piece{text: name}, ok
}

// globalClassName names a builtin class base a use site reaches without an import: Date, URL, RegExp, Temporal.<X>.
// Map and Set carry element types, which may hold brands, so they stay as written.
func (stripper *Stripper) globalClassName(member *checker.Type) (string, bool) {
	if _, ok := typeid.TemporalInfoForType(member); ok {
		return reflection.TemporalNamespace + "." + member.Symbol().Name, true
	}
	if !typeid.IsBuiltinClassMember(member) {
		return "", false
	}
	switch name := member.Symbol().Name; name {
	case "Map", "Set":
		return "", false
	default:
		return name, true
	}
}

// metadataArm is one union arm: the members a plain type keeps, and its metadata members (none for a plain arm).
type metadataArm struct {
	kept, metadata []*checker.Type
}

// metadataArms splits a type into its union arms, ok when at least one arm sheds metadata.
func (stripper *Stripper) metadataArms(tsType *checker.Type) ([]metadataArm, bool) {
	if tsType == nil {
		return nil, false
	}
	arms := []*checker.Type{tsType}
	if tsType.Flags()&checker.TypeFlagsUnion != 0 {
		arms = tsType.AsUnionOrIntersectionType().Types()
	}
	out := make([]metadataArm, 0, len(arms))
	found := false
	for _, arm := range arms {
		if arm.Flags()&checker.TypeFlagsInstantiable != 0 || isGenericIntersection(arm) {
			// A generic definition's base is not known yet; its uses are stripped instead.
			return nil, false
		}
	}
	for _, arm := range arms {
		if arm.Flags()&checker.TypeFlagsIntersection != 0 {
			if kept, metadata, ok := stripper.splitArm(arm.AsUnionOrIntersectionType().Types()); ok {
				out = append(out, metadataArm{kept: kept, metadata: metadata})
				found = true
				continue
			}
		}
		out = append(out, metadataArm{kept: []*checker.Type{arm}})
	}
	return out, found
}

func isGenericIntersection(arm *checker.Type) bool {
	if arm.Flags()&checker.TypeFlagsIntersection == 0 {
		return false
	}
	for _, member := range arm.AsUnionOrIntersectionType().Types() {
		if member.Flags()&checker.TypeFlagsInstantiable != 0 {
			return true
		}
	}
	return false
}

// splitArm is typeid.SplitMetadata plus run-types' marker brands, lifted on any base: mion's own TS-only tags.
func (stripper *Stripper) splitArm(members []*checker.Type) (kept, metadata []*checker.Type, ok bool) {
	var rest, brands []*checker.Type
	for _, member := range members {
		if member.Flags()&checker.TypeFlagsInstantiable != 0 {
			return nil, nil, false
		}
		if stripper.isMarkerBrand(member) {
			brands = append(brands, member)
		} else {
			rest = append(rest, member)
		}
	}
	if len(brands) == 0 || len(rest) == 0 {
		return typeid.SplitMetadata(stripper.checker, members)
	}
	if kept, metadata, ok = typeid.SplitMetadata(stripper.checker, rest); ok {
		return kept, append(metadata, brands...), true
	}
	return rest, brands, true
}

// isMarkerBrand reports an object made only of run-types marker brand properties (`InjectBatchId`'s tag).
func (stripper *Stripper) isMarkerBrand(member *checker.Type) bool {
	if member.Flags()&checker.TypeFlagsObject == 0 {
		return false
	}
	properties := stripper.checker.GetPropertiesOfType(member)
	for _, property := range properties {
		if !marker.IsBrandProperty(property.Name) {
			return false
		}
	}
	return len(properties) > 0
}

// isPlainAlias reports a project alias whose own declaration sheds its metadata, so references to it stay.
func (stripper *Stripper) isPlainAlias(alias *ast.Symbol) bool {
	if plain, seen := stripper.aliasPlain[alias]; seen {
		return plain
	}
	stripper.aliasPlain[alias] = false
	plain := false
	for _, declaration := range alias.Declarations {
		if declaration.Kind != ast.KindTypeAliasDeclaration || !IsProjectSource(stripper.program, ast.GetSourceFileOfNode(declaration)) {
			continue
		}
		_, plain = stripper.metadataArms(checker.Checker_getDeclaredTypeOfSymbol(stripper.checker, alias))
	}
	stripper.aliasPlain[alias] = plain
	return plain
}

// referencedAlias is the type alias a reference names, through imports; nil for anything else.
func (stripper *Stripper) referencedAlias(typeName *ast.Node) *ast.Symbol {
	if typeName.Kind == ast.KindQualifiedName {
		typeName = typeName.AsQualifiedName().Right
	}
	symbol := stripper.checker.GetSymbolAtLocation(typeName)
	if symbol != nil && symbol.Flags&ast.SymbolFlagsAlias != 0 {
		symbol = stripper.checker.GetAliasedSymbol(symbol)
	}
	if symbol == nil || symbol.Flags&ast.SymbolFlagsTypeAlias == 0 {
		return nil
	}
	return symbol
}

// queriesProject reports a `typeof` whose value the project declares: its declaration is stripped already.
func (stripper *Stripper) queriesProject(node *ast.Node) bool {
	symbol := stripper.checker.GetSymbolAtLocation(ast.GetFirstIdentifier(node.AsTypeQueryNode().ExprName))
	if symbol != nil && symbol.Flags&ast.SymbolFlagsAlias != 0 {
		symbol = stripper.checker.GetAliasedSymbol(symbol)
	}
	return stripper.declaredInProject(symbol)
}

// readsProject reports an indexed access object type declared in the project, whose declaration the walk strips.
func (stripper *Stripper) readsProject(objectType *ast.Node) bool {
	tsType := stripper.typeOf(objectType)
	if tsType == nil {
		return true
	}
	if alias := tsType.Alias(); alias != nil {
		return stripper.declaredInProject(alias.Symbol())
	}
	return stripper.declaredInProject(tsType.Symbol())
}

// declaredInProject reports a symbol with no declaration outside the project; nil counts as the project's.
func (stripper *Stripper) declaredInProject(symbol *ast.Symbol) bool {
	if symbol == nil {
		return true
	}
	for _, declaration := range symbol.Declarations {
		if !IsProjectSource(stripper.program, ast.GetSourceFileOfNode(declaration)) {
			return false
		}
	}
	return true
}

func (stripper *Stripper) typeOf(node *ast.Node) *checker.Type {
	return checker.Checker_getTypeFromTypeNode(stripper.checker, node)
}
