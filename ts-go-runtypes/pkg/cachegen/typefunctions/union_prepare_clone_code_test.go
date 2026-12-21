package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// A class member's clone is built once and listed in both its arms: the exact constructor arm and the structural one.
func TestUnionPrepareForJsonCloneCode_ClassMemberListedInBothArms(t *testing.T) {
	refTable := map[string]*reflection.RunType{}
	for _, node := range []*reflection.RunType{
		{ID: "big", Kind: reflection.KindBigInt},
		{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		lifetimeProperty("pBig", "big", "big", false),
		{ID: "acc", Kind: reflection.KindClass, TypeName: "Acc", Children: []*reflection.RunType{makeRef("pBig")}},
		{ID: "uni", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("dat"), makeRef("acc")},
			SafeUnionChildren: []*reflection.RunType{makeRef("dat"), makeRef("acc")}},
	} {
		refTable[node.ID] = node
	}
	union := refTable["uni"]
	walker := NewWalker(union, "pjs_uni", FamilyByKey("prepareForJsonClone").Emitter)
	walker.RefTable = refTable
	walker.inlineCtx.InlineAllInternal = true
	walker.pushStack(union)
	ctx := walker.getEmitContext("v")
	code := unionPrepareForJsonCloneCode(union, ctx, "v", wireUnionOf(union, ctx, wireKeyed))
	if code.Type != CodeRB || code.Node == nil {
		t.Fatalf("union body: %s %q, want a block node", code.Type, code.Src())
	}
	listed := map[*codenode.Node]int{}
	for _, child := range code.Node.Children() {
		listed[child]++
	}
	for child, count := range listed {
		if count == 2 && child.Src() == "return [1,ctxFn0(v)];" {
			return
		}
	}
	t.Fatalf("want the class clone listed in both arms of:\n%s", code.Src())
}
