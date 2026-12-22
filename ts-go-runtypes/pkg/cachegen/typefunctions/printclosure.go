package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/tsannotate"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

// factory is one entry's `function g_<key>(utl){…}`: it runs the hoisted lines once and returns the rt function.
type factory struct {
	key string
	// body is what `RTCompiledFnData.code` stores for the consumer's `new Function('utl', body)` reconstruction.
	body  *codenode.Node
	types ClosureTypes
}

// newFactory declares the inner fn, not a returned named expression: hoisted context fns self-call it on circular
// types, and an expression's name is bound only inside itself (ReferenceError).
// No `'use strict'` per factory: a copy would inflate every entry.
// key also names the inner fn, so stack traces show the cache key.
func newFactory(key string, lines []*codenode.Node, inner *codenode.Node, types ClosureTypes) factory {
	var body codenode.Builder
	if len(lines) > 0 {
		body.Node(codenode.Join(lines, ";\n"))
		body.Text(";")
	}
	body.Node(inner)
	if types.ReturnCast == nil {
		body.Text("return ", key)
	} else {
		body.Add("return ", codenode.Cast(textNode(key), types.ReturnCast, codenode.ThroughUnknown))
	}
	return factory{key: key, body: body.Done(), types: types}
}

func (fn factory) declaration() *codenode.Node {
	return codenode.Function(codenode.FunctionCode{
		Name: "g_" + fn.key, Params: []codenode.Param{{Name: "utl", Type: fn.types.Utl}}, Result: fn.types.Result, Body: fn.body,
	})
}

// slots prints the factory once; only its text and type names outlive this call.
func (fn factory) slots(mode constants.EmitMode) (codeArg, createRTFnArg string, typeNames []codenode.TypeName) {
	root := fn.body
	codeArg = "undefined"
	if mode.EmitsCode() {
		codeArg = quoteJS(JsText(fn.body.Src()))
	}
	createRTFnArg = "u"
	if mode.EmitsFactory() {
		root = fn.declaration()
		if mode.EmitsTypes() {
			createRTFnArg = tsannotate.EmittedFunction(TsText(root.Src()))
			typeNames = codenode.TypeNames(root)
		} else {
			createRTFnArg = JsText(root.Src())
		}
	}
	if factoryTreeHook != nil {
		factoryTreeHook(fn.key, root)
	}
	return codeArg, createRTFnArg, typeNames
}

// factoryTreeHook sees each entry's factory tree, its body alone in emitMode code, before its drop; nil in production.
var factoryTreeHook func(key string, root *codenode.Node)

// ClosureTypes are the factory's types, all nil in untyped output: its `utl` parameter's, the returned fn's, and what
// the inner fn is cast to, nil when it needs no cast.
type ClosureTypes struct {
	Utl        *codenode.TSType
	Result     *codenode.TSType
	ReturnCast *codenode.TSType
}
