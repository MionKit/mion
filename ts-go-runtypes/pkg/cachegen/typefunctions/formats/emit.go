package formats

import (
	"encoding/json"
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
)

// errorKeyHook sees every error key FormatErrCallWith writes; only tests set it, so production pays one nil check.
var errorKeyHook func(key string)

// FormatErrCall nests `{name, formatPath, val}` under `.format`: consumers read `.path` / `.format`, never a bare one.
// It calls NewRunTypeErr, which stops a deep list before it fills the heap. paramValLiteral is already-rendered JS.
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

var (
	TypeString = codenode.WordType("string")
	TypeNumber = codenode.WordType("number")
	TypeObject = codenode.WordType("object")
)

// EmitsTypes is ctx.EmitsTypes, false without a context.
func EmitsTypes(ctx EmitContext) bool { return ctx != nil && ctx.EmitsTypes() }

// Annotation is `: <of>` after a name, in typed output.
func Annotation(ctx EmitContext, of *codenode.TSType) *codenode.Node {
	if !EmitsTypes(ctx) {
		return nil
	}
	return codenode.Annotation(of, false)
}

// Param is a hoisted function's parameter, `: <of>` in typed output.
func Param(ctx EmitContext, local *codenode.Accessor, of *codenode.TSType) codenode.Param {
	if !EmitsTypes(ctx) {
		of = nil
	}
	return codenode.Param{Local: local, Type: of}
}

// Hoist is ctx.Hoist; without a context (direct emitter tests only) the value stays inline.
func Hoist(ctx EmitContext, prefix, key string, build func() *codenode.Node) *codenode.Node {
	if ctx == nil {
		return build()
	}
	return ctx.Hoist(prefix, key, build)
}

// HoistCall calls with arg a function hoisted once per key, or in place without a context. A nil body calls nothing.
func HoistCall(ctx EmitContext, prefix, key string, param codenode.Param, arg any, body func() *codenode.Node) *codenode.Node {
	if ctx == nil {
		if inline := body(); inline != nil {
			return codenode.Atom("((", param.Local, ")=>{", inline, "})(", arg, ")")
		}
		return nil
	}
	function := ctx.Hoist(prefix, key, func() *codenode.Node {
		if hoisted := body(); hoisted != nil {
			return codenode.Function(codenode.FunctionCode{Params: []codenode.Param{param}, Body: hoisted})
		}
		return nil
	})
	if function == nil {
		return nil
	}
	return codenode.Atom(function, "(", arg, ")")
}

// HoistRegex compiles a pattern once per factory, for every site that tests it.
func HoistRegex(ctx EmitContext, source, flags string) *codenode.Node {
	code := "new RegExp(" + jsquote.Double(source)
	if flags != "" {
		code += "," + jsquote.Double(flags)
	}
	return HoistText(ctx, "re", code+")")
}

// HoistText hoists fixed code, its own key.
func HoistText(ctx EmitContext, prefix, code string) *codenode.Node {
	return Hoist(ctx, prefix, code, func() *codenode.Node { return codenode.Text(code) })
}

// ParamsKey is the hoist key of a line built from params alone; empty when they cannot be spelled.
func ParamsKey(params map[string]any) string {
	key, err := json.Marshal(params)
	if err != nil {
		return ""
	}
	return string(key)
}
