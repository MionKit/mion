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

// newFactory: the inner fn is a hoisted DECLARATION, not a returned named function expression. The hoisted lines may
// hold context fns (Walker.createFnInContext) that self-call the inner fn on circular types, and a named
// function expression binds its name only inside itself (ReferenceError at runtime).
// `'use strict';` is NOT emitted per factory: it lives at module top (module.go's
// validateFactoryPreambleLines) and propagates lexically, so a per-factory copy would inflate every entry.
// key also names the inner fn, so stack traces show the cache key.
func newFactory(key string, lines []*codenode.Node, inner *codenode.Node, types ClosureTypes) factory {
	var body codenode.Builder
	if len(lines) > 0 {
		body.Node(codenode.Join(lines, ";\n"))
		body.Text(";")
	}
	body.Node(inner)
	body.Text("return ", key, types.ReturnCast)
	return factory{key: key, body: body.Done(), types: types}
}

func (fn factory) declaration() *codenode.Node {
	return codenode.Wrap("function g_"+fn.key+"(utl"+fn.types.Utl+")"+fn.types.Result+"{", fn.body, "}")
}

// slots prints the factory once; only the text outlives this call.
// The code string is always plain JS; the factory keeps its TS annotations only in emitMode ts.
func (fn factory) slots(mode constants.EmitMode) (codeArg, createRTFnArg string) {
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
		} else {
			createRTFnArg = JsText(root.Src())
		}
	}
	if factoryTreeHook != nil {
		factoryTreeHook(fn.key, root)
	}
	return codeArg, createRTFnArg
}

// factoryTreeHook sees each entry's factory tree, its body alone in emitMode code, before its drop; nil in production.
var factoryTreeHook func(key string, root *codenode.Node)

// ClosureTypes are the factory's TS-only annotations, tsMark spans: the `utl` parameter type and the returned fn type.
type ClosureTypes struct {
	Utl        string
	Result     string
	ReturnCast string
}
