package typefunctions

import (
	"slices"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// union_member_pick.go picks a merged prop's candidate by the whole object: a value alone may pass the type of a member
// that refuses the object, and encoding it as that type loses what the right one declares.

// memberTest tests the whole object against object member i, nil when any object passes.
type memberTest func(member int) *codenode.Node

// valueTest tests the value v, not yet encoded, by each member's validator.
func (layout FlatLayout) valueTest(v *codenode.Accessor, ctx *EmitContext) memberTest {
	return func(member int) *codenode.Node {
		return unionMemberValidateCheck(layout.ObjectMembers[member].Resolved, ctx, v)
	}
}

// pickGuard: candidate i accepts the value and its member the object. With no such member, the first accepting it wins.
func (mp FlatMergedProp) pickGuard(i int, accepts *codenode.Node, fits memberTest, ctx *EmitContext) *codenode.Node {
	var later []int
	for j := i + 1; j < len(mp.Candidates); j++ {
		if mp.mayTakeValueOf(i, j, ctx) {
			later = append(later, mp.Candidates[j].Members...)
		}
	}
	if len(later) == 0 {
		return accepts
	}
	anyFits := func(members []int) *codenode.Node {
		tests := codenode.List{Separator: " || "}
		for _, member := range members {
			test := fits(member)
			if test == nil {
				test = codenode.True()
			}
			tests.Item("(", test, ")")
		}
		return tests.Done()
	}
	return codenode.Code("(", accepts, " && (", anyFits(mp.Candidates[i].Members), " || !(", anyFits(later), ")))")
}

// mayTakeValueOf: candidate i may accept a value of candidate j and write or read it another way.
func (mp FlatMergedProp) mayTakeValueOf(i, j int, ctx *EmitContext) bool {
	one, other := mp.Candidates[i].Resolved, mp.Candidates[j].Resolved
	if one == nil || other == nil {
		return false
	}
	// Bare candidates differ only by the keys they drop.
	return (mp.NeedsDiscriminator || !atomicMemberExtraProof(one, ctx)) && mayAccept(one, other, ctx, 0)
}

// Bits for the values that never reach a JSON wire as themselves.
const (
	valueBigint    jsonKinds = 1 << 6
	valueUndefined jsonKinds = 1 << 7
	valueAny                 = jsonEveryKind | valueBigint | valueUndefined
	// mayAcceptDepth also ends a recursive type.
	mayAcceptDepth = 4
)

// valueKinds is the kinds of a runtime value of rt, before it is encoded.
func valueKinds(rt *reflection.RunType, ctx *EmitContext) jsonKinds {
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return valueAny
	}
	switch wireShapeOf(rt, ctx) {
	case wireRaw:
		return rawJsonKinds(rt)
	case wireText:
		if rt.Kind == reflection.KindClass {
			return jsonObject
		}
		return valueBigint
	case wireItems:
		if rt.Kind == reflection.KindClass {
			return jsonObject
		}
		return jsonArray
	case wireTuple:
		return jsonArray
	case wireEntries, wireObject:
		return jsonObject
	case wireAbsent:
		return valueUndefined
	case wireAnyValue, wireUnion, wireMember, wireNonData, wireNever, wireNone:
		return valueAny
	}
	panic("unreachable")
}

// mayAccept: rt's validator may pass a value of other. True when unsure.
func mayAccept(rt, other *reflection.RunType, ctx *EmitContext, depth int) bool {
	rt, other = ctx.ResolveRef(rt), ctx.ResolveRef(other)
	if rt == nil || other == nil || rt.ID == other.ID || depth > mayAcceptDepth {
		return true
	}
	if rt.Kind == reflection.KindUnion {
		return slices.ContainsFunc(rt.Children, func(arm *reflection.RunType) bool { return mayAccept(arm, other, ctx, depth+1) })
	}
	if other.Kind == reflection.KindUnion {
		return slices.ContainsFunc(other.Children, func(arm *reflection.RunType) bool { return mayAccept(rt, arm, ctx, depth+1) })
	}
	if valueKinds(rt, ctx)&valueKinds(other, ctx) == 0 {
		return false
	}
	if rt.Kind == reflection.KindClass && other.Kind == reflection.KindClass && rt.SubKind != other.SubKind && rt.SubKind != reflection.SubKindNone {
		return false
	}
	if rt.Kind == reflection.KindArray && other.Kind == reflection.KindArray {
		return mayAccept(rt.Child, other.Child, ctx, depth+1)
	}
	if rt.Kind == reflection.KindLiteral && other.Kind == reflection.KindLiteral {
		one, plain := plainLiteralJS(rt)
		two, otherPlain := plainLiteralJS(other)
		return !plain || !otherPlain || one == two
	}
	if isDate(rt) || isDate(other) {
		return !requiresKey(rt, ctx) && !requiresKey(other, ctx)
	}
	if !isPlainObject(rt, ctx) || !isPlainObject(other, ctx) {
		return true
	}
	props := map[string]*reflection.RunType{}
	for _, prop := range wireObjectOf(other, ctx, wireKeyed).Props() {
		props[prop.Member.Name] = prop.Member
	}
	for _, prop := range wireObjectOf(rt, ctx, wireKeyed).Props() {
		if prop.Member.Optional || keyMayBeMissing(prop.Member.Child, ctx) {
			continue
		}
		match := props[prop.Member.Name]
		if match == nil || !mayAccept(prop.Member.Child, match.Child, ctx, depth+1) {
			return false
		}
	}
	return true
}

// isPlainObject: rt's keys are all named, so a missing one tells it apart.
func isPlainObject(rt *reflection.RunType, ctx *EmitContext) bool {
	return wireShapeOf(rt, ctx) == wireObject && !objectHasIndexSignature(rt, ctx)
}

func isDate(rt *reflection.RunType) bool {
	return rt.Kind == reflection.KindClass && rt.SubKind == reflection.SubKindDate
}

// requiresKey: no Date passes rt, as it holds no data key.
func requiresKey(rt *reflection.RunType, ctx *EmitContext) bool {
	return isPlainObject(rt, ctx) && slices.ContainsFunc(wireObjectOf(rt, ctx, wireKeyed).Props(), func(prop wireMemberInfo) bool {
		return !prop.Member.Optional && !keyMayBeMissing(prop.Member.Child, ctx)
	})
}
