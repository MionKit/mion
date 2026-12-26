package rowtestnoloop

import "github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"

//mion:visitor TestWalk_EveryKindHasARow
func walkVisitor(node *reflection.RunType) bool {
	switch node.Kind {
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol, reflection.KindBigInt,
		reflection.KindNull, reflection.KindUndefined, reflection.KindRegexp, reflection.KindLiteral, reflection.KindTemplateLiteral,
		reflection.KindProperty, reflection.KindMethod, reflection.KindFunction, reflection.KindParameter, reflection.KindPromise,
		reflection.KindClass, reflection.KindTypeParameter, reflection.KindEnum, reflection.KindUnion, reflection.KindIntersection,
		reflection.KindArray, reflection.KindTuple, reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest,
		reflection.KindObjectLiteral, reflection.KindIndexSignature, reflection.KindPropertySignature, reflection.KindMethodSignature, reflection.KindInfer,
		reflection.KindCallSignature:
		return true

	}
	panic("unreachable")
}

// color has no count constant: its row test must name every member.
type color int

const (
	red color = iota
	green
)

type shape int

const (
	shapeA shape = iota
	shapeB
	shapeCount
)

//mion:every-kind TestColor_EveryKindHasARow
func colorName(value color) string {
	switch value {
	case red:
		return "red"
	case green:
		return "green"
	}
	panic("unreachable")
}

//mion:every-kind TestShape_EveryKindHasARow
func shapeName(value shape) string {
	switch value {
	case shapeA, shapeB:
		return "shape"
	}
	panic("unreachable")
}
