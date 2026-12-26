package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// A missing positional slot (absent optional tuple item in every strategy; under compact also an absent optional
// prop, a hidden `nonEnumerable` prop, a merged union prop the member lacks) holds the first of `0`, `null`, `false`
// the slot's ENCODED value can never be, so the decoder can tell it from a value.

// wireClasses is a bitset over the three marker candidates an encoded value can be.
type wireClasses uint8

const (
	wireNumber wireClasses = 1 << iota
	wireNull
	wireBoolean
	wireAll = wireNumber | wireNull | wireBoolean
	// wireNotNull: an object, class instance or intersection is never null, so `null` stays its free marker.
	wireNotNull = wireNumber | wireBoolean
)

// encodedWireClasses reports which of number / null / boolean rt's JSON encode can be, in any strategy.
// Unsure answers all three: a wrong "none" lets a real value read as absent, a wrong "all" only costs a byte.
func encodedWireClasses(rt *reflection.RunType, ctx *EmitContext) wireClasses {
	walk := &encodedWireClassesWalk{ctx: ctx}
	walk.check = reflection.CheckWalk[wireClasses]{
		Resolve: ctx.ResolveRef, Visitor: walk.encodedWireClassesVisitor, Known: walk.known,
		OnNil: 0, OnReentry: 0, KeepSeen: true,
	}
	return walk.check.Visit(rt)
}

// encodedWireClassesWalk is encodedWireClasses's walk: a nil node and a re-entry write nothing.
type encodedWireClassesWalk struct {
	ctx   *EmitContext
	check reflection.CheckWalk[wireClasses]
}

// known: not data, never written.
func (walk *encodedWireClassesWalk) known(rt *reflection.RunType) (wireClasses, bool) {
	return 0, isStrippedUnionMember(rt, walk.ctx)
}

//mion:visitor TestCompactWireClasses_EveryKindHasARow
func (walk *encodedWireClassesWalk) encodedWireClassesVisitor(rt *reflection.RunType) wireClasses {
	ctx := walk.ctx
	switch rt.Kind {
	case reflection.KindNumber:
		return wireNumber
	case reflection.KindBoolean:
		return wireBoolean
	case reflection.KindNull, reflection.KindUndefined, reflection.KindVoid:
		// JSON writes an `undefined` array slot as `null`.
		return wireNull
	case reflection.KindLiteral:
		return wireClassesOfLiteral(rt)
	case reflection.KindEnum:
		return wireClassesOfEnum(rt)
	case reflection.KindObject, reflection.KindIntersection:
		return wireNotNull
	case reflection.KindAny, reflection.KindUnknown,
		reflection.KindTypeParameter, reflection.KindInfer, reflection.KindParameter, reflection.KindEnumMember:
		return wireAll
	case reflection.KindString, reflection.KindTemplateLiteral, reflection.KindBigInt,
		reflection.KindArray, reflection.KindTuple, reflection.KindIndexSignature:
		return 0
	case reflection.KindObjectLiteral:
		return wireClassesOfObjectLiteral(rt, ctx)
	case reflection.KindClass:
		return wireClassesOfClass(rt)
	case reflection.KindUnion:
		return walk.wireClassesOfUnion(rt)
	case reflection.KindProperty, reflection.KindPropertySignature, reflection.KindTupleMember, reflection.KindRest:
		return walk.check.Visit(rt.Child)
	case reflection.KindNever, reflection.KindSymbol, reflection.KindRegexp, reflection.KindMethod,
		reflection.KindFunction, reflection.KindPromise, reflection.KindMethodSignature, reflection.KindCallSignature:
		return wireAll
	}
	panic("unreachable")
}

// wireClassesOfLiteral: a bigint literal travels as a string, a symbol literal is never written.
func wireClassesOfLiteral(rt *reflection.RunType) wireClasses {
	if literalFlavour(rt) != litPrimitive {
		return 0
	}
	switch rt.Literal.(type) {
	case nil:
		return wireNull
	case bool:
		return wireBoolean
	case string:
		return 0
	}
	return wireNumber
}

// wireClassesOfEnum: a numeric or mixed enum can be a number, a string enum cannot.
func wireClassesOfEnum(rt *reflection.RunType) wireClasses {
	for _, value := range rt.Values {
		if _, isString := value.(string); !isString {
			return wireNumber
		}
	}
	if len(rt.Values) == 0 {
		return wireAll
	}
	return 0
}

// wireClassesOfObjectLiteral: a declared shape travels as an array or keyed object; `{}` admits any non-nullish value.
func wireClassesOfObjectLiteral(rt *reflection.RunType, ctx *EmitContext) wireClasses {
	for _, child := range objectMembers(rt) {
		if member := ctx.ResolveRef(child); member != nil && !member.IsStatic && !isMethodMember(member.Kind) {
			return 0
		}
	}
	return wireNotNull
}

// wireClassesOfClass: builtins and anonymous classes are strings or arrays; a named one's serializer never writes null.
func wireClassesOfClass(rt *reflection.RunType) wireClasses {
	if rt.SubKind == reflection.SubKindNone && userClassName(rt) != "" {
		return wireNotNull
	}
	return 0
}

// wireClassesOfUnion ORs the surviving members.
func (walk *encodedWireClassesWalk) wireClassesOfUnion(rt *reflection.RunType) wireClasses {
	var classes wireClasses
	anyUnionMember(rt, walk.ctx, func(member *reflection.RunType, _ *EmitContext) bool {
		classes |= walk.check.Visit(member)
		return false
	})
	return classes
}

// absentMarkerOf is the marker a missing slot holding child writes; encoder and decoder both ask it, so they agree.
func absentMarkerOf(child *reflection.RunType, ctx *EmitContext) string {
	marker, _ := firstFreeAbsentMarker(encodedWireClasses(child, ctx))
	return marker
}

// AbsentMarker is absentMarkerOf for a caller outside a walk, deref resolving KindRef sentinels.
func AbsentMarker(child *reflection.RunType, deref func(*reflection.RunType) *reflection.RunType) string {
	return absentMarkerOf(child, &EmitContext{walker: &Walker{derefFn: deref}})
}

// firstFreeAbsentMarker with none free answers `null`, ok=false: the caller keeps that object or union keyed.
func firstFreeAbsentMarker(classes wireClasses) (string, bool) {
	switch {
	case classes&wireNumber == 0:
		return "0", true
	case classes&wireNull == 0:
		return "null", true
	case classes&wireBoolean == 0:
		return "false", true
	}
	return "null", false
}

// mergedSlotAbsentMarker picks a value no candidate writes; `[subIdx, value]` pairs are only arrays.
// ok=false sends the union keyed: with no free value, a present `null` would read absent (wireCompactKeyed).
func mergedSlotAbsentMarker(mp FlatMergedProp, ctx *EmitContext) (string, bool) {
	if mp.Required {
		return "", true
	}
	var classes wireClasses
	for _, cand := range mp.Candidates {
		if mp.NeedsDiscriminator {
			continue
		}
		classes |= encodedWireClasses(cand.ChildRef, ctx)
	}
	placeholder, ok := firstFreeAbsentMarker(classes)
	if !ok {
		return "", false
	}
	return placeholder, true
}
