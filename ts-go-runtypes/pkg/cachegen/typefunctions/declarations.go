package typefunctions

import "github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"

// declarations are one function's hoisted lines, in registration order: that is their output order.
type declarations struct {
	ordered []*codenode.Declaration
	byName  map[string]*codenode.Declaration
}

// add keeps the first line declared under a name.
func (declared *declarations) add(declaration *codenode.Declaration) *codenode.Declaration {
	name := declaration.Name()
	if known := declared.byName[name]; known != nil {
		return known
	}
	if declared.byName == nil {
		declared.byName = map[string]*codenode.Declaration{}
	}
	declared.byName[name] = declaration
	declared.ordered = append(declared.ordered, declaration)
	return declaration
}

func (declared *declarations) get(name string) *codenode.Declaration {
	return declared.byName[name]
}

// hoisted is nil when no line is declared under name.
func (ctx *EmitContext) hoisted(name string) *codenode.Node {
	if declaration := ctx.walker.declarations.get(name); declaration != nil {
		return declaration.Reference()
	}
	return nil
}

// hoist adds `const name = value` to the factory's prologue, run once per factory.
func (ctx *EmitContext) hoist(name string, value *codenode.Node) *codenode.Node {
	return ctx.walker.declarations.add(codenode.Const(name, value)).Reference()
}

// hoistOnce is hoist for a fixed value shared by every use of name.
func (ctx *EmitContext) hoistOnce(name, value string) *codenode.Node {
	if reference := ctx.hoisted(name); reference != nil {
		return reference
	}
	return ctx.hoist(name, textNode(value))
}

// hoistKeyList is hoistOnce for a list of keys, typed: TypeScript refuses an empty untyped list read in a nested function.
func (ctx *EmitContext) hoistKeyList(name string, keys []string) *codenode.Node {
	declaration := codenode.Const(name, textNode(arrayToJSLiteral(keys))).Typed(ctx.walker.ts().only(typeString.Array()))
	return ctx.walker.declarations.add(declaration).Reference()
}

// HoistConst is hoist under a fresh name.
func (ctx *EmitContext) HoistConst(prefix string, value *codenode.Node) *codenode.Node {
	return ctx.hoist(ctx.NextLocalVar(prefix), value)
}

// hoistRegex compiles a pattern once per factory; quotedSource is its JS string literal.
func (ctx *EmitContext) hoistRegex(prefix, quotedSource string) *codenode.Node {
	return ctx.HoistConst(prefix, textNode("new RegExp("+quotedSource+")"))
}

// hoistEpochSlot declares a class serializer's slot, `let name, name_ep = -1`; second is the epoch it was read at.
func (ctx *EmitContext) hoistEpochSlot(name string) (first, second *codenode.Node) {
	declaration := ctx.walker.declarations.get(name)
	if declaration == nil {
		declaration = ctx.walker.declarations.add(codenode.LetPair(name, name+"_ep", textNode("-1")).Typed(ctx.AnyType()))
	}
	return declaration.Reference(), declaration.Second()
}
