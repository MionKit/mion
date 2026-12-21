package string

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// emailEmitter implements "email" over three paths: a baked pattern, the `emailRfc` pure fn, or a split on the LAST '@'
// into localPart + a domain that may split again. ValidateParams rejects the split beside pattern or emailRfc.
type emailEmitter struct{}

func init() {
	formats.Register(emailEmitter{})
}

func (emailEmitter) Name() string                    { return "email" }
func (emailEmitter) Kind() reflection.ReflectionKind { return reflection.KindString }

func (emailEmitter) ErrorKeys() []string {
	return formats.ErrorKeyList("@", "emailRfc", "hyphen", "maxLength", "maxParts", "minLength", "minParts", "pattern")
}

// Both lanes test decomposition before emailRfc, like domain.go: user-written keys beat a preset default.
// ValidateParams rejects the pair, but format-invalid-params is a RuntimeError and the code still ships, so both lanes must agree.
func (emailEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, vλl string, ctx formats.EmitContext) *codenode.Node {
	if annotation != nil && emailHasParts(annotation.Params) {
		return emailValidateExprFor(ctx, annotation.Params, vλl)
	}
	if annotation != nil && emailHasRfc(annotation.Params) {
		return emailRfcCheckExpr(ctx, annotation.Params, vλl)
	}
	return namedPatternValidate(ctx, annotation, vλl)
}

// ── RFC 5321 path ────────────────────────────────────────────────────
//
// `emailRfc` routes the whole check to the pure-fn engine: a quoted local part and an address-literal domain are
// not expressible as a pattern. 'ascii' backs `format: 'email'`, 'unicode' backs `format: 'idn-email'`.

func emailHasRfc(params map[string]any) bool {
	mode, ok := params["emailRfc"].(string)
	return ok && mode != ""
}

func emailRfcAllowsUnicode(params map[string]any) bool {
	mode, _ := params["emailRfc"].(string)
	return mode == "unicode"
}

// emailRfcCall returns the failure MODE, so "valid" is the empty string.
func emailRfcCall(ctx formats.EmitContext, params map[string]any, vλl string) *codenode.Node {
	return codenode.Wrap("", formats.PureFnAlias(ctx, purefnids.IsEmailAddress), "("+vλl+",{idn:"+jsBool(emailRfcAllowsUnicode(params))+"})")
}

func emailRfcCheckExpr(ctx formats.EmitContext, params map[string]any, vλl string) *codenode.Node {
	conditions := codenode.List{Separator: " && "}
	addLengthConditions(&conditions, params, vλl, ctx)
	conditions.Item("", emailRfcCall(ctx, params, vλl), "===''")
	return conditions.Done()
}

// emailRfcErrorsBlock: the RFC path names WHICH PART is wrong in `errorType` ('format', 'localPart', 'domain',
// 'addressLiteral'). One local, so the mode is computed once.
// A failing length bound folds in as 'length' rather than running the engine at all, and formatPath stays ['emailRfc'].
func emailRfcErrorsBlock(ctx formats.EmitContext, params map[string]any, vλl, pathExpr, errorsArr string) *codenode.Node {
	mode := ctx.NextLocalVar("emMode")
	init := modeWithinLength(ctx, params, vλl, emailRfcCall(ctx, params, vλl))
	errCall := formats.FormatErrCallWith(pathExpr, errorsArr, "string", "email", "emailRfc",
		strconv.Quote(params["emailRfc"].(string)), formats.FormatErrorTypeProp(mode))
	return codenode.Wrap("{const "+mode+"=", init, ";if ("+mode+"!=='') "+errCall+";}")
}

func (emailEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, vλl, pathExpr, errorsArr string, ctx formats.EmitContext) *codenode.Node {
	if annotation != nil && emailHasParts(annotation.Params) {
		return emailErrorsBlockFor(ctx, annotation.Params, vλl, pathExpr, errorsArr)
	}
	if annotation != nil && emailHasRfc(annotation.Params) {
		return emailRfcErrorsBlock(ctx, annotation.Params, vλl, pathExpr, errorsArr)
	}
	return namedPatternErrors(ctx, annotation, vλl, pathExpr, errorsArr, "email")
}

// emailHasParts reports whether the decomposition path applies; either sub-format alone signals it.
func emailHasParts(params map[string]any) bool {
	if _, ok := params["localPart"].(map[string]any); ok {
		return true
	}
	_, ok := params["domain"].(map[string]any)
	return ok
}

// emailValidateExprFor builds the decomposition validate IIFE: root length, split on the last '@', then the
// localPart and domain halves. The bound `e` and the locals are arrow-scoped, so the fixed names cannot collide.
func emailValidateExprFor(ctx formats.EmitContext, params map[string]any, valExpr string) *codenode.Node {
	localPartParams, _ := params["localPart"].(map[string]any)
	domainParams, _ := params["domain"].(map[string]any)

	rootConds := stringConditions(ctx, params, "e")
	localPartConds := stringConditions(ctx, localPartParams, "localPart")

	var b codenode.Builder
	b.Text("((e) => {")
	if rootConds != nil {
		b.Text("if (!(")
		b.Node(rootConds)
		b.Text(")) return false;")
	}
	b.Text("const atPos = e.lastIndexOf('@');")
	b.Text("if (atPos === -1) return false;")
	b.Text("const localPart = e.substring(0, atPos);")
	b.Text("const domain = e.substring(atPos + 1);")
	if localPartConds != nil {
		b.Text("if (!(")
		b.Node(localPartConds)
		b.Text(")) return false;")
	}
	if domainParams != nil {
		b.Text("if (!(")
		b.Node(domainSubCheckExpr(ctx, domainParams, "domain"))
		b.Text(")) return false;")
	}
	b.Text("return true;")
	b.Text("})(" + valExpr + ")")
	return b.Done()
}

// emailErrorsBlockFor builds the decomposition validationErrors block.
// A missing '@' skips the part checks, which would otherwise report spurious localPart / domain errors over a
// value that cannot be split, and reports 'format' in its `errorType`.
// The local half names itself 'localPart'; the domain half needs no tag, its errors already carry the `domain`
// format NAME. The whole-address bounds carry none, formatPath already names them.
func emailErrorsBlockFor(ctx formats.EmitContext, params map[string]any, valExpr, pathExpr, errorsArr string) *codenode.Node {
	localPartParams, _ := params["localPart"].(map[string]any)
	domainParams, _ := params["domain"].(map[string]any)

	rootErrs := stringErrorStatements(ctx, params, "e", pathExpr, errorsArr, "email", "")
	localPartErrs := stringErrorStatements(ctx, localPartParams, "localPart", pathExpr, errorsArr, "email", jsquote.Double("localPart"))

	var b codenode.Builder
	b.Text("{const e = " + valExpr + ";")
	if rootErrs != nil {
		b.Node(rootErrs)
		b.Text(";")
	}
	b.Text("const atPos = e.lastIndexOf('@');")
	b.Text("if (atPos === -1) " +
		formatErrWithType(pathExpr, errorsArr, "email", "@", "'Email missing @ symbol'", jsquote.Double("format")) + ";")
	b.Text("else {")
	b.Text("const localPart = e.substring(0, atPos);")
	b.Text("const domain = e.substring(atPos + 1);")
	if localPartErrs != nil {
		b.Node(localPartErrs)
		b.Text(";")
	}
	if domainParams != nil {
		b.Node(domainSubErrorsStmts(ctx, domainParams, "domain", pathExpr, errorsArr, ""))
		b.Text(";")
	}
	b.Text("}")
	b.Text("}")
	return b.Done()
}

// EmitFormatTransform applies only the declared `transform`: an email's local part is case-sensitive by the
// letter of the RFC, so lowercasing is the field's decision, not the format's.
func (emailEmitter) EmitFormatTransform(annotation *reflection.FormatAnnotation, vλl string, _ formats.EmitContext) string {
	if annotation == nil {
		return ""
	}
	return formats.EmitStringTransform(annotation.Params, vλl)
}

func (emailEmitter) ValidateParams(annotation *reflection.FormatAnnotation) []string {
	if annotation == nil {
		return nil
	}
	params := annotation.Params
	var errs []string
	_, hasLocalPart := params["localPart"].(map[string]any)
	_, hasDomain := params["domain"].(map[string]any)
	_, hasPattern := params["pattern"]
	if hasPattern && (hasLocalPart || hasDomain) {
		errs = append(errs, "FormatEmail: cannot combine `pattern` with `localPart`/`domain`")
	}
	if emailHasRfc(params) && (hasLocalPart || hasDomain) {
		errs = append(errs, "FormatEmail: cannot combine `emailRfc` with `localPart`/`domain`")
	}
	if domainParams, ok := params["domain"].(map[string]any); ok {
		errs = append(errs, partsBoundsWithoutNames(domainParams, "FormatEmail domain")...)
	}
	if value, ok := formats.ReadNumberParam(params, "maxLength"); ok && value > 254 {
		errs = append(errs, "FormatEmail: `maxLength` cannot be greater than 254")
	}
	errs = append(errs, formats.ValidateTransformParams(params, "FormatEmail")...)
	return errs
}
