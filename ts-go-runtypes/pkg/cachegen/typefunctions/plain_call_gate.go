package typefunctions

import "github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"

// NewEncoderOnlyCheck tests whether a root nests a tagged union with a member whose plain JSON can be `[number, x]`:
// sent without the encoder, `[0, "x"]` for `[number, string] | Date | string` reads as an index pair, the wrong member.
// One check serves every root, so a union they share is laid out once.
func NewEncoderOnlyCheck(nodes map[string]*reflection.RunType, fixedTuples bool) func(root *reflection.RunType) bool {
	ctx := &EmitContext{walker: &Walker{RefTable: nodes, FixedTuples: fixedTuples, facts: NewFactsTable()}}
	pairLike := map[*reflection.RunType]bool{}
	unionPairLike := func(union *reflection.RunType) bool {
		answer, known := pairLike[union]
		if !known {
			answer = taggedPairLike(buildFlatLayoutForm(union, ctx, wireKeyed, false), ctx) ||
				taggedPairLike(buildFlatLayoutForm(union, ctx, wireCompact, false), ctx)
			pairLike[union] = answer
		}
		return answer
	}
	return func(root *reflection.RunType) bool {
		found := false
		reflection.WalkGraph(root, nodes, func(rt *reflection.RunType) reflection.WalkAction {
			if valueNonData(rt, ctx) != reflection.Data {
				return reflection.WalkSkipChildren
			}
			if rt.Kind == reflection.KindUnion && unionPairLike(rt) {
				found = true
				return reflection.WalkStop
			}
			return reflection.WalkSkipBrand
		})
		return found
	}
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
	walk := &canReadAsPairWalk{ctx: ctx}
	walk.check = reflection.CheckWalk[bool]{Resolve: ctx.ResolveRef, Visitor: walk.canReadAsPairVisitor}
	return walk.check.Visit(rt)
}

// canReadAsPairWalk recurses only into union members, which TS flattens, so its path guard never fires.
// A nil node answers false.
type canReadAsPairWalk struct {
	ctx   *EmitContext
	check reflection.CheckWalk[bool]
}

//mion:visitor TestCanReadAsPair_EveryKindHasARow
func (walk *canReadAsPairWalk) canReadAsPairVisitor(rt *reflection.RunType) bool {
	ctx := walk.ctx
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown, reflection.KindObject:
		return true
	case reflection.KindArray:
		return mayBeNumber(rt.Child, ctx)
	case reflection.KindTuple:
		return tupleCanReadAsPair(tupleMembers(rt, ctx), ctx)
	case reflection.KindUnion:
		for _, member := range rt.Children {
			if walk.check.Visit(member) {
				return true
			}
		}
		return false
	case reflection.KindNever, reflection.KindVoid, reflection.KindString, reflection.KindNumber,
		reflection.KindBoolean, reflection.KindSymbol, reflection.KindBigInt, reflection.KindNull,
		reflection.KindUndefined, reflection.KindRegexp, reflection.KindLiteral, reflection.KindTemplateLiteral,
		reflection.KindProperty, reflection.KindMethod, reflection.KindFunction, reflection.KindParameter,
		reflection.KindPromise, reflection.KindClass, reflection.KindTypeParameter, reflection.KindEnum,
		reflection.KindIntersection, reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindObjectLiteral, reflection.KindIndexSignature, reflection.KindPropertySignature,
		reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature:
		return false
	}
	panic("unreachable")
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
			if mayBeNumber(first.Child, ctx) {
				return true
			}
		}
	}
	return false
}

// mayBeNumber: the value's plain JSON can be a number.
func mayBeNumber(rt *reflection.RunType, ctx *EmitContext) bool {
	walk := &mayBeNumberWalk{}
	walk.check = reflection.CheckWalk[bool]{Resolve: ctx.ResolveRef, Visitor: walk.mayBeNumberVisitor}
	return walk.check.Visit(rt)
}

// mayBeNumberWalk recurses only into union members, as canReadAsPairWalk does. A nil node answers false.
type mayBeNumberWalk struct {
	check reflection.CheckWalk[bool]
}

//mion:visitor TestMayBeNumber_EveryKindHasARow
func (walk *mayBeNumberWalk) mayBeNumberVisitor(rt *reflection.RunType) bool {
	switch rt.Kind {
	case reflection.KindAny, reflection.KindUnknown, reflection.KindNumber:
		return true
	case reflection.KindLiteral, reflection.KindEnum:
		return rawJsonKinds(rt)&jsonNumber != 0
	case reflection.KindUnion:
		for _, member := range rt.Children {
			if walk.check.Visit(member) {
				return true
			}
		}
		return false
	case reflection.KindNever, reflection.KindVoid, reflection.KindObject, reflection.KindString,
		reflection.KindBoolean, reflection.KindSymbol, reflection.KindBigInt, reflection.KindNull,
		reflection.KindUndefined, reflection.KindRegexp, reflection.KindTemplateLiteral, reflection.KindProperty,
		reflection.KindMethod, reflection.KindFunction, reflection.KindParameter, reflection.KindPromise,
		reflection.KindClass, reflection.KindTypeParameter, reflection.KindIntersection, reflection.KindArray,
		reflection.KindTuple, reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindObjectLiteral, reflection.KindIndexSignature, reflection.KindPropertySignature,
		reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature:
		return false
	}
	panic("unreachable")
}
