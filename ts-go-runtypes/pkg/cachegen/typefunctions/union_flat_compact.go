package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// compactUnionMembersTransform reports a member the compact decode reads back, positionalizing a nested object being one
// isJsonCompatible can not see. Read by the cjr noop predicate (compactFromJsonNoopVisitor).
// It shares the walk's seen set: a self-referential member re-enters as identity (greatest fixpoint).
func (walk *compactFromJsonNoopWalk) compactUnionMembersTransform(rt *reflection.RunType) bool {
	ctx := walk.ctx
	children := rt.SafeUnionChildren
	if len(children) == 0 {
		children = rt.Children
	}
	for _, ref := range children {
		resolved := ctx.ResolveRef(ref)
		if resolved == nil || isStrippedUnionMember(resolved, ctx) {
			continue
		}
		if walk.compactUnionMemberTransforms(resolved) {
			return true
		}
	}
	return false
}

// compactUnionMemberTransforms: in a union this rule decides, an object literal or anonymous plain class stays KEYED
// (keyed merged object, or emitObjectCompactForJson's index-signature clone), so only its VALUES can positionalize.
// Every other member compiles whole through the compact arms, so its own cjr verdict decides.
//
//mion:kind-subset
func (walk *compactFromJsonNoopWalk) compactUnionMemberTransforms(resolved *reflection.RunType) bool {
	ctx := walk.ctx
	keyed := resolved.Kind == reflection.KindObjectLiteral ||
		(resolved.Kind == reflection.KindClass && resolved.SubKind == reflection.SubKindNone && userClassName(resolved) == "")
	if !keyed {
		return !walk.check.Visit(resolved)
	}
	for _, childRef := range resolved.Children {
		member := ctx.ResolveRef(childRef)
		if member == nil || member.IsStatic || isMethodMember(member.Kind) {
			continue
		}
		switch member.Kind {
		case reflection.KindProperty, reflection.KindPropertySignature, reflection.KindIndexSignature:
			if !walk.check.Visit(member) {
				return true
			}
		}
	}
	return false
}
