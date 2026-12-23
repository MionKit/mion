package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/tsannotate"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
)

// newUtl is the leaf for every factory's parameter, the runtime's helpers: one per tree, read through nothing else.
func newUtl() *codenode.Accessor { return codenode.Argument("utl") }

// factory is one entry's `function g_<key>(utl){…}`: it runs the hoisted lines once and returns the rt function.
type factory struct {
	key string
	utl *codenode.Accessor
	// body is what `RTCompiledFnData.code` stores for the consumer's `new Function('utl', body)` reconstruction.
	body  *codenode.Node
	types ClosureTypes
}

// newFactory declares the inner fn: hoisted context fns self-call it, and a named expression binds only inside itself.
// No `'use strict'` per factory: a copy would inflate every entry.
// utl is the leaf the lines and inner read the factory's parameter through, nil when none does.
// key also names the inner fn, so stack traces show the cache key.
func newFactory(key string, utl *codenode.Accessor, lines []*codenode.Node, inner *codenode.Node, types ClosureTypes) factory {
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
	if utl == nil {
		utl = newUtl()
	}
	return factory{key: key, utl: utl, body: body.Done(), types: types}
}

func (fn factory) declaration() *codenode.Node {
	utl := codenode.Param{Local: fn.utl, Type: fn.types.Utl}
	utl.Unread = utl.Type != nil && !codenode.ReadsLocal(fn.body, fn.utl)
	return codenode.Function(codenode.FunctionCode{
		Name: "g_" + fn.key, Params: []codenode.Param{utl}, Result: fn.types.Result, Body: fn.body,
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

// ClosureTypes are all nil in untyped output; ReturnCast is what the inner fn is cast to, nil when it needs no cast.
type ClosureTypes struct {
	Utl        *codenode.TSType
	Result     *codenode.TSType
	ReturnCast *codenode.TSType
}
