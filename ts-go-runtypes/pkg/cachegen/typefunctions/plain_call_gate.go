package typefunctions

import "github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"

// EncoderOnly reports whether root nests a tagged union with a member whose plain JSON can be `[number, x]`:
// sent without the encoder, `[0, "x"]` for `[number, string] | Date | string` reads as an index pair, the wrong member.
func EncoderOnly(root *reflection.RunType, nodes map[string]*reflection.RunType, fixedTuples bool) bool {
	ctx := &EmitContext{walker: &Walker{RefTable: nodes, FixedTuples: fixedTuples}}
	seen := map[*reflection.RunType]bool{}
	var walk func(rt *reflection.RunType) bool
	walk = func(rt *reflection.RunType) bool {
		rt = ctx.ResolveRef(rt)
		if rt == nil || seen[rt] || valueNonData(rt, ctx) != reflection.Data {
			return false
		}
		seen[rt] = true
		if rt.Kind == reflection.KindUnion && (taggedPairLike(buildFlatLayoutForm(rt, ctx, wireKeyed, false), ctx) ||
			taggedPairLike(buildFlatLayoutForm(rt, ctx, wireCompact, false), ctx)) {
			return true
		}
		found := false
		rt.EachRefSlot(func(child *reflection.RunType) { found = found || walk(child) })
		return found
	}
	return walk(root)
}

// taggedPairLike: a tagged layout has a member that can read as a pair, or a tagged merged prop has such a candidate.
func taggedPairLike(layout FlatLayout, ctx *EmitContext) bool {
	if layout.NeedsDiscriminator {
		for _, member := range layout.AtomicMembers {
			if canReadAsPair(member.Resolved, ctx) {
				return true
			}
		}
	}
	for _, mp := range layout.MergedProps {
		if !mp.NeedsDiscriminator {
			continue
		}
		for _, cand := range mp.Candidates {
			if canReadAsPair(cand.Resolved, ctx) {
				return true
			}
		}
	}
	return false
}

// canReadAsPair: the value's plain JSON can be a two-item array with a number first.
func canReadAsPair(rt *reflection.RunType, ctx *EmitContext) bool {
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return false
	}
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown, reflection.KindObject:
		return true
	case reflection.KindArray:
		return mayBeNumber(rt.Child, ctx)
	case reflection.KindTuple:
		members := tupleMembers(rt, ctx)
		if len(members) == 0 || !mayBeNumber(members[0].Child, ctx) {
			return false
		}
		required, items := 0, 0
		for _, member := range members {
			if isRestTupleMember(member) {
				return required <= 2
			}
			if !member.Optional {
				required++
			}
			items++
		}
		return required <= 2 && items >= 2
	case reflection.KindUnion:
		for _, member := range rt.Children {
			if canReadAsPair(member, ctx) {
				return true
			}
		}
	}
	return false
}

// mayBeNumber: the value's plain JSON can be a number.
func mayBeNumber(rt *reflection.RunType, ctx *EmitContext) bool {
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return false
	}
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown, reflection.KindNumber:
		return true
	case reflection.KindLiteral, reflection.KindEnum:
		return rawJsonKinds(rt)&jsonNumber != 0
	case reflection.KindUnion:
		for _, member := range rt.Children {
			if mayBeNumber(member, ctx) {
				return true
			}
		}
	}
	return false
}
