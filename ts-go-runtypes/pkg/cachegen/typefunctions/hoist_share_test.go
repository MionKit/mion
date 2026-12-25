package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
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

// hoistRow compiles root in both output forms: each text is in all its lines and body as often as counts says.
type hoistRow struct {
	name   string
	root   *reflection.RunType
	family string
	counts map[string]int
}

func expectHoisted(t *testing.T, rows []hoistRow) {
	t.Helper()
	for _, row := range rows {
		for _, typed := range []bool{true, false} {
			text := typedBody(row.root, row.family, typed)
			for _, half := range []string{text.js, text.ts} {
				for want, count := range row.counts {
					if got := strings.Count(half, want); got != count {
						t.Errorf("%s, %s (typed %v): %q is there %d times, want %d, in:\n%s", row.name, row.family, typed, want, got, count, half)
					}
				}
			}
		}
	}
}

func patternProps(object *reflection.RunType, checks ...*reflection.PatternPropCheck) *reflection.RunType {
	object.PatternProps = checks
	return object
}

// Every site that tests a pattern shares its one regex, whatever it tests: a key, a sibling's key or a value.
func TestHoistRegex_OneLinePerSourceAndFlags(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	date := &reflection.RunType{ID: "d1", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	template := &reflection.RunType{ID: "k1", Kind: reflection.KindTemplateLiteral, Literal: map[string]any{"templateLiteral": map[string]any{
		"texts": []any{"id-", ""}, "placeholders": []any{map[string]any{"kind": float64(reflection.KindString)}}}}}
	keySource, ok := buildTemplateLiteralRegex(template)
	if !ok {
		t.Fatal("the template literal has no regex")
	}
	index := func(key *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{ID: "x1", Kind: reflection.KindIndexSignature, Index: key, Child: date}
	}
	beside := patternProps(objectOf("o1", index(str)), &reflection.PatternPropCheck{Source: "^x_", Value: str})
	asKey := patternProps(objectOf("o2", index(template)), &reflection.PatternPropCheck{Source: keySource, Value: str})
	matching := func(id, flags string) *reflection.RunType {
		return formattedString(id, "stringFormat", map[string]any{"pattern": map[string]any{"source": "^a", "flags": flags}})
	}
	same := objectOf("o3", prop("p1", "a", false, matching("f1", "")), prop("p2", "b", false, matching("f2", "")))
	otherFlags := objectOf("o4", prop("p1", "a", false, matching("f1", "")), prop("p2", "b", false, matching("f2", "i")))
	var rows []hoistRow
	for _, family := range []string{"validate", "validationErrors", "parseClone"} {
		rows = append(rows,
			hoistRow{"pattern beside an index signature", beside, family, map[string]int{"new RegExp(": 1, `= new RegExp("^x_")`: 1}},
			hoistRow{"pattern equal to the index key's", asKey, family, map[string]int{"new RegExp(": 1}},
			hoistRow{"two properties of one pattern", same, family, map[string]int{"new RegExp(": 1, "re0.test(": 2}},
			hoistRow{"one source, other flags", otherFlags, family, map[string]int{`new RegExp("^a")`: 1, `new RegExp("^a", "i")`: 1}})
	}
	expectHoisted(t, rows)
}
