package structural

// formattedObject, key-count bounds and closedness for JSON objects. One emitter registered under BOTH base
// kinds a JSON object projects as: objectLiteral, which covers records too, and the bare `object` keyword.

import (
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

const formattedObjectName = "formattedObject"

// identityChainMaxKeys: up to this many declared keys the allowed-key test is a chain of identity compares, with
// no hashing and nothing allocated; above it a hoisted Set wins on the O(1) lookup.
// Most JSON Schema objects declare a handful of properties, so the chain is the common case.
const identityChainMaxKeys = 8

type formattedObjectEmitter struct {
	kind reflection.ReflectionKind
}

func init() {
	formats.Register(formattedObjectEmitter{kind: reflection.KindObjectLiteral})
	formats.Register(formattedObjectEmitter{kind: reflection.KindObject})
}

func (formattedObjectEmitter) Name() string {
	return formattedObjectName
}

func (emitter formattedObjectEmitter) Kind() reflection.ReflectionKind {
	return emitter.kind
}

func (formattedObjectEmitter) ErrorKeys() []string {
	return formats.ErrorKeyList("closed", "maxProperties", "minProperties")
}

// readClosedKeys reads the `closed` param, the ALLOWED key list; an empty list allows no key at all.
// The JSON Schema translation emits it from the schema's own `properties`, it is never hand-authored.
func readClosedKeys(params map[string]any) ([]string, bool) {
	raw, present := params["closed"]
	if !present {
		return nil, false
	}
	rawList, isList := raw.([]any)
	if !isList {
		return nil, false
	}
	keys := make([]string, 0, len(rawList))
	for _, item := range rawList {
		if str, isString := item.(string); isString {
			keys = append(keys, str)
		}
	}
	return keys, true
}

func closedKeysLiteral(keys []string) string {
	quoted := make([]string, len(keys))
	for i, key := range keys {
		quoted[i] = jsquote.Single(key)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

// readStringListParam reads a string-tuple param.
func readStringListParam(params map[string]any, key string) ([]string, bool) {
	raw, present := params[key]
	if !present {
		return nil, false
	}
	rawList, isList := raw.([]any)
	if !isList {
		return nil, false
	}
	values := make([]string, 0, len(rawList))
	for _, item := range rawList {
		if str, isString := item.(string); isString {
			values = append(values, str)
		}
	}
	return values, len(values) > 0
}

// keyAllowTest decides whether key `keyVar` is allowed rather than additional: a declared key, or one matching a
// patternProperties source, since per 2020-12 a key matching a pattern is NOT additional.
// Everything reusable is hoisted into the factory prologue, so nothing is rebuilt per call or per key.
// No allowed keys and no patterns yields the constant `false`: every key is additional, so only `{}` validates.
func keyAllowTest(ctx formats.EmitContext, params map[string]any, keys []string, keyVar string) *codenode.Node {
	tests := codenode.List{Separator: " || "}
	if len(keys) > 0 {
		if len(keys) <= identityChainMaxKeys {
			for _, key := range keys {
				tests.Item(keyVar+" === "+jsquote.Single(key), nil, "")
			}
		} else if keySet := formats.HoistConst(ctx, "ksObj", codenode.Text("new Set("+closedKeysLiteral(keys)+")")); keySet != nil {
			tests.Item("", keySet, ".has("+keyVar+")")
		} else {
			tests.Item(closedKeysLiteral(keys)+".includes("+keyVar+")", nil, "")
		}
	}
	if sources, ok := readStringListParam(params, "closedPatterns"); ok {
		for _, source := range sources {
			construct := codenode.Text("new RegExp(" + jsquote.Double(source) + ")")
			regex := formats.HoistConst(ctx, "reObj", construct)
			if regex == nil {
				regex = construct
			}
			tests.Item("", regex, ".test("+keyVar+")")
		}
	}
	if test := tests.Done(); test != nil {
		return test
	}
	return codenode.Text("false")
}

// objectWalkBody builds ONE per-key sweep covering every object keyword at once: the count for minProperties /
// maxProperties and the allowed-key test for `additionalProperties: false`.
// One `for…in` with early returns, the shape emitIndexSignatureValidate uses (validate.go): no `Object.keys`
// array and no `.every` callback per key.
func objectWalkBody(ctx formats.EmitContext, params map[string]any, objVar string) *codenode.Node {
	minValue, hasMin := formats.ReadNumberParam(params, "minProperties")
	maxValue, hasMax := formats.ReadNumberParam(params, "maxProperties")
	keys, hasClosed := readClosedKeys(params)
	if !hasMin && !hasMax && !hasClosed {
		return nil
	}
	needCount := hasMin || hasMax
	var body codenode.Builder
	if needCount {
		body.Text("let n = 0;")
	}
	body.Text("for (const k in ", objVar, ") {")
	if needCount {
		body.Text("n++;")
	}
	if hasClosed {
		body.Text("if (!(")
		body.Node(keyAllowTest(ctx, params, keys, "k"))
		body.Text(")) return false;")
	}
	body.Text("}")
	if !needCount {
		body.Text("return true")
		return body.Done()
	}
	var bounds []string
	if hasMin {
		bounds = append(bounds, "n >= "+formats.FormatNumber(minValue))
	}
	if hasMax {
		bounds = append(bounds, "n <= "+formats.FormatNumber(maxValue))
	}
	body.Text("return ", strings.Join(bounds, " && "))
	return body.Done()
}

// hoistedWalkCall hoists `function(o){body}` under prefix and calls it on vλl; without a context it is an IIFE.
func hoistedWalkCall(ctx formats.EmitContext, prefix string, body *codenode.Node, vλl string) *codenode.Node {
	if fn := formats.HoistConst(ctx, prefix, codenode.Wrap("function(o){", body, "}")); fn != nil {
		return codenode.Wrap("", fn, "("+vλl+")")
	}
	return codenode.Wrap("((o) => {", body, "})("+vλl+")")
}

// objectWalkCall hoists the sweep into a factory-prologue function so the closure is built once per factory
// rather than once per validator call; without a context the same body runs as an IIFE.
func objectWalkCall(ctx formats.EmitContext, params map[string]any, vλl string) *codenode.Node {
	body := objectWalkBody(ctx, params, "o")
	if body == nil {
		return nil
	}
	return hoistedWalkCall(ctx, "okObj", body, vλl)
}

// countWalkCall hoists a bare key-count sweep: the errors lane needs the count on its own so each bound reports
// under its own keyword. `for…in` counting allocates nothing where `Object.keys(v).length` builds a throwaway
// array, the same trade countEnumKeys documents.
func countWalkCall(ctx formats.EmitContext, vλl string) *codenode.Node {
	return hoistedWalkCall(ctx, "cntObj", codenode.Text("let n = 0;for (const k in o) n++;return n"), vλl)
}

// closedWalkCall hoists the allowed-key sweep alone, for the errors lane's closedness statement.
func closedWalkCall(ctx formats.EmitContext, params map[string]any, keys []string, vλl string) *codenode.Node {
	body := codenode.Wrap("for (const k in o) {if (!(", keyAllowTest(ctx, params, keys, "k"), ")) return false;}return true")
	return hoistedWalkCall(ctx, "ckObj", body, vλl)
}

func (formattedObjectEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, vλl string, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil || len(annotation.Params) == 0 {
		return nil
	}
	return objectWalkCall(ctx, annotation.Params, vλl)
}

func (formattedObjectEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, vλl, pathExpr, errorsArr string, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil || len(annotation.Params) == 0 {
		return nil
	}
	params := annotation.Params
	statements := codenode.List{Separator: ";"}
	minValue, hasMin := formats.ReadNumberParam(params, "minProperties")
	maxValue, hasMax := formats.ReadNumberParam(params, "maxProperties")
	// One hoisted count fn shared by both bounds, or the prologue would carry two identical functions.
	var countCall *codenode.Node
	if hasMin || hasMax {
		countCall = countWalkCall(ctx, vλl)
	}
	if hasMin {
		statements.Item("if (", countCall, " < "+formats.FormatNumber(minValue)+") "+formats.FormatErrCall(pathExpr, errorsArr, "object", formattedObjectName, "minProperties", formats.FormatNumber(minValue)))
	}
	if hasMax {
		statements.Item("if (", countCall, " > "+formats.FormatNumber(maxValue)+") "+formats.FormatErrCall(pathExpr, errorsArr, "object", formattedObjectName, "maxProperties", formats.FormatNumber(maxValue)))
	}
	if keys, ok := readClosedKeys(params); ok {
		statements.Item("if (!(", closedWalkCall(ctx, params, keys, vλl), ")) "+formats.FormatErrCall(pathExpr, errorsArr, "object", formattedObjectName, "closed", "true"))
	}
	return statements.Done()
}

// ValidateParams reports bound contradictions at build time, the AOT twin of the JS-side validateParams.
func (formattedObjectEmitter) ValidateParams(annotation *reflection.FormatAnnotation) []string {
	if annotation == nil {
		return nil
	}
	params := annotation.Params
	var errs []string
	maxValue, hasMax := formats.ReadNumberParam(params, "maxProperties")
	minValue, hasMin := formats.ReadNumberParam(params, "minProperties")
	if hasMax && hasMin && maxValue < minValue {
		errs = append(errs, "FormattedObject: `maxProperties` cannot be less than `minProperties`")
	}
	return errs
}
