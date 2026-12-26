package jsonsize

import (
	"strconv"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures/visitorcontract"
)

func stringFmt(params map[string]any) *reflection.RunType {
	return &reflection.RunType{Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat", Params: params}}
}

func arrayFmt(child *reflection.RunType, params map[string]any) *reflection.RunType {
	rt := &reflection.RunType{Kind: reflection.KindArray, Child: child}
	if params != nil {
		rt.FormatAnnotation = &reflection.FormatAnnotation{Name: "formattedArray", Params: params}
	}
	return rt
}

func prop(name string, child *reflection.RunType, optional bool) *reflection.RunType {
	return &reflection.RunType{Kind: reflection.KindProperty, Name: name, Child: child, Optional: optional}
}

func object(children ...*reflection.RunType) *reflection.RunType {
	return &reflection.RunType{Kind: reflection.KindObjectLiteral, Children: children}
}

var (
	num         = &reflection.RunType{Kind: reflection.KindNumber}
	boolean     = &reflection.RunType{Kind: reflection.KindBoolean}
	plainString = &reflection.RunType{Kind: reflection.KindString}
	noRefs      = map[string]*reflection.RunType{}
)

func expectBounded(t *testing.T, name string, got Result, want int) {
	t.Helper()
	if !got.Bounded {
		t.Errorf("%s: unbounded (%s), want bounded %d", name, got.UnboundedPath, want)
		return
	}
	if got.Bytes != want {
		t.Errorf("%s: bytes = %d, want %d", name, got.Bytes, want)
	}
}

func expectUnbounded(t *testing.T, name string, got Result, wantPath string) {
	t.Helper()
	if got.Bounded {
		t.Errorf("%s: bounded %d, want unbounded", name, got.Bytes)
		return
	}
	if got.UnboundedPath != wantPath {
		t.Errorf("%s: path = %q, want %q", name, got.UnboundedPath, wantPath)
	}
}

func TestMaxBytes_Scalars(t *testing.T) {
	cases := []struct {
		name string
		rt   *reflection.RunType
		want int
	}{
		{"boolean", boolean, 5},
		{"null", &reflection.RunType{Kind: reflection.KindNull}, 4},
		{"undefined root", &reflection.RunType{Kind: reflection.KindUndefined}, 6}, // `[null]`, the composite encoder's root wrap
		{"void root", &reflection.RunType{Kind: reflection.KindVoid}, 6},
		{"number", num, 24},
		{"date", &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindDate}, 32},
		{"string literal", &reflection.RunType{Kind: reflection.KindLiteral, Literal: "a\"b"}, 6},
		{"number literal", &reflection.RunType{Kind: reflection.KindLiteral, Literal: 12.5}, 4},
		{"true literal", &reflection.RunType{Kind: reflection.KindLiteral, Literal: true}, 4},
		{"enum", &reflection.RunType{Kind: reflection.KindEnum, Values: []any{"a", "longer", 3.0}}, 8},
		{"function member", &reflection.RunType{Kind: reflection.KindFunction}, 4},
		{"temporal plain date", &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindTemporalPlainDate}, 96},
	}
	for _, tc := range cases {
		expectBounded(t, tc.name, MaxBytes(tc.rt, noRefs, false), tc.want)
	}
}

func TestMaxBytes_UnboundedLeaves(t *testing.T) {
	cases := []struct {
		name string
		rt   *reflection.RunType
		path string
	}{
		{"plain string", plainString, ": string without maxLength"},
		{"any", &reflection.RunType{Kind: reflection.KindAny}, ": any / unknown / object has no shape"},
		{"regexp", &reflection.RunType{Kind: reflection.KindRegexp}, ": a RegExp source has no length bound"},
		{"bigint", &reflection.RunType{Kind: reflection.KindBigInt}, ": bigint without min and max"},
		{"plain array", arrayFmt(num, nil), ": array without maxItems"},
		{"zoned date time", &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindTemporalZonedDateTime}, ": ZonedDateTime carries a time zone name of any length"},
		{"duration", &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindTemporalDuration}, ": Duration digits have no bound"},
		{"user class", &reflection.RunType{Kind: reflection.KindClass, Children: []*reflection.RunType{prop("a", num, false)}}, ": a class instance may use a registered serializer"},
	}
	for _, tc := range cases {
		expectUnbounded(t, tc.name, MaxBytes(tc.rt, noRefs, false), tc.path)
	}
}

func TestMaxBytes_String(t *testing.T) {
	// quotes + 6 bytes per UTF-16 unit
	expectBounded(t, "maxLength 36", MaxBytes(stringFmt(map[string]any{"maxLength": 36.0}), noRefs, false), 2+6*36)
	expectBounded(t, "length 4", MaxBytes(stringFmt(map[string]any{"length": 4.0, "maxLength": 100.0}), noRefs, false), 2+6*4)
	expectBounded(t, "maxLength 0", MaxBytes(stringFmt(map[string]any{"maxLength": 0.0}), noRefs, false), 2)
	// a named format without a length bound is still unbounded
	expectUnbounded(t, "email", MaxBytes(stringFmt(map[string]any{"pattern": "x"}), noRefs, false), ": string without maxLength")
}

func TestMaxBytes_BigintBounds(t *testing.T) {
	branded := func(params map[string]any) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindBigInt, FormatAnnotation: &reflection.FormatAnnotation{Name: "bigintFormat", Params: params}}
	}
	// quotes + sign + the longest bound's digits
	expectBounded(t, "min/max", MaxBytes(branded(map[string]any{"min": "-100n", "max": "99999n"}), noRefs, false), 2+1+5)
	expectBounded(t, "gt/lt wrapped", MaxBytes(branded(map[string]any{"gt": map[string]any{"val": "0n"}, "lt": "1000000n"}), noRefs, false), 2+1+7)
	expectUnbounded(t, "only max", MaxBytes(branded(map[string]any{"max": "10n"}), noRefs, false), ": bigint without min and max")
}

func TestMaxBytes_ArrayAndTuple(t *testing.T) {
	// `[` + 3 × 24 + 2 commas + `]`
	expectBounded(t, "number[] maxItems 3", MaxBytes(arrayFmt(num, map[string]any{"maxItems": 3.0}), noRefs, false), 2+3*24+2)
	expectBounded(t, "maxItems 0", MaxBytes(arrayFmt(num, map[string]any{"maxItems": 0.0}), noRefs, false), 2)
	expectBounded(t, "length wins", MaxBytes(arrayFmt(boolean, map[string]any{"length": 2.0, "maxItems": 9.0}), noRefs, false), 2+2*5+1)
	// a bounded array of an unbounded element reports the element
	expectUnbounded(t, "string[] maxItems 3", MaxBytes(arrayFmt(plainString, map[string]any{"maxItems": 3.0}), noRefs, false), "[]: string without maxLength")

	member := func(child *reflection.RunType, optional bool) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindTupleMember, Child: child, Optional: optional}
	}
	tuple := &reflection.RunType{Kind: reflection.KindTuple, Children: []*reflection.RunType{
		member(stringFmt(map[string]any{"maxLength": 2.0}), false), member(num, true),
	}}
	// `[` + 14 + `,` + 24 + `]`
	expectBounded(t, "tuple", MaxBytes(tuple, noRefs, false), 2+14+1+24)
	// fixedTuples: an absent `boolean?` is its marker, `0` or `null`, never wider than `false`
	expectBounded(t, "optional boolean", MaxBytes(&reflection.RunType{Kind: reflection.KindTuple, Children: []*reflection.RunType{member(num, false), member(boolean, true)}}, noRefs, true), 2+24+1+5)
	nullSlot := &reflection.RunType{Kind: reflection.KindNull}
	// fixedTuples: an absent `null?` writes `0`, but the slot is sized as wide as `false`
	expectBounded(t, "optional null", MaxBytes(&reflection.RunType{Kind: reflection.KindTuple, Children: []*reflection.RunType{member(nullSlot, true)}}, noRefs, true), 2+5)
	// a missing `0?` inside the value is written `null`, wider than the literal
	zero := &reflection.RunType{Kind: reflection.KindLiteral, Literal: 0.0}
	expectBounded(t, "optional zero", MaxBytes(&reflection.RunType{Kind: reflection.KindTuple, Children: []*reflection.RunType{member(zero, true), member(num, false)}}, noRefs, false), 2+4+1+24)
}

// restMember builds a rest the way projectTuple does: a tuple member flagged "rest" whose child is the element.
func restMember(element *reflection.RunType, params map[string]any) *reflection.RunType {
	rest := &reflection.RunType{Kind: reflection.KindTupleMember, Child: element, Flags: []string{"rest"}}
	if params != nil {
		rest.FormatAnnotation = &reflection.FormatAnnotation{Name: "formattedArray", Params: params}
	}
	return rest
}

func TestMaxBytes_TupleRest(t *testing.T) {
	first := &reflection.RunType{Kind: reflection.KindTupleMember, Child: num}
	withRest := &reflection.RunType{Kind: reflection.KindTuple, Children: []*reflection.RunType{first, restMember(boolean, map[string]any{"maxItems": 2.0})}}
	// `[` + 24 + `,` + 5 + `,` + 5 + `]`: the rest items are spliced in
	expectBounded(t, "tuple with rest", MaxBytes(withRest, noRefs, false), 2+24+1+5+1+5)
	// fixedTuples: `[` + 24 + `,` + `[` + 5 + `,` + 5 + `]` + `]`, the rest keeps its own brackets
	expectBounded(t, "fixedTuples tuple with rest", MaxBytes(withRest, noRefs, true), 2+24+1+(2+5+1+5))
	// with no maxItems a rest is unbounded, never one item
	unboundedRest := &reflection.RunType{Kind: reflection.KindTuple, Children: []*reflection.RunType{first, restMember(boolean, nil)}}
	for _, fixedTuples := range []bool{false, true} {
		expectUnbounded(t, "unbounded rest", MaxBytes(unboundedRest, noRefs, fixedTuples), "[1]: array without maxItems")
	}
	// a filled sample's JSON is never larger than the bound
	for sample, fixedTuples := range map[string]bool{`[123456789012345678901234,false,false]`: false, `[123456789012345678901234,[false,false]]`: true} {
		if got := MaxBytes(withRest, noRefs, fixedTuples); got.Bytes < len(sample) {
			t.Errorf("bound %d below the sample's %d bytes", got.Bytes, len(sample))
		}
	}
}

func TestMaxBytes_Object(t *testing.T) {
	item := object(
		prop("id", stringFmt(map[string]any{"maxLength": 36.0}), false),
		prop("qty", num, true),
		&reflection.RunType{Kind: reflection.KindMethod, Name: "fn"},
		&reflection.RunType{Kind: reflection.KindProperty, Name: "s", Child: num, IsStatic: true},
	)
	// `{` + `"id":` + 218 + `,` + `"qty":` + 24 + `}`
	expectBounded(t, "item", MaxBytes(item, noRefs, false), 1+5+218+1+6+24+1)
	// a key is spelled as its JSON literal, escapes included
	quoted := object(prop(`a"b`, boolean, false))
	expectBounded(t, "escaped key", MaxBytes(quoted, noRefs, false), 2+7+5)
	// the unbounded path names the member
	nested := object(prop("items", arrayFmt(object(prop("name", plainString, false)), map[string]any{"maxItems": 2.0}), false))
	expectUnbounded(t, "nested", MaxBytes(nested, noRefs, false), "items[].name: string without maxLength")
	record := object(&reflection.RunType{Kind: reflection.KindIndexSignature, Index: plainString, Child: num})
	expectUnbounded(t, "record", MaxBytes(record, noRefs, false), "[key]: index signature has no key bound")
}

func TestMaxBytes_Union(t *testing.T) {
	union := &reflection.RunType{Kind: reflection.KindUnion, Children: []*reflection.RunType{boolean, num, &reflection.RunType{Kind: reflection.KindNull}}}
	// the largest member plus the `[-1,` … `]` envelope the flat encoder may write
	expectBounded(t, "largest member plus envelope", MaxBytes(union, noRefs, false), 24+5)
	nested := arrayFmt(&reflection.RunType{Kind: reflection.KindUndefined}, map[string]any{"maxItems": 1.0})
	expectBounded(t, "nested undefined is null", MaxBytes(nested, noRefs, false), 2+4)
	mixed := &reflection.RunType{Kind: reflection.KindUnion, Children: []*reflection.RunType{num, plainString}}
	expectUnbounded(t, "unbounded member", MaxBytes(mixed, noRefs, false), "|1: string without maxLength")
}

func TestMaxBytes_UnionMergedProps(t *testing.T) {
	lit := func(value string) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindLiteral, Literal: value}
	}
	armA := object(prop("kind", lit("a"), false), prop("f", num, false))
	armB := object(prop("kind", lit("b"), false), prop("f", boolean, false))
	// Two object members merge into ONE wire shape, so `f` rides as
	// `[<candidateIndex>,value]`: every property of every arm is charged that
	// sub-envelope on top of the arm's own size.
	// armA = `{` + `"kind":"a"` + `,` + `"f":<24>` + `}` = 41, + 2 × `[1,` … `]`
	sub := subEnvelopeBytes(2)
	merged := &reflection.RunType{Kind: reflection.KindUnion, Children: []*reflection.RunType{armA, armB}}
	expectBounded(t, "merged props", MaxBytes(merged, noRefs, false), 41+2*sub+unionEnvelopeBytes(2))
	// A single object member has a single candidate per property, so the flat
	// layout writes no sub-envelope and the arm size stands.
	lone := &reflection.RunType{Kind: reflection.KindUnion, Children: []*reflection.RunType{armA, num}}
	expectBounded(t, "one object member", MaxBytes(lone, noRefs, false), 41+unionEnvelopeBytes(2))
	// The surcharge reaches the union wherever it sits: `Set<armA|armB>` of 1.
	item := &reflection.RunType{ID: "u", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Child: merged}
	setRT := &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindSet, Arguments: []*reflection.RunType{reflection.NewRef("u")},
		FormatAnnotation: &reflection.FormatAnnotation{Name: "formattedSet", Params: map[string]any{"maxItems": 1.0}}}
	expectBounded(t, "set of merged union", MaxBytes(setRT, map[string]*reflection.RunType{"u": item}, false), 2+41+2*sub+unionEnvelopeBytes(2))
}

// TestMaxBytes_UnionPositionalBound: the compact merged array outgrows both members' keyed forms.
func TestMaxBytes_UnionPositionalBound(t *testing.T) {
	bigString := object(prop("a", stringFmt(map[string]any{"maxLength": 1000.0}), true))
	var flags []*reflection.RunType
	for i := 1; i <= 50; i++ {
		flags = append(flags, prop("b"+strconv.Itoa(i), boolean, true))
	}
	manyFlags := object(flags...)
	union := &reflection.RunType{Kind: reflection.KindUnion, Children: []*reflection.RunType{bigString, manyFlags}}
	// positional: `[` `]` + (6002 + `,`) + 50 × (`false` + `,`), the widest wire the encoder can write
	positional := 2 + (1000*stringUnitBytes + 2 + 1) + 50*(boolBytes+1)
	got := MaxBytes(union, noRefs, false)
	expectBounded(t, "positional merged object", got, positional+unionEnvelopeBytes(2))
	keyedLargest := max(MaxBytes(bigString, noRefs, false).Bytes, MaxBytes(manyFlags, noRefs, false).Bytes)
	if got.Bytes <= keyedLargest+unionEnvelopeBytes(2) {
		t.Errorf("the bound %d must exceed the largest keyed member %d", got.Bytes, keyedLargest)
	}
}

func TestMaxBytes_MapAndSet(t *testing.T) {
	param := func(id string, sub reflection.ReflectionSubKind, child *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindParameter, SubKind: sub, Child: child}
	}
	refs := map[string]*reflection.RunType{
		"k": param("k", reflection.SubKindMapKey, num), "v": param("v", reflection.SubKindMapValue, boolean),
		"i": param("i", reflection.SubKindSetItem, num),
	}
	sized := func(sub reflection.ReflectionSubKind, name string, args ...*reflection.RunType) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindClass, SubKind: sub, Arguments: args,
			FormatAnnotation: &reflection.FormatAnnotation{Name: name, Params: map[string]any{"maxItems": 2.0}}}
	}
	mapRT := sized(reflection.SubKindMap, "formattedMap", reflection.NewRef("k"), reflection.NewRef("v"))
	// `[` + 2 × `[24,5]` + `,` + `]`
	expectBounded(t, "sized map", MaxBytes(mapRT, refs, false), 2+2*(24+5+3)+1)
	setRT := sized(reflection.SubKindSet, "formattedSet", reflection.NewRef("i"))
	expectBounded(t, "sized set", MaxBytes(setRT, refs, false), 2+2*24+1)
	plainMap := &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindMap, Arguments: []*reflection.RunType{reflection.NewRef("k"), reflection.NewRef("v")}}
	expectUnbounded(t, "plain map", MaxBytes(plainMap, refs, false), ": Map without maxItems")
	plainSet := &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindSet, Arguments: []*reflection.RunType{reflection.NewRef("i")}}
	expectUnbounded(t, "plain set", MaxBytes(plainSet, refs, false), ": Set without maxItems")
}

func TestMaxBytes_RefsMemoAndCycle(t *testing.T) {
	leaf := &reflection.RunType{ID: "leaf", Kind: reflection.KindBoolean}
	pair := &reflection.RunType{ID: "pair", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		prop("a", reflection.NewRef("leaf"), false), prop("b", reflection.NewRef("leaf"), false),
	}}
	refs := map[string]*reflection.RunType{"leaf": leaf, "pair": pair}
	expectBounded(t, "refs resolve", MaxBytes(pair, refs, false), 2+4+5+1+4+5)

	node := &reflection.RunType{ID: "node", Kind: reflection.KindObjectLiteral}
	node.Children = []*reflection.RunType{prop("next", reflection.NewRef("node"), true)}
	expectUnbounded(t, "cycle", MaxBytes(node, map[string]*reflection.RunType{"node": node}, false), "next: recursive type")
}

func TestMaxBytes_TemplateLiteral(t *testing.T) {
	template := func(placeholders ...map[string]any) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindTemplateLiteral, Literal: map[string]any{
			"templateLiteral": map[string]any{"texts": []any{"id-", ""}, "placeholders": toAny(placeholders)},
		}}
	}
	expectBounded(t, "number placeholder", MaxBytes(template(map[string]any{"kind": float64(reflection.KindNumber)}), noRefs, false), 2+6*(3+24))
	expectUnbounded(t, "string placeholder", MaxBytes(template(map[string]any{"kind": float64(reflection.KindString)}), noRefs, false), ": template literal with an unbounded placeholder")
}

func toAny(items []map[string]any) []any {
	out := make([]any, len(items))
	for i, item := range items {
		out[i] = item
	}
	return out
}

// TestMaxBytes_VisitsEveryWireSlot — the size walk is a per-kind descent (it
// reads only the slots that reach the wire), so this pins that on a bounded
// graph spanning every compound kind it sizes, it reaches every id-bearing
// node reflection.WalkGraph reaches: a forgotten child slot would leave a
// node unvisited here before it could leave it unsized in a route's limit.
func TestMaxBytes_VisitsEveryWireSlot(t *testing.T) {
	withID := func(id string, rt *reflection.RunType) *reflection.RunType {
		rt.ID = id
		return rt
	}
	param := func(id string, sub reflection.ReflectionSubKind, child *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindParameter, SubKind: sub, Child: child}
	}
	refs := map[string]*reflection.RunType{}
	add := func(rt *reflection.RunType) *reflection.RunType {
		refs[rt.ID] = rt
		return rt
	}
	add(withID("s", stringFmt(map[string]any{"maxLength": 3.0})))
	add(withID("n", &reflection.RunType{Kind: reflection.KindNumber}))
	add(withID("b", &reflection.RunType{Kind: reflection.KindBoolean}))
	add(withID("d", &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindDate}))
	add(withID("arr", arrayFmt(reflection.NewRef("s"), map[string]any{"maxItems": 2.0})))
	add(withID("m0", &reflection.RunType{Kind: reflection.KindTupleMember, Child: reflection.NewRef("n")}))
	add(withID("m1", &reflection.RunType{Kind: reflection.KindTupleMember, Child: reflection.NewRef("b")}))
	add(withID("tup", &reflection.RunType{Kind: reflection.KindTuple, Children: []*reflection.RunType{reflection.NewRef("m0"), reflection.NewRef("m1")}}))
	add(withID("u", &reflection.RunType{Kind: reflection.KindUnion, Children: []*reflection.RunType{reflection.NewRef("n"), reflection.NewRef("d")}}))
	add(param("mk", reflection.SubKindMapKey, reflection.NewRef("s")))
	add(param("mv", reflection.SubKindMapValue, reflection.NewRef("tup")))
	add(withID("map", &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindMap,
		Arguments:        []*reflection.RunType{reflection.NewRef("mk"), reflection.NewRef("mv")},
		FormatAnnotation: &reflection.FormatAnnotation{Name: "formattedMap", Params: map[string]any{"maxItems": 2.0}}}))
	add(param("si", reflection.SubKindSetItem, reflection.NewRef("u")))
	add(withID("set", &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindSet,
		Arguments:        []*reflection.RunType{reflection.NewRef("si")},
		FormatAnnotation: &reflection.FormatAnnotation{Name: "formattedSet", Params: map[string]any{"maxItems": 1.0}}}))
	add(withID("p0", prop("list", reflection.NewRef("arr"), false)))
	add(withID("p1", prop("byKey", reflection.NewRef("map"), true)))
	add(withID("p2", prop("tags", reflection.NewRef("set"), false)))
	root := add(withID("root", object(reflection.NewRef("p0"), reflection.NewRef("p1"), reflection.NewRef("p2"))))

	walker := newWalker(refs)
	if result := walker.walk(root, "", 0); !result.Bounded {
		t.Fatalf("fixture must be bounded, got %s", result.UnboundedPath)
	}
	reflection.WalkGraph(root, refs, func(node *reflection.RunType) reflection.WalkAction {
		if node.ID != "" && !walker.visited[node.ID] {
			t.Errorf("node %q (kind %d) is reachable through a child slot but the size walk never sized it", node.ID, node.Kind)
		}
		return reflection.WalkContinue
	})
}

// A binary view (typed array, ArrayBuffer, SharedArrayBuffer, DataView) is a
// non-serialisable class: DataOnly strips it, so the encoder writes nothing for
// it in an object and a `null` in a tuple slot. `JSON.stringify` of the raw
// value disagrees for a typed array, which is why the bound is a wire bound.
func TestMaxBytes_NonSerializableIsWireBound(t *testing.T) {
	binaryView := func() *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindNonSerializable}
	}
	expectBounded(t, "root", MaxBytes(binaryView(), noRefs, false), 4)
	// `{` + `"p0":` + 4 + `}`
	expectBounded(t, "object member", MaxBytes(object(prop("p0", binaryView(), false)), noRefs, false), 1+5+4+1)
	// `[` + 4 + `,` + 4 + `]`
	expectBounded(t, "array element", MaxBytes(arrayFmt(binaryView(), map[string]any{"maxItems": 2.0}), noRefs, false), 2+4+1+4)
	tuple := &reflection.RunType{Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{Kind: reflection.KindTupleMember, Child: binaryView()}, {Kind: reflection.KindTupleMember, Child: boolean},
	}}
	// `[` + `null` + `,` + `false` + `]`
	expectBounded(t, "tuple member", MaxBytes(tuple, noRefs, false), 2+4+1+5)
}

// A URL is its href string on the wire: a nativeUrl format's maxLength bounds it like a string, nothing else does.
func TestMaxBytes_UrlIsItsHref(t *testing.T) {
	bare := &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindUrl}
	expectUnbounded(t, "bare URL", MaxBytes(bare, noRefs, false), ": URL without maxLength")
	formatted := &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindUrl,
		FormatAnnotation: &reflection.FormatAnnotation{Name: "nativeUrl", Params: map[string]any{"maxLength": 10.0}}}
	expectBounded(t, "URL with maxLength", MaxBytes(formatted, noRefs, false), MaxBytes(stringFmt(map[string]any{"maxLength": 10.0}), noRefs, false).Bytes)
}

// Each kind sizes from its own arm: a fixed budget, its child's size, or unbounded (-1). Every node carries a number
// child (24 bytes) and the literal "ab" (4 bytes quoted), so each row shows which slot its arm reads.
func TestJsonSizeVisitor_EveryKindHasARow(t *testing.T) {
	const unboundedRow = -1
	rows := map[reflection.ReflectionKind]int{
		reflection.KindNever: nullBytes, reflection.KindVoid: nullBytes, reflection.KindNull: nullBytes,
		reflection.KindUndefined: nullBytes, reflection.KindBoolean: boolBytes, reflection.KindNumber: numBytes,
		reflection.KindLiteral: 4, reflection.KindEnumMember: 4, reflection.KindEnum: 4,
		reflection.KindSymbol: nullBytes, reflection.KindFunction: nullBytes, reflection.KindMethod: nullBytes,
		reflection.KindMethodSignature: nullBytes, reflection.KindPromise: nullBytes,
		reflection.KindProperty: numBytes, reflection.KindPropertySignature: numBytes,
		reflection.KindParameter: numBytes, reflection.KindTupleMember: numBytes,
		reflection.KindTuple: numBytes + 2, reflection.KindUnion: numBytes + 5,
		reflection.KindObjectLiteral: 2, reflection.KindIntersection: 2,
		reflection.KindAny: unboundedRow, reflection.KindUnknown: unboundedRow, reflection.KindObject: unboundedRow,
		reflection.KindString: unboundedRow, reflection.KindTemplateLiteral: unboundedRow,
		reflection.KindBigInt: unboundedRow, reflection.KindRegexp: unboundedRow, reflection.KindArray: unboundedRow,
		reflection.KindClass: unboundedRow, reflection.KindTypeParameter: unboundedRow, reflection.KindRest: unboundedRow,
		reflection.KindIndexSignature: unboundedRow, reflection.KindInfer: unboundedRow,
		reflection.KindCallSignature: unboundedRow,
	}
	num := &reflection.RunType{Kind: reflection.KindNumber}
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		want, ok := rows[kind]
		if !ok {
			t.Errorf("kind %d has no row", kind)
			continue
		}
		node := &reflection.RunType{Kind: kind, Child: num, Children: []*reflection.RunType{num}, Literal: "ab"}
		if kind == reflection.KindEnum {
			node.Values = []any{"ab"}
		}
		got := newWalker(nil).walk(node, "", 0)
		switch {
		case want == unboundedRow && got.Bounded:
			t.Errorf("kind %d sized %d bytes, want unbounded", kind, got.Bytes)
		case want != unboundedRow && (!got.Bounded || got.Bytes != want):
			t.Errorf("kind %d = %+v, want %d bytes", kind, got, want)
		}
	}
}

func TestVisitorContract(t *testing.T) {
	visitorcontract.Check(t, visitorcontract.Options{})
}
