package clean

import "github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"

// shape is a small fixture enum closed by a count constant.
type shape int

const (
	shapeA shape = iota
	shapeB
	shapeC
	shapeCount
)

//mion:visitor TestWalk_EveryKindHasARow
func walkVisitor(node *reflection.RunType) bool {
	switch node.Kind {
	case reflection.KindRef:
		return false
	case reflection.KindNever:
		switch shape(node.SubKind) {
		case shapeA, shapeB:
			return true
		}
		return false
	case reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject, reflection.KindString,
		reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol, reflection.KindBigInt, reflection.KindNull,
		reflection.KindUndefined, reflection.KindRegexp, reflection.KindLiteral, reflection.KindTemplateLiteral, reflection.KindProperty,
		reflection.KindMethod, reflection.KindFunction, reflection.KindParameter, reflection.KindPromise, reflection.KindClass,
		reflection.KindTypeParameter, reflection.KindEnum, reflection.KindUnion, reflection.KindIntersection, reflection.KindArray,
		reflection.KindTuple, reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindObjectLiteral,
		reflection.KindIndexSignature, reflection.KindPropertySignature, reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature:
		return true

	}
	panic("unreachable")
}

//mion:every-kind TestWalk_EveryKindHasARow
func isLeaf(kind reflection.ReflectionKind) bool {
	switch kind {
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

//mion:kind-subset
func isText(kind reflection.ReflectionKind) bool {
	switch kind {
	case reflection.KindString, reflection.KindTemplateLiteral:
		return true
	default:
		return false
	}
}

func shapeName(value shape) string {
	switch value {
	case shapeA:
		return "a"
	}
	return "other"
}
