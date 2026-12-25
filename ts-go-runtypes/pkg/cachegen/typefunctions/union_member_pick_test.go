package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
)

// An any key of one union member takes no value of a member whose own type for that key reads back another way.
func TestUnionEncode_PicksTheMemberThatAcceptsTheObject(t *testing.T) {
	types := droppedKeyTypes()
	validates := func(id string) string { return operations.PlainHash("validate") + "_" + id + "?.fn(v)" }
	for _, tc := range []struct {
		name, tag, id string
		emitter       Emitter
		wants         []string
	}{
		{"clone", "pjs", "paired", PrepareForJsonCloneEmitter{}, []string{"true) && (((" + validates("held"), "|| !(((" + validates("heldDate")}},
		{"mutate", "pj", "paired", PrepareForJsonEmitter{}, []string{"const fit0 = ", validates("held"), validates("heldDate"), "true) && ((fit0) || !((fit1))))"}},
		{"compact", "cj", "paired", CompactForJsonEmitter{}, []string{"true) && (((" + validates("held"), "|| !(((" + validates("heldDate")}},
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
		{"plain", "sameA", false}, {"sameA", "held", true}, {"held", "sameA", true}, {"plains", "helds", false}, {"plain", "lists", false},
	} {
		if got := mayAccept(types[tc.one], types[tc.other], ctx, 0); got != tc.want {
			t.Errorf("mayAccept(%s, %s) = %v, want %v", tc.one, tc.other, got, tc.want)
		}
	}
}
