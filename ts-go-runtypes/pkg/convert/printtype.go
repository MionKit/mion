package convert

// printtype.go holds the type-first text pieces the output printers share, entered through `typeExpr`.
// The builders target renders its embedded escape text through it too (print.go's escapeTypeText).

import (
	"fmt"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

// temporalBrandText renders a temporal annotation's TFT brand spelling; a paramless one is the bare
// alias.
func (ctx *printContext) temporalBrandText(annotation *reflection.FormatAnnotation, family formatFamily) (string, bool) {
	ctx.needs.useTFT = true
	if len(annotation.Params) == 0 {
		return ctx.names.TFT + "." + family.TypeAlias, true
	}
	paramsText, ok := printFormatParams(annotation.Params, false)
	if !ok {
		return "", false
	}
	return fmt.Sprintf("%s.%s<%s>", ctx.names.TFT, family.TypeAlias, paramsText), true
}

// typeExpr renders a node's type-first spelling through the context's printer.
func (ctx *printContext) typeExpr(node *reflection.RunType) (string, *Diagnostic) {
	text, err := typeprint.Print(ctx.walk, node)
	return text, ctx.diagOf(err)
}

// formatBrand spells a leaf format annotation as its brand type.
func (ctx *printContext) formatBrand(node *reflection.RunType) (string, bool, error) {
	annotation := node.FormatAnnotation
	if annotation == nil || isStructuralAnnotation(annotation) {
		return "", false, nil
	}
	family, params, known := leafFormat(annotation)
	if !known {
		return "", true, unsupportedFormatDiag(annotation.Name, ctx.decl)
	}
	if family.Exact {
		exactText, ok := ctx.exactBrandType(annotation, family)
		if !ok {
			return "", true, unsupportedFormatDiag(annotation.Name, ctx.decl)
		}
		return exactText, true, nil
	}
	if family.Temporal {
		brandText, ok := ctx.temporalBrandText(annotation, family)
		if !ok {
			return "", true, unsupportedFormatDiag(annotation.Name, ctx.decl)
		}
		return brandText, true, nil
	}
	ctx.needs.useTF = true
	if len(params) == 0 {
		return fmt.Sprintf("%s.%s", ctx.names.TF, family.TypeAlias), true, nil
	}
	paramsText, ok := printFormatParams(params, family.BigintParams)
	if !ok {
		return "", true, unsupportedFormatDiag(annotation.Name, ctx.decl)
	}
	return fmt.Sprintf("%s.%s<%s>", ctx.names.TF, family.TypeAlias, paramsText), true, nil
}

// functionTypeText renders a function node as an arrow type with its parameter names, which fold
// into the structural id, so the printed labels are the reflected ones.
func (ctx *printContext) functionTypeText(node *reflection.RunType) (string, *Diagnostic) {
	paramsText, paramsDiag := ctx.parameterListText(node)
	if paramsDiag != nil {
		return "", paramsDiag
	}
	returnText, returnDiag := ctx.returnText(node)
	if returnDiag != nil {
		return "", returnDiag
	}
	return fmt.Sprintf("(%s) => %s", paramsText, returnText), nil
}

// parameterListText renders a signature-bearing node's parameter list, each parameter through the printer.
func (ctx *printContext) parameterListText(node *reflection.RunType) (string, *Diagnostic) {
	var parts []string
	for index, paramRef := range node.Parameters {
		param := ctx.walk.Deref(paramRef)
		if param == nil {
			return "", unsupportedDiag(node, ctx.decl)
		}
		text, err := typeprint.PrintMember(ctx.walk, node, index, param)
		if err != nil {
			return "", ctx.diagOf(err)
		}
		parts = append(parts, text)
	}
	return strings.Join(parts, ", "), nil
}

// parameterText prints parameter n, the walk's member index naming an unnamed one.
func (ctx *printContext) parameterText(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	if w.Container() == nil {
		return "", typeprint.Unsupported(n)
	}
	if n.DefaultVal != nil || typeprint.HasFlag(n, "nonLiteralDefault") {
		// No printed form spells a parameter default's reflection data, so refuse rather than drop it.
		return "", &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(ctx.decl),
			Message: fmt.Sprintf("parameter %q carries a default value, which has no conversion spelling yet", n.Name)}
	}
	innerText, err := typeprint.Print(w, n.Child)
	if err != nil {
		return "", err
	}
	name := n.Name
	if name == "" {
		name = fmt.Sprintf("arg%d", w.MemberIndex())
	}
	switch {
	case typeprint.HasFlag(n, "rest"):
		// A rest parameter's child IS the array type.
		return fmt.Sprintf("...%s: %s", name, innerText), nil
	case n.Optional:
		return fmt.Sprintf("%s?: %s", name, innerText), nil
	}
	return fmt.Sprintf("%s: %s", name, innerText), nil
}

// typedPropertyText prints property n as written, a member of the walk's container.
func (ctx *printContext) typedPropertyText(w *typeprint.Walk, n *reflection.RunType, key typeprint.KeyFunc) (string, error) {
	container := w.Container()
	if container == nil {
		return "", typeprint.Unsupported(n)
	}
	keyText, err := key(n)
	if err != nil {
		return "", err
	}
	return withErr(ctx.objectMemberText(ctx.typedMember(container.Kind == reflection.KindClass, n, keyText)))
}

// methodText prints method n with its signature, a member of the walk's container.
func (ctx *printContext) methodText(w *typeprint.Walk, n *reflection.RunType, key typeprint.KeyFunc) (string, error) {
	if w.Container() == nil {
		return "", typeprint.Unsupported(n)
	}
	keyText, err := key(n)
	if err != nil {
		return "", err
	}
	return withErr(ctx.objectMemberText(signatureMember(n, keyText)))
}

// callSignatureText prints call signature n, a member of the walk's container.
func (ctx *printContext) callSignatureText(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	if w.Container() == nil {
		return "", typeprint.Unsupported(n)
	}
	return withErr(ctx.objectMemberText(&objectMember{signatureNode: n, callSignature: true}))
}

func (ctx *printContext) objectMemberText(member *objectMember) (string, *Diagnostic) {
	prefix := nonEnumerableTag(member.nonEnumerable) + jsDocTagLine(member.accessorTag) + member.modifiers
	optionalMark := ""
	if member.optional {
		optionalMark = "?"
	}
	if member.typeless {
		return prefix + typeprint.ReadonlyPrefix(member.readonly) + member.key, nil
	}
	if member.signatureNode != nil {
		// Keep signature syntax: a property-typed arrow is a different member kind, and id.
		paramsText, paramsDiag := ctx.parameterListText(member.signatureNode)
		if paramsDiag != nil {
			return "", paramsDiag
		}
		returnText, returnDiag := ctx.returnText(member.signatureNode)
		if returnDiag != nil {
			return "", returnDiag
		}
		switch {
		case member.callSignature:
			return fmt.Sprintf("(%s): %s", paramsText, returnText), nil
		case member.readonly || member.field:
			// Method syntax cannot spell `readonly` and a function field is a property; the arrow form reflects back identically.
			return fmt.Sprintf("%s%s%s%s: (%s) => %s", prefix, typeprint.ReadonlyPrefix(member.readonly), member.key, optionalMark, paramsText, returnText), nil
		}
		return fmt.Sprintf("%s%s%s(%s): %s", prefix, member.key, optionalMark, paramsText, returnText), nil
	}
	innerText, innerDiag := ctx.typeExpr(member.child)
	if innerDiag != nil {
		return "", innerDiag
	}
	if member.accessor {
		setter := fmt.Sprintf("%sset %s(value: %s)", prefix, member.key, innerText)
		// A class accessor is only optional when it has no getter.
		if member.optional {
			return setter, nil
		}
		text := fmt.Sprintf("%sget %s(): %s", prefix, member.key, innerText)
		if !member.readonly {
			text += "; " + setter
		}
		return text, nil
	}
	return fmt.Sprintf("%s%s%s%s: %s", prefix, typeprint.ReadonlyPrefix(member.readonly), member.key, optionalMark, innerText), nil
}

// nonEnumerableTag keeps a guarded member's id (own line, or the parser drops it); only declaration printing reaches it.
func nonEnumerableTag(nonEnumerable bool) string {
	if nonEnumerable {
		return jsDocTagLine(typeid.NonEnumerableTagName)
	}
	return ""
}

func jsDocTagLine(name string) string {
	if name == "" {
		return ""
	}
	return "\n/** @" + name + " */\n"
}

// wrappedText puts back what an intersection collapsed onto node: its structural params, then its user metadata.
func (ctx *printContext) wrappedText(node *reflection.RunType, base string) (string, error) {
	text, diag := ctx.structuralVisitor(node, base)
	if diag != nil {
		return "", diag
	}
	return ctx.metaText(node, text)
}

// structuralVisitor puts node's structural params back around base; a kind that never has any refuses them.
func (ctx *printContext) structuralVisitor(node *reflection.RunType, base string) (string, *Diagnostic) {
	if !hasStructuralPayload(node) {
		return base, nil
	}
	switch node.Kind {
	case reflection.KindArray, reflection.KindTuple, reflection.KindObject, reflection.KindObjectLiteral,
		reflection.KindFunction, reflection.KindPromise, reflection.KindRegexp, reflection.KindClass:
		return ctx.collectionSpelling(node, base)
	case reflection.KindUnknown:
		// TypeScript drops a `{}` base beside two checks, which leaves the checks alone.
		return ctx.collectionSpelling(node, "{}")
	case reflection.KindNever:
		// No value reaches a never, so its id carries no params.
		return base, nil
	case reflection.KindAny, reflection.KindVoid, reflection.KindString,
		reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol, reflection.KindBigInt, reflection.KindNull,
		reflection.KindUndefined, reflection.KindLiteral, reflection.KindTemplateLiteral,
		reflection.KindProperty, reflection.KindMethod, reflection.KindParameter, reflection.KindTypeParameter,
		reflection.KindEnum, reflection.KindUnion, reflection.KindIntersection, reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindIndexSignature, reflection.KindPropertySignature, reflection.KindMethodSignature,
		reflection.KindInfer, reflection.KindCallSignature, reflection.KindRef:
		return "", &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(ctx.decl),
			Message: "collection or object params on a type that is neither are not convertible"}
	}
	panic("unreachable")
}

// collectionSpelling spells node's structural params in the public wrappers, or as the raw brand outside their bags.
// A wrapper drops a param of the other family, so a node with both (an array that also checks its keys) takes two.
func (ctx *printContext) collectionSpelling(node *reflection.RunType, baseText string) (string, *Diagnostic) {
	if !structuralParamsPubliclySpellable(node.FormatAnnotation) {
		return ctx.rawStructuralBrandType(node, baseText)
	}
	text := baseText
	if hasItemParams(node) {
		items := *node
		items.PatternProps, items.PropNames = nil, nil
		if hasObjectBrand(node) {
			items.FormatAnnotation = nil
		}
		wrapped, diag := ctx.wrapParams(&items, itemsWrapper(node), text)
		if diag != nil {
			return "", diag
		}
		text = wrapped
	}
	if hasObjectParams(node) {
		object := *node
		object.Contains = nil
		if !hasObjectBrand(node) {
			object.FormatAnnotation = nil
		}
		return ctx.wrapParams(&object, "FormattedObject", text)
	}
	return text, nil
}

func (ctx *printContext) wrapParams(node *reflection.RunType, wrapper, baseText string) (string, *Diagnostic) {
	parts, partsDiag := ctx.structuralParts(node, structuralAnnotationParams(node), ctx.typeExpr, TargetType)
	if partsDiag != nil {
		return "", partsDiag
	}
	ctx.needs.useTF = true
	return fmt.Sprintf("%s.%s<%s, {%s}>", ctx.names.TF, wrapper, baseText, strings.Join(parts, ", ")), nil
}

// itemsWrapper is the wrapper of node's item params: the one its brand names, else the one its class takes.
func itemsWrapper(node *reflection.RunType) string {
	name := ""
	if node.FormatAnnotation != nil {
		name = node.FormatAnnotation.Name
	}
	switch {
	case name == "formattedMap" || node.SubKind == reflection.SubKindMap:
		return "FormattedMap"
	case name == "formattedSet" || node.SubKind == reflection.SubKindSet:
		return "FormattedSet"
	}
	return "FormattedArray"
}

func hasObjectBrand(node *reflection.RunType) bool {
	return node.FormatAnnotation != nil && node.FormatAnnotation.Name == "formattedObject"
}

// hasObjectParams: node carries params only FormattedObject takes.
func hasObjectParams(node *reflection.RunType) bool {
	return hasObjectBrand(node) || len(node.PatternProps) > 0 || len(node.PropNames) > 0
}

// hasItemParams: node carries params only the array, map and set wrappers take.
func hasItemParams(node *reflection.RunType) bool {
	itemsBrand := node.FormatAnnotation != nil && isStructuralAnnotation(node.FormatAnnotation) && !hasObjectBrand(node)
	return itemsBrand || len(node.Contains) > 0
}
