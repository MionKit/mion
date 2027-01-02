package purefunctions

import (
	"slices"

	"github.com/microsoft/typescript-go/shim/ast"
)

// A copy writes some types as `any`, which limits nothing: a type parameter limited by one (`E extends SomeClass`) is then
// free, and TypeScript refuses what the limit allowed (`E['type']`). This file finds those uses. When unsure it answers
// no: a copy that compiles must never become `any`.

// breaksInCopy: declaration, already written, uses a type parameter in a way its copy does not allow.
func (copier *typeCopier) breaksInCopy(declaration *ast.Node) bool {
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if copier.anyNodes[node] {
			return false
		}
		if param := copier.typeParameterOf(node); param != nil && copier.brokenUse(declaration, node, param) {
			return true
		}
		return node.ForEachChild(visit)
	}
	return declaration.ForEachChild(visit)
}

// typeParameterOf is the type parameter a reference names, nil for any other node.
func (copier *typeCopier) typeParameterOf(node *ast.Node) *ast.Symbol {
	if node.Kind != ast.KindTypeReference {
		return nil
	}
	symbol := copier.symbolOf(node.AsTypeReferenceNode().TypeName)
	if symbol == nil || symbol.Flags&ast.SymbolFlagsTypeParameter == 0 || len(symbol.Declarations) == 0 {
		return nil
	}
	return symbol
}

func (copier *typeCopier) brokenUse(declaration, reference *ast.Node, param *ast.Symbol) bool {
	// `Box<infer U>` written `any` leaves no U to read.
	for node := param.Declarations[0]; node != nil && node != declaration; node = node.Parent {
		if copier.anyNodes[node] {
			return true
		}
	}
	return copier.needsLimit(reference) && copier.lostLimit(declaration, reference, param)
}

// lostLimit: something limited param where reference stands, and all of it is `any` now.
func (copier *typeCopier) lostLimit(declaration, reference *ast.Node, param *ast.Symbol) bool {
	lost := false
	if constraint := param.Declarations[0].AsTypeParameterDeclaration().Constraint; constraint != nil {
		if !copier.limitsNothing(constraint) {
			return false
		}
		lost = true
	}
	// In `E extends X ? yes : no`, X limits E inside yes.
	for node := reference; node != declaration; node = node.Parent {
		if node.Parent.Kind != ast.KindConditionalType {
			continue
		}
		conditional := node.Parent.AsConditionalTypeNode()
		if conditional.TrueType != node || copier.typeParameterOf(ast.SkipTypeParentheses(conditional.CheckType)) != param {
			continue
		}
		if !copier.limitsNothing(conditional.ExtendsType) {
			return false
		}
		lost = true
	}
	return lost
}

// limitsNothing: node is `any` or `unknown` in the copy. A limit naming another type parameter is not followed.
func (copier *typeCopier) limitsNothing(node *ast.Node) bool {
	switch node.Kind {
	case ast.KindAnyKeyword, ast.KindUnknownKeyword:
		return true
	case ast.KindParenthesizedType:
		return copier.limitsNothing(node.Type())
	case ast.KindUnionType:
		return slices.ContainsFunc(node.AsUnionTypeNode().Types.Nodes, copier.limitsNothing)
	case ast.KindIntersectionType:
		return slices.ContainsFunc(node.AsIntersectionTypeNode().Types.Nodes, copier.limitsNothing)
	case ast.KindTypeReference:
		return copier.anyNodes[node] || copier.anyAliases[copier.symbolOf(node.AsTypeReferenceNode().TypeName)]
	case ast.KindImportType:
		qualifier := node.AsImportTypeNode().Qualifier
		return copier.anyNodes[node] || qualifier != nil && copier.anyAliases[copier.symbolOf(qualifier)]
	}
	return copier.anyNodes[node]
}

// needsLimit: TypeScript refuses a free type parameter where reference stands.
func (copier *typeCopier) needsLimit(reference *ast.Node) bool {
	node := reference
	for node.Parent.Kind == ast.KindParenthesizedType {
		node = node.Parent
	}
	parent := node.Parent
	switch parent.Kind {
	case ast.KindIndexedAccessType:
		return parent.AsIndexedAccessTypeNode().ObjectType == node && copier.fixedKey(parent.AsIndexedAccessTypeNode().IndexType)
	case ast.KindTypeReference:
		return copier.argumentNeedsLimit(parent.AsTypeReferenceNode().TypeName, parent.TypeArguments(), node)
	case ast.KindExpressionWithTypeArguments:
		return copier.argumentNeedsLimit(parent.Expression(), parent.TypeArguments(), node)
	case ast.KindImportType:
		return copier.argumentNeedsLimit(parent.AsImportTypeNode().Qualifier, parent.TypeArguments(), node)
	case ast.KindTypeParameter:
		return parent.Parent.Kind == ast.KindMappedType
	case ast.KindParameter:
		return parent.AsParameterDeclaration().DotDotDotToken != nil
	case ast.KindNamedTupleMember:
		return parent.AsNamedTupleMember().DotDotDotToken != nil
	case ast.KindTemplateLiteralTypeSpan, ast.KindRestType:
		return true
	}
	return false
}

// argumentNeedsLimit: argument fills a type parameter whose own limit is still written.
func (copier *typeCopier) argumentNeedsLimit(typeName *ast.Node, arguments []*ast.Node, argument *ast.Node) bool {
	if typeName == nil {
		return false
	}
	symbol := copier.symbolOf(typeName)
	if symbol == nil {
		return false
	}
	index := slices.Index(arguments, argument)
	for _, declaration := range symbol.Declarations {
		params := declaration.TypeParameters()
		if index < 0 || index >= len(params) {
			continue
		}
		constraint := params[index].AsTypeParameterDeclaration().Constraint
		return constraint != nil && !copier.limitsNothing(constraint) && !copier.namesTypeParameter(constraint)
	}
	return false
}

// fixedKey: no type parameter decides the key, as `keyof E` does; for a `K`, its limit is read.
func (copier *typeCopier) fixedKey(key *ast.Node) bool {
	if param := copier.typeParameterOf(ast.SkipTypeParentheses(key)); param != nil {
		constraint := param.Declarations[0].AsTypeParameterDeclaration().Constraint
		return constraint != nil && !copier.namesTypeParameter(constraint)
	}
	return !copier.namesTypeParameter(key)
}

func (copier *typeCopier) namesTypeParameter(node *ast.Node) bool {
	return copier.typeParameterOf(node) != nil || node.ForEachChild(copier.namesTypeParameter)
}
