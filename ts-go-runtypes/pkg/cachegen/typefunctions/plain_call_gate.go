package typefunctions

import "github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"

// EncoderOnly reports whether root holds, anywhere, a union written `[index, value]` (needsDiscriminator) with an
// array or a tuple of two items among its members or merged-prop candidates: a value sent without the encoder,
// `[0, "x"]` for `[number, string] | Date | string`, would then read as an index pair and land on the wrong member.
func EncoderOnly(root *reflection.RunType, nodes map[string]*reflection.RunType, fixedTuples bool) bool {
	ctx := &EmitContext{walker: &Walker{RefTable: nodes, FixedTuples: fixedTuples}}
	seen := map[*reflection.RunType]bool{}
	var walk func(rt *reflection.RunType) bool
	walk = func(rt *reflection.RunType) bool {
		rt = ctx.ResolveRef(rt)
		if rt == nil || seen[rt] {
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

// taggedPairLike: the layout tags its members and one of them, or one merged-prop candidate, can be a pair.
func taggedPairLike(layout FlatLayout, ctx *EmitContext) bool {
	if layout.NeedsDiscriminator {
		for _, member := range layout.AtomicMembers {
			if canHoldTwoItems(member.Resolved, ctx) {
				return true
			}
		}
	}
	for _, mp := range layout.MergedProps {
		if !mp.NeedsDiscriminator {
			continue
		}
		for _, cand := range mp.Candidates {
			if canHoldTwoItems(cand.Resolved, ctx) {
				return true
			}
		}
	}
	return false
}

// canHoldTwoItems: an array, or a tuple with at most two required items that reaches two (a rest never ends).
func canHoldTwoItems(rt *reflection.RunType, ctx *EmitContext) bool {
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return false
	}
	switch rt.Kind {
	case reflection.KindArray:
		return true
	case reflection.KindTuple:
		required, items := 0, 0
		for _, member := range tupleMembers(rt, ctx) {
			if isRestTupleMember(member) {
				return required <= 2
			}
			if !member.Optional {
				required++
			}
			items++
		}
		return required <= 2 && items >= 2
	}
	return false
}
