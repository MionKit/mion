package purefunctions

import (
	"slices"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
)

// A copy writes some types as `any`, which limits nothing: a type parameter limited by one (`E extends SomeClass`) is then
// free, and TypeScript refuses what the limit allowed (`E['type']`). This file finds those uses. When unsure it answers
// no: a copy that compiles must never become `any`.

// refuseBroken notes the copies of a written round that do not compile.
func (copier *typeCopier) refuseBroken() {
	if len(copier.anyNodes) == 0 {
		return
	}
	for _, declaration := range copier.declarations {
		if copier.breaksInCopy(declaration) {
			copier.notes.refused[copier.symbolOf(declaration.Name())] = true
		}
	}
}

// breaksInCopy: declaration uses a type parameter in a way its copy does not allow.
func (copier *typeCopier) breaksInCopy(declaration *ast.Node) bool {
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if copier.anyNodes[node] {
			return false
		}
		if param := copier.typeParameterOf(node); param != nil && (copier.inferLost(param) || copier.needsLimit(node, param) && copier.lostLimit(node, param)) {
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

// mentions: node names param, or any type parameter when param is nil.
func (copier *typeCopier) mentions(node *ast.Node, param *ast.Symbol) bool {
	if found := copier.typeParameterOf(node); found != nil && (param == nil || found == param) {
		return true
	}
	return node.ForEachChild(func(child *ast.Node) bool { return copier.mentions(child, param) })
}

// inferLost: every `infer U` that declares param is inside a type written `any`, as in `Box<infer U>`.
func (copier *typeCopier) inferLost(param *ast.Symbol) bool {
	return !slices.ContainsFunc(param.Declarations, func(declaration *ast.Node) bool {
		return ast.FindAncestor(declaration, func(node *ast.Node) bool { return copier.anyNodes[node] }) == nil
	})
}

// lostLimit: something limited param where reference stands, and all of it is `any` now.
func (copier *typeCopier) lostLimit(reference *ast.Node, param *ast.Symbol) bool {
	if copier.judging[param] {
		return false
	}
	copier.judging[param] = true
	defer delete(copier.judging, param)
	limits, narrowed := copier.limitsOf(reference, param)
	if slices.ContainsFunc(limits, func(limit *ast.Node) bool { return !copier.limitsNothing(limit) }) {
		return false
	}
	// TypeScript joins what narrows param with `&`, so one `any` undoes the others.
	if len(narrowed) > 0 {
		return slices.ContainsFunc(narrowed, copier.isAny)
	}
	return len(limits) > 0
}

// limitsOf lists what limits param where reference stands, inside the yes of each `check extends X ? yes : no`: narrowed
// holds the X when check is param, limits its constraint and the X of any other check that names it.
func (copier *typeCopier) limitsOf(reference *ast.Node, param *ast.Symbol) (limits, narrowed []*ast.Node) {
	if constraint := constraintOf(param.Declarations[0]); constraint != nil {
		limits = append(limits, constraint)
	}
	for node := reference; node.Parent != nil; node = node.Parent {
		if node.Parent.Kind != ast.KindConditionalType || node.Parent.AsConditionalTypeNode().TrueType != node {
			continue
		}
		conditional := node.Parent.AsConditionalTypeNode()
		checked, limit := ast.SkipTypeParentheses(conditional.CheckType), ast.SkipTypeParentheses(conditional.ExtendsType)
		// `[E] extends [X]` limits E as `E extends X` does.
		for ast.IsTupleTypeNode(checked) && ast.IsTupleTypeNode(limit) && len(checked.Elements()) == 1 && len(limit.Elements()) == 1 {
			checked, limit = ast.SkipTypeParentheses(checked.Elements()[0]), ast.SkipTypeParentheses(limit.Elements()[0])
		}
		if copier.typeParameterOf(checked) == param {
			narrowed = append(narrowed, limit)
		} else if copier.mentions(checked, param) || copier.mentions(limit, param) {
			limits = append(limits, limit)
		}
	}
	return limits, narrowed
}

func constraintOf(param *ast.Node) *ast.Node { return param.AsTypeParameterDeclaration().Constraint }

// limitsNothing: node is `any` or `unknown` in the copy.
func (copier *typeCopier) limitsNothing(node *ast.Node) bool {
	if copier.anyNodes[node] || copier.typeChecker.GetTypeAtLocation(node).Flags()&checker.TypeFlagsAnyOrUnknown != 0 {
		return true
	}
	switch node.Kind {
	case ast.KindParenthesizedType:
		return copier.limitsNothing(node.Type())
	case ast.KindUnionType:
		return slices.ContainsFunc(node.AsUnionTypeNode().Types.Nodes, copier.limitsNothing)
	case ast.KindIntersectionType:
		// `unknown & X` is X, `any & X` is any.
		return slices.ContainsFunc(node.AsIntersectionTypeNode().Types.Nodes, copier.isAny)
	case ast.KindTypeReference:
		if param := copier.typeParameterOf(node); param != nil {
			return copier.lostLimit(node, param)
		}
		return copier.anyAliases[copier.symbolOf(node.AsTypeReferenceNode().TypeName)]
	case ast.KindImportType:
		qualifier := node.AsImportTypeNode().Qualifier
		return qualifier != nil && copier.anyAliases[copier.symbolOf(qualifier)]
	}
	return false
}

func (copier *typeCopier) isAny(node *ast.Node) bool {
	return copier.limitsNothing(node) && copier.typeChecker.GetTypeAtLocation(node).Flags()&checker.TypeFlagsUnknown == 0
}

// needsLimit: TypeScript refuses param without its limit where reference stands.
func (copier *typeCopier) needsLimit(reference *ast.Node, param *ast.Symbol) bool {
	node := reference
	for node.Parent.Kind == ast.KindParenthesizedType {
		node = node.Parent
	}
	// The K of `[K in any]` is still a key: string, number or symbol.
	isKey := param.Declarations[0].Parent.Kind == ast.KindMappedType
	parent := node.Parent
	switch parent.Kind {
	case ast.KindIndexedAccessType:
		access := parent.AsIndexedAccessTypeNode()
		if access.IndexType == node {
			return !copier.limitsNothing(access.ObjectType)
		}
		return copier.fixedKey(access.IndexType)
	case ast.KindTypeReference:
		return copier.argumentNeedsLimit(parent.AsTypeReferenceNode().TypeName, parent.TypeArguments(), node, isKey)
	case ast.KindExpressionWithTypeArguments:
		return copier.argumentNeedsLimit(parent.Expression(), parent.TypeArguments(), node, isKey)
	case ast.KindImportType:
		return copier.argumentNeedsLimit(parent.AsImportTypeNode().Qualifier, parent.TypeArguments(), node, isKey)
	case ast.KindTypeParameter:
		return parent.Parent.Kind == ast.KindMappedType && !isKey
	case ast.KindMappedType:
		return parent.AsMappedTypeNode().NameType == node && !isKey
	case ast.KindParameter:
		return parent.AsParameterDeclaration().DotDotDotToken != nil
	case ast.KindNamedTupleMember:
		return parent.AsNamedTupleMember().DotDotDotToken != nil
	case ast.KindTemplateLiteralTypeSpan, ast.KindRestType:
		return true
	}
	return false
}

// argumentNeedsLimit: argument fills a type parameter whose own limit is still written, or whose keys limit another, as
// in `Pick<E, 'type'>`. A callee already refused is `any` in the next round, which judges again.
func (copier *typeCopier) argumentNeedsLimit(typeName *ast.Node, arguments []*ast.Node, argument *ast.Node, isKey bool) bool {
	if typeName == nil {
		return false
	}
	symbol := copier.symbolOf(typeName)
	if symbol == nil || copier.notes.refused[symbol] {
		return false
	}
	generic := slices.IndexFunc(symbol.Declarations, func(declaration *ast.Node) bool {
		return ast.IsInterfaceDeclaration(declaration) || ast.IsTypeAliasDeclaration(declaration) || ast.IsClassLike(declaration)
	})
	if generic < 0 {
		return false
	}
	params, index := symbol.Declarations[generic].TypeParameters(), slices.Index(arguments, argument)
	if index < 0 || index >= len(params) {
		return false
	}
	if constraint := constraintOf(params[index]); constraint != nil {
		return !copier.limitsNothing(constraint) && !copier.mentions(constraint, nil) && !(isKey && copier.takesAnyKey(constraint))
	}
	for other, param := range params[:min(len(params), len(arguments))] {
		constraint := constraintOf(param)
		if constraint != nil && constraint.Kind == ast.KindTypeOperator && constraint.AsTypeOperatorNode().Operator == ast.KindKeyOfKeyword &&
			copier.typeParameterOf(constraint.Type()) == copier.symbolOf(params[index].Name()) && copier.fixedKey(arguments[other]) {
			return true
		}
	}
	return false
}

func (copier *typeCopier) takesAnyKey(constraint *ast.Node) bool {
	limit, typeChecker := copier.typeChecker.GetTypeAtLocation(constraint), copier.typeChecker
	return typeChecker.IsTypeAssignableTo(typeChecker.GetStringType(), limit) && typeChecker.IsTypeAssignableTo(typeChecker.GetNumberType(), limit) &&
		typeChecker.IsTypeAssignableTo(typeChecker.GetESSymbolType(), limit)
}

// fixedKey: key is there whatever the type parameters are, unlike `keyof E`; for a `K`, its limits are read.
func (copier *typeCopier) fixedKey(key *ast.Node) bool {
	key = ast.SkipTypeParentheses(key)
	if param := copier.typeParameterOf(key); param != nil {
		limits, narrowed := copier.limitsOf(key, param)
		limits = append(limits, narrowed...)
		return len(limits) > 0 && !slices.ContainsFunc(limits, func(limit *ast.Node) bool { return copier.mentions(limit, nil) })
	}
	return key.Kind != ast.KindNeverKeyword && !copier.limitsNothing(key) && !copier.mentions(key, nil)
}
