// Package structural holds the emitters for the structural format families: formattedArray (array/tuple base),
// formattedObject (object literal / record plus the bare `object` keyword) and the formattedSet / formattedMap
// pair in collectionformat.go. They are the first formats whose base is not a primitive: the JSON Schema door
// lowers uniqueItems / maxItems / minProperties / maxProperties / additionalProperties: false onto them, and the
// intersection collapse lifts the brand off the base as it does the negation sentinel.
package structural

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

const formattedArrayName = "formattedArray"

// formattedArrayEmitter implements the "formattedArray" family: minItems / maxItems and uniqueItems (2020-12
// deep equality). The schema door usually spells minItems as a padded tuple, but the params stay supported so
// the brand is total.
// Registered under BOTH array-shaped base kinds, because a prefixItems schema with uniqueItems brands a tuple.
type formattedArrayEmitter struct {
	kind reflection.ReflectionKind
}

func init() {
	formats.Register(formattedArrayEmitter{kind: reflection.KindArray})
	formats.Register(formattedArrayEmitter{kind: reflection.KindTuple})
}

func (formattedArrayEmitter) Name() string {
	return formattedArrayName
}

func (emitter formattedArrayEmitter) Kind() reflection.ReflectionKind {
	return emitter.kind
}

// uniqueItemsCheck is 2020-12 uniqueItems: JSON equality, so 0 and -0 collide, object key order is ignored, array order counts.
// A per-family pure fn builds the canonicalisation closure ONCE per module; entries unique by construction skip it.
// A nil ctx (direct emitter tests) gets one IIFE: `for…of` walks an array, Set and Map alike, so no copy per family.
func uniqueItemsCheck(ctx formats.EmitContext, vλl, pureFnID string) *codenode.Node {
	arg := codenode.Text(vλl)
	if typed, ok := ctx.(formats.TypedUniqueItems); ok {
		if check := typed.TypedUniqueItemsCheck(vλl); check != nil {
			return check
		}
		arg = typed.UniqueItemsHelperArg(vλl)
	}
	if ctx != nil {
		return codenode.Wrap(ctx.UsePureFn(pureFnID)+"(", arg, ")")
	}
	return codenode.Text("((a) => {const seen = new Set();const refs = new Map();" +
		"const nonData = (x) => typeof x === 'function' || typeof x === 'symbol' || x instanceof RegExp || x instanceof Promise || " +
		"x instanceof ArrayBuffer || ArrayBuffer.isView(x) || Object.prototype.toString.call(x) === '[object SharedArrayBuffer]';" +
		"const canon = (x) => {" +
		"if (nonData(x)) {if (!refs.has(x)) refs.set(x, refs.size);return 'ref:' + refs.get(x);}" +
		"if (x === null || typeof x !== 'object') return typeof x === 'string' ? JSON.stringify(x) : typeof x + ':' + String(x);" +
		"if (Array.isArray(x)) return '[' + x.map(canon).join(',') + ']';" +
		"if (x instanceof Date) return canon(x.toJSON());" +
		"if (x instanceof Map || x instanceof Set) return canon(Array.from(x));" +
		"return '{' + Object.keys(x).sort().filter((k) => x[k] !== undefined && !nonData(x[k])).map((k) => JSON.stringify(k) + ':' + canon(x[k])).join(',') + '}';};" +
		"for (const item of a) {const key = canon(item);if (seen.has(key)) return false;seen.add(key);}return true;})(" + vλl + ")")
}

// lengthConditions is the validate half of the count bounds shared by the three collection families; lenExpr is
// `v.length` for an array or tuple and `v.size` for a Set or Map.
func lengthConditions(params map[string]any, lenExpr string) []string {
	var conditions []string
	if value, ok := formats.ReadNumberParam(params, "minItems"); ok {
		conditions = append(conditions, lenExpr+" >= "+formats.FormatNumber(value))
	}
	if value, ok := formats.ReadNumberParam(params, "maxItems"); ok {
		conditions = append(conditions, lenExpr+" <= "+formats.FormatNumber(value))
	}
	return conditions
}

// lengthErrorStatements is the errors twin of lengthConditions: one canonical error per violated bound.
func lengthErrorStatements(params map[string]any, lenExpr, pathExpr, errorsArr, expected, fmtName string) []string {
	var statements []string
	if value, ok := formats.ReadNumberParam(params, "minItems"); ok {
		statements = append(statements,
			"if ("+lenExpr+" < "+formats.FormatNumber(value)+") "+formats.FormatErrCall(pathExpr, errorsArr, expected, fmtName, "minItems", formats.FormatNumber(value)))
	}
	if value, ok := formats.ReadNumberParam(params, "maxItems"); ok {
		statements = append(statements,
			"if ("+lenExpr+" > "+formats.FormatNumber(value)+") "+formats.FormatErrCall(pathExpr, errorsArr, expected, fmtName, "maxItems", formats.FormatNumber(value)))
	}
	return statements
}

// boundsContradiction is the build-time `maxItems < minItems` check shared by the collection families;
// `publicName` is the type-first wrapper the diagnostic names.
func boundsContradiction(params map[string]any, publicName string) []string {
	maxValue, hasMax := formats.ReadNumberParam(params, "maxItems")
	minValue, hasMin := formats.ReadNumberParam(params, "minItems")
	if hasMax && hasMin && maxValue < minValue {
		return []string{publicName + ": `maxItems` cannot be less than `minItems`"}
	}
	return nil
}

// collectionValidateCheck is the count bounds, then the uniqueItems check, joined with ` && `.
func collectionValidateCheck(annotation *reflection.FormatAnnotation, vλl, lenExpr, pureFnID string, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil || len(annotation.Params) == 0 {
		return nil
	}
	params := annotation.Params
	conditions := lengthConditions(params, lenExpr)
	var check codenode.Builder
	check.Text(strings.Join(conditions, " && "))
	if unique, _ := formats.ReadBoolParam(params, "uniqueItems"); unique {
		if len(conditions) > 0 {
			check.Text(" && ")
		}
		check.Node(uniqueItemsCheck(ctx, vλl, pureFnID))
	}
	return check.Done()
}

// collectionErrorsCheck is the errors twin of collectionValidateCheck, statements joined with `;`.
func collectionErrorsCheck(annotation *reflection.FormatAnnotation, vλl, lenExpr, pathExpr, errorsArr, expected, fmtName,
	pureFnID string, ctx formats.EmitContext) *codenode.Node {
	if annotation == nil || len(annotation.Params) == 0 {
		return nil
	}
	params := annotation.Params
	statements := lengthErrorStatements(params, lenExpr, pathExpr, errorsArr, expected, fmtName)
	var check codenode.Builder
	check.Text(strings.Join(statements, ";"))
	if unique, _ := formats.ReadBoolParam(params, "uniqueItems"); unique {
		if len(statements) > 0 {
			check.Text(";")
		}
		check.Text("if (!(")
		check.Node(uniqueItemsCheck(ctx, vλl, pureFnID))
		check.Text(")) ", formats.FormatErrCall(pathExpr, errorsArr, expected, fmtName, "uniqueItems", "true"))
	}
	return check.Done()
}

func (emitter formattedArrayEmitter) EmitValidateCheck(annotation *reflection.FormatAnnotation, vλl string, ctx formats.EmitContext) string {
	return emitter.EmitValidateCheckNode(annotation, vλl, ctx).Src()
}

func (emitter formattedArrayEmitter) EmitValidationErrorsCheck(annotation *reflection.FormatAnnotation, vλl, pathExpr, errorsArr string, ctx formats.EmitContext) string {
	return emitter.EmitValidationErrorsCheckNode(annotation, vλl, pathExpr, errorsArr, ctx).Src()
}

func (formattedArrayEmitter) EmitValidateCheckNode(annotation *reflection.FormatAnnotation, vλl string, ctx formats.EmitContext) *codenode.Node {
	return collectionValidateCheck(annotation, vλl, vλl+".length", purefnids.UniqueArrayItems, ctx)
}

func (formattedArrayEmitter) EmitValidationErrorsCheckNode(annotation *reflection.FormatAnnotation, vλl, pathExpr, errorsArr string,
	ctx formats.EmitContext) *codenode.Node {
	return collectionErrorsCheck(annotation, vλl, vλl+".length", pathExpr, errorsArr, "array", formattedArrayName,
		purefnids.UniqueArrayItems, ctx)
}

// ValidateParams reports bound contradictions at build time, the AOT twin of the JS-side validateParams.
func (formattedArrayEmitter) ValidateParams(annotation *reflection.FormatAnnotation) []string {
	if annotation == nil {
		return nil
	}
	return boundsContradiction(annotation.Params, "FormattedArray")
}
