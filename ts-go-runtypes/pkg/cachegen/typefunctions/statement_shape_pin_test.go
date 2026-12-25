package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// compileShapePin compiles root with one family's emitter and returns the inner function.
func compileShapePin(t *testing.T, familyKey string, root *reflection.RunType, types map[string]*reflection.RunType, fixedTuples bool) string {
	t.Helper()
	walker := NewWalker(root, "pin", FamilyByKey(familyKey).Emitter)
	walker.RefTable = types
	walker.FixedTuples = fixedTuples
	compiled := compileText(walker)
	if compiled.unsupported {
		t.Fatalf("%s: unsupported", familyKey)
	}
	return compiled.inner.js
}

func expectShapePin(t *testing.T, familyKey string, root *reflection.RunType, types map[string]*reflection.RunType, want string) {
	t.Helper()
	if got := compileShapePin(t, familyKey, root, types, false); got != want {
		t.Errorf("%s %s:\n got %q\nwant %q", familyKey, root.ID, got, want)
	}
}

func dateTupleTypes() map[string]*reflection.RunType {
	position0, position1 := 0, 1
	types := map[string]*reflection.RunType{
		"dat": {Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		"dts": {Kind: reflection.KindArray, Child: makeRef("dat")},
		"str": {Kind: reflection.KindString},
		"uni": {Kind: reflection.KindUnion,
			Children: []*reflection.RunType{makeRef("dts"), makeRef("str")}, SafeUnionChildren: []*reflection.RunType{makeRef("dts"), makeRef("str")}},
		"rst": {Kind: reflection.KindTupleMember, Position: &position0, Flags: []string{"rest"}, Child: makeRef("dat")},
		"rs1": {Kind: reflection.KindTupleMember, Position: &position1, Flags: []string{"rest"}, Child: makeRef("dat")},
		"fst": {Kind: reflection.KindTupleMember, Position: &position0, Child: makeRef("dat")},
		"tpr": {Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("rst")}},
		"tp2": {Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("fst"), makeRef("rs1")}},
	}
	for id, rt := range types {
		rt.ID = id
	}
	return types
}

// `Date[] | string`: the union's guard answers the array member's own.
func TestStatementShape_DecodeUnionKeepsOneArrayGuard(t *testing.T) {
	types := dateTupleTypes()
	expectShapePin(t, "restoreFromJsonMutate", types["uni"], types,
		"function pin(v){if (Array.isArray(v)) {for (let i0 = 0; i0 < v.length; i0++) {v[i0] = typeof v[i0] === 'string' ? new Date(v[i0]) : v[i0]}} return v}")
}

func TestStatementShape_TupleRestoreGuardsItsArrayOnce(t *testing.T) {
	types := dateTupleTypes()
	expectShapePin(t, "restoreFromJsonMutate", types["tpr"], types,
		"function pin(v){if (Array.isArray(v)) {for (let i0 = 0; i0 < v.length; i0++) {v[i0] = typeof v[i0] === 'string' ? new Date(v[i0]) : v[i0]}} return v}")
	expectShapePin(t, "restoreFromJsonMutate", types["tp2"], types,
		"function pin(v){if (Array.isArray(v)) {v[0] = typeof v[0] === 'string' ? new Date(v[0]) : v[0];"+
			"for (let i0 = 1; i0 < v.length; i0++) {v[i0] = typeof v[i0] === 'string' ? new Date(v[i0]) : v[i0]}} return v}")
}

// A tuple embeds its rest loop without the loop's own `return true`.
func TestStatementShape_ValidateTupleEmbedsTheRestLoop(t *testing.T) {
	types := dateTupleTypes()
	expectShapePin(t, "validate", types["tp2"], types,
		"function pin(v){if (!Array.isArray(v)) return false;\nconst r0 = ((v[0] instanceof Date && !isNaN(v[0].getTime())));\nif (!(r0)) return false;\n"+
			"for (let i0 = 1; i0 < v.length; i0++) {\nconst r1 = (v[i0] instanceof Date && !isNaN(v[i0].getTime()));\nif (!(r1)) return false;\n}\n\nreturn true}")
}

// An enum with no values validates to a constant `false`, which discriminates nothing, so it is not inlined.
func TestStatementShape_InlineLeafRefusesAConstant(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	ctx := &EmitContext{accessor: codenode.Argument("v"), walker: NewWalker(str, "pin", ValidateEmitter{})}
	if check := tryInlineLeafValidateCheck(&reflection.RunType{ID: "enm", Kind: reflection.KindEnum}, ctx, codenode.Argument("v")); check != nil {
		t.Fatalf("an empty enum inlined %q, want it refused", check.Src())
	}
	if check := tryInlineLeafValidateCheck(str, ctx, codenode.Argument("v")); check.Src() != "typeof v === 'string'" {
		t.Fatalf("a string member inlined %q, want typeof v === 'string'", check.Src())
	}
}

// A Set with no item type keeps its items as they are, so the typed restore builds the Set straight from the array.
func TestStatementShape_TypedSetRestoreWithNoItemTypeCopiesTheArray(t *testing.T) {
	body := renderTypedWireModule(t, mkIterable(reflection.SubKindSet, mkStr()), "restoreFromJsonClone")
	if !strings.Contains(body, "if (Array.isArray(v)) return new Set(v);") || strings.Contains(body, ".add(") {
		t.Errorf("want the Set built straight from the array; got:\n%s", body)
	}
}

func TestStatementShape_DecodeUnionOfATupleKeepsOneArrayGuard(t *testing.T) {
	types := dateTupleTypes()
	for _, member := range []string{"tpr", "tp2"} {
		types["u"+member] = &reflection.RunType{ID: "u" + member, Kind: reflection.KindUnion,
			Children:          []*reflection.RunType{makeRef(member), makeRef("str")},
			SafeUnionChildren: []*reflection.RunType{makeRef(member), makeRef("str")}}
	}
	for _, family := range []string{"restoreFromJsonMutate", "restoreFromJsonClone"} {
		for _, fixedTuples := range []bool{false, true} {
			for _, root := range []string{"utpr", "utp2"} {
				body := compileShapePin(t, family, types[root], types, fixedTuples)
				if !strings.Contains(body, "Array.isArray(v)") {
					t.Fatalf("%s %s fixed=%v: want an array restore, got %q", family, root, fixedTuples, body)
				}
				if strings.Contains(body, "if (Array.isArray(v)) {if (Array.isArray(v))") {
					t.Errorf("%s %s fixed=%v: the array guard repeats: %q", family, root, fixedTuples, body)
				}
			}
		}
	}
}
