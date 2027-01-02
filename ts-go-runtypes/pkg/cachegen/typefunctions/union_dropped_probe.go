package typefunctions

import (
	"slices"
	"strconv"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// union_dropped_probe.go tests a value for keys that one type would drop and another keep. It reads key names only:
// a validator at every level would cost twice as much per level.

// dropsKeyOf tests v for data that other declares and one does not; nil when there is never any.
func dropsKeyOf(one, other *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	return dropsWalkOf(ctx, one.ID+":"+other.ID).visit(one, other, v)
}

// mayDropKeyOf: a value of both types may hold a key that only other declares.
func mayDropKeyOf(one, other *reflection.RunType, ctx *EmitContext) bool {
	pair := one.ID + ":" + other.ID
	if may, known := ctx.walker.factsLookup(factMayDropKey, pair); known {
		return may
	}
	may := mayAccept(one, other, ctx, 0) && dropsWalkOf(ctx, "").visit(one, other, codenode.Argument("v")) != nil
	ctx.walker.factsStore(factMayDropKey, pair, may)
	return may
}

// losesTo tests that v fits other, which keeps a key one drops and drops none one keeps.
func losesTo(one, other *reflection.RunType, ctx *EmitContext, v *codenode.Accessor) *codenode.Node {
	drops := dropsKeyOf(one, other, ctx, v)
	if drops == nil {
		return nil
	}
	return allOf(drops, codenode.Not(dropsKeyOf(other, one, ctx, v)), unionMemberValidateCheck(other, ctx, v))
}

// dropsWalk visits each pair of types once and gives it its own function: types that share parts double per level inline.
type dropsWalk struct {
	ctx *EmitContext
	// entry keys the functions: what a recursive pair leaves out depends on where the walk began. Empty writes none.
	entry string
	// seen is the function of each pair. A pair met again below itself has none yet: no key is looked for there.
	seen map[[2]string]*codenode.Node
}

func dropsWalkOf(ctx *EmitContext, entry string) dropsWalk {
	return dropsWalk{ctx: ctx, entry: entry, seen: map[[2]string]*codenode.Node{}}
}

func (walk dropsWalk) visit(one, other *reflection.RunType, v *codenode.Accessor) *codenode.Node {
	one, other = walk.ctx.ResolveRef(one), walk.ctx.ResolveRef(other)
	if one == nil || other == nil || one.ID == other.ID {
		return nil
	}
	pair := [2]string{one.ID, other.ID}
	function, met := walk.seen[pair]
	if !met {
		walk.seen[pair] = nil
		function = walk.functionOf(one, other)
		walk.seen[pair] = function
	}
	if function == nil {
		return nil
	}
	return codenode.Atom(function, "(", v, ")")
}

func (walk dropsWalk) functionOf(one, other *reflection.RunType) *codenode.Node {
	value := codenode.Argument("v")
	if walk.entry == "" {
		return walk.dropsVisitor(one, other, value)
	}
	return walk.ctx.Hoist("drops", walk.entry+":"+one.ID+":"+other.ID, func() *codenode.Node {
		test := walk.dropsVisitor(one, other, value)
		if test == nil {
			return nil
		}
		return codenode.Function(codenode.FunctionCode{Params: []codenode.Param{{Local: value, Type: walk.ctx.AnyType()}}, Body: codenode.Code("return ", test)})
	})
}

// dropsVisitor answers by one's kind, each case for a value other accepts too.
//
//mion:visitor TestDropsKeyOf_EveryKindHasARow
func (walk dropsWalk) dropsVisitor(one, other *reflection.RunType, v *codenode.Accessor) *codenode.Node {
	switch one.Kind {
	case reflection.KindArray, reflection.KindTuple:
		return walk.armsOf(one, other, v, func() *codenode.Node { return walk.listDrops(one, other, v) })
	case reflection.KindObjectLiteral, reflection.KindClass:
		return walk.armsOf(one, other, v, func() *codenode.Node {
			if one.SubKind != reflection.SubKindNone {
				return walk.builtinDrops(one, other, v)
			}
			return walk.objectDrops(one, other, v)
		})
	case reflection.KindUnion:
		return walk.everyArmDrops(one, other, v)
	// Written whole, with no keys, no data of its own, or resolved before a value is written.
	case reflection.KindAny, reflection.KindUnknown, reflection.KindObject, reflection.KindString, reflection.KindNumber,
		reflection.KindBoolean, reflection.KindBigInt, reflection.KindNull, reflection.KindUndefined, reflection.KindVoid,
		reflection.KindLiteral, reflection.KindTemplateLiteral, reflection.KindEnum, reflection.KindNever, reflection.KindSymbol, reflection.KindRegexp, reflection.KindFunction, reflection.KindPromise,
		reflection.KindMethod, reflection.KindMethodSignature, reflection.KindCallSignature, reflection.KindProperty,
		reflection.KindPropertySignature, reflection.KindIndexSignature, reflection.KindTupleMember, reflection.KindParameter,
		reflection.KindRest, reflection.KindEnumMember, reflection.KindIntersection, reflection.KindTypeParameter,
		reflection.KindInfer, reflection.KindRef:
		return nil
	}
	panic("unreachable")
}

// armsOf asks drops of other, or one of each arm.
func (walk dropsWalk) armsOf(one, other *reflection.RunType, v *codenode.Accessor, drops func() *codenode.Node) *codenode.Node {
	if other.Kind != reflection.KindUnion {
		return drops()
	}
	var tests []*codenode.Node
	for _, arm := range other.Children {
		tests = append(tests, walk.visit(one, arm, v))
	}
	return anyTest(tests)
}

// everyArmDrops skips the arms no value with keys other declares fits: a list or a builtin beside an object.
func (walk dropsWalk) everyArmDrops(one, other *reflection.RunType, v *codenode.Accessor) *codenode.Node {
	var tests []*codenode.Node
	isObject := isObjectLikeKind(other.Kind) && other.SubKind == reflection.SubKindNone
	for _, ref := range one.Children {
		arm := walk.ctx.ResolveRef(ref)
		if valueKinds(arm, walk.ctx)&(jsonObject|jsonArray) == 0 || !mayAccept(arm, other, walk.ctx, 0) ||
			isObject && (arm.Kind == reflection.KindArray || arm.Kind == reflection.KindTuple || arm.SubKind != reflection.SubKindNone) {
			continue
		}
		test := walk.visit(arm, other, v)
		if test == nil {
			return nil
		}
		tests = append(tests, codenode.Group(test))
	}
	return allOf(tests...)
}

// listDrops looks at each slot of a tuple, and at every item of a list or a rest.
func (walk dropsWalk) listDrops(one, other *reflection.RunType, v *codenode.Accessor) *codenode.Node {
	var tests []*codenode.Node
	last := max(len(one.Children), len(other.Children), 1) - 1
	for i := 0; i <= last; i++ {
		mine, mineRepeats := walk.itemAt(one, i)
		against, repeats := walk.itemAt(other, i)
		// Items of no shared value: only a shorter list fits both.
		if mine == nil || against == nil || !mayAccept(mine, against, walk.ctx, 0) {
			continue
		}
		switch {
		case i < last || !mineRepeats || !repeats:
			tests = append(tests, walk.visit(mine, against, v.At(i)))
		case i == 0:
			tests = append(tests, walk.some(mine, against, v.Node()))
		default:
			tests = append(tests, walk.some(mine, against, codenode.Code(v, ".slice("+strconv.Itoa(i)+")")))
		}
	}
	anyItem := anyTest(tests)
	if anyItem == nil {
		return nil
	}
	return allOf(isArray(v), codenode.Group(anyItem))
}

// itemAt is the type of item i, nil for none, and whether every later item has it too.
func (walk dropsWalk) itemAt(list *reflection.RunType, i int) (item *reflection.RunType, repeats bool) {
	if reflection.IsAnyValue(list) {
		return list, true
	}
	if list.Kind == reflection.KindArray {
		return list.Child, true
	}
	if list.Kind != reflection.KindTuple || len(list.Children) == 0 {
		return nil, false
	}
	slot := walk.ctx.ResolveRef(list.Children[min(i, len(list.Children)-1)])
	repeats = isRestTupleMember(slot)
	if i >= len(list.Children) && !repeats {
		return nil, false
	}
	return slot.Child, repeats
}

// builtinDrops looks at the keys and values of a Map, and at the items of a Set.
func (walk dropsWalk) builtinDrops(one, other *reflection.RunType, v *codenode.Accessor) *codenode.Node {
	isAny := reflection.IsAnyValue(other)
	if !isAny && (one.SubKind != other.SubKind || len(one.Arguments) != len(other.Arguments)) {
		return nil
	}
	class, readers := "Set", []string{".values()]"}
	if one.SubKind == reflection.SubKindMap {
		class, readers = "Map", []string{".keys()]", ".values()]"}
	}
	var tests []*codenode.Node
	for i, argument := range one.Arguments {
		against := other
		if !isAny {
			against = walk.ctx.ResolveRef(other.Arguments[i]).Child
		}
		tests = append(tests, walk.some(walk.ctx.ResolveRef(argument).Child, against, codenode.Code("[...", v, readers[i])))
	}
	anyItem := anyTest(tests)
	if anyItem == nil {
		return nil
	}
	return codenode.Code(v, " instanceof "+class+"&&", codenode.Group(anyItem))
}

func (walk dropsWalk) objectDrops(one, other *reflection.RunType, v *codenode.Accessor) *codenode.Node {
	isAny := reflection.IsAnyValue(other)
	if !isAny && (!isObjectLikeKind(other.Kind) || other.SubKind != reflection.SubKindNone) {
		return nil
	}
	memo := holdsMemo(walk.ctx)
	own, keys := memo.KeysOf(one, walk.ctx.ResolveRef), reflection.ObjectKeys{Index: other}
	if !isAny {
		keys = memo.KeysOf(other, walk.ctx.ResolveRef)
	}
	var tests []*codenode.Node
	// Sorted: where a recursive pair is met first must not follow the written order.
	for _, name := range slices.Sorted(slices.Values(keys.Names)) {
		key := v.Member(name, reflection.IsSafeName(name))
		if mine := own.Of(name); mine != nil {
			tests = append(tests, walk.visit(mine, keys.Values[name], key))
		} else {
			tests = append(tests, namedPropertyPresenceTest(name, v, key))
		}
	}
	if keys.Index != nil {
		for _, name := range slices.Sorted(slices.Values(own.Names)) {
			if keys.Values[name] == nil {
				tests = append(tests, walk.visit(own.Values[name], keys.Index, v.Member(name, reflection.IsSafeName(name))))
			}
		}
		tests = append(tests, walk.otherKeysDrop(own, keys, v))
	}
	anyKey := anyTest(tests)
	if anyKey == nil {
		return nil
	}
	return codenode.Code("typeof ", v, "==='object'&&", v, "!==null&&", codenode.Group(anyKey))
}

// otherKeysDrop looks at the keys neither type names, which other's index signature declares.
func (walk dropsWalk) otherKeysDrop(own, keys reflection.ObjectKeys, v *codenode.Accessor) *codenode.Node {
	key, test := codenode.Key("k", v), codenode.True()
	if own.Index != nil {
		test = walk.visit(own.Index, keys.Index, v.Index(key))
	}
	if test == nil {
		return nil
	}
	conditions := codenode.List{Separator: "&&"}
	for _, name := range slices.Compact(slices.Sorted(slices.Values(slices.Concat(own.Names, keys.Names)))) {
		conditions.Add(key, "!=="+quoteJS(name))
	}
	if own.Index != nil || len(own.Names)+len(keys.Names) == 0 {
		conditions.Add(test)
	}
	return codenode.Code("Object.keys(", v, ").some((", key, codenode.Annotation(walk.ctx.walker.ts().only(typeString), false), ")=>", conditions.Done(), ")")
}

// some tests the items of list, an atom.
func (walk dropsWalk) some(one, other *reflection.RunType, list *codenode.Node) *codenode.Node {
	item := codenode.Argument("i")
	test := walk.visit(one, other, item)
	if test == nil {
		return nil
	}
	return codenode.Atom(list, ".some((", item, codenode.Annotation(walk.ctx.AnyType(), false), ")=>", test, ")")
}

// anyTest skips nil tests, nil for none.
func anyTest(tests []*codenode.Node) *codenode.Node {
	return codenode.Join(tests, "||")
}

func holdsAllOf(one, other *reflection.RunType, ctx *EmitContext) bool {
	return reflection.HoldsAllOf(one, other, ctx.ResolveRef, holdsMemo(ctx))
}

func holdsMemo(ctx *EmitContext) *reflection.HoldsMemo {
	if ctx.walker.facts == nil {
		return &reflection.HoldsMemo{}
	}
	return &ctx.walker.facts.holds
}
