package typefunctions

import (
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// typed-unique-items: uniqueItems runs typed code from the item type, not the `unknown` pure fn, so it compiles statically.
// The key partitions values exactly as canonicalJson does, since a typed value holds its declared keys only.

// TypedUniqueItemsCheck is the typed form of the formatted collection's uniqueItems check; nil keeps the pure fn.
func (ctx *EmitContext) TypedUniqueItemsCheck(vλl string) *codenode.Node {
	// An untyped input can hold invalid items or undeclared keys, which only the pure fn's walk handles as Node does.
	if !ctx.Profile().TypedUniqueItems() || !ctx.TypedInput() || ctx.formatNode == nil {
		return nil
	}
	rt := ctx.formatNode
	switch rt.Kind {
	case reflection.KindArray:
		return typedUniqueArray(ctx, vλl, ctx.ResolveRef(rt.Child))
	case reflection.KindClass:
		switch rt.SubKind {
		case reflection.SubKindSet:
			return typedUniqueSet(ctx, vλl, setItemType(rt, ctx))
		case reflection.SubKindMap:
			keyType, valueType := mapKeyValueTypes(rt, ctx)
			return typedUniqueMap(ctx, vλl, ctx.ResolveRef(keyType), ctx.ResolveRef(valueType))
		}
		return nil
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol,
		reflection.KindBigInt, reflection.KindNull, reflection.KindUndefined, reflection.KindRegexp,
		reflection.KindLiteral, reflection.KindTemplateLiteral, reflection.KindProperty, reflection.KindMethod,
		reflection.KindFunction, reflection.KindParameter, reflection.KindPromise, reflection.KindTypeParameter,
		reflection.KindEnum, reflection.KindUnion, reflection.KindIntersection, reflection.KindTuple,
		reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindObjectLiteral,
		reflection.KindIndexSignature, reflection.KindPropertySignature, reflection.KindMethodSignature,
		reflection.KindInfer, reflection.KindCallSignature, reflection.KindRef:
		return nil
	}
	panic("unreachable")
}

// UniqueItemsHelperArg passes a typed Set or Map as an `unknown` copy of the same members (typed-set-as-unknown).
func (ctx *EmitContext) UniqueItemsHelperArg(vλl string) *codenode.Node {
	if !ctx.Profile().CopiesTypedCollectionsToUnknown() || !ctx.TypedInput() || ctx.formatNode == nil || ctx.formatNode.Kind != reflection.KindClass {
		return textNode(vλl)
	}
	ann := ctx.walker.tsAnn
	srcType := ann(": " + TypeRef(ctx.formatNode.ID))
	switch ctx.formatNode.SubKind {
	case reflection.SubKindSet:
		return textNode("((src" + srcType + ") => {const copy = new Set" + ann("<unknown>") + "();for (const member of src) copy.add(member);return copy;})(" + vλl + ")")
	case reflection.SubKindMap:
		return textNode("((src" + srcType + ") => {const copy = new Map" + ann("<unknown, unknown>") + "();for (const [key, value] of src) copy.set(key, value);return copy;})(" + vλl + ")")
	}
	return textNode(vλl)
}

// typedUniqueArray keys primitives by themselves, the SameValueZero partition the pure fn uses too.
func typedUniqueArray(ctx *EmitContext, vλl string, item *reflection.RunType) *codenode.Node {
	if item == nil {
		return nil
	}
	param := ctx.NextLocalVar("uk")
	key, ok := newUniqueKeyGen(ctx).key(item, param)
	if !ok {
		return nil
	}
	if key.atomic {
		return textNode("new Set(" + vλl + ").size === " + vλl + ".length")
	}
	return codenode.Wrap("new Set("+vλl+".map(("+param+typeAnn(ctx, item)+") => ", constantKey(key.expr), ")).size === "+vλl+".length")
}

// typedUniqueSet: primitive members are unique by construction, as the pure fn assumes.
func typedUniqueSet(ctx *EmitContext, vλl string, member *reflection.RunType) *codenode.Node {
	member = ctx.ResolveRef(member)
	if member == nil {
		return nil
	}
	param := ctx.NextLocalVar("uk")
	key, ok := newUniqueKeyGen(ctx).key(member, param)
	if !ok {
		return nil
	}
	if key.atomic {
		return textNode("true")
	}
	return codenode.Wrap("new Set(Array.from("+vλl+", ("+param+typeAnn(ctx, member)+") => ", constantKey(key.expr), ")).size === "+vλl+".size")
}

// typedUniqueMap: a primitive key makes its pair unique by construction; an object key keys the whole pair.
func typedUniqueMap(ctx *EmitContext, vλl string, keyType, valueType *reflection.RunType) *codenode.Node {
	if keyType == nil || valueType == nil {
		return nil
	}
	keyParam, valueParam := ctx.NextLocalVar("uk"), ctx.NextLocalVar("uv")
	gen := newUniqueKeyGen(ctx)
	keyKey, keyOk := gen.key(keyType, keyParam)
	if keyOk && keyKey.atomic {
		return textNode("true")
	}
	valueKey, valueOk := gen.key(valueType, valueParam)
	if !keyOk || !valueOk {
		return nil
	}
	pairType := ctx.walker.tsAnn(": [" + TypeRef(keyType.ID) + ", " + TypeRef(valueType.ID) + "]")
	var check codenode.Builder
	check.Text("new Set(Array.from(", vλl, ", ([", keyParam, ", ", valueParam, "]", pairType, ") => ")
	check.Node(constantKey(keyKey.expr))
	if valueKey.expr != nil {
		check.Text(" + '|' + ")
		check.Node(valueKey.expr)
	}
	check.Text(")).size === ", vλl, ".size")
	return check.Done()
}

// typeAnn types a key callback's parameter: emitted TS types every untyped parameter `any`, which scriptc runs dynamic.
func typeAnn(ctx *EmitContext, rt *reflection.RunType) string {
	return ctx.walker.tsAnn(": " + TypeRef(rt.ID))
}

// constantKey stands in for a key that never varies: every value of the type is the same entry.
func constantKey(key *codenode.Node) *codenode.Node {
	if key == nil {
		return textNode("''")
	}
	return key
}

// uniqueKeyGen builds a JS string expression that two values of one type share exactly when JSON calls them equal.
// No node is a type with one value (a literal), which adds nothing to its parent's key. Refused kinds keep the pure fn.
// atomic marks a type whose every value is a primitive, which a Set already compares by value.
type uniqueKeyGen struct {
	ctx      *EmitContext
	visiting map[string]bool
}

type uniqueKey struct {
	expr   *codenode.Node
	atomic bool
}

func newUniqueKeyGen(ctx *EmitContext) *uniqueKeyGen {
	return &uniqueKeyGen{ctx: ctx, visiting: map[string]bool{}}
}

// key is the walk's front door: it resolves refs and refuses a node already on the path.
func (gen *uniqueKeyGen) key(rt *reflection.RunType, value string) (uniqueKey, bool) {
	rt = gen.ctx.ResolveRef(rt)
	if rt == nil || (rt.ID != "" && gen.visiting[rt.ID]) {
		return uniqueKey{}, false
	}
	return gen.uniqueKeyVisitor(rt, value)
}

func (gen *uniqueKeyGen) uniqueKeyVisitor(rt *reflection.RunType, value string) (uniqueKey, bool) {
	switch rt.Kind {
	case reflection.KindString, reflection.KindTemplateLiteral:
		return uniqueKey{expr: textNode("JSON.stringify(" + value + ")"), atomic: true}, true
	case reflection.KindNumber, reflection.KindBigInt, reflection.KindBoolean:
		return uniqueKey{expr: textNode("String(" + value + ")"), atomic: true}, true
	case reflection.KindLiteral, reflection.KindNull, reflection.KindUndefined, reflection.KindVoid:
		return uniqueKey{atomic: true}, true
	case reflection.KindEnum:
		return uniqueKey{expr: typeofTaggedKey(value), atomic: true}, true
	case reflection.KindUnion:
		return gen.keyAtomicUnion(rt, value)
	case reflection.KindArray:
		return composite(gen.keyArray(rt, value))
	case reflection.KindTuple:
		return composite(gen.keyTuple(rt, value))
	case reflection.KindObjectLiteral:
		return composite(gen.keyObject(rt, value))
	case reflection.KindClass:
		return composite(gen.keyClass(rt, value))
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindObject, reflection.KindSymbol,
		reflection.KindRegexp, reflection.KindProperty, reflection.KindMethod, reflection.KindFunction,
		reflection.KindParameter, reflection.KindPromise, reflection.KindTypeParameter, reflection.KindIntersection,
		reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindIndexSignature,
		reflection.KindPropertySignature, reflection.KindMethodSignature, reflection.KindInfer,
		reflection.KindCallSignature:
		return uniqueKey{}, false
	}
	panic("unreachable")
}

func composite(expr *codenode.Node, ok bool) (uniqueKey, bool) {
	return uniqueKey{expr: expr}, ok
}

// typeofTaggedKey spells the `typeof` beside the value so `1`, `1n` and `'1'` stay apart, as canonicalJson does.
func typeofTaggedKey(value string) *codenode.Node {
	return textNode("(typeof " + value + " === 'string' ? JSON.stringify(" + value + ") : typeof " + value + " + ':' + String(" + value + "))")
}

// keyAtomicUnion keys a union of primitives; a union with any non-primitive member keeps the pure fn.
func (gen *uniqueKeyGen) keyAtomicUnion(rt *reflection.RunType, value string) (uniqueKey, bool) {
	if len(rt.Children) == 0 {
		return uniqueKey{}, false
	}
	gen.visiting[rt.ID] = true
	defer delete(gen.visiting, rt.ID)
	for _, member := range rt.Children {
		if key, ok := gen.key(member, value); !ok || !key.atomic {
			return uniqueKey{}, false
		}
	}
	return uniqueKey{expr: typeofTaggedKey(value), atomic: true}, true
}

func (gen *uniqueKeyGen) keyArray(rt *reflection.RunType, value string) (*codenode.Node, bool) {
	param := gen.ctx.NextLocalVar("uk")
	gen.visiting[rt.ID] = true
	itemKey, ok := gen.key(rt.Child, param)
	delete(gen.visiting, rt.ID)
	if !ok {
		return nil, false
	}
	if itemKey.expr == nil {
		return textNode("String(" + value + ".length)"), true
	}
	return codenode.Wrap("'[' + "+value+".map(("+param+typeAnn(gen.ctx, gen.ctx.ResolveRef(rt.Child))+") => ", itemKey.expr, ").join(',') + ']'"), true
}

// keyTuple keys a fixed tuple slot by slot; an optional or rest slot keeps the pure fn.
func (gen *uniqueKeyGen) keyTuple(rt *reflection.RunType, value string) (*codenode.Node, bool) {
	gen.visiting[rt.ID] = true
	defer delete(gen.visiting, rt.ID)
	parts := []*codenode.Node{}
	for i, child := range rt.Children {
		member := gen.ctx.ResolveRef(child)
		if member == nil || member.Kind != reflection.KindTupleMember || member.Optional || isRestTupleMember(member) {
			return nil, false
		}
		slot := gen.ctx.ResolveRef(member.Child)
		if slot == nil || slot.Kind == reflection.KindRest {
			return nil, false
		}
		part, ok := gen.key(slot, value+"["+strconv.Itoa(i)+"]")
		if !ok {
			return nil, false
		}
		parts = append(parts, part.expr)
	}
	return joinKeyParts("[", parts, "]"), true
}

// keyObject keys the declared properties in declaration order; an optional one marks whether it is set.
func (gen *uniqueKeyGen) keyObject(rt *reflection.RunType, value string) (*codenode.Node, bool) {
	gen.visiting[rt.ID] = true
	defer delete(gen.visiting, rt.ID)
	parts := []*codenode.Node{}
	for _, child := range objectMembers(rt) {
		member := gen.ctx.ResolveRef(child)
		if member == nil || member.IsStatic || isMethodMember(member.Kind) {
			continue
		}
		if (member.Kind != reflection.KindProperty && member.Kind != reflection.KindPropertySignature) ||
			reflection.IsSymbolKeyedName(member.Name) {
			return nil, false
		}
		access := propertyAccessor(value, member.Name, member.IsSafeName)
		childKey, ok := gen.key(member.Child, access)
		if !ok {
			return nil, false
		}
		part := childKey.expr
		if member.Optional {
			var optional codenode.Builder
			optional.Text("(", access, " === undefined ? '' : ")
			if part == nil {
				optional.Text("'+'")
			} else {
				optional.Text("'+' + ")
				optional.Node(part)
			}
			optional.Text(")")
			part = optional.Done()
		}
		parts = append(parts, part)
	}
	return joinKeyParts("{", parts, "}"), true
}

// keyClass keys a Date by time, a Set or Map by entries in order, as their JSON does; other classes keep the pure fn.
func (gen *uniqueKeyGen) keyClass(rt *reflection.RunType, value string) (*codenode.Node, bool) {
	switch rt.SubKind {
	case reflection.SubKindDate:
		return textNode("String(" + value + ".getTime())"), true
	case reflection.SubKindSet:
		return gen.keySet(rt, value)
	case reflection.SubKindMap:
		return gen.keyMap(rt, value)
	}
	return nil, false
}

func (gen *uniqueKeyGen) keySet(rt *reflection.RunType, value string) (*codenode.Node, bool) {
	member := gen.ctx.ResolveRef(setItemType(rt, gen.ctx))
	param := gen.ctx.NextLocalVar("uk")
	gen.visiting[rt.ID] = true
	memberKey, ok := gen.key(member, param)
	delete(gen.visiting, rt.ID)
	if !ok {
		return nil, false
	}
	if memberKey.expr == nil {
		return textNode("String(" + value + ".size)"), true
	}
	return codenode.Wrap("'[' + Array.from("+value+", ("+param+typeAnn(gen.ctx, member)+") => ", memberKey.expr, ").join(',') + ']'"), true
}

func (gen *uniqueKeyGen) keyMap(rt *reflection.RunType, value string) (*codenode.Node, bool) {
	keyType, valueType := mapKeyValueTypes(rt, gen.ctx)
	keyType, valueType = gen.ctx.ResolveRef(keyType), gen.ctx.ResolveRef(valueType)
	keyParam, valueParam := gen.ctx.NextLocalVar("uk"), gen.ctx.NextLocalVar("uv")
	gen.visiting[rt.ID] = true
	keyKey, keyOk := gen.key(keyType, keyParam)
	valueKey, valueOk := gen.key(valueType, valueParam)
	delete(gen.visiting, rt.ID)
	if !keyOk || !valueOk {
		return nil, false
	}
	pair := joinKeyParts("[", []*codenode.Node{keyKey.expr, valueKey.expr}, "]")
	if pair == nil {
		return textNode("String(" + value + ".size)"), true
	}
	pairType := gen.ctx.walker.tsAnn(": [" + TypeRef(keyType.ID) + ", " + TypeRef(valueType.ID) + "]")
	return codenode.Wrap("'[' + Array.from("+value+", (["+keyParam+", "+valueParam+"]"+pairType+") => ", pair, ").join(',') + ']'"), true
}

// joinKeyParts skips missing parts: a one-value slot adds nothing to the key.
func joinKeyParts(open string, parts []*codenode.Node, close string) *codenode.Node {
	kept := parts[:0:0]
	for _, part := range parts {
		if part != nil {
			kept = append(kept, part)
		}
	}
	if len(kept) == 0 {
		return nil
	}
	var key codenode.Builder
	key.Text("'", open, "' + ")
	for i, part := range kept {
		if i > 0 {
			key.Text(" + ',' + ")
		}
		key.Node(part)
	}
	key.Text(" + '", close, "'")
	return key.Done()
}
