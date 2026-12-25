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

// expectWholePin also pins the lines hoisted above the function.
func expectWholePin(t *testing.T, familyKey string, root *reflection.RunType, types map[string]*reflection.RunType, want string) {
	t.Helper()
	walker := NewWalker(root, "pin", FamilyByKey(familyKey).Emitter)
	walker.RefTable = types
	if got := compileText(walker).all().js; got != want {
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
		"function pin(v){if (Array.isArray(v)) {for (let i0 = 0; i0 < v.length; i0++) {v[i0] = typeof v[i0] === 'string' ? new Date(v[i0]) : v[i0]}}return v}")
}

func TestStatementShape_TupleRestoreGuardsItsArrayOnce(t *testing.T) {
	types := dateTupleTypes()
	expectShapePin(t, "restoreFromJsonMutate", types["tpr"], types,
		"function pin(v){if (Array.isArray(v)) {for (let i0 = 0; i0 < v.length; i0++) {v[i0] = typeof v[i0] === 'string' ? new Date(v[i0]) : v[i0]}}return v}")
	expectShapePin(t, "restoreFromJsonMutate", types["tp2"], types,
		"function pin(v){if (Array.isArray(v)) {v[0] = typeof v[0] === 'string' ? new Date(v[0]) : v[0];"+
			"for (let i0 = 1; i0 < v.length; i0++) {v[i0] = typeof v[i0] === 'string' ? new Date(v[i0]) : v[i0]}}return v}")
}

// A tuple embeds its rest loop without the loop's own `return true`.
func TestStatementShape_ValidateTupleEmbedsTheRestLoop(t *testing.T) {
	types := dateTupleTypes()
	expectShapePin(t, "validate", types["tp2"], types,
		"function pin(v){if (!Array.isArray(v)) return false;if (!(v[0] instanceof Date && !isNaN(v[0].getTime()))) return false;"+
			"for (let i0 = 1; i0 < v.length; i0++) {if (!(v[i0] instanceof Date && !isNaN(v[i0].getTime()))) return false;}return true}")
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

// An item check that always holds is dropped, one that never holds leaves only the empty list.
func TestStatementShape_ValidateLoopWritesOnlyChecksThatCanFail(t *testing.T) {
	types := dateTupleTypes()
	listOf := func(kind reflection.ReflectionKind) *reflection.RunType {
		return &reflection.RunType{ID: "list", Kind: reflection.KindArray, Child: &reflection.RunType{ID: "item", Kind: kind}}
	}
	expectShapePin(t, "validate", listOf(reflection.KindNumber), types,
		"function pin(v){if (!Array.isArray(v)) return false;for (let i0 = 0; i0 < v.length; i0++) {if (!Number.isFinite(v[i0])) return false;}return true}")
	expectShapePin(t, "validate", listOf(reflection.KindAny), types, "function pin(v){return Array.isArray(v)}")
	expectShapePin(t, "validate", listOf(reflection.KindNever), types, "function pin(v){return Array.isArray(v) && v.length === 0}")
	position0, position1 := 0, 1
	any1 := &reflection.RunType{ID: "any1", Kind: reflection.KindAny}
	loose := &reflection.RunType{ID: "loose", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{ID: "l0", Kind: reflection.KindTupleMember, Position: &position0, Child: makeRef("str")},
		{ID: "l1", Kind: reflection.KindTupleMember, Position: &position1, Flags: []string{"rest"}, Child: any1}}}
	expectShapePin(t, "validate", loose, types, "function pin(v){if (!Array.isArray(v)) return false;if (!(typeof v[0] === 'string')) return false;return true}")
	loose.Children[1].Child = &reflection.RunType{ID: "nev", Kind: reflection.KindNever}
	expectShapePin(t, "validate", loose, types, "function pin(v){if (!Array.isArray(v)) return false;if (!(typeof v[0] === 'string')) return false;for (let i0 = 1; i0 < v.length; i0++) {if (!false) return false;}return true}")
	loose.Children[1].Flags = nil
	expectShapePin(t, "validate", loose, types, "function pin(v){if (!Array.isArray(v)) return false;if (v.length > 2) return false;if (!(typeof v[0] === 'string')) return false;if (!false) return false;return true}")
	expectWholePin(t, "validate", objectOf("rec", &reflection.RunType{ID: "ix", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("str")}), types, "const ctxFn0 = function(v){for (const k0 in v) { if (k0.length === 9 && k0 === '__proto__') return false; if (!(typeof v[k0] === 'string')) return false;} return true}function pin(v){return typeof v === 'object' && v !== null && (!Array.isArray(v) && Object.prototype.toString.call(v) === '[object Object]') && ctxFn0(v)}")
}

// A union arm that ends in a block needs no `;`, and a presence guard is grouped once.
func TestStatementShape_UnionObjectArmsJoinWithoutWaste(t *testing.T) {
	types := dateTupleTypes()
	property := func(id, name, child string, optional bool) *reflection.RunType {
		types[id] = &reflection.RunType{ID: id, Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true, Optional: optional, Child: makeRef(child)}
		return makeRef(id)
	}
	types["fun"] = &reflection.RunType{ID: "fun", Kind: reflection.KindFunction}
	types["num"] = &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	unionOf := func(members ...*reflection.RunType) *reflection.RunType {
		union := &reflection.RunType{ID: "un", Kind: reflection.KindUnion}
		for _, member := range members {
			types[member.ID] = member
			union.Children = append(union.Children, makeRef(member.ID))
		}
		union.SafeUnionChildren = union.Children
		return union
	}
	types["big"] = &reflection.RunType{ID: "big", Kind: reflection.KindBigInt}
	expectWholePin(t, "prepareForJsonMutate", unionOf(objectOf("oa", property("pd", "d", "big", true)), types["str"], types["big"]), types, "const fuEncErr = '[mion] Can not json encode union: item does not belong to the union'function pin(v){if (typeof v === 'string') {v = [1, v]} else if (typeof v === 'bigint') {v = v.toString();v = [2, v]} else if (typeof v === 'object' && v !== null) {if (v.d !== undefined) {v.d = v.d.toString()}v = [-1, v]} else { throw new Error(fuEncErr) }return v}")
	expectWholePin(t, "prepareForJsonClone", unionOf(objectOf("ob", property("pa", "a", "num", false), property("pf", "f", "dat", false)),
		objectOf("oc", property("pb", "b", "num", false), property("pg", "f", "fun", false))), types, "const ctxFn0 = function(v){const _r={};if (v.a !== undefined) _r.a=v.a;if (v.f !== undefined && (typeof v.f === 'object' && v.f !== null && (v.f instanceof Date && !isNaN(v.f.getTime())))) _r.f=v.f.toISOString();if (v.b !== undefined) _r.b=v.b;return _r;};\nconst fuEncErr = '[mion] Can not json encode union: item does not belong to the union'function pin(v){if (typeof v === 'object' && v !== null) return ctxFn0(v); throw new Error(fuEncErr)}")
}

// `continue` is written only where code follows in the loop.
func TestStatementShape_ParseMutatePatternArmEndsTheLoop(t *testing.T) {
	types := dateTupleTypes()
	for _, rt := range append(templateKeyIndex("idx", "d_", "dat"), &reflection.RunType{ID: "any", Kind: reflection.KindAny}) {
		types[rt.ID] = rt
	}
	types["all"] = &reflection.RunType{ID: "all", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("any")}
	expectShapePin(t, "parseMutate", objectOf("rec", makeRef("idx"), makeRef("all")), types, "function pin(v){if (!(typeof v === 'object' && v !== null && !Array.isArray(v) && Object.prototype.toString.call(v) === '[object Object]')) throw utl.invalid('object','$',utl.kindOf(v));for (const k0 in v) {if (k0.length === 9 && k0 === '__proto__') throw new Error('[mion] Unsafe property name: ' + k0);if (reIdx0.test(k0)) {let el0 = v[k0];if (typeof el0 !== 'string') throw utl.invalid('string','$.'+k0,utl.kindOf(el0));const d0 = new Date(el0);if (Number.isNaN(d0.getTime())) throw utl.invalid('date','$.'+k0,utl.kindOf(el0));el0 = d0;v[k0] = el0;}}return v}")
}
