package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// typed-unique-items: uniqueItems runs typed code from the item type, not the `unknown` pure fn, so it compiles statically.
// The key partitions values exactly as canonicalJson does, since a typed value holds its declared keys only.

// TypedUniqueItemsCheck is the typed form of the formatted collection's uniqueItems check; nil keeps the pure fn.
//
//mion:every-kind TestKindHelpers_EveryKindHasARow
func (ctx *EmitContext) TypedUniqueItemsCheck(v *codenode.Accessor) *codenode.Node {
	// An untyped input can hold invalid items or undeclared keys, which only the pure fn's walk handles as Node does.
	if !ctx.Profile().TypedUniqueItems() || !ctx.TypedInput() || ctx.formatNode == nil {
		return nil
	}
	rt := ctx.formatNode
	switch rt.Kind {
	case reflection.KindArray:
		return typedUniqueArray(ctx, v, ctx.ResolveRef(rt.Child))
	case reflection.KindClass:
		switch rt.SubKind {
		case reflection.SubKindSet:
			return typedUniqueSet(ctx, v, setItemType(rt, ctx))
		case reflection.SubKindMap:
			keyType, valueType := mapKeyValueTypes(rt, ctx)
			return typedUniqueMap(ctx, v, ctx.ResolveRef(keyType), ctx.ResolveRef(valueType))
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
func (ctx *EmitContext) UniqueItemsHelperArg(v *codenode.Accessor) *codenode.Node {
	if !ctx.Profile().CopiesTypedCollectionsToUnknown() || !ctx.TypedInput() || ctx.formatNode == nil || ctx.formatNode.Kind != reflection.KindClass {
		return v.Node()
	}
	unknown := ctx.walker.ts().only(typeUnknown)
	source := codenode.Argument("src")
	copyWith := func(body *codenode.Node) *codenode.Node {
		param := codenode.Param{Local: source, Type: ctx.valueType(ctx.formatNode)}
		return formats.HoistCall(ctx, "asUnknown", ctx.formatNode.ID, param, v, func() *codenode.Node { return body })
	}
	switch ctx.formatNode.SubKind {
	case reflection.SubKindSet:
		return copyWith(codenode.Code("const copy=new Set", codenode.TypeArguments(unknown), "();for(const member of ", source, ")copy.add(member);return copy"))
	case reflection.SubKindMap:
		return copyWith(codenode.Code("const copy=new Map", codenode.TypeArguments(unknown, unknown), "();for(const[key,value]of ", source, ")copy.set(key,value);return copy"))
	}
	return v.Node()
}

// typedUniqueArray keys primitives by themselves, the SameValueZero partition the pure fn uses too.
func typedUniqueArray(ctx *EmitContext, v *codenode.Accessor, item *reflection.RunType) *codenode.Node {
	if item == nil {
		return nil
	}
	param := ctx.element("uk", nil)
	key, ok := newUniqueKeyGen(ctx).key(item, param)
	if !ok {
		return nil
	}
	if key.atomic {
		return codenode.Code("new Set(", v, ").size===", v, ".length")
	}
	return codenode.Code("new Set(", v, ".map(", arrowOf(codenode.Param{Local: param, Type: ctx.valueType(item)}, constantKey(key.expr)), ")).size===", v, ".length")
}

// typedUniqueSet: primitive members are unique by construction, as the pure fn assumes.
func typedUniqueSet(ctx *EmitContext, v *codenode.Accessor, member *reflection.RunType) *codenode.Node {
	member = ctx.ResolveRef(member)
	if member == nil {
		return nil
	}
	param := ctx.element("uk", nil)
	key, ok := newUniqueKeyGen(ctx).key(member, param)
	if !ok {
		return nil
	}
	if key.atomic {
		return codenode.True()
	}
	return codenode.Code("new Set(Array.from(", v, ",", arrowOf(codenode.Param{Local: param, Type: ctx.valueType(member)}, constantKey(key.expr)), ")).size===", v, ".size")
}

// typedUniqueMap: a primitive key makes its pair unique by construction; an object key keys the whole pair.
func typedUniqueMap(ctx *EmitContext, v *codenode.Accessor, keyType, valueType *reflection.RunType) *codenode.Node {
	if keyType == nil || valueType == nil {
		return nil
	}
	keyParam, valueParam := ctx.element("uk", nil), ctx.element("uv", nil)
	gen := newUniqueKeyGen(ctx)
	keyKey, keyOk := gen.key(keyType, keyParam)
	if keyOk && keyKey.atomic {
		return codenode.True()
	}
	valueKey, valueOk := gen.key(valueType, valueParam)
	if !keyOk || !valueOk {
		return nil
	}
	pair := constantKey(keyKey.expr)
	if valueKey.expr != nil {
		pair = codenode.Code(pair, "+'|'+", valueKey.expr)
	}
	return codenode.Code("new Set(Array.from(", v, ",", arrowOf(pairParam(ctx, keyType, valueType, keyParam, valueParam), pair), ")).size===", v, ".size")
}

// pairParam types a Map callback's `[key,value]`, else emitted TS makes it `any`, which scriptc runs dynamic.
func pairParam(ctx *EmitContext, keyType, valueType *reflection.RunType, key, value *codenode.Accessor) codenode.Param {
	of := codenode.TupleType(codenode.TSItem{Type: ctx.valueType(keyType)}, codenode.TSItem{Type: ctx.valueType(valueType)})
	return codenode.Param{Pattern: []*codenode.Accessor{key, value}, Type: of}
}

func arrowOf(param codenode.Param, result *codenode.Node) *codenode.Node {
	return codenode.Function(codenode.FunctionCode{Form: codenode.ArrowForm, Params: []codenode.Param{param}, Body: result, Returns: true})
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
	repeats  *reflection.RepeatTracker
}

type uniqueKey struct {
	expr   *codenode.Node
	atomic bool
}

func newUniqueKeyGen(ctx *EmitContext) *uniqueKeyGen {
	return &uniqueKeyGen{ctx: ctx, visiting: map[string]bool{}, repeats: reflection.NewRepeatTracker(nil)}
}

// key refuses a node already on the path, or a large one the key already holds.
func (gen *uniqueKeyGen) key(rt *reflection.RunType, value *codenode.Accessor) (uniqueKey, bool) {
	rt = gen.ctx.ResolveRef(rt)
	if rt == nil || (rt.ID != "" && gen.visiting[rt.ID]) || gen.repeats.MustRefer(rt.ID) {
		return uniqueKey{}, false
	}
	mark := gen.repeats.Open()
	key, ok := gen.uniqueKeyVisitor(rt, value)
	gen.repeats.Close(rt.ID, mark)
	return key, ok
}

//mion:visitor TestUniqueKeyGen_KeysOrRefusesEachKind
func (gen *uniqueKeyGen) uniqueKeyVisitor(rt *reflection.RunType, value *codenode.Accessor) (uniqueKey, bool) {
	switch rt.Kind {
	case reflection.KindString, reflection.KindTemplateLiteral:
		return uniqueKey{expr: codenode.Wrap("JSON.stringify(", value.Node(), ")"), atomic: true}, true
	case reflection.KindNumber, reflection.KindBigInt, reflection.KindBoolean:
		return uniqueKey{expr: codenode.Wrap("String(", value.Node(), ")"), atomic: true}, true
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
func typeofTaggedKey(value *codenode.Accessor) *codenode.Node {
	return codenode.Code("(typeof ", value, "==='string'?JSON.stringify(", value, "):typeof ", value, "+':'+String(", value, "))")
}

// keyAtomicUnion keys a union of primitives; a union with any non-primitive member keeps the pure fn.
func (gen *uniqueKeyGen) keyAtomicUnion(rt *reflection.RunType, value *codenode.Accessor) (uniqueKey, bool) {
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

func (gen *uniqueKeyGen) keyArray(rt *reflection.RunType, value *codenode.Accessor) (*codenode.Node, bool) {
	param := gen.ctx.element("uk", nil)
	gen.visiting[rt.ID] = true
	itemKey, ok := gen.key(rt.Child, param)
	delete(gen.visiting, rt.ID)
	if !ok {
		return nil, false
	}
	if itemKey.expr == nil {
		return codenode.Wrap("String(", value.Node(), ".length)"), true
	}
	return codenode.Code("'['+", value, ".map(", arrowOf(codenode.Param{Local: param, Type: gen.ctx.valueType(gen.ctx.ResolveRef(rt.Child))}, itemKey.expr), ").join(',')+']'"), true
}

// keyTuple keys a fixed tuple slot by slot; an optional or rest slot keeps the pure fn.
func (gen *uniqueKeyGen) keyTuple(rt *reflection.RunType, value *codenode.Accessor) (*codenode.Node, bool) {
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
		part, ok := gen.key(slot, value.At(i))
		if !ok {
			return nil, false
		}
		parts = append(parts, part.expr)
	}
	return joinKeyParts("[", parts, "]"), true
}

// keyObject keys the declared properties in declaration order; an optional one marks whether it is set.
func (gen *uniqueKeyGen) keyObject(rt *reflection.RunType, value *codenode.Accessor) (*codenode.Node, bool) {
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
		access := value.Member(member.Name, member.IsSafeName)
		childKey, ok := gen.key(member.Child, access)
		if !ok {
			return nil, false
		}
		part := childKey.expr
		if member.Optional {
			present := textNode("'+'")
			if part != nil {
				present = codenode.Wrap("'+'+", part, "")
			}
			absent := codenode.Wrap("", access.Node(), "===undefined")
			if isEnumerabilityGuarded(member) {
				absent = codenode.Code(codenode.Not(propertyIsEnumerableGuard(value, member.Name)), "||", absent)
			}
			part = codenode.Group(absent, "?'':", present)
		}
		parts = append(parts, part)
	}
	return joinKeyParts("{", parts, "}"), true
}

// keyClass keys a Date by time, a Set or Map by entries in order, as their JSON does; other classes keep the pure fn.
func (gen *uniqueKeyGen) keyClass(rt *reflection.RunType, value *codenode.Accessor) (*codenode.Node, bool) {
	switch rt.SubKind {
	case reflection.SubKindDate:
		return codenode.Wrap("String(", value.Node(), ".getTime())"), true
	case reflection.SubKindSet:
		return gen.keySet(rt, value)
	case reflection.SubKindMap:
		return gen.keyMap(rt, value)
	}
	return nil, false
}

func (gen *uniqueKeyGen) keySet(rt *reflection.RunType, value *codenode.Accessor) (*codenode.Node, bool) {
	member := gen.ctx.ResolveRef(setItemType(rt, gen.ctx))
	param := gen.ctx.element("uk", nil)
	gen.visiting[rt.ID] = true
	memberKey, ok := gen.key(member, param)
	delete(gen.visiting, rt.ID)
	if !ok {
		return nil, false
	}
	if memberKey.expr == nil {
		return codenode.Wrap("String(", value.Node(), ".size)"), true
	}
	return codenode.Code("'['+Array.from(", value, ",", arrowOf(codenode.Param{Local: param, Type: gen.ctx.valueType(member)}, memberKey.expr), ").join(',')+']'"), true
}

func (gen *uniqueKeyGen) keyMap(rt *reflection.RunType, value *codenode.Accessor) (*codenode.Node, bool) {
	keyType, valueType := mapKeyValueTypes(rt, gen.ctx)
	keyType, valueType = gen.ctx.ResolveRef(keyType), gen.ctx.ResolveRef(valueType)
	keyParam, valueParam := gen.ctx.element("uk", nil), gen.ctx.element("uv", nil)
	gen.visiting[rt.ID] = true
	keyKey, keyOk := gen.key(keyType, keyParam)
	valueKey, valueOk := gen.key(valueType, valueParam)
	delete(gen.visiting, rt.ID)
	if !keyOk || !valueOk {
		return nil, false
	}
	pair := joinKeyParts("[", []*codenode.Node{keyKey.expr, valueKey.expr}, "]")
	if pair == nil {
		return codenode.Wrap("String(", value.Node(), ".size)"), true
	}
	return codenode.Code("'['+Array.from(", value, ",", arrowOf(pairParam(gen.ctx, keyType, valueType, keyParam, valueParam), pair), ").join(',')+']'"), true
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
	key.Text("'", open, "'+")
	for i, part := range kept {
		if i > 0 {
			key.Text("+','+")
		}
		key.Node(part)
	}
	key.Text("+'", close, "'")
	return key.Done()
}
