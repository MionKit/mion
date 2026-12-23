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
		&reflection.RunType{ID: "pInherited", Kind: reflection.KindPropertySignature, Name: "toString", IsSafeName: true, Optional: true, Child: makeRef("str")},
		&reflection.RunType{ID: "inherited", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pInherited")}},
		&reflection.RunType{ID: "pairedInherited", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("num"), makeRef("date"), makeRef("big"), makeRef("inherited")}},
		&reflection.RunType{ID: "la", Kind: reflection.KindLiteral, Literal: "a"},
		&reflection.RunType{ID: "lb", Kind: reflection.KindLiteral, Literal: "b"},
		&reflection.RunType{ID: "pKindA", Kind: reflection.KindPropertySignature, Name: "kind", IsSafeName: true, Child: makeRef("la")},
		&reflection.RunType{ID: "pKindB", Kind: reflection.KindPropertySignature, Name: "kind", IsSafeName: true, Child: makeRef("lb")},
		&reflection.RunType{ID: "pBig", Kind: reflection.KindPropertySignature, Name: "x", IsSafeName: true, Child: makeRef("big")},
		&reflection.RunType{ID: "pDate", Kind: reflection.KindPropertySignature, Name: "x", IsSafeName: true, Child: makeRef("date")},
		&reflection.RunType{ID: "kindA", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pKindA"), makeRef("pBig")}},
		&reflection.RunType{ID: "kindB", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pKindB"), makeRef("pDate")}},
		&reflection.RunType{ID: "pairedKinds", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("num"), makeRef("date"), makeRef("big"), makeRef("kindA"), makeRef("kindB")}},
		&reflection.RunType{ID: "pSecret", Kind: reflection.KindProperty, Name: "secret", IsSafeName: true, Flags: []string{reflection.FlagAccessor}, Child: makeRef("date")},
		&reflection.RunType{ID: "withGetter", Kind: reflection.KindClass, TypeName: "Acc", Children: []*reflection.RunType{makeRef("pSecret")}},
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
		{"prepareForJsonMutate", "withGetter", "v.secret", codenode.StepMember},
		{"prepareForJsonMutate", "map", "e0[1]", codenode.StepPosition},
	} {
		t.Run(row.familyKey+"_"+row.id, func(t *testing.T) {
			nodes, text := shapeNodes(t, row.familyKey, row.id)
			var listed []string
			for _, node := range nodes {
				if accessor := node.Accessor(); accessor != nil && accessor.Step() == row.step {
					listed = append(listed, accessor.Text())
				}
			}
			if !strings.Contains(text, row.read) || !slices.Contains(listed, row.read) {
				t.Errorf("want %q as a value with step %d, got the values %q in:\n%s", row.read, row.step, listed, text)
			}
		})
	}
}

// shapeNodes compiles the shape: the nodes of every frame, and the text.
func shapeNodes(t *testing.T, familyKey, id string) ([]*codenode.Node, string) {
	refTable := refTableOf(accessorShapeNodes()...)
	walker := NewWalker(refTable[id], "shape_"+id, FamilyByKey(familyKey).Emitter)
	walker.RefTable = refTable
	// The decode's paths turn a finished body into text, so the nodes are read off each frame.
	saved := framePopHook
	t.Cleanup(func() { framePopHook = saved })
	var nodes []*codenode.Node
	framePopHook = func(walker *Walker, frame *codenode.Node) {
		reached, _ := walkTree(frame)
		nodes = append(nodes, reached...)
		saved(walker, frame)
	}
	text := compileText(walker).lineList()
	return nodes, text.js
}

// TestUnionRestore_ReadsTheUnwrappedValue: after `v = v[1]` every read of the object arm starts from the new `v`.
func TestUnionRestore_ReadsTheUnwrappedValue(t *testing.T) {
	for _, row := range []struct{ familyKey, id, within string }{
		{"restoreFromJsonMutate", "pairedKinds", " === 'a'"},
		{"restoreFromJsonClone", "pairedKinds", " === 'a'"},
		{"restoreFromJsonClone", "pairedInherited", "propertyIsEnumerable"},
		{"compactFromJson", "pairedKinds", " === 'a'"},
	} {
		t.Run(row.familyKey+"_"+row.id, func(t *testing.T) {
			nodes, text := shapeNodes(t, row.familyKey, row.id)
			reads := 0
			for _, node := range nodes {
				if !strings.Contains(codenode.OwnText(node, codenode.TS), row.within) {
					continue
				}
				for _, child := range node.Children() {
					root := child.Accessor()
					for root != nil && root.Step() != codenode.StepUnwrap && root.Base() != nil {
						root = root.Base()
					}
					if root == nil || root.Step() != codenode.StepUnwrap {
						t.Errorf("%q reads %q as it was before the unwrap", codenode.OwnText(node, codenode.TS), child.Src())
					}
					reads++
				}
			}
			if reads == 0 {
				t.Errorf("no read found within %q in:\n%s", row.within, text)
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
	recordLocal(walker, walker.getEmitContext(codenode.Argument("v")).counter("i"))
	wrong := codenode.Argument("v").Member("a b", true)
	expectTreeCheckPanicFor(t, walker.FnName, codenode.Code("check(", wrong, ")"), "its steps say")
}
