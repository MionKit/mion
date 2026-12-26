package clean

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"testing"
)

func TestWalk_EveryKindHasARow(t *testing.T) {
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		_ = walkVisitor(&reflection.RunType{Kind: kind}) || isLeaf(kind)
	}
}

type fakePrinter struct{}

//mion:visitor TestFake_EveryKindHasARow
func (fakePrinter) printVisitor(node *reflection.RunType) bool {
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

func TestFake_EveryKindHasARow(t *testing.T) {
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		fakePrinter{}.printVisitor(&reflection.RunType{Kind: kind})
	}
}
