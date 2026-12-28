package structural

// formattedObject: key-count bounds and closedness, for every base kind with data keys (an array's are its indexes).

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
	return "[" + strings.Join(quoted, ",") + "]"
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
	tests := codenode.List{Separator: "||"}
	if len(keys) > 0 {
		if len(keys) <= identityChainMaxKeys {
			for _, allowed := range keys {
				tests.Item("", key.Node(), "==="+jsquote.Single(allowed))
			}
		} else {
			tests.Add(formats.HoistText(ctx, "ksObj", "new Set("+closedKeysLiteral(keys)+")"), ".has(", key, ")")
		}
	}
	if sources, ok := readStringListParam(params, "closedPatterns"); ok {
		for _, source := range sources {
			tests.Add(formats.HoistRegex(ctx, source, ""), ".test(", key, ")")
		}
	}
	if test := tests.Done(); test != nil {
		return test
	}
	return codenode.False()
}

// AllowedKeyCall tells whether `closed` lets key stand.
func AllowedKeyCall(ctx formats.EmitContext, params map[string]any, key *codenode.Node) *codenode.Node {
	name := codenode.Argument("k")
	rules := map[string]any{"closed": params["closed"], "closedPatterns": params["closedPatterns"]}
	return formats.HoistCall(ctx, "allowed", formats.ParamsKey(rules), formats.Param(ctx, name, "string"), key, func() *codenode.Node {
		return codenode.Code("return ", keyAllowTest(ctx, params, ClosedKeys(params), name))
	})
}

// ClosedKeys are the names `closed` lists.
func ClosedKeys(params map[string]any) []string {
	keys, _ := readClosedKeys(params)
	return keys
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
	var count *codenode.Node
	if needCount {
		body.Text("let n=0;")
		count = codenode.Code(countKey(ctx, key, object), ";")
	}
	body.Add(keyLoop(ctx, key, object, codenode.Code(count, allowed)), "{", count)
	if hasClosed {
		body.Add("if(", codenode.Not(allowed), ")return false;")
	}
	body.Text("}")
	if !needCount {
		body.Text("return true")
		return body.Done()
	}
	var bounds []string
	if hasMin {
		bounds = append(bounds, "n>="+formats.FormatNumber(minValue))
	}
	if hasMax {
		bounds = append(bounds, "n<="+formats.FormatNumber(maxValue))
	}
	body.Text("return ", strings.Join(bounds, "&&"))
	return body.Done()
}

// countKey skips an own `undefined` a restore wrote for a missing key.
func countKey(ctx formats.EmitContext, key, object *codenode.Accessor) *codenode.Node {
	tests := codenode.List{Separator: "&&"}
	for _, name := range unsetNames(ctx) {
		tests.Add(codenode.Group(key, "!=="+jsquote.Single(name)+"||", object.Member(name, true), "!==undefined"))
	}
	if test := tests.Done(); test != nil {
		return codenode.Code("if(", test.Ungrouped(), ")n++")
	}
	return codenode.Text("n++")
}

func unsetNames(ctx formats.EmitContext) []string {
	if typed, ok := ctx.(formats.UnsetNames); ok {
		return typed.UnsetNames()
	}
	return nil
}

// countedObject adds unset names to the hoist key, and takes `any`: `object` lacks names like __defineGetter__.
func countedObject(ctx formats.EmitContext, object *codenode.Accessor) (param codenode.Param, key string) {
	names := unsetNames(ctx)
	if len(names) == 0 {
		return formats.Param(ctx, object, "object"), ""
	}
	return formats.Param(ctx, object, "any"), strings.Join(names, ",")
}

// keyLoop is the head of a loop over object's keys, whose body reads key only in reader.
func keyLoop(ctx formats.EmitContext, key, object *codenode.Accessor, reader *codenode.Node) *codenode.Node {
	return codenode.Code("for(const ", codenode.Declared(key, reader, ctx.EmitsTypes()), " in ", object, ")")
}

func objectWalkCall(ctx formats.EmitContext, prefix string, params map[string]any, v *codenode.Accessor) *codenode.Node {
	object := codenode.Argument("o")
	param, names := countedObject(ctx, object)
	return formats.HoistCall(ctx, prefix, formats.ParamsKey(params)+names, param, v, func() *codenode.Node {
		return objectWalkBody(ctx, params, object)
	})
}

// countWalkCall counts alone, so the errors lane reports each bound under its own keyword.
// `for…in` allocates nothing, where `Object.keys(v).length` builds an array.
func countWalkCall(ctx formats.EmitContext, v *codenode.Accessor) *codenode.Node {
	object := codenode.Argument("o")
	param, names := countedObject(ctx, object)
	return formats.HoistCall(ctx, "cntObj", "count"+names, param, v, func() *codenode.Node {
		key := codenode.Key("k", object)
		count := countKey(ctx, key, object)
		return codenode.Code("let n=0;", keyLoop(ctx, key, object, count), count, ";return n")
	})
}

// closedWalkCall hoists the allowed-key sweep alone, for the errors lane's closedness statement.
func closedWalkCall(ctx formats.EmitContext, params map[string]any, v *codenode.Accessor) *codenode.Node {
	return objectWalkCall(ctx, "ckObj", map[string]any{"closed": params["closed"], "closedPatterns": params["closedPatterns"]}, v)
}

func (formattedObjectEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, v *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil || len(annotation.Params) == 0 {
		return nil
	}
	return objectWalkCall(ctx, "okObj", annotation.Params, v)
}

func (emitter formattedObjectEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, v, path, errorsArr *codenode.Accessor, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil || len(annotation.Params) == 0 {
		return nil
	}
	params := annotation.Params
	statements := codenode.Statements{}
	minValue, hasMin := formats.ReadNumberParam(params, "minProperties")
	maxValue, hasMax := formats.ReadNumberParam(params, "maxProperties")
	// One hoisted count fn shared by both bounds, or the prologue would carry two identical functions.
	var countCall *codenode.Node
	if hasMin || hasMax {
		countCall = countWalkCall(ctx, v)
	}
	if hasMin && hasMax {
		count := codenode.Text(ctx.NextLocalVar("cnt"))
		statements.Add("const ", count, "=", countCall)
		countCall = count
	}
	if hasMin {
		statements.Add("if(", countCall, "<"+formats.FormatNumber(minValue)+")", formats.FormatErrCall(ctx, path, errorsArr, emitter.expected(), formattedObjectName, "minProperties", formats.FormatNumber(minValue)))
	}
	if hasMax {
		statements.Add("if(", countCall, ">"+formats.FormatNumber(maxValue)+")", formats.FormatErrCall(ctx, path, errorsArr, emitter.expected(), formattedObjectName, "maxProperties", formats.FormatNumber(maxValue)))
	}
	if _, ok := readClosedKeys(params); ok {
		statements.Add("if(", codenode.Not(closedWalkCall(ctx, params, v)), ")", formats.FormatErrCall(ctx, path, errorsArr, emitter.expected(), formattedObjectName, "closed", "true"))
	}
	return statements.Done()
}

// ValidateParams reports bound contradictions at build time, the AOT twin of the JS-side validateParams.
func (formattedObjectEmitter) ValidateParams(annotation *reflection.FormatAnnotation) []string {
	if annotation == nil {
		return nil
	}
	return formats.ValidateCounts(annotation.Params, "FormattedObject", "minProperties", "maxProperties")
}
