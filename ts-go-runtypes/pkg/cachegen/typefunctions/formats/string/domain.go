package string

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// domainEmitter implements "domain" over three paths: a baked pattern, the IDNA pure fn, or names/tld parts split on '.'.
// validate emits the parts path as an IIFE so it AND-chains after the base-kind check.
type domainEmitter struct{}

func init() {
	formats.Register(domainEmitter{})
}

func (domainEmitter) Name() string                    { return "domain" }
func (domainEmitter) Kind() reflection.ReflectionKind { return reflection.KindString }

func (domainEmitter) ErrorKeys() []string {
	return formats.ErrorKeyList("allowedValues", "hyphen", "idna", "maxLength", "maxParts", "minLength", "minParts", "pattern")
}

func (domainEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation != nil && domainHasNames(annotation.Params) {
		return domainValidateExprFor(ctx, annotation.Params, v)
	}
	if annotation != nil && domainHasIdna(annotation.Params) {
		return joinConditions(idnaCheckExpr(ctx, annotation.Params, v), allowedValuesCondition(ctx, annotation.Params, v))
	}
	return joinConditions(namedPatternValidate(ctx, annotation, v), allowedValuesCondition(ctx, annotation.Params, v))
}

func (domainEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, v, path, errorsArr *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation != nil && domainHasNames(annotation.Params) {
		return domainErrorsBlockFor(ctx, annotation.Params, v, path, errorsArr, "")
	}
	if annotation != nil && domainHasIdna(annotation.Params) {
		return joinStatements(idnaErrorsBlock(ctx, annotation.Params, v, path, errorsArr),
			allowedValuesErrorStatement(ctx, annotation.Params, v, path, errorsArr))
	}
	return joinStatements(namedPatternErrors(ctx, annotation, v, path, errorsArr, "domain"),
		allowedValuesErrorStatement(ctx, annotation.Params, v, path, errorsArr))
}

// allowedValuesCondition serves the pattern and IDNA paths; the parts path gets allowedValues from stringConditions.
func allowedValuesCondition(ctx formats.EmitContext, params map[string]any, v *codenode.Accessor) *codenode.Node {
	vals, flags, ok := readValuesParam(params, "allowedValues")
	if !ok {
		return nil
	}
	return emitPatternTest(ctx, valuesSource(vals), flags, v)
}

func allowedValuesErrorStatement(ctx formats.EmitContext, params map[string]any, v, path, errorsArr *codenode.Accessor) *codenode.Node {
	condition := allowedValuesCondition(ctx, params, v)
	if condition == nil {
		return nil
	}
	return codenode.Code("if(", codenode.Not(condition), ")",
		formatErrWithType(ctx, path, errorsArr, "domain", "allowedValues", messageLiteral(params, "allowedValues"), ""))
}

func joinConditions(parts ...*codenode.Node) *codenode.Node { return codenode.Join(parts, "&&") }
func joinStatements(parts ...*codenode.Node) *codenode.Node {
	var statements codenode.Statements
	for _, part := range parts {
		statements.Add(part)
	}
	return statements.Done()
}

// EmitFormatTransform applies the declared `transform`; `{lowercase: true}` is the usual one for a domain.
func (domainEmitter) EmitFormatTransform(annotation *reflection.FormatAnnotation, v *codenode.Accessor, _ formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	return formats.EmitStringTransform(annotation.Params, v)
}

func (domainEmitter) ValidateParams(annotation *reflection.FormatAnnotation) []string {
	if annotation == nil {
		return nil
	}
	params := annotation.Params
	var errs []string
	_, hasNames := params["names"].(map[string]any)
	_, hasTld := params["tld"].(map[string]any)
	_, hasPattern := params["pattern"]
	if hasNames != hasTld {
		errs = append(errs, "FormatDomain: `names` and `tld` must be used together")
	}
	if (hasNames || hasTld) && hasPattern {
		errs = append(errs, "FormatDomain: cannot combine `pattern` with `names`/`tld`")
	}
	limits := validateDomainLimits(params, "FormatDomain")
	if value, ok := formats.ReadNumberParam(params, "maxLength"); ok && value > 253 && len(limits) == 0 {
		errs = append(errs, "FormatDomain: `maxLength` cannot be greater than 253")
	}
	if value, ok := formats.ReadNumberParam(params, "maxParts"); ok && value < 2 && len(limits) == 0 {
		errs = append(errs, "FormatDomain: `maxParts` cannot be less than 2")
	}
	if value, ok := formats.ReadNumberParam(params, "minParts"); ok && value < 2 && len(limits) == 0 {
		errs = append(errs, "FormatDomain: `minParts` cannot be less than 2")
	}
	errs = append(errs, limits...)
	errs = append(errs, formats.ValidateTransformParams(params, "FormatDomain")...)
	return errs
}

func validateDomainLimits(params map[string]any, label string) []string {
	messages := partsBoundsWithoutNames(params, label)
	messages = append(messages, validateTextLimits(params, label)...)
	messages = append(messages, formats.ValidateCounts(params, label, "minParts", "maxParts")...)
	for _, key := range []string{"names", "tld"} {
		if part, ok := params[key].(map[string]any); ok {
			messages = append(messages, validateTextLimits(part, label+" "+key)...)
		}
	}
	return messages
}

// partsBoundsWithoutNames rejects maxParts / minParts without names/tld, where nothing counts labels to check them.
func partsBoundsWithoutNames(params map[string]any, prefix string) []string {
	if domainHasNames(params) {
		return nil
	}
	var errs []string
	for _, key := range []string{"maxParts", "minParts"} {
		if _, ok := params[key]; ok {
			errs = append(errs, prefix+": `"+key+"` needs `names`/`tld` (use DomainParts)")
		}
	}
	return errs
}

// domainHasNames reports whether the decomposition path applies; ValidateParams makes names/tld travel together.
func domainHasNames(params map[string]any) bool {
	_, ok := params["names"].(map[string]any)
	return ok
}

// ── IDNA path ────────────────────────────────────────────────────────
//
// A host name is not expressible as a pattern: an `xn--` label must be DECODED before its characters can be
// judged, re-encoded to prove the spelling is canonical, and the Bidi rule reads every label at once.
// So `idna` routes the whole check to isIdnHostname (string-formats-pure-fns.ts), with the declared length
// bounds AND-chained in front of it as the pattern path does.
//
//   idna: 'ascii'    → `format: 'hostname'`, RFC 1123 labels, A-labels decoded
//   idna: 'unicode'  → `format: 'idn-hostname'`, U-labels accepted directly

func domainHasIdna(params map[string]any) bool {
	mode, ok := params["idna"].(string)
	return ok && mode != ""
}

func idnaAllowsUnicode(params map[string]any) bool {
	mode, _ := params["idna"].(string)
	return mode == "unicode"
}

func jsBool(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

// idnaCall returns the failure MODE, so "valid" is the empty string.
func idnaCall(ctx formats.EmitContext, params map[string]any, v *codenode.Accessor) *codenode.Node {
	return codenode.Atom(formats.PureFnAlias(ctx, purefnids.IsIdnHostname), "(", v, ",{idn:"+jsBool(idnaAllowsUnicode(params))+"})")
}

func idnaCheckExpr(ctx formats.EmitContext, params map[string]any, v *codenode.Accessor) *codenode.Node {
	conditions := codenode.List{Separator: "&&"}
	addLengthConditions(&conditions, params, v, ctx)
	conditions.Item("", idnaCall(ctx, params, v), "===''")
	return conditions.Done()
}

// idnaErrorsBlock names the failure in `errorType`: 'label', 'punycode', 'bidi' or 'length'.
// A failing length bound is 'length' without running the engine; formatPath stays ['idna'].
func idnaErrorsBlock(ctx formats.EmitContext, params map[string]any, v, path, errorsArr *codenode.Accessor) *codenode.Node {
	mode := ctx.NextLocalVar("dnMode")
	init := modeWithinLength(ctx, params, v, idnaCall(ctx, params, v))
	errCall := formats.FormatErrCallWith(ctx, path, errorsArr, "string", "domain", "idna",
		jsBool(idnaAllowsUnicode(params)), formats.FormatErrorTypeProp(mode))
	return codenode.Code("{const "+mode+"=", init, ";if("+mode+"!=='')", errCall, "}")
}

// modeWithinLength runs the mode call only within the length bounds; outside them the mode is 'length'.
func modeWithinLength(ctx formats.EmitContext, params map[string]any, v *codenode.Accessor, modeCall *codenode.Node) *codenode.Node {
	conditions := codenode.List{Separator: "&&"}
	addLengthConditions(&conditions, params, v, ctx)
	bounds := conditions.Done()
	if bounds == nil {
		return modeCall
	}
	return codenode.Code(codenode.Group(bounds), "?", modeCall, ":'length'")
}

// hasAllowedValues drives skipping the hyphen-edge label check: an explicit value set already pins the labels.
func hasAllowedValues(params map[string]any) bool {
	if params == nil {
		return false
	}
	_, ok := params["allowedValues"].(map[string]any)
	return ok
}

// domainValidateExprFor calls a function, so its locals cannot collide with a sibling's or the email check's.
func domainValidateExprFor(ctx formats.EmitContext, params map[string]any, v *codenode.Accessor) *codenode.Node {
	namesParams, _ := params["names"].(map[string]any)
	tldParams, _ := params["tld"].(map[string]any)

	whole := codenode.Argument("s")
	return formats.HoistCall(ctx, "okDomain", formats.ParamsKey(params), formats.Param(ctx, whole, "string"), v, func() *codenode.Node {
		name, tld := domainParts(whole)
		rootConds := stringConditions(ctx, params, whole)
		nameConds := stringConditions(ctx, namesParams, name)
		tldConds := stringConditions(ctx, tldParams, tld)

		var body codenode.Builder
		if rootConds != nil {
			body.Add("if(", codenode.Not(rootConds), ")return false;")
		}
		body.Add("let count=1,", domainNameLoop(ctx, whole, name))
		if !hasAllowedValues(namesParams) {
			body.Add(hyphenEdge(name), "return false;")
		}
		if nameConds != nil {
			body.Add("if(", codenode.Not(nameConds), ")return false;")
		}
		body.Text("start=pos+1;count++;")
		body.Text("}")
		if maxParts, ok := formats.ReadNumberParam(params, "maxParts"); ok {
			body.Text("if(count>" + formats.FormatNumber(maxParts) + ")return false;")
		}
		if minParts, ok := formats.ReadNumberParam(params, "minParts"); ok {
			body.Text("if(count<" + formats.FormatNumber(minParts) + ")return false;")
		}
		body.Node(domainTld(whole, tld))
		if tldConds != nil {
			body.Add("if(", codenode.Not(tldConds), ")return false;")
		}
		body.Text("return true")
		return body.Done()
	})
}

// domainParts is the locals both decomposition blocks split whole into.
func domainParts(whole *codenode.Accessor) (name, tld *codenode.Accessor) {
	return codenode.Element("name", whole), codenode.Element("tld", whole)
}

// domainNameLoop is the head of the loop over the labels before the last, name in turn, after `let count = <n>, `.
func domainNameLoop(ctx formats.EmitContext, whole, name *codenode.Accessor) *codenode.Node {
	return codenode.Code("start=0,pos", formats.Annotation(ctx, "number"), ",", name, formats.Annotation(ctx, "string"), ";while((pos=", whole,
		".indexOf('.',start))!==-1){", name, "=", whole, ".substring(start,pos);")
}

func hyphenEdge(name *codenode.Accessor) *codenode.Node {
	return codenode.Code("if(", name, ".startsWith('-')||", name, ".endsWith('-'))")
}

// domainTld declares tld, the last label, once the name loop is over.
func domainTld(whole, tld *codenode.Accessor) *codenode.Node {
	return codenode.Code("const ", tld, "=", whole, ".substring(start);")
}

// domainErrorsBlockFor never returns early, so every failing label or bound is reported.
// Its own `{ }` keeps the locals safe under email nesting and sibling fields.
// rootErrorType is "" from every caller today, since formatPath already names a bound.
func domainErrorsBlockFor(ctx formats.EmitContext, params map[string]any, v, path, errorsArr *codenode.Accessor, rootErrorType string) *codenode.Node {
	namesParams, _ := params["names"].(map[string]any)
	tldParams, _ := params["tld"].(map[string]any)

	whole := codenode.Element("s", v)
	name, tld := domainParts(whole)
	rootErrs := stringErrorStatements(ctx, params, whole, path, errorsArr, "domain", rootErrorType)
	nameErrs := stringErrorStatements(ctx, namesParams, name, path, errorsArr, "domain", jsquote.Double("label"))
	tldErrs := stringErrorStatements(ctx, tldParams, tld, path, errorsArr, "domain", jsquote.Double("tld"))

	var body codenode.Builder
	body.Add("{const ", whole, "=", v, ";")
	body.Node(rootErrs.FullStop())
	body.Add("let count=0,", domainNameLoop(ctx, whole, name))
	if !hasAllowedValues(namesParams) {
		body.Add(hyphenEdge(name), formatErrWithType(ctx, path, errorsArr, "domain", "hyphen", "'name'", jsquote.Double("label")), ";")
	}
	body.Node(nameErrs.FullStop())
	body.Text("start=pos+1;count++;")
	body.Text("}")
	body.Text("count++;")
	if maxParts, ok := formats.ReadNumberParam(params, "maxParts"); ok {
		body.Add("if(count>"+formats.FormatNumber(maxParts)+")",
			formatErrWithType(ctx, path, errorsArr, "domain", "maxParts", formats.FormatNumber(maxParts), rootErrorType), ";")
	}
	if minParts, ok := formats.ReadNumberParam(params, "minParts"); ok {
		body.Add("if(count<"+formats.FormatNumber(minParts)+")",
			formatErrWithType(ctx, path, errorsArr, "domain", "minParts", formats.FormatNumber(minParts), rootErrorType), ";")
	}
	body.Node(domainTld(whole, tld))
	body.Node(tldErrs.FullStop())
	body.Text("}")
	return body.Done()
}

// domainSubCheckExpr is the email emitter's domain half.
func domainSubCheckExpr(ctx formats.EmitContext, domainParams map[string]any, v *codenode.Accessor) *codenode.Node {
	if domainHasNames(domainParams) {
		return domainValidateExprFor(ctx, domainParams, v)
	}
	return stringConditions(ctx, domainParams, v)
}

// domainSubErrorsStmts is the errors twin of domainSubCheckExpr; errorTypeExpr tags the whole-domain errors.
func domainSubErrorsStmts(ctx formats.EmitContext, domainParams map[string]any, v, path, errorsArr *codenode.Accessor, errorTypeExpr string) *codenode.Node {
	if domainHasNames(domainParams) {
		return domainErrorsBlockFor(ctx, domainParams, v, path, errorsArr, errorTypeExpr)
	}
	return stringErrorStatements(ctx, domainParams, v, path, errorsArr, "domain", errorTypeExpr)
}
