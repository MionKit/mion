package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// compactUnionMembersTransform reports a member the compact decode reads back, positionalizing a nested object being one
// isJsonCompatible can not see. Read by the cjr noop predicate (compactFromJsonNoopRecursive).
// visited is the caller's cycle set: a self-referential member re-enters as identity (greatest fixpoint).
func compactUnionMembersTransform(rt *reflection.RunType, ctx *EmitContext, visited map[string]struct{}) bool {
	children := rt.SafeUnionChildren
	if len(children) == 0 {
		children = rt.Children
	}
	for _, ref := range children {
		resolved := ctx.ResolveRef(ref)
		if resolved == nil || isStrippedUnionMember(resolved, ctx) {
			continue
		}
		if compactUnionMemberTransforms(resolved, ctx, visited) {
			return true
		}
	}
	return false
}

// compactUnionMemberTransforms: in a union this rule decides, an object literal or anonymous plain class stays KEYED
// (keyed merged object, or emitObjectCompactForJson's index-signature clone), so only its VALUES can positionalize.
// Every other member compiles whole through the compact arms, so its own cjr verdict decides.
func compactUnionMemberTransforms(resolved *reflection.RunType, ctx *EmitContext, visited map[string]struct{}) bool {
	keyed := resolved.Kind == reflection.KindObjectLiteral ||
		(resolved.Kind == reflection.KindClass && resolved.SubKind == reflection.SubKindNone && userClassName(resolved) == "")
	if !keyed {
		return !compactFromJsonNoopRecursive(resolved, ctx, visited)
	}
	for _, childRef := range resolved.Children {
		member := ctx.ResolveRef(childRef)
		if member == nil || member.IsStatic || isMethodMember(member.Kind) {
			continue
		}
		switch member.Kind {
		case reflection.KindProperty, reflection.KindPropertySignature, reflection.KindIndexSignature:
			if !compactFromJsonNoopRecursive(member, ctx, visited) {
				return true
			}
		}
	}
	return false
}

// buildCompactFlatLayout is the compact layout: the positional merged array spans every member's props, so encode
// never picks a member.
func buildCompactFlatLayout(rt *reflection.RunType, ctx *EmitContext) FlatLayout {
	return buildFlatLayoutForm(rt, ctx, wireCompact, true)
}
