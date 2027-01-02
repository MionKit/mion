package purefunctions

import (
	"slices"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
)

// A type copied as `any` no longer limits a type parameter (`E extends SomeClass`), so TypeScript refuses `E['type']`.
// Such a copy is refused when it uses the parameter as anything but a plain type, even where TypeScript would take it.

// refuseBroken notes the copies of a written round that may not compile.
func (copier *typeCopier) refuseBroken() {
	if len(copier.anyNodes) == 0 {
		return
	}
	for _, declaration := range copier.declarations {
		copier.findLost(declaration)
	}
	for _, declaration := range copier.declarations {
		if copier.usesLost(declaration) {
			copier.notes.refused[copier.symbolOf(declaration.Name())] = true
		}
	}
}

// findLost fills lost, and undeclared with each `infer U` inside a type written `any`.
func (copier *typeCopier) findLost(node *ast.Node) bool {
	switch {
	case node.Kind == ast.KindInferType && ast.FindAncestor(node, func(parent *ast.Node) bool { return copier.anyNodes[parent] }) != nil:
		copier.undeclared[copier.symbolOf(node.AsInferTypeNode().TypeParameter.Name())] = true
	case ast.IsTypeParameterDeclaration(node):
		if constraint := node.AsTypeParameterDeclaration().Constraint; constraint != nil && copier.losesLimit(constraint) {
			copier.lost[copier.symbolOf(node.Name())] = true
		}
	case node.Kind == ast.KindConditionalType:
		checked, limit := node.AsConditionalTypeNode().CheckType, node.AsConditionalTypeNode().ExtendsType
		// `[E] extends [X]` limits E as `E extends X` does.
		if ast.IsTupleTypeNode(checked) && ast.IsTupleTypeNode(limit) && len(checked.Elements()) == 1 && len(limit.Elements()) == 1 {
			checked, limit = checked.Elements()[0], limit.Elements()[0]
		}
		if param := copier.typeParameterOf(checked); param != nil && copier.losesLimit(limit) {
			copier.lost[param] = true
		}
	}
	return node.ForEachChild(copier.findLost)
}

func (copier *typeCopier) usesLost(node *ast.Node) bool {
	if copier.anyNodes[node] {
		return false
	}
	if param := copier.typeParameterOf(node); copier.undeclared[param] || copier.lost[param] && !copier.isPlainUse(node) {
		return true
	}
	return node.ForEachChild(copier.usesLost)
}

// isPlainUse: no type parameter needs a limit where reference stands.
func (copier *typeCopier) isPlainUse(reference *ast.Node) bool {
	parent := ast.WalkUpParenthesizedTypes(reference.Parent)
	switch parent.Kind {
	case ast.KindIndexedAccessType, ast.KindTypeParameter, ast.KindMappedType, ast.KindTemplateLiteralTypeSpan, ast.KindRestType:
		return false
	case ast.KindParameter:
		return parent.AsParameterDeclaration().DotDotDotToken == nil
	case ast.KindNamedTupleMember:
		return parent.AsNamedTupleMember().DotDotDotToken == nil
	case ast.KindTypeReference:
		return !copier.hasLimits(parent.AsTypeReferenceNode().TypeName)
	case ast.KindExpressionWithTypeArguments:
		return !copier.hasLimits(parent.Expression())
	case ast.KindImportType:
		return !copier.hasLimits(parent.AsImportTypeNode().Qualifier)
	}
	return true
}

// hasLimits: a type parameter of the named type keeps its limit, maybe one on another (`Pick<T, K extends keyof T>`).
func (copier *typeCopier) hasLimits(typeName *ast.Node) bool {
	return slices.ContainsFunc(copier.symbolOf(typeName).Declarations, func(declaration *ast.Node) bool {
		// `Map` is also a variable, which has no type parameters to ask for.
		isType := ast.IsInterfaceDeclaration(declaration) || ast.IsTypeAliasDeclaration(declaration) || ast.IsClassLike(declaration)
		return isType && slices.ContainsFunc(declaration.TypeParameters(), func(param *ast.Node) bool {
			constraint := param.AsTypeParameterDeclaration().Constraint
			return constraint != nil && !copier.limitsNothing(constraint)
		})
	})
}

func (copier *typeCopier) typeParameterOf(node *ast.Node) *ast.Symbol {
	if node = ast.SkipTypeParentheses(node); node.Kind == ast.KindTypeReference {
		if symbol := copier.symbolOf(node.AsTypeReferenceNode().TypeName); symbol != nil && symbol.Flags&ast.SymbolFlagsTypeParameter != 0 {
			return symbol
		}
	}
	return nil
}

// losesLimit: limit is `any` in the copy, and was not in the source.
func (copier *typeCopier) losesLimit(limit *ast.Node) bool {
	return copier.limitsNothing(limit) && !copier.isAnyOrUnknown(limit)
}

func (copier *typeCopier) isAnyOrUnknown(node *ast.Node) bool {
	return copier.typeChecker.GetTypeAtLocation(node).Flags()&checker.TypeFlagsAnyOrUnknown != 0
}

// limitsNothing: node is `any` or `unknown` in the copy.
func (copier *typeCopier) limitsNothing(node *ast.Node) bool {
	if copier.anyNodes[node] || copier.isAnyOrUnknown(node) {
		return true
	}
	switch node.Kind {
	case ast.KindParenthesizedType:
		return copier.limitsNothing(node.Type())
	case ast.KindUnionType:
		return slices.ContainsFunc(node.AsUnionTypeNode().Types.Nodes, copier.limitsNothing)
	case ast.KindIntersectionType:
		// `unknown & X` is X, `any & X` is any.
		return slices.ContainsFunc(node.AsIntersectionTypeNode().Types.Nodes, copier.losesLimit)
	case ast.KindTypeReference:
		name := copier.symbolOf(node.AsTypeReferenceNode().TypeName)
		return copier.anyAliases[name] || copier.lost[name]
	case ast.KindImportType:
		qualifier := node.AsImportTypeNode().Qualifier
		return qualifier != nil && copier.anyAliases[copier.symbolOf(qualifier)]
	}
	return false
}
