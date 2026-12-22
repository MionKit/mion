package typefunctions

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// accessorShapeNodes holds the reads whose spelling is easy to lose: a quoted key, a slot after a rest, a tagged pair.
func accessorShapeNodes() []*reflection.RunType {
	position0, position1, position2 := 0, 1, 2
	return append(quotedKeyNodes(),
		&reflection.RunType{ID: "num", Kind: reflection.KindNumber},
		&reflection.RunType{ID: "pDates", Kind: reflection.KindPropertySignature, Name: "a b", Child: makeRef("date")},
		&reflection.RunType{ID: "quoted", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pDates")}},
		&reflection.RunType{ID: "sm0", Kind: reflection.KindTupleMember, Position: &position0, Child: makeRef("str")},
		&reflection.RunType{ID: "sm1", Kind: reflection.KindTupleMember, Position: &position1, Flags: []string{"rest"}, Child: makeRef("str")},
		&reflection.RunType{ID: "sm2", Kind: reflection.KindTupleMember, Position: &position2, Child: makeRef("date")},
		&reflection.RunType{ID: "suffixed", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("sm0"), makeRef("sm1"), makeRef("sm2")}},
		&reflection.RunType{ID: "paired", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("num"), makeRef("date"), makeRef("big")}},
		&reflection.RunType{ID: "pUnwrap", Kind: reflection.KindPropertySignature, Name: "u", IsSafeName: true, Child: makeRef("paired")},
		&reflection.RunType{ID: "holdsPair", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pUnwrap")}},
	)
}

// TestAccessorShapes_AreListedValues: each read prints as before and stands in the tree as a value, with its step.
func TestAccessorShapes_AreListedValues(t *testing.T) {
	for _, row := range []struct {
		familyKey, id string
		read          string
		step          codenode.Step
	}{
		{"validate", "quoted", "v['a b']", codenode.StepMember},
		{"restoreFromJsonMutate", "quoted", "v['a b']", codenode.StepMember},
		{"validate", "suffixed", "v[(v.length - 1)]", codenode.StepFromEnd},
		{"validationErrors", "suffixed", "v[(v.length - 1)]", codenode.StepFromEnd},
		{"restoreFromJsonMutate", "suffixed", "v[(v.length - 1)]", codenode.StepFromEnd},
		{"restoreFromJsonMutate", "holdsPair", "v.u", codenode.StepUnwrap},
		{"prepareForJsonMutate", "map", "e0[1]", codenode.StepPosition},
	} {
		t.Run(row.familyKey+"_"+row.id, func(t *testing.T) {
			refTable := refTableOf(accessorShapeNodes()...)
			walker := NewWalker(refTable[row.id], "shape_"+row.id, FamilyByKey(row.familyKey).Emitter)
			walker.RefTable = refTable
			// The decode's paths turn a finished body into text, so the values are read off each frame.
			saved := framePopHook
			t.Cleanup(func() { framePopHook = saved })
			var listed []string
			framePopHook = func(walker *Walker, frame *codenode.Node) {
				nodes, _ := walkTree(frame)
				for _, node := range nodes {
					if accessor := node.Accessor(); accessor != nil && accessor.Step() == row.step {
						listed = append(listed, accessor.Text())
					}
				}
				saved(walker, frame)
			}
			text := compileText(walker).lineList()
			if !strings.Contains(text, row.read) || !slices.Contains(listed, row.read) {
				t.Errorf("want %q as a value with step %d, got the values %q in:\n%s", row.read, row.step, listed, text)
			}
		})
	}
}

// TestTreeCheck_AcceptsAValueUnderTwoParents: a value is built once and listed wherever it is read.
func TestTreeCheck_AcceptsAValueUnderTwoParents(t *testing.T) {
	item := codenode.Argument("v").Member("a", true)
	first, second := codenode.Code("check(", item, ")"), codenode.Code("use(", item, ")")
	root := codenode.Code(first, " && ", second, " && ", item)
	if got := root.Src(); got != "check(v.a) && use(v.a) && v.a" {
		t.Errorf("got %q", got)
	}
	checkFactoryTree("shared", root)
}

func TestTreeCheck_FailsOnAValueThatPrintsAnotherRead(t *testing.T) {
	walker := newTestWalker()
	recordLocal(walker, walker.getEmitContext(atText("v")).counter("i"))
	wrong := codenode.Argument("v").Member("a b", true)
	expectTreeCheckPanicFor(t, walker.FnName, codenode.Code("check(", wrong, ")"), "its steps say")
}
