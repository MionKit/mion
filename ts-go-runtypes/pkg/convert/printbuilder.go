package convert

// printbuilder.go is the VALUE-FIRST builders printer: a reflection RunType node to its `RT.*` /
// `TF.*` call spelling. A shape with no id-exact builder spelling rides builderEscape.

import (
	"fmt"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

// builderExpr renders the value-first builder spelling of a node.
func (ctx *printContext) builderExpr(node *reflection.RunType) (string, *Diagnostic) {
	node = ctx.walk.Deref(node)
	if node == nil {
		return "", unsupportedDiag(&reflection.RunType{Kind: reflection.KindRef}, ctx.decl)
	}
	if refText, refDiag, isRef := ctx.declRef(node, TargetBuilders); isRef {
		return refText, refDiag
	}
	leave, entered := ctx.walk.Enter(node)
	if !entered {
		return "", ctx.anonymousCycleDiag()
	}
	defer leave()
	if len(node.TypeMeta) > 0 {
		// A user-metadata intersection has no value-first spelling; the type-argument escape
		// carries it exactly.
		return ctx.builderEscape(node)
	}
	rt := func(call string) (string, *Diagnostic) {
		ctx.needs.useRT = true
		return ctx.names.RT + "." + call, nil
	}
	tf := func(call string) (string, *Diagnostic) {
		ctx.needs.useTF = true
		return ctx.names.TF + "." + call, nil
	}
	if annotation := node.FormatAnnotation; annotation != nil && !isStructuralAnnotation(annotation) {
		family, params, known := leafFormat(annotation)
		if !known {
			return "", unsupportedFormatDiag(annotation.Name, ctx.decl)
		}
		if family.Exact {
			exactText, ok := ctx.exactBrandType(annotation, family)
			if !ok {
				return "", unsupportedFormatDiag(annotation.Name, ctx.decl)
			}
			ctx.needs.useGetRunType = true
			return fmt.Sprintf("%s<%s>()", ctx.names.GetRunType, exactText), nil
		}
		if family.Temporal {
			ctx.needs.useTFT = true
			if len(params) == 0 {
				return ctx.names.TFT + "." + family.BuilderFn + "()", nil
			}
			paramsText, ok := printFormatParams(params, false)
			if !ok {
				return "", unsupportedFormatDiag(annotation.Name, ctx.decl)
			}
			return fmt.Sprintf("%s.%s(%s)", ctx.names.TFT, family.BuilderFn, paramsText), nil
		}
		if len(params) == 0 {
			return tf(family.BuilderFn + "()")
		}
		paramsText, ok := printFormatParams(params, family.BigintParams)
		if !ok {
			return "", unsupportedFormatDiag(annotation.Name, ctx.decl)
		}
		return tf(fmt.Sprintf("%s(%s)", family.BuilderFn, paramsText))
	}
	switch node.Kind {
	case reflection.KindString:
		return tf("string()")
	case reflection.KindNumber:
		return tf("number()")
	case reflection.KindBigInt:
		return tf("bigInt()")
	case reflection.KindBoolean:
		return rt("boolean()")
	case reflection.KindSymbol:
		return rt("symbol()")
	case reflection.KindAny:
		return rt("any()")
	case reflection.KindUnknown:
		return rt("unknown()")
	case reflection.KindNever:
		return rt("never()")
	case reflection.KindVoid:
		return rt("void()")
	case reflection.KindNull:
		return rt("literal(null)")
	case reflection.KindUndefined:
		return rt("literal(undefined)")
	case reflection.KindLiteral:
		literalText, ok := literalValueText(node)
		if !ok {
			return "", unsupportedDiag(node, ctx.decl)
		}
		return rt(fmt.Sprintf("literal(%s)", literalText))
	case reflection.KindArray:
		childText, diag := ctx.builderExpr(node.Child)
		if diag != nil {
			return "", diag
		}
		if hasStructuralPayload(node) {
			// `Readonly<>` over the branded array is not the written `readonly` formatted array.
			if node.Readonly {
				return ctx.builderEscape(node)
			}
			// Params outside the public bag surface escape whole: the generic bag would resolve a
			// different brand and move the id.
			if !structuralParamsPubliclySpellable(node.FormatAnnotation) {
				return ctx.builderEscape(node)
			}
			parts, partsDiag := ctx.structuralParts(node, structuralAnnotationParams(node), ctx.builderExpr, TargetBuilders)
			if partsDiag != nil {
				return "", partsDiag
			}
			return rt(fmt.Sprintf("array(%s, {%s})", childText, strings.Join(parts, ", ")))
		}
		return ctx.readonlyBuilder(node.Readonly, ctx.names.RT+".array("+childText+")"), nil
	case reflection.KindPromise:
		childText, diag := ctx.builderExpr(node.Child)
		if diag != nil {
			return "", diag
		}
		return rt(fmt.Sprintf("promise(%s)", childText))
	case reflection.KindClass:
		switch node.SubKind {
		case reflection.SubKindDate:
			return tf("date()")
		case reflection.SubKindUrl:
			return tf("url()")
		case reflection.SubKindMap:
			arguments := typeprint.NativeArguments(ctx.walk, node)
			if len(arguments) != 2 {
				return "", unsupportedDiag(node, ctx.decl)
			}
			keyText, keyDiag := ctx.builderExpr(arguments[0])
			if keyDiag != nil {
				return "", keyDiag
			}
			valueText, valueDiag := ctx.builderExpr(arguments[1])
			if valueDiag != nil {
				return "", valueDiag
			}
			return ctx.collectionBuilder(node, "map", keyText+", "+valueText)
		case reflection.SubKindSet:
			arguments := typeprint.NativeArguments(ctx.walk, node)
			if len(arguments) != 1 {
				return "", unsupportedDiag(node, ctx.decl)
			}
			itemText, itemDiag := ctx.builderExpr(arguments[0])
			if itemDiag != nil {
				return "", itemDiag
			}
			return ctx.collectionBuilder(node, "set", itemText)
		}
		if info, ok := reflection.TemporalInfoBySubKind(node.SubKind); ok {
			// The no-params temporal builders return the UNBRANDED base instance type, so the id
			// converges with the type-first form by construction.
			ctx.needs.useTFT = true
			return ctx.names.TFT + "." + lowerFirst(info.Name) + "()", nil
		}
		if isRegExpNode(node) {
			return rt("regexp()")
		}
		if len(node.Arguments) == 0 {
			// The plain instance type rides the ctor-value builder; a generic instantiation has no
			// ctor-only spelling and escapes instead.
			spelling, diag := ctx.classSpelling(node)
			if diag != nil {
				return "", diag
			}
			return rt(fmt.Sprintf("classType(%s)", spelling))
		}
		return ctx.builderEscape(node)
	case reflection.KindRegexp:
		return rt("regexp()")
	case reflection.KindEnum:
		// NOT `RT.enum(Color)`: that builder carries the VALUE union `E[keyof E]`, which is
		// assignment-equivalent but a different reflected graph, so the id-exact spelling is the
		// type-argument one.
		name, diag := ctx.enumSpelling(node)
		if diag != nil {
			return "", diag
		}
		ctx.needs.useGetRunType = true
		return fmt.Sprintf("%s<%s>()", ctx.names.GetRunType, name), nil
	case reflection.KindUnion:
		var arms []string
		for _, armRef := range node.Children {
			armText, diag := ctx.builderExpr(armRef)
			if diag != nil {
				return "", diag
			}
			arms = append(arms, armText)
		}
		return rt(fmt.Sprintf("union([%s])", strings.Join(sortArms(arms), ", ")))
	case reflection.KindObjectLiteral:
		shape, err := ctx.gen.shape(node)
		if err != nil {
			return "", ctx.diagOf(err)
		}
		members, indexes := shape.Members, shape.Indexes
		if hasSignatureMembers(members) {
			// A callable or method-bearing shape has no builder spelling carrying the member kinds,
			// so the whole object escapes.
			return ctx.builderEscape(node)
		}
		bagText := ""
		if hasStructuralPayload(node) {
			// Same discipline as the array arm: out-of-surface params escape.
			if !structuralParamsPubliclySpellable(node.FormatAnnotation) {
				return ctx.builderEscape(node)
			}
			bagParts, partsDiag := ctx.structuralParts(node, structuralAnnotationParams(node), ctx.builderExpr, TargetBuilders)
			if partsDiag != nil {
				return "", partsDiag
			}
			bagText = ", {" + strings.Join(bagParts, ", ") + "}"
		}
		recordText := ""
		if len(indexes) > 0 {
			keyText, keyDiag, keyed := ctx.recordKeyText(indexes)
			if keyDiag != nil {
				return "", keyDiag
			}
			if !keyed || indexes[0].Readonly && bagText != "" {
				// One `record` holds one value type and readonly mark; `Readonly<>` over a branded record is not the written shape.
				return ctx.builderEscape(node)
			}
			valueText, valueDiag := ctx.builderExpr(indexes[0].Value)
			if valueDiag != nil {
				return "", valueDiag
			}
			// The structural bag rides the record half, being the object-level payload, and the lone
			// string key is `record`'s own default.
			switch {
			case keyText == "":
				recordText = fmt.Sprintf("%s.record(%s%s)", ctx.names.RT, valueText, bagText)
			default:
				recordText = fmt.Sprintf("%s.record(%s, %s%s)", ctx.names.RT, keyText, valueText, bagText)
			}
			recordText = ctx.readonlyBuilder(indexes[0].Readonly, recordText)
			if len(members) == 0 {
				ctx.needs.useRT = true
				return recordText, nil
			}
		}
		var parts []string
		for _, member := range members {
			key, err := typeprint.MemberKey(member)
			if err != nil {
				return "", ctx.diagOf(err)
			}
			innerText, innerDiag := ctx.builderExpr(ctx.walk.Deref(member.Child))
			if innerDiag != nil {
				return "", innerDiag
			}
			switch {
			case member.Optional && member.Readonly:
				innerText = fmt.Sprintf("%s.propMod({optional: true, readonly: true}, %s)", ctx.names.RT, innerText)
			case member.Readonly:
				innerText = fmt.Sprintf("%s.propMod({readonly: true}, %s)", ctx.names.RT, innerText)
			case member.Optional:
				innerText = fmt.Sprintf("%s.optional(%s)", ctx.names.RT, innerText)
			}
			parts = append(parts, fmt.Sprintf("%s: %s", key, innerText))
		}
		if recordText != "" {
			// `object(...)` cannot carry an index and `record(...)` cannot carry named members, but
			// their INTERSECTION is the shape: TypeScript resolves the mixed literal to
			// `Record<K, V> & {…}`, so the id is identical.
			ctx.needs.useRT = true
			return rt(fmt.Sprintf("intersection(%s, %s.object({%s}))", recordText, ctx.names.RT, strings.Join(parts, ", ")))
		}
		return rt(fmt.Sprintf("object({%s}%s)", strings.Join(parts, ", "), bagText))
	case reflection.KindTuple:
		shape, ok := typeprint.TupleMembers(ctx.walk, node)
		if !ok {
			return "", unsupportedDiag(node, ctx.decl)
		}
		// A `never` rest is uninhabited, so TypeScript folds `[T, ...never[]]` into a shape the
		// rebuilt `rest: RT.never()` does not resolve back to: the group spelling is NOT id-exact
		// here, while the type-argument escape is.
		if shape.Rest != nil && shape.Rest.Kind == reflection.KindNever {
			return ctx.builderEscape(node)
		}
		// `Readonly<>` over the labels carrier intersection is no longer a tuple, so only the escape keeps it.
		if node.Readonly && shape.Labeled {
			return ctx.builderEscape(node)
		}
		// Every tuple prints the GROUP form and only the groups it has, since naming them is what
		// keeps the definition unambiguous where a bare list reads as if it might accept
		// optionals. A labeled tuple wraps each element in `RT.slot(…)` and an unlabeled one
		// prints the element alone; labels are id data, so the two spellings never mix.
		renderList := func(members []*reflection.RunType, labels []string) (string, *Diagnostic) {
			var parts []string
			for i, member := range members {
				memberText, diag := ctx.builderExpr(member)
				if diag != nil {
					return "", diag
				}
				if shape.Labeled {
					memberText = fmt.Sprintf("%s.slot(%s, %s)", ctx.names.RT, quoteSingle(labels[i]), memberText)
				}
				parts = append(parts, memberText)
			}
			return "[" + strings.Join(parts, ", ") + "]", nil
		}
		var groups []string
		if len(shape.Required) > 0 {
			requiredText, diag := renderList(shape.Required, shape.RequiredLabels)
			if diag != nil {
				return "", diag
			}
			groups = append(groups, "required: "+requiredText)
		}
		if len(shape.Optional) > 0 {
			optionalText, optDiag := renderList(shape.Optional, shape.OptionalLabels)
			if optDiag != nil {
				return "", optDiag
			}
			groups = append(groups, "optional: "+optionalText)
		}
		if shape.Rest != nil {
			restText, restDiag := ctx.builderExpr(shape.Rest)
			if restDiag != nil {
				return "", restDiag
			}
			if shape.Labeled {
				restText = fmt.Sprintf("%s.slot(%s, %s)", ctx.names.RT, quoteSingle(shape.RestLabel), restText)
			}
			groups = append(groups, "rest: "+restText)
		}
		return ctx.readonlyBuilder(node.Readonly, fmt.Sprintf("%s.tuple({%s})", ctx.names.RT, strings.Join(groups, ", "))), nil
	case reflection.KindFunction:
		// All-required named parameters print the slot form, which converges with the written
		// signature because parameter names fold into the id. An optional, rest or defaulted
		// parameter has no id-exact value-first spelling and takes the escape.
		if slotForm, printable, diag := ctx.funcSlotForm(node); diag != nil {
			return "", diag
		} else if printable {
			return slotForm, nil
		}
		return ctx.builderEscape(node)
	case reflection.KindTemplateLiteral, reflection.KindObject:
		// No value-first spelling carries these exactly, RT.templateLiteral defaulting its part
		// grouping, so the type-argument escape does.
		return ctx.builderEscape(node)
	}
	return "", unsupportedDiag(node, ctx.decl)
}

// funcSlotForm renders a function node as `RT.func({params: [RT.slot(…)…], ret: …})` when every
// parameter is named, required, non-rest and default-free, the shape whose value-first id equals
// the written signature's. printable=false hands anything else back to the escape.
func (ctx *printContext) funcSlotForm(node *reflection.RunType) (string, bool, *Diagnostic) {
	var slotParts []string
	for _, paramRef := range node.Parameters {
		param := ctx.walk.Deref(paramRef)
		if param == nil || param.Name == "" || param.Optional || typeprint.HasFlag(param, "rest") ||
			param.DefaultVal != nil || typeprint.HasFlag(param, "nonLiteralDefault") {
			return "", false, nil
		}
		childText, childDiag := ctx.builderExpr(param.Child)
		if childDiag != nil {
			return "", false, childDiag
		}
		slotParts = append(slotParts, fmt.Sprintf("%s.slot(%s, %s)", ctx.names.RT, quoteSingle(param.Name), childText))
	}
	returnNode := ctx.walk.Deref(node.Return)
	ctx.needs.useRT = true
	if len(slotParts) == 0 {
		// An omitted `params` group spells `() => R` exactly, so an empty list never prints.
		if returnNode != nil && returnNode.Kind == reflection.KindVoid {
			return ctx.names.RT + ".func()", true, nil
		}
		returnText, returnDiag := ctx.builderExpr(node.Return)
		if returnDiag != nil {
			return "", false, returnDiag
		}
		return fmt.Sprintf("%s.func({ret: %s})", ctx.names.RT, returnText), true, nil
	}
	returnText, returnDiag := ctx.builderExpr(node.Return)
	if returnDiag != nil {
		return "", false, returnDiag
	}
	return fmt.Sprintf("%s.func({params: [%s], ret: %s})", ctx.names.RT, strings.Join(slotParts, ", "), returnText), true, nil
}

// builderEscape spells a node as `getRunType<TypeText>()`, the escape for shapes with no
// value-first builder spelling. Type-argument resolution makes it id-exact by definition.
func (ctx *printContext) builderEscape(node *reflection.RunType) (string, *Diagnostic) {
	escapeText, escapeDiag := ctx.escapeTypeText(node)
	if escapeDiag != nil {
		return "", escapeDiag
	}
	ctx.needs.useGetRunType = true
	return fmt.Sprintf("%s<%s>()", ctx.names.GetRunType, escapeText), nil
}

// recordKeyText spells the KEY argument of `record(key, value)`: "" for the lone string key, which
// is record's implicit default, a single key's builder otherwise, and a union when a shape carries
// several signatures. keyed is false when the signatures carry DIFFERENT value types or readonly
// marks, which one `record` cannot say.
func (ctx *printContext) recordKeyText(indexes []typeprint.IndexSignature) (string, *Diagnostic, bool) {
	for _, index := range indexes[1:] {
		if index.Value.ID != indexes[0].Value.ID || index.Readonly != indexes[0].Readonly {
			return "", nil, false
		}
	}
	if len(indexes) == 1 && indexes[0].Key.Kind == reflection.KindString {
		return "", nil, true
	}
	keyTexts := make([]string, 0, len(indexes))
	for _, index := range indexes {
		keyText, keyDiag := ctx.builderExpr(index.Key)
		if keyDiag != nil {
			return "", keyDiag, false
		}
		keyTexts = append(keyTexts, keyText)
	}
	if len(keyTexts) == 1 {
		return keyTexts[0], nil, true
	}
	ctx.needs.useRT = true
	return fmt.Sprintf("%s.union([%s])", ctx.names.RT, strings.Join(sortArms(keyTexts), ", ")), nil, true
}

// collectionBuilder spells a Map / Set builder call, with the collection params bag as the trailing
// argument when the node carries one, mirroring the array arm. A payload outside the public bag
// escapes whole.
func (ctx *printContext) collectionBuilder(node *reflection.RunType, builder, argsText string) (string, *Diagnostic) {
	if !hasStructuralPayload(node) {
		ctx.needs.useRT = true
		return ctx.names.RT + "." + fmt.Sprintf("%s(%s)", builder, argsText), nil
	}
	if !structuralParamsPubliclySpellable(node.FormatAnnotation) {
		return ctx.builderEscape(node)
	}
	parts, partsDiag := ctx.structuralParts(node, structuralAnnotationParams(node), ctx.builderExpr, TargetBuilders)
	if partsDiag != nil {
		return "", partsDiag
	}
	ctx.needs.useRT = true
	return ctx.names.RT + "." + fmt.Sprintf("%s(%s, {%s})", builder, argsText, strings.Join(parts, ", ")), nil
}

// readonlyBuilder wraps in `RT.readonly(...)`, whose `Readonly<>` spells the written `readonly`.
func (ctx *printContext) readonlyBuilder(readonly bool, text string) string {
	ctx.needs.useRT = true
	if readonly {
		return fmt.Sprintf("%s.readonly(%s)", ctx.names.RT, text)
	}
	return text
}
