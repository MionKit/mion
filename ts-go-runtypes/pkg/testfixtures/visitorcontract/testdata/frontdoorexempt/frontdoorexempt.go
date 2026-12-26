package frontdoorexempt

import "github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"

//mion:visitor TestWalk_EveryKindHasARow
func walkVisitor(node *reflection.RunType) bool {
	switch node.Kind {
	case reflection.KindArray:
		return walkVisitor(node.Children[0])
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol, reflection.KindBigInt,
		reflection.KindNull, reflection.KindUndefined, reflection.KindRegexp, reflection.KindLiteral, reflection.KindTemplateLiteral,
		reflection.KindProperty, reflection.KindMethod, reflection.KindFunction, reflection.KindParameter, reflection.KindPromise,
		reflection.KindClass, reflection.KindTypeParameter, reflection.KindEnum, reflection.KindUnion, reflection.KindIntersection,
		reflection.KindTuple, reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindObjectLiteral,
		reflection.KindIndexSignature, reflection.KindPropertySignature, reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature:
		return true

	}
	panic("unreachable")
}
