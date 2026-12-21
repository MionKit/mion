package typefunctions

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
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

// Wire-shape key without format, contains, or propNames; compact non-root objects keep positional slot order.
func baseShapeKey(rt *reflection.RunType, ctx *EmitContext, compactMode, isRoot bool) (string, bool) {
	walk := &baseShapeWalk{ctx: ctx, compactMode: compactMode}
	if isRoot {
		walk.root = ctx.ResolveRef(rt)
	}
	walk.check = reflection.CheckWalk[string]{Resolve: ctx.ResolveRef, Visitor: walk.baseShapeKeyVisitor, Known: walk.refused}
	key := walk.check.Visit(rt)
	return key, key != ""
}

// baseShapeWalk answers "" for a shape that cannot be grouped: every groupable key is non-empty.
type baseShapeWalk struct {
	ctx         *EmitContext
	compactMode bool
	root        *reflection.RunType // set only for a root key; no descendant equals it, a cycle being refused
	check       reflection.CheckWalk[string]
}

func (walk *baseShapeWalk) refused(rt *reflection.RunType) (string, bool) {
	return "", rt.NotSupported || rt.IsCircular || overrideHashForTag(rt, parseFamilyTag(walk.ctx)) != "" || len(rt.PatternProps) > 0
}

func (walk *baseShapeWalk) baseShapeKeyVisitor(rt *reflection.RunType) string {
	switch rt.Kind {
	case reflection.KindAny:
		if len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0 {
			return ""
		}
		return "any"
	case reflection.KindUnknown:
		if len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0 {
			return ""
		}
		return "unknown"
	case reflection.KindVoid:
		return "void"
	case reflection.KindObject:
		return "object"
	case reflection.KindString:
		return "string"
	case reflection.KindNumber:
		return "number"
	case reflection.KindBoolean:
		return "boolean"
	case reflection.KindBigInt:
		return "bigint"
	case reflection.KindNull:
		return "null"
	case reflection.KindUndefined:
		return "undefined"
	case reflection.KindLiteral:
		return baseShapeKeyLiteral(rt)
	case reflection.KindTemplateLiteral:
		return baseShapeKeyTemplateLiteral(rt)
	case reflection.KindEnum:
		return baseShapeKeyEnum(rt)
	case reflection.KindClass:
		return walk.baseShapeKeyClass(rt)
	case reflection.KindObjectLiteral:
		return walk.baseShapeKeyObject(rt)
	case reflection.KindArray:
		return walk.baseShapeKeyArray(rt)
	case reflection.KindTuple:
		return walk.baseShapeKeyTuple(rt)
	case reflection.KindUnion:
		return baseShapeKeyUnion(rt, walk.ctx)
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
		return ""
	}
	panic("unreachable")
}

func baseShapeKeyLiteral(rt *reflection.RunType) string {
	switch literalFlavour(rt) {
	case litSymbol:
		return ""
	case litBigInt:
		decimal, ok := rt.Literal.(string)
		if !ok || !IsDecimalInteger(decimal) {
			return ""
		}
		return "litBig:" + decimal
	default:
		lit, err := jsLiteralFromAny(rt.Literal)
		if err != nil {
			return ""
		}
		return "lit:" + lit
	}
}

func baseShapeKeyTemplateLiteral(rt *reflection.RunType) string {
	if regex, ok := buildTemplateLiteralRegex(rt); ok {
		return "tl:" + regex
	}
	return "tl:*"
}

func baseShapeKeyEnum(rt *reflection.RunType) string {
	if len(rt.Values) == 0 {
		return ""
	}
	parts := make([]string, 0, len(rt.Values))
	for _, item := range rt.Values {
		lit, err := jsLiteralFromAny(item)
		if err != nil {
			return ""
		}
		parts = append(parts, lit)
	}
	return "enum(" + strings.Join(parts, ",") + ")"
}

func (walk *baseShapeWalk) baseShapeKeyClass(rt *reflection.RunType) string {
	if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
		return "temporal:" + info.Builtin
	}
	switch rt.SubKind {
	case reflection.SubKindDate:
		return "date"
	case reflection.SubKindUrl:
		return "url"
	case reflection.SubKindSet:
		itemKey := walk.check.Visit(setItemType(rt, walk.ctx))
		if itemKey == "" {
			return ""
		}
		return "set(" + itemKey + ")"
	case reflection.SubKindMap:
		keyType, valType := mapKeyValueTypes(rt, walk.ctx)
		keyKey := walk.check.Visit(keyType)
		if keyKey == "" {
			return ""
		}
		valKey := walk.check.Visit(valType)
		if valKey == "" {
			return ""
		}
		return "map(" + keyKey + "," + valKey + ")"
	case reflection.SubKindNone:
		if userClassName(rt) != "" {
			return ""
		}
		return walk.baseShapeKeyObject(rt)
	default:
		return ""
	}
}

func (walk *baseShapeWalk) baseShapeKeyObject(rt *reflection.RunType) string {
	ctx := walk.ctx
	if isCallableValue(rt, ctx) || len(rt.PatternProps) > 0 || objectHasIndexSignature(rt, ctx) || (walk.compactMode && wireCompactKeyed(rt, ctx)) {
		return ""
	}
	slots := collectCompactDeclaredSlots(rt, ctx)
	parts := make([]string, 0, len(slots))
	for _, slot := range slots {
		childKey := walk.check.Visit(slot.childRef)
		if childKey == "" {
			return ""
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
	if !walk.compactMode || rt == walk.root {
		sort.Strings(parts)
	}
	return "obj{" + strings.Join(parts, ",") + "}"
}

func (walk *baseShapeWalk) baseShapeKeyArray(rt *reflection.RunType) string {
	if rt.Child == nil {
		return ""
	}
	childKey := walk.check.Visit(rt.Child)
	if childKey == "" {
		return ""
	}
	return "arr(" + childKey + ")"
}

func (walk *baseShapeWalk) baseShapeKeyTuple(rt *reflection.RunType) string {
	ctx := walk.ctx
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
				childKey = walk.check.Visit(member.Child)
				if childKey == "" {
					return ""
				}
			}
		}
		parts = append(parts, positionStr(member)+":"+flags+":"+childKey)
	}
	return "tup(" + strings.Join(parts, ",") + ")"
}

func baseShapeKeyUnion(rt *reflection.RunType, ctx *EmitContext) string {
	if rt.ID == "" {
		return ""
	}
	var refTable map[string]*reflection.RunType
	if ctx != nil && ctx.walker != nil {
		refTable = ctx.walker.RefTable
	}
	tag := parseFamilyTag(ctx)
	blocked := false
	reflection.WalkGraph(rt, refTable, func(node *reflection.RunType) reflection.WalkAction {
		if hasParsePostConstraints(node) || node.NotSupported || node.IsCircular || overrideHashForTag(node, tag) != "" ||
			(node.Kind == reflection.KindClass && node.SubKind == reflection.SubKindNone && userClassName(node) != "") {
			blocked = true
			return reflection.WalkStop
		}
		return reflection.WalkContinue
	})
	if blocked {
		return ""
	}
	return "union:" + rt.ID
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
		rtCode := emitParseBase(resolved, ctx, varName, strategy)
		return varName, rtCode, rtCode.Type != CodeNS
	}
}

func emitParseBase(rt *reflection.RunType, ctx *EmitContext, v string, strategy parseStrategy) RTCode {
	if rt == nil {
		return RTCode{Code: "", Type: CodeNS}
	}
	savedV := ctx.Vλl
	ctx.Vλl = v
	code := ParseEmitter{strategy: strategy, baseOnly: true}.EmitVisitor(rt, ctx, CodeS)
	ctx.Vλl = savedV
	return code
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
	if valCheck := emitFormatValidateCheck(rt, ctx, targetExpr); valCheck != "" {
		parts = append(parts, "("+valCheck+")")
	}
	if len(rt.Contains) > 0 {
		emitContainsContradictions(rt, ctx)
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

	childPred, ok := postConstraintPredicateVisitor(rt, ctx, targetExpr)
	if !ok {
		return "", false
	}
	if childPred != "" {
		parts = append(parts, childPred)
	}
	return strings.Join(parts, " && "), true
}

func postConstraintPredicateVisitor(rt *reflection.RunType, ctx *EmitContext, targetExpr string) (string, bool) {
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
		reflection.KindCallSignature,
		reflection.KindRef:
		return "", false
	}
	panic("unreachable")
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
	tuple := wireTupleOf(rt, ctx)
	var parts []string
	for _, member := range members {
		if member.Child == nil || !hasAnyParsePostConstraints(member.Child, ctx) {
			continue
		}
		idxLit := tuple.Index(member, targetExpr)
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
			body := "for (let " + iVar + " = " + idxLit + "; " + iVar + " < " + tuple.RestEnd(paramName) + "; " + iVar + "++) {if (!(" + childPred + ")) return false;} return true;"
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
	resolved := resolveParseContainsChild(ctx, containsCheck)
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
	resolved := resolveParsePropNamesChild(ctx, propNames)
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

// Pure wire-type guard for JSON-natural scalars; scalarDisjoint marks kinds with disjoint typeof domains.
func directBaseWireGuard(rt *reflection.RunType, ctx *EmitContext, v string) (guard string, ok bool, scalarDisjoint bool) {
	if rt == nil {
		return "", false, false
	}
	switch rt.Kind {
	case reflection.KindString:
		return "typeof " + v + " === 'string'", true, true
	case reflection.KindBoolean:
		return "typeof " + v + " === 'boolean'", true, true
	case reflection.KindNull:
		return v + " === null", true, true
	case reflection.KindNumber:
		return numberBaseCheck(ctx.NumberMode(), v), true, true
	case reflection.KindLiteral:
		if lit, litOK := plainLiteralJS(rt); litOK {
			return v + " === " + lit, true, false
		}
		return "", false, false
	case reflection.KindEnum:
		if len(rt.Values) == 0 {
			return "", false, false
		}
		parts := make([]string, 0, len(rt.Values))
		for _, item := range rt.Values {
			lit, err := jsLiteralFromAny(item)
			if err != nil {
				return "", false, false
			}
			parts = append(parts, v+" === "+lit)
		}
		return "(" + strings.Join(parts, " || ") + ")", true, false
	case reflection.KindTemplateLiteral:
		regex, regexOK := buildTemplateLiteralRegex(rt)
		if !regexOK {
			return "typeof " + v + " === 'string'", true, false
		}
		reVar := ctx.NextLocalVar("reTL")
		if !ctx.HasContextItem(reVar) {
			ctx.SetContextItem(reVar, "const "+reVar+" = new RegExp("+quoteJSDouble(regex)+")")
		}
		return "typeof " + v + " === 'string' && " + reVar + ".test(" + v + ")", true, false
	case reflection.KindNever,
		reflection.KindAny,
		reflection.KindUnknown,
		reflection.KindVoid,
		reflection.KindObject,
		reflection.KindBigInt,
		reflection.KindSymbol,
		reflection.KindUndefined,
		reflection.KindRegexp,
		reflection.KindClass,
		reflection.KindObjectLiteral,
		reflection.KindArray,
		reflection.KindTuple,
		reflection.KindProperty,
		reflection.KindMethod,
		reflection.KindFunction,
		reflection.KindParameter,
		reflection.KindPromise,
		reflection.KindTypeParameter,
		reflection.KindUnion,
		reflection.KindIntersection,
		reflection.KindTupleMember,
		reflection.KindEnumMember,
		reflection.KindRest,
		reflection.KindIndexSignature,
		reflection.KindPropertySignature,
		reflection.KindMethodSignature,
		reflection.KindInfer,
		reflection.KindRef,
		reflection.KindCallSignature:
		return "", false, false
	}
	panic("unreachable")
}

func emitGroupedTryBlock(
	ctx *EmitContext,
	v, srcVar string,
	rep *reflection.RunType,
	groupRTs []*reflection.RunType,
	strategy parseStrategy,
	unionObjectRoot bool,
	checkMemberKeys bool,
	guard string,
	label string,
	hasMoreArms bool,
) (string, bool) {
	compileBase := func(varName string, baseStrategy parseStrategy) RTCode {
		if unionObjectRoot && baseStrategy == parseStrategyCompact {
			return emitKeyedObjectParse(rep, ctx, varName, false, compileParseBaseChild(baseStrategy))
		}
		return emitParseBase(rep, ctx, varName, baseStrategy)
	}

	probeMutate := strategy == parseStrategyMutate && hasMoreArms && canMutateInPlace(rep)
	if probeMutate {
		probeVar := ctx.NextLocalVar("pr")
		probeRT := compileBase(probeVar, parseStrategyClone)
		if probeRT.Type == CodeNS {
			return "", false
		}
		pred, unconstrained, predOK := emitGroupedPostConstraintPred(groupRTs, ctx, probeVar)
		if !predOK {
			return "", false
		}
		elVar := ctx.NextLocalVar("el")
		mutateRT := compileBase(elVar, parseStrategyMutate)
		if mutateRT.Type == CodeNS {
			return "", false
		}
		var inner strings.Builder
		inner.WriteString("let " + probeVar + " = " + srcVar + ";")
		inner.WriteString(addFullStop(probeRT.Src()))
		if checkMemberKeys {
			inner.WriteString(emitParseUnionMemberKeyCheck(rep, "", ctx, srcVar, probeVar))
		}
		if !unconstrained {
			inner.WriteString("if (!(" + pred + ")) " + throwInvalidAt("union", v))
		}
		inner.WriteString("let " + elVar + " = " + srcVar + ";")
		inner.WriteString(addFullStop(mutateRT.Src()))
		inner.WriteString(v + " = " + elVar + "; break " + label + ";")

		errVar := ctx.NextLocalVar("e")
		block := "try {" + inner.String() + "} catch (" + errVar + ") {if (!utl.isInvalid(" + errVar + ")) throw " + errVar + ";}"
		if guard != "" {
			return "if (" + guard + ") {" + block + "}", true
		}
		return block, true
	}

	elVar := ctx.NextLocalVar("el")
	baseRT := compileBase(elVar, strategy)
	if baseRT.Type == CodeNS {
		return "", false
	}
	pred, unconstrained, predOK := emitGroupedPostConstraintPred(groupRTs, ctx, elVar)
	if !predOK {
		return "", false
	}

	var inner strings.Builder
	inner.WriteString("let " + elVar + " = " + srcVar + ";")
	inner.WriteString(addFullStop(baseRT.Src()))
	if checkMemberKeys {
		inner.WriteString(emitParseUnionMemberKeyCheck(rep, "", ctx, srcVar, elVar))
	}
	if !unconstrained {
		inner.WriteString("if (!(" + pred + ")) " + throwInvalidAt("union", v))
	}
	inner.WriteString(v + " = " + elVar + "; break " + label + ";")

	block := inner.String()
	if hasMoreArms {
		errVar := ctx.NextLocalVar("e")
		block = "try {" + block + "} catch (" + errVar + ") {if (!utl.isInvalid(" + errVar + ")) throw " + errVar + ";}"
	}
	if guard != "" {
		return "if (" + guard + ") {" + block + "}", true
	}
	return block, true
}

func emitGroupedNonEnvelopedAtomics(ctx *EmitContext, v string, members []FlatAtomic, hasObjectMembers bool, checkMemberKeys bool, label string, strategy parseStrategy) (string, bool) {
	compactMode := strategy == parseStrategyCompact
	keys := make([]string, len(members))
	groupable := make([]bool, len(members))
	for i, member := range members {
		keys[i], groupable[i] = baseShapeKey(member.Resolved, ctx, compactMode, false)
		// A member read from another JSON kind (Date from a string) parses alone, under its wire kind.
		groupable[i] = groupable[i] && member.Arm.class == decodeRaw
	}

	consumed := make([]bool, len(members))
	var arms strings.Builder

	for i := 0; i < len(members); i++ {
		if consumed[i] {
			continue
		}
		member := members[i]
		baseGuard, hasBaseGuard, scalarDisjoint := directBaseWireGuard(member.Resolved, ctx, v)

		var groupIdxs []int
		if groupable[i] {
			groupIdxs = append(groupIdxs, i)
			if scalarDisjoint {
				// Disjoint typeof domains allow skipping other arms until one can intercept the same value (e.g. overrideParse).
				for j := i + 1; j < len(members); j++ {
					if consumed[j] {
						continue
					}
					other := members[j].Resolved
					if other != nil && (other.Kind == reflection.KindAny || other.Kind == reflection.KindUnknown || (!groupable[j] && other.Kind == member.Resolved.Kind)) {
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
			if hasBaseGuard {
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

			remainingArms := hasObjectMembers
			if !remainingArms {
				for j := i + 1; j < len(members); j++ {
					if !consumed[j] && !slices.Contains(groupIdxs, j) {
						remainingArms = true
						break
					}
				}
			}
			if block, ok := emitGroupedTryBlock(ctx, v, v, member.Resolved, groupRTs, strategy, false, false, atomicWirePreGuard(member.Resolved, v), label, remainingArms); ok {
				for _, memberIdx := range groupIdxs {
					consumed[memberIdx] = true
				}
				arms.WriteString(block)
				continue
			}
		}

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
		if childRT.IsEmpty() {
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
		tryBlock := emitParseUnionTryArm(ctx, v, v, elVar, childRT.Src(), member.Resolved, member.ClassName, checkMemberKeys, label, probeMutate)
		if wireGuard := memberWirePreGuard(member, v); wireGuard != "" {
			arms.WriteString("if (" + wireGuard + ") {" + tryBlock + "}")
		} else {
			arms.WriteString(tryBlock)
		}
	}

	return arms.String(), true
}

func emitTryObjectMemberArms(ctx *EmitContext, v, srcVar string, members []FlatObject, subSlots []parseSubWrapSlot, checkMemberKeys bool, label string, strategy parseStrategy) (string, bool) {
	compactMode := strategy == parseStrategyCompact
	keys := make([]string, len(members))
	groupable := make([]bool, len(members))
	subChecks := make([]string, len(members))
	for i, member := range members {
		subChecks[i] = memberSubWrapCheck(member.Resolved, subSlots, ctx)
		key, ok := baseShapeKey(member.Resolved, ctx, compactMode, true)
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
		// Contiguous runs only, to preserve arm-selection order.
		end := i + 1
		if groupable[i] {
			for end < len(members) && groupable[end] && keys[end] == keys[i] {
				end++
			}
		}

		if end-i >= 2 {
			rep := members[i].Resolved
			groupRTs := make([]*reflection.RunType, end-i)
			for k := i; k < end; k++ {
				groupRTs[k-i] = members[k].Resolved
			}
			var guards []string
			if subChecks[i] != "" {
				guards = append(guards, subChecks[i])
			}
			if gate := looseCheckGate(rep, ctx, srcVar); gate != "" {
				guards = append(guards, gate)
			}
			if block, ok := emitGroupedTryBlock(ctx, v, srcVar, rep, groupRTs, strategy, true, checkMemberKeys, strings.Join(guards, " && "), label, end < len(members)); ok {
				body.WriteString(block)
				i = end
				continue
			}
		}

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
		tryBlock := emitParseUnionTryArm(ctx, v, srcVar, elVar, childRT.Src(), member.Resolved, "", checkMemberKeys, label, probeMutate)
		if len(guards) > 0 {
			body.WriteString("if (" + strings.Join(guards, " && ") + ") {" + tryBlock + "}")
		} else {
			body.WriteString(tryBlock)
		}
		i++
	}
	return body.String(), true
}
