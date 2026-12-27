// Package string holds the emitters for the string-format family: the StringFormat base plus UUID / IP / Domain
// / Email / URL / creditCard, each in its own file, each registering via init().
package string

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// stringFormatEmitter implements the format named "stringFormat", FormatString<P> in `@mionjs/run-types/formats`.
// Surface: maxLength, minLength, length, pattern, allowedChars, disallowedChars, allowedValues, disallowedValues.
// The value rewrite under the `transform` key is applied by the formatTransform RT-fn alone, never by
// validate / validationErrors.
type stringFormatEmitter struct{}

// formatName is the canonical FormatAnnotation.name the JS side registers under.
const formatName = "stringFormat"

func init() {
	formats.Register(stringFormatEmitter{})
}

func (stringFormatEmitter) Name() string {
	return formatName
}

func (stringFormatEmitter) Kind() reflection.ReflectionKind {
	return reflection.KindString
}

func (stringFormatEmitter) ErrorKeys() []string {
	return formats.ErrorKeyList("allowedChars", "allowedValues", "contentMediaType", "disallowedChars", "disallowedValues", "isRegex", "length", "maxLength", "minLength", "pattern")
}

// EmitValidateCheck returns nil with no active predicate, leaving the host its base-kind check.
func (stringFormatEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	params := annotation.Params
	if len(params) == 0 {
		return nil
	}
	return stringConditions(ctx, params, v)
}

// contentMediaTypeJSON is the one media type the parse check understands.
// JSON Schema's `contentMediaType` is open-ended; anything else is accepted and ignored, since it describes the
// payload rather than constraining the string.
const contentMediaTypeJSON = "application/json"

// jsonParseCheck decodes a declared base64 encoding first: per 2020-12, contentMediaType describes the DECODED content.
// `atob` throws on malformed base64, so the decode doubles as the encoding check.
func jsonParseCheck(ctx formats.EmitContext, params map[string]any, v *codenode.Accessor) *codenode.Node {
	text, key := codenode.Argument("s"), "plain"
	decoded := text.Node()
	if encoding, _ := params["contentEncoding"].(string); encoding == "base64" {
		decoded, key = codenode.Wrap("atob(", decoded, ")"), encoding
	}
	return formats.HoistCall(ctx, "okJson", key, formats.Param(ctx, text, "string"), v, func() *codenode.Node {
		return codenode.Code("try{JSON.parse(", decoded, ");return true}catch{return false}")
	})
}

// wantsJSONContent reports whether the params ask for the JSON parse check.
func wantsJSONContent(params map[string]any) bool {
	mediaType, _ := params["contentMediaType"].(string)
	return mediaType == contentMediaTypeJSON
}

// stringConditions also checks each domain / email part, as a sub-format over its own variable.
func stringConditions(ctx formats.EmitContext, params map[string]any, v *codenode.Accessor) *codenode.Node {
	// Checked against the statically knowable sibling bounds, whether or not a pattern is present.
	validateSampleBounds(ctx, params)
	checkGenerator(ctx, params)
	conditions := codenode.List{Separator: "&&"}
	// The content check leads: parse first, then the sibling string keywords.
	if wantsJSONContent(params) {
		conditions.Item("", jsonParseCheck(ctx, params, v), "")
	}
	addLengthConditions(&conditions, params, v, ctx)
	// `isRegex` routes to the pure-fn engine: whether a string COMPILES as a regex is not something a pattern can ask.
	if isRegex, _ := params["isRegex"].(bool); isRegex {
		conditions.Add(codenode.Atom(formats.PureFnAlias(ctx, purefnids.IsEcmaRegex), "(", v, ")"))
	}
	// `pattern` backs FormatAlpha / FormatNumeric and any FormatString carrying a registerFormatPattern result.
	if source, flags, ok := recoverPattern(params); ok {
		validatePatternSafety(ctx, params, source, flags)
		// A generator draws the mock instead of the pattern's samples, so only declared ones need checking.
		if samples := recoverSamples(params); len(samples) > 0 || !hasGenerator(params) {
			validateSamples(ctx, source, flags, samples)
		}
		conditions.Item("", emitPatternTest(ctx, source, flags, v), "")
	} else {
		reportUnrecoveredPattern(ctx, params)
	}
	if val, flags, ok := formats.ReadCharParam(params, "allowedChars"); ok {
		conditions.Item("", emitPatternTest(ctx, allowedCharsSource(val), flags, v), "")
	}
	if val, flags, ok := formats.ReadCharParam(params, "disallowedChars"); ok {
		conditions.Add(codenode.Not(emitPatternTest(ctx, disallowedCharsSource(val), flags, v)))
	}
	if vals, flags, ok := readValuesParam(params, "allowedValues"); ok {
		conditions.Item("", emitPatternTest(ctx, valuesSource(vals), flags, v), "")
	}
	if vals, flags, ok := readValuesParam(params, "disallowedValues"); ok {
		conditions.Add(codenode.Not(emitPatternTest(ctx, valuesSource(vals), flags, v)))
	}
	return conditions.Done()
}

// addLengthConditions counts CODE POINTS, JSON Schema's rule: '💩💩' is two, with a `.length` of 4.
// The count is never above `.length` nor below half of it, so only a `.length` in [N, 2N] pays for the exact count.
func addLengthConditions(conditions *codenode.List, params map[string]any, v *codenode.Accessor, ctx formats.EmitContext) {
	codePointLength := func() *codenode.Node { return formats.PureFnAlias(ctx, purefnids.CodePointLength) }
	if value, ok := formats.ReadNumberParam(params, "maxLength"); ok {
		bound := formats.FormatNumber(value)
		doubled := formats.FormatNumber(2 * value)
		conditions.Add(codenode.Group(v, ".length<="+bound+"||(", v, ".length<="+doubled+"&&", codePointLength(), "(", v, ")<="+bound+")"))
	}
	if value, ok := formats.ReadNumberParam(params, "minLength"); ok {
		bound := formats.FormatNumber(value)
		doubled := formats.FormatNumber(2 * value)
		conditions.Add(codenode.Group(v, ".length>="+bound+"&&(", v, ".length>="+doubled+"||", codePointLength(), "(", v, ")>="+bound+")"))
	}
	if value, ok := formats.ReadNumberParam(params, "length"); ok {
		bound := formats.FormatNumber(value)
		doubled := formats.FormatNumber(2 * value)
		conditions.Add(codenode.Group(v, ".length>="+bound+"&&", v, ".length<="+doubled+"&&", codePointLength(), "(", v, ")==="+bound))
	}
}

// readValuesParam reads a `{val: string[], ignoreCase?}` param object; typeid lowers the tuple to a []any of
// strings. An empty list answers ok=false.
func readValuesParam(params map[string]any, key string) (vals []string, flags string, ok bool) {
	obj, isMap := params[key].(map[string]any)
	if !isMap {
		return nil, "", false
	}
	rawVals, isArray := obj["val"].([]any)
	if !isArray {
		return nil, "", false
	}
	vals = make([]string, 0, len(rawVals))
	for _, item := range rawVals {
		if str, isString := item.(string); isString {
			vals = append(vals, str)
		}
	}
	if len(vals) == 0 {
		return nil, "", false
	}
	if ignore, _ := obj["ignoreCase"].(bool); ignore {
		flags = "i"
	}
	return vals, flags, true
}

// allowedCharsSource builds `^[<escaped chars>]+$`, so the value must consist entirely of the allowed characters.
func allowedCharsSource(val string) string {
	return "^[" + regexpEscape(val) + "]+$"
}

// disallowedCharsSource builds an unanchored `[<escaped chars>]`, matching if ANY disallowed char is present,
// which is why the validate condition negates it.
func disallowedCharsSource(val string) string {
	return "[" + regexpEscape(val) + "]"
}

// valuesSource builds `^(?:<esc v1>|<esc v2>…)$`, shared by allowedValues (asserted) and disallowedValues (negated).
func valuesSource(vals []string) string {
	escaped := make([]string, len(vals))
	for i, value := range vals {
		escaped[i] = regexpEscape(value)
	}
	return "^(?:" + strings.Join(escaped, "|") + ")$"
}

// addLengthErrors negates addLengthConditions and keeps its `.length` short-circuit.
func addLengthErrors(statements *codenode.Statements, ctx formats.EmitContext, params map[string]any, v, path, errorsArr *codenode.Accessor, expected, fmtName, errorTypeExpr string) {
	if isRegex, _ := params["isRegex"].(bool); isRegex {
		statements.Add("if(!", formats.PureFnAlias(ctx, purefnids.IsEcmaRegex), "(", v, "))",
			formatErrAs(ctx, expected, path, errorsArr, fmtName, "isRegex", "true", errorTypeExpr))
	}
	// Lazy, like the validate twin: registering the alias for a bound that never reads it leaves an unused lookup.
	codePointLength := func() *codenode.Node { return formats.PureFnAlias(ctx, purefnids.CodePointLength) }
	if value, ok := formats.ReadNumberParam(params, "maxLength"); ok {
		bound := formats.FormatNumber(value)
		doubled := formats.FormatNumber(2 * value)
		statements.Add("if(", v, ".length>"+bound+"&&(", v, ".length>"+doubled+"||", codePointLength(), "(", v, ")>"+bound+"))",
			formatErrAs(ctx, expected, path, errorsArr, fmtName, "maxLength", bound, errorTypeExpr))
	}
	if value, ok := formats.ReadNumberParam(params, "minLength"); ok {
		bound := formats.FormatNumber(value)
		doubled := formats.FormatNumber(2 * value)
		statements.Add("if(", v, ".length<"+bound+"||(", v, ".length<"+doubled+"&&", codePointLength(), "(", v, ")<"+bound+"))",
			formatErrAs(ctx, expected, path, errorsArr, fmtName, "minLength", bound, errorTypeExpr))
	}
	if value, ok := formats.ReadNumberParam(params, "length"); ok {
		bound := formats.FormatNumber(value)
		doubled := formats.FormatNumber(2 * value)
		statements.Add("if(", v, ".length<"+bound+"||", v, ".length>"+doubled+"||", codePointLength(), "(", v, ")!=="+bound+")",
			formatErrAs(ctx, expected, path, errorsArr, fmtName, "length", bound, errorTypeExpr))
	}
}

func (stringFormatEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, v, path, errorsArr *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	params := annotation.Params
	if len(params) == 0 {
		return nil
	}
	return stringErrorStatements(ctx, params, v, path, errorsArr, formatName, "")
}

// stringErrorStatements takes fmtName and errorTypeExpr (JS, or "") so a domain / email part can name itself.
func stringErrorStatements(ctx formats.EmitContext, params map[string]any, v, path, errorsArr *codenode.Accessor, fmtName, errorTypeExpr string) *codenode.Node {
	statements := codenode.Statements{}
	if wantsJSONContent(params) {
		statements.Add("if(", codenode.Not(jsonParseCheck(ctx, params, v)), ")",
			formatErrWithType(ctx, path, errorsArr, fmtName, "contentMediaType", strconv.Quote(contentMediaTypeJSON), errorTypeExpr))
	}
	addLengthErrors(&statements, ctx, params, v, path, errorsArr, "string", fmtName, errorTypeExpr)
	failure := func(param string) *codenode.Node {
		return formatErrWithType(ctx, path, errorsArr, fmtName, param, messageLiteral(params, param), errorTypeExpr)
	}
	if source, flags, ok := recoverPattern(params); ok {
		statements.Add("if(", codenode.Not(emitPatternTest(ctx, source, flags, v)), ")", failure("pattern"))
	} else {
		reportUnrecoveredPattern(ctx, params)
	}
	if val, flags, ok := formats.ReadCharParam(params, "allowedChars"); ok {
		statements.Add("if(", codenode.Not(emitPatternTest(ctx, allowedCharsSource(val), flags, v)), ")", failure("allowedChars"))
	}
	if val, flags, ok := formats.ReadCharParam(params, "disallowedChars"); ok {
		statements.Add("if(", emitPatternTest(ctx, disallowedCharsSource(val), flags, v), ")", failure("disallowedChars"))
	}
	if vals, flags, ok := readValuesParam(params, "allowedValues"); ok {
		statements.Add("if(", codenode.Not(emitPatternTest(ctx, valuesSource(vals), flags, v)), ")", failure("allowedValues"))
	}
	if vals, flags, ok := readValuesParam(params, "disallowedValues"); ok {
		statements.Add("if(", emitPatternTest(ctx, valuesSource(vals), flags, v), ")", failure("disallowedValues"))
	}
	return statements.Done()
}

func (stringFormatEmitter) EmitFormatTransform(annotation *reflection.FormatAnnotation, v *codenode.Accessor, _ formats.EmitContext) *codenode.Node {
	if annotation == nil {
		return nil
	}
	return formats.EmitStringTransform(annotation.Params, v)
}

// ValidateParams checks length mutual-exclusivity, the text limits, the value-set caps, the single-complex-param
// rule and the disallowed* mockSamples requirement, one message per violation (CodeFMTInvalidParams).
func (stringFormatEmitter) ValidateParams(annotation *reflection.FormatAnnotation) []string {
	if annotation == nil {
		return nil
	}
	params := annotation.Params
	var errs []string
	_, hasLength := formats.ReadNumberParam(params, "length")
	_, hasMax := formats.ReadNumberParam(params, "maxLength")
	_, hasMin := formats.ReadNumberParam(params, "minLength")
	if hasLength && (hasMax || hasMin) {
		errs = append(errs, "StringFormat: `length` cannot be combined with `maxLength` or `minLength`")
	}
	errs = append(errs, validateTextLimits(params, "StringFormat")...)
	if vals, _, ok := readValuesParam(params, "allowedValues"); ok && len(vals) > 100 {
		errs = append(errs, "StringFormat: `allowedValues` cannot have more than 100 values")
	}
	if vals, _, ok := readValuesParam(params, "disallowedValues"); ok && len(vals) > 100 {
		errs = append(errs, "StringFormat: `disallowedValues` cannot have more than 100 values")
	}
	complexCount := 0
	for _, key := range []string{"pattern", "allowedChars", "disallowedChars", "allowedValues", "disallowedValues"} {
		if _, present := params[key]; present {
			complexCount++
		}
	}
	if complexCount > 1 {
		errs = append(errs, "StringFormat: only one of [pattern, allowedChars, disallowedChars, allowedValues, disallowedValues] can be used at once")
	}
	// A disallowed set cannot be mocked from: it takes `mockSamples`, or a generator builds the mock instead
	// (formats.GeneratorProblems rejects having both).
	for _, key := range []string{"disallowedChars", "disallowedValues"} {
		if _, present := params[key]; present && !isEmptySet(params, key) && !hasGenerator(params) && !paramHasMockSamples(params, key) {
			errs = append(errs, "StringFormat: `"+key+"` requires `mockSamples` or a `generator`")
		}
	}
	errs = append(errs, formats.ValidateTransformParams(params, "StringFormat")...)
	return errs
}

// validateTextLimits checks the lengths and value sets every string-family format and its parts share.
func validateTextLimits(params map[string]any, label string) []string {
	messages := formats.ValidateCounts(params, label, "minLength", "maxLength", "length")
	for _, key := range []string{"allowedChars", "allowedValues", "disallowedChars", "disallowedValues"} {
		if isEmptySet(params, key) {
			messages = append(messages, label+": `"+key+"` is empty, so it checks nothing: fill it or leave it out")
		}
	}
	return messages
}

func isEmptySet(params map[string]any, key string) bool {
	set, _ := params[key].(map[string]any)
	list, isList := set["val"].([]any)
	return set["val"] == "" || isList && len(list) == 0
}

// paramHasMockSamples reports a non-empty `mockSamples`, either a char-set string or an array of samples.
func paramHasMockSamples(params map[string]any, key string) bool {
	obj, ok := params[key].(map[string]any)
	if !ok {
		return false
	}
	switch samples := obj["mockSamples"].(type) {
	case string:
		return samples != ""
	case []any:
		return len(samples) > 0
	}
	return false
}

// hasGenerator reports a mock `generator` param: the mock then draws from it, not from samples.
func hasGenerator(params map[string]any) bool {
	_, present := params["generator"]
	return present
}

// checkGenerator reports a mock generator the format cannot use (formats.GeneratorProblems).
func checkGenerator(ctx formats.EmitContext, params map[string]any) {
	name, present := params["generator"]
	if !present {
		return
	}
	if problems := formats.GeneratorProblems(name, params); len(problems) > 0 {
		ctx.EmitDiagnostic(diagnostics.CodeFMTGeneratorInvalid, generatorLabel(name), strings.Join(problems, "; "))
	}
}

// generatorLabel names a generator param in a message: the name, or the type text of an unreadable one.
func generatorLabel(name any) string {
	if text, ok := name.(string); ok {
		return text
	}
	if unrecovered, ok := name.(map[string]any); ok {
		if text, ok := unrecovered["unrecovered"].(string); ok {
			return text
		}
	}
	return "?"
}
