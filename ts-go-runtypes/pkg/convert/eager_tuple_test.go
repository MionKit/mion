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
		ctx := &printContext{walk: typeprint.NewWalk(nil, resolve, "r")}
		if got := ctx.selfLandsInEagerTupleSlot(root); got != eager[kind] {
			t.Errorf("kind %d lands in an eager tuple slot = %v, want %v", kind, got, eager[kind])
		}
	}
}
