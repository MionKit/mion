package convert

// printtype.go is the TYPE-FIRST printer: a reflection RunType node to plain TypeScript type text.
// `typeExpr` is the entry, holding the reference / self checks, the cycle guard and the metadata
// intersection, and `typeExprCore` the kind dispatch. The builders target renders its embedded
// escape text through this printer too (print.go's escapeTypeText).

import (
	"fmt"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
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

// recordAliasWouldCycle reports whether printing an index signature as the mapped alias
// `Record<string, V>` would make the declaration circularly reference itself (TS2456).
//
// TypeScript resolves an alias body eagerly through its own union arms and through another alias's
// type ARGUMENTS, so `type Idx = Record<string, Idx>` is rejected while every deferred position is
// fine. The index-signature literal defers like an ordinary member and is always legal, so it is
// printed whenever the alias spelling would not compile.
func (ctx *printContext) recordAliasWouldCycle(value *reflection.RunType) bool {
	seen := map[string]bool{}
	var walk func(node *reflection.RunType) bool
	walk = func(node *reflection.RunType) bool {
		node = ctx.walk.Deref(node)
		if node == nil {
			return false
		}
		if node.ID == ctx.walk.RootID {
			return true
		}
		if seen[node.ID] {
			return false
		}
		seen[node.ID] = true
		found := false
		ctx.unionArms(node, func(arm *reflection.RunType) {
			if !found {
				found = walk(arm)
			}
		})
		if found || node.Kind != reflection.KindObjectLiteral {
			return found
		}
		// A nested record's VALUE is another `Record<>` type argument and stays eager; every other
		// object member defers.
		shape, diag := ctx.gen.shape(node)
		if diag != nil || !plainStringIndex(shape) {
			return false
		}
		return walk(shape.indexes[0].value)
	}
	return walk(value)
}

// typeExpr renders a node's type-first spelling through the context's generator.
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

// typeExprCore is the kind dispatch behind typeExpr, without the reference / cycle / meta layer.
func (ctx *printContext) typeExprCore(node *reflection.RunType) (string, *Diagnostic) {
	jsonWire := ctx.flags&flagsJsonWire != 0
	switch node.Kind {
	case reflection.KindUnion:
		if jsonWire && ctx.wireHooks.UnionLayout != nil {
			if wire := ctx.wireHooks.UnionLayout(node); wire != nil && wire.Wraps {
				return ctx.wireUnionEnvelopeText(wire)
			}
		}
		var parts []string
		for _, armRef := range node.Children {
			armNode := ctx.walk.Deref(armRef)
			if ctx.flags&flagsDataOnly != 0 && reflection.NonDataOf(armNode, ctx.walk.Deref) != reflection.Data {
				continue
			}
			armText, diag := ctx.typeExpr(armNode)
			if diag != nil {
				return "", diag
			}
			// An arrow type as a union arm must parenthesize or it is a parse error; a metadata
			// intersection is fine under `|`.
			if armNode != nil && armNode.Kind == reflection.KindFunction && !typeprint.IsIdentifierText(armText) {
				armText = "(" + armText + ")"
			}
			parts = append(parts, armText)
		}
		if len(parts) == 0 {
			return "never", nil
		}
		return strings.Join(sortArms(parts), " | "), nil
	}
	return "", unsupportedDiag(node, ctx.decl)
}

// wireNonData: the encoder always throws, so `null` holds no value; scriptc has no array form for `never`.
func (ctx *printContext) wireNonData(node *reflection.RunType) (string, *Diagnostic) {
	if ctx.flags&flagsWireNonDataNull != 0 {
		return "null", nil
	}
	return "", unsupportedDiag(node, ctx.decl)
}

// fixedTupleMemberText prints tuple member n at its fixed wire slot: an absent optional is its marker, a rest the item array.
func (ctx *printContext) fixedTupleMemberText(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	inner := w.Deref(n.Child)
	innerText, err := typeprint.Print(w, inner)
	if err != nil {
		return "", err
	}
	switch {
	case typeprint.HasFlag(n, "rest"):
		return typeprint.WrapForSuffix(inner, innerText) + "[]", nil
	case n.Optional:
		marker := "null"
		if ctx.wireHooks.AbsentMarker != nil {
			marker = ctx.wireHooks.AbsentMarker(inner)
		}
		return innerText + " | " + marker, nil
	}
	return innerText, nil
}

// wireUnionEnvelopeText prints the encoder's [index, value] flat-union wire envelope.
func (ctx *printContext) wireUnionEnvelopeText(wire *schemadoc.UnionWireLayout) (string, *Diagnostic) {
	arms := make([]string, 0, len(wire.Atomics)+1)
	for _, atomic := range wire.Atomics {
		atomText, diag := ctx.typeExpr(atomic.Node)
		if diag != nil {
			return "", diag
		}
		arms = append(arms, fmt.Sprintf("[%d, %s]", atomic.Index, atomText))
	}
	if wire.HasMergedObjects {
		propParts := make([]string, 0, len(wire.MergedProps))
		for _, prop := range wire.MergedProps {
			key := prop.Name
			if !prop.IsSafeName {
				key = quoteSingle(prop.Name)
			}
			valueText, diag := ctx.wireMergedPropText(prop)
			if diag != nil {
				return "", diag
			}
			opt := "?"
			if prop.Required {
				opt = ""
			}
			propParts = append(propParts, fmt.Sprintf("%s%s: %s", key, opt, valueText))
		}
		arms = append(arms, fmt.Sprintf("[-1, {%s}]", strings.Join(propParts, "; ")))
	}
	if len(arms) == 0 {
		return "never", nil
	}
	return strings.Join(arms, " | "), nil
}

func (ctx *printContext) wireMergedPropText(prop schemadoc.UnionWireProp) (string, *Diagnostic) {
	var arms []string
	for subIndex, candidate := range prop.Candidates {
		if candidate == nil {
			continue
		}
		candText, diag := ctx.typeExpr(candidate)
		if diag != nil {
			return "", diag
		}
		if prop.NeedsSubWrap {
			arms = append(arms, fmt.Sprintf("[%d, %s]", subIndex, candText))
		} else {
			arms = append(arms, candText)
		}
	}
	if len(arms) == 0 {
		return "unknown", nil
	}
	return strings.Join(arms, " | "), nil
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

// parameterListText renders a signature-bearing node's parameter list, each parameter through the generator.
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
		// A parameter default carries reflection information no printed form spells, so it
		// refuses rather than drops it.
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

// tupleText prints `[A, B?, ...C[]]`, each member through the generator.
func (ctx *printContext) tupleText(n *reflection.RunType, readonly bool) (string, error) {
	if _, ok := typeprint.TupleMembers(ctx.walk, n); !ok {
		return "", unsupportedDiag(n, ctx.decl)
	}
	parts := make([]string, 0, len(n.Children))
	for index, memberRef := range n.Children {
		text, err := typeprint.PrintMember(ctx.walk, n, index, ctx.walk.Deref(memberRef))
		if err != nil {
			return "", err
		}
		parts = append(parts, text)
	}
	return typeprint.ReadonlyPrefix(readonly) + "[" + strings.Join(parts, ", ") + "]", nil
}

// tupleMemberText prints tuple member n: optional, rest and label kept.
func (ctx *printContext) tupleMemberText(w *typeprint.Walk, n *reflection.RunType) (string, error) {
	if w.Container() == nil {
		return "", typeprint.Unsupported(n)
	}
	inner := w.Deref(n.Child)
	innerText, err := typeprint.Print(w, inner)
	if err != nil {
		return "", err
	}
	isRest := typeprint.HasFlag(n, "rest")
	// Unions, metadata intersections and arrows bind looser than the `?` suffix and the rest
	// `[]`, so they parenthesize to keep their meaning.
	if isRest || n.Optional {
		innerText = typeprint.WrapForSuffix(inner, innerText)
	}
	label := n.Name
	switch {
	case isRest && label != "":
		return fmt.Sprintf("...%s: %s[]", label, innerText), nil
	case isRest:
		return fmt.Sprintf("...%s[]", innerText), nil
	case n.Optional && label != "":
		return fmt.Sprintf("%s?: %s", label, innerText), nil
	case n.Optional:
		return innerText + "?", nil
	case label != "":
		return fmt.Sprintf("%s: %s", label, innerText), nil
	}
	return innerText, nil
}

// objectText spells an object literal node: `Record<string, V>` for a lone plain string index, else
// the object literal.
func (ctx *printContext) objectText(n *reflection.RunType) (string, error) {
	shape, diag := ctx.gen.shape(n)
	if diag != nil {
		return "", diag
	}
	switch {
	case len(shape.indexes) > 0 && !plainStringIndex(shape):
		// The object-literal form spells a non-string key, several signatures and an index beside
		// named members alike, and is what the builders escape embeds as its type text.
	case len(shape.indexes) > 0 && ctx.recordAliasWouldCycle(shape.indexes[0].value):
		// `Record<>` is a mapped ALIAS whose argument resolves while the declaration does, so a
		// value reaching back here is TS2456; the literal spelling defers and is legal.
	case len(shape.indexes) > 0:
		valueText, err := typeprint.Print(ctx.walk, shape.indexes[0].value)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Record<string, %s>", valueText), nil
	}
	return withErr(ctx.objectLiteralText(n, shape))
}

// typedObjectText is objectText in the FormattedObject wrapper when the object carries a structural payload.
func (ctx *printContext) typedObjectText(n *reflection.RunType) (string, error) {
	text, err := ctx.objectText(n)
	if err != nil {
		return "", err
	}
	return withErr(ctx.collectionSpelling(n, text, "FormattedObject"))
}

// objectLiteralText renders an object shape as a TypeScript object literal: its named members, then
// one `[key: K]: V` clause per index signature. The type target prints it directly, and the builders
// escape embeds it when its own form has no word for the shape.
func (ctx *printContext) objectLiteralText(container *reflection.RunType, shape objectShape) (string, *Diagnostic) {
	texts, diag := ctx.objectMemberTexts(container, shape)
	if diag != nil {
		return "", diag
	}
	return "{" + strings.Join(texts, "; ") + "}", nil
}

// objectMemberTexts prints each member, then each index signature, through the generator, for an
// object literal or a class body.
func (ctx *printContext) objectMemberTexts(container *reflection.RunType, shape objectShape) ([]string, *Diagnostic) {
	texts := make([]string, 0, len(shape.members)+len(shape.indexes))
	for i, member := range shape.members {
		text, err := typeprint.PrintMember(ctx.walk, container, i, member)
		if err != nil {
			return nil, ctx.diagOf(err)
		}
		texts = append(texts, text)
	}
	if shape.widenIndexes && len(shape.indexes) > 1 {
		indexTexts, diag := ctx.widenedIndexTexts(shape.indexes)
		if diag != nil {
			return nil, diag
		}
		return append(texts, indexTexts...), nil
	}
	for i, index := range shape.indexes {
		text, err := typeprint.PrintMember(ctx.walk, container, len(shape.members)+i, index.node)
		if err != nil {
			return nil, ctx.diagOf(err)
		}
		texts = append(texts, text)
	}
	return texts, nil
}

// typedPropertyText prints property n as written, a member of the walk's container.
func (ctx *printContext) typedPropertyText(w *typeprint.Walk, n *reflection.RunType, key memberKeyFunc) (string, error) {
	container := w.Container()
	if container == nil {
		return "", typeprint.Unsupported(n)
	}
	keyText, diag := key(n)
	if diag != nil {
		return "", diag
	}
	return withErr(ctx.objectMemberText(ctx.typedMember(container.Kind == reflection.KindClass, n, keyText)))
}

// dataPropertyText prints property n's DataOnly<T> projection, a member of the walk's container.
func (ctx *printContext) dataPropertyText(w *typeprint.Walk, n *reflection.RunType, readonly bool) (string, error) {
	if w.Container() == nil {
		return "", typeprint.Unsupported(n)
	}
	keyText, diag := ctx.memberKey(n)
	if diag != nil {
		return "", diag
	}
	return withErr(ctx.objectMemberText(ctx.dataMember(n, keyText, readonly)))
}

// methodText prints method n with its signature, a member of the walk's container.
func (ctx *printContext) methodText(w *typeprint.Walk, n *reflection.RunType, key memberKeyFunc) (string, error) {
	if w.Container() == nil {
		return "", typeprint.Unsupported(n)
	}
	keyText, diag := key(n)
	if diag != nil {
		return "", diag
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

// indexSignatureText prints index signature n as `[key: K]: V`, a member of the walk's container.
func (ctx *printContext) indexSignatureText(w *typeprint.Walk, n *reflection.RunType, readonly bool) (string, error) {
	if w.Container() == nil {
		return "", typeprint.Unsupported(n)
	}
	keyText, err := typeprint.Print(w, n.Index)
	if err != nil {
		return "", err
	}
	valueText, err := typeprint.Print(w, n.Child)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s[key: %s]: %s", typeprint.ReadonlyPrefix(readonly), keyText, valueText), nil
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

// widenedIndexTexts prints several index signatures, the string one's value the union of every index's value.
func (ctx *printContext) widenedIndexTexts(indexes []indexSignature) ([]string, *Diagnostic) {
	keyTexts := make([]string, len(indexes))
	valTexts := make([]string, len(indexes))
	seenVals := make(map[string]bool, len(indexes))
	var unionVals []string
	for i, index := range indexes {
		keyText, keyDiag := ctx.typeExpr(index.key)
		if keyDiag != nil {
			return nil, keyDiag
		}
		valueText, valueDiag := ctx.typeExpr(index.value)
		if valueDiag != nil {
			return nil, valueDiag
		}
		keyTexts[i], valTexts[i] = keyText, valueText
		if !seenVals[valueText] {
			seenVals[valueText] = true
			unionVals = append(unionVals, valueText)
		}
	}
	widened := strings.Join(unionVals, " | ")
	out := make([]string, len(indexes))
	for i, index := range indexes {
		valueText := valTexts[i]
		if index.key.Kind == reflection.KindString {
			valueText = widened
		}
		out[i] = fmt.Sprintf("%s[key: %s]: %s", typeprint.ReadonlyPrefix(index.readonly), keyTexts[i], valueText)
	}
	return out, nil
}

// plainStringIndex reports the shape value-first `record(...)` says directly; `Record<>` cannot say `readonly`.
func plainStringIndex(shape objectShape) bool {
	return len(shape.indexes) == 1 && len(shape.members) == 0 && shape.indexes[0].key.Kind == reflection.KindString && !shape.indexes[0].readonly
}

// collectionSpelling wraps a Map / Set spelling in its structural wrapper when the node carries the
// formattedSet / formattedMap annotation or a contains slot, as the array arm does with
// FormattedArray. A payload outside the public params bag takes the raw brand.
func (ctx *printContext) collectionSpelling(node *reflection.RunType, baseText, wrapper string) (string, *Diagnostic) {
	if !hasStructuralPayload(node) {
		return baseText, nil
	}
	if !structuralParamsPubliclySpellable(node.FormatAnnotation) {
		return ctx.rawStructuralBrandType(node, baseText)
	}
	parts, partsDiag := ctx.structuralParts(node, structuralAnnotationParams(node), ctx.typeExpr, TargetType)
	if partsDiag != nil {
		return "", partsDiag
	}
	ctx.needs.useTF = true
	return fmt.Sprintf("%s.%s<%s, {%s}>", ctx.names.TF, wrapper, baseText, strings.Join(parts, ", ")), nil
}
