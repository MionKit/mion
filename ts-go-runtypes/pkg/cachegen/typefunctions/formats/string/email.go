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
// ValidateParams rejects the pair, but only as a RuntimeError: the code still ships, so both lanes must agree.
func (emailEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation != nil && emailHasParts(annotation.Params) {
		return emailValidateExprFor(ctx, annotation.Params, v)
	}
	if annotation != nil && emailHasRfc(annotation.Params) {
		return emailRfcCheckExpr(ctx, annotation.Params, v)
	}
	return namedPatternValidate(ctx, annotation, v)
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
func emailRfcCall(ctx formats.EmitContext, params map[string]any, v *codenode.Accessor) *codenode.Node {
	return codenode.Code(formats.PureFnAlias(ctx, purefnids.IsEmailAddress), "(", v, ",{idn:"+jsBool(emailRfcAllowsUnicode(params))+"})")
}

func emailRfcCheckExpr(ctx formats.EmitContext, params map[string]any, v *codenode.Accessor) *codenode.Node {
	conditions := codenode.List{Separator: " && "}
	addLengthConditions(&conditions, params, v, ctx)
	conditions.Item("", emailRfcCall(ctx, params, v), "===''")
	return conditions.Done()
}

// emailRfcErrorsBlock names the wrong part in `errorType`: 'format', 'localPart', 'domain' or 'addressLiteral'.
// A failing length bound is 'length' without running the engine; formatPath stays ['emailRfc'].
func emailRfcErrorsBlock(ctx formats.EmitContext, params map[string]any, v *codenode.Accessor, path *codenode.Node, errorsArr string) *codenode.Node {
	mode := ctx.NextLocalVar("emMode")
	init := modeWithinLength(ctx, params, v, emailRfcCall(ctx, params, v))
	errCall := formats.FormatErrCallWith(path, errorsArr, "string", "email", "emailRfc",
		strconv.Quote(params["emailRfc"].(string)), formats.FormatErrorTypeProp(mode))
	return codenode.Code("{const "+mode+"=", init, ";if ("+mode+"!=='') ", errCall, ";}")
}

func (emailEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, path *codenode.Node, errorsArr string, ctx formats.EmitContext) *codenode.Node {
	if annotation != nil && emailHasParts(annotation.Params) {
		return emailErrorsBlockFor(ctx, annotation.Params, v, path, errorsArr)
	}
	if annotation != nil && emailHasRfc(annotation.Params) {
		return emailRfcErrorsBlock(ctx, annotation.Params, v, path, errorsArr)
	}
	return namedPatternErrors(ctx, annotation, v, path, errorsArr, "email")
}

// emailHasParts reports whether the decomposition path applies; either sub-format alone signals it.
func emailHasParts(params map[string]any) bool {
	if _, ok := params["localPart"].(map[string]any); ok {
		return true
	}
	_, ok := params["domain"].(map[string]any)
	return ok
}

// emailValidateExprFor is an IIFE: arrow-scoped locals cannot collide.
func emailValidateExprFor(ctx formats.EmitContext, params map[string]any, v *codenode.Accessor) *codenode.Node {
	localPartParams, _ := params["localPart"].(map[string]any)
	domainParams, _ := params["domain"].(map[string]any)

	whole, localPart, domain := emailParts(v)
	rootConds := stringConditions(ctx, params, whole)
	localPartConds := stringConditions(ctx, localPartParams, localPart)
	domainConds := domainSubCheckExpr(ctx, domainParams, domain)

	var b codenode.Builder
	b.Add("((e", formats.AnyAnnotation(ctx, true), ") => {")
	if rootConds != nil {
		b.Text("if (!(")
		b.Node(rootConds)
		b.Text(")) return false;")
	}
	b.Text(emailAtPos)
	b.Text("if (atPos === -1) return false;")
	b.Text(emailHalves)
	if localPartConds != nil {
		b.Text("if (!(")
		b.Node(localPartConds)
		b.Text(")) return false;")
	}
	if domainConds != nil {
		b.Text("if (!(")
		b.Node(domainConds)
		b.Text(")) return false;")
	}
	b.Text("return true;")
	b.Add("})(", v, ")")
	return b.Done()
}

// emailAtPos and emailHalves split `e` at its last '@' into the emailParts locals.
const (
	emailAtPos  = "const atPos = e.lastIndexOf('@');"
	emailHalves = "const localPart = e.substring(0, atPos);const domain = e.substring(atPos + 1);"
)

// emailParts is the locals the check and the transform split v into.
func emailParts(v *codenode.Accessor) (whole, localPart, domain *codenode.Accessor) {
	whole = codenode.Element("e", v)
	return whole, codenode.Element("localPart", whole), codenode.Element("domain", whole)
}

// emailErrorsBlockFor: a missing '@' skips the part checks, which would report spurious errors on an unsplittable value.
// The domain half needs no `errorType`, its errors carry the `domain` format name; the whole-address bounds are named
// by formatPath.
func emailErrorsBlockFor(ctx formats.EmitContext, params map[string]any, v *codenode.Accessor, path *codenode.Node, errorsArr string) *codenode.Node {
	localPartParams, _ := params["localPart"].(map[string]any)
	domainParams, _ := params["domain"].(map[string]any)

	whole, localPart, domain := emailParts(v)
	rootErrs := stringErrorStatements(ctx, params, whole, path, errorsArr, "email", "")
	localPartErrs := stringErrorStatements(ctx, localPartParams, localPart, path, errorsArr, "email", jsquote.Double("localPart"))
	domainErrs := domainSubErrorsStmts(ctx, domainParams, domain, path, errorsArr, "")

	var b codenode.Builder
	b.Add("{const e = ", v, ";")
	if rootErrs != nil {
		b.Node(rootErrs)
		b.Text(";")
	}
	b.Text(emailAtPos)
	b.Add("if (atPos === -1) ",
		formatErrWithType(path, errorsArr, "email", "@", "'Email missing @ symbol'", jsquote.Double("format")), ";")
	b.Text("else {")
	b.Text(emailHalves)
	if localPartErrs != nil {
		b.Node(localPartErrs)
		b.Text(";")
	}
	if domainErrs != nil {
		b.Node(domainErrs)
		b.Text(";")
	}
	b.Text("}")
	b.Text("}")
	return b.Done()
}

// EmitFormatTransform: an RFC local part is case-sensitive, so lowercasing is the field's decision, not the format's.
func (emailEmitter) EmitFormatTransform(annotation *reflection.FormatAnnotation, v *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	return emailPartsTransform(ctx, annotation.Params, formats.EmitStringTransform(annotation.Params, v), v)
}

// emailPartsTransform applies the localPart and domain transforms to whole, the root transform's output (nil: v as is).
// The split is the check's own, and a value without an '@' has no part to rewrite.
func emailPartsTransform(ctx formats.EmitContext, params map[string]any, whole *codenode.Node, v *codenode.Accessor) *codenode.Node {
	localPartParams, _ := params["localPart"].(map[string]any)
	domainParams, _ := params["domain"].(map[string]any)
	_, localPart, domain := emailParts(v)
	newLocalPart, newDomain := formats.EmitStringTransform(localPartParams, localPart), formats.EmitStringTransform(domainParams, domain)
	if newLocalPart == nil && newDomain == nil {
		return whole
	}
	if whole == nil {
		whole = v.Node()
	}
	if newLocalPart == nil {
		newLocalPart = localPart.Node()
	}
	if newDomain == nil {
		newDomain = domain.Node()
	}
	return codenode.Code("((e", formats.StringAnnotation(ctx), ") => {",
		emailAtPos+"if (atPos === -1) return e;"+emailHalves+"return ", newLocalPart, " + '@' + ", newDomain, ";})(", whole, ")")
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
	if localPartParams, ok := params["localPart"].(map[string]any); ok {
		errs = append(errs, formats.ValidateTransformParams(localPartParams, "FormatEmail localPart")...)
	}
	if domainParams, ok := params["domain"].(map[string]any); ok {
		errs = append(errs, partsBoundsWithoutNames(domainParams, "FormatEmail domain")...)
		errs = append(errs, formats.ValidateTransformParams(domainParams, "FormatEmail domain")...)
	}
	if value, ok := formats.ReadNumberParam(params, "maxLength"); ok && value > 254 {
		errs = append(errs, "FormatEmail: `maxLength` cannot be greater than 254")
	}
	errs = append(errs, formats.ValidateTransformParams(params, "FormatEmail")...)
	return errs
}
