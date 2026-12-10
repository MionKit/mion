package typefunctions

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func parseFamilyTag(ctx *EmitContext) string {
	if ctx != nil && ctx.walker != nil && ctx.walker.FamilyTag != "" {
		return ctx.walker.FamilyTag
	}
	return "prs"
}

func hasAnyParsePostConstraints(rt *reflection.RunType, ctx *EmitContext) bool {
	if rt == nil {
		return false
	}
	var refTable map[string]*reflection.RunType
	if ctx != nil && ctx.walker != nil {
		refTable = ctx.walker.RefTable
	}
	found := false
	reflection.WalkGraph(rt, refTable, func(node *reflection.RunType) reflection.WalkAction {
		if hasParsePostConstraints(node) {
			found = true
			return reflection.WalkStop
		}
		return reflection.WalkContinue
	})
	return found
}

func hasParseGroupingBlockerInSubtree(rt *reflection.RunType, ctx *EmitContext) bool {
	if rt == nil {
		return true
	}
	var refTable map[string]*reflection.RunType
	if ctx != nil && ctx.walker != nil {
		refTable = ctx.walker.RefTable
	}
	tag := parseFamilyTag(ctx)
	blocked := false
	reflection.WalkGraph(rt, refTable, func(node *reflection.RunType) reflection.WalkAction {
		if node.NotSupported || node.IsCircular || overrideHashForTag(node, tag) != "" || len(node.PatternProps) > 0 {
			blocked = true
			return reflection.WalkStop
		}
		if node.Kind == reflection.KindClass && node.SubKind == reflection.SubKindNone && userClassName(node) != "" {
			blocked = true
			return reflection.WalkStop
		}
		return reflection.WalkContinue
	})
	return blocked
}

// baseShapeKey computes a canonical key for rt ignoring FormatAnnotation, Contains, and PropNames
// while preserving exact structural shape, property optionality, and wire types.
func baseShapeKey(rt *reflection.RunType, ctx *EmitContext) (string, bool) {
	return baseShapeKeyWalk(rt, ctx, map[*reflection.RunType]bool{})
}

func baseShapeKeyWalk(rt *reflection.RunType, ctx *EmitContext, visited map[*reflection.RunType]bool) (string, bool) {
	if rt == nil {
		return "", false
	}
	if rt.Kind == reflection.KindRef {
		rt = ctx.ResolveRef(rt)
		if rt == nil {
			return "", false
		}
	}
	if rt.NotSupported || rt.IsCircular || overrideHashForTag(rt, parseFamilyTag(ctx)) != "" || len(rt.PatternProps) > 0 {
		return "", false
	}
	if visited[rt] {
		return "", false
	}
	visited[rt] = true
	defer delete(visited, rt)

	switch rt.Kind {
	case reflection.KindAny:
		if len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0 {
			return "", false
		}
		return "any", true
	case reflection.KindUnknown:
		if len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0 {
			return "", false
		}
		return "unknown", true
	case reflection.KindVoid:
		return "void", true
	case reflection.KindObject:
		return "object", true
	case reflection.KindString:
		return "string", true
	case reflection.KindNumber:
		return "number", true
	case reflection.KindBoolean:
		return "boolean", true
	case reflection.KindBigInt:
		return "bigint", true
	case reflection.KindNull:
		return "null", true
	case reflection.KindUndefined:
		return "undefined", true
	case reflection.KindLiteral:
		return baseShapeKeyLiteral(rt)
	case reflection.KindTemplateLiteral:
		return baseShapeKeyTemplateLiteral(rt)
	case reflection.KindEnum:
		return baseShapeKeyEnum(rt)
	case reflection.KindClass:
		return baseShapeKeyClass(rt, ctx, visited)
	case reflection.KindObjectLiteral:
		return baseShapeKeyObject(rt, ctx, visited)
	case reflection.KindArray:
		return baseShapeKeyArray(rt, ctx, visited)
	case reflection.KindTuple:
		return baseShapeKeyTuple(rt, ctx, visited)
	case reflection.KindUnion:
		return baseShapeKeyUnion(rt, ctx)
	case reflection.KindNever,
		reflection.KindSymbol,
		reflection.KindRegexp,
		reflection.KindProperty,
		reflection.KindMethod,
		reflection.KindFunction,
		reflection.KindParameter,
		reflection.KindPromise,
		reflection.KindTypeParameter,
		reflection.KindIntersection,
		reflection.KindTupleMember,
		reflection.KindEnumMember,
		reflection.KindRest,
		reflection.KindIndexSignature,
		reflection.KindPropertySignature,
		reflection.KindMethodSignature,
		reflection.KindInfer,
		reflection.KindCallSignature:
		return "", false
	default:
		return "", false
	}
}

func baseShapeKeyLiteral(rt *reflection.RunType) (string, bool) {
	switch literalFlavour(rt) {
	case litSymbol:
		return "", false
	case litBigInt:
		decimal, ok := rt.Literal.(string)
		if !ok || !IsDecimalInteger(decimal) {
			return "", false
		}
		return "litBig:" + decimal, true
	default:
		lit, err := jsLiteralFromAny(rt.Literal)
		if err != nil {
			return "", false
		}
		return "lit:" + lit, true
	}
}

func baseShapeKeyTemplateLiteral(rt *reflection.RunType) (string, bool) {
	if regex, ok := buildTemplateLiteralRegex(rt); ok {
		return "tl:" + regex, true
	}
	return "tl:*", true
}

func baseShapeKeyEnum(rt *reflection.RunType) (string, bool) {
	if len(rt.Values) == 0 {
		return "", false
	}
	parts := make([]string, 0, len(rt.Values))
	for _, item := range rt.Values {
		lit, err := jsLiteralFromAny(item)
		if err != nil {
			return "", false
		}
		parts = append(parts, lit)
	}
	return "enum(" + strings.Join(parts, ",") + ")", true
}

func baseShapeKeyClass(rt *reflection.RunType, ctx *EmitContext, visited map[*reflection.RunType]bool) (string, bool) {
	if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
		return "temporal:" + info.Builtin, true
	}
	switch rt.SubKind {
	case reflection.SubKindDate:
		return "date", true
	case reflection.SubKindUrl:
		return "url", true
	case reflection.SubKindSet:
		itemKey, ok := baseShapeKeyWalk(setItemType(rt, ctx), ctx, visited)
		if !ok {
			return "", false
		}
		return "set(" + itemKey + ")", true
	case reflection.SubKindMap:
		keyType, valType := mapKeyValueTypes(rt, ctx)
		keyKey, ok := baseShapeKeyWalk(keyType, ctx, visited)
		if !ok {
			return "", false
		}
		valKey, ok := baseShapeKeyWalk(valType, ctx, visited)
		if !ok {
			return "", false
		}
		return "map(" + keyKey + "," + valKey + ")", true
	case reflection.SubKindNone:
		if userClassName(rt) != "" {
			return "", false
		}
		return baseShapeKeyObject(rt, ctx, visited)
	default:
		return "", false
	}
}

func baseShapeKeyObject(rt *reflection.RunType, ctx *EmitContext, visited map[*reflection.RunType]bool) (string, bool) {
	if isCallableValue(rt, ctx) || len(rt.PatternProps) > 0 || objectHasIndexSignature(rt, ctx) {
		return "", false
	}
	slots := collectCompactDeclaredSlots(rt, ctx)
	parts := make([]string, 0, len(slots))
	for _, slot := range slots {
		childKey, ok := baseShapeKeyWalk(slot.childRef, ctx, visited)
		if !ok {
			return "", false
		}
		opt := "r"
		if slot.optional {
			opt = "o"
		}
		if slot.nonEnumerable {
			opt += "n"
		}
		parts = append(parts, strconv.Quote(slot.name)+":"+opt+":"+childKey)
	}
	sort.Strings(parts)
	return "obj{" + strings.Join(parts, ",") + "}", true
}

func baseShapeKeyArray(rt *reflection.RunType, ctx *EmitContext, visited map[*reflection.RunType]bool) (string, bool) {
	if rt.Child == nil {
		return "", false
	}
	childKey, ok := baseShapeKeyWalk(rt.Child, ctx, visited)
	if !ok {
		return "", false
	}
	return "arr(" + childKey + ")", true
}

func baseShapeKeyTuple(rt *reflection.RunType, ctx *EmitContext, visited map[*reflection.RunType]bool) (string, bool) {
	members := tupleMembers(rt, ctx)
	parts := make([]string, 0, len(members))
	for _, member := range members {
		flags := "r"
		if member.Optional {
			flags = "o"
		}
		if isRestTupleMember(member) {
			flags = "rest"
		}
		childKey := "nil"
		if member.Child != nil {
			if ctx.ResolveRef(member.Child) == nil {
				childKey = "undef"
			} else {
				var ok bool
				childKey, ok = baseShapeKeyWalk(member.Child, ctx, visited)
				if !ok {
					return "", false
				}
			}
		}
		parts = append(parts, positionStr(member)+":"+flags+":"+childKey)
	}
	return "tup(" + strings.Join(parts, ",") + ")", true
}

func baseShapeKeyUnion(rt *reflection.RunType, ctx *EmitContext) (string, bool) {
	if rt.ID == "" || hasAnyParsePostConstraints(rt, ctx) || hasParseGroupingBlockerInSubtree(rt, ctx) {
		return "", false
	}
	return "union:" + rt.ID, true
}

func compileParseBaseChild(strategy parseStrategy) parseChildCompiler {
	return func(ctx *EmitContext, child *reflection.RunType, prefix string) (string, RTCode, bool) {
		if child == nil {
			return "", RTCode{}, true
		}
		resolved := ctx.ResolveRef(child)
		if resolved == nil || !hasAnyParsePostConstraints(resolved, ctx) {
			return compileParseChild(ctx, child, prefix)
		}
		varName := ctx.NextLocalVar(prefix)
		savedV := ctx.Vλl
		ctx.Vλl = varName
		rtCode := emitBaseParse(resolved, ctx, varName, strategy, false)
		ctx.Vλl = savedV
		return varName, rtCode, rtCode.Type != CodeNS
	}
}

func emitBaseParse(rt *reflection.RunType, ctx *EmitContext, v string, strategy parseStrategy, unionObjectRoot bool) RTCode {
	if rt == nil {
		return RTCode{Code: "", Type: CodeNS}
	}
	childCompiler := compileParseBaseChild(strategy)
	switch rt.Kind {
	case reflection.KindObjectLiteral:
		if unionObjectRoot && strategy == parseStrategyCompact {
			return emitKeyedObjectParseWith(rt, ctx, v, false, childCompiler)
		}
		if strategy == parseStrategyCompact && !objectHasIndexSignature(rt, ctx) {
			return emitCompactObjectParseWith(rt, ctx, v, childCompiler)
		}
		return emitKeyedObjectParseWith(rt, ctx, v, strategy == parseStrategyMutate, childCompiler)
	case reflection.KindClass:
		switch rt.SubKind {
		case reflection.SubKindSet:
			return emitSetParseWith(rt, ctx, v, childCompiler)
		case reflection.SubKindMap:
			return emitMapParseWith(rt, ctx, v, childCompiler)
		case reflection.SubKindNone:
			if unionObjectRoot && strategy == parseStrategyCompact {
				return emitKeyedObjectParseWith(rt, ctx, v, false, childCompiler)
			}
			if strategy == parseStrategyCompact && !objectHasIndexSignature(rt, ctx) {
				return emitCompactObjectParseWith(rt, ctx, v, childCompiler)
			}
			return emitKeyedObjectParseWith(rt, ctx, v, strategy == parseStrategyMutate, childCompiler)
		default:
			return emitClassParse(rt, ctx, v, strategy)
		}
	case reflection.KindArray:
		return emitArrayParseWith(rt, ctx, v, strategy, childCompiler)
	case reflection.KindTuple:
		return emitTupleParseWith(rt, ctx, v, strategy, childCompiler)
	default:
		savedV := ctx.Vλl
		ctx.Vλl = v
		code := emitParseKind(rt, ctx, strategy)
		ctx.Vλl = savedV
		return code
	}
}

func emitPostConstraintPredicate(rt *reflection.RunType, ctx *EmitContext, targetExpr string) (string, bool) {
	if rt == nil {
		return "", false
	}
	if rt.Kind == reflection.KindRef {
		rt = ctx.ResolveRef(rt)
		if rt == nil {
			return "", false
		}
	}

	var parts []string
	if rt.FormatAnnotation != nil {
		if emitter, ok := formats.LookupForRunType(rt); ok {
			if validator, ok := emitter.(formats.ParamValidator); ok {
				for _, msg := range validator.ValidateParams(rt.FormatAnnotation) {
					ctx.EmitDiagnostic(diagnostics.CodeFMTInvalidParams, msg)
				}
			}
			if valCheck := emitter.EmitValidateCheck(rt.FormatAnnotation, targetExpr, ctx); valCheck != "" {
				parts = append(parts, "("+valCheck+")")
			}
		}
	}
	if len(rt.Contains) > 0 {
		for _, msg := range containsContradictions(rt) {
			ctx.EmitDiagnostic(diagnostics.CodeFMTInvalidParams, msg)
		}
		for _, containsCheck := range rt.Contains {
			parts = append(parts, "("+emitParseContainsPredicate(ctx, rt, containsCheck, targetExpr)+")")
		}
	}
	if len(rt.PropNames) > 0 {
		for _, propNames := range rt.PropNames {
			if check := emitParsePropNamesPredicate(ctx, propNames, targetExpr); check != "" {
				parts = append(parts, "("+check+")")
			}
		}
	}

	childPred, ok := emitChildPostConstraintPredicate(rt, ctx, targetExpr)
	if !ok {
		return "", false
	}
	if childPred != "" {
		parts = append(parts, childPred)
	}
	return strings.Join(parts, " && "), true
}

func emitChildPostConstraintPredicate(rt *reflection.RunType, ctx *EmitContext, targetExpr string) (string, bool) {
	switch rt.Kind {
	case reflection.KindObjectLiteral:
		return emitObjectPostConstraintPredicate(rt, ctx, targetExpr)
	case reflection.KindClass:
		return emitClassPostConstraintPredicate(rt, ctx, targetExpr)
	case reflection.KindArray:
		return emitArrayPostConstraintPredicate(rt, ctx, targetExpr)
	case reflection.KindTuple:
		return emitTuplePostConstraintPredicate(rt, ctx, targetExpr)
	case reflection.KindAny,
		reflection.KindUnknown,
		reflection.KindVoid,
		reflection.KindObject,
		reflection.KindString,
		reflection.KindNumber,
		reflection.KindBoolean,
		reflection.KindBigInt,
		reflection.KindNull,
		reflection.KindUndefined,
		reflection.KindLiteral,
		reflection.KindTemplateLiteral,
		reflection.KindEnum,
		reflection.KindUnion:
		return "", true
	case reflection.KindNever,
		reflection.KindSymbol,
		reflection.KindRegexp,
		reflection.KindProperty,
		reflection.KindMethod,
		reflection.KindFunction,
		reflection.KindParameter,
		reflection.KindPromise,
		reflection.KindTypeParameter,
		reflection.KindIntersection,
		reflection.KindTupleMember,
		reflection.KindEnumMember,
		reflection.KindRest,
		reflection.KindIndexSignature,
		reflection.KindPropertySignature,
		reflection.KindMethodSignature,
		reflection.KindInfer,
		reflection.KindCallSignature:
		return "", false
	default:
		return "", false
	}
}

func emitObjectPostConstraintPredicate(rt *reflection.RunType, ctx *EmitContext, targetExpr string) (string, bool) {
	slots := collectCompactDeclaredSlots(rt, ctx)
	var parts []string
	for _, slot := range slots {
		accessor := propertyAccessor(targetExpr, slot.name, slot.isSafeName)
		childPred, ok := emitPostConstraintPredicate(slot.childRef, ctx, accessor)
		if !ok {
			return "", false
		}
		if childPred == "" {
			continue
		}
		if slot.optional {
			parts = append(parts, "(!("+namedPropertyPresenceTest(slot.name, targetExpr, accessor)+") || ("+childPred+"))")
		} else {
			parts = append(parts, "("+childPred+")")
		}
	}
	return strings.Join(parts, " && "), true
}

func emitClassPostConstraintPredicate(rt *reflection.RunType, ctx *EmitContext, targetExpr string) (string, bool) {
	switch rt.SubKind {
	case reflection.SubKindNone:
		return emitObjectPostConstraintPredicate(rt, ctx, targetExpr)
	case reflection.SubKindSet:
		itemType := setItemType(rt, ctx)
		if !hasAnyParsePostConstraints(itemType, ctx) {
			return "", true
		}
		elVar := ctx.NextLocalVar("el")
		childPred, ok := emitPostConstraintPredicate(itemType, ctx, elVar)
		if !ok {
			return "", false
		}
		if childPred == "" {
			return "", true
		}
		paramName := ctx.NextLocalVar("x")
		body := "for (const " + elVar + " of " + paramName + ") {if (!(" + childPred + ")) return false;} return true;"
		return hoistBoolPredicateFn(ctx, paramName, body, targetExpr), true
	case reflection.SubKindMap:
		keyType, valType := mapKeyValueTypes(rt, ctx)
		if !hasAnyParsePostConstraints(keyType, ctx) && !hasAnyParsePostConstraints(valType, ctx) {
			return "", true
		}
		entryVar := ctx.NextLocalVar("e")
		var checks []string
		if hasAnyParsePostConstraints(keyType, ctx) {
			keyPred, ok := emitPostConstraintPredicate(keyType, ctx, entryVar+"[0]")
			if !ok {
				return "", false
			}
			if keyPred != "" {
				checks = append(checks, "("+keyPred+")")
			}
		}
		if hasAnyParsePostConstraints(valType, ctx) {
			valPred, ok := emitPostConstraintPredicate(valType, ctx, entryVar+"[1]")
			if !ok {
				return "", false
			}
			if valPred != "" {
				checks = append(checks, "("+valPred+")")
			}
		}
		if len(checks) == 0 {
			return "", true
		}
		paramName := ctx.NextLocalVar("x")
		body := "for (const " + entryVar + " of " + paramName + ") {if (!(" + strings.Join(checks, " && ") + ")) return false;} return true;"
		return hoistBoolPredicateFn(ctx, paramName, body, targetExpr), true
	default:
		return "", true
	}
}

func emitArrayPostConstraintPredicate(rt *reflection.RunType, ctx *EmitContext, targetExpr string) (string, bool) {
	if rt.Child == nil || !hasAnyParsePostConstraints(rt.Child, ctx) {
		return "", true
	}
	paramName := ctx.NextLocalVar("x")
	iVar := ctx.NextLocalVar("i")
	childPred, ok := emitPostConstraintPredicate(rt.Child, ctx, paramName+"["+iVar+"]")
	if !ok {
		return "", false
	}
	if childPred == "" {
		return "", true
	}
	body := "for (let " + iVar + " = 0; " + iVar + " < " + paramName + ".length; " + iVar + "++) {if (!(" + childPred + ")) return false;} return true;"
	return hoistBoolPredicateFn(ctx, paramName, body, targetExpr), true
}

func emitTuplePostConstraintPredicate(rt *reflection.RunType, ctx *EmitContext, targetExpr string) (string, bool) {
	members := tupleMembers(rt, ctx)
	var parts []string
	for _, member := range members {
		if member.Child == nil || !hasAnyParsePostConstraints(member.Child, ctx) {
			continue
		}
		idxLit := positionStr(member)
		if isRestTupleMember(member) {
			paramName := ctx.NextLocalVar("x")
			iVar := ctx.NextLocalVar("i")
			childPred, ok := emitPostConstraintPredicate(member.Child, ctx, paramName+"["+iVar+"]")
			if !ok {
				return "", false
			}
			if childPred == "" {
				continue
			}
			body := "for (let " + iVar + " = " + idxLit + "; " + iVar + " < " + paramName + ".length; " + iVar + "++) {if (!(" + childPred + ")) return false;} return true;"
			parts = append(parts, hoistBoolPredicateFn(ctx, paramName, body, targetExpr))
			continue
		}
		accessor := targetExpr + "[" + idxLit + "]"
		childPred, ok := emitPostConstraintPredicate(member.Child, ctx, accessor)
		if !ok {
			return "", false
		}
		if childPred == "" {
			continue
		}
		if member.Optional {
			parts = append(parts, "("+idxLit+" >= "+targetExpr+".length || "+accessor+" === undefined || ("+childPred+"))")
		} else {
			parts = append(parts, "("+childPred+")")
		}
	}
	return strings.Join(parts, " && "), true
}

func hoistBoolPredicateFn(ctx *EmitContext, paramName, body, targetExpr string) string {
	return ctx.walker.createFnInContext(body, CodeRB, []string{paramName + ctx.walker.tsAnn(": any")}, []string{targetExpr})
}

func emitParseContainsPredicate(ctx *EmitContext, rt *reflection.RunType, containsCheck *reflection.ContainsCheck, targetExpr string) string {
	resolved := ctx.ResolveRef(containsCheck.Child)
	if resolved == nil {
		panic("parse: unresolvable contains child — dropping it would silently weaken validation")
	}
	boundsOK := func(countExpr string) string {
		cond := countExpr + " >= " + formats.FormatNumber(containsCheck.Min)
		if containsCheck.Max >= 0 {
			cond += " && " + countExpr + " <= " + formats.FormatNumber(containsCheck.Max)
		}
		return cond
	}
	paramName := ctx.NextLocalVar("x")
	savedV := ctx.Vλl
	ctx.Vλl = paramName
	loop := containsLoop(ctx, rt)
	ctx.Vλl = savedV

	matchExpr, noop, supported := parseValidateMatchExpr(ctx, resolved, loop.itemExpr)
	if noop {
		savedV = ctx.Vλl
		ctx.Vλl = targetExpr
		directLoop := containsLoop(ctx, rt)
		ctx.Vλl = savedV
		return boundsOK(directLoop.countExpr)
	}
	if !supported {
		return boundsOK("0")
	}
	nVar := ctx.NextLocalVar("cn")
	body := "let " + nVar + " = 0;" + loop.head + "{if (" + matchExpr + ") " + nVar + "++;} return " + boundsOK(nVar) + ";"
	return hoistBoolPredicateFn(ctx, paramName, body, targetExpr)
}

func emitParsePropNamesPredicate(ctx *EmitContext, propNames *reflection.RunType, targetExpr string) string {
	resolved := ctx.ResolveRef(propNames)
	if resolved == nil {
		panic("parse: unresolvable propertyNames child — dropping it would silently weaken validation")
	}
	kVar := ctx.NextLocalVar("pk")
	matchExpr, noop, supported := parseValidateMatchExpr(ctx, resolved, kVar)
	if noop {
		return ""
	}
	paramName := ctx.NextLocalVar("x")
	if !supported {
		body := "for (const " + kVar + " in " + paramName + ") {return false;} return true;"
		return hoistBoolPredicateFn(ctx, paramName, body, targetExpr)
	}
	body := "for (const " + kVar + " in " + paramName + ") {if (!(" + matchExpr + ")) return false;} return true;"
	return hoistBoolPredicateFn(ctx, paramName, body, targetExpr)
}

func emitGroupedPostConstraintPred(members []*reflection.RunType, ctx *EmitContext, targetVar string) (pred string, unconstrained bool, ok bool) {
	preds := make([]string, 0, len(members))
	for _, member := range members {
		armPred, armOK := emitPostConstraintPredicate(member, ctx, targetVar)
		if !armOK {
			return "", false, false
		}
		if armPred == "" {
			unconstrained = true
		} else {
			preds = append(preds, "("+armPred+")")
		}
	}
	if unconstrained {
		return "", true, true
	}
	return strings.Join(preds, " || "), false, true
}

// directBaseWireGuard returns a pure boolean wire-type check for JSON-natural scalar base shapes,
// allowing grouped scalar format arms to avoid try/catch even inside mixed unions.
func directBaseWireGuard(rt *reflection.RunType, ctx *EmitContext, v string) (string, bool) {
	if rt == nil {
		return "", false
	}
	switch rt.Kind {
	case reflection.KindString:
		return "typeof " + v + " === 'string'", true
	case reflection.KindBoolean:
		return "typeof " + v + " === 'boolean'", true
	case reflection.KindNull:
		return v + " === null", true
	case reflection.KindNumber:
		switch ctx.NumberMode() {
		case constants.NumberModeTypeof:
			return "typeof " + v + " === 'number'", true
		case constants.NumberModeNotNaN:
			return "typeof " + v + " === 'number' && !Number.isNaN(" + v + ")", true
		default:
			return "typeof " + v + " === 'number' && Number.isFinite(" + v + ")", true
		}
	case reflection.KindLiteral:
		if lit, ok := plainLiteralJS(rt); ok {
			return v + " === " + lit, true
		}
		return "", false
	case reflection.KindEnum:
		if len(rt.Values) == 0 {
			return "", false
		}
		parts := make([]string, 0, len(rt.Values))
		for _, item := range rt.Values {
			lit, err := jsLiteralFromAny(item)
			if err != nil {
				return "", false
			}
			parts = append(parts, v+" === "+lit)
		}
		return "(" + strings.Join(parts, " || ") + ")", true
	case reflection.KindTemplateLiteral:
		regex, ok := buildTemplateLiteralRegex(rt)
		if !ok {
			return "typeof " + v + " === 'string'", true
		}
		reVar := ctx.NextLocalVar("reTL")
		if !ctx.HasContextItem(reVar) {
			ctx.SetContextItem(reVar, "const "+reVar+" = new RegExp("+quoteJSDouble(regex)+")")
		}
		return "typeof " + v + " === 'string' && " + reVar + ".test(" + v + ")", true
	}
	return "", false
}

func isScalarDisjointKind(kind reflection.ReflectionKind) bool {
	switch kind {
	case reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindNull:
		return true
	default:
		return false
	}
}

func emitGroupedNonEnvelopedAtomics(ctx *EmitContext, v string, members []FlatAtomic, hasObjectMembers bool, checkMemberKeys bool, label string, strategy parseStrategy) (string, bool) {
	keys := make([]string, len(members))
	groupable := make([]bool, len(members))
	for i, member := range members {
		keys[i], groupable[i] = baseShapeKey(member.Resolved, ctx)
	}

	consumed := make([]bool, len(members))
	var arms strings.Builder

	for i := 0; i < len(members); i++ {
		if consumed[i] {
			continue
		}
		member := members[i]

		// Collect a shared-shape group starting at i.
		var groupIdxs []int
		if groupable[i] {
			groupIdxs = append(groupIdxs, i)
			if isScalarDisjointKind(member.Resolved.Kind) {
				// Scalar primitives have disjoint typeof domains unless an intervening arm accepts any/unknown.
				for j := i + 1; j < len(members); j++ {
					if consumed[j] {
						continue
					}
					if members[j].Resolved != nil && (members[j].Resolved.Kind == reflection.KindAny || members[j].Resolved.Kind == reflection.KindUnknown) {
						break
					}
					if groupable[j] && keys[j] == keys[i] {
						groupIdxs = append(groupIdxs, j)
					}
				}
			} else {
				for j := i + 1; j < len(members); j++ {
					if !consumed[j] && groupable[j] && keys[j] == keys[i] {
						groupIdxs = append(groupIdxs, j)
					} else {
						break
					}
				}
			}
		}

		if len(groupIdxs) >= 2 {
			groupRTs := make([]*reflection.RunType, len(groupIdxs))
			for idx, memberIdx := range groupIdxs {
				groupRTs[idx] = members[memberIdx].Resolved
			}
			// Fast path for scalar base shapes: pure boolean wire guard + combined disjunction, zero try/catch.
			if baseGuard, ok := directBaseWireGuard(member.Resolved, ctx, v); ok {
				pred, unconstrained, predOK := emitGroupedPostConstraintPred(groupRTs, ctx, v)
				if predOK {
					for _, memberIdx := range groupIdxs {
						consumed[memberIdx] = true
					}
					if unconstrained {
						arms.WriteString("if (" + baseGuard + ") break " + label + ";")
					} else {
						arms.WriteString("if (" + baseGuard + ") {if (" + pred + ") break " + label + ";}")
					}
					continue
				}
			}

			// Non-scalar atomic group (e.g. arrays, tuples): run base parse once + combined predicate.
			remainingArms := hasObjectMembers
			if !remainingArms {
				for j := i + 1; j < len(members); j++ {
					if !consumed[j] && !containsInt(groupIdxs, j) {
						remainingArms = true
						break
					}
				}
			}
			baseStrategy := strategy
			if strategy == parseStrategyMutate && remainingArms {
				baseStrategy = parseStrategyClone
			}
			elVar := ctx.NextLocalVar("el")
			baseRT := emitBaseParse(member.Resolved, ctx, elVar, baseStrategy, false)
			if baseRT.Type != CodeNS {
				pred, unconstrained, predOK := emitGroupedPostConstraintPred(groupRTs, ctx, elVar)
				if predOK {
					for _, memberIdx := range groupIdxs {
						consumed[memberIdx] = true
					}
					var inner strings.Builder
					inner.WriteString("let " + elVar + " = " + v + ";")
					inner.WriteString(terminated(baseRT.Code))
					if !unconstrained {
						inner.WriteString("if (!(" + pred + ")) throw utl.invalid('union');")
					}
					inner.WriteString(v + " = " + elVar + "; break " + label + ";")

					block := inner.String()
					if remainingArms {
						errVar := ctx.NextLocalVar("e")
						block = "try {" + block + "} catch (" + errVar + ") {if (!utl.isInvalid(" + errVar + ")) throw " + errVar + ";}"
					}
					if wireGuard := atomicWirePreGuard(member.Resolved, v); wireGuard != "" {
						arms.WriteString("if (" + wireGuard + ") {" + block + "}")
					} else {
						arms.WriteString(block)
					}
					continue
				}
			}
		}

		// Ungrouped single atomic arm: existing path.
		consumed[i] = true
		directGuard, canSkipTry := directWireMatchGuard(member.Resolved, ctx, v)
		if canSkipTry {
			if directGuard == "" {
				arms.WriteString("break " + label + ";")
			} else {
				arms.WriteString("if (" + directGuard + ") break " + label + ";")
			}
			continue
		}
		elVar, childRT, ok := compileParseChild(ctx, member.Ref, "el")
		if !ok {
			return "", false
		}
		if childRT.Code == "" {
			arms.WriteString("break " + label + ";")
			continue
		}
		hasMoreArms := hasObjectMembers
		if !hasMoreArms {
			for j := i + 1; j < len(members); j++ {
				if !consumed[j] {
					hasMoreArms = true
					break
				}
			}
		}
		probeMutate := strategy == parseStrategyMutate && hasMoreArms && canMutateInPlace(member.Resolved)
		tryBlock := emitParseUnionTryArm(ctx, v, v, elVar, childRT.Code, member.Resolved, member.ClassName, checkMemberKeys, label, probeMutate)
		if wireGuard := atomicWirePreGuard(member.Resolved, v); wireGuard != "" {
			arms.WriteString("if (" + wireGuard + ") {" + tryBlock + "}")
		} else {
			arms.WriteString(tryBlock)
		}
	}

	return arms.String(), true
}

func emitGroupedObjectMemberArms(ctx *EmitContext, v, srcVar string, members []FlatObject, subSlots []parseSubWrapSlot, checkMemberKeys bool, label string, strategy parseStrategy) (string, bool) {
	keys := make([]string, len(members))
	groupable := make([]bool, len(members))
	subChecks := make([]string, len(members))
	for i, member := range members {
		subChecks[i] = memberSubWrapCheck(member.Resolved, subSlots, ctx)
		key, ok := baseShapeKey(member.Resolved, ctx)
		if ok {
			if subChecks[i] != "" {
				key = fmt.Sprintf("%s|sub:%s", key, subChecks[i])
			}
			keys[i] = key
			groupable[i] = true
		}
	}

	var body strings.Builder
	for i := 0; i < len(members); {
		// Group contiguous runs sharing the same base-shape key to preserve arm-selection order.
		end := i + 1
		if groupable[i] {
			for end < len(members) && groupable[end] && keys[end] == keys[i] {
				end++
			}
		}

		if end-i >= 2 {
			hasMoreArms := end < len(members)
			baseStrategy := strategy
			if strategy == parseStrategyMutate && hasMoreArms {
				// Avoid mutating srcVar in place when a later arm may still need to inspect it.
				baseStrategy = parseStrategyClone
			}
			rep := members[i].Resolved
			elVar := ctx.NextLocalVar("el")
			baseRT := emitBaseParse(rep, ctx, elVar, baseStrategy, true)
			if baseRT.Type != CodeNS {
				groupRTs := make([]*reflection.RunType, end-i)
				for k := i; k < end; k++ {
					groupRTs[k-i] = members[k].Resolved
				}
				pred, unconstrained, predOK := emitGroupedPostConstraintPred(groupRTs, ctx, elVar)
				if predOK {
					var guards []string
					if subChecks[i] != "" {
						guards = append(guards, subChecks[i])
					}
					if gate := looseCheckGate(rep, ctx, srcVar); gate != "" {
						guards = append(guards, gate)
					}

					var inner strings.Builder
					inner.WriteString("let " + elVar + " = " + srcVar + ";")
					inner.WriteString(terminated(baseRT.Code))
					if checkMemberKeys {
						inner.WriteString(emitParseUnionMemberKeyCheck(rep, "", ctx, srcVar, elVar))
					}
					if !unconstrained {
						inner.WriteString("if (!(" + pred + ")) throw utl.invalid('union');")
					}
					inner.WriteString(v + " = " + elVar + "; break " + label + ";")

					block := inner.String()
					if hasMoreArms {
						errVar := ctx.NextLocalVar("e")
						block = "try {" + block + "} catch (" + errVar + ") {if (!utl.isInvalid(" + errVar + ")) throw " + errVar + ";}"
					}
					if len(guards) > 0 {
						body.WriteString("if (" + strings.Join(guards, " && ") + ") {" + block + "}")
					} else {
						body.WriteString(block)
					}
					i = end
					continue
				}
			}
		}

		// Ungrouped single object arm: existing path.
		member := members[i]
		elVar, childRT, ok := compileUnionObjectMemberParse(ctx, member, "el", strategy)
		if !ok {
			return "", false
		}
		var guards []string
		if subChecks[i] != "" {
			guards = append(guards, subChecks[i])
		}
		if gate := looseCheckGate(member.Resolved, ctx, srcVar); gate != "" {
			guards = append(guards, gate)
		}
		probeMutate := strategy == parseStrategyMutate && i < len(members)-1
		tryBlock := emitParseUnionTryArm(ctx, v, srcVar, elVar, childRT.Code, member.Resolved, "", checkMemberKeys, label, probeMutate)
		if len(guards) > 0 {
			body.WriteString("if (" + strings.Join(guards, " && ") + ") {" + tryBlock + "}")
		} else {
			body.WriteString(tryBlock)
		}
		i++
	}
	return body.String(), true
}

func containsInt(slice []int, target int) bool {
	for _, v := range slice {
		if v == target {
			return true
		}
	}
	return false
}
