package typefunctions

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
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
	return anyNodeOf(rt, ctx, hasParsePostConstraints)
}

// hasPostConstraintCheck is hasAnyParsePostConstraints less the formats with nothing to test.
func hasPostConstraintCheck(rt *reflection.RunType, ctx *EmitContext) bool {
	return anyNodeOf(rt, ctx, func(node *reflection.RunType, ctx *EmitContext) bool {
		if !hasParsePostConstraints(node, ctx) {
			return false
		}
		if len(node.Contains) > 0 || len(node.PatternProps) > 0 || len(node.PropNames) > 0 {
			return true
		}
		emitter, ok := formats.LookupForRunType(node)
		return ok && !formats.ChecksNothing(emitter, node.FormatAnnotation)
	})
}

func anyNodeOf(rt *reflection.RunType, ctx *EmitContext, test func(node *reflection.RunType, ctx *EmitContext) bool) bool {
	if rt == nil {
		return false
	}
	var refTable map[string]*reflection.RunType
	if ctx != nil && ctx.walker != nil {
		refTable = ctx.walker.RefTable
	}
	found := false
	reflection.WalkGraph(rt, refTable, func(node *reflection.RunType) reflection.WalkAction {
		if test(node, ctx) {
			found = true
			return reflection.WalkStop
		}
		return reflection.WalkContinue
	})
	return found
}

// Wire-shape key without format, contains, or propNames; compact non-root objects keep positional slot order.
func baseShapeKey(rt *reflection.RunType, ctx *EmitContext, compactMode, isRoot bool) (string, bool) {
	walk := &baseShapeWalk{ctx: ctx, compactMode: compactMode, repeats: reflection.NewRepeatTracker(nil)}
	if isRoot {
		walk.root = ctx.ResolveRef(rt)
	}
	walk.check = reflection.CheckWalk[string]{Resolve: ctx.ResolveRef, Visitor: walk.countedKey, Known: walk.known}
	key := walk.check.Visit(rt)
	return key, key != ""
}

// baseShapeWalk answers "" for a shape that cannot be grouped: every groupable key is non-empty.
type baseShapeWalk struct {
	ctx         *EmitContext
	compactMode bool
	root        *reflection.RunType // set only for a root key; no descendant equals it, a cycle being refused
	check       reflection.CheckWalk[string]
	repeats     *reflection.RepeatTracker
}

func (walk *baseShapeWalk) known(rt *reflection.RunType) (string, bool) {
	if rt.NotSupported || rt.IsCircular || overrideHashForTag(rt, parseFamilyTag(walk.ctx)) != "" || len(rt.PatternProps) > 0 {
		return "", true
	}
	if !walk.repeats.MustRefer(rt.ID) {
		return "", false
	}
	// A group writes a type with constraints in place, so one that repeats would double per level.
	if hasAnyParsePostConstraints(rt, walk.ctx) {
		return "", true
	}
	return "same:" + rt.ID, true
}

func (walk *baseShapeWalk) countedKey(rt *reflection.RunType) string {
	mark := walk.repeats.Open()
	defer walk.repeats.Close(rt.ID, mark)
	return walk.baseShapeKeyVisitor(rt)
}

func (walk *baseShapeWalk) baseShapeKeyVisitor(rt *reflection.RunType) string {
	switch rt.Kind {
	case reflection.KindAny:
		return "any"
	case reflection.KindUnknown:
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
		if hasParsePostConstraints(node, ctx) || node.NotSupported || node.IsCircular || overrideHashForTag(node, tag) != "" ||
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
	return func(ctx *EmitContext, child *reflection.RunType, prefix string, read *codenode.Accessor) (*codenode.Accessor, RTCode, bool) {
		if child == nil {
			return nil, RTCode{}, true
		}
		resolved := ctx.ResolveRef(child)
		if resolved == nil || !hasAnyParsePostConstraints(resolved, ctx) {
			return compileParseChild(ctx, child, prefix, read)
		}
		local := ctx.element(prefix, read)
		rtCode := emitParseBase(resolved, ctx, local, strategy)
		return local, rtCode, rtCode.Type != CodeNS
	}
}

func emitParseBase(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, strategy parseStrategy) RTCode {
	if rt == nil {
		return RTCode{Type: CodeNS}
	}
	saved := ctx.accessor
	ctx.accessor = v
	code := ParseEmitter{strategy: strategy, baseOnly: true}.EmitVisitor(rt, ctx, CodeS)
	ctx.accessor = saved
	return code
}

// emitPostConstraintPredicate is nil for a type that adds no check past its base shape.
func emitPostConstraintPredicate(rt *reflection.RunType, ctx *EmitContext, target *codenode.Accessor) (*codenode.Node, bool) {
	if rt == nil {
		return nil, false
	}
	if rt.Kind == reflection.KindRef {
		rt = ctx.ResolveRef(rt)
		if rt == nil {
			return nil, false
		}
	}

	if neverMeetsPostConstraints(rt, ctx) {
		reportInvalidParamsWithin(rt, ctx)
		return codenode.False(), true
	}
	reportInvalidParams(rt, ctx)
	var checks predicates
	checks.add(codenode.Group(parseFormatCheck(rt, ctx, target)))
	for position := range rt.Contains {
		checks.add(codenode.Group(emitParseContainsPredicate(ctx, rt, position, target)))
	}
	for _, propNames := range rt.PropNames {
		checks.add(codenode.Group(emitParsePropNamesPredicate(ctx, propNames, target)))
	}

	childPred, ok := postConstraintPredicateVisitor(rt, ctx, target)
	if !ok {
		return nil, false
	}
	checks.add(childPred)
	return checks.done(), true
}

// neverMeetsPostConstraints reports a value of rt always holding a list or collection that needs an item no data can be.
func neverMeetsPostConstraints(rt *reflection.RunType, ctx *EmitContext) bool {
	rt = ctx.ResolveRef(rt)
	if rt == nil || !hasAnyParsePostConstraints(rt, ctx) {
		return false
	}
	return slices.ContainsFunc(rt.Contains, func(check *reflection.ContainsCheck) bool {
		return !noneFits(check) && checkedMatchOf(ctx, resolveParseContainsChild(ctx, check)) == matchesNone
	}) || slices.ContainsFunc(requiredPartsVisitor(rt, ctx), func(part *reflection.RunType) bool {
		return neverMeetsPostConstraints(part, ctx)
	})
}

// requiredPartsVisitor lists the types every value of rt holds one of.
func requiredPartsVisitor(rt *reflection.RunType, ctx *EmitContext) (parts []*reflection.RunType) {
	switch rt.Kind {
	case reflection.KindObjectLiteral, reflection.KindClass:
		if rt.SubKind != reflection.SubKindNone {
			return nil
		}
		for _, slot := range collectCompactDeclaredSlots(rt, ctx) {
			if !slot.optional {
				parts = append(parts, slot.childRef)
			}
		}
		return parts
	case reflection.KindTuple:
		for _, member := range tupleMembers(rt, ctx) {
			if !member.Optional && !isRestTupleMember(member) {
				parts = append(parts, member.Child)
			}
		}
		return parts
	case reflection.KindNever,
		reflection.KindAny,
		reflection.KindUnknown,
		reflection.KindVoid,
		reflection.KindObject,
		reflection.KindString,
		reflection.KindNumber,
		reflection.KindBoolean,
		reflection.KindSymbol,
		reflection.KindBigInt,
		reflection.KindNull,
		reflection.KindUndefined,
		reflection.KindRegexp,
		reflection.KindLiteral,
		reflection.KindTemplateLiteral,
		reflection.KindProperty,
		reflection.KindMethod,
		reflection.KindFunction,
		reflection.KindParameter,
		reflection.KindPromise,
		reflection.KindTypeParameter,
		reflection.KindEnum,
		reflection.KindUnion,
		reflection.KindIntersection,
		reflection.KindArray,
		reflection.KindTupleMember,
		reflection.KindEnumMember,
		reflection.KindRest,
		reflection.KindIndexSignature,
		reflection.KindPropertySignature,
		reflection.KindMethodSignature,
		reflection.KindInfer,
		reflection.KindCallSignature,
		reflection.KindRef:
		return nil
	}
	panic("unreachable")
}

// predicates joins checks with `&&`: one that fails for every value answers for all.
type predicates struct {
	list    codenode.List
	refused bool
}

func (checks *predicates) add(check *codenode.Node) {
	checks.list.Separator = " && "
	switch check.Value() {
	case codenode.ValueEmpty, codenode.ValueTrue:
	case codenode.ValueFalse:
		checks.refused = true
	default:
		checks.list.Add(check)
	}
}

func (checks *predicates) done() *codenode.Node {
	if checks.refused {
		return codenode.False()
	}
	return checks.list.Done()
}

func postConstraintPredicateVisitor(rt *reflection.RunType, ctx *EmitContext, target *codenode.Accessor) (*codenode.Node, bool) {
	switch rt.Kind {
	case reflection.KindObjectLiteral:
		return emitObjectPostConstraintPredicate(rt, ctx, target)
	case reflection.KindClass:
		return emitClassPostConstraintPredicate(rt, ctx, target)
	case reflection.KindArray:
		return emitArrayPostConstraintPredicate(rt, ctx, target)
	case reflection.KindTuple:
		return emitTuplePostConstraintPredicate(rt, ctx, target)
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
		return nil, true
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
		return nil, false
	}
	panic("unreachable")
}

func emitObjectPostConstraintPredicate(rt *reflection.RunType, ctx *EmitContext, target *codenode.Accessor) (*codenode.Node, bool) {
	slots := collectCompactDeclaredSlots(rt, ctx)
	var checks predicates
	for _, slot := range slots {
		if !hasAnyParsePostConstraints(slot.childRef, ctx) {
			continue
		}
		accessor := target.Member(slot.name, slot.isSafeName)
		childPred, ok := emitPostConstraintPredicate(slot.childRef, ctx, accessor)
		if !ok {
			return nil, false
		}
		if slot.optional && childPred != nil {
			absent := codenode.Not(namedPropertyPresenceTest(slot.name, target, accessor))
			if childPred.Value() == codenode.ValueFalse {
				checks.add(absent)
			} else {
				checks.add(codenode.Group(absent, " || ", codenode.Group(childPred)))
			}
			continue
		}
		checks.add(codenode.Group(childPred))
	}
	return checks.done(), true
}

func emitClassPostConstraintPredicate(rt *reflection.RunType, ctx *EmitContext, target *codenode.Accessor) (*codenode.Node, bool) {
	switch rt.SubKind {
	case reflection.SubKindNone:
		return emitObjectPostConstraintPredicate(rt, ctx, target)
	case reflection.SubKindSet:
		itemType := setItemType(rt, ctx)
		if !hasAnyParsePostConstraints(itemType, ctx) {
			return nil, true
		}
		key := typesKey(ctx, "set", itemType)
		if call := ctx.walker.sharedCall(key, target); call != nil {
			return call, true
		}
		item := ctx.element("el", nil)
		childPred, ok := emitPostConstraintPredicate(itemType, ctx, item)
		if !ok {
			return nil, false
		}
		return everyEntryFn(ctx, key, item, childPred, target), true
	case reflection.SubKindMap:
		keyType, valType := mapKeyValueTypes(rt, ctx)
		if !hasAnyParsePostConstraints(keyType, ctx) && !hasAnyParsePostConstraints(valType, ctx) {
			return nil, true
		}
		key := typesKey(ctx, "map", keyType, valType)
		if call := ctx.walker.sharedCall(key, target); call != nil {
			return call, true
		}
		entry := ctx.element("e", nil)
		var checks predicates
		for position, partType := range []*reflection.RunType{keyType, valType} {
			if !hasAnyParsePostConstraints(partType, ctx) {
				continue
			}
			partPred, ok := emitPostConstraintPredicate(partType, ctx, entry.At(position))
			if !ok {
				return nil, false
			}
			checks.add(codenode.Group(partPred))
		}
		return everyEntryFn(ctx, key, entry, checks.done(), target), true
	default:
		return nil, true
	}
}

func emitArrayPostConstraintPredicate(rt *reflection.RunType, ctx *EmitContext, target *codenode.Accessor) (*codenode.Node, bool) {
	if rt.Child == nil || !hasAnyParsePostConstraints(rt.Child, ctx) {
		return nil, true
	}
	key := typesKey(ctx, "array", rt.Child)
	if call := ctx.walker.sharedCall(key, target); call != nil {
		return call, true
	}
	param := ctx.element("x", target)
	index := ctx.counter("i")
	childPred, ok := emitPostConstraintPredicate(rt.Child, ctx, param.Index(index))
	if !ok {
		return nil, false
	}
	loop := codenode.Code("for (let ", index, " = 0; ", index, " < ", param, ".length; ", index, "++)")
	return hoistEveryFn(ctx, key, param, loop, childPred, codenode.Code(target, ".length === 0"), target), true
}

func emitTuplePostConstraintPredicate(rt *reflection.RunType, ctx *EmitContext, target *codenode.Accessor) (*codenode.Node, bool) {
	members := tupleMembers(rt, ctx)
	tuple := wireTupleOf(rt, ctx)
	var checks predicates
	for _, member := range members {
		if member.Child == nil || !hasAnyParsePostConstraints(member.Child, ctx) {
			continue
		}
		if isRestTupleMember(member) {
			key := typesKey(ctx, "rest"+strconv.Itoa(positionOf(member)), rt)
			if call := ctx.walker.sharedCall(key, target); call != nil {
				checks.add(call)
				continue
			}
			param := ctx.element("x", target)
			index := ctx.counterFrom("i", positionOf(member))
			childPred, ok := emitPostConstraintPredicate(member.Child, ctx, param.Index(index))
			if !ok {
				return nil, false
			}
			loop := codenode.Code("for (let ", index, " = "+strconv.Itoa(index.Start())+"; ", index, " < ", tuple.RestEnd(param), "; ", index, "++)")
			none := codenode.Code(tuple.RestEnd(target), " <= "+strconv.Itoa(index.Start()))
			checks.add(hoistEveryFn(ctx, key, param, loop, childPred, none, target))
			continue
		}
		accessor := tuple.Read(member, target)
		childPred, ok := emitPostConstraintPredicate(member.Child, ctx, accessor)
		if !ok {
			return nil, false
		}
		if member.Optional && childPred != nil {
			absent := codenode.Code(tuple.Index(member, target), " >= ", target, ".length || ", accessor, " === undefined")
			if childPred.Value() != codenode.ValueFalse {
				absent = codenode.Code(absent, " || ", codenode.Group(childPred))
			}
			checks.add(codenode.Group(absent))
			continue
		}
		checks.add(codenode.Group(childPred))
	}
	return checks.done(), true
}

// typesKey is the share key of a check that depends on types alone; empty when one has no id.
func typesKey(ctx *EmitContext, check string, types ...*reflection.RunType) string {
	key := check
	for _, entryType := range types {
		resolved := ctx.ResolveRef(entryType)
		if resolved == nil || resolved.ID == "" {
			return ""
		}
		key += ":" + resolved.ID
	}
	return key
}

// everyEntryFn is hoistEveryFn over a Set's items or a Map's entries.
func everyEntryFn(ctx *EmitContext, key string, entry *codenode.Accessor, check *codenode.Node, target *codenode.Accessor) *codenode.Node {
	param := ctx.element("x", target)
	loop := codenode.Code("for (const ", ctx.declared(entry, check), " of ", param, ")")
	return hoistEveryFn(ctx, key, param, loop, check, codenode.Code(target, ".size === 0"), target)
}

// hoistEveryFn hoists the test that every pass of loop satisfies check.
// A check that always fails gives none instead: the test for no pass at all.
func hoistEveryFn(ctx *EmitContext, key string, param *codenode.Accessor, loop, check, none *codenode.Node, target *codenode.Accessor) *codenode.Node {
	switch check.Value() {
	case codenode.ValueEmpty:
		return nil
	case codenode.ValueFalse:
		return none
	}
	return hoistBoolPredicateFn(ctx, key, param, codenode.Code(loop, " {if (", codenode.Not(check), ") return false;} return true;"), target)
}

func hoistBoolPredicateFn(ctx *EmitContext, key string, param *codenode.Accessor, body *codenode.Node, target *codenode.Accessor) *codenode.Node {
	return ctx.walker.createFnInContext(key, RTCode{Node: body, Type: CodeRB},
		[]codenode.Param{{Local: param}}, []*codenode.Accessor{target})
}

func emitParseContainsPredicate(ctx *EmitContext, rt *reflection.RunType, position int, target *codenode.Accessor) *codenode.Node {
	containsCheck, key := rt.Contains[position], typesKey(ctx, "contains"+strconv.Itoa(position), rt)
	if call := ctx.walker.sharedCall(key, target); call != nil {
		return call
	}
	resolved := resolveParseContainsChild(ctx, containsCheck)
	boundsOK := func(count *codenode.Node) *codenode.Node {
		var bounds codenode.Builder
		bounds.Add(count, " >= "+formats.FormatNumber(containsCheck.Min))
		if containsCheck.Max >= 0 {
			bounds.Add(" && ", count, " <= "+formats.FormatNumber(containsCheck.Max))
		}
		return bounds.Done()
	}
	switch checkedMatchOf(ctx, resolved) {
	case matchesAll:
		return boundsOK(containsCount(rt, target))
	case matchesNone:
		return codenode.Constant(noneFits(containsCheck))
	case matchTested:
	}
	param := ctx.element("x", target)
	loop := containsLoop(ctx, rt, param)
	matchExpr := parseValidateMatchExpr(ctx, resolved, loop.item)
	nVar := ctx.NextLocalVar("cn")
	return hoistBoolPredicateFn(ctx, key, param, codenode.Code("let "+nVar+" = 0;", loop.head(matchExpr), "{if (", matchExpr.Ungrouped(), ") "+nVar+"++;} return ", boundsOK(textNode(nVar)), ";"), target)
}

func emitParsePropNamesPredicate(ctx *EmitContext, propNames *reflection.RunType, target *codenode.Accessor) *codenode.Node {
	resolved, hoistKey := resolveParsePropNamesChild(ctx, propNames), typesKey(ctx, "names", propNames)
	if call := ctx.walker.sharedCall(hoistKey, target); call != nil {
		return call
	}
	match := checkedMatchOf(ctx, resolved)
	if match == matchesAll {
		return nil
	}
	key := ctx.key("pk", target)
	var matchExpr *codenode.Node
	if match == matchTested {
		matchExpr = parseValidateMatchExpr(ctx, resolved, key)
	}
	param := ctx.element("x", target)
	loop := codenode.Code("for (const ", ctx.declared(key, matchExpr), " in ", param, ")")
	if match == matchesNone {
		return hoistBoolPredicateFn(ctx, hoistKey, param, codenode.Code(loop, " {return false;} return true;"), target)
	}
	return hoistEveryFn(ctx, hoistKey, param, loop, matchExpr, nil, target)
}

// emitGroupedPostConstraintPred is nil, true when one member adds no check: the shared base shape then answers for all.
func emitGroupedPostConstraintPred(members []*reflection.RunType, ctx *EmitContext, target *codenode.Accessor) (pred *codenode.Node, unconstrained bool) {
	if slices.ContainsFunc(members, func(member *reflection.RunType) bool { return !hasPostConstraintCheck(member, ctx) }) {
		for _, member := range members {
			reportInvalidParamsWithin(member, ctx)
		}
		return nil, true
	}
	preds := codenode.List{Separator: " || "}
	for _, member := range members {
		armPred, ok := emitPostConstraintPredicate(member, ctx, target)
		if !ok {
			panic("parse: a member with a base shape key has no post-constraint predicate")
		}
		switch armPred.Value() {
		case codenode.ValueEmpty:
			unconstrained = true
		case codenode.ValueFalse:
		default:
			preds.Add(codenode.Group(armPred))
		}
	}
	if unconstrained {
		return nil, true
	}
	if pred = preds.Done(); pred == nil {
		pred = codenode.False()
	}
	return pred, false
}

// reportInvalidParamsWithin reports for the checks of rt no predicate is built for.
func reportInvalidParamsWithin(rt *reflection.RunType, ctx *EmitContext) {
	reflection.WalkGraphResolved(rt, ctx.ResolveRef, func(node *reflection.RunType) reflection.WalkAction {
		reportInvalidParams(node, ctx)
		return reflection.WalkContinue
	})
}

// wireGuard builds the test of one value; asking for it builds nothing.
type wireGuard func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node

func typeofWireGuard(typeName string) wireGuard {
	return func(_ *EmitContext, v *codenode.Accessor) *codenode.Node { return typeofCheck(v, typeName) }
}

func equalWireGuard(literal string) wireGuard {
	return func(_ *EmitContext, v *codenode.Accessor) *codenode.Node {
		return codenode.Wrap("", v.Node(), " === "+literal)
	}
}

// directBaseWireGuard is the pure wire-type guard of a JSON-natural scalar, nil for any other type; scalarDisjoint marks
// kinds with disjoint typeof domains.
func directBaseWireGuard(rt *reflection.RunType) (guard wireGuard, scalarDisjoint bool) {
	if rt == nil {
		return nil, false
	}
	switch rt.Kind {
	case reflection.KindString:
		return typeofWireGuard("string"), true
	case reflection.KindBoolean:
		return typeofWireGuard("boolean"), true
	case reflection.KindNull:
		return equalWireGuard("null"), true
	case reflection.KindNumber:
		return func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
			return numberBaseCheck(ctx.NumberMode(), v)
		}, true
	case reflection.KindLiteral:
		if lit, litOK := plainLiteralJS(rt); litOK {
			return equalWireGuard(lit), false
		}
		return nil, false
	case reflection.KindEnum:
		if len(rt.Values) == 0 {
			return nil, false
		}
		return func(_ *EmitContext, v *codenode.Accessor) *codenode.Node { return codenode.Group(enumCheck(rt, v)) }, false
	case reflection.KindTemplateLiteral:
		regex, regexOK := buildTemplateLiteralRegex(rt)
		if !regexOK {
			return typeofWireGuard("string"), false
		}
		return func(ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
			return codenode.Code(typeofCheck(v, "string"), " && ", ctx.hoistRegex(regex), ".test(", v, ")")
		}, false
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
		return nil, false
	}
	panic("unreachable")
}

// compileGroupBase parses the shape a group shares, without the checks its members differ by.
func compileGroupBase(rep *reflection.RunType, ctx *EmitContext, local *codenode.Accessor, strategy parseStrategy, unionObjectRoot bool) RTCode {
	if unionObjectRoot && strategy == parseStrategyCompact {
		return emitKeyedObjectParse(rep, ctx, local, false, compileParseBaseChild(strategy))
	}
	return emitParseBase(rep, ctx, local, strategy)
}

func emitGroupedTryBlock(
	ctx *EmitContext,
	v, src *codenode.Accessor,
	rep *reflection.RunType,
	groupRTs []*reflection.RunType,
	strategy parseStrategy,
	unionObjectRoot bool,
	checkMemberKeys bool,
	guard *codenode.Node,
	label string,
	hasMoreArms bool,
) (RTCode, bool) {
	compileBase := func(local *codenode.Accessor, baseStrategy parseStrategy) RTCode {
		defer ctx.provingCopy(local, src)()
		return compileGroupBase(rep, ctx, local, baseStrategy, unionObjectRoot)
	}

	probeMutate := strategy == parseStrategyMutate && hasMoreArms && canMutateInPlace(rep)
	if probeMutate {
		probe := ctx.element("pr", src)
		probeRT := compileBase(probe, parseStrategyClone)
		if probeRT.Type == CodeNS {
			return RTCode{}, false
		}
		pred, unconstrained := emitGroupedPostConstraintPred(groupRTs, ctx, probe)
		local := ctx.element("el", src)
		mutateRT := compileBase(local, parseStrategyMutate)
		if mutateRT.Type == CodeNS {
			return RTCode{}, false
		}
		var inner codeBuilder
		inner.letChild(probe, src, probeRT)
		if checkMemberKeys {
			inner.node(emitParseUnionMemberKeyCheck(rep, "", ctx, src, probe))
		}
		if !unconstrained {
			inner.add("if (", codenode.Not(pred), ") ", throwInvalidAt(ctx, "union", v))
		}
		inner.letChild(local, src, mutateRT)
		inner.add(v, " = ", local, "; break "+label+";")

		errVar := ctx.NextLocalVar("e")
		block := statements("try {", inner.done(CodeS).Node, "} catch ("+errVar+") {if (!", ctx.utl(), ".isInvalid("+errVar+")) throw "+errVar+";}")
		if guard != nil {
			return ifCode(guard, "{", block, "}"), true
		}
		return block, true
	}

	local := ctx.element("el", src)
	baseRT := compileBase(local, strategy)
	if baseRT.Type == CodeNS {
		return RTCode{}, false
	}
	pred, unconstrained := emitGroupedPostConstraintPred(groupRTs, ctx, local)

	var inner codeBuilder
	inner.letChild(local, src, baseRT)
	if checkMemberKeys {
		inner.node(emitParseUnionMemberKeyCheck(rep, "", ctx, src, local))
	}
	if !unconstrained {
		inner.add("if (", codenode.Not(pred), ") ", throwInvalidAt(ctx, "union", v))
	}
	inner.add(v, " = ", local, "; break "+label+";")

	block := inner.done(CodeS)
	if hasMoreArms {
		errVar := ctx.NextLocalVar("e")
		block = statements("try {", block.Node, "} catch ("+errVar+") {if (!", ctx.utl(), ".isInvalid("+errVar+")) throw "+errVar+";}")
	}
	if guard != nil {
		return ifCode(guard, "{", block, "}"), true
	}
	return block, true
}

func emitGroupedNonEnvelopedAtomics(ctx *EmitContext, v *codenode.Accessor, members []FlatAtomic, hasObjectMembers bool, checkMemberKeys bool, label string, strategy parseStrategy) (RTCode, bool) {
	compactMode := strategy == parseStrategyCompact
	keys := make([]string, len(members))
	groupable := make([]bool, len(members))
	for i, member := range members {
		keys[i], groupable[i] = baseShapeKey(member.Resolved, ctx, compactMode, false)
		// A member read from another JSON kind (Date from a string) parses alone, under its wire kind.
		groupable[i] = groupable[i] && member.Arm.class == decodeRaw
	}

	consumed := make([]bool, len(members))
	var arms codeBuilder

	for i := 0; i < len(members); i++ {
		if consumed[i] {
			continue
		}
		member := members[i]
		baseGuard, scalarDisjoint := directBaseWireGuard(member.Resolved)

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
			if baseGuard != nil {
				for _, memberIdx := range groupIdxs {
					consumed[memberIdx] = true
				}
				pred, unconstrained := emitGroupedPostConstraintPred(groupRTs, ctx, v)
				if pred.Value() == codenode.ValueFalse {
					continue
				}
				arms.ifNode(baseGuard(ctx, v))
				if unconstrained {
					arms.text("break " + label + ";")
				} else {
					arms.text("{")
					arms.ifNode(pred)
					arms.text("break " + label + ";}")
				}
				continue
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
			end := ctx.proving(proven{at: v, kinds: member.Arm.kinds})
			block, ok := emitGroupedTryBlock(ctx, v, v, member.Resolved, groupRTs, strategy, false, false, wirePreGuard(member.Arm.kinds, v), label, remainingArms)
			end()
			if ok {
				for _, memberIdx := range groupIdxs {
					consumed[memberIdx] = true
				}
				arms.code(block)
				continue
			}
		}

		consumed[i] = true
		if directGuard, canSkipTry := directWireMatchGuard(member.Resolved, ctx); canSkipTry {
			if directGuard != nil {
				arms.ifNode(directGuard(ctx, v))
			}
			arms.text("break " + label + ";")
			continue
		}
		wireGuard := wirePreGuard(member.Arm.kinds, v)
		end := ctx.proving(proven{at: v, kinds: member.Arm.kinds})
		local, childRT, ok := compileParseChild(ctx, member.Ref, "el", v)
		end()
		if !ok {
			return RTCode{}, false
		}
		if childRT.IsEmpty() && !(checkMemberKeys && unionMemberTakesKeyAssertion(member.Resolved, ctx)) {
			if wireGuard != nil {
				arms.ifNode(wireGuard)
			}
			arms.text("break " + label + ";")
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
		tryBlock := emitParseUnionTryArm(ctx, v, v, local, childRT, member.Resolved, member.ClassName, checkMemberKeys, label, probeMutate)
		arms.code(underGuard(wireGuard, tryBlock))
	}

	return arms.done(CodeS), true
}

// objectMemberRuns groups only contiguous members of one base shape, to keep the arm order.
func objectMemberRuns(ctx *EmitContext, members []FlatObject, subChecks [][]string, compactMode bool) [][]int {
	var runs [][]int
	last, lastGroupable := "", false
	for i, member := range members {
		key, groupable := baseShapeKey(member.Resolved, ctx, compactMode, true)
		if len(subChecks[i]) > 0 {
			key = fmt.Sprintf("%s|sub:%s", key, strings.Join(subChecks[i], "&"))
		}
		if i > 0 && groupable && lastGroupable && key == last {
			runs[len(runs)-1] = append(runs[len(runs)-1], i)
		} else {
			runs = append(runs, []int{i})
		}
		last, lastGroupable = key, groupable
	}
	return runs
}

// emitTryObjectMemberArms expects src to be known as an object.
func emitTryObjectMemberArms(ctx *EmitContext, v, src *codenode.Accessor, layout FlatLayout, subSlots []parseSubWrapSlot, checkMemberKeys bool, label string, strategy parseStrategy) (RTCode, bool) {
	defer ctx.proving(proven{at: src, kinds: jsonObject})()
	members := layout.ObjectMembers
	subChecks := make([][]string, len(members))
	for i, member := range members {
		subChecks[i] = memberSubWrapChecks(member.Resolved, subSlots, ctx)
	}
	runs := objectMemberRuns(ctx, members, subChecks, strategy == parseStrategyCompact)
	if laterKeys := layout.laterKeys(checkMemberKeys, ctx); laterKeys != nil {
		merge := newUnionMerge(ctx, layout, src, laterKeys, runs)
		if strategy == parseStrategyMutate {
			return merge.emitArmsInPlace(v, subSlots, label)
		}
		return merge.emitArms(v, subSlots, label, strategy)
	}

	var body codeBuilder
	emitSingle := func(i int) bool {
		member := members[i]
		local, childRT, ok := compileUnionObjectMemberParse(ctx, member, "el", src, strategy)
		if !ok {
			return false
		}
		guard := allOf(allGrouped(subChecks[i]), looseCheckGate(member.Resolved, ctx, src))
		probeMutate := strategy == parseStrategyMutate && i < len(members)-1
		tryBlock := emitParseUnionTryArm(ctx, v, src, local, childRT, member.Resolved, "", checkMemberKeys, label, probeMutate)
		if guard != nil {
			tryBlock = ifCode(guard, "{", tryBlock, "}")
		}
		body.code(tryBlock)
		return true
	}
	for _, run := range runs {
		if len(run) >= 2 {
			rep := members[run[0]].Resolved
			groupRTs := make([]*reflection.RunType, len(run))
			for k, member := range run {
				groupRTs[k] = members[member].Resolved
			}
			guard := allOf(allGrouped(subChecks[run[0]]), looseCheckGate(rep, ctx, src))
			if block, ok := emitGroupedTryBlock(ctx, v, src, rep, groupRTs, strategy, true, checkMemberKeys, guard, label, run[len(run)-1] < len(members)-1); ok {
				body.code(block)
				continue
			}
		}
		for _, member := range run {
			if !emitSingle(member) {
				return RTCode{}, false
			}
		}
	}
	return body.done(CodeS), true
}
