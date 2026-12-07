package typefunctions

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// ParseEmitter emits fused wire decode + validate bodies (`clone` strategy).
type ParseEmitter struct{}

func (ParseEmitter) Args() []ArgSpec {
	return []ArgSpec{{Key: "vλl", Name: "v", Default: ""}}
}

// Supports lets unsupported kinds reach Emit's CodeNS so they compile to alwaysThrow.
func (ParseEmitter) Supports(rt *reflection.RunType) bool {
	return rt != nil
}

func (ParseEmitter) IsRTInlined(ctx *InlineContext) bool {
	return DefaultIsRTInlined(ctx)
}

func (ParseEmitter) IsNoopType(rt *reflection.RunType, ctx *EmitContext) bool {
	return isNoopForParse(rt, ctx)
}

func (ParseEmitter) EmitDependencyCall(rt *reflection.RunType, childID string, ctx *EmitContext) string {
	return ctx.emitDepCall(childID, ctx.Vλl, ctx.Vλl)
}

func (ParseEmitter) Finalize(raw string) (string, bool) {
	code := normaliseWhitespace(raw)
	if code == "" || code == "return v" {
		return "return v", true
	}
	return code, false
}

func (ParseEmitter) ReturnName() string { return "v" }

func (ParseEmitter) Emit(rt *reflection.RunType, ctx *EmitContext, _ CodeType) RTCode {
	if rt == nil {
		return RTCode{Code: "", Type: CodeNS}
	}
	base := emitParseKindDefault(rt, ctx)
	if base.Type == CodeS && rt.FormatAnnotation != nil {
		if emitter, ok := formats.LookupForRunType(rt); ok {
			if validator, ok := emitter.(formats.ParamValidator); ok {
				for _, msg := range validator.ValidateParams(rt.FormatAnnotation) {
					ctx.EmitDiagnostic(diagnostics.CodeFMTInvalidParams, msg)
				}
			}
			if valCheck := emitter.EmitValidateCheck(rt.FormatAnnotation, ctx.Vλl, ctx); valCheck != "" {
				base.Code = terminated(base.Code) + "if (!(" + valCheck + ")) throw utl.validationError(" + jsquote.Single(rt.FormatAnnotation.Name) + ");"
			}
		}
	}
	if base.Type == CodeS && len(rt.Contains) > 0 {
		for _, msg := range containsContradictions(rt) {
			ctx.EmitDiagnostic(diagnostics.CodeFMTInvalidParams, msg)
		}
		for _, containsCheck := range rt.Contains {
			base.Code = terminated(base.Code) + emitParseContainsCheck(ctx, rt, containsCheck)
		}
	}
	return base
}

func emitParseContainsCheck(ctx *EmitContext, rt *reflection.RunType, containsCheck *reflection.ContainsCheck) string {
	resolved := ctx.ResolveRef(containsCheck.Child)
	if resolved == nil {
		panic("parse: unresolvable contains child — dropping it would silently weaken validation")
	}
	loop := containsLoop(ctx, rt)
	boundsFail := func(countExpr string) string {
		cond := countExpr + " < " + formats.FormatNumber(containsCheck.Min)
		if containsCheck.Max >= 0 {
			cond += " || " + countExpr + " > " + formats.FormatNumber(containsCheck.Max)
		}
		return "if (" + cond + ") throw utl.validationError(" + jsquote.Single(loop.expected) + ");"
	}
	if isNoopForValidate(resolved, ctx) {
		return boundsFail(loop.countExpr)
	}
	if !(ValidateEmitter{}).Supports(resolved) || isStrippedUnionMember(resolved, ctx) {
		return boundsFail("0")
	}
	var matchExpr string
	if inlined, ok := tryInlineLeafValidateCheck(resolved, ctx, loop.itemExpr); ok {
		matchExpr = inlined
	} else {
		validateHash := ctx.CrossFamilyVariantHash("validate") + "_" + resolved.ID
		ctx.registerRTLookup(validateHash)
		matchExpr = "(" + validateHash + "?.fn(" + loop.itemExpr + ") ?? true)"
	}
	nVar := ctx.NextLocalVar("cn")
	return "let " + nVar + " = 0;" + loop.head + "{if (" + matchExpr + ") " + nVar + "++;}" + boundsFail(nVar)
}

func emitParseKindDefault(rt *reflection.RunType, ctx *EmitContext) RTCode {
	v := ctx.Vλl
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown:
		if len(rt.Contains) > 0 || len(rt.PatternProps) > 0 || len(rt.PropNames) > 0 {
			return RTCode{Code: "", Type: CodeNS}
		}
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindString:
		return RTCode{Code: "if (typeof " + v + " !== 'string') throw utl.serializationError('string');", Type: CodeS}

	case reflection.KindBoolean:
		return RTCode{Code: "if (typeof " + v + " !== 'boolean') throw utl.serializationError('boolean');", Type: CodeS}

	case reflection.KindNull:
		return RTCode{Code: "if (" + v + " !== null) throw utl.serializationError('null');", Type: CodeS}

	case reflection.KindUndefined:
		return RTCode{
			Code: "if (" + v + " !== undefined && " + v + " !== null) throw utl.serializationError('undefined');" + v + " = undefined;",
			Type: CodeS,
		}

	case reflection.KindVoid:
		return RTCode{
			Code: "if (" + v + " !== undefined && " + v + " !== null) throw utl.serializationError('void');" + v + " = undefined;",
			Type: CodeS,
		}

	case reflection.KindNumber:
		return emitNumberParse(ctx, v)

	case reflection.KindBigInt:
		return emitBigIntParse(ctx, v)

	case reflection.KindClass:
		return emitClassParse(rt, ctx, v)

	case reflection.KindLiteral:
		return emitLiteralParse(rt, ctx, v)

	case reflection.KindEnum:
		return emitEnumParse(rt, v)

	case reflection.KindTemplateLiteral:
		return emitTemplateLiteralParse(rt, ctx, v)

	case reflection.KindArray:
		return emitArrayParse(rt, ctx, v)

	case reflection.KindTuple:
		return emitTupleParse(rt, ctx, v)

	case reflection.KindTupleMember:
		// Consumed inline by emitTupleParse; a standalone root is a noop.
		return RTCode{Code: "", Type: CodeS}

	case reflection.KindNever,
		reflection.KindSymbol, reflection.KindRegexp,
		reflection.KindFunction, reflection.KindMethod,
		reflection.KindMethodSignature, reflection.KindCallSignature,
		reflection.KindPromise:
		return RTCode{Code: "", Type: CodeNS}

	default:
		return RTCode{Code: "", Type: CodeNS}
	}
}

func emitNumberParse(ctx *EmitContext, v string) RTCode {
	code := "if (typeof " + v + " !== 'number') throw utl.serializationError('number');"
	switch ctx.NumberMode() {
	case constants.NumberModeTypeof:
		// typeof accepts NaN and ±Infinity.
	case constants.NumberModeNotNaN:
		code += "if (Number.isNaN(" + v + ")) throw utl.validationError('number');"
	default:
		code += "if (!Number.isFinite(" + v + ")) throw utl.validationError('number');"
	}
	return RTCode{Code: code, Type: CodeS}
}

func emitBigIntParse(ctx *EmitContext, v string) RTCode {
	re := bigintWireRegexVar(ctx)
	return RTCode{
		Code: "if (typeof " + v + " !== 'string') throw utl.serializationError('bigint');" +
			"if (!" + re + ".test(" + v + ")) throw utl.validationError('bigint');" +
			v + " = BigInt(" + v + ");",
		Type: CodeS,
	}
}

func emitClassParse(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if info, ok := reflection.TemporalInfoBySubKind(rt.SubKind); ok {
		expected := jsquote.Single(info.Builtin)
		return RTCode{
			Code: "if (typeof " + v + " !== 'string') throw utl.serializationError(" + expected + ");" +
				"try {" + v + " = " + info.Builtin + ".from(" + v + ");} catch {throw utl.validationError(" + expected + ");}",
			Type: CodeS,
		}
	}
	switch rt.SubKind {
	case reflection.SubKindDate:
		dVar := ctx.NextLocalVar("d")
		return RTCode{
			Code: "if (typeof " + v + " !== 'string') throw utl.serializationError('date');" +
				"const " + dVar + " = new Date(" + v + ");" +
				"if (Number.isNaN(" + dVar + ".getTime())) throw utl.validationError('date');" +
				v + " = " + dVar + ";",
			Type: CodeS,
		}
	case reflection.SubKindUrl:
		return RTCode{
			Code: "if (typeof " + v + " !== 'string') throw utl.serializationError('URL');" +
				"try {" + v + " = new URL(" + v + ");} catch {throw utl.validationError('URL');}",
			Type: CodeS,
		}
	case reflection.SubKindSet:
		return emitSetParse(rt, ctx, v)
	case reflection.SubKindMap:
		return emitMapParse(rt, ctx, v)
	case reflection.SubKindNonSerializable:
		return RTCode{Code: "", Type: CodeNS}
	default:
		return RTCode{Code: "", Type: CodeNS}
	}
}

func emitArrayParse(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if rt.Child == nil {
		return RTCode{Code: "", Type: CodeNS}
	}
	rVar := ctx.NextLocalVar("r")
	iVar := ctx.NextLocalVar("i")
	elVar := ctx.NextLocalVar("el")
	ctx.SetChildAccessor(elVar)
	childRT := ctx.CompileChild(rt.Child, CodeS)
	ctx.SetChildAccessor("")
	if childRT.Type == CodeNS {
		return RTCode{Code: "", Type: CodeNS}
	}
	var body strings.Builder
	body.WriteString("if (!Array.isArray(" + v + ")) throw utl.serializationError('array');")
	body.WriteString("const " + rVar + " = new Array(" + v + ".length);")
	body.WriteString("for (let " + iVar + " = 0; " + iVar + " < " + v + ".length; " + iVar + "++) {")
	if childRT.Code == "" {
		body.WriteString(rVar + "[" + iVar + "] = " + v + "[" + iVar + "];")
	} else {
		body.WriteString("let " + elVar + " = " + v + "[" + iVar + "];")
		body.WriteString(terminated(childRT.Code))
		body.WriteString(rVar + "[" + iVar + "] = " + elVar + ";")
	}
	body.WriteString("}" + v + " = " + rVar + ";")
	return RTCode{Code: body.String(), Type: CodeS}
}

func emitTupleParse(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	if len(rt.Children) == 0 {
		return RTCode{
			Code: "if (!Array.isArray(" + v + ") || " + v + ".length !== 0) throw utl.serializationError('tuple');" + v + " = [];",
			Type: CodeS,
		}
	}
	members := tupleMembers(rt, ctx)
	restIndex := tupleRestIndex(members)
	reshaped := hasReshapedTupleMember(members, ctx)
	rVar := ctx.NextLocalVar("r")

	var body strings.Builder
	var restVar string
	if reshaped {
		guard := "!Array.isArray(" + v + ") || " + v + ".length !== " + strconv.Itoa(len(members))
		if restIndex >= 0 {
			guard += " || !Array.isArray(" + v + "[" + strconv.Itoa(restIndex) + "])"
		}
		body.WriteString("if (" + guard + ") throw utl.serializationError('tuple');")
		if restIndex >= 0 {
			restVar = ctx.NextLocalVar("rest")
			body.WriteString("const " + restVar + " = " + v + "[" + strconv.Itoa(restIndex) + "];")
			body.WriteString("const " + rVar + " = new Array(" + strconv.Itoa(len(members)-1) + " + " + restVar + ".length);")
		} else {
			body.WriteString("const " + rVar + " = new Array(" + strconv.Itoa(len(members)) + ");")
		}
	} else {
		body.WriteString("if (!Array.isArray(" + v + ")) throw utl.serializationError('tuple');")
		if restIndex < 0 {
			body.WriteString("if (" + v + ".length > " + strconv.Itoa(len(rt.Children)) + ") throw utl.serializationError('tuple');")
		}
		body.WriteString("const " + rVar + " = new Array(" + v + ".length);")
	}

	for _, member := range members {
		slotCode, ok := emitTupleMemberSlotParse(member, ctx, v, rVar, restVar, reshaped)
		if !ok {
			return RTCode{Code: "", Type: CodeNS}
		}
		body.WriteString(slotCode)
	}
	body.WriteString(v + " = " + rVar + ";")
	return RTCode{Code: body.String(), Type: CodeS}
}

func emitTupleMemberSlotParse(member *reflection.RunType, ctx *EmitContext, v, rVar, restVar string, reshaped bool) (string, bool) {
	idxLit := positionStr(member)
	if member.Child == nil {
		if reshaped {
			return rVar + "[" + idxLit + "] = " + v + "[" + idxLit + "];", true
		}
		return "if (" + idxLit + " < " + v + ".length) {" + rVar + "[" + idxLit + "] = " + v + "[" + idxLit + "];}", true
	}
	if resolved := ctx.ResolveRef(member.Child); resolved == nil {
		check := "if (" + v + "[" + idxLit + "] !== undefined) throw utl.serializationError('undefined');"
		if reshaped {
			return check + rVar + "[" + idxLit + "] = undefined;", true
		}
		return check + "if (" + idxLit + " < " + v + ".length) {" + rVar + "[" + idxLit + "] = undefined;}", true
	}
	if isRestTupleMember(member) {
		iVar := ctx.NextLocalVar("i")
		elVar := ctx.NextLocalVar("el")
		ctx.SetChildAccessor(elVar)
		childRT := ctx.CompileChild(member.Child, CodeS)
		ctx.SetChildAccessor("")
		if childRT.Type == CodeNS {
			return "", false
		}
		if reshaped {
			var loop strings.Builder
			loop.WriteString("for (let " + iVar + " = 0; " + iVar + " < " + restVar + ".length; " + iVar + "++) {")
			if childRT.Code == "" {
				loop.WriteString(rVar + "[" + idxLit + " + " + iVar + "] = " + restVar + "[" + iVar + "];")
			} else {
				loop.WriteString("let " + elVar + " = " + restVar + "[" + iVar + "];")
				loop.WriteString(terminated(childRT.Code))
				loop.WriteString(rVar + "[" + idxLit + " + " + iVar + "] = " + elVar + ";")
			}
			loop.WriteString("}")
			return loop.String(), true
		}
		var loop strings.Builder
		loop.WriteString("for (let " + iVar + " = " + idxLit + "; " + iVar + " < " + v + ".length; " + iVar + "++) {")
		if childRT.Code == "" {
			loop.WriteString(rVar + "[" + iVar + "] = " + v + "[" + iVar + "];")
		} else {
			loop.WriteString("let " + elVar + " = " + v + "[" + iVar + "];")
			loop.WriteString(terminated(childRT.Code))
			loop.WriteString(rVar + "[" + iVar + "] = " + elVar + ";")
		}
		loop.WriteString("}")
		return loop.String(), true
	}

	elVar := ctx.NextLocalVar("el")
	ctx.SetChildAccessor(elVar)
	childRT := ctx.CompileChild(member.Child, CodeS)
	ctx.SetChildAccessor("")
	if childRT.Type == CodeNS {
		return "", false
	}
	if member.Optional {
		marker := "null"
		if ctx.FixedTuples() {
			marker = absentMarkerOf(member.Child, ctx)
		}
		var inner string
		if childRT.Code == "" {
			inner = "const " + elVar + " = " + v + "[" + idxLit + "];" + rVar + "[" + idxLit + "] = " + elVar + " === " + marker + " ? undefined : " + elVar + ";"
		} else {
			inner = "let " + elVar + " = " + v + "[" + idxLit + "];" +
				"if (" + elVar + " === " + marker + " || " + elVar + " === undefined) {" + rVar + "[" + idxLit + "] = undefined;} else {" +
				terminated(childRT.Code) + rVar + "[" + idxLit + "] = " + elVar + ";}"
		}
		if reshaped {
			return inner, true
		}
		return "if (" + idxLit + " < " + v + ".length) {" + inner + "}", true
	}
	if childRT.Code == "" {
		if reshaped {
			return rVar + "[" + idxLit + "] = " + v + "[" + idxLit + "];", true
		}
		return "if (" + idxLit + " < " + v + ".length) {" + rVar + "[" + idxLit + "] = " + v + "[" + idxLit + "];}", true
	}
	return "let " + elVar + " = " + v + "[" + idxLit + "];" + terminated(childRT.Code) + rVar + "[" + idxLit + "] = " + elVar + ";", true
}

func emitSetParse(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	itemType := setItemType(rt, ctx)
	sVar := ctx.NextLocalVar("s")
	iVar := ctx.NextLocalVar("i")
	var childRT RTCode
	elVar := ""
	if itemType != nil {
		elVar = ctx.NextLocalVar("el")
		ctx.SetChildAccessor(elVar)
		childRT = ctx.CompileChild(itemType, CodeS)
		ctx.SetChildAccessor("")
		if childRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
	}
	var body strings.Builder
	body.WriteString("if (!Array.isArray(" + v + ")) throw utl.serializationError('set');")
	body.WriteString("const " + sVar + " = new Set();")
	body.WriteString("for (let " + iVar + " = 0; " + iVar + " < " + v + ".length; " + iVar + "++) {")
	if childRT.Code == "" {
		body.WriteString(sVar + ".add(" + v + "[" + iVar + "]);")
	} else {
		body.WriteString("let " + elVar + " = " + v + "[" + iVar + "];")
		body.WriteString(terminated(childRT.Code))
		body.WriteString(sVar + ".add(" + elVar + ");")
	}
	body.WriteString("}" + v + " = " + sVar + ";")
	return RTCode{Code: body.String(), Type: CodeS}
}

func emitMapParse(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	keyType, valueType := mapKeyValueTypes(rt, ctx)
	mVar := ctx.NextLocalVar("m")
	iVar := ctx.NextLocalVar("i")
	entryVar := ctx.NextLocalVar("e")

	var keyRT, valRT RTCode
	var kVar, valVar string
	if keyType != nil {
		kVar = ctx.NextLocalVar("k")
		ctx.SetChildAccessor(kVar)
		keyRT = ctx.CompileChild(keyType, CodeS)
		ctx.SetChildAccessor("")
		if keyRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
	}
	if valueType != nil {
		valVar = ctx.NextLocalVar("val")
		ctx.SetChildAccessor(valVar)
		valRT = ctx.CompileChild(valueType, CodeS)
		ctx.SetChildAccessor("")
		if valRT.Type == CodeNS {
			return RTCode{Code: "", Type: CodeNS}
		}
	}

	var body strings.Builder
	body.WriteString("if (!Array.isArray(" + v + ")) throw utl.serializationError('map');")
	body.WriteString("const " + mVar + " = new Map();")
	body.WriteString("for (let " + iVar + " = 0; " + iVar + " < " + v + ".length; " + iVar + "++) {")
	body.WriteString("const " + entryVar + " = " + v + "[" + iVar + "];")
	body.WriteString("if (!Array.isArray(" + entryVar + ") || " + entryVar + ".length !== 2) throw utl.serializationError('tuple');")
	keyExpr := entryVar + "[0]"
	if keyRT.Code != "" {
		body.WriteString("let " + kVar + " = " + entryVar + "[0];")
		body.WriteString(terminated(keyRT.Code))
		keyExpr = kVar
	}
	valExpr := entryVar + "[1]"
	if valRT.Code != "" {
		body.WriteString("let " + valVar + " = " + entryVar + "[1];")
		body.WriteString(terminated(valRT.Code))
		valExpr = valVar
	}
	body.WriteString(mVar + ".set(" + keyExpr + ", " + valExpr + ");")
	body.WriteString("}" + v + " = " + mVar + ";")
	return RTCode{Code: body.String(), Type: CodeS}
}

func emitLiteralParse(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	switch literalFlavour(rt) {
	case litBigInt:
		decimal, ok := rt.Literal.(string)
		if !ok {
			panic(fmt.Sprintf("typefns: parse bigint literal expected decimal string, got %T", rt.Literal))
		}
		if !IsDecimalInteger(decimal) {
			panic(fmt.Sprintf("typefns: parse bigint literal %q is not a decimal integer", decimal))
		}
		re := bigintWireRegexVar(ctx)
		return RTCode{
			Code: "if (typeof " + v + " !== 'string') throw utl.serializationError('literal');" +
				"if (!" + re + ".test(" + v + ")) throw utl.validationError('literal');" +
				v + " = BigInt(" + v + ");" +
				"if (" + v + " !== " + decimal + "n) throw utl.serializationError('literal');",
			Type: CodeS,
		}
	case litSymbol:
		return RTCode{Code: "", Type: CodeNS}
	default:
		lit, err := jsLiteralFromAny(rt.Literal)
		if err != nil {
			panic(fmt.Sprintf("typefns: parse literal emit: %v", err))
		}
		return RTCode{
			Code: "if (" + v + " !== " + lit + ") throw utl.serializationError('literal');",
			Type: CodeS,
		}
	}
}

func emitEnumParse(rt *reflection.RunType, v string) RTCode {
	if len(rt.Values) == 0 {
		return RTCode{Code: "throw utl.serializationError('enum');", Type: CodeS}
	}
	parts := make([]string, 0, len(rt.Values))
	for _, item := range rt.Values {
		lit, err := jsLiteralFromAny(item)
		if err != nil {
			panic(fmt.Sprintf("typefns: parse enum emit: %v", err))
		}
		parts = append(parts, v+" === "+lit)
	}
	return RTCode{
		Code: "if (!(" + strings.Join(parts, " || ") + ")) throw utl.serializationError('enum');",
		Type: CodeS,
	}
}

func emitTemplateLiteralParse(rt *reflection.RunType, ctx *EmitContext, v string) RTCode {
	code := "if (typeof " + v + " !== 'string') throw utl.serializationError('templateLiteral');"
	regex, ok := buildTemplateLiteralRegex(rt)
	if !ok {
		return RTCode{Code: code, Type: CodeS}
	}
	reVar := ctx.NextLocalVar("reTL")
	if !ctx.HasContextItem(reVar) {
		ctx.SetContextItem(reVar, "const "+reVar+" = new RegExp("+quoteJSDouble(regex)+")")
	}
	return RTCode{
		Code: code + "if (!" + reVar + ".test(" + v + ")) throw utl.validationError('templateLiteral');",
		Type: CodeS,
	}
}
