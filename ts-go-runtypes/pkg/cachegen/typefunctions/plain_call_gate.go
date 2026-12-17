package typefunctions

import "github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"

// EncoderOnly reports whether root nests a tagged union with a member whose plain JSON can be `[number, x]`:
// sent without the encoder, `[0, "x"]` for `[number, string] | Date | string` reads as an index pair, the wrong member.
func EncoderOnly(root *reflection.RunType, nodes map[string]*reflection.RunType, fixedTuples bool) bool {
	ctx := &EmitContext{walker: &Walker{RefTable: nodes, FixedTuples: fixedTuples}}
	found := false
	reflection.WalkGraph(root, nodes, func(rt *reflection.RunType) reflection.WalkAction {
		if valueNonData(rt, ctx) != reflection.Data {
			return reflection.WalkSkipChildren
		}
		if rt.Kind == reflection.KindUnion && (taggedPairLike(buildFlatLayoutForm(rt, ctx, wireKeyed, false), ctx) ||
			taggedPairLike(buildFlatLayoutForm(rt, ctx, wireCompact, false), ctx)) {
			found = true
			return reflection.WalkStop
		}
		return reflection.WalkContinue
	})
	return found
}

// taggedPairLike: a tagged layout has a member that can read as a pair, or a tagged merged prop has such a candidate.
func taggedPairLike(layout FlatLayout, ctx *EmitContext) bool {
	if layout.NeedsDiscriminator {
		for _, member := range layout.AtomicMembers {
			if canReadAsPairVisitor(member.Resolved, ctx) {
				return true
			}
		}
	}
	for _, mp := range layout.MergedProps {
		if !mp.NeedsDiscriminator {
			continue
		}
		for _, cand := range mp.Candidates {
			if canReadAsPairVisitor(cand.Resolved, ctx) {
				return true
			}
		}
	}
	return false
}

// canReadAsPairVisitor: the value's plain JSON can be a two-item array with a number first.
func canReadAsPairVisitor(rt *reflection.RunType, ctx *EmitContext) bool {
	rt = ctx.ResolveRef(rt)
	if rt == nil {
		return false
	}
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown, reflection.KindObject:
		return true
	case reflection.KindArray:
		return mayBeNumberVisitor(rt.Child, ctx)
	case reflection.KindTuple:
		return tupleCanReadAsPair(tupleMembers(rt, ctx), ctx)
	case reflection.KindUnion:
		for _, member := range rt.Children {
			if canReadAsPairVisitor(member, ctx) {
				return true
			}
		}
	}
	return false
}

// tupleCanReadAsPair: some two-item fill of the tuple starts with a value that can be a number. Tries every count
// of leading items and of rest items (a rest can sit first: `[...string[], number, string]`).
func tupleCanReadAsPair(members []*reflection.RunType, ctx *EmitContext) bool {
	var prefix, suffix []*reflection.RunType
	var rest *reflection.RunType
	for _, member := range members {
		switch {
		case isRestTupleMember(member):
			rest = member
		case rest == nil:
			prefix = append(prefix, member)
		default:
			suffix = append(suffix, member)
		}
	}
	requiredPrefix := 0
	for _, member := range prefix {
		if !member.Optional {
			requiredPrefix++
		}
	}
	maxRest := 0
	if rest != nil {
		maxRest = 2
	}
	for taken := requiredPrefix; taken <= len(prefix); taken++ {
		for restItems := 0; restItems <= maxRest; restItems++ {
			if taken+restItems+len(suffix) != 2 {
				continue
			}
			first := rest
			switch {
			case taken > 0:
				first = prefix[0]
			case restItems == 0:
				first = suffix[0]
			}
			if mayBeNumberVisitor(first.Child, ctx) {
				return true
			}
		}
	}
	return false
}

// mayBeNumberVisitor: the value's plain JSON can be a number.
func mayBeNumberVisitor(rt *reflection.RunType, ctx *EmitContext) bool {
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
			if mayBeNumberVisitor(member, ctx) {
				return true
			}
		}
	}
	return false
}
