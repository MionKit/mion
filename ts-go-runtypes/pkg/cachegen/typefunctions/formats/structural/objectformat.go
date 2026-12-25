package structural

// formattedObject, key-count bounds and closedness. One emitter registered under every base kind that has data keys:
// objectLiteral (records too), the bare `object` keyword, a user class, and array / tuple, whose keys are the indexes.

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
	formats.Register(formattedObjectEmitter{kind: reflection.KindClass})
	formats.Register(formattedObjectEmitter{kind: reflection.KindArray})
	formats.Register(formattedObjectEmitter{kind: reflection.KindTuple})
}

func (formattedObjectEmitter) Name() string {
	return formattedObjectName
}

func (emitter formattedObjectEmitter) Kind() reflection.ReflectionKind {
	return emitter.kind
}

func (emitter formattedObjectEmitter) expected() string {
	if emitter.kind == reflection.KindArray || emitter.kind == reflection.KindTuple {
		return "array"
	}
	return "object"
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

// keyAllowTest allows a key matching a patternProperties source: per 2020-12 it is NOT additional.
// No allowed keys and no patterns yields the constant `false`, so only `{}` validates.
func keyAllowTest(ctx formats.EmitContext, params map[string]any, keys []string, key *codenode.Accessor) *codenode.Node {
	tests := codenode.List{Separator: " || "}
	if len(keys) > 0 {
		if len(keys) <= identityChainMaxKeys {
			for _, allowed := range keys {
				tests.Item("", key.Node(), " === "+jsquote.Single(allowed))
			}
		} else if keySet := formats.HoistConst(ctx, "ksObj", codenode.Text("new Set("+closedKeysLiteral(keys)+")")); keySet != nil {
			tests.Add(keySet, ".has(", key, ")")
		} else {
			tests.Add(closedKeysLiteral(keys)+".includes(", key, ")")
		}
	}
	if sources, ok := readStringListParam(params, "closedPatterns"); ok {
		for _, source := range sources {
			construct := codenode.Text("new RegExp(" + jsquote.Double(source) + ")")
			regex := formats.HoistConst(ctx, "reObj", construct)
			if regex == nil {
				regex = construct
			}
			tests.Add(regex, ".test(", key, ")")
		}
	}
	if test := tests.Done(); test != nil {
		return test
	}
	return codenode.False()
}

// objectWalkBody covers minProperties, maxProperties and `additionalProperties: false` in ONE sweep.
// `for…in` as in emitIndexSignatureValidate (validate.go): no `Object.keys` array, no `.every` callback per key.
func objectWalkBody(ctx formats.EmitContext, params map[string]any, object *codenode.Accessor) *codenode.Node {
	minValue, hasMin := formats.ReadNumberParam(params, "minProperties")
	maxValue, hasMax := formats.ReadNumberParam(params, "maxProperties")
	keys, hasClosed := readClosedKeys(params)
	if !hasMin && !hasMax && !hasClosed {
		return nil
	}
	needCount := hasMin || hasMax
	key := codenode.Key("k", object)
	var allowed *codenode.Node
	if hasClosed {
		allowed = keyAllowTest(ctx, params, keys, key)
	}
	if allowed.Value() == codenode.ValueFalse {
		empty := (!hasMin || minValue <= 0) && (!hasMax || maxValue >= 0)
		return codenode.Code(keyLoop(ctx, key, object, nil), "return false;return ", codenode.Constant(empty))
	}
	var body codenode.Builder
	if needCount {
		body.Text("let n = 0;")
	}
	body.Add(keyLoop(ctx, key, object, allowed), "{")
	if needCount {
		body.Text("n++;")
	}
	if hasClosed {
		body.Add("if (!(", allowed, ")) return false;")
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

// keyLoop is the head of a loop over object's keys, whose body reads key only in reader.
func keyLoop(ctx formats.EmitContext, key, object *codenode.Accessor, reader *codenode.Node) *codenode.Node {
	typed := ctx != nil && ctx.AnyType() != nil
	return codenode.Code("for (const ", codenode.Declared(key, reader, typed), " in ", object, ") ")
}

// hoistedWalkCall builds the closure over object once per factory, not per call; an IIFE without a context.
func hoistedWalkCall(ctx formats.EmitContext, prefix string, object *codenode.Accessor, body *codenode.Node, v *codenode.Accessor) *codenode.Node {
	function := codenode.Function(codenode.FunctionCode{Params: []codenode.Param{formats.AnyParam(ctx, object)}, Body: body})
	if fn := formats.HoistConst(ctx, prefix, function); fn != nil {
		return codenode.Code(fn, "(", v, ")")
	}
	return codenode.Code("((", object, ") => {", body, "})(", v, ")")
}

func objectWalkCall(ctx formats.EmitContext, params map[string]any, v *codenode.Accessor) *codenode.Node {
	object := codenode.Argument("o")
	body := objectWalkBody(ctx, params, object)
	if body == nil {
		return nil
	}
	return hoistedWalkCall(ctx, "okObj", object, body, v)
}

// countWalkCall counts alone, so the errors lane reports each bound under its own keyword.
// `for…in` allocates nothing, where `Object.keys(v).length` builds an array.
func countWalkCall(ctx formats.EmitContext, v *codenode.Accessor) *codenode.Node {
	object := codenode.Argument("o")
	body := codenode.Code("let n = 0;", keyLoop(ctx, codenode.Key("k", object), object, nil), "n++;return n")
	return hoistedWalkCall(ctx, "cntObj", object, body, v)
}

// closedWalkCall hoists the allowed-key sweep alone, for the errors lane's closedness statement.
func closedWalkCall(ctx formats.EmitContext, params map[string]any, v *codenode.Accessor) *codenode.Node {
	object := codenode.Argument("o")
	closed := map[string]any{"closed": params["closed"], "closedPatterns": params["closedPatterns"]}
	return hoistedWalkCall(ctx, "ckObj", object, objectWalkBody(ctx, closed, object), v)
}

func (formattedObjectEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil || len(annotation.Params) == 0 {
		return nil
	}
	return objectWalkCall(ctx, annotation.Params, v)
}

func (emitter formattedObjectEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, path *codenode.Node, errorsArr string, ctx formats.EmitContext) *codenode.Node {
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
		countCall = countWalkCall(ctx, v)
	}
	if hasMin && hasMax && ctx != nil {
		count := codenode.Text(ctx.NextLocalVar("cnt"))
		statements.Add("const ", count, " = ", countCall)
		countCall = count
	}
	if hasMin {
		statements.Add("if (", countCall, " < "+formats.FormatNumber(minValue)+") ", formats.FormatErrCall(ctx, path, errorsArr, emitter.expected(), formattedObjectName, "minProperties", formats.FormatNumber(minValue)))
	}
	if hasMax {
		statements.Add("if (", countCall, " > "+formats.FormatNumber(maxValue)+") ", formats.FormatErrCall(ctx, path, errorsArr, emitter.expected(), formattedObjectName, "maxProperties", formats.FormatNumber(maxValue)))
	}
	if _, ok := readClosedKeys(params); ok {
		statements.Add("if (!(", closedWalkCall(ctx, params, v), ")) ", formats.FormatErrCall(ctx, path, errorsArr, emitter.expected(), formattedObjectName, "closed", "true"))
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
