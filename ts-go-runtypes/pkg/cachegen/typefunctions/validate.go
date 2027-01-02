package typefunctions

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// numberBaseCheck is shared with validationerrors.go so the two stay in lockstep.
// The typeof mode accepts NaN / Infinity.
func numberBaseCheck(numberMode string, v *codenode.Accessor) *codenode.Node {
	switch numberMode {
	case constants.NumberModeTypeof:
		return typeofCheck(v, "number")
	case constants.NumberModeNotNaN:
		return codenode.Group("typeof ", v, "==='number'&&!Number.isNaN(", v, ")")
	default:
		return codenode.Atom("Number.isFinite(", v, ")")
	}
}

func typeofCheck(v *codenode.Accessor, name string) *codenode.Node {
	return codenode.Wrap("typeof ", v.Node(), "==='"+name+"'")
}

func instanceOf(v *codenode.Accessor, className string) *codenode.Node {
	return codenode.Wrap("", v.Node(), " instanceof "+className)
}

func isArray(v *codenode.Accessor) *codenode.Node {
	return codenode.Atom("Array.isArray(", v, ")")
}

// ValidateEmitter implements the `validate` rt function: a boolean validator per RunType.
type ValidateEmitter struct {
	// keyCheck is read only by FamilyOptions: an emitter built in place inside another walk has none, so case code
	// asks ctx.ChecksUnknownKeys / ChecksUnionMemberKeys.
	keyCheck keyCheckMode
}

func (ValidateEmitter) Args() []ArgSpec {
	return []ArgSpec{{Name: "v", Default: ""}}
}

func (ValidateEmitter) EmitCircularGuard(ctx *EmitContext, findCycle, skeleton *codenode.Node) *codenode.Node {
	return codenode.Code("if(", findCycle, "(", ctx.Accessor(), ",", skeleton, "))return false;")
}

// declareCycle: the local holds the path of the first cycle in v.
func declareCycle(v *codenode.Accessor, findCycle, skeleton *codenode.Node) (cycle *codenode.Accessor, line *codenode.Node) {
	cycle = codenode.Element("cyR", nil)
	return cycle, codenode.Code("const ", cycle, "=", findCycle, "(", v, ",", skeleton, ");")
}

// throwOnCycle is the guard of the families that throw on a bad value.
func throwOnCycle(v, utl *codenode.Accessor, findCycle, skeleton *codenode.Node) *codenode.Node {
	cycle, line := declareCycle(v, findCycle, skeleton)
	return codenode.Code(line, "if(", cycle, ")throw ", utl, ".circularError(", cycle, ");")
}

// validationSupports is the kind set shared by validate AND validationErrors: both families must cover exactly the same kinds.
// Keep it in lockstep with EmitVisitor's switch: drift would silently emit broken JS or skip a valid kind.
// KindEnumMember is excluded on purpose: the reference throws "Enum member operations are not supported" from emitIsType.
//
//mion:every-kind TestKindHelpers_EveryKindHasARow
func validationSupports(rt *reflection.RunType) bool {
	if rt == nil {
		return false
	}
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown,
		reflection.KindNever, reflection.KindVoid,
		reflection.KindNull, reflection.KindUndefined,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindBigInt, reflection.KindSymbol,
		reflection.KindObject, reflection.KindRegexp,
		reflection.KindLiteral, reflection.KindEnum:
		return true
	case reflection.KindArray:
		// A malformed KindArray with Child=nil would otherwise reach EmitVisitor and panic.
		return rt.Child != nil
	case reflection.KindObjectLiteral:
		return true
	case reflection.KindClass:
		// Date is atomic, a plain class shares the interface emit, and Map / Set get their own arms.
		// NonSerializable IS supported so the renderer emits a throw-factory for it, mirroring the reference's throwing emitIsType.
		switch rt.SubKind {
		case reflection.SubKindDate, reflection.SubKindUrl, reflection.SubKindNone, reflection.SubKindMap, reflection.SubKindSet,
			reflection.SubKindNonSerializable:
			return true
		}
		return reflection.IsTemporalSubKind(rt.SubKind)
	case reflection.KindPromise:
		// Promise<T> is only a thenable check here: the wrapped T cannot be validated synchronously (use `Awaited<P>`).
		return true
	case reflection.KindProperty, reflection.KindPropertySignature:
		return true
	case reflection.KindIndexSignature:
		return true
	case reflection.KindFunction, reflection.KindMethod,
		reflection.KindMethodSignature, reflection.KindCallSignature:
		// At top level these emit `typeof v === 'function'`; as an object child the parent skips the slot (see emitObjectValidate).
		return true
	case reflection.KindTuple:
		return true
	case reflection.KindTupleMember:
		return true
	case reflection.KindUnion:
		// An empty union resolves to `never` per the reference semantics.
		return len(rt.Children) > 0
	case reflection.KindTemplateLiteral:
		// Without a populated Literal payload the regex would be `^$`, matching only the empty string.
		return rt.Literal != nil
	case reflection.KindParameter, reflection.KindTypeParameter, reflection.KindIntersection,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindInfer, reflection.KindRef:
		return false
	}
	panic("unreachable")
}

func (ValidateEmitter) Supports(rt *reflection.RunType) bool {
	return validationSupports(rt)
}

// IsRTInlined delegates to DefaultIsRTInlined: the reference defines the predicate once for every rt fn, with no per-class override.
func (ValidateEmitter) IsRTInlined(ctx *InlineContext) bool {
	return DefaultIsRTInlined(ctx)
}

// IsNoopType — the val entry is `() => true` exactly for any/unknown roots.
func (ValidateEmitter) IsNoopType(rt *reflection.RunType, ctx *EmitContext) bool {
	return isNoopForValidate(rt, ctx)
}

// ReturnName is `v`: CodeE / CodeRB bodies carry their own return, so this is only the statement-shape fallback.
func (ValidateEmitter) ReturnName() string {
	return "v"
}

// EmitConstraints chains the node's format, contains, patternProperties and propertyNames checks onto base.
func (ValidateEmitter) EmitConstraints(rt *reflection.RunType, ctx *EmitContext, base RTCode) RTCode {
	reportInvalidParams(rt, ctx)
	// The kind check runs first, so a format regex or call never sees a value of the wrong kind.
	// Structural formats ride statement-shaped bases, which must hoist into a ctxFn before a check can chain on.
	if !base.IsEmpty() && rt != nil && rt.FormatAnnotation != nil {
		if emitter, ok := formats.LookupForRunType(rt); ok {
			check := ctx.formatValidateCheck(rt, emitter, ctx.formatValExpr(rt))
			if check != nil {
				if base.Type != CodeE {
					base = ctx.AsExpression(base)
				}
				if base.Type != CodeE {
					panic("validate: format check on a base that did not reduce to a boolean expression (kind " +
						strconv.Itoa(int(rt.Kind)) + ") — dropping it would silently weaken validation")
				}
				base = andChain([]RTCode{base, expr(codenode.Group(check))})
			}
		}
	}
	if rt != nil && len(rt.Contains) > 0 {
		// An unsupported member's CodeNS propagates to the walker's alwaysThrow lane, never the hard resolver error below.
		if base.Type == CodeNS {
			return base
		}
		if base.Type != CodeE {
			base = ctx.AsExpression(base)
		}
		if base.Type != CodeE {
			panic("validate: contains on a base that did not reduce to a boolean expression (kind " +
				strconv.Itoa(int(rt.Kind)) + ") — dropping it would silently weaken validation")
		}
		for position := range rt.Contains {
			base = andSplice(base, emitContainsCount(ctx, rt, position))
		}
	}
	if rt != nil && (len(rt.PatternProps) > 0 || len(rt.PropNames) > 0) {
		// Same NS-propagation rule as the contains splice above.
		if base.Type == CodeNS {
			return base
		}
		if base.Type != CodeE {
			base = ctx.AsExpression(base)
		}
		if base.Type != CodeE {
			panic("validate: patternProperties/propertyNames on a base that did not reduce to a boolean expression (kind " +
				strconv.Itoa(int(rt.Kind)) + ") — dropping them would silently weaken validation")
		}
		for position := range rt.PatternProps {
			base = andSplice(base, emitPatternPropCheck(ctx, rt, position))
		}
		for _, propNames := range rt.PropNames {
			if check := emitPropNamesCheck(ctx, rt, propNames); !check.IsEmpty() {
				base = andSplice(base, check)
			}
		}
	}
	return base
}

// andSplice drops a side that checks nothing.
func andSplice(base, check RTCode) RTCode {
	if check.Node.Value() == codenode.ValueTrue {
		return base
	}
	if value := base.Node.Value(); value == codenode.ValueEmpty || value == codenode.ValueTrue {
		return check
	}
	return andChain([]RTCode{base, check})
}

// checkedParam is the parameter a hoisted check of rt reads its value from.
func checkedParam(ctx *EmitContext, rt *reflection.RunType) *codenode.Accessor {
	param := ctx.element("x", ctx.Accessor())
	setTypeLocal(rt, param, ctx)
	return param
}

// emitContainsCount counts the items matching the child of rt's check at position; a negative Max means unbounded.
func emitContainsCount(ctx *EmitContext, rt *reflection.RunType, position int) RTCode {
	containsCheck, key := rt.Contains[position], typesKey(ctx, "contains"+strconv.Itoa(position), rt)
	if call := ctx.walker.sharedCall(key, ctx.Accessor()); call != nil {
		return expr(call)
	}
	boundsOver := func(count *codenode.Node) *codenode.Node {
		atLeast := ">=" + formats.FormatNumber(containsCheck.Min)
		if containsCheck.Max < 0 {
			return codenode.Group(count, atLeast)
		}
		return codenode.Group(count, atLeast+"&&", count, "<="+formats.FormatNumber(containsCheck.Max))
	}
	resolved := ctx.ResolveRef(containsCheck.Child)
	if resolved == nil {
		panic("validate: unresolvable contains child — dropping it would silently weaken validation")
	}
	if checkedMatchOf(ctx, resolved) == matchesNone {
		return RTCode{Node: codenode.Constant(noneFits(containsCheck)), Type: CodeE}
	}
	param := checkedParam(ctx, rt)
	loop := containsLoop(ctx, rt, param)
	ctx.SetChildAccessor(loop.item)
	childRT := ctx.CompileChild(containsCheck.Child, CodeE)
	ctx.SetChildAccessor(nil)
	if childRT.Type != CodeE {
		panic("validate: contains child did not compile to a boolean expression — dropping it would silently weaken validation")
	}
	switch childRT.Node.Value() {
	case codenode.ValueEmpty, codenode.ValueTrue:
		return RTCode{Node: boundsOver(containsCount(rt, ctx.Accessor())), Type: CodeE}
	case codenode.ValueFalse:
		dropFrame(ctx, childRT)
		return RTCode{Node: codenode.Constant(noneFits(containsCheck)), Type: CodeE}
	}
	nVar := ctx.NextLocalVar("cn")
	return expr(hoistBoolPredicateFn(ctx, key, param, codenode.Code("let "+nVar+"=0;", loop.head(childRT.Node), "{if(", childRT.Node.Ungrouped(),
		")"+nVar+"++}return ", boundsOver(textNode(nVar)).Ungrouped()), ctx.Accessor()))
}

// noneFits reports that a value none of whose items pass check still meets its bounds.
func noneFits(check *reflection.ContainsCheck) bool {
	return check.Min <= 0
}

// containsContradictions covers `contains` bounds: they ride the `__rtContains` sentinel, so no format emitter sees them.
// Only wrong counts and provable emptiness: `minContains: 0` is legal 2020-12, and a child the entry type rejects is undecidable here.
func containsContradictions(rt *reflection.RunType) []string {
	label := structuralWrapperName(rt)
	var errs []string
	for _, containsCheck := range rt.Contains {
		counts := formats.ValidateCount(containsCheck.Min, label, "minContains")
		if containsCheck.Max != reflection.UnboundedContains {
			counts = append(counts, formats.ValidateCount(containsCheck.Max, label, "maxContains")...)
		}
		if len(counts) > 0 {
			errs = append(errs, counts...)
			continue
		}
		if containsCheck.Max >= 0 && containsCheck.Min > containsCheck.Max {
			if containsCheck.Min == 1 {
				errs = append(errs, label+": `maxContains: 0` is less than `minContains`, which is 1 when not written. Write `minContains: 0` for none")
			} else {
				errs = append(errs, label+": `minContains` cannot be greater than `maxContains`")
			}
		}
		// N entries hold at most N matching ones.
		if rt.FormatAnnotation == nil {
			continue
		}
		if maxItems, ok := formats.ReadNumberParam(rt.FormatAnnotation.Params, "maxItems"); ok && maxItems >= 0 && containsCheck.Min > maxItems {
			errs = append(errs, label+": `minContains` cannot be greater than `maxItems`")
		}
	}
	return errs
}

// structuralWrapperName is the wrapper a diagnostic names, picked from the node's own base so the message points at the
// spelling the author wrote. A contains-only node has no annotation, so the base kind decides.
func structuralWrapperName(rt *reflection.RunType) string {
	if rt.Kind == reflection.KindClass {
		switch rt.SubKind {
		case reflection.SubKindSet:
			return "FormattedSet"
		case reflection.SubKindMap:
			return "FormattedMap"
		}
	}
	return "FormattedArray"
}

// A Map's default iterator yields `[key, value]`, so its contains child is a TUPLE on the same loop variable.
type containsIteration struct {
	// head takes the loop's body: an item nothing reads is declared with a `_`.
	head func(body *codenode.Node) *codenode.Node
	item *codenode.Accessor
}

// containsCount is how many items v holds.
func containsCount(rt *reflection.RunType, v *codenode.Accessor) *codenode.Node {
	if isSetOrMap(rt) {
		return codenode.Wrap("", v.Node(), ".size")
	}
	return lengthOf(v)
}

func isSetOrMap(rt *reflection.RunType) bool {
	return rt.Kind == reflection.KindClass && (rt.SubKind == reflection.SubKindSet || rt.SubKind == reflection.SubKindMap)
}

// containsExpected is the kind an error names for a value with the wrong count.
func containsExpected(rt *reflection.RunType) string {
	switch {
	case !isSetOrMap(rt):
		return "array"
	case rt.SubKind == reflection.SubKindMap:
		return "map"
	}
	return "set"
}

// containsLoop walks the items of v, a value of rt.
func containsLoop(ctx *EmitContext, rt *reflection.RunType, v *codenode.Accessor) containsIteration {
	if isSetOrMap(rt) {
		item := ctx.element("ci", nil)
		setIterableItemType(rt.SubKind == reflection.SubKindMap, iterableTypeArgs(iterableInnerTypes(rt, ctx), ctx), item, ctx)
		return containsIteration{
			head: func(body *codenode.Node) *codenode.Node {
				return codenode.Code("for(const ", ctx.declared(item, body), " of ", v, ")")
			},
			item: item,
		}
	}
	index := ctx.counter("ci")
	return containsIteration{
		head: func(*codenode.Node) *codenode.Node {
			return codenode.Code("for(let ", index, "=0;", index, "<", v, ".length;", index, "++)")
		},
		item: v.Index(index),
	}
}

// emitPatternPropCheck compiles the value child against a walker-allocated key, so a hoisted child still sees it.
func emitPatternPropCheck(ctx *EmitContext, rt *reflection.RunType, position int) RTCode {
	patternProp, hoistKey := rt.PatternProps[position], typesKey(ctx, "pattern"+strconv.Itoa(position), rt)
	if call := ctx.walker.sharedCall(hoistKey, ctx.Accessor()); call != nil {
		return expr(call)
	}
	resolved := ctx.ResolveRef(patternProp.Value)
	if resolved == nil {
		panic("validate: unresolvable patternProperties value child — dropping it would silently weaken validation")
	}
	param := checkedParam(ctx, rt)
	key := ctx.key("pk", param)
	var refused *codenode.Node
	if checkedMatchOf(ctx, resolved) != matchesNone {
		ctx.SetChildAccessor(param.Index(key))
		childRT := ctx.CompileChild(patternProp.Value, CodeE)
		ctx.SetChildAccessor(nil)
		if childRT.Type != CodeE {
			panic("validate: patternProperties value child did not compile to a boolean expression")
		}
		switch childRT.Node.Value() {
		case codenode.ValueEmpty, codenode.ValueTrue:
			return RTCode{Node: codenode.True(), Type: CodeE}
		}
		refused = codenode.Not(childRT.Node)
	}
	var matched codenode.Builder
	matched.Add(ctx.hoistRegex(patternProp.Source), ".test(", key, ")")
	if refused != nil {
		matched.Add("&&", refused)
	}
	// `for…in`, not `for…of Object.keys(v)`: the same enumeration with no key array per call.
	return expr(hoistBoolPredicateFn(ctx, hoistKey, param, codenode.Code("for(const ", key, " in ", param, ")", skipUnset(rt, ctx, key, param), "{if(", matched.Done(), ")return false}return true"), ctx.Accessor()))
}

// emitPropNamesCheck compiles the child against the KEY, never `v[key]`, so the whole sweep hoists into the prologue.
func emitPropNamesCheck(ctx *EmitContext, rt, propNames *reflection.RunType) RTCode {
	resolved := ctx.ResolveRef(propNames)
	if resolved == nil {
		panic("validate: unresolvable propertyNames child — dropping it would silently weaken validation")
	}
	object, word, names := codenode.Argument("o"), "object", strings.Join(unsetNames(rt, ctx), ",")
	if names != "" {
		// `object` lacks names like __defineGetter__.
		word = "any"
	}
	sweep := formats.HoistCall(ctx, "pnFn", resolved.ID+names, formats.Param(ctx, object, word), ctx.depValExpr(ctx.Accessor()), func() *codenode.Node {
		key := ctx.key("pk", object)
		skip := skipUnset(rt, ctx, key, object)
		if checkedMatchOf(ctx, resolved) == matchesNone {
			return codenode.Code("for(const ", ctx.declared(key, skip), " in ", object, ")", skip, "return false;return true")
		}
		ctx.SetChildAccessor(key)
		childRT := ctx.CompileChild(propNames, CodeE)
		ctx.SetChildAccessor(nil)
		if childRT.Type != CodeE {
			panic("validate: propertyNames child did not compile to a boolean expression")
		}
		if childRT.IsEmpty() {
			return nil
		}
		refuse := codenode.Code("{if(", codenode.Not(childRT.Node), ")return false}")
		if childRT.Node.Value() == codenode.ValueFalse {
			dropFrame(ctx, childRT)
			refuse = textNode("return false;")
		}
		return codenode.Code("for(const ", ctx.declared(key, codenode.Code(skip, childRT.Node)), " in ", object, ")", skip, refuse, "return true")
	})
	return RTCode{Node: sweep, Type: CodeE}
}

// JS strings are single-quoted to keep the JSON envelope's escape budget small.
// A kind Supports rejects can still arrive as a child; it takes the CodeNS arm.
//
//mion:visitor TestFamilyEmitters_EveryKindHasARow
func (ValidateEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Type: CodeE}
	}
	v := ctx.Accessor()
	switch rt.Kind {
	case reflection.KindString:
		return RTCode{Node: typeofCheck(v, "string"), Type: CodeE}

	case reflection.KindNumber:
		// The default isFinite rejects NaN and Infinity; numberMode loosens that to align with other libraries.
		return RTCode{Node: numberBaseCheck(ctx.NumberMode(), v), Type: CodeE}

	case reflection.KindBoolean:
		return RTCode{Node: typeofCheck(v, "boolean"), Type: CodeE}

	case reflection.KindBigInt:
		// Infinity / -Infinity rejection falls out of `typeof` automatically.
		return RTCode{Node: typeofCheck(v, "bigint"), Type: CodeE}

	case reflection.KindSymbol:
		// Unsupported: `typeof v === 'symbol'` accepts ANY symbol, and identity is not comparable across realms or round-trips.
		return RTCode{Type: CodeNS}

	case reflection.KindNull:
		return expr(v, "===null")

	case reflection.KindUndefined:
		// `typeof === 'undefined'` here while void uses `=== undefined`: different emit text, same accepted value set.
		return RTCode{Node: typeofCheck(v, "undefined"), Type: CodeE}

	case reflection.KindVoid:
		// void accepts only undefined; null is explicitly rejected.
		return expr(v, "===undefined")

	case reflection.KindAny, reflection.KindUnknown:
		// Finalize collapses `true` to a noop: the renderer skips the factory and consumers fall back to `() => true`.
		if ctx.IsRoot() {
			ctx.EmitDiagnosticSlot(SlotRootAnyUnknown)
		}
		return RTCode{Node: codenode.True(), Type: CodeE}

	case reflection.KindNever:
		return RTCode{Node: codenode.False(), Type: CodeE}

	case reflection.KindObject:
		// Explicit null rejection despite JS `typeof null === 'object'`.
		return RTCode{Node: objectGuard(v, nil), Type: CodeE}

	case reflection.KindRegexp:
		// DataOnly strips RegExp, so it is refused wherever it would collapse the value to never.
		return RTCode{Type: CodeNS}

	case reflection.KindClass:
		if rt.SubKind == reflection.SubKindDate {
			// Rejects Invalid Date (`new Date('xx')`, whose getTime() is NaN).
			// The entry carries every Date prototype method as a Child; this leaf emit IGNORES them, as every other rt fn does.
			return expr(codenode.Group(v, " instanceof Date&&!isNaN(", ctx.methodOwner(ctx.depValExpr(v), typeDate), ".getTime())"))
		}
		if rt.SubKind == reflection.SubKindUrl {
			// A URL cannot be built invalid (its constructor throws), so instanceof suffices.
			return expr(codenode.Group(v, " instanceof URL"))
		}
		if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
			// Temporal types are always valid once constructed (`from` throws instead), so a bare instanceof suffices.
			return expr(codenode.Group(v, " instanceof "+info.Builtin))
		}
		if rt.SubKind == reflection.SubKindMap {
			return entriesValidate(ctx, v, mapEntries(rt, ctx))
		}
		if rt.SubKind == reflection.SubKindSet {
			return entriesValidate(ctx, v, setEntries(rt, ctx))
		}
		if rt.SubKind == reflection.SubKindNonSerializable {
			// CodeNS makes the renderer emit a throw-factory, so the throw surfaces when createValidateFn() is called.
			return RTCode{Type: CodeNS}
		}
		if rt.SubKind != reflection.SubKindNone {
			// Unknown future subkind — keep the silent-skip path.
			return RTCode{Type: CodeNS}
		}
		return emitObjectValidate(rt, ctx, v)

	case reflection.KindPromise:
		// DataOnly strips a thenable; validate the resolved value with `Awaited<P>` instead.
		return RTCode{Type: CodeNS}

	case reflection.KindEnum:
		// Mixed enums hold numeric reverse-mapped and string values, so each entry goes through jsLiteralFromAny.
		if len(rt.Values) == 0 {
			return RTCode{Node: codenode.False(), Type: CodeE}
		}
		return expr(codenode.Group(enumCheck(rt, v)))

	case reflection.KindLiteral:
		return emitLiteral(rt, v)

	case reflection.KindArray:
		// A CodeNS element is a positional slot, so it makes the root alwaysThrow (T3), like tuple slots and union members.
		// A CodeNS property child is absorbed instead, the parent dropping it with a Warning.
		if rt.Child == nil {
			return RTCode{Type: CodeE}
		}
		index := ctx.counter("i")
		ctx.SetChildAccessor(v.Index(index))
		childRT := ctx.CompileChild(rt.Child, CodeE)
		ctx.SetChildAccessor(nil)
		if childRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		switch childRT.Node.Value() {
		case codenode.ValueEmpty, codenode.ValueTrue:
			return RTCode{Node: isArray(v), Type: CodeE}
		case codenode.ValueFalse:
			dropFrame(ctx, childRT)
			return expr(codenode.Group(isArray(v), "&&", v, ".length===0"))
		}
		return RTCode{Node: codenode.Code("if(!Array.isArray(", v, "))return false;for(let ", index, "=0;", index, "<", v, ".length;", index,
			"++){if(", codenode.Not(childRT.Node), ")return false}return true"), Type: CodeRB}

	case reflection.KindObjectLiteral:
		return emitObjectValidate(rt, ctx, v)

	case reflection.KindProperty, reflection.KindPropertySignature:
		// Skips entirely when the wrapped child is function-flavoured.
		return emitPropertyValidate(rt, ctx, v)

	case reflection.KindIndexSignature:
		return emitIndexSignatureValidate(rt, ctx, v)

	case reflection.KindFunction, reflection.KindMethod,
		reflection.KindMethodSignature, reflection.KindCallSignature:
		// DataOnly strips every callable; per-arg validation goes through `Parameters<F>`, which routes into the tuple emit.
		return RTCode{Type: CodeNS}

	case reflection.KindTuple:
		// CodeRB: a rest member's for-loop inside `a && b` is invalid JS.
		return emitTupleValidate(rt, ctx, v)

	case reflection.KindTupleMember:
		return emitTupleMemberValidate(rt, ctx, v)

	case reflection.KindUnion:
		return emitUnionValidate(rt, ctx, v)

	case reflection.KindTemplateLiteral:
		return emitTemplateLiteralValidate(rt, ctx, v)

	case reflection.KindParameter, reflection.KindTypeParameter, reflection.KindIntersection,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindInfer, reflection.KindRef:
		// CodeNS: the walker latches IsUnsupported and parents propagate it, so the entry is skipped, not a renderer crash.
		return RTCode{Type: CodeNS}
	}
	panic("unreachable")
}

func emitTupleValidate(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if len(rt.Children) == 0 {
		// Empty tuple: kept as an expression since it is noop-free.
		return expr("Array.isArray(", v, ")&&", v, ".length===0")
	}
	var body codeBuilder
	body.add("if(!Array.isArray(", v, "))return false;")
	if lengthFails := wireTupleOf(rt, ctx).LengthFails(v); lengthFails != nil {
		body.add("if(", lengthFails, ")return false;")
	}
	for _, child := range rt.Children {
		resolved := ctx.ResolveRef(child)
		// Request RB for a rest member so the walker doesn't IIFE-wrap it, which would discard the inner `return false`.
		expectedType := CodeE
		if isRestTupleMember(resolved) {
			expectedType = CodeRB
		}
		childRT := ctx.CompileChild(child, expectedType)
		if childRT.Type == CodeNS {
			// The walker already latched IsUnsupported.
			return RTCode{Type: CodeNS}
		}
		if childRT.Type == CodeRB && !childRT.IsEmpty() {
			// The rest loop joins without its closing `return true`, which would skip the checks after it.
			body.code(returnTrueHead(ctx, childRT))
			continue
		}
		body.node(refuseUnless(childRT))
	}
	body.text("return true")
	return body.done(CodeRB)
}

// emitTupleMemberValidate: a rest member returns a CodeRB for-loop, which the parent tuple embeds directly.
func emitTupleMemberValidate(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeE}
	}
	resolved := ctx.ResolveRef(rt.Child)
	if resolved == nil {
		// Non-serializable child.
		return expr(parentTuple(ctx).Read(rt, v), "===undefined")
	}
	// A non-data slot (a function included) compiles to CodeNS below: DataOnly makes the whole tuple never.
	if isRestTupleMember(rt) {
		index := ctx.counterFrom("i", positionOf(rt))
		// A typed tuple read at a counter is any member's type, so the item is cast to its own.
		item := v.Index(index)
		if ctx.TypedInput() {
			item = castTS(resolved, item, ctx)
		}
		ctx.SetChildAccessor(item)
		childRT := ctx.CompileChild(rt.Child, CodeE)
		ctx.SetChildAccessor(nil)
		if childRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		refuse := refuseUnless(childRT)
		if refuse == nil {
			// Any item passes, so any length does.
			return RTCode{Type: CodeE}
		}
		head := codenode.Code("for(let ", index, "="+strconv.Itoa(index.Start())+";", index, "<", parentTuple(ctx).RestEnd(v), ";", index,
			"++){", refuse, "}")
		return RTCode{Node: codenode.ReturnTrueBlock(head), Type: CodeRB}
	}
	accessor := parentTuple(ctx).Read(rt, v)
	ctx.SetChildAccessor(accessor)
	childRT := ctx.CompileChild(rt.Child, CodeE)
	ctx.SetChildAccessor(nil)
	if childRT.Type == CodeNS {
		return RTCode{Type: CodeNS}
	}
	if childRT.IsEmpty() {
		return RTCode{Type: CodeE}
	}
	if rt.Optional && childRT.Node.Value() != codenode.ValueTrue {
		return expr(accessor, "===undefined||", childRT.Node)
	}
	return childRT
}

// emitUnionValidate puts the object arms behind one shared null guard, so a null input cannot crash a property access.
// Without looseCheckGate (json_prepare.go) `{c: 'foo'}` would match `{a?: string; b?: string}`, which TS rejects.
func emitUnionValidate(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	// `Date | symbol` validates as `Date`. An all-stripped union keeps its members and falls through to CodeNS below,
	// rendering the alwaysThrow factory.
	children := dataOnlyUnionMembers(rt, ctx)
	// The validateUnionKeys families only; validate_union_keys.go says why the splice lands here, not on the object arm.
	checkMemberKeys := ctx.ChecksUnionMemberKeys() && unionChecksMemberKeys(children, ctx)
	// Multi-member typedInput unions cannot narrow `v` to each arm's properties or child dep.
	castUnionAccessor := ctx.TypedInput() && unionNeedsAnyCast(children, ctx)
	if castUnionAccessor {
		ctx.SetChildAccessor(v.As(ctx.AnyType(), codenode.InParens))
		defer ctx.SetChildAccessor(nil)
	}
	shared, end := ctx.sharing(children, len(ctx.walker.Stack)+1)
	defer end()
	checks, objectChecks := codenode.List{Separator: "||"}, codenode.List{Separator: "||"}
	for _, child := range children {
		resolved := ctx.ResolveRef(child)
		if resolved == nil {
			continue
		}
		childRT := ctx.CompileChild(child, CodeE)
		if childRT.Type == CodeNS {
			// Only reachable when EVERY member is stripped (the union's DataOnly projection is `never`).
			return RTCode{Type: CodeNS}
		}
		if childRT.IsEmpty() {
			continue
		}
		childCode := childRT
		if gate := looseCheckGate(resolved, ctx, v); gate != nil {
			childCode = expr(codenode.Group(childCode.Node, "&&", gate))
		}
		// LAST in the arm: the key count is only sound once every declared property was verified present.
		if checkMemberKeys {
			if assertion := unionMemberKeyAssertion(resolved, ctx); assertion != nil {
				childCode = andChain([]RTCode{childCode, {Node: assertion, Type: CodeE}})
			}
		}
		if isObjectLikeKind(resolved.Kind) {
			objectChecks.Add(childCode.Node)
		} else {
			checks.Add(childCode.Node)
		}
	}
	if objects := objectChecks.Done(); objects != nil {
		// emitObjectValidate drops its own `typeof` object term under a union, since this shared guard already rejects null.
		checks.Add(objectGuard(v, codenode.Group(objects)))
	}
	chain := checks.Done()
	if chain == nil {
		return RTCode{Node: codenode.False(), Type: CodeE}
	}
	if locals := shared.declare(ctx); locals != nil {
		return RTCode{Node: codenode.Code(locals, "return ", chain), Type: CodeRB}
	}
	return expr(codenode.Group(chain))
}

// unionNeedsAnyCast is true when TS cannot narrow union arms under typedInput.
func unionNeedsAnyCast(children []*reflection.RunType, ctx *EmitContext) bool {
	nonNullish := 0
	hasComplex := false
	for _, child := range children {
		resolved := ctx.ResolveRef(child)
		if resolved == nil || resolved.Kind == reflection.KindNull || resolved.Kind == reflection.KindUndefined {
			continue
		}
		nonNullish++
		if isObjectLikeKind(resolved.Kind) || resolved.Kind == reflection.KindArray || resolved.Kind == reflection.KindTuple || resolved.Kind == reflection.KindClass || resolved.Name != "" {
			hasComplex = true
		}
	}
	return nonNullish > 1 && hasComplex
}

// collection is a Map or Set as a check iterates it.
type collection struct {
	class, iterator string
	entry           *codenode.Accessor
	checks          []entryCheck
}

// mapEntries reaches K and V through the serializer's KindParameter wrappers (SubKindMapKey / SubKindMapValue).
func mapEntries(rt *reflection.RunType, ctx *EmitContext) collection {
	keyType, valueType := mapKeyValueTypes(rt, ctx)
	entry := ctx.element("entry", nil)
	return collection{"Map", ".entries()", entry, []entryCheck{
		{of: keyType, local: ctx.element("k", entry.At(0)), read: entry.At(0), failed: "mapKey"},
		{of: valueType, local: ctx.element("val", entry.At(1)), read: entry.At(1), failed: "mapValue"},
	}}
}

func setEntries(rt *reflection.RunType, ctx *EmitContext) collection {
	item := ctx.element("item", nil)
	return collection{"Set", ".values()", item, []entryCheck{{of: setItemType(rt, ctx), local: item, failed: "setKey"}}}
}

// entryCheck is one checked part of an iterated entry; the check reads local, which is read's value.
type entryCheck struct {
	of          *reflection.RunType
	local, read *codenode.Accessor
	// failed names the part in an error's path.
	failed string
}

// compile is empty for a part with no type.
func (check entryCheck) compile(ctx *EmitContext, expected CodeType) RTCode {
	if check.of == nil {
		return RTCode{Type: expected}
	}
	ctx.SetChildAccessor(check.local)
	defer ctx.SetChildAccessor(nil)
	return ctx.CompileChild(check.of, expected)
}

// bind declares local when code reads it.
func (check entryCheck) bind(body *codeBuilder, code *codenode.Node) {
	if check.read != nil && codenode.ReadsLocal(code, check.local) {
		body.add("const ", check.local, "=", check.read, ";")
	}
}

// entriesValidate loops over the entries, unless no entry can fail or every entry does.
func entriesValidate(ctx *EmitContext, v *codenode.Accessor, of collection) RTCode {
	var body codeBuilder
	var printed []RTCode
	refused := false
	for _, check := range of.checks {
		if check.of != nil && check.read != nil {
			setTypeLocal(check.of, check.local, ctx)
		}
		childRT := check.compile(ctx, CodeE)
		if childRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		value := childRT.Node.Value()
		if value == codenode.ValueEmpty || value == codenode.ValueTrue {
			continue
		}
		// A check that runs before the refused one may throw, so it keeps the loop.
		refused = refused || len(printed) == 0 && value == codenode.ValueFalse
		printed = append(printed, childRT)
		check.bind(&body, childRT.Node)
		body.add("if(", codenode.Not(childRT.Node), ")return false;")
		if refused {
			break
		}
	}
	switch {
	case refused:
		for _, childRT := range printed {
			dropFrame(ctx, childRT)
		}
		return expr(codenode.Group(instanceOf(v, of.class), "&&", v, ".size===0"))
	case len(printed) == 0:
		return expr(codenode.Group(realCollection(v, of.class)))
	}
	loop := body.done(CodeS).Node
	return RTCode{Node: codenode.Code("if(", codenode.Not(instanceOf(v, of.class)), ")return false;for(const ", ctx.declared(of.entry, loop),
		" of ", v, of.iterator+"){", loop, "}return true"), Type: CodeRB}
}

// realCollection reads `size`, which throws on an object that only has the class as its prototype, as a loop does.
func realCollection(v *codenode.Accessor, class string) *codenode.Node {
	return codenode.Code(instanceOf(v, class), "&&", v, ".size>=0")
}

// mapKeyValueTypes reaches through the synthetic KindParameter wrappers in Map.Arguments — [0] the key (SubKindMapKey),
// [1] the value (SubKindMapValue) — and returns nil for a missing slot so the caller can collapse that arm.
func mapKeyValueTypes(rt *reflection.RunType, ctx *EmitContext) (key, value *reflection.RunType) {
	if len(rt.Arguments) >= 1 {
		wrapper := ctx.ResolveRef(rt.Arguments[0])
		if wrapper != nil {
			key = wrapper.Child
		}
	}
	if len(rt.Arguments) >= 2 {
		wrapper := ctx.ResolveRef(rt.Arguments[1])
		if wrapper != nil {
			value = wrapper.Child
		}
	}
	return key, value
}

// setItemType reaches through the synthetic KindParameter wrapper (SubKindSetItem) in Set.Arguments to the element type.
func setItemType(rt *reflection.RunType, ctx *EmitContext) *reflection.RunType {
	if len(rt.Arguments) == 0 {
		return nil
	}
	wrapper := ctx.ResolveRef(rt.Arguments[0])
	if wrapper == nil {
		return nil
	}
	return wrapper.Child
}

// iterableInnerTypes returns the children to walk for a native iterable: [key, value] for a Map, [item] for a Set.
func iterableInnerTypes(rt *reflection.RunType, ctx *EmitContext) []*reflection.RunType {
	if rt.SubKind == reflection.SubKindMap {
		keyType, valueType := mapKeyValueTypes(rt, ctx)
		return []*reflection.RunType{keyType, valueType}
	}
	return []*reflection.RunType{setItemType(rt, ctx)}
}

// emitTemplateLiteralValidate hoists the anchored regex, so it is built once per factory, not per call.
func emitTemplateLiteralValidate(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	regex, ok := buildTemplateLiteralRegex(rt)
	if !ok {
		// Malformed payload: a typeof-string check, not a panic inside the renderer.
		return RTCode{Node: typeofCheck(v, "string"), Type: CodeE}
	}
	return expr(codenode.Group("typeof ", v, "==='string'&&", ctx.hoistRegex(regex), ".test(", v, ")"))
}

// buildTemplateLiteralRegex rebuilds the anchored regex from rt.Literal's `{templateLiteral: {texts, placeholders}}` wire shape.
// Returns false when the payload is missing or malformed, and the caller degrades to a plain typeof-string check.
func buildTemplateLiteralRegex(rt *reflection.RunType) (string, bool) {
	texts, placeholders, ok := schemadoc.TemplateParts(rt)
	if !ok {
		return "", false
	}
	var body strings.Builder
	body.WriteByte('^')
	for i, text := range texts {
		body.WriteString(escapeRegex(text))
		if i < len(placeholders) {
			body.WriteString(spanRegexPattern(placeholders[i]))
		}
	}
	body.WriteByte('$')
	return body.String(), true
}

// spanRegexPattern returns the regex source for one template-literal placeholder span.
//
//mion:kind-subset
func spanRegexPattern(span map[string]any) string {
	kind, _ := schemadoc.SpanKind(span["kind"])
	switch kind {
	case reflection.KindLiteral:
		if lit, ok := span["literal"]; ok {
			return escapeRegex(stringifyLiteral(lit))
		}
		return `[\s\S]*`
	case reflection.KindNumber:
		return `-?(?:\d+\.?\d*|\.\d+)`
	case reflection.KindBigInt:
		return `-?\d+`
	case reflection.KindString, reflection.KindAny, reflection.KindUnknown:
		return `[\s\S]*`
	}
	return `[\s\S]*`
}

// stringifyLiteral converts a literal span value to its JS `String(v)` form for the regex literal embed.
func stringifyLiteral(value any) string {
	switch lit := value.(type) {
	case string:
		return lit
	case bool:
		if lit {
			return "true"
		}
		return "false"
	case int:
		return strconv.Itoa(lit)
	case int64:
		return strconv.FormatInt(lit, 10)
	case float64:
		return strconv.FormatFloat(lit, 'g', -1, 64)
	}
	return ""
}

// escapeRegex escapes regex metacharacters in a literal substring.
func escapeRegex(s string) string {
	if at, escape := jsquote.HalfCharacter(s); at >= 0 {
		return escapeRegex(s[:at]) + escape + escapeRegex(s[at+3:])
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case '.', '*', '+', '?', '^', '$', '{', '}', '(', ')', '|',
			'[', ']', '\\', '/':
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func emitObjectValidate(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	// A callable interface is function-like, which DataOnly strips at every position, the root included.
	if objectCallSignatureChild(rt, ctx) != nil {
		return RTCode{Type: CodeNS}
	}
	parts := []RTCode{expr("typeof ", v, "==='object'&&", v, "!==null")}
	allOptional := true
	hasContributingChild := false
	// Set when a REQUIRED, CONTRIBUTING property has a name no array can supply; see objectNeedsBrandGuard.
	hasArrayProofRequiredProp := false
	hasIndexSig := false
	var indexSigs []*reflection.RunType
	for _, child := range rt.Children {
		resolved := ctx.ResolveRef(child)
		if resolved == nil {
			continue
		}
		if resolved.IsStatic {
			// Static members don't appear on instances.
			ctx.EmitDiagnosticSlot(SlotStaticDropped, memberLabel(resolved))
			continue
		}
		if resolved.Kind == reflection.KindIndexSignature {
			hasIndexSig = true
			indexSigs = append(indexSigs, resolved)
			continue
		}
		if isMethodMember(resolved.Kind) {
			ctx.EmitDiagnosticSlot(SlotMethodDropped, memberLabel(resolved))
			continue
		}
		childRT := ctx.CompileChild(child, CodeE)
		if childRT.Type == CodeNS {
			// The walker already latched IsUnsupported, so the siblings' compiles would be unused work.
			return RTCode{Type: CodeNS}
		}
		if childRT.IsEmpty() {
			continue
		}
		hasContributingChild = true
		if !memberIsOptional(resolved) {
			allOptional = false
			if !arrayCarriesName(resolved.Name) {
				hasArrayProofRequiredProp = true
			}
		}
		parts = append(parts, childRT)
	}
	if len(indexSigs) > 0 {
		idxRT := emitIndexSignaturesValidate(rt, indexSigs, ctx, v)
		if idxRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		if !idxRT.IsEmpty() {
			hasContributingChild = true
			allOptional = false
			parts = append(parts, ctx.AsExpression(idxRT))
		}
	}
	// A shape with nothing required (all-optional, empty, index-signature-only) also accepts arrays, Date, Map and Set:
	// a for-in over a Map / Set / Date / empty array finds no own string key, so an index signature checks nothing.
	// In a union a Map would then match an earlier `Record` candidate and be encoded as `{}`.
	if objectNeedsBrandGuard(hasContributingChild, allOptional, hasIndexSig, hasArrayProofRequiredProp) {
		guard := expr(codenode.Group("!Array.isArray(", v, ")&&Object.prototype.toString.call(", v, ")==='[object Object]'"))
		// Insert AFTER the typeof guard so null / non-objects still short-circuit first.
		parts = append(parts[:1], append([]RTCode{guard}, parts[1:]...)...)
	}
	// emitObjectValidationErrors makes the same emitsUnknownKeyCheck call, so the validator and its error twin agree.
	// LAST on purpose: the O(1) key count is only sound once every property check above it has passed.
	if emitsUnknownKeyCheck(rt, ctx, nil) {
		parts = append(parts, RTCode{Node: strictObjectKeyAssertion(rt, ctx), Type: CodeE})
	}
	// emitUnionValidate's shared guard covers parts[0]; the brand guard and property checks stay as the arm's own.
	// len(parts) > 1 is defensive against emitting "()".
	if len(parts) > 1 && ctx.ParentIsUnion() {
		return andChain(parts[1:])
	}
	return andChain(parts)
}

func andChain(parts []RTCode) RTCode {
	checks := make([]*codenode.Node, len(parts))
	for i, part := range parts {
		checks[i] = part.Node
	}
	return expr(codenode.Group(allOf(checks...)))
}

// memberIsOptional answers the `areAllChildrenOptional` question for a child of an object literal / class.
// An IndexSignature counts as NON-optional: it validates values on every own key, so a wrong input already fails there.
//
//mion:every-kind TestKindHelpers_EveryKindHasARow
func memberIsOptional(rt *reflection.RunType) bool {
	if rt == nil {
		return false
	}
	switch rt.Kind {
	case reflection.KindIndexSignature:
		return false
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol,
		reflection.KindBigInt, reflection.KindNull, reflection.KindUndefined, reflection.KindRegexp,
		reflection.KindLiteral, reflection.KindTemplateLiteral, reflection.KindProperty, reflection.KindMethod,
		reflection.KindFunction, reflection.KindParameter, reflection.KindPromise, reflection.KindClass,
		reflection.KindTypeParameter, reflection.KindEnum, reflection.KindUnion, reflection.KindIntersection,
		reflection.KindArray, reflection.KindTuple, reflection.KindTupleMember, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindObjectLiteral, reflection.KindPropertySignature,
		reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature, reflection.KindRef:
		return rt.Optional
	}
	panic("unreachable")
}

func emitPropertyValidate(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeE}
	}
	resolved := ctx.ResolveRef(rt.Child)
	if resolved == nil {
		return RTCode{Type: CodeE}
	}
	if strippedPropertyDrop(resolved, rt.Name, ctx) {
		// Directly DataOnly-stripped value — drop the slot from the AND chain, matching `DataOnly<{a: symbol}>` = `{}`.
		return RTCode{Type: CodeE}
	}
	accessor := v.Member(rt.Name, rt.IsSafeName)
	ctx.SetChildAccessor(accessor)
	childRT := ctx.sharedCheck(rt)
	ctx.SetChildAccessor(nil)
	if childRT.Type == CodeNS {
		// Not directly stripped (caught above): a value DataOnly keeps as unrepresentable (symbol[]) fails the object.
		return RTCode{Type: CodeNS}
	}
	// A REQUIRED `unknown` / `any` member still imposes PRESENCE: `{}` is not assignable to `{foo: unknown}`.
	// Dropping it would break looseCheckGate's "one required prop already enforces presence" shortcut.
	if childRT.IsEmpty() || isNoopForValidate(rt.Child, ctx) {
		if rt.Optional {
			return RTCode{Type: CodeE}
		}
		return expr(codenode.Group(namedPropertyInTest(rt.Name, v)))
	}
	if rt.Optional {
		// The `!` on an element is the own-key-test-on-element workaround.
		return expr(codenode.Group(propertyAbsenceTest(rt, ctx.depValExpr(v), accessor), "||", childRT.Node))
	}
	return childRT
}

func emitIndexSignatureValidate(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	return emitIndexSignaturesValidate(nil, []*reflection.RunType{rt}, ctx, v)
}

// emitIndexSignaturesValidate emits one narrowest-first loop; single catch-all records stay flat.
func emitIndexSignaturesValidate(parent *reflection.RunType, sigs []*reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	var live []*reflection.RunType
	for _, sig := range sigs {
		if sig == nil || sig.Child == nil || symbolKeyedIndexSignatureDrop(sig, ctx) {
			continue
		}
		resolved := ctx.ResolveRef(sig.Child)
		if resolved == nil || indexSignatureValueDrop(sig, resolved, ctx) {
			continue
		}
		live = append(live, sig)
	}
	ordered := orderIndexSignatures(live, ctx)
	if len(ordered) == 0 {
		return RTCode{Type: CodeE}
	}
	type validateArm struct {
		guard *codenode.Node
		code  RTCode
	}
	key := ctx.key("k", v)
	arms := make([]validateArm, 0, len(ordered))
	for _, sig := range ordered {
		guard := indexSignatureKeyGuard(sig, ctx, key)
		ctx.SetChildAccessor(v.Index(key))
		childRT := ctx.CompileChild(sig.Child, CodeE)
		ctx.SetChildAccessor(nil)
		if childRT.Type == CodeNS {
			return RTCode{Type: CodeNS}
		}
		arms = append(arms, validateArm{guard: guard, code: childRT})
	}
	if len(arms) == 1 && arms[0].guard == nil && arms[0].code.IsEmpty() {
		return RTCode{Type: CodeE}
	}
	if parent != nil {
		publishSiblingNamedKeysForIndexSig(parent, ordered[0], ctx)
		publishSiblingPatternsForIndexSig(parent, ordered[0], ctx)
	}
	var body codeBuilder
	body.add("for(const ", key, " in ", v, "){if(", unsafeKeyCheck(key), ")return false;")
	if skip := siblingNamedSkipCode(ordered[0], ctx, key); skip != nil {
		body.node(skip)
	}
	if skip := siblingPatternSkipCode(ordered[0], ctx, key); skip != nil {
		body.node(skip)
	}
	hasCatchAll := false
	for i, arm := range arms {
		if arm.guard != nil {
			if i > 0 {
				body.text("else ")
			}
			body.ifNode(arm.guard)
			body.text("{")
			body.node(refuseUnless(arm.code))
			body.text("}")
			continue
		}
		hasCatchAll = true
		if refuse := refuseUnless(arm.code); refuse != nil && i > 0 {
			body.add("else{", refuse, "}")
		} else {
			body.node(refuse)
		}
		break
	}
	if !hasCatchAll {
		body.text("else return false;")
	}
	body.text("}return true")
	return body.done(CodeRB)
}

// refuseUnless is nil for a check that always holds.
func refuseUnless(check RTCode) *codenode.Node {
	if check.IsEmpty() || check.Node.Value() == codenode.ValueTrue {
		return nil
	}
	return codenode.Code("if(", codenode.Not(check.Node), ")return false;")
}

// EmitDependencyCall drops the `.fn` indirection on a self-recursive call.
func (ValidateEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) *codenode.Node {
	return ctx.emitDepCall(childID, ctx.depValExpr(ctx.Accessor()))
}

// emitLiteral reads rt.Literal as pkg/cachegen/runtype/serialize.go encodes it: Flags=["bigint"] with a decimal string,
// Flags=["symbol"] with {"symbol": name}, or a plain bool / int64 / float64 / string.
func emitLiteral(rt *reflection.RunType, v *codenode.Accessor) RTCode {
	if hasFlag(rt.Flags, "symbol") {
		// A unique symbol is still a symbol, which DataOnly strips.
		return RTCode{Type: CodeNS}
	}
	return expr(v, "==="+literalText(rt))
}

// literalText is the JS literal of any literal type but a unique symbol.
func literalText(rt *reflection.RunType) string {
	if hasFlag(rt.Flags, "bigint") {
		decimal, ok := rt.Literal.(string)
		if !ok {
			panic(fmt.Sprintf("typefns: bigint literal expected decimal string, got %T", rt.Literal))
		}
		if !IsDecimalInteger(decimal) {
			// The one type-derived value emitted unquoted: never trust its shape.
			panic(fmt.Sprintf("typefns: bigint literal %q is not a decimal integer", decimal))
		}
		return decimal + "n"
	}
	literal, err := jsLiteralFromAny(rt.Literal)
	if err != nil {
		panic(fmt.Sprintf("typefns: literal emit: %v", err))
	}
	return literal
}

// enumCheck is `v === a || v === b`.
func enumCheck(rt *reflection.RunType, v *codenode.Accessor) *codenode.Node {
	checks := codenode.List{Separator: "||"}
	for _, item := range rt.Values {
		lit, err := jsLiteralFromAny(item)
		if err != nil {
			panic(fmt.Sprintf("typefns: enum check: %v", err))
		}
		checks.Add(v, "==="+lit)
	}
	return checks.Done()
}

// jsLiteralFromAny renders a primitive literal. BigInt and symbol literals have their own paths in emitLiteral because their
// Go encoding carries extra envelope data. Used by both KindLiteral and KindEnum.
func jsLiteralFromAny(value any) (string, error) {
	switch lit := value.(type) {
	case nil:
		return "null", nil
	case bool:
		if lit {
			return "true", nil
		}
		return "false", nil
	case int:
		return fmt.Sprintf("%d", lit), nil
	case int64:
		return fmt.Sprintf("%d", lit), nil
	case float64:
		if math.IsInf(lit, 0) {
			// Go prints `+Inf`, a name JavaScript does not know.
			text, _ := schemadoc.FormatNumberLiteral(lit)
			return text, nil
		}
		// Go's %v drops the ".0" suffix on whole-number floats, matching the JSON Number → JS Number round-trip.
		return fmt.Sprintf("%v", lit), nil
	case string:
		return quoteJS(lit), nil
	}
	return "", fmt.Errorf("jsLiteralFromAny: unsupported value type %T", value)
}

// Finalize's isNoop lets the renderer skip the factory; consumers then default to `() => true`.
func (ValidateEmitter) Finalize(root codenode.Value, _ *codenode.Accessor) (*codenode.Node, bool) {
	switch root {
	case codenode.ValueEmpty, codenode.ValueReturnsTrue:
		return codenode.Return(codenode.True(), nil), true
	}
	return nil, false
}

// objectNeedsBrandGuard decides whether an object must carry the `(!Array.isArray(v) && toString.call(v) === '[object Object]')`
// guard, and is shared by emitObjectValidate and emitObjectValidationErrors so the two cannot answer differently (fuzz oracle O4).
// The guard is not free, so it is emitted only where nothing else does its job: a REQUIRED property normally excludes an array
// and a Date long before a brand check would run, while an all-optional / index-signature / childless shape has no such property.
// But a required property only helps when an array cannot supply its NAME: `[1, 2]` satisfies `{length: number}` and `['x']`
// satisfies `{0: string}`. hasArrayProofRequiredProp is what closes that hole.
func objectNeedsBrandGuard(hasContributingChild, allOptional, hasIndexSig, hasArrayProofRequiredProp bool) bool {
	if !hasContributingChild || allOptional || hasIndexSig {
		return true
	}
	return !hasArrayProofRequiredProp
}

// arrayCarriesName reports whether an ARRAY has a property of this name (`length` plus every numeric index), so a required
// property of that name cannot be relied on to exclude one.
// Deliberately blind to the declared TYPE: `{length: string}` is already excluded by its own check, and the rule stays true
// if the type ever widens.
func arrayCarriesName(name string) bool {
	if name == "length" {
		return true
	}
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		if name[i] < '0' || name[i] > '9' {
			return false
		}
	}
	return true
}
