package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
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
	first := walker.createFnInContext("a", statements("doThing(v)"), paramList("v"), argumentList("v"))
	walker.createFnInContext("", statements("doThing(v)"), paramList("v"), argumentList("v"))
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

func withPatternProps(object *reflection.RunType, checks ...*reflection.PatternPropCheck) *reflection.RunType {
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
	beside := withPatternProps(objectOf("o1", index(str)), &reflection.PatternPropCheck{Source: "^x_", Value: str})
	asKey := withPatternProps(objectOf("o2", index(template)), &reflection.PatternPropCheck{Source: keySource, Value: str})
	matching := func(id, flags string) *reflection.RunType {
		return formattedString(id, "stringFormat", map[string]any{"pattern": map[string]any{"source": "^a", "flags": flags}})
	}
	same := objectOf("o3", prop("p1", "a", false, matching("f1", "")), prop("p2", "b", false, matching("f2", "")))
	otherFlags := objectOf("o4", prop("p1", "a", false, matching("f1", "")), prop("p2", "b", false, matching("f2", "i")))
	stateful := objectOf("o5", prop("p1", "a", false, matching("f1", "")), prop("p2", "b", false, matching("f2", "g")), prop("p3", "c", false, matching("f3", "iy")), prop("p4", "d", false, matching("f4", "mgy")))
	var rows []hoistRow
	for _, family := range []string{"validate", "validationErrors", "parseClone"} {
		rows = append(rows,
			hoistRow{"pattern beside an index signature", beside, family, map[string]int{"new RegExp(": 1, `= new RegExp("^x_")`: 1}},
			hoistRow{"pattern equal to the index key's", asKey, family, map[string]int{"new RegExp(": 1}},
			hoistRow{"two properties of one pattern", same, family, map[string]int{"new RegExp(": 1, "re0.test(": 2}},
			hoistRow{"flags that remember the last match", stateful, family, map[string]int{"new RegExp(": 3, `new RegExp("^a")`: 1, "re0.test(": 2,
				`new RegExp("^(?:^a)", "i")`: 1, `new RegExp("(?<![\\s\\S])(?:^a)", "m")`: 1}},
			hoistRow{"one source, other flags", otherFlags, family, map[string]int{`new RegExp("^a")`: 1, `new RegExp("^a", "i")`: 1}})
	}
	expectHoisted(t, rows)
}

func arrayOf(id string, child *reflection.RunType) *reflection.RunType {
	return &reflection.RunType{ID: id, Kind: reflection.KindArray, Child: child}
}

func withContains(node *reflection.RunType, checks ...*reflection.ContainsCheck) *reflection.RunType {
	node.Contains = checks
	return node
}

// contains and patternProperties are functions of the value they check, so an equal check is the same function anywhere.
func TestValidateChecks_AreHoistedAndShared(t *testing.T) {
	str, num := &reflection.RunType{ID: "s1", Kind: reflection.KindString}, &reflection.RunType{ID: "n1", Kind: reflection.KindNumber}
	date := &reflection.RunType{ID: "d1", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	one := func(child *reflection.RunType) *reflection.ContainsCheck {
		return &reflection.ContainsCheck{Child: child, Min: 1, Max: -1}
	}
	array := withContains(arrayOf("a1", str), one(num))
	twice := objectOf("o1", prop("p1", "a", false, array), prop("p2", "b", false, array))
	set, pairs := withContains(collectionOf("e1", reflection.SubKindSet, str), one(num)), withContains(collectionOf("m1", reflection.SubKindMap, str, str), one(num))
	twoChecks := withContains(arrayOf("a2", str), one(num), one(date))
	nested := withContains(arrayOf("a3", str), one(arrayOf("a4", num)))
	patterned := withPatternProps(objectOf("o2", prop("p3", "c", false, str)), &reflection.PatternPropCheck{Source: "^x_", Value: num}, &reflection.PatternPropCheck{Source: "^y_", Value: num})
	inArray := arrayOf("a5", patterned)
	named := objectOf("o4", prop("p6", "c", false, str))
	named.PropNames = []*reflection.RunType{formattedString("f1", "stringFormat", map[string]any{"maxLength": 5.0})}
	namedTwice := objectOf("o5", prop("p7", "a", false, named), prop("p8", "b", false, named))
	patternTwice := objectOf("o3", prop("p4", "a", false, patterned), prop("p5", "b", false, patterned))
	expectHoisted(t, []hoistRow{
		{"array", array, "validate", map[string]int{"=> {": 0, "let cn0 = 0;for (let ci0 = 0; ci0 < x0.length; ci0++) {if (Number.isFinite(x0[ci0])) cn0++;}return cn0 >= 1}": 1}},
		{"array in an array", arrayOf("a6", array), "validate", map[string]int{"=> {": 0, "x0[ci0]": 1, "ctxFn1(v[i0])": 1}},
		{"Set", set, "validate", map[string]int{"=> {": 0, "for (const ci0 of x0)": 1}},
		{"Map", pairs, "validate", map[string]int{"=> {": 0, "for (const ci0 of x0)": 1}},
		{"two checks", twoChecks, "validate", map[string]int{"let cn0": 1, "let cn1": 1}},
		{"a child with a loop of its own", nested, "validate", map[string]int{"=> {": 0, "if (ctxFn1(x0,ci0)) cn0++": 1}},
		{"one type twice", twice, "validate", map[string]int{"let cn": 1, "ctxFn1(v.a)": 1, "ctxFn1(v.b)": 1}},
		{"patterns", patterned, "validate", map[string]int{"=> {": 0, "for (const pk0 in x0) {if (re0.test(pk0) && !Number.isFinite(x0[pk0])) return false;}return true}": 1, "in x1": 1}},
		{"patterns in an array", inArray, "validate", map[string]int{"=> {": 0, "in x0": 1, "in x1": 1}},
		{"property names twice", namedTwice, "validate", map[string]int{"= function(": 1, "pnFn0(v.a)": 1, "pnFn0(v.b)": 1}},
		{"patterns twice", patternTwice, "validate", map[string]int{"in x0": 1, "in x1": 1, "in x2": 0, "ctxFn0(v.a)": 1, "ctxFn0(v.b)": 1, "ctxFn1(v.a)": 1, "ctxFn1(v.b)": 1}},
	})
	for _, row := range []struct {
		root *reflection.RunType
		want string
	}{{array, "function(x0: T_a1): boolean{"}, {set, "function(x0: T_e1): boolean{"}, {patterned, "function(x0: T_o2): boolean{"}} {
		if got := typedBody(row.root, "validate", true, constants.TypedInputOption).ts; !strings.Contains(got, row.want) {
			t.Errorf("typed input: no %q in:\n%s", row.want, got)
		}
	}
}

// A format check with locals of its own is one function per params, whatever holds the value.
func TestFormatChecks_AreHoistedAndShared(t *testing.T) {
	small, large := map[string]any{"maxLength": 5.0}, map[string]any{"maxLength": 9.0}
	domainOf := func(names map[string]any) map[string]any { return map[string]any{"names": names, "tld": small} }
	emailOf := func(domain map[string]any) map[string]any {
		return map[string]any{"localPart": small, "domain": domain}
	}
	json := func(encoding string) map[string]any {
		return map[string]any{"contentMediaType": "application/json", "contentEncoding": encoding}
	}
	dateTime := func(splitChar string) map[string]any {
		return map[string]any{"splitChar": splitChar, "min": "2020-01-01" + splitChar + "00:00:00Z"}
	}
	layouts := func(date, time string) map[string]any {
		return map[string]any{"date": map[string]any{"format": date}, "time": map[string]any{"format": time}}
	}
	between := func(layout, min, max string) map[string]any {
		return map[string]any{"format": layout, "min": min, "max": max}
	}
	lower := func(part string) map[string]any {
		return map[string]any{part: map[string]any{"transform": map[string]any{"lowercase": true}}}
	}
	pair := func(format string, first, second map[string]any) *reflection.RunType {
		return objectOf("o1", prop("p1", "a", false, formattedString("f1", format, first)), prop("p2", "b", false, formattedString("f2", format, second)))
	}
	equal := func(format string, params map[string]any) *reflection.RunType { return pair(format, params, params) }
	expectHoisted(t, []hoistRow{
		{"JSON", equal("stringFormat", json("")), "validate", map[string]int{"=> {": 0, "= function(": 1, "okJson0(": 2}},
		{"JSON, both lanes", equal("stringFormat", json("")), "validationErrors", map[string]int{"=> {": 0, "= function(": 1, "okJson0(": 2}},
		{"JSON, another encoding", pair("stringFormat", json(""), json("base64")), "validate", map[string]int{"JSON.parse(s)": 1, "JSON.parse(atob(s))": 1}},
		{"domain", equal("domain", domainOf(small)), "validate", map[string]int{"=> {": 0, "= function(": 1, "okDomain0(": 2}},
		{"domain, other params", pair("domain", domainOf(small), domainOf(large)), "validate", map[string]int{"okDomain0(": 1, "okDomain1(": 1}},
		{"email", equal("email", emailOf(small)), "validate", map[string]int{"=> {": 0, "= function(": 1, "okEmail0(": 2}},
		{"email with a domain of parts", equal("email", emailOf(domainOf(small))), "validate", map[string]int{"=> {": 0, "= function(": 2, "okDomain0(domain)": 1, "okEmail0(": 2}},
		{"email, other params", pair("email", emailOf(domainOf(small)), emailOf(domainOf(large))), "validate", map[string]int{"okDomain0(": 1, "okDomain1(": 1, "okEmail0(": 1, "okEmail1(": 1}},
		{"date-time", equal("dateTime", dateTime("T")), "validate", map[string]int{"=> ": 0, "= function(": 2, "new RegExp(": 1, "okDateTime0(": 2, "dtKey0(": 2}},
		{"date-time, another separator", pair("dateTime", dateTime("T"), dateTime(" ")), "validate", map[string]int{"okDateTime0(": 1, "okDateTime1(": 1, "dtKey1(": 1, ".indexOf(\" \")": 2}},
		{"date-time, another date layout", pair("dateTime", layouts("ISO", "ISO"), layouts("DD-MM-YYYY", "ISO")), "validate", map[string]int{"okDateTime0(": 1, "okDateTime1(": 1}},
		{"date-time, another time layout", pair("dateTime", layouts("ISO", "ISO"), layouts("ISO", "HH:mm")), "validate", map[string]int{"okDateTime0(": 1, "okDateTime1(": 1}},
		{"two bounds", equal("date", between("ISO", "2020-01-01", "2030-01-01")), "validate", map[string]int{"= function(": 1, "inBounds0(": 2}},
		{"two bounds, another maximum", pair("date", between("ISO", "2020-01-01", "2030-01-01"), between("ISO", "2020-01-01", "2031-01-01")), "validate", map[string]int{"inBounds0(": 1, "inBounds1(": 1}},
		{"two bounds, another layout", pair("date", between("ISO", "2020-01-01", "2030-01-01"), between("DD-MM-YYYY", "01-01-2020", "01-01-2030")), "validate", map[string]int{"inBounds0(": 1, "inBounds1(": 1}},
		{"relative bound", equal("date", map[string]any{"format": "ISO", "max": "now"}), "validate", map[string]int{"const rNow": 1}},
		{"date-time errors", equal("dateTime", dateTime("T")), "validationErrors", map[string]int{"new RegExp(": 1, ".search(re0)": 2}},
		{"email transform", equal("email", lower("domain")), "formatTransform", map[string]int{"=> {": 0, "= function(": 1, "toEmail0(": 2}},
		{"email transform, other part", pair("email", lower("domain"), lower("localPart")), "formatTransform", map[string]int{"toEmail0(": 1, "toEmail1(": 1}},
	})
}

// The members of a grouped union that check one property alike call one function for it.
func TestGroupedPredicates_ShareEqualChecks(t *testing.T) {
	limited := func(id, bound string, length float64) *reflection.RunType {
		return formattedString(id, "stringFormat", map[string]any{bound: length})
	}
	short, other, num := limited("f1", "maxLength", 5), limited("f4", "maxLength", 7), &reflection.RunType{ID: "n1", Kind: reflection.KindNumber}
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	grouped := func(first, second *reflection.RunType) *reflection.RunType {
		return unionOf("u1", objectOf("o1", prop("p1", "a", false, first), prop("p2", "b", false, limited("f2", "maxLength", 3))),
			objectOf("o2", prop("p3", "a", false, second), prop("p4", "b", false, limited("f3", "minLength", 1))))
	}
	first, rest := 0, 1
	tuple := &reflection.RunType{ID: "t1", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{Kind: reflection.KindTupleMember, Position: &first, Child: num}, {Kind: reflection.KindTupleMember, Position: &rest, Child: short, Flags: []string{"rest"}}}}
	containing := withContains(arrayOf("a4", str), &reflection.ContainsCheck{Child: short, Min: 1, Max: -1})
	anything := withContains(arrayOf("a6", str), &reflection.ContainsCheck{Child: &reflection.RunType{ID: "y1", Kind: reflection.KindAny}, Min: 2, Max: -1})
	named := objectOf("o3", prop("p5", "c", false, num))
	named.PropNames = []*reflection.RunType{short}
	twice := func(child *reflection.RunType) *reflection.RunType { return grouped(child, child) }
	var rows []hoistRow
	for _, family := range []string{"parseClone", "parseMutate"} {
		one := map[string]int{"= function(": 1, "ctxFn0(": 2}
		rows = append(rows,
			hoistRow{"array", twice(arrayOf("a1", short)), family, one},
			hoistRow{"arrays of one item type", grouped(arrayOf("a1", short), arrayOf("a2", short)), family, one},
			hoistRow{"arrays of two item types", grouped(arrayOf("a1", short), arrayOf("a3", other)), family, map[string]int{"= function(": 2, "ctxFn0(": 1, "ctxFn1(": 1}},
			hoistRow{"array of arrays", twice(arrayOf("a5", arrayOf("a1", short))), family, map[string]int{"= function(": 2, "ctxFn0(": 1, "ctxFn1(": 2}},
			hoistRow{"Set", twice(collectionOf("e1", reflection.SubKindSet, short)), family, one},
			hoistRow{"Map", twice(collectionOf("m1", reflection.SubKindMap, short, num)), family, one},
			hoistRow{"tuple rest", twice(tuple), family, one},
			hoistRow{"contains", twice(containing), family, one},
			hoistRow{"contains anything", twice(anything), family, map[string]int{"= function(": 0, ".a.length >= 2": 2}},
			hoistRow{"property names", twice(named), family, one})
	}
	expectHoisted(t, rows)
}

// An object walk is shared by equal params, its long key list by equal keys and its count by all.
func TestObjectWalks_AreShared(t *testing.T) {
	keys := func(last string) []any { return []any{"a", "b", "c", "d", "e", "f", "g", "h", last} }
	pair := func(first, second map[string]any) *reflection.RunType {
		walked := func(id string, params map[string]any) *reflection.RunType {
			object := objectOf(id)
			object.FormatAnnotation = &reflection.FormatAnnotation{Name: "formattedObject", Params: params}
			return object
		}
		return objectOf("o1", prop("p1", "a", false, walked("o2", first)), prop("p2", "b", false, walked("o3", second)))
	}
	closed := func(last string, minimum float64) map[string]any {
		return map[string]any{"closed": keys(last), "minProperties": minimum}
	}
	expectHoisted(t, []hoistRow{
		{"equal", pair(closed("i", 1), closed("i", 1)), "validate", map[string]int{"= function(": 1, "okObj0(": 2, "new Set(": 1}},
		{"another minimum", pair(closed("i", 1), closed("i", 2)), "validate", map[string]int{"okObj0(": 1, "okObj1(": 1, "new Set(": 1}},
		{"another key", pair(closed("i", 1), closed("j", 1)), "validate", map[string]int{"okObj0(": 1, "okObj1(": 1, "new Set(": 2}},
		{"errors, another minimum", pair(closed("i", 1), closed("i", 2)), "validationErrors", map[string]int{"= function(": 2, "cntObj0(": 2, "ckObj0(": 2, "new Set(": 1}},
		{"errors, another key", pair(closed("i", 1), closed("j", 1)), "validationErrors", map[string]int{"cntObj0(": 2, "ckObj0(": 1, "ckObj1(": 1}},
	})
}
