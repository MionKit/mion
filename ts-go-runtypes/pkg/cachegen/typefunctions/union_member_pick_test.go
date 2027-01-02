package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// Written as the any key, the Date would read back as text.
func TestUnionEncode_PicksTheMemberThatAcceptsTheObject(t *testing.T) {
	types := droppedKeyTypes()
	validates := func(id string) string { return operations.PlainHash("validate") + "_" + id + "?.fn(v)" }
	for _, tc := range []struct {
		name, tag, id string
		emitter       Emitter
		wants         []string
	}{
		{"clone", "pjs", "paired", PrepareForJsonCloneEmitter{}, []string{"instanceof Date", "&&(" + validates("heldDate"), "||!(" + validates("held")}},
		{"mutate", "pj", "paired", PrepareForJsonEmitter{}, []string{"const loses0=", "const fit0=" + validates("heldDate"), "const fit1=" + validates("held"), "&&((!loses0&&fit0)||!fit1))"}},
		{"compact", "cj", "paired", CompactForJsonEmitter{}, []string{"instanceof Date", "&&(" + validates("heldDate"), "||!(" + validates("held")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			js := restoreBody(types, tc.id, tc.tag, tc.emitter, false).lineList().js
			for _, want := range tc.wants {
				if !strings.Contains(js, want) {
					t.Errorf("want %q in:\n%s", want, js)
				}
			}
		})
	}
}

// The member test costs a validator call, so types that never share a value get none.
func TestMayAccept(t *testing.T) {
	types := droppedKeyTypes()
	walker := NewWalker(types["paired"], "x", PrepareForJsonCloneEmitter{})
	walker.RefTable = types
	ctx := &EmitContext{walker: walker}
	for _, tc := range []struct {
		one, other string
		want       bool
	}{
		{"any", "date", true}, {"date", "any", true}, {"str", "num", false}, {"date", "str", false},
		{"plain", "date", false}, {"date", "plain", false}, {"weak", "date", true}, {"heldOnly", "date", true},
		{"plain", "sameA", false}, {"sameA", "held", true}, {"held", "sameA", true}, {"plains", "helds", true}, {"plain", "lists", false},
		{"weak", "lists", true}, {"lists", "weak", true},
	} {
		if got := mayAccept(types[tc.one], types[tc.other], ctx, 0); got != tc.want {
			t.Errorf("mayAccept(%s, %s) = %v, want %v", tc.one, tc.other, got, tc.want)
		}
	}
}

// The empty list is the one value both lists take. Written alike as each, it still tells parse the member.
func TestMayTakeValueOf_ListsOfUnlikeItems(t *testing.T) {
	types := droppedKeyTypes()
	walker := NewWalker(types["paired"], "x", PrepareForJsonCloneEmitter{})
	walker.RefTable = types
	ctx := &EmitContext{walker: walker}
	listOf := func(id string) *reflection.RunType {
		return &reflection.RunType{ID: "listOf_" + id, Kind: reflection.KindArray, Child: types[id]}
	}
	for _, tc := range []struct {
		one, other     string
		onlyProp, want bool
	}{{"str", "num", true, false}, {"str", "num", false, true}, {"sameA", "held", true, true}} {
		prop := FlatMergedProp{OnlyProp: tc.onlyProp, NeedsDiscriminator: true, Candidates: []FlatPropCandidate{{Resolved: listOf(tc.one)}, {Resolved: listOf(tc.other)}}}
		if got := prop.mayTakeValueOf(0, 1, ctx); got != tc.want {
			t.Errorf("lists of %s and %s: got %v, want %v", tc.one, tc.other, got, tc.want)
		}
	}
}
