package typefunctions

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

type parseStrategy int

const (
	parseStrategyClone parseStrategy = iota
	parseStrategyMutate
	parseStrategyCompact
)

// ParseEmitter emits fused wire decode, rewrite and validate bodies across clone, mutate, and compact strategies.
// baseOnly is a union group's base parse: no post-constraints, constrained children parsed inline (emitParseBase).
// keyCheck makes the checkUnknowns / checkUnionUnknowns families (families.go).
type ParseEmitter struct {
	strategy parseStrategy
	baseOnly bool
	keyCheck keyCheckMode // read only by FamilyOptions, as ValidateEmitter's
}

func (ParseEmitter) Args() []ArgSpec {
	return []ArgSpec{{Name: "v", Default: ""}}
}

// Supports lets unsupported kinds reach EmitVisitor's CodeNS so they compile to alwaysThrow.
func (ParseEmitter) Supports(rt *reflection.RunType) bool {
	return rt != nil
}

func (ParseEmitter) IsRTInlined(ctx *InlineContext) bool {
	return DefaultIsRTInlined(ctx)
}

func (ParseEmitter) IsNoopType(rt *reflection.RunType, ctx *EmitContext) bool {
	return isNoopForParse(rt, ctx)
}

func (ParseEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) *codenode.Node {
	if ctx.TypedInput() {
		return ctx.emitDepCall(childID, ctx.Accessor())
	}
	return ctx.emitDepAssign(childID)
}

func (ParseEmitter) EmitCircularGuard(ctx *EmitContext, findCycle, skeleton *codenode.Node) *codenode.Node {
	return throwOnCycle(ctx.Accessor(), ctx.utl(), findCycle, skeleton)
}

func (ParseEmitter) Finalize(root codenode.Value, input *codenode.Accessor) (*codenode.Node, bool) {
	return returnsInputNoop(root, input)
}

func (ParseEmitter) ReturnName() string { return "v" }

// childCompiler compiles a child: through the walker, or inline through the base walk when baseOnly.
func (emitter ParseEmitter) childCompiler() parseChildCompiler {
	if emitter.baseOnly {
		return compileParseBaseChild(emitter.strategy)
	}
	return compileParseChild
}

// EmitConstraints appends the node's format, contains, patternProperties and propertyNames checks to base.
func (emitter ParseEmitter) EmitConstraints(rt *reflection.RunType, ctx *EmitContext, base RTCode) RTCode {
	if rt == nil {
		return base
	}
	role := validatorRoleOf(rt, ctx, emitter.strategy)
	if role == validatorReplacesParse {
		return base
	}
	code := applyParsePostConstraints(rt, ctx, base)
	if role == validatorAfterParse && code.Type == CodeS {
		return joinedCodes([]RTCode{fullStopCode(code), statements(throwUnlessValidated(rt, ctx, ctx.Accessor()))}, "")
	}
	return code
}

// validatorRole says what the user's `overrideValidate` does when a type is parsed.
type validatorRole int

const (
	validatorNone validatorRole = iota
	// validatorReplacesParse: the value is decoded and rewritten, then the user's function alone checks it.
	validatorReplacesParse
	// validatorAfterParse: a part has an `overrideParse`, which only the generated parse runs, so the check comes after it.
	validatorAfterParse
)

func validatorRoleOf(rt *reflection.RunType, ctx *EmitContext, strategy parseStrategy) validatorRole {
	overridden := rt.Overrides["validate"] != "" || strategy == parseStrategyCompact && hasValidatedCompactMember(rt, ctx)
	if !overridden || rt.Overrides["parseClone"] != "" || rt.Kind == reflection.KindNever || reflection.NonDataOf(rt, ctx.ResolveRef) != reflection.Data {
		return validatorNone
	}
	if reachesNode(rt, ctx.walker.RefTable, func(node *reflection.RunType) bool { return node.Overrides["parseClone"] != "" }) {
		return validatorAfterParse
	}
	return validatorReplacesParse
}

// hasValidatedCompactMember: compact merges the object members of a union, so one of them cannot be decoded alone.
func hasValidatedCompactMember(rt *reflection.RunType, ctx *EmitContext) bool {
	if rt.Kind != reflection.KindUnion {
		return false
	}
	return slices.ContainsFunc(wireUnionOf(rt, ctx, wireCompact).ObjectMembers, func(member FlatObject) bool {
		return member.Resolved.Overrides["validate"] != ""
	})
}

// parsedByUser: the user's function, not the generated checks, decides what a value of rt is.
func parsedByUser(rt *reflection.RunType, ctx *EmitContext) bool {
	return rt != nil && (overrideHashForTag(rt, parseFamilyTag(ctx)) != "" || rt.Overrides["validate"] != "")
}

// emitDecodeThenValidate is decode, rewrite, then the user's check.
func emitDecodeThenValidate(rt *reflection.RunType, ctx *EmitContext, strategy parseStrategy) RTCode {
	v := ctx.Accessor()
	restore, isNoop := "restoreFromJsonClone", isNoopForRestoreJsonSafe
	switch strategy {
	case parseStrategyMutate:
		restore, isNoop = "restoreFromJsonMutate", isNoopForRestoreJson
	case parseStrategyCompact:
		restore, isNoop = "compactFromJson", isNoopForCompactFromJson
	}
	decodes, rewrites := !isNoop(rt, ctx), !isNoopForFormatTransform(rt, ctx)
	var body codenode.Builder
	// An error names the JSON kind, so it reads the value as it came.
	received := v
	if decodes {
		received = ctx.element("w", v)
		body.Add("const ", received, "=", v, ";")
	}
	// The decode shares lists with its input and the rewrite writes into them, so the caller's value is copied first.
	if strategy != parseStrategyMutate && canMutateInPlace(rt) {
		body.Add(v, "=", ctx.UsePureFn(purefnids.CopyJson), "(", v, ");")
	}
	if decodes {
		decode := codenode.Code(v, "=", keyFunction(restore, rt, ctx), ".fn(", v, ")")
		switch {
		case ctx.Profile().TypedDecodeDelegates():
			body.Node(wrapDepCallPath(ctx, decode, false).Node)
		case strategy == parseStrategyMutate:
			// The mutate decode reads the shape unchecked, so a wrong one is a TypeError there.
			errVar := ctx.NextLocalVar("de")
			body.Add("try{", decode, "}catch("+errVar+"){if(!("+errVar+" instanceof TypeError))throw "+errVar+";",
				throwInvalidAt(ctx, validatedKindWord(rt), received), "}")
		default:
			body.Add(decode, ";")
		}
	}
	if rewrites {
		body.Add(v, "=", keyFunction("formatTransform", rt, ctx), ".fn(", v, ");")
	}
	body.Node(throwUnlessValidated(rt, ctx, received))
	return statements(body.Done())
}

func throwUnlessValidated(rt *reflection.RunType, ctx *EmitContext, received *codenode.Accessor) *codenode.Node {
	operation := "validate"
	if rt.Overrides["validate"] == "" && ctx.ChecksUnionMemberKeys() {
		operation = "validateUnionKeys"
	}
	v := ctx.Accessor()
	return codenode.Code("if(!", keyFunction(operation, rt, ctx), ".fn(", v, "))", throwInvalidAt(ctx, validatedKindWord(rt), received))
}

func validatedKindWord(rt *reflection.RunType) string {
	if rt.FormatAnnotation != nil {
		return rt.FormatAnnotation.Name
	}
	if rt.Kind == reflection.KindObjectLiteral || rt.Kind == reflection.KindClass {
		return "object"
	}
	unnamed := *rt
	unnamed.TypeName = ""
	return rtTypeName(&unnamed)
}

func parseFormatCheck(rt *reflection.RunType, ctx *EmitContext, target *codenode.Accessor) *codenode.Node {
	if rt.FormatAnnotation == nil {
		return nil
	}
	emitter, ok := formats.LookupForRunType(rt)
	if !ok {
		return nil
	}
	return ctx.formatValidateCheck(rt, emitter, target)
}

// rewritesValue: rt's own format or the user's function gives its value another form.
func rewritesValue(rt *reflection.RunType, ctx *EmitContext) bool {
	return overrideHashForTag(rt, "fmt") != "" || textRewrite(rt, ctx, codenode.Argument("v")) != nil
}

func textRewrite(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	if rt.Kind != reflection.KindString && rt.Kind != reflection.KindTemplateLiteral {
		return nil
	}
	return formatTransformExpr(rt, v.As(ctx.walker.ts().only(typeString), codenode.InParens), ctx)
}

// rewrittenValue is v in the form rt's own format or the user's function gives it, nil when neither does.
func rewrittenValue(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	if overrideHashForTag(rt, "fmt") != "" {
		return codenode.Atom(keyFunction("formatTransform", rt, ctx), ".fn(", v, ")")
	}
	return textRewrite(rt, ctx, v)
}

func assignRewritten(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	if rewritten := rewrittenValue(rt, ctx, v); rewritten != nil {
		return codenode.Code(v, "=", rewritten.Ungrouped(), ";")
	}
	return nil
}

func resolveParseContainsChild(ctx *EmitContext, containsCheck *reflection.ContainsCheck) *reflection.RunType {
	resolved := ctx.ResolveRef(containsCheck.Child)
	if resolved == nil {
		panic("parse: unresolvable contains child — dropping it would silently weaken validation")
	}
	return resolved
}

func resolveParsePropNamesChild(ctx *EmitContext, propNames *reflection.RunType) *reflection.RunType {
	resolved := ctx.ResolveRef(propNames)
	if resolved == nil {
		panic("parse: unresolvable propertyNames child — dropping it would silently weaken validation")
	}
	return resolved
}

// applyParsePostConstraints glues each check after a full stop; a base with no check comes back as is.
func applyParsePostConstraints(rt *reflection.RunType, ctx *EmitContext, base RTCode) RTCode {
	reportInvalidParams(rt, ctx)
	if base.Type != CodeS {
		return base
	}
	code := base
	after := func(check RTCode) { code = joinedCodes([]RTCode{fullStopCode(code), check}, "") }
	if refuse := refuseNeverMember(rt, ctx, ctx.Accessor()); refuse != nil {
		code = statements(refuse, code.Node)
	}
	// A template is rewritten before its regex (emitTemplateLiteralParse).
	if rt.Kind != reflection.KindTemplateLiteral {
		if rewrite := assignRewritten(rt, ctx, ctx.Accessor()); rewrite != nil {
			after(statements(rewrite))
		}
	}
	if check := parseFormatCheck(rt, ctx, ctx.Accessor()); check != nil {
		after(statements("if(", codenode.Not(check), ")", throwInvalidAt(ctx, rt.FormatAnnotation.Name, ctx.Accessor())))
	}
	for _, containsCheck := range rt.Contains {
		if check := emitParseContainsCheck(ctx, rt, containsCheck); !check.IsEmpty() {
			after(check)
		}
	}
	for _, patternProp := range rt.PatternProps {
		if check := emitParsePatternPropCheck(ctx, rt, patternProp); !check.IsEmpty() {
			after(check)
		}
	}
	for _, propNames := range rt.PropNames {
		if check := emitParsePropNamesCheck(ctx, rt, propNames); !check.IsEmpty() {
			after(check)
		}
	}
	return code
}

// checkedMatch says which values a contains, patternProperties or propertyNames child accepts.
type checkedMatch int

const (
	matchTested checkedMatch = iota
	matchesAll
	// matchesNone: the child is no data, or an enum with no member.
	matchesNone
)

func checkedMatchOf(ctx *EmitContext, resolved *reflection.RunType) checkedMatch {
	switch {
	case isNoopForValidate(resolved, ctx):
		return matchesAll
	case !(ValidateEmitter{}).Supports(resolved) || isStrippedUnionMember(resolved, ctx) || resolved.Kind == reflection.KindEnum && len(resolved.Values) == 0:
		return matchesNone
	}
	return matchTested
}

// parseValidateMatchExpr is the test of a matchTested child.
func parseValidateMatchExpr(ctx *EmitContext, resolved *reflection.RunType, item *codenode.Accessor) *codenode.Node {
	if inlined := tryInlineLeafValidateCheck(resolved, ctx, item); inlined != nil {
		return inlined
	}
	lookup := ctx.registerRTLookup(ctx.CrossFamilyVariantHash("validate") + "_" + resolved.ID)
	return codenode.Group(lookup, "?.fn(", item, ")??true")
}

func emitParseContainsCheck(ctx *EmitContext, rt *reflection.RunType, containsCheck *reflection.ContainsCheck) RTCode {
	resolved := resolveParseContainsChild(ctx, containsCheck)
	boundsFail := func(count *codenode.Node) *codenode.Node {
		var fail codenode.Builder
		fail.Add("if(", count, "<"+formats.FormatNumber(containsCheck.Min))
		if containsCheck.Max >= 0 {
			fail.Add("||", count, ">"+formats.FormatNumber(containsCheck.Max))
		}
		fail.Add(")", throwInvalidAt(ctx, containsExpected(rt), ctx.Accessor()))
		return fail.Done()
	}
	switch checkedMatchOf(ctx, resolved) {
	case matchesAll:
		return statements(boundsFail(containsCount(rt, ctx.Accessor())))
	case matchesNone:
		if noneFits(containsCheck) {
			return RTCode{Type: CodeS}
		}
		return statements(boundsFail(textNode("0")))
	}
	loop := containsLoop(ctx, rt, ctx.Accessor())
	matchExpr := parseValidateMatchExpr(ctx, resolved, loop.item)
	nVar := ctx.NextLocalVar("cn")
	return statements("let "+nVar+"=0;", loop.head(matchExpr), "{if(", matchExpr.Ungrouped(), ")"+nVar+"++}", boundsFail(textNode(nVar)))
}

func emitParsePatternPropCheck(ctx *EmitContext, rt *reflection.RunType, patternProp *reflection.PatternPropCheck) RTCode {
	resolved := ctx.ResolveRef(patternProp.Value)
	if resolved == nil {
		panic("parse: unresolvable patternProperties value child — dropping it would silently weaken validation")
	}
	match := checkedMatchOf(ctx, resolved)
	if match == matchesAll {
		return RTCode{Type: CodeS}
	}
	keyRegex := ctx.hoistRegex(patternProp.Source)
	v := ctx.Accessor()
	key := ctx.key("pk", v)
	var sweep codeBuilder
	sweep.add("for(const ", key, " in ", v, ")", skipUnset(rt, ctx, key, v), "{if(", keyRegex, ".test(", key, ")")
	if match == matchTested {
		sweep.add("&&", codenode.Not(parseValidateMatchExpr(ctx, resolved, v.Index(key))))
	}
	sweep.add(")", throwInvalidAt(ctx, "object", v.Index(key)), "}")
	return sweep.done(CodeS)
}

func emitParsePropNamesCheck(ctx *EmitContext, rt, propNames *reflection.RunType) RTCode {
	resolved := resolveParsePropNamesChild(ctx, propNames)
	match := checkedMatchOf(ctx, resolved)
	if match == matchesAll {
		return RTCode{Type: CodeS}
	}
	v := ctx.Accessor()
	key := ctx.key("pk", v)
	throwBadKey, skip := throwBadKeyAt(ctx, resolved, v.Index(key)), skipUnset(rt, ctx, key, v)
	if match == matchesNone {
		return statements("for(const ", key, " in ", v, ")", skip, "{", throwBadKey, "}")
	}
	return statements("for(const ", key, " in ", v, ")", skip, "{if(", codenode.Not(parseValidateMatchExpr(ctx, resolved, key)), ")", throwBadKey, "}")
}

// throwBadKeyAt reports a key refused by propertyNames at that key: the key is always a string, never its value.
func throwBadKeyAt(ctx *EmitContext, keyType *reflection.RunType, at *codenode.Accessor) *codenode.Node {
	expected := "string"
	if keyType.FormatAnnotation != nil {
		expected = keyType.FormatAnnotation.Name
	}
	return codenode.Code("throw ", ctx.utl(), ".invalid("+jsquote.Single(expected)+",", codenode.Path(at), ",'string');")
}

func throwUnlessType(ctx *EmitContext, typeName string, v *codenode.Accessor) *codenode.Node {
	return codenode.Code("if(typeof ", v, "!=='"+typeName+"')", throwInvalidAt(ctx, typeName, v))
}

// throwUnlessUndefined also accepts otherForm, given as the `&&` tests that exclude it.
func throwUnlessUndefined(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, otherForm *codenode.Node) *codenode.Node {
	expected := "undefined"
	if rt.Kind == reflection.KindVoid {
		expected = "void"
	}
	return codenode.Code("if(", v, "!==undefined", otherForm, ")", throwInvalidAt(ctx, expected, v))
}

// wireUndefined is what the encoder writes for `undefined`: nothing in a keyed object, `[null]` at the root, else `null`.
func wireUndefined(ctx *EmitContext, v *codenode.Accessor, strategy parseStrategy) *codenode.Node {
	parent := ctx.parentFrame()
	switch {
	case parent == nil:
		// Cast: the root's typed wire is `null`, so past `!==null` TypeScript reads `never`.
		list := v.As(ctx.walker.ts().only(typeUnknownList), codenode.ThroughUnknown|codenode.InParens)
		return codenode.Code("&&", v, "!==null&&!(", isArray(v), "&&", list, ".length===1&&", list.At(0), "===null)")
	case holdsKeyedUndefined(parent, ctx, strategy):
		return nil
	}
	return codenode.Code("&&", v, "!==null")
}

func holdsKeyedUndefined(parent *reflection.RunType, ctx *EmitContext, strategy parseStrategy) bool {
	isObject := parent.Kind == reflection.KindObjectLiteral || parent.Kind == reflection.KindClass && parent.SubKind == reflection.SubKindNone
	return isObject && (strategy != parseStrategyCompact || wireCompactKeyed(parent, ctx))
}

// throwUnlessKind is throwUnlessType, nil when v's kind is known; never for a constructor's argument.
func throwUnlessKind(ctx *EmitContext, typeName string, kind jsonKinds, v *codenode.Accessor) *codenode.Node {
	if ctx.isProven(v, kind) {
		return nil
	}
	return throwUnlessType(ctx, typeName, v)
}

func throwUnlessArray(ctx *EmitContext, expected string, v *codenode.Accessor) *codenode.Node {
	if ctx.isProven(v, jsonArray) {
		return nil
	}
	return codenode.Code("if(!", isArray(v), ")", throwInvalidAt(ctx, expected, v))
}

//mion:visitor TestFamilyEmitters_EveryKindHasARow
func (emitter ParseEmitter) EmitVisitor(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Type: CodeNS}
	}
	if validatorRoleOf(rt, ctx, emitter.strategy) == validatorReplacesParse {
		return emitDecodeThenValidate(rt, ctx, emitter.strategy)
	}
	v := ctx.Accessor()
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown:
		return RTCode{Type: CodeS}

	case reflection.KindString:
		return statements(throwUnlessKind(ctx, "string", jsonString, v))

	case reflection.KindBoolean:
		return statements(throwUnlessKind(ctx, "boolean", jsonBoolean, v))

	case reflection.KindNull:
		return statements("if(", v, "!==null)", throwInvalidAt(ctx, "null", v))

	case reflection.KindUndefined, reflection.KindVoid:
		return statements(throwUnlessUndefined(rt, ctx, v, wireUndefined(ctx, v, emitter.strategy)), v, "=undefined;")

	case reflection.KindNumber:
		return emitNumberParse(ctx, v)

	case reflection.KindBigInt:
		return emitBigIntParse(ctx, v)

	case reflection.KindObjectLiteral:
		return emitObjectParse(rt, ctx, v, emitter.strategy, emitter.childCompiler())

	case reflection.KindProperty, reflection.KindPropertySignature, reflection.KindIndexSignature:
		// Consumed inline by emitObjectParse.
		return RTCode{Type: CodeS}

	case reflection.KindClass:
		return emitClassParse(rt, ctx, v, emitter.strategy, emitter.childCompiler())

	case reflection.KindLiteral:
		return emitLiteralParse(rt, ctx, v)

	case reflection.KindEnum:
		return emitEnumParse(ctx, rt, v)

	case reflection.KindTemplateLiteral:
		return emitTemplateLiteralParse(rt, ctx, v)

	case reflection.KindArray:
		return emitArrayParse(rt, ctx, v, emitter.strategy, emitter.childCompiler())

	case reflection.KindTuple:
		return emitTupleParse(rt, ctx, v, emitter.strategy, emitter.childCompiler())

	case reflection.KindTupleMember:
		// Consumed inline by emitTupleParse.
		return RTCode{Type: CodeS}

	case reflection.KindObject:
		return statements("if(!", objectGuard(v, nil), ")", throwInvalidAt(ctx, "object", v))

	case reflection.KindIntersection:
		// Intersections are resolved at the checker layer; defensive noop matches restore/validate.
		return RTCode{Type: CodeS}

	case reflection.KindUnion:
		return emitUnionParse(rt, ctx, v, emitter.strategy)

	case reflection.KindNever:
		if ctx.IsRoot() {
			return RTCode{Type: CodeNS}
		}
		return statements(throwInvalidAt(ctx, "never", v))

	case reflection.KindSymbol, reflection.KindRegexp, reflection.KindMethod,
		reflection.KindFunction, reflection.KindParameter, reflection.KindPromise, reflection.KindTypeParameter,
		reflection.KindEnumMember, reflection.KindRest, reflection.KindMethodSignature, reflection.KindInfer,
		reflection.KindCallSignature, reflection.KindRef:
		return RTCode{Type: CodeNS}
	}
	panic("unreachable")
}

func emitNumberParse(ctx *EmitContext, v *codenode.Accessor) RTCode {
	switch ctx.NumberMode() {
	case constants.NumberModeTypeof:
		// typeof accepts NaN and ±Infinity.
		return statements(throwUnlessKind(ctx, "number", jsonNumber, v))
	case constants.NumberModeNotNaN:
		return statements(throwUnlessKind(ctx, "number", jsonNumber, v), "if(Number.isNaN(", v, "))", throwInvalidAt(ctx, "number", v))
	}
	// isFinite is false for every non-number, and the error is the same.
	return statements("if(!Number.isFinite(", v, "))", throwInvalidAt(ctx, "number", v))
}

func emitBigIntParse(ctx *EmitContext, v *codenode.Accessor) RTCode {
	return statements(throwUnlessType(ctx, "string", v), "if(!", bigintWireRegex(ctx), ".test(", v, "))", throwInvalidAt(ctx, "bigint", v),
		v, "=BigInt(", v, ");")
}

func emitClassParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, strategy parseStrategy, compileChild parseChildCompiler) RTCode {
	if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
		return statements(throwUnlessType(ctx, "string", v), v, "="+info.Builtin+".from(", v, ");")
	}
	switch rt.SubKind {
	case reflection.SubKindDate:
		date := ctx.element("d", v)
		return statements(throwUnlessType(ctx, "string", v), "const ", date, "=", dateFromText(ctx, v), ";if(Number.isNaN(", date, ".getTime()))",
			throwInvalidAt(ctx, "date", v), v, "=", date, ";")
	case reflection.SubKindUrl:
		return statements(throwUnlessType(ctx, "string", v), v, "=new URL(", v, ");")
	case reflection.SubKindSet:
		return emitSetParse(rt, ctx, v, compileChild)
	case reflection.SubKindMap:
		return emitMapParse(rt, ctx, v, compileChild)
	case reflection.SubKindNone:
		if handlerOwnsWire(rt, ctx) {
			return statements(v, "=", classDeserializeExpr(rt, expr(v)).Node, ";if(", failsClassValidator(rt, ctx, v), ")", throwInvalidAt(ctx, "object", v))
		}
		return wrapParseWithClassSerializer(rt, ctx, v, emitObjectParse(rt, ctx, v, strategy, compileChild))
	case reflection.SubKindNonSerializable:
		return RTCode{Type: CodeNS}
	default:
		return RTCode{Type: CodeNS}
	}
}

// failsClassValidator tests a value only a custom serializer vouches for with the class's own validator.
func failsClassValidator(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	validateOp := "validate"
	if ctx.ChecksUnknownKeys() {
		validateOp = "validateStrict"
	}
	return codenode.Not(ctx.registerRTLookup(ctx.CrossFamilyVariantHash(validateOp)+"_"+rt.ID), "?.fn(", v, ")??true")
}

// Mirrors classRestoreCode; custom serialize branch also validates.
func wrapParseWithClassSerializer(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, structural RTCode) RTCode {
	if structural.Type == CodeNS {
		return structural
	}
	if _, ok := scriptcClassReg(rt, ctx); ok {
		return scriptcClassRestoreCode(rt, ctx, v, structural)
	}
	className := registryClassName(rt, ctx)
	if className == "" {
		return structural
	}
	failsValidator := failsClassValidator(rt, ctx, v)
	slot, refresh := classSerializerLookup(ctx, rt.ID, className)
	var body codeBuilder
	body.node(refresh)
	body.structuralUnlessSerialize(slot, structural)
	body.ifNode(slot)
	body.text("{")
	body.classRebuild(rt, ctx, slot, v)
	body.text("if(")
	body.node(slot)
	body.add(".serialize&&", failsValidator, ")", throwInvalidAt(ctx, "object", v), "}")
	return body.done(CodeS)
}

func isSyntheticPatternPropSig(sig *reflection.RunType) bool {
	for _, flag := range sig.Flags {
		if strings.HasPrefix(flag, patternKeyFlag) {
			return true
		}
	}
	return false
}

// parseChildCompiler compiles child on a new local, which the caller fills from read.
type parseChildCompiler func(ctx *EmitContext, child *reflection.RunType, prefix string, read *codenode.Accessor) (*codenode.Accessor, RTCode, bool)

func emitObjectParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, strategy parseStrategy, compileChild parseChildCompiler) RTCode {
	if strategy == parseStrategyCompact && !wireCompactKeyed(rt, ctx) {
		return emitCompactObjectParse(rt, ctx, v, compileChild)
	}
	return emitKeyedObjectParse(rt, ctx, v, strategy == parseStrategyMutate, compileChild)
}

func emitCompactObjectParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, compileChild parseChildCompiler) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Type: CodeNS}
	}
	slots := collectCompactDeclaredSlots(rt, ctx)
	result := ctx.element("r", v)
	var body, reqPrologue, optWrites codeBuilder
	body.add("if(!Array.isArray(", v, ")||", v, ".length!=="+strconv.Itoa(len(slots))+")", throwInvalidAt(ctx, "object", v))
	singlePass := canTypeRestoreObject(rt, ctx)
	if !singlePass {
		body.add("const ", result, emptyCopy(ctx), ";")
	}
	var reqEntries []RTCode
	optDst := &body
	if singlePass {
		optDst = &optWrites
	}
	for _, slot := range slots {
		accessor := v.At(slot.place)
		target := result.Member(slot.name, slot.isSafeName)
		item, childRT, ok := compileChild(ctx, slot.childRef, "el", accessor)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if slot.writtenLate() {
			keyword := "let "
			if childRT.IsEmpty() {
				keyword = "const "
			}
			optDst.add(keyword, item, "=", accessor, ";if(", item, "!=="+slot.placeholder+"&&", item, "!==undefined){",
				fullStopCode(childRT).Node, target, "=", brandValue(slot.childRef, expr(item), ctx).Node, "}")
			continue
		}
		read := accessor.Node()
		if slot.optional {
			read = slot.positionalRead(accessor)
		}
		if !singlePass {
			if childRT.IsEmpty() {
				body.add(target, "=", read.Ungrouped(), ";")
			} else {
				body.add(slot.letRead(item, read, childRT), target, "=", item, ";")
			}
			continue
		}
		if !childRT.IsEmpty() {
			reqPrologue.node(slot.letRead(item, read, childRT))
			read = item.Node()
		}
		reqEntries = append(reqEntries, objectEntry(slot.name, slot.isSafeName, brandValue(slot.childRef, expr(read), ctx)))
	}
	if singlePass {
		body.add(reqPrologue.done(CodeS).Node, restoredObject(result, reqEntries, rt, ctx, false), optWrites.done(CodeS).Node)
	}
	body.add(v, "=", result, ";")
	return body.done(CodeS)
}

func emitKeyedObjectParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, mutate bool, compileChild parseChildCompiler) RTCode {
	if isCallableValue(rt, ctx) {
		return RTCode{Type: CodeNS}
	}

	reportIndexDrops(rt, ctx)

	signatures := liveIndexSignatures(rt, ctx)
	slots := collectCompactDeclaredSlots(rt, ctx)

	hasRealIndexSig := false
	for _, sig := range signatures {
		if !isSyntheticPatternPropSig(sig) {
			hasRealIndexSig = true
			break
		}
	}
	hasContributingChild := hasRealIndexSig
	allOptional := !hasRealIndexSig
	hasArrayProofRequiredProp := false
	for _, slot := range slots {
		if slot.optional && isNoopForParse(slot.childRef, ctx) {
			continue
		}
		hasContributingChild = true
		if !slot.optional {
			allOptional = false
			if !arrayCarriesName(slot.name) {
				hasArrayProofRequiredProp = true
			}
		}
	}

	result := v
	if !mutate {
		result = ctx.element("r", v)
	}
	var body, reqPrologue, optWrites codeBuilder

	guard := objectUnproven(ctx, v)
	if objectNeedsBrandGuard(hasContributingChild, allOptional, hasRealIndexSig, hasArrayProofRequiredProp) {
		guard = allOf(guard, codenode.Code("Object.prototype.toString.call(", v, ")==='[object Object]'"))
	}
	if guard != nil {
		body.add("if(", codenode.Not(guard), ")", throwInvalidAt(ctx, "object", v))
	}

	singlePass := !mutate && canTypeRestoreObject(rt, ctx)
	if !singlePass {
		if !mutate {
			body.add("const ", result, emptyCopy(ctx), ";")
		}
		if len(signatures) > 0 {
			key := ctx.key("k", v)
			loop, ok := emitIndexSigParseLoop(signatures, ctx, v, result, key, declaredNameSkipCode(collectSiblingNamedKeys(rt, ctx), key), mutate)
			if !ok {
				return RTCode{Type: CodeNS}
			}
			body.code(loop)
		}
	}

	var reqEntries []RTCode
	optDst := &body
	if singlePass {
		optDst = &optWrites
	}
	for _, slot := range slots {
		accessor := v.Member(slot.name, slot.isSafeName)
		target := result.Member(slot.name, slot.isSafeName)
		if tag := ctx.provenTag(v, slot.name, slot.childRef); tag != nil && !slot.optional {
			if singlePass {
				reqEntries = append(reqEntries, objectEntry(slot.name, slot.isSafeName, expr(tag)))
			} else {
				// Kept in mutate: it makes an inherited key its own.
				body.add(target, "=", tag, ";")
			}
			continue
		}
		item, childRT, ok := compileChild(ctx, slot.childRef, "el", accessor)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		if slot.writtenLate() {
			if mutate && childRT.IsEmpty() {
				continue
			}
			optDst.add("if(", namedPropertyPresenceTest(slot.name, v, accessor), "){")
			value := accessor
			if !childRT.IsEmpty() {
				optDst.letChild(item, accessor, childRT)
				value = item
			}
			optDst.add(target, "=", brandValue(slot.childRef, expr(value), ctx).Node, "}")
			continue
		}
		if childRT.IsEmpty() {
			read := ownRead(slot.name, v, accessor)
			switch {
			case singlePass:
				reqEntries = append(reqEntries, objectEntry(slot.name, slot.isSafeName, brandValue(slot.childRef, expr(read), ctx)))
			case mutate:
				body.add("if(", codenode.Not(namedPropertyInTest(slot.name, v)), ")", target, "=undefined;")
			default:
				body.add(target, "=", read.Ungrouped(), ";")
			}
			continue
		}
		read := accessor.Node()
		if slot.restoresName {
			read = ownRead(slot.name, v, accessor)
		}
		if singlePass {
			reqPrologue.node(slot.letRead(item, read, childRT))
			reqEntries = append(reqEntries, objectEntry(slot.name, slot.isSafeName, brandValue(slot.childRef, expr(item), ctx)))
		} else {
			body.add(slot.letRead(item, read, childRT), target, "=", item, ";")
		}
	}

	if singlePass {
		body.add(reqPrologue.done(CodeS).Node, restoredObject(result, reqEntries, rt, ctx, false), optWrites.done(CodeS).Node)
	}

	if emitsUnknownKeyCheck(rt, ctx, nil) {
		body.add("if(", codenode.Not(strictWireKeyAssertion(rt, ctx)), ")", throwInvalidAt(ctx, "never", v))
	}

	if !mutate {
		body.add(v, "=", result, ";")
	}
	return body.done(CodeS)
}

func emitIndexSigParseLoop(signatures []*reflection.RunType, ctx *EmitContext, v, result, key *codenode.Accessor, skip *codenode.Node, mutate bool) (RTCode, bool) {
	accessor, target := v.Index(key), result.Index(key)
	var isIdle func(sig *reflection.RunType) bool
	var copied *codenode.Node
	if mutate {
		isIdle = func(sig *reflection.RunType) bool { return isNoopForParse(sig.Child, ctx) }
	} else {
		copied = codenode.Code(target, "=", accessor, ";")
	}
	arms, ok := compileIndexLoopArms(signatures, ctx, isIdle, func(sig *reflection.RunType) (compiled indexLoopArm, ok bool) {
		compiled = indexLoopArm{guard: indexSignatureKeyGuard(sig, ctx, key), code: copied}
		if isNeverValue(sig.Child, ctx) {
			compiled.code = codenode.Code(throwInvalidAt(ctx, "never", accessor))
			return compiled, true
		}
		local, childRT, ok := compileParseChild(ctx, sig.Child, "el", accessor)
		if !ok || childRT.IsEmpty() {
			return compiled, ok
		}
		var assigned codeBuilder
		assigned.letChild(local, accessor, childRT)
		assigned.add(target, "=", local, ";")
		compiled.code = assigned.nodes.Done()
		return compiled, true
	})
	if !ok {
		return RTCode{}, false
	}
	rest := copied
	switch {
	case arms.catchAll != nil:
		rest = arms.catchAll.code
	case arms.refusesRest:
		rest = arms.throwBadKey(ctx, v, key)
	}

	var body codeBuilder
	body.add("for(const ", key, " in ", v, "){", unsafeKeyThrow(key), skip)
	for i, item := range arms.guarded {
		body.node(guardedArm(item.guard, item.code, rest == nil && i == len(arms.guarded)-1))
	}
	body.add(rest, "}")
	return body.done(CodeS), true
}

// guardedArm keeps a matched key from the code after it; withoutIdleTail trims an idle last arm.
func guardedArm(keyGuard, assigned *codenode.Node, last bool) *codenode.Node {
	switch {
	case assigned == nil:
		return codenode.Code("if(", keyGuard.Ungrouped(), ")continue;")
	case !last:
		return codenode.Code("if(", keyGuard.Ungrouped(), "){", assigned, "continue}")
	}
	return codenode.Code("if(", keyGuard.Ungrouped(), "){", assigned, "}")
}

func compileParseChild(ctx *EmitContext, child *reflection.RunType, prefix string, read *codenode.Accessor) (*codenode.Accessor, RTCode, bool) {
	if child == nil {
		return nil, RTCode{}, true
	}
	local := ctx.element(prefix, read)
	defer ctx.provingCopy(local, read)()
	ctx.SetChildAccessor(local)
	rtCode := ctx.CompileChild(child, CodeS)
	ctx.SetChildAccessor(nil)
	return local, rtCode, rtCode.Type != CodeNS
}

func emitArrayParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, strategy parseStrategy, compileChild parseChildCompiler) RTCode {
	if rt.Child == nil {
		return RTCode{Type: CodeNS}
	}
	mutate := strategy == parseStrategyMutate
	index := ctx.counter("i")
	item, childRT, ok := compileChild(ctx, rt.Child, "el", v.Index(index))
	if !ok {
		return RTCode{Type: CodeNS}
	}
	result := v
	if !mutate {
		result = ctx.element("r", v)
	}
	var write codeBuilder
	if childRT.IsEmpty() {
		if mutate {
			return statements(throwUnlessArray(ctx, "array", v))
		}
		write.add(result.Index(index), "=", v.Index(index), ";")
	} else {
		write.letChild(item, v.Index(index), childRT)
		write.add(result.Index(index), "=", item, ";")
	}
	loop := countLoop(index, lengthOf(v), write.done(CodeS)).Node
	if mutate {
		return statements(throwUnlessArray(ctx, "array", v), loop)
	}
	return statements(throwUnlessArray(ctx, "array", v), "const ", result, codenode.Annotation(ctx.walker.ts().only(typeUnknownList), false), "=", newListLike(ctx, v), ";", loop, v, "=", result, ";")
}

func emitTupleParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, strategy parseStrategy, compileChild parseChildCompiler) RTCode {
	mutate := strategy == parseStrategyMutate
	var body codeBuilder
	body.node(throwUnlessArray(ctx, "array", v))
	if len(rt.Children) == 0 {
		body.add("if(", v, ".length!==0)", throwInvalidAt(ctx, "tuple", v))
		if !mutate {
			body.add(v, "=[];")
		}
		return body.done(CodeS)
	}
	tuple := wireTupleOf(rt, ctx)
	restIndex := tuple.RestIndex
	reshaped := tuple.Reshaped()
	result := v
	if !mutate {
		result = ctx.element("r", v)
	}

	var rest *codenode.Accessor
	length := lengthOf(v)
	switch {
	case reshaped:
		body.throwTupleWireError(tuple.FixedLengthFails(v), ctx)
		length = textNode(strconv.Itoa(len(tuple.Slots)))
		if restIndex >= 0 {
			rest = ctx.element("rest", v.At(restIndex))
			body.add("const ", rest, "=", v.At(restIndex), ";")
			length = codenode.Wrap(strconv.Itoa(len(tuple.Slots)-1)+"+", rest.Node(), ".length")
		}
	case restIndex < 0:
		// A short array of required members is a wrong tuple, as the typed body and scriptc report it.
		badLength := ".length>" + strconv.Itoa(len(rt.Children))
		if tuple.AllRequired() {
			badLength = ".length!==" + strconv.Itoa(len(tuple.Slots))
		}
		body.add("if(", v, badLength+")", throwInvalidAt(ctx, "tuple", v))
	default:
		if lengthFails := tuple.LengthFails(v); lengthFails != nil {
			body.add("if(", lengthFails, ")", throwInvalidAt(ctx, "tuple", v))
		}
	}
	if !mutate {
		body.add("const ", result, codenode.Annotation(ctx.walker.ts().only(typeUnknownList), false), "=", newListOf(ctx, length), ";")
	}

	for _, slot := range tuple.Slots {
		slotCode, ok := emitTupleMemberSlotParseWith(tuple, slot, ctx, v, result, rest, reshaped, mutate, compileChild)
		if !ok {
			return RTCode{Type: CodeNS}
		}
		body.code(slotCode)
	}
	if mutate {
		if reshaped && restIndex >= 0 {
			index := ctx.counter("i")
			body.add(v, ".pop();for(let ", index, "=0;", index, "<", rest, ".length;", index, "++)", v, ".push(", rest.Index(index), ");")
		}
	} else {
		body.add(v, "=", result, ";")
	}
	return body.done(CodeS)
}

func emitTupleMemberSlotParseWith(tuple wireTupleModel, slot wireTupleSlot, ctx *EmitContext, v, result, rest *codenode.Accessor, reshaped, mutate bool, compileChild parseChildCompiler) (RTCode, bool) {
	member := slot.Member
	position, read := tuple.Index(member, v), tuple.Read(member, v)
	// target is written at the position read: result has v's length.
	target := codenode.Code(result, "[", position, "]")
	ifInLength := func(body ...any) RTCode {
		if reshaped {
			return statements(body...)
		}
		return statements("if(", position, "<", v, ".length){", codenode.Code(body...), "}")
	}
	if member.Child == nil {
		if mutate {
			return RTCode{Type: CodeS}, true
		}
		return ifInLength(target, "=", read, ";"), true
	}
	if resolved := ctx.ResolveRef(member.Child); resolved == nil {
		check := codenode.Code("if(", read, "!==undefined)", throwInvalidAt(ctx, "undefined", read))
		if mutate {
			return statements(check), true
		}
		return statements(check, ifInLength(target, "=undefined;").Node), true
	}
	if slot.Role == slotRest {
		src, start, end := v, positionOf(member), tuple.RestEnd(v)
		if reshaped {
			src, start, end = rest, 0, lengthOf(rest)
		}
		index := ctx.counterFrom("i", start)
		restTarget := result.Index(index).Node()
		if reshaped {
			restTarget = rest.Index(index).Node()
			if !mutate {
				restTarget = codenode.Code(result, "[", position, "+", index, "]")
			}
		}
		item, childRT, ok := compileChild(ctx, member.Child, "el", src.Index(index))
		if !ok {
			return RTCode{Type: CodeNS}, false
		}
		if mutate && childRT.IsEmpty() {
			return RTCode{Type: CodeS}, true
		}
		var write codeBuilder
		if childRT.IsEmpty() {
			write.add(restTarget, "=", src.Index(index), ";")
		} else {
			write.letChild(item, src.Index(index), childRT)
			write.add(restTarget, "=", item, ";")
		}
		return countLoop(index, end, write.done(CodeS)), true
	}

	item, childRT, ok := compileChild(ctx, member.Child, "el", read)
	if !ok {
		return RTCode{Type: CodeNS}, false
	}
	if slot.Role == slotOptional && (slot.RestoresAbsent || !childRT.IsEmpty()) {
		marker := slot.Absent
		switch {
		case !childRT.IsEmpty():
			missing := codenode.Code(item, "===undefined")
			if slot.RestoresAbsent {
				missing = codenode.Code(item, "==="+marker+"||", missing)
			}
			return ifInLength("let ", item, "=", read, ";if(", missing, "){", target, "=undefined}else{",
				fullStopCode(childRT).Node, target, "=", item, "}"), true
		case mutate:
			return ifInLength("if(", read, "==="+marker+"){", read, "=undefined}"), true
		}
		return ifInLength("const ", item, "=", read, ";", target, "=", item, "==="+marker+"?undefined:", item, ";"), true
	}
	if childRT.IsEmpty() {
		if mutate {
			return RTCode{Type: CodeS}, true
		}
		return ifInLength(target, "=", read, ";"), true
	}
	var arm codeBuilder
	arm.letChild(item, read, childRT)
	arm.add(target, "=", item, ";")
	return arm.done(CodeS), true
}

func emitSetParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, compileChild parseChildCompiler) RTCode {
	itemType := setItemType(rt, ctx)
	result := ctx.element("s", v)
	index := ctx.counter("i")
	item, childRT, ok := compileChild(ctx, itemType, "el", v.Index(index))
	if !ok {
		return RTCode{Type: CodeNS}
	}
	var fill codeBuilder
	if childRT.IsEmpty() {
		fill.add(result, ".add(", v.Index(index), ");")
	} else {
		fill.letChild(item, v.Index(index), childRT)
		fill.add(result, ".add(", item, ");")
	}
	return statements(throwUnlessArray(ctx, "array", v), "const ", result, "=new Set();", countLoop(index, lengthOf(v), fill.done(CodeS)).Node, v, "=", result, ";")
}

func emitMapParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor, compileChild parseChildCompiler) RTCode {
	keyType, valueType := mapKeyValueTypes(rt, ctx)
	result := ctx.element("m", v)
	index := ctx.counter("i")
	entry := ctx.element("e", v.Index(index))
	key, value := entry.At(0), entry.At(1)
	keyLocal, keyRT, ok := compileChild(ctx, keyType, "k", key)
	if !ok {
		return RTCode{Type: CodeNS}
	}
	valueLocal, valRT, ok := compileChild(ctx, valueType, "val", value)
	if !ok {
		return RTCode{Type: CodeNS}
	}

	var fill codeBuilder
	fill.add("const ", entry, "=", v.Index(index), ";", throwUnlessArray(ctx, "array", entry), "if(", entry, ".length!==2)", throwInvalidAt(ctx, "tuple", entry))
	if !keyRT.IsEmpty() {
		fill.letChild(keyLocal, key, keyRT)
		key = keyLocal
	}
	if !valRT.IsEmpty() {
		fill.letChild(valueLocal, value, valRT)
		value = valueLocal
	}
	fill.add(result, ".set(", key, ",", value, ");")
	return statements(throwUnlessArray(ctx, "array", v), "const ", result, "=new Map();", countLoop(index, lengthOf(v), fill.done(CodeS)).Node, v, "=", result, ";")
}

func emitLiteralParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	switch literalFlavour(rt) {
	case litBigInt:
		decimal, ok := rt.Literal.(string)
		if !ok {
			panic(fmt.Sprintf("typefns: parse bigint literal expected decimal string, got %T", rt.Literal))
		}
		if !IsDecimalInteger(decimal) {
			panic(fmt.Sprintf("typefns: parse bigint literal %q is not a decimal integer", decimal))
		}
		return statements(throwUnlessType(ctx, "string", v), "if(!", bigintWireRegex(ctx), ".test(", v, "))", throwInvalidAt(ctx, "literal", v),
			v, "=BigInt(", v, ");if(", v, "!=="+decimal+"n)", throwInvalidAt(ctx, "literal", v))
	case litSymbol:
		return RTCode{Type: CodeNS}
	default:
		lit, err := jsLiteralFromAny(rt.Literal)
		if err != nil {
			panic(fmt.Sprintf("typefns: parse literal emit: %v", err))
		}
		return statements("if(", v, "!=="+lit+")", throwInvalidAt(ctx, "literal", v))
	}
}

func emitEnumParse(ctx *EmitContext, rt *reflection.RunType, v *codenode.Accessor) RTCode {
	if len(rt.Values) == 0 {
		return statements(throwInvalidAt(ctx, "enum", v))
	}
	return statements("if(", codenode.Not(enumCheck(rt, v)), ")", throwInvalidAt(ctx, "enum", v))
}

func emitTemplateLiteralParse(rt *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) RTCode {
	regex, ok := buildTemplateLiteralRegex(rt)
	if !ok {
		return statements(throwUnlessKind(ctx, "string", jsonString, v), assignRewritten(rt, ctx, v))
	}
	return statements(throwUnlessKind(ctx, "string", jsonString, v), assignRewritten(rt, ctx, v), "if(!", ctx.hoistRegex(regex), ".test(", v, "))", throwInvalidAt(ctx, "templateLiteral", v))
}

// strictWireKeyAssertion skips the key count when JSON may have dropped a required key, leaving the count short.
func strictWireKeyAssertion(rt *reflection.RunType, ctx *EmitContext) *codenode.Node {
	if hasDroppableRequiredKey(rt, ctx) {
		return noUnknownKeyScan(rt, ctx)
	}
	return strictObjectKeyAssertion(rt, ctx)
}

func hasDroppableRequiredKey(rt *reflection.RunType, ctx *EmitContext) bool {
	for _, child := range rt.Children {
		member := ctx.ResolveRef(child)
		if member == nil || member.Optional || member.Child == nil {
			continue
		}
		if (member.Kind == reflection.KindProperty || member.Kind == reflection.KindPropertySignature) && keyMayBeMissing(member.Child, ctx) {
			return true
		}
	}
	return false
}
