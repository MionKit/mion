package convert

// printtype.go is the TYPE-FIRST printer: a reflection RunType node to plain TypeScript type text.
// `typeExpr` is the entry, holding the reference / self checks, the cycle guard and the metadata
// intersection, and `typeExprCore` the kind dispatch. The builders target renders its embedded
// escape text through this printer too (print.go's escapeTypeText).

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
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
		node = ctx.deref(node)
		if node == nil {
			return false
		}
		if node.ID == ctx.rootID {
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
		members, indexes, diag := ctx.objectMembers(node)
		if diag != nil || len(indexes) != 1 || !plainStringIndex(members, indexes) {
			return false
		}
		return walk(indexes[0].value)
	}
	return walk(value)
}

// typeExpr renders a node's type-first spelling: reference and self checks, the cycle guard, then
// the user-metadata intersection around the core kind spelling.
func (ctx *printContext) typeExpr(node *reflection.RunType) (string, *Diagnostic) {
	node = ctx.deref(node)
	if node == nil {
		return "", unsupportedDiag(&reflection.RunType{Kind: reflection.KindRef}, ctx.decl)
	}
	if refText, refDiag, isRef := ctx.declRef(node, TargetType); isRef {
		return refText, refDiag
	}
	if ctx.flags&flagsReferenceChildren != 0 && len(ctx.walking) > 0 && typeModuleWorthy(node) {
		if ctx.flags&flagsJsonWire != 0 {
			return DeclRef(wireModuleKey(node.ID)), nil
		}
		return DeclRef(TypeModuleKey(node.ID)), nil
	}
	if ctx.flags&flagsDeclareNamedTypes != 0 {
		if aliasText, aliasDiag, isAlias := ctx.declarations.aliasRef(ctx, node); isAlias {
			return aliasText, aliasDiag
		}
	}
	leave, entered := ctx.enter(node)
	if !entered {
		return "", ctx.anonymousCycleDiag()
	}
	defer leave()
	if len(node.TypeMeta) == 0 || ctx.flags&flagsJsonWire != 0 {
		return ctx.typeExprCore(node)
	}
	// TypeMeta holds the open user-metadata objects a collapsed `base & {…}` intersection carried.
	// The type target restores the intersection spelling, and re-resolving collapses it back.
	baseText, baseDiag := ctx.typeExprCore(node)
	if baseDiag != nil {
		return "", baseDiag
	}
	// A union base binds looser than `&`, and an arrow base would swallow the intersection into its
	// return type.
	if node.Kind == reflection.KindUnion || node.Kind == reflection.KindFunction {
		baseText = "(" + baseText + ")"
	}
	parts := []string{baseText}
	for _, metaRef := range node.TypeMeta {
		meta := ctx.deref(metaRef)
		if meta == nil {
			return "", unsupportedDiag(node, ctx.decl)
		}
		metaText, metaDiag := ctx.typeExpr(meta)
		if metaDiag != nil {
			return "", metaDiag
		}
		parts = append(parts, metaText)
	}
	return strings.Join(parts, " & "), nil
}

// typeSuffixNeedsParens marks spellings binding looser than a postfix `[]` / `?`.
func typeSuffixNeedsParens(node *reflection.RunType) bool {
	if node == nil {
		return false
	}
	if node.Readonly && (node.Kind == reflection.KindArray || node.Kind == reflection.KindTuple) {
		return true
	}
	if len(node.TypeMeta) > 0 {
		return true
	}
	return node.Kind == reflection.KindUnion || node.Kind == reflection.KindFunction
}

// wrapForSuffix parenthesizes text that would misparse under a following suffix, unless it printed
// as a plain name.
func wrapForSuffix(node *reflection.RunType, text string) string {
	if !typeSuffixNeedsParens(node) || isIdentifierText(text) {
		return text
	}
	return "(" + text + ")"
}

// isIdentifierText reports a bare (possibly qualified) identifier spelling.
func isIdentifierText(text string) bool {
	if text == "" {
		return false
	}
	for _, char := range text {
		if !(char == '.' || char == '_' || char == '$' ||
			(char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9')) {
			return false
		}
	}
	return true
}

// typeExprCore is the kind dispatch behind typeExpr, without the reference / cycle / meta layer.
func (ctx *printContext) typeExprCore(node *reflection.RunType) (string, *Diagnostic) {
	jsonWire := ctx.flags&flagsJsonWire != 0
	if !jsonWire {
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
				return exactText, nil
			}
			if family.Temporal {
				brandText, ok := ctx.temporalBrandText(annotation, family)
				if !ok {
					return "", unsupportedFormatDiag(annotation.Name, ctx.decl)
				}
				return brandText, nil
			}
			ctx.needs.useTF = true
			if len(params) == 0 {
				return fmt.Sprintf("%s.%s", ctx.names.TF, family.TypeAlias), nil
			}
			paramsText, ok := printFormatParams(params, family.BigintParams)
			if !ok {
				return "", unsupportedFormatDiag(annotation.Name, ctx.decl)
			}
			return fmt.Sprintf("%s.%s<%s>", ctx.names.TF, family.TypeAlias, paramsText), nil
		}
	}
	switch node.Kind {
	case reflection.KindString:
		return "string", nil
	case reflection.KindNumber:
		return "number", nil
	case reflection.KindBoolean:
		return "boolean", nil
	case reflection.KindBigInt:
		if jsonWire {
			return "string", nil
		}
		return "bigint", nil
	case reflection.KindSymbol:
		if jsonWire {
			return ctx.wireNonData(node)
		}
		return "symbol", nil
	case reflection.KindNull:
		return "null", nil
	case reflection.KindUndefined:
		return "undefined", nil
	case reflection.KindVoid:
		if jsonWire {
			return "undefined", nil
		}
		return "void", nil
	case reflection.KindAny:
		return "any", nil
	case reflection.KindUnknown:
		return "unknown", nil
	case reflection.KindNever:
		return "never", nil
	case reflection.KindLiteral:
		if jsonWire {
			if hasFlag(node, "symbol") {
				return ctx.wireNonData(node)
			}
			if hasFlag(node, "bigint") {
				digits, ok := node.Literal.(string)
				if !ok {
					return "", unsupportedDiag(node, ctx.decl)
				}
				return quoteSingle(strings.TrimSuffix(digits, "n")), nil
			}
		}
		if ctx.flags&flagsDeclareUniqueSymbols != 0 && hasFlag(node, "symbol") {
			return ctx.uniqueSymbolText(node)
		}
		literalText, ok := literalValueText(node)
		if !ok {
			return "", unsupportedDiag(node, ctx.decl)
		}
		return literalText, nil
	case reflection.KindArray:
		childNode := ctx.deref(node.Child)
		childText, diag := ctx.typeExpr(childNode)
		if diag != nil {
			return "", diag
		}
		childText = wrapForSuffix(childNode, childText)
		arrayText := readonlyPrefix(node.Readonly) + childText + "[]"
		if !jsonWire && hasStructuralPayload(node) {
			if !structuralParamsPubliclySpellable(node.FormatAnnotation) {
				return ctx.rawStructuralBrandType(node, arrayText)
			}
			parts, partsDiag := ctx.structuralParts(node, structuralAnnotationParams(node), ctx.typeExpr, TargetType)
			if partsDiag != nil {
				return "", partsDiag
			}
			ctx.needs.useTF = true
			return fmt.Sprintf("%s.FormattedArray<%s, {%s}>", ctx.names.TF, arrayText, strings.Join(parts, ", ")), nil
		}
		return arrayText, nil
	case reflection.KindPromise:
		if jsonWire {
			return ctx.wireNonData(node)
		}
		childText, diag := ctx.typeExpr(node.Child)
		if diag != nil {
			return "", diag
		}
		return fmt.Sprintf("Promise<%s>", childText), nil
	case reflection.KindClass:
		if ctx.flags&flagsDataOnly != 0 && isUserClass(node) {
			// A class instance's data projection is its public data members, structurally.
			members, indexes, diag := ctx.objectMembers(node)
			if diag != nil {
				return "", diag
			}
			return ctx.objectLiteralText(members, indexes)
		}
		if ctx.flags&flagsDeclareNamedTypes != 0 && isUserClass(node) {
			// Its body prints in its own context, so a class closes its own cycles by name.
			return ctx.declarations.classRef(node)
		}
		switch node.SubKind {
		case reflection.SubKindDate:
			if jsonWire {
				return "string", nil
			}
			return "Date", nil
		case reflection.SubKindUrl:
			if jsonWire {
				return "string", nil
			}
			return "URL", nil
		case reflection.SubKindMap:
			arguments := ctx.nativeArguments(node)
			if len(arguments) != 2 {
				return "", unsupportedDiag(node, ctx.decl)
			}
			keyText, keyDiag := ctx.typeExpr(arguments[0])
			if keyDiag != nil {
				return "", keyDiag
			}
			valueText, valueDiag := ctx.typeExpr(arguments[1])
			if valueDiag != nil {
				return "", valueDiag
			}
			if jsonWire {
				return fmt.Sprintf("[%s, %s][]", keyText, valueText), nil
			}
			return ctx.collectionSpelling(node, fmt.Sprintf("Map<%s, %s>", keyText, valueText), "FormattedMap")
		case reflection.SubKindSet:
			arguments := ctx.nativeArguments(node)
			if len(arguments) != 1 {
				return "", unsupportedDiag(node, ctx.decl)
			}
			itemNode := ctx.deref(arguments[0])
			itemText, itemDiag := ctx.typeExpr(itemNode)
			if itemDiag != nil {
				return "", itemDiag
			}
			if jsonWire {
				return wrapForSuffix(itemNode, itemText) + "[]", nil
			}
			return ctx.collectionSpelling(node, fmt.Sprintf("Set<%s>", itemText), "FormattedSet")
		}
		if info, ok := reflection.TemporalInfoBySubKind(node.SubKind); ok {
			if jsonWire {
				return "string", nil
			}
			// The registry's Builtin is the qualified global spelling, in scope whenever the lib is
			// loaded, which the convert-temporal-lib-missing guard already established.
			return info.Builtin, nil
		}
		if isRegExpNode(node) {
			if jsonWire {
				return ctx.wireNonData(node)
			}
			return "RegExp", nil
		}
		if jsonWire && node.SubKind == reflection.SubKindNonSerializable {
			return ctx.wireNonData(node)
		}
		if ctx.flags&flagsDeclareNamedTypes != 0 && node.ClassRef != nil && node.SubKind == reflection.SubKindNonSerializable {
			return ctx.typeArgumentsText(ctx.declarations.builtinRef(node), node)
		}
		return ctx.classSpelling(node)
	case reflection.KindRegexp:
		if jsonWire {
			return ctx.wireNonData(node)
		}
		return "RegExp", nil
	case reflection.KindEnum:
		if ctx.flags&flagsDataOnly != 0 {
			return enumValuesText(node)
		}
		if ctx.flags&flagsDeclareNamedTypes != 0 {
			return ctx.declarations.enumRef(node)
		}
		return ctx.enumSpelling(node)
	case reflection.KindUnion:
		if jsonWire && ctx.wireHooks.UnionLayout != nil {
			if wire := ctx.wireHooks.UnionLayout(node); wire != nil && wire.Wraps {
				return ctx.wireUnionEnvelopeText(wire)
			}
		}
		var parts []string
		for _, armRef := range node.Children {
			armNode := ctx.deref(armRef)
			if ctx.flags&flagsDataOnly != 0 && reflection.NonDataOf(armNode, ctx.deref) != reflection.Data {
				continue
			}
			armText, diag := ctx.typeExpr(armNode)
			if diag != nil {
				return "", diag
			}
			// An arrow type as a union arm must parenthesize or it is a parse error; a metadata
			// intersection is fine under `|`.
			if armNode != nil && armNode.Kind == reflection.KindFunction && !isIdentifierText(armText) {
				armText = "(" + armText + ")"
			}
			parts = append(parts, armText)
		}
		if len(parts) == 0 {
			return "never", nil
		}
		return strings.Join(sortArms(parts), " | "), nil
	case reflection.KindObjectLiteral:
		members, indexes, diag := ctx.objectMembers(node)
		if diag != nil {
			return "", diag
		}
		var baseText string
		if len(indexes) > 0 && !plainStringIndex(members, indexes) {
			// The object-literal form spells a non-string key, several signatures and an index beside
			// named members alike, and is what the builders escape embeds as its type text.
			literalText, literalDiag := ctx.objectLiteralText(members, indexes)
			if literalDiag != nil {
				return "", literalDiag
			}
			baseText = literalText
		} else if len(indexes) > 0 && ctx.recordAliasWouldCycle(indexes[0].value) {
			// `Record<>` is a mapped ALIAS whose argument resolves while the declaration does, so a
			// value reaching back here is TS2456; the literal spelling defers and is legal.
			literalText, literalDiag := ctx.objectLiteralText(members, indexes)
			if literalDiag != nil {
				return "", literalDiag
			}
			baseText = literalText
		} else if len(indexes) > 0 {
			valueText, valueDiag := ctx.typeExpr(indexes[0].value)
			if valueDiag != nil {
				return "", valueDiag
			}
			baseText = fmt.Sprintf("Record<string, %s>", valueText)
		} else {
			literalText, literalDiag := ctx.objectLiteralText(members, nil)
			if literalDiag != nil {
				return "", literalDiag
			}
			baseText = literalText
		}
		if !jsonWire && hasStructuralPayload(node) {
			if !structuralParamsPubliclySpellable(node.FormatAnnotation) {
				return ctx.rawStructuralBrandType(node, baseText)
			}
			parts, partsDiag := ctx.structuralParts(node, structuralAnnotationParams(node), ctx.typeExpr, TargetType)
			if partsDiag != nil {
				return "", partsDiag
			}
			ctx.needs.useTF = true
			return fmt.Sprintf("%s.FormattedObject<%s, {%s}>", ctx.names.TF, baseText, strings.Join(parts, ", ")), nil
		}
		return baseText, nil
	case reflection.KindTuple:
		if _, ok := ctx.tupleMembers(node); !ok {
			return "", unsupportedDiag(node, ctx.decl)
		}
		if jsonWire && ctx.wireHooks.FixedTuples {
			return ctx.wireFixedTupleText(node)
		}
		var parts []string
		appendMember := func(memberRef *reflection.RunType) *Diagnostic {
			member := ctx.deref(memberRef)
			inner := ctx.deref(member.Child)
			innerText, diag := ctx.typeExpr(inner)
			if diag != nil {
				return diag
			}
			label := ""
			if member.Name != "" {
				label = member.Name
			}
			isRest := false
			for _, flag := range member.Flags {
				if flag == "rest" {
					isRest = true
				}
			}
			// Unions, metadata intersections and arrows bind looser than the `?` suffix and the rest
			// `[]`, so they parenthesize to keep their meaning.
			if isRest || member.Optional {
				innerText = wrapForSuffix(inner, innerText)
			}
			switch {
			case isRest && label != "":
				parts = append(parts, fmt.Sprintf("...%s: %s[]", label, innerText))
			case isRest:
				parts = append(parts, fmt.Sprintf("...%s[]", innerText))
			case member.Optional && label != "":
				parts = append(parts, fmt.Sprintf("%s?: %s", label, innerText))
			case member.Optional:
				parts = append(parts, innerText+"?")
			case label != "":
				parts = append(parts, fmt.Sprintf("%s: %s", label, innerText))
			default:
				parts = append(parts, innerText)
			}
			return nil
		}
		for _, memberRef := range node.Children {
			if diag := appendMember(memberRef); diag != nil {
				return "", diag
			}
		}
		return readonlyPrefix(node.Readonly && !jsonWire) + "[" + strings.Join(parts, ", ") + "]", nil
	case reflection.KindFunction:
		if jsonWire {
			return ctx.wireNonData(node)
		}
		return ctx.functionTypeText(node)
	case reflection.KindTemplateLiteral:
		templateText, ok := ctx.templateLiteralText(node)
		if !ok {
			return "", unsupportedDiag(node, ctx.decl)
		}
		return templateText, nil
	case reflection.KindObject:
		return "object", nil
	}
	return "", unsupportedDiag(node, ctx.decl)
}

// wireNonData spells a node no JSON encoder can write: `null` under flagsWireNonDataNull, else refused. Its encoder
// always throws, so no value ever fills the slot; `null` because scriptc has no array representation for `never`.
func (ctx *printContext) wireNonData(node *reflection.RunType) (string, *Diagnostic) {
	if ctx.flags&flagsWireNonDataNull != 0 {
		return "null", nil
	}
	return "", unsupportedDiag(node, ctx.decl)
}

func (ctx *printContext) wireFixedTupleText(node *reflection.RunType) (string, *Diagnostic) {
	parts := make([]string, 0, len(node.Children))
	for _, memberRef := range node.Children {
		member := ctx.deref(memberRef)
		inner := ctx.deref(member.Child)
		innerText, diag := ctx.typeExpr(inner)
		if diag != nil {
			return "", diag
		}
		switch {
		case hasFlag(member, "rest"):
			parts = append(parts, wrapForSuffix(inner, innerText)+"[]")
		case member.Optional:
			marker := "null"
			if ctx.wireHooks.AbsentMarker != nil {
				marker = ctx.wireHooks.AbsentMarker(inner)
			}
			parts = append(parts, innerText+" | "+marker)
		default:
			parts = append(parts, innerText)
		}
	}
	return "[" + strings.Join(parts, ", ") + "]", nil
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

// parameterListText renders a signature-bearing node's parameter list.
func (ctx *printContext) parameterListText(node *reflection.RunType) (string, *Diagnostic) {
	var parts []string
	for index, paramRef := range node.Parameters {
		param := ctx.deref(paramRef)
		if param == nil {
			return "", unsupportedDiag(node, ctx.decl)
		}
		if param.DefaultVal != nil || hasFlag(param, "nonLiteralDefault") {
			// A parameter default carries reflection information no printed form spells, so it
			// refuses rather than drops it.
			return "", &Diagnostic{Code: CodeUnsupportedKind, Severity: SeverityError, Decl: declLabel(ctx.decl),
				Message: fmt.Sprintf("parameter %q carries a default value, which has no conversion spelling yet", param.Name)}
		}
		innerText, innerDiag := ctx.typeExpr(param.Child)
		if innerDiag != nil {
			return "", innerDiag
		}
		name := param.Name
		if name == "" {
			name = fmt.Sprintf("arg%d", index)
		}
		isRest := false
		for _, flag := range param.Flags {
			if flag == "rest" {
				isRest = true
			}
		}
		switch {
		case isRest:
			// A rest parameter's child IS the array type.
			parts = append(parts, fmt.Sprintf("...%s: %s", name, innerText))
		case param.Optional:
			parts = append(parts, fmt.Sprintf("%s?: %s", name, innerText))
		default:
			parts = append(parts, fmt.Sprintf("%s: %s", name, innerText))
		}
	}
	return strings.Join(parts, ", "), nil
}

// templateLiteralText reconstructs the backtick spelling from the reflected texts and spans.
func (ctx *printContext) templateLiteralText(node *reflection.RunType) (string, bool) {
	payload, ok := node.Literal.(map[string]any)
	if !ok {
		return "", false
	}
	inner, ok := payload["templateLiteral"].(map[string]any)
	if !ok {
		return "", false
	}
	texts, textsOK := inner["texts"].([]any)
	placeholders, placeholdersOK := inner["placeholders"].([]any)
	if !textsOK || !placeholdersOK || len(texts) != len(placeholders)+1 {
		return "", false
	}
	var out strings.Builder
	out.WriteByte('`')
	for index, placeholder := range placeholders {
		text, textOK := texts[index].(string)
		if !textOK {
			return "", false
		}
		out.WriteString(escapeTemplateText(text))
		span, spanOK := placeholder.(map[string]any)
		if !spanOK {
			return "", false
		}
		spanText, spanTextOK := templateSpanText(span)
		if !spanTextOK {
			return "", false
		}
		out.WriteString("${" + spanText + "}")
	}
	lastText, lastOK := texts[len(texts)-1].(string)
	if !lastOK {
		return "", false
	}
	out.WriteString(escapeTemplateText(lastText))
	out.WriteByte('`')
	return out.String(), true
}

// templateSpanText spells one placeholder span (an atomic kind or a literal).
func templateSpanText(span map[string]any) (string, bool) {
	kind, ok := spanKind(span["kind"])
	if !ok {
		return "", false
	}
	switch kind {
	case reflection.KindString:
		return "string", true
	case reflection.KindNumber:
		return "number", true
	case reflection.KindBigInt:
		return "bigint", true
	case reflection.KindAny:
		return "any", true
	case reflection.KindUnknown:
		return "unknown", true
	case reflection.KindLiteral:
		switch literal := span["literal"].(type) {
		case string:
			return quoteSingle(literal), true
		case float64:
			return formatNumberLiteral(literal)
		case bool:
			return strconv.FormatBool(literal), true
		}
	}
	return "", false
}

// escapeTemplateText escapes a literal segment for a backtick template. A raw CR must be escaped:
// the TS scanner normalizes CR / CRLF to LF in cooked template text, silently changing the literal.
func escapeTemplateText(text string) string {
	replacer := strings.NewReplacer("\\", "\\\\", "`", "\\`", "${", "\\${", "\r", "\\r")
	return replacer.Replace(text)
}

// objectLiteralText renders an object shape as a TypeScript object literal: its named members, then
// one `[key: K]: V` clause per index signature. The type target prints it directly, and the builders
// escape embeds it when its own form has no word for the shape.
func (ctx *printContext) objectLiteralText(members []*objectMember, indexes []indexSignature) (string, *Diagnostic) {
	texts, diag := ctx.objectMemberTexts(members, indexes)
	if diag != nil {
		return "", diag
	}
	return "{" + strings.Join(texts, "; ") + "}", nil
}

// objectMemberTexts prints each member, then each index signature, for an object literal or a class body.
func (ctx *printContext) objectMemberTexts(members []*objectMember, indexes []indexSignature) ([]string, *Diagnostic) {
	texts := make([]string, 0, len(members)+len(indexes))
	for _, member := range members {
		text, diag := ctx.objectMemberText(member)
		if diag != nil {
			return nil, diag
		}
		texts = append(texts, text)
	}
	indexTexts, indexDiag := ctx.indexSignatureTexts(indexes)
	if indexDiag != nil {
		return nil, indexDiag
	}
	return append(texts, indexTexts...), nil
}

func (ctx *printContext) objectMemberText(member *objectMember) (string, *Diagnostic) {
	prefix := nonEnumerableTag(member.nonEnumerable) + jsDocTagLine(member.accessorTag) + member.modifiers
	optionalMark := ""
	if member.optional {
		optionalMark = "?"
	}
	if member.typeless {
		return prefix + readonlyPrefix(member.readonly) + member.key, nil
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
			return fmt.Sprintf("%s%s%s%s: (%s) => %s", prefix, readonlyPrefix(member.readonly), member.key, optionalMark, paramsText, returnText), nil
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
	return fmt.Sprintf("%s%s%s%s: %s", prefix, readonlyPrefix(member.readonly), member.key, optionalMark, innerText), nil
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

func (ctx *printContext) indexSignatureTexts(indexes []indexSignature) ([]string, *Diagnostic) {
	widenString := ctx.flags&flagsJsonWire != 0 && len(indexes) > 1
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
		if widenString && !seenVals[valueText] {
			seenVals[valueText] = true
			unionVals = append(unionVals, valueText)
		}
	}
	widened := strings.Join(unionVals, " | ")
	out := make([]string, len(indexes))
	for i, index := range indexes {
		valueText := valTexts[i]
		if widenString && index.key.Kind == reflection.KindString {
			valueText = widened
		}
		out[i] = fmt.Sprintf("%s[key: %s]: %s", readonlyPrefix(index.readonly), keyTexts[i], valueText)
	}
	return out, nil
}

// plainStringIndex reports the shape value-first `record(...)` says directly; `Record<>` cannot say `readonly`.
func plainStringIndex(members []*objectMember, indexes []indexSignature) bool {
	return len(indexes) == 1 && len(members) == 0 && indexes[0].key.Kind == reflection.KindString && !indexes[0].readonly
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

func readonlyPrefix(readonly bool) string {
	if readonly {
		return "readonly "
	}
	return ""
}
