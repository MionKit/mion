package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// quotedKeyNodes is the type table the quoted-key test picks its two properties from: shapes that open loops
// (arrays, Map, Set, Record, tuple, union) and shapes that hoist into a ctx fn.
func quotedKeyNodes() []*reflection.RunType {
	position0, position1 := 0, 1
	return []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "big", Kind: reflection.KindBigInt},
		{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		{ID: "arrS", Kind: reflection.KindArray, Child: makeRef("str")},
		{ID: "arrB", Kind: reflection.KindArray, Child: makeRef("big")},
		{ID: "mk", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Name: "key", Position: &position0, Child: makeRef("str")},
		{ID: "mv", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Name: "value", Position: &position1, Child: makeRef("big")},
		{ID: "map", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, Arguments: []*reflection.RunType{makeRef("mk"), makeRef("mv")}},
		{ID: "si", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Name: "item", Position: &position0, Child: makeRef("big")},
		{ID: "set", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, Arguments: []*reflection.RunType{makeRef("si")}},
		{ID: "idx", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("big")},
		{ID: "rec", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("idx")}},
		{ID: "ox", Kind: reflection.KindPropertySignature, Name: "x", IsSafeName: true, Child: makeRef("big")},
		{ID: "oy", Kind: reflection.KindPropertySignature, Name: "y", IsSafeName: true, Optional: true, Child: makeRef("date")},
		{ID: "o", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("ox"), makeRef("oy")}},
		{ID: "arrO", Kind: reflection.KindArray, Child: makeRef("o")},
		{ID: "un", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("o"), makeRef("arrB")}},
		{ID: "tm0", Kind: reflection.KindTupleMember, Position: &position0, Child: makeRef("big")},
		{ID: "tm1", Kind: reflection.KindTupleMember, Position: &position1, Child: makeRef("arrO")},
		{ID: "tup", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tm0"), makeRef("tm1")}},
	}
}

// compileQuotedKeyObject compiles `{a: <first>, '<key>': <second>}` and returns its context items plus its body.
func compileQuotedKeyObject(spec FamilySpec, first, second, key string, typed bool) string {
	nodes := quotedKeyNodes()
	propA := &reflection.RunType{ID: "pa", Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef(first)}
	propQ := &reflection.RunType{ID: "pq", Kind: reflection.KindPropertySignature, Name: key, Child: makeRef(second)}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pa"), makeRef("pq")}}
	walker := NewWalker(obj, "x_obj", spec.Emitter)
	walker.InnerPrefix = "x_"
	walker.FamilyTag = spec.Settings.Tag
	walker.Typed = typed
	walker.RefTable = refTableOf(append(nodes, propA, propQ, obj)...)
	decl, _, _ := walker.Compile()
	return walker.ContextLines() + "\n" + decl
}

// A quoted key that spells a loop variable (`'q-i0'`) was read as a free name of the hoisted ctx fn, so the root
// passed `i0` where no `i0` exists: `ctxFn1(v,i0)` threw a ReferenceError. Renaming the key must change nothing
// but the key text, in every family.
func TestCtxFnParams_QuotedKeyIsNeverALocal(t *testing.T) {
	firsts := []string{"arrS", "arrO", "map", "rec", "tup"}
	seconds := []string{"map", "set", "rec", "o", "arrO", "un", "tup"}
	locals := []string{"i0", "i1", "e0", "k0", "a0", "s0", "r0", "res0", "val0", "entry0"}
	for _, spec := range Families {
		t.Run(spec.Key, func(t *testing.T) {
			for _, typed := range []bool{false, true} {
				for _, first := range firsts {
					for _, second := range seconds {
						for _, local := range locals {
							key, neutral := "q-"+local, "q-"+strings.Repeat("z", len(local))
							got := compileQuotedKeyObject(spec, first, second, key, typed)
							want := strings.ReplaceAll(compileQuotedKeyObject(spec, first, second, neutral, typed), neutral, key)
							if got != want {
								t.Fatalf("typed=%v {a: %s, '%s': %s}: the key changed the code\nwant %s\ngot  %s",
									typed, first, key, second, want, got)
							}
						}
					}
				}
			}
		})
	}
}
