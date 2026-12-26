package typefunctions

import (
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
	body *codenode.Node
}

// newFactory declares the inner fn: hoisted context fns self-call it, and a named expression binds only inside itself.
// No `'use strict'` per factory: a copy would inflate every entry.
// inner is named by key, so stack traces show the cache key.
func newFactory(key string, utl *codenode.Accessor, lines []*codenode.Node, inner *codenode.Node) factory {
	name := inner.FunctionCode().Name
	var body codenode.Builder
	if len(lines) > 0 {
		body.Node(codenode.Join(lines, ";"))
		body.Text(";")
	}
	body.Node(inner)
	body.Add("return ", name)
	return factory{key: key, utl: utl, body: body.Done()}
}

// declaration writes no type: the entry's FnTypeEntry types utl, and nothing reads the result's.
func (fn factory) declaration(typed bool) *codenode.Node {
	return codenode.Function(codenode.FunctionCode{
		Name: codenode.FunctionName("g_" + fn.key), Params: []codenode.Param{{Local: fn.utl, TypedByContext: typed}}, Body: fn.body,
	})
}

// slots prints the factory once; only its text and type names outlive this call.
func (fn factory) slots(mode constants.EmitMode) (codeArg, createRTFnArg string, typeNames []codenode.TypeName) {
	root := fn.body
	var code string
	createRTFnArg = "u"
	if mode.EmitsFactory() {
		root = fn.declaration(mode.EmitsTypes())
	}
	switch {
	case mode.EmitsTypes():
		createRTFnArg, typeNames = codenode.PrintAs(root, codenode.TS)
		code = fn.body.Src()
	case mode.EmitsFactory():
		// A factory's body never ends in `;`, so it prints the same here as alone.
		createRTFnArg, code = codenode.PrintWithBody(root)
	default:
		code = root.Src()
	}
	codeArg = "undefined"
	if mode.EmitsCode() {
		codeArg = quoteJS(code)
	}
	if factoryTreeHook != nil {
		factoryTreeHook(fn.key, root)
	}
	return codeArg, createRTFnArg, typeNames
}

// factoryTreeHook sees each entry's factory tree, its body alone in emitMode code, before its drop; nil in production.
var factoryTreeHook func(key string, root *codenode.Node)
