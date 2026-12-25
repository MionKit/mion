package formats

import (
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
)

// errorKeyHook sees every error key the push writer writes; only tests set it, so production pays one nil check.
var errorKeyHook func(key string)

// FormatErrCall records a nested RTValidationError: a bare `{name, formatPath, val}` is invisible to consumers reading
// `.path` / `.format`. Through NewRunTypeErr, which copies the path and stops a deep list before it fills the heap.
// paramValLiteral is already-rendered JS.
func FormatErrCall(ctx EmitContext, path *codenode.Node, errorsArr, expected, fmtName, paramName, paramValLiteral string) *codenode.Node {
	return FormatErrCallWith(ctx, path, errorsArr, expected, fmtName, paramName, paramValLiteral, "")
}

// FormatErrCallWith is FormatErrCall plus extraFormatProps, spliced verbatim: "" or starting with a comma.
func FormatErrCallWith(ctx EmitContext, path *codenode.Node, errorsArr, expected, fmtName, paramName, paramValLiteral, extraFormatProps string) *codenode.Node {
	if errorKeyHook != nil {
		errorKeyHook(paramName)
	}
	return codenode.Code(PureFnAlias(ctx, purefnids.NewRunTypeErr), "(", path, ","+errorsArr+",'"+expected+"',undefined,"+
		"{name:'"+fmtName+"',formatPath:['"+paramName+"'],val:"+paramValLiteral+extraFormatProps+"})")
}

// FormatErrorTypeProp renders the optional `errorType` property: WHICH way the format failed, for a format with more than one way.
// typeExpr is a JS EXPRESSION, so a format that only knows the mode at runtime can pass the call that yields it.
// Every mode is mirrored by the `*ErrorType` unions in packages/run-types/src/formats/string and by `FormatErrorsOf<T>`; add a mode in all three.
//
//	creditCard  'format' | 'checksum' | 'network'      (network only with `networks`)
//	email       RFC path (`emailRfc`): 'format' | 'localPart' | 'domain' |
//	            'addressLiteral' | 'length'; decomposition path (`localPart` /
//	            `domain`): 'format' (no '@'), 'localPart'; the domain half reports
//	            under the `domain` name with that format's modes.
//	domain      IDNA path (`idna`): 'label' | 'punycode' | 'bidi' | 'length';
//	            decomposition path (`names` / `tld`): 'label' | 'tld'.
//	ip          'address' | 'port', ONLY with `allowPort`.
//
// Every other format omits it: it pushes ONE error per violated param and the formatPath tail already names it.
// errorType names a PART or a RULE, never a bound: a whole-value bound (a domain's maxParts) names itself through formatPath.
func FormatErrorTypeProp(typeExpr string) string {
	return ",errorType:" + typeExpr
}

// FormatNumber stringifies a float64 the way JSON does (`1.0` → "1"), so the emitted bound matches what tsgo saw.
func FormatNumber(value float64) string {
	if value == float64(int64(value)) {
		return strconv.FormatInt(int64(value), 10)
	}
	return strconv.FormatFloat(value, 'g', -1, 64)
}

// PureFnAlias wraps ctx.UsePureFn for the format emitters; `id` is a generated purefnids constant.
// Transitive deps the pure fn calls internally are picked up by the extractor, not declared here.
func PureFnAlias(ctx EmitContext, id string) *codenode.Node {
	return ctx.UsePureFn(id)
}

// AnyAnnotation is `: any` after a name, `?: any` after an optional one, in typed output.
func AnyAnnotation(ctx EmitContext, optional bool) *codenode.Node {
	if ctx == nil {
		return nil
	}
	return codenode.Annotation(ctx.AnyType(), optional)
}

// StringAnnotation is `: string` after a name in typed output.
func StringAnnotation(ctx EmitContext) *codenode.Node {
	if ctx == nil || ctx.AnyType() == nil {
		return nil
	}
	return codenode.Annotation(codenode.WordType("string"), false)
}

// AnyParam is a hoisted function's parameter, `?: any` in typed output.
func AnyParam(ctx EmitContext, local *codenode.Accessor) codenode.Param {
	param := codenode.Param{Local: local, Optional: true}
	if ctx != nil {
		param.Type = ctx.AnyType()
	}
	return param
}

// HoistConst runs init once per factory, not per call; nil = no context (direct emitter tests only), build inline.
func HoistConst(ctx EmitContext, prefix string, init *codenode.Node) *codenode.Node {
	if ctx == nil {
		return nil
	}
	return ctx.HoistConst(prefix, init)
}
