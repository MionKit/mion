package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"strings"
)

// compileShapePin compiles root with one family's emitter and returns the inner function and its noop flag.
func compileShapePin(t *testing.T, familyKey string, root *reflection.RunType, types []*reflection.RunType, keepNoops bool) (string, bool) {
	t.Helper()
	walker := NewWalker(root, "pin", FamilyByKey(familyKey).Emitter)
	walker.RefTable = map[string]*reflection.RunType{}
	for _, rt := range types {
		walker.RefTable[rt.ID] = rt
	}
	walker.disableNoopElision = keepNoops
	innerFn, isNoop, isUnsupported := walker.Compile()
	if isUnsupported {
		t.Fatalf("%s: unsupported", familyKey)
	}
	return innerFn, isNoop
}

func expectShapePin(t *testing.T, familyKey string, root *reflection.RunType, types []*reflection.RunType, want string) {
	t.Helper()
	if got, _ := compileShapePin(t, familyKey, root, types, false); got != want {
		t.Errorf("%s %s:\n got %q\nwant %q", familyKey, root.ID, got, want)
	}
}

// An optional `any` property's own result is empty, so the body is its child's constant `true`: still a noop.
func TestStatementShape_ValidateNoopOnALowerFramesConstantTrue(t *testing.T) {
	anyType := &reflection.RunType{ID: "any", Kind: reflection.KindAny}
	prop := &reflection.RunType{ID: "prp", Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Optional: true, Child: makeRef("any")}
	code, isNoop := compileShapePin(t, "validate", prop, []*reflection.RunType{anyType, prop}, true)
	if want := "function pin(v){return true}"; !isNoop || code != want {
		t.Fatalf("got %q noop=%v, want %q noop=true", code, isNoop, want)
	}
}

func dateTupleTypes() []*reflection.RunType {
	position0, position1 := 0, 1
	return []*reflection.RunType{
		{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		{ID: "dts", Kind: reflection.KindArray, Child: makeRef("dat")},
		{ID: "str", Kind: reflection.KindString},
		{ID: "uni", Kind: reflection.KindUnion,
			Children: []*reflection.RunType{makeRef("dts"), makeRef("str")}, SafeUnionChildren: []*reflection.RunType{makeRef("dts"), makeRef("str")}},
		{ID: "rst", Kind: reflection.KindTupleMember, Position: &position0, Flags: []string{"rest"}, Child: makeRef("dat")},
		{ID: "rs1", Kind: reflection.KindTupleMember, Position: &position1, Flags: []string{"rest"}, Child: makeRef("dat")},
		{ID: "fst", Kind: reflection.KindTupleMember, Position: &position0, Child: makeRef("dat")},
		{ID: "tpr", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("rst")}},
		{ID: "tp2", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("fst"), makeRef("rs1")}},
	}
}

func dateTupleType(types []*reflection.RunType, id string) *reflection.RunType {
	for _, rt := range types {
		if rt.ID == id {
			return rt
		}
	}
	panic("no fixture " + id)
}

// `Date[] | string`: the array member's rebuild opens on its own kind guard, so the decode union does not wrap it again.
func TestStatementShape_DecodeUnionKeepsOneArrayGuard(t *testing.T) {
	types := dateTupleTypes()
	expectShapePin(t, "restoreFromJsonMutate", dateTupleType(types, "uni"), types,
		"function pin(v){if (Array.isArray(v)) {for (let i0 = 0; i0 < v.length; i0++) {v[i0] = typeof v[i0] === 'string' ? new Date(v[i0]) : v[i0]}} return v}")
}

// `[...Date[]]`: every part opens on the tuple guard, so the tuple adds none; `[Date, ...Date[]]` wraps its parts.
func TestStatementShape_TupleRestoreGuardsOnlyUnguardedParts(t *testing.T) {
	types := dateTupleTypes()
	expectShapePin(t, "restoreFromJsonMutate", dateTupleType(types, "tpr"), types,
		"function pin(v){if (Array.isArray(v)) {for (let i0 = 0; i0 < v.length; i0++) {v[i0] = typeof v[i0] === 'string' ? new Date(v[i0]) : v[i0]}} return v}")
	expectShapePin(t, "restoreFromJsonMutate", dateTupleType(types, "tp2"), types,
		"function pin(v){if (Array.isArray(v)) {v[0] = typeof v[0] === 'string' ? new Date(v[0]) : v[0];"+
			"if (Array.isArray(v)) {for (let i0 = 1; i0 < v.length; i0++) {v[i0] = typeof v[i0] === 'string' ? new Date(v[i0]) : v[i0]}}} return v}")
}

// A tuple embeds its rest loop without the loop's own `return true`.
func TestStatementShape_ValidateTupleEmbedsTheRestLoop(t *testing.T) {
	types := dateTupleTypes()
	expectShapePin(t, "validate", dateTupleType(types, "tp2"), types,
		"function pin(v){if (!Array.isArray(v)) return false;\nconst r0 = ((v[0] instanceof Date && !isNaN(v[0].getTime())));\nif (!(r0)) return false;\n"+
			"for (let i0 = 1; i0 < v.length; i0++) {\nconst r1 = (v[i0] instanceof Date && !isNaN(v[i0].getTime()));\nif (!(r1)) return false;\n}\n\nreturn true}")
}

// An enum with no values validates to a constant `false`: no discriminating power, so the union dispatch does not inline it.
func TestStatementShape_InlineLeafRefusesAConstant(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	ctx := &EmitContext{Vλl: "v", walker: NewWalker(str, "pin", ValidateEmitter{})}
	if code, ok := tryInlineLeafValidateCheck(&reflection.RunType{ID: "enm", Kind: reflection.KindEnum}, ctx, "v"); ok {
		t.Fatalf("an empty enum inlined %q, want it refused", code)
	}
	if code, ok := tryInlineLeafValidateCheck(str, ctx, "v"); !ok || code != "typeof v === 'string'" {
		t.Fatalf("a string member inlined %q ok=%v, want typeof v === 'string'", code, ok)
	}
}

// A Set with no item type keeps its items as they are, so the typed restore builds the Set straight from the array.
func TestStatementShape_TypedSetRestoreWithNoItemTypeCopiesTheArray(t *testing.T) {
	body := renderTypedWireModule(t, mkIterable(reflection.SubKindSet, mkStr()), "restoreFromJsonClone")
	if !strings.Contains(body, "if (Array.isArray(v)) return new Set(v);") || strings.Contains(body, ".add(") {
		t.Errorf("want the Set built straight from the array; got:\n%s", body)
	}
}

// A union member that is a tuple restore is already the block under the member's array guard: no second copy.
func TestStatementShape_DecodeUnionOfATupleKeepsOneArrayGuard(t *testing.T) {
	types := dateTupleTypes()
	for _, member := range []string{"tpr", "tp2"} {
		types = append(types, &reflection.RunType{ID: "u" + member, Kind: reflection.KindUnion,
			Children:          []*reflection.RunType{makeRef(member), makeRef("str")},
			SafeUnionChildren: []*reflection.RunType{makeRef(member), makeRef("str")}})
	}
	for _, family := range []string{"restoreFromJsonMutate", "restoreFromJsonClone"} {
		for _, fixedTuples := range []bool{false, true} {
			for _, root := range []string{"utpr", "utp2"} {
				walker := NewWalker(dateTupleType(types, root), "pin", FamilyByKey(family).Emitter)
				walker.RefTable = map[string]*reflection.RunType{}
				for _, rt := range types {
					walker.RefTable[rt.ID] = rt
				}
				walker.FixedTuples = fixedTuples
				body, _, unsupported := walker.Compile()
				if unsupported || !strings.Contains(body, "Array.isArray(v)") {
					t.Fatalf("%s %s fixed=%v: want an array restore, got %q", family, root, fixedTuples, body)
				}
				if strings.Contains(body, "if (Array.isArray(v)) {if (Array.isArray(v))") {
					t.Errorf("%s %s fixed=%v: the array guard repeats: %q", family, root, fixedTuples, body)
				}
			}
		}
	}
}
