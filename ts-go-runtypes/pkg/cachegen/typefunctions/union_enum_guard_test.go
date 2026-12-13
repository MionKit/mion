package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// hiddenInUnionDump is `{kind: 'a'; hidden?: string /* @nonEnumerable */} | {kind: 'b'; n: number}`.
func hiddenInUnionDump() protocol.Dump {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	litA := &reflection.RunType{ID: "la", Kind: reflection.KindLiteral, Literal: "a"}
	litB := &reflection.RunType{ID: "lb", Kind: reflection.KindLiteral, Literal: "b"}
	kindA := &reflection.RunType{ID: "ka", Kind: reflection.KindProperty, Name: "kind", IsSafeName: true, Child: makeRef("la")}
	kindB := &reflection.RunType{ID: "kb", Kind: reflection.KindProperty, Name: "kind", IsSafeName: true, Child: makeRef("lb")}
	hidden := &reflection.RunType{ID: "hid", Kind: reflection.KindProperty, Name: "hidden", IsSafeName: true, Optional: true, NonEnumerable: true, Child: makeRef("str")}
	count := &reflection.RunType{ID: "pn", Kind: reflection.KindProperty, Name: "n", IsSafeName: true, Child: makeRef("num")}
	objA := &reflection.RunType{ID: "oa", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("ka"), makeRef("hid")}}
	objB := &reflection.RunType{ID: "ob", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("kb"), makeRef("pn")}}
	union := &reflection.RunType{
		ID: "uni", Kind: reflection.KindUnion,
		Children:          []*reflection.RunType{makeRef("oa"), makeRef("ob")},
		SafeUnionChildren: []*reflection.RunType{makeRef("oa"), makeRef("ob")},
	}
	return protocol.Dump{RunTypes: []*reflection.RunType{str, num, litA, litB, kindA, kindB, hidden, count, objA, objB, union}}
}

// TestMergedProp_NonEnumerableKeepsTheGuard: a guarded member of a union arm is written only when own-enumerable,
// as on a lone object. Mutate writes through JSON.stringify, which skips it.
func TestMergedProp_NonEnumerableKeepsTheGuard(t *testing.T) {
	guard := `Object.prototype.propertyIsEnumerable.call(v, \'hidden\')`
	for _, family := range []string{"prepareForJsonClone", "compactForJson"} {
		entry := unionEntry(t, renderModule(t, hiddenInUnionDump(), family), family)
		if !strings.Contains(entry, guard) {
			t.Errorf("%s: the union writes `hidden` without the own-enumerable guard:\n%s", family, entry)
		}
	}
}
