package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// recursiveArrayUnionShapes builds `U = T | number` for each T that nests itself through arrays or tuples only:
// `T = T[]`, `T = T[][]`, `T = [T, number?]`. Every graph's root (last node) is the union.
func recursiveArrayUnionShapes() map[string][]*reflection.RunType {
	union := func() *reflection.RunType {
		return &reflection.RunType{
			ID: "uni", Kind: reflection.KindUnion,
			Children:          []*reflection.RunType{makeRef("selfT"), makeRef("num")},
			SafeUnionChildren: []*reflection.RunType{makeRef("selfT"), makeRef("num")},
		}
	}
	num := func() *reflection.RunType { return &reflection.RunType{ID: "num", Kind: reflection.KindNumber} }
	pos0, pos1 := 0, 1
	return map[string][]*reflection.RunType{
		"selfArray": {
			num(),
			{ID: "selfT", Kind: reflection.KindArray, IsCircular: true, Child: makeRef("selfT")},
			union(),
		},
		"nestedArray": {
			num(),
			{ID: "selfT", Kind: reflection.KindArray, IsCircular: true, Child: makeRef("innerArr")},
			{ID: "innerArr", Kind: reflection.KindArray, Child: makeRef("selfT")},
			union(),
		},
		"selfTuple": {
			num(),
			{ID: "selfT", Kind: reflection.KindTuple, IsCircular: true, Children: []*reflection.RunType{makeRef("tm0"), makeRef("tm1")}},
			{ID: "tm0", Kind: reflection.KindTupleMember, Position: &pos0, Child: makeRef("selfT")},
			{ID: "tm1", Kind: reflection.KindTupleMember, Position: &pos1, Optional: true, Child: makeRef("num")},
			union(),
		},
	}
}

func TestAtomicMemberExtraProof_CycleTerminates(t *testing.T) {
	for name, runTypes := range recursiveArrayUnionShapes() {
		t.Run(name, func(t *testing.T) {
			ctx := layoutCtx(t, runTypes)
			if atomicMemberExtraProof(ctx.ResolveRef(makeRef("selfT")), ctx) {
				t.Errorf("a self-nesting %s is never extra-proof: re-entry answers false", name)
			}
		})
	}
}

// TestFamilies_RecursiveArrayUnionCompiles: every family lays out the union without overflowing the stack.
func TestFamilies_RecursiveArrayUnionCompiles(t *testing.T) {
	for name, runTypes := range recursiveArrayUnionShapes() {
		for _, family := range Families {
			t.Run(name+"/"+family.Key, func(t *testing.T) {
				family.Collect(protocol.Dump{RunTypes: runTypes}, RenderOpts{}, nil)
			})
		}
	}
}

// TestPlainCallGate_RecursiveArrayShapes: canReadAsPair recurses through unions only, so these shapes end.
func TestPlainCallGate_RecursiveArrayShapes(t *testing.T) {
	for name, runTypes := range recursiveArrayUnionShapes() {
		t.Run(name, func(t *testing.T) {
			ctx := layoutCtx(t, runTypes)
			canReadAsPair(makeRef("uni"), ctx)
		})
	}
}

// TestAtomicMemberExtraProof_RepeatedSiblingStaysTrue: the guard is path-scoped, so `[string[], string[]]` (both
// members one id) answers as before.
func TestAtomicMemberExtraProof_RepeatedSiblingStaysTrue(t *testing.T) {
	pos0, pos1 := 0, 1
	ctx := layoutCtx(t, []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "strArr", Kind: reflection.KindArray, Child: makeRef("str")},
		{ID: "tm0", Kind: reflection.KindTupleMember, Position: &pos0, Child: makeRef("strArr")},
		{ID: "tm1", Kind: reflection.KindTupleMember, Position: &pos1, Child: makeRef("strArr")},
		{ID: "tup", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tm0"), makeRef("tm1")}},
	})
	if !atomicMemberExtraProof(ctx.ResolveRef(makeRef("tup")), ctx) {
		t.Error("[string[], string[]] must stay extra-proof")
	}
}
