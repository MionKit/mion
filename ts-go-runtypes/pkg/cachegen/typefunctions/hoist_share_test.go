package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
)

// A key's first use builds the line; a later one gets the same line, unbuilt, where the first put it.
func TestHoist_SharesALineByKey(t *testing.T) {
	walker := newTestWalker()
	ctx := &EmitContext{walker: walker}
	built := 0
	hoist := func(prefix, key, code string) string {
		return ctx.Hoist(prefix, key, func() *codenode.Node {
			built++
			if code == "" {
				return nil
			}
			return textNode(code)
		}).Src()
	}
	for _, row := range []struct {
		name, prefix, key, code, want string
		built                         int
	}{
		{"first use", "re", "a", "first", "re0", 1},
		{"another key", "re", "b", "second", "re1", 2},
		{"known key", "re", "a", "never built", "re0", 2},
		{"same key, another prefix", "ks", "a", "third", "ks0", 3},
		{"no key", "re", "", "fourth", "re2", 4},
		{"no key again", "re", "", "fifth", "re3", 5},
		{"nothing to hoist", "re", "c", "", "", 6},
		{"nothing is not remembered", "re", "c", "sixth", "re4", 7},
	} {
		if got := hoist(row.prefix, row.key, row.code); got != row.want || built != row.built {
			t.Errorf("%s: got %q after %d builds, want %q after %d", row.name, got, built, row.want, row.built)
		}
	}
	want := "const re0 = first;\nconst re1 = second;\nconst ks0 = third;\nconst re2 = fourth;\nconst re3 = fifth;\nconst re4 = sixth"
	if got := declaredLines(walker); got.js != want {
		t.Errorf("lines moved:\n got: %s\nwant: %s", got.js, want)
	}
}

func TestSharedCall_CallsTheFunctionOfItsKey(t *testing.T) {
	walker := newTestWalker()
	v, other := walker.argument(0), codenode.Element("other", nil)
	if call := walker.sharedCall("a", v); call != nil {
		t.Fatalf("nothing is hoisted yet, got %q", call.Src())
	}
	first := walker.createSharedFn("a", statements("doThing(v)"), paramList("v"), argumentList("v"))
	walker.createFnInContext(statements("doThing(v)"), paramList("v"), argumentList("v"))
	if again := walker.sharedCall("a", v); again == first || again.Src() != "ctxFn0(v)" {
		t.Errorf("want a new call node to ctxFn0, got %q", again.Src())
	}
	if call := walker.sharedCall("a", other); call.Src() != "ctxFn0(other)" {
		t.Errorf("want the function called with the new value, got %q", call.Src())
	}
	if walker.sharedCall("b", v) != nil || walker.sharedCall("", v) != nil {
		t.Error("a key nobody used, or an empty one, found a function")
	}
}
