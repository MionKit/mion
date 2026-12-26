package convert

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

// Two ID-less tuple arms: the second one's slot reaches the root, so it must not be skipped as already seen.
func TestSelfLandsInEagerTupleSlot_IDLessNodesAreNeverGuarded(t *testing.T) {
	slot := func(child *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindTupleMember, Child: child}
	}
	root := &reflection.RunType{ID: "r", Kind: reflection.KindUnion}
	root.Children = []*reflection.RunType{
		{Kind: reflection.KindTuple, Children: []*reflection.RunType{slot(&reflection.RunType{Kind: reflection.KindString})}},
		{Kind: reflection.KindTuple, Children: []*reflection.RunType{slot(&reflection.RunType{ID: "r", Kind: reflection.KindRef})}},
	}
	resolve := func(id string) *reflection.RunType {
		if id == "r" {
			return root
		}
		return nil
	}
	ctx := &printContext{walk: typeprint.NewWalk(nil, resolve, "r")}
	if !ctx.selfLandsInEagerTupleSlot(root) {
		t.Error("the second ID-less tuple arm reaches the root through its slot, want true")
	}
}

// Only a union arm or a tuple slot instantiates eagerly; every other kind defers the back-edge it holds.
func TestEagerTupleSlotVisitor_EveryKindHasARow(t *testing.T) {
	eager := map[reflection.ReflectionKind]bool{reflection.KindUnion: true, reflection.KindTuple: true}
	for _, kind := range []reflection.ReflectionKind{
		reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindObject,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol,
		reflection.KindBigInt, reflection.KindNull, reflection.KindUndefined, reflection.KindRegexp,
		reflection.KindLiteral, reflection.KindTemplateLiteral, reflection.KindProperty, reflection.KindMethod,
		reflection.KindFunction, reflection.KindParameter, reflection.KindPromise, reflection.KindClass,
		reflection.KindTypeParameter, reflection.KindEnum, reflection.KindIntersection, reflection.KindArray,
		reflection.KindTupleMember, reflection.KindEnumMember, reflection.KindRest, reflection.KindObjectLiteral,
		reflection.KindIndexSignature, reflection.KindPropertySignature, reflection.KindMethodSignature,
		reflection.KindInfer, reflection.KindCallSignature,
	} {
		eager[kind] = false
	}
	slot := &reflection.RunType{Kind: reflection.KindTupleMember, Child: &reflection.RunType{ID: "r", Kind: reflection.KindRef}}
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		root := &reflection.RunType{ID: "r", Kind: kind, Child: slot.Child,
			Children: []*reflection.RunType{{Kind: reflection.KindTuple, Children: []*reflection.RunType{slot}}}}
		if kind == reflection.KindTuple {
			root.Children = []*reflection.RunType{slot}
		}
		resolve := func(id string) *reflection.RunType {
			if id == "r" {
				return root
			}
			return nil
		}
		want, ok := eager[kind]
		if !ok {
			t.Errorf("kind %d has no row", kind)
			continue
		}
		ctx := &printContext{walk: typeprint.NewWalk(nil, resolve, "r")}
		if got := ctx.selfLandsInEagerTupleSlot(root); got != want {
			t.Errorf("kind %d lands in an eager tuple slot = %v, want %v", kind, got, want)
		}
	}
}
