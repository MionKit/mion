package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// rjsEntry renders the restoreFromJsonClone family for a dump and returns the entry for id.
func rjsEntry(t *testing.T, runTypes []*reflection.RunType, id string) string {
	t.Helper()
	return familyEntry(t, runTypes, "restoreFromJsonClone", id)
}

// templateKeyIndex is the index signature `[k: \`<prefix>${string}\`]: <valueID>`.
func templateKeyIndex(id, prefix, valueID string) []*reflection.RunType {
	key := &reflection.RunType{ID: id + "Key", Kind: reflection.KindTemplateLiteral, Literal: map[string]any{
		"templateLiteral": map[string]any{"texts": []any{prefix, ""}, "placeholders": []any{map[string]any{}}},
	}}
	sig := &reflection.RunType{ID: id, Kind: reflection.KindIndexSignature, Index: makeRef(key.ID), Child: makeRef(valueID)}
	return []*reflection.RunType{key, sig}
}

// A symbol-keyed or function-valued signature admits no wire key, and a dropped member's wire key has to go:
// each must rebuild from the declared shape.
func TestRestoreFromJsonClone_IndexSignatureRebuildTriggers(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	sym := &reflection.RunType{ID: "sym", Kind: reflection.KindSymbol}
	fn := &reflection.RunType{ID: "fn", Kind: reflection.KindFunction}
	propA := &reflection.RunType{ID: "pa", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("str")}
	method := &reflection.RunType{ID: "pm", Kind: reflection.KindMethodSignature, Name: "m"}
	symIdx := &reflection.RunType{ID: "symIdx", Kind: reflection.KindIndexSignature, Index: makeRef("sym"), Child: makeRef("num")}
	fnIdx := &reflection.RunType{ID: "fnIdx", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("fn")}
	numIdx := &reflection.RunType{ID: "numIdx", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("num")}
	shared := []*reflection.RunType{str, num, sym, fn, propA, method, symIdx, fnIdx, numIdx}

	rebuilt := map[string]*reflection.RunType{
		"symbol-keyed signature":    {ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("symIdx"), makeRef("pa")}},
		"function-valued signature": {ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("fnIdx"), makeRef("pa")}},
		"dropped declared sibling":  {ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("numIdx"), makeRef("pm")}},
	}
	for label, obj := range rebuilt {
		entry := rjsEntry(t, append(append([]*reflection.RunType{}, shared...), obj), "obj")
		if !strings.Contains(entry, "const r0={") {
			t.Errorf("[%s] must rebuild from the declared shape; got:\n%s", label, entry)
		}
	}
	// The dropped method's key is skipped by the sweep, every other key is copied.
	dropped := rjsEntry(t, append(append([]*reflection.RunType{}, shared...), rebuilt["dropped declared sibling"]), "obj")
	if !strings.Contains(dropped, "if(k0==='m')continue;r0[k0]=v[k0]}") {
		t.Errorf("a dropped declared sibling must be skipped and every other key copied; got:\n%s", dropped)
	}

	// Even a plain string-keyed record rebuilds into a fresh object so clone decode never mutates its input.
	open := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("numIdx")}}
	entry := rjsEntry(t, append(append([]*reflection.RunType{}, shared...), open), "obj")
	if !strings.Contains(entry, "const r0={}") {
		t.Errorf("a plain string-keyed record must still rebuild into a new object without mutating input; got:\n%s", entry)
	}
	if !strings.Contains(entry, unsafeKeyThrow(codenode.Key("k0", nil)).Src()) {
		t.Errorf("the rebuild walk must still refuse a prototype-named key; got:\n%s", entry)
	}
}

// A key matching no index pattern is validation's to refuse, so the rebuild copies it without the value transform.
// Two pattern signatures sharing a value type keep both arms.
func TestRestoreFromJsonClone_PatternKeysAreCopiedNotDropped(t *testing.T) {
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	method := &reflection.RunType{ID: "pm", Kind: reflection.KindMethodSignature, Name: "m"}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("idxA"), makeRef("idxB"), makeRef("pm")}}
	runTypes := append(append([]*reflection.RunType{num, method, obj}, templateKeyIndex("idxA", "a_", "num")...), templateKeyIndex("idxB", "b_", "num")...)
	entry := rjsEntry(t, runTypes, "obj")
	for _, regex := range []string{`new RegExp("^a_`, `new RegExp("^b_`} {
		if !strings.Contains(entry, regex) {
			t.Errorf("both pattern arms must hoist their regex; got:\n%s", entry)
		}
	}
	if !strings.Contains(entry, "if(re1.test(k0)){r0[k0]=v[k0];continue}r0[k0]=v[k0]}") {
		t.Errorf("a key matching no pattern must still be copied after the last arm; got:\n%s", entry)
	}
	if !strings.Contains(entry, "if(k0==='m')continue;") {
		t.Errorf("the dropped method's key must be skipped; got:\n%s", entry)
	}
}

// The remaining rebuild positions render, each with the rebuild where the
// object sits: under a named class's serializer registry branch, inside a Map's
// value slot, and through a circular type's tuple slot.
func TestRestoreFromJsonClone_RebuildPositions(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	propA := &reflection.RunType{ID: "pa", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("str")}
	inner := &reflection.RunType{ID: "inner", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pa")}}
	cls := &reflection.RunType{ID: "cls", Kind: reflection.KindClass, SubKind: reflection.SubKindNone, TypeName: "Account", Children: []*reflection.RunType{makeRef("pa")}}
	position0, position1 := 0, 1
	mapKey := &reflection.RunType{ID: "mk", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Name: "key", Position: &position0, Child: makeRef("str")}
	mapValue := &reflection.RunType{ID: "mv", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Name: "value", Position: &position1, Child: makeRef("inner")}
	mapNode := &reflection.RunType{ID: "map", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, TypeName: "Map", Arguments: []*reflection.RunType{makeRef("mk"), makeRef("mv")}}
	slot0 := &reflection.RunType{ID: "tm0", Kind: reflection.KindTupleMember, Position: &position0, Child: makeRef("str")}
	slot1 := &reflection.RunType{ID: "tm1", Kind: reflection.KindTupleMember, Position: &position1, Optional: true, Child: makeRef("self")}
	tuple := &reflection.RunType{ID: "tup", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tm0"), makeRef("tm1")}}
	propList := &reflection.RunType{ID: "plist", Kind: reflection.KindProperty, Name: "list", IsSafeName: true, Child: makeRef("tup")}
	self := &reflection.RunType{ID: "self", Kind: reflection.KindObjectLiteral, TypeName: "Self", IsCircular: true, Children: []*reflection.RunType{makeRef("plist")}}
	runTypes := []*reflection.RunType{str, propA, inner, cls, mapKey, mapValue, mapNode, slot0, slot1, tuple, propList, self}

	class := rjsEntry(t, runTypes, "cls")
	if !strings.Contains(class, "if(v.a!==undefined)ci0.a=v.a;") || !strings.Contains(class, "const r0={a:v.a};") {
		t.Errorf("a named class must rebuild its declared shape under the serializer registry branch; got:\n%s", class)
	}
	mapEntry := rjsEntry(t, runTypes, "map")
	if !strings.Contains(mapEntry, "new Map()") || !strings.Contains(mapEntry, ".set(") || strings.Contains(mapEntry, "v[e0][1]=") {
		t.Errorf("a Map of objects must rebuild each value into a new Map without mutating v; got:\n%s", mapEntry)
	}
	circular := rjsEntry(t, runTypes, "self")
	// The self-call carries this family's own prefix, read from the registry: a hardcoded hash rots on every rename.
	selfCall := operations.PlainHash("restoreFromJsonClone") + "_self("
	if !strings.Contains(circular, "const r0={list:") || !strings.Contains(circular, selfCall) {
		t.Errorf("a circular type must rebuild itself and recurse through its tuple slot; got:\n%s", circular)
	}
}

// `{d: Date}` restores its member on both walks; a child whose print is read as empty drops it silently.
func TestRestoreFromJsonClone_DateMemberRestored(t *testing.T) {
	nodes := []*reflection.RunType{
		{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		{ID: "pD", Kind: reflection.KindPropertySignature, Name: "d", IsSafeName: true, Child: makeRef("dat")},
		{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pD")}},
	}
	guard := "if(typeof v==='object'&&v!==null&&!Array.isArray(v)&&!(v instanceof Date)&&" +
		"!(v instanceof Map)&&!(v instanceof Set)&&!(v instanceof RegExp)){"
	plain := rjsEntry(t, nodes, "obj")
	if want := guard + "let p0=v.d;p0=typeof p0==='string'?new Date(p0):p0;const r0={d:p0};v=r0}return v"; !strings.Contains(plain, want) {
		t.Errorf("plain restore: want %q in:\n%s", want, plain)
	}
	typed := joinEntries(t, FamilyByKey("restoreFromJsonClone").Collect(protocol.Dump{RunTypes: nodes}, RenderOpts{EmitMode: constants.EmitBoth},
		[]ExtraRoot{typedVariantRoot("obj")}))
	for _, want := range []string{
		"const ctxFn0=function(v){if(typeof v.d==='string')return new Date(v.d);throw utl.invalid('string','$.d',utl.kindOf(v.d))}",
		guard + "return {d:ctxFn0(v)}}throw utl.invalid('object','$',utl.kindOf(v))",
	} {
		if !strings.Contains(typed, want) {
			t.Errorf("typed restore: want %q in:\n%s", want, typed)
		}
	}
}

// TestRestoredObject_ReturnedWhereNothingFollows: a root typed wire body returns the object it builds, unless a write,
// a check, a class handler or a parent's literal still needs it by name. Typed or not, the JS is the same.
func TestRestoredObject_ReturnedWhereNothingFollows(t *testing.T) {
	str, num := &reflection.RunType{ID: "str", Kind: reflection.KindString}, &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	symbol, none := &reflection.RunType{ID: "sym", Kind: reflection.KindSymbol}, &reflection.RunType{ID: "none", Kind: reflection.KindUndefined}
	refs := map[string]*reflection.RunType{"str": str, "num": num, "sym": symbol, "none": none}
	add := func(id string, members ...*reflection.RunType) *reflection.RunType {
		refs[id] = objectOf(id, members...)
		return refs[id]
	}
	required, optional := lifetimeProperty("pA", "a", "str", false), lifetimeProperty("pB", "b", "str", true)
	index := &reflection.RunType{ID: "idx", Kind: reflection.KindIndexSignature, Index: str, Child: str}
	add("inner", required)
	add("parent", lifetimeProperty("pO", "o", "inner", false))
	names := add("names", required)
	names.PropNames = []*reflection.RunType{str}
	add("withOptional", required, optional)
	add("withIndex", required, index)
	add("withSymbolIndex", required, &reflection.RunType{ID: "sIdx", Kind: reflection.KindIndexSignature, Index: symbol, Child: num})
	add("withInherited", required, lifetimeProperty("pU", "toString", "none", true))
	registered := add("registered", required)
	registered.Kind, registered.TypeName = reflection.KindClass, "Ptrg"
	const local, literal = "return r0", "return {a:"
	compact := ParseEmitter{strategy: parseStrategyCompact}
	for _, row := range []struct {
		id, tag string
		emitter Emitter
		want    string
	}{
		{"inner", "rjs", RestoreFromJsonCloneEmitter{}, literal},
		{"inner", "cjr", CompactFromJsonEmitter{}, literal},
		{"inner", "prs", ParseEmitter{}, literal},
		{"inner", "prc", compact, literal},
		{"parent", "prs", ParseEmitter{}, "return {o:r1}"},
		{"names", "prs", ParseEmitter{}, local},
		{"names", "prc", compact, local},
		{"inner", "prst", ParseEmitter{keyCheck: keyCheckAll}, local},
		{"inner", "pruk", ParseEmitter{keyCheck: keyCheckUnionMembers}, literal},
		{"inner", "prck", ParseEmitter{strategy: parseStrategyCompact, keyCheck: keyCheckUnionMembers}, literal},
		{"withOptional", "rjs", RestoreFromJsonCloneEmitter{}, local},
		{"withOptional", "cjr", CompactFromJsonEmitter{}, local},
		{"withOptional", "prs", ParseEmitter{}, local},
		{"withOptional", "prc", compact, local},
		{"withIndex", "rjs", RestoreFromJsonCloneEmitter{}, local},
		{"withIndex", "prs", ParseEmitter{}, local},
		{"withSymbolIndex", "rjs", RestoreFromJsonCloneEmitter{}, local},
		{"withSymbolIndex", "prs", ParseEmitter{}, local},
		{"withInherited", "prs", ParseEmitter{}, literal},
		{"registered", "rjs", RestoreFromJsonCloneEmitter{}, ".des(r0)}"},
		{"registered", "prs", ParseEmitter{}, ".des(r0)}"},
	} {
		compile := func(typed bool) printedText {
			walker := newTypedWireTestWalker(refs[row.id], row.tag, row.emitter, refs)
			walker.Typed = typed
			if row.id == registered.ID {
				walker.Profile, walker.ClassRegistrations = scriptcProfile(), map[string]ClassRegistration{registered.ID: {}}
			}
			return compileText(walker).inner
		}
		inner := compile(true)
		if !strings.Contains(inner.js, row.want) || !strings.Contains(inner.ts, row.want) {
			t.Errorf("%s of %s: no %q in:\n%s\n%s", row.tag, row.id, row.want, inner.js, inner.ts)
		}
		if untyped := compile(false).js; untyped != inner.js {
			t.Errorf("%s of %s: untyped JS\n%s\ntyped JS\n%s", row.tag, row.id, untyped, inner.js)
		}
		if row.want == literal && strings.Contains(inner.js, "r0") {
			t.Errorf("%s of %s names the object it returns:\n%s", row.tag, row.id, inner.js)
		}
	}
}
