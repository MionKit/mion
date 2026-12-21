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

func (domainEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, vλl string, ctx formats.EmitContext) *codenode.Node {
	if annotation != nil && domainHasNames(annotation.Params) {
		return domainValidateExprFor(ctx, annotation.Params, vλl)
	}
	if annotation != nil && domainHasIdna(annotation.Params) {
		return joinConditions(idnaCheckExpr(ctx, annotation.Params, vλl), allowedValuesCondition(ctx, annotation.Params, vλl))
	}
	return joinConditions(namedPatternValidate(ctx, annotation, vλl), allowedValuesCondition(ctx, annotation.Params, vλl))
}

func (domainEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, vλl, pathExpr, errorsArr string, ctx formats.EmitContext) *codenode.Node {
	if annotation != nil && domainHasNames(annotation.Params) {
		return domainErrorsBlockFor(ctx, annotation.Params, vλl, pathExpr, errorsArr, "")
	}
	if annotation != nil && domainHasIdna(annotation.Params) {
		return joinStatements(idnaErrorsBlock(ctx, annotation.Params, vλl, pathExpr, errorsArr),
			allowedValuesErrorStatement(ctx, annotation.Params, vλl, pathExpr, errorsArr))
	}
	return joinStatements(namedPatternErrors(ctx, annotation, vλl, pathExpr, errorsArr, "domain"),
		allowedValuesErrorStatement(ctx, annotation.Params, vλl, pathExpr, errorsArr))
}

// allowedValuesCondition serves the pattern and IDNA paths; the parts path gets allowedValues from stringConditions.
func allowedValuesCondition(ctx formats.EmitContext, params map[string]any, vλl string) *codenode.Node {
	vals, flags, ok := readValuesParam(params, "allowedValues")
	if !ok {
		return nil
	}
	return emitPatternTest(ctx, valuesSource(vals), flags, vλl)
}

func allowedValuesErrorStatement(ctx formats.EmitContext, params map[string]any, vλl, pathExpr, errorsArr string) *codenode.Node {
	condition := allowedValuesCondition(ctx, params, vλl)
	if condition == nil {
		return nil
	}
	return codenode.Wrap("if (!(", condition,
		")) "+formatErrWithType(pathExpr, errorsArr, "domain", "allowedValues", messageLiteral(params, "allowedValues"), ""))
}

func joinConditions(parts ...*codenode.Node) *codenode.Node { return codenode.Join(parts, " && ") }
func joinStatements(parts ...*codenode.Node) *codenode.Node { return codenode.Join(parts, ";") }

// EmitFormatTransform applies the declared `transform`; `{lowercase: true}` is the usual one for a domain.
func (domainEmitter) EmitFormatTransform(annotation *reflection.FormatAnnotation, vλl string, _ formats.EmitContext) string {
	if annotation == nil {
		return ""
	}
	return formats.EmitStringTransform(annotation.Params, vλl)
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
	errs = append(errs, partsBoundsWithoutNames(params, "FormatDomain")...)
	if value, ok := formats.ReadNumberParam(params, "maxLength"); ok && value > 253 {
		errs = append(errs, "FormatDomain: `maxLength` cannot be greater than 253")
	}
	if value, ok := formats.ReadNumberParam(params, "maxParts"); ok && value < 2 {
		errs = append(errs, "FormatDomain: `maxParts` cannot be less than 2")
	}
	if value, ok := formats.ReadNumberParam(params, "minParts"); ok && value < 2 {
		errs = append(errs, "FormatDomain: `minParts` cannot be less than 2")
	}
	errs = append(errs, formats.ValidateTransformParams(params, "FormatDomain")...)
	return errs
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
func idnaCall(ctx formats.EmitContext, params map[string]any, vλl string) *codenode.Node {
	return codenode.Wrap("", formats.PureFnAlias(ctx, purefnids.IsIdnHostname), "("+vλl+",{idn:"+jsBool(idnaAllowsUnicode(params))+"})")
}

func idnaCheckExpr(ctx formats.EmitContext, params map[string]any, vλl string) *codenode.Node {
	conditions := codenode.List{Separator: " && "}
	addLengthConditions(&conditions, params, vλl, ctx)
	conditions.Item("", idnaCall(ctx, params, vλl), "===''")
	return conditions.Done()
}

// idnaErrorsBlock: the IDNA path has FOUR ways to fail ('label', 'punycode', 'bidi', 'length') and the error
// names which in its `errorType`. One local, so the mode is computed once.
// A failing length bound folds in as 'length' rather than running the engine at all, and formatPath stays ['idna'].
func idnaErrorsBlock(ctx formats.EmitContext, params map[string]any, vλl, pathExpr, errorsArr string) *codenode.Node {
	mode := ctx.NextLocalVar("dnMode")
	init := modeWithinLength(ctx, params, vλl, idnaCall(ctx, params, vλl))
	errCall := formats.FormatErrCallWith(pathExpr, errorsArr, "string", "domain", "idna",
		jsBool(idnaAllowsUnicode(params)), formats.FormatErrorTypeProp(mode))
	return codenode.Wrap("{const "+mode+"=", init, ";if ("+mode+"!=='') "+errCall+";}")
}

// modeWithinLength runs the mode call only within the length bounds; outside them the mode is 'length'.
func modeWithinLength(ctx formats.EmitContext, params map[string]any, vλl string, modeCall *codenode.Node) *codenode.Node {
	conditions := codenode.List{Separator: " && "}
	addLengthConditions(&conditions, params, vλl, ctx)
	bounds := conditions.Done()
	if bounds == nil {
		return modeCall
	}
	var mode codenode.Builder
	mode.Text("(")
	mode.Node(bounds)
	mode.Text(") ? ")
	mode.Node(modeCall)
	mode.Text(" : 'length'")
	return mode.Done()
}

// hasAllowedValues drives skipping the hyphen-edge label check: an explicit value set already pins the labels.
func hasAllowedValues(params map[string]any) bool {
	if params == nil {
		return false
	}
	_, ok := params["allowedValues"].(map[string]any)
	return ok
}

// domainValidateExprFor builds the decomposition validate IIFE over valExpr, the whole value at the root or the
// domain substring when reached from email.
// The bound `s` and the loop locals are arrow-scoped, so the fixed names cannot collide across sibling or
// nested domain checks.
func domainValidateExprFor(ctx formats.EmitContext, params map[string]any, valExpr string) *codenode.Node {
	namesParams, _ := params["names"].(map[string]any)
	tldParams, _ := params["tld"].(map[string]any)

	rootConds := stringConditions(ctx, params, "s")
	nameConds := stringConditions(ctx, namesParams, "name")
	tldConds := stringConditions(ctx, tldParams, "tld")

	var b codenode.Builder
	b.Text("((s) => {")
	if rootConds != nil {
		b.Text("if (!(")
		b.Node(rootConds)
		b.Text(")) return false;")
	}
	b.Text("let count = 1, start = 0, pos, name;")
	b.Text("while ((pos = s.indexOf('.', start)) !== -1) {")
	b.Text("name = s.substring(start, pos);")
	if !hasAllowedValues(namesParams) {
		b.Text("if (name.startsWith('-') || name.endsWith('-')) return false;")
	}
	if nameConds != nil {
		b.Text("if (!(")
		b.Node(nameConds)
		b.Text(")) return false;")
	}
	b.Text("start = pos + 1; count++;")
	b.Text("}")
	if maxParts, ok := formats.ReadNumberParam(params, "maxParts"); ok {
		b.Text("if (count > " + formats.FormatNumber(maxParts) + ") return false;")
	}
	if minParts, ok := formats.ReadNumberParam(params, "minParts"); ok {
		b.Text("if (count < " + formats.FormatNumber(minParts) + ") return false;")
	}
	b.Text("const tld = s.substring(start);")
	if tldConds != nil {
		b.Text("if (!(")
		b.Node(tldConds)
		b.Text(")) return false;")
	}
	b.Text("return true;")
	b.Text("})(" + valExpr + ")")
	return b.Done()
}

// domainErrorsBlockFor builds the decomposition validationErrors block, accumulating rather than returning
// early, so every failing label or bound pushes onto errorsArr.
// count starts at 0 and is bumped once after the loop so it equals the segment count, labels plus tld.
// Its own `{ }` keeps the block locals scoped, which is what makes it safe under email nesting and sibling fields.
// Every part error names WHICH PART failed in its `errorType`: 'label' for a name label, 'tld' for the last one.
// The whole-name checks carry rootErrorType, "" from every caller today since formatPath already names a bound,
// kept as a parameter so a host can tag them.
func domainErrorsBlockFor(ctx formats.EmitContext, params map[string]any, valExpr, pathExpr, errorsArr, rootErrorType string) *codenode.Node {
	namesParams, _ := params["names"].(map[string]any)
	tldParams, _ := params["tld"].(map[string]any)

	rootErrs := stringErrorStatements(ctx, params, "s", pathExpr, errorsArr, "domain", rootErrorType)
	nameErrs := stringErrorStatements(ctx, namesParams, "name", pathExpr, errorsArr, "domain", jsquote.Double("label"))
	tldErrs := stringErrorStatements(ctx, tldParams, "tld", pathExpr, errorsArr, "domain", jsquote.Double("tld"))

	var b codenode.Builder
	b.Text("{const s = " + valExpr + ";")
	if rootErrs != nil {
		b.Node(rootErrs)
		b.Text(";")
	}
	b.Text("let count = 0, start = 0, pos, name;")
	b.Text("while ((pos = s.indexOf('.', start)) !== -1) {")
	b.Text("name = s.substring(start, pos);")
	if !hasAllowedValues(namesParams) {
		b.Text("if (name.startsWith('-') || name.endsWith('-')) " +
			formatErrWithType(pathExpr, errorsArr, "domain", "hyphen", "'name'", jsquote.Double("label")) + ";")
	}
	if nameErrs != nil {
		b.Node(nameErrs)
		b.Text(";")
	}
	b.Text("start = pos + 1; count++;")
	b.Text("}")
	b.Text("count++;")
	if maxParts, ok := formats.ReadNumberParam(params, "maxParts"); ok {
		b.Text("if (count > " + formats.FormatNumber(maxParts) + ") " +
			formatErrWithType(pathExpr, errorsArr, "domain", "maxParts", formats.FormatNumber(maxParts), rootErrorType) + ";")
	}
	if minParts, ok := formats.ReadNumberParam(params, "minParts"); ok {
		b.Text("if (count < " + formats.FormatNumber(minParts) + ") " +
			formatErrWithType(pathExpr, errorsArr, "domain", "minParts", formats.FormatNumber(minParts), rootErrorType) + ";")
	}
	b.Text("const tld = s.substring(start);")
	if tldErrs != nil {
		b.Node(tldErrs)
		b.Text(";")
	}
	b.Text("}")
	return b.Done()
}

// domainSubCheckExpr returns a domain validate EXPRESSION over valExpr, for the email emitter's domain half.
func domainSubCheckExpr(ctx formats.EmitContext, domainParams map[string]any, valExpr string) *codenode.Node {
	if domainHasNames(domainParams) {
		return domainValidateExprFor(ctx, domainParams, valExpr)
	}
	return stringConditions(ctx, domainParams, valExpr)
}

// domainSubErrorsStmts is the errors twin of domainSubCheckExpr; errorTypeExpr tags the whole-domain errors,
// "" today because the `domain` format name already says which half.
func domainSubErrorsStmts(ctx formats.EmitContext, domainParams map[string]any, valExpr, pathExpr, errorsArr, errorTypeExpr string) *codenode.Node {
	if domainHasNames(domainParams) {
		return domainErrorsBlockFor(ctx, domainParams, valExpr, pathExpr, errorsArr, errorTypeExpr)
	}
	return stringErrorStatements(ctx, domainParams, valExpr, pathExpr, errorsArr, "domain", errorTypeExpr)
}
