package typefunctions

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// InlineContext carries all an IsRTInlined predicate may read: add a field here rather than reaching into the Walker.
type InlineContext struct {
	RT *reflection.RunType
	// InlineAllInternal inlines EVERY non-circular node, names ignored; else the name rules of DefaultIsRTInlined apply.
	InlineAllInternal bool
}

// DefaultIsRTInlined is the shared default predicate every Emitter can delegate to. Externality is purely a DEDUPE
// decision: an UNNAMED type is unlikely to be reused, a NAMED one is a dedupe-worthy shared entry. Date / Temporal are
// named but inline: each emits a single expression, and they are the commonest leaf types.
// Circular types are external in both modes, since they must self-invoke; dispatch's inlineWouldCycle catches the cycle
// re-entries the flag misses, as in an anonymous wrapper union.
// The Walker overrides an inline answer for a large type the same function already wrote (RepeatTracker).
//
//mion:every-kind TestKindHelpers_EveryKindHasARow
func DefaultIsRTInlined(ctx *InlineContext) bool {
	if ctx == nil || ctx.RT == nil {
		return true
	}
	if ctx.RT.IsCircular {
		return false
	}
	if ctx.InlineAllInternal {
		return true
	}
	switch ctx.RT.Kind {
	case reflection.KindClass:
		if ctx.RT.SubKind == reflection.SubKindDate || ctx.RT.SubKind == reflection.SubKindUrl ||
			reflection.IsTemporalSubKind(ctx.RT.SubKind) {
			return true
		}
		return ctx.RT.TypeName == ""
	case reflection.KindArray, reflection.KindObjectLiteral, reflection.KindTuple, reflection.KindUnion:
		// Keyed on TypeName directly: KindArray is FamilyMember and would slip past the FamilyOf guard below.
		return ctx.RT.TypeName == ""
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol,
		reflection.KindBigInt, reflection.KindNull, reflection.KindUndefined, reflection.KindRegexp,
		reflection.KindLiteral, reflection.KindTemplateLiteral, reflection.KindProperty, reflection.KindMethod,
		reflection.KindFunction, reflection.KindParameter, reflection.KindPromise, reflection.KindTypeParameter,
		reflection.KindEnum, reflection.KindIntersection, reflection.KindTupleMember, reflection.KindEnumMember,
		reflection.KindRest, reflection.KindIndexSignature, reflection.KindPropertySignature,
		reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature, reflection.KindRef:
		return ctx.RT.TypeName == "" || reflection.FamilyOf(ctx.RT.Kind) != reflection.FamilyCollection
	}
	panic("unreachable")
}
