package typefunctions

import (
	"maps"
	"slices"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
)

// declarations are one function's hoisted lines, in registration order: that is their output order.
type declarations struct {
	ordered []*codenode.Declaration
	byName  map[string]*codenode.Declaration
	// byKey finds a line by what it is built from, for sites that need the same one.
	byKey map[string]*codenode.Declaration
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

// rewind drops the lines after the first count ones: the code that asked for them is not used.
func (declared *declarations) rewind(count int) {
	dropped := declared.ordered[count:]
	declared.ordered = declared.ordered[:count]
	for _, declaration := range dropped {
		delete(declared.byName, declaration.Name())
	}
	maps.DeleteFunc(declared.byKey, func(_ string, declaration *codenode.Declaration) bool { return slices.Contains(dropped, declaration) })
}

func (declared *declarations) get(name string) *codenode.Declaration {
	return declared.byName[name]
}

// addShared is add for a line later uses of key find with shared. An empty key shares nothing.
func (declared *declarations) addShared(key string, declaration *codenode.Declaration) *codenode.Declaration {
	declaration = declared.add(declaration)
	if key == "" {
		return declaration
	}
	if declared.byKey == nil {
		declared.byKey = map[string]*codenode.Declaration{}
	}
	declared.byKey[key] = declaration
	return declaration
}

func (declared *declarations) shared(key string) *codenode.Declaration {
	return declared.byKey[key]
}

// shareKey keeps the lines of two prefixes apart; an empty key stays empty.
func shareKey(prefix, key string) string {
	if key == "" {
		return ""
	}
	return prefix + ":" + key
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

// hoistKeyList types the list: TypeScript refuses an empty untyped one read in a nested function.
func (ctx *EmitContext) hoistKeyList(name string, keys []string) *codenode.Node {
	declaration := codenode.Const(name, textNode(arrayToJSLiteral(keys))).Typed(ctx.walker.ts().only(typeString.Array()))
	return ctx.walker.declarations.add(declaration).Reference()
}

// Hoist is formats.EmitContext's: hoist under a fresh name, once per key.
func (ctx *EmitContext) Hoist(prefix, key string, build func() *codenode.Node) *codenode.Node {
	declared, lineKey := &ctx.walker.declarations, shareKey(prefix, key)
	if known := declared.shared(lineKey); known != nil {
		return known.Reference()
	}
	value := build()
	if value == nil {
		return nil
	}
	return declared.addShared(lineKey, codenode.Const(ctx.NextLocalVar(prefix), value)).Reference()
}

func (ctx *EmitContext) hoistRegex(source string) *codenode.Node {
	return formats.HoistRegex(ctx, source, "")
}

// hoistEpochSlot declares a class serializer's slot; epoch is when it was last read.
func (ctx *EmitContext) hoistEpochSlot(name string) (slot, epoch *codenode.Node) {
	if slot = ctx.hoisted(name); slot != nil {
		return slot, ctx.hoisted(name + "_ep")
	}
	declared := &ctx.walker.declarations
	slot = declared.add(codenode.Let(name, nil).Typed(ctx.AnyType())).Reference()
	return slot, declared.add(codenode.Let(name+"_ep", textNode("-1"))).Reference()
}
