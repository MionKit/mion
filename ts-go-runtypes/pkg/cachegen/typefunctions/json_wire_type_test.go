package typefunctions

import (
	"reflect"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// wireTypeText prints rootID's wire type over nodes, each nested module named W_<id>.
func wireTypeText(t *testing.T, nodes []*reflection.RunType, rootID string, opts RenderOpts) (string, error) {
	t.Helper()
	return printedWireText(nodes, rootID, func(resolve func(string) *reflection.RunType) func(*reflection.RunType) (string, []string, error) {
		return NewCloneWireTypePrinter(resolve, opts, "W_").Text
	})
}

// printedWireText prints rootID through newPrinter over nodes.
func printedWireText(nodes []*reflection.RunType, rootID string, newPrinter func(func(string) *reflection.RunType) func(*reflection.RunType) (string, []string, error)) (string, error) {
	refTable := make(map[string]*reflection.RunType, len(nodes))
	for _, node := range nodes {
		refTable[node.ID] = node
	}
	text, _, err := newPrinter(func(id string) *reflection.RunType { return refTable[id] })(refTable[rootID])
	return text, err
}

func wireProp(id, name string, child string, readonly, optional bool) *reflection.RunType {
	return &reflection.RunType{ID: id, Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true,
		Readonly: readonly, Optional: optional, Child: makeRef(child)}
}

func wireArgument(id, child string) *reflection.RunType {
	return &reflection.RunType{ID: id, Kind: reflection.KindParameter, Child: makeRef(child)}
}

func TestCloneWireTypePrinter_EveryKind(t *testing.T) {
	nodes := []*reflection.RunType{
		{ID: "num", Kind: reflection.KindNumber},
		{ID: "str", Kind: reflection.KindString},
		{ID: "big", Kind: reflection.KindBigInt},
		{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate, ClassRef: &reflection.ClassRef{Builtin: "Date"}},
		{ID: "url", Kind: reflection.KindClass, SubKind: reflection.SubKindUrl, ClassRef: &reflection.ClassRef{Builtin: "URL"}},
		{ID: "lbig", Kind: reflection.KindLiteral, Literal: "42", Flags: []string{"bigint"}},
		wireArgument("setItem", "str"),
		{ID: "set", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, ClassRef: &reflection.ClassRef{Builtin: "Set"},
			Arguments: []*reflection.RunType{makeRef("setItem")}},
		wireArgument("mapKey", "str"), wireArgument("mapValue", "date"),
		{ID: "map", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, ClassRef: &reflection.ClassRef{Builtin: "Map"},
			Arguments: []*reflection.RunType{makeRef("mapKey"), makeRef("mapValue")}},
		{ID: "boxId", Kind: reflection.KindProperty, Name: "id", IsSafeName: true, Readonly: true, Child: makeRef("num")},
		{ID: "box", Kind: reflection.KindClass, TypeName: "Box", ClassRef: &reflection.ClassRef{Name: "Box"},
			Children: []*reflection.RunType{makeRef("boxId")}},
		wireProp("pId", "id", "num", true, false), wireProp("pWhen", "when", "date", false, false),
		wireProp("pLink", "link", "url", false, false), wireProp("pBig", "big", "big", false, false),
		wireProp("pLitBig", "litBig", "lbig", false, false), wireProp("pTags", "tags", "set", false, false),
		wireProp("pLookup", "lookup", "map", false, false), wireProp("pBox", "box", "box", false, false),
		wireProp("pOpt", "opt", "str", true, true),
		{ID: "payload", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
			makeRef("pId"), makeRef("pWhen"), makeRef("pLink"), makeRef("pBig"), makeRef("pLitBig"),
			makeRef("pTags"), makeRef("pLookup"), makeRef("pBox"), makeRef("pOpt")}},
		{ID: "sym", Kind: reflection.KindSymbol},
		{ID: "fn", Kind: reflection.KindFunction},
	}
	got, err := wireTypeText(t, nodes, "payload", RenderOpts{})
	if err != nil {
		t.Fatal(err)
	}
	want := "{big: string; box: W_box; id: number; link: string; litBig: '42'; lookup: [string, string][]; opt?: string; tags: string[]; when: string}"
	if got != want {
		t.Errorf("payload wire =\n  %s\nwant\n  %s", got, want)
	}
	if got, _ := wireTypeText(t, nodes, "box", RenderOpts{}); got != "{id: number}" {
		t.Errorf("a class instance travels as its data members without readonly, got %q", got)
	}
	for _, nonData := range []string{"sym", "fn"} {
		for _, opts := range []RenderOpts{{}, {Profile: scriptcProfile()}} {
			if text, err := wireTypeText(t, nodes, nonData, opts); err != nil || text != nonDataWire {
				t.Errorf("%s has no JSON form, so it prints %s in every target, got %q, %v", nonData, nonDataWire, text, err)
			}
		}
	}
}

// The wire type takes absent markers from absentMarkerOf and union arm indexes from buildFlatLayout, never a copy.
func TestCloneWireTypePrinter_ReadsTheEncoderLayout(t *testing.T) {
	refTable := tupleWireTypes()
	var tupleNodes []*reflection.RunType
	for _, node := range refTable {
		tupleNodes = append(tupleNodes, node)
	}
	ctx := &EmitContext{walker: &Walker{RefTable: refTable}}
	for _, probe := range []struct{ rootID, free, fixed string }{
		{"optStr", "[number, (string | null)?]", "[number, string | " + absentMarkerOf(refTable["m1strOpt"].Child, ctx) + "]"},
		{"optNum", "[string, (number | null)?]", "[string, number | " + absentMarkerOf(refTable["m1numOpt"].Child, ctx) + "]"},
		{"rest", "[number, ...string[]]", "[number, string[]]"},
		{"restBig", "[number, ...string[]]", "[number, string[]]"},
		{"fixed", "[number, string]", "[number, string]"},
	} {
		free, err := wireTypeText(t, tupleNodes, probe.rootID, RenderOpts{})
		if err != nil || free != probe.free {
			t.Errorf("%s free = %q, %v; want %q", probe.rootID, free, err, probe.free)
		}
		fixed, err := wireTypeText(t, tupleNodes, probe.rootID, RenderOpts{FixedTuples: true})
		if err != nil || fixed != probe.fixed {
			t.Errorf("%s fixed = %q, %v; want %q", probe.rootID, fixed, err, probe.fixed)
		}
	}

	big := &reflection.RunType{ID: "big", Kind: reflection.KindBigInt}
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	tagA := &reflection.RunType{ID: "tagA", Kind: reflection.KindProperty, Name: "tag", IsSafeName: true, Child: makeRef("str")}
	valA := &reflection.RunType{ID: "valA", Kind: reflection.KindProperty, Name: "val", IsSafeName: true, Child: makeRef("big")}
	tagB := &reflection.RunType{ID: "tagB", Kind: reflection.KindProperty, Name: "tag", IsSafeName: true, Child: makeRef("str")}
	valB := &reflection.RunType{ID: "valB", Kind: reflection.KindProperty, Name: "val", IsSafeName: true, Optional: true, Child: makeRef("str")}
	objA := &reflection.RunType{ID: "objA", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("tagA"), makeRef("valA")}}
	objB := &reflection.RunType{ID: "objB", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("tagB"), makeRef("valB")}}
	union := &reflection.RunType{ID: "uni", Kind: reflection.KindUnion,
		Children:          []*reflection.RunType{makeRef("big"), makeRef("objA"), makeRef("objB")},
		SafeUnionChildren: []*reflection.RunType{makeRef("big"), makeRef("objA"), makeRef("objB")}}
	unionNodes := []*reflection.RunType{big, num, str, tagA, valA, tagB, valB, objA, objB, union}
	layout := buildFlatLayout(union, layoutCtx(t, unionNodes))
	if layout.NeedsDiscriminator || len(layout.AtomicMembers) != 1 || len(layout.MergedProps) != 2 {
		t.Fatalf("fixture no longer lays out as expected: %+v", layout)
	}
	// bigint and string both write a JSON string, so both candidates are paired.
	val := layout.MergedProps[1]
	want := "string | {tag: string; val?: [0, string] | [1, string]}"
	if val.Name != "val" || !val.NeedsDiscriminator || val.Required {
		t.Fatalf("fixture's merged val prop changed: %+v", val)
	}
	if got, err := wireTypeText(t, unionNodes, "uni", RenderOpts{}); err != nil || got != want {
		t.Errorf("union wire = %q, %v; want %q", got, err, want)
	}
}

func TestCloneWireTypePrinter_OverlappingIndexSignatures(t *testing.T) {
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "num", Kind: reflection.KindNumber},
		{ID: "big", Kind: reflection.KindBigInt},
		{ID: "u", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("big"), makeRef("num")}},
		{ID: "ov1", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
			{Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("u")},
			{Kind: reflection.KindIndexSignature, Index: makeRef("num"), Child: makeRef("big")},
		}},
	}
	got, err := wireTypeText(t, nodes, "ov1", RenderOpts{})
	if want := "{[key: string]: W_u | string; [key: number]: string}"; err != nil || got != want {
		t.Errorf("overlapping wire index signatures = %q, %v; want %q", got, err, want)
	}
}

// A JSON key is any string; keys that widen to string merge into one signature.
func TestCloneWireTypePrinter_TemplateKeysPrintAsString(t *testing.T) {
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "num", Kind: reflection.KindNumber},
		{ID: "bool", Kind: reflection.KindBoolean},
		{ID: "tpl", Kind: reflection.KindTemplateLiteral},
		{ID: "one", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
			{Kind: reflection.KindIndexSignature, Index: makeRef("tpl"), Child: makeRef("num"), Readonly: true},
		}},
		{ID: "two", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
			wireProp("pa", "a", "bool", false, false),
			{Kind: reflection.KindIndexSignature, Index: makeRef("tpl"), Child: makeRef("num")},
			{Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("str")},
		}},
		{ID: "nest", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{wireProp("pr", "r", "one", false, false)}},
		{ID: "opt", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
			wireProp("pid", "id", "str", false, true),
			{Kind: reflection.KindIndexSignature, Index: makeRef("tpl"), Child: makeRef("num")},
		}},
	}
	for root, want := range map[string]string{
		"one":  "Record<string, number>",
		"two":  "{a: boolean; [key: string]: number | string | boolean}",
		"nest": "{r: W_one}",
		"opt":  "{id?: string; [key: string]: number | string | undefined}",
	} {
		for _, opts := range []RenderOpts{{}, {Profile: scriptcProfile()}} {
			if got, err := wireTypeText(t, nodes, root, opts); err != nil || got != want {
				t.Errorf("%s wire (%s) = %q, %v; want %q", root, opts.Profile.Key(), got, err, want)
			}
		}
	}
}

// TS checks each declared field against the string index: a field whose wire differs joins the index's union.
func TestWireTypePrinters_FieldJoinsTheStringIndex(t *testing.T) {
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "num", Kind: reflection.KindNumber},
		{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate, ClassRef: &reflection.ClassRef{Builtin: "Date"}},
		{ID: "u", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("date"), makeRef("num")}},
		{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
			wireProp("pid", "id", "date", false, false),
			{Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("u")},
		}},
	}
	for _, opts := range []RenderOpts{{}, {Profile: scriptcProfile()}} {
		if got, err := wireTypeText(t, nodes, "obj", opts); err != nil || got != "{id: string; [key: string]: W_u | string}" {
			t.Errorf("clone wire (%s) = %q, %v", opts.Profile.Key(), got, err)
		}
		if got, err := compactTypeText(t, nodes, "obj", opts); err != nil || got != "{id: string; [key: string]: C_u | string}" {
			t.Errorf("compact wire (%s) = %q, %v", opts.Profile.Key(), got, err)
		}
	}
}

// A readonly array or tuple keeps readonly: an encoder passes one of strings through as is.
func TestWireTypePrinters_ReadonlyArrayAndTupleKeepReadonly(t *testing.T) {
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "arr", Kind: reflection.KindArray, Readonly: true, Child: makeRef("str")},
		{ID: "tup", Kind: reflection.KindTuple, Readonly: true, Children: []*reflection.RunType{
			{ID: "slot", Kind: reflection.KindTupleMember, Child: makeRef("str")},
		}},
	}
	for _, opts := range []RenderOpts{{}, {Profile: scriptcProfile()}} {
		for id, want := range map[string]string{"arr": "readonly string[]", "tup": "readonly [string]"} {
			if got, err := wireTypeText(t, nodes, id, opts); err != nil || got != want {
				t.Errorf("clone wire %s (%s) = %q, %v", id, opts.Profile.Key(), got, err)
			}
			if got, err := compactTypeText(t, nodes, id, opts); err != nil || got != want {
				t.Errorf("compact wire %s (%s) = %q, %v", id, opts.Profile.Key(), got, err)
			}
		}
	}
}

// Each kind prints its exact clone and compact wire, prints nonDataWire (no JSON form), or never reaches a printer.
func TestWireTypePrinters_PrintsOrRefusesEachKind(t *testing.T) {
	str := func() *reflection.RunType { return &reflection.RunType{ID: "str", Kind: reflection.KindString} }
	object := func(memberKind reflection.ReflectionKind) func() *reflection.RunType {
		return func() *reflection.RunType {
			member := &reflection.RunType{ID: "member", Kind: memberKind, Name: "value", IsSafeName: true}
			if memberKind == reflection.KindProperty || memberKind == reflection.KindPropertySignature {
				member.Child = str()
			}
			return &reflection.RunType{ID: "object", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{member}}
		}
	}
	tuple := func() *reflection.RunType {
		return &reflection.RunType{ID: "tuple", Kind: reflection.KindTuple,
			Children: []*reflection.RunType{{ID: "slot", Kind: reflection.KindTupleMember, Child: str()}}}
	}
	// refused: the kind never reaches a printer. A member kind prints through its object, a method as no member.
	const refused = "refused"
	type row struct {
		clone, compact string
		build          func() *reflection.RunType
	}
	same := func(text string, build func() *reflection.RunType) row { return row{text, text, build} }
	rows := map[reflection.ReflectionKind]row{
		reflection.KindNever: same("never", nil), reflection.KindAny: same("any", nil),
		reflection.KindUnknown: same("unknown", nil), reflection.KindObject: same("object", nil),
		reflection.KindString: same("string", nil), reflection.KindNumber: same("number", nil),
		reflection.KindBoolean: same("boolean", nil), reflection.KindNull: same("null", nil),
		// JSON holds `null` where the value is `undefined`, and the encoder writes that `null` itself.
		reflection.KindVoid: same("null", nil), reflection.KindUndefined: same("null", nil),
		reflection.KindBigInt: same("string", nil),
		reflection.KindSymbol: same(nonDataWire, nil), reflection.KindRegexp: same(nonDataWire, nil),
		reflection.KindFunction: same(nonDataWire, nil),
		reflection.KindLiteral: same("'a'", func() *reflection.RunType {
			return &reflection.RunType{ID: "lit", Kind: reflection.KindLiteral, Literal: "a"}
		}),
		reflection.KindTemplateLiteral: same("`a`", func() *reflection.RunType {
			return &reflection.RunType{ID: "tpl", Kind: reflection.KindTemplateLiteral,
				Literal: map[string]any{"templateLiteral": map[string]any{"texts": []any{"a"}, "placeholders": []any{}}}}
		}),
		reflection.KindPromise: same(nonDataWire, func() *reflection.RunType {
			return &reflection.RunType{ID: "promise", Kind: reflection.KindPromise, Child: str()}
		}),
		reflection.KindClass: {"{}", "[]", func() *reflection.RunType {
			return &reflection.RunType{ID: "class", Kind: reflection.KindClass, TypeName: "Box", ClassRef: &reflection.ClassRef{Name: "Box"}}
		}},
		reflection.KindEnum: same("'red'", func() *reflection.RunType {
			return &reflection.RunType{ID: "enum", Kind: reflection.KindEnum, TypeName: "Color", EnumVal: map[string]any{"Red": "red"}}
		}),
		reflection.KindUnion: same("number | string", func() *reflection.RunType {
			return &reflection.RunType{ID: "union", Kind: reflection.KindUnion,
				Children: []*reflection.RunType{str(), {ID: "num", Kind: reflection.KindNumber}}}
		}),
		reflection.KindArray: same("string[]", func() *reflection.RunType {
			return &reflection.RunType{ID: "array", Kind: reflection.KindArray, Child: str()}
		}),
		reflection.KindObjectLiteral:     {"{value: string}", "[string]", object(reflection.KindProperty)},
		reflection.KindProperty:          {"{value: string}", "[string]", object(reflection.KindProperty)},
		reflection.KindPropertySignature: {"{value: string}", "[string]", object(reflection.KindPropertySignature)},
		reflection.KindMethod:            {"{}", "[]", object(reflection.KindMethod)},
		reflection.KindMethodSignature:   {"{}", "[]", object(reflection.KindMethodSignature)},
		reflection.KindCallSignature:     {"{}", "[]", object(reflection.KindCallSignature)},
		reflection.KindIndexSignature: same("Record<string, string>", func() *reflection.RunType {
			return &reflection.RunType{ID: "indexed", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
				{ID: "index", Kind: reflection.KindIndexSignature, Index: str(), Child: str()}}}
		}),
		reflection.KindTuple:       same("[string]", tuple),
		reflection.KindTupleMember: same("[string]", tuple),
		reflection.KindParameter: same(nonDataWire, func() *reflection.RunType {
			return &reflection.RunType{ID: "fn", Kind: reflection.KindFunction,
				Parameters: []*reflection.RunType{{ID: "param", Kind: reflection.KindParameter, Name: "value", Child: str()}}}
		}),
		reflection.KindIntersection: same(refused, nil), reflection.KindEnumMember: same(refused, nil),
		reflection.KindRest: same(refused, nil), reflection.KindTypeParameter: same(refused, nil),
		reflection.KindInfer: same(refused, nil),
	}
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		row, ok := rows[kind]
		if !ok {
			t.Errorf("kind %d has no row: say what the wire type prints for it, or that it never reaches a printer", kind)
			continue
		}
		build := row.build
		if build == nil {
			build = func() *reflection.RunType { return &reflection.RunType{ID: "bare", Kind: kind} }
		}
		resolve := func(string) *reflection.RunType { return nil }
		// The wire never depends on the target.
		for _, opts := range []RenderOpts{{}, {Profile: scriptcProfile()}} {
			for _, form := range []struct {
				name, want string
				text       func(*reflection.RunType) (string, []string, error)
			}{
				{"clone", row.clone, NewCloneWireTypePrinter(resolve, opts, "W_").Text},
				{"compact", row.compact, NewCompactWireTypePrinter(resolve, opts, "C_").Text},
			} {
				text, _, err := form.text(build())
				if form.want == refused {
					if err == nil {
						t.Errorf("%s: kind %d never reaches a printer, yet printed %q", form.name, kind, text)
					}
					continue
				}
				if err != nil || text != form.want {
					t.Errorf("%s: kind %d prints %q, %v; want %q", form.name, kind, text, err, form.want)
				}
			}
		}
	}
}

// A print that fails after naming a module names none: the resolver imports nothing for it.
func TestWireTypePrinters_FailedPrintNamesNoModule(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	named := &reflection.RunType{ID: "named", Kind: reflection.KindArray, Child: str}
	root := &reflection.RunType{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		wireProp("first", "first", "named", false, false),
		{ID: "second", Kind: reflection.KindPropertySignature, Name: "second", IsSafeName: true,
			Child: &reflection.RunType{ID: "refused", Kind: reflection.KindIntersection}},
	}}
	refTable := map[string]*reflection.RunType{"str": str, "named": named, "root": root}
	resolve := func(id string) *reflection.RunType { return refTable[id] }
	for name, text := range map[string]func(*reflection.RunType) (string, []string, error){
		"clone":   NewCloneWireTypePrinter(resolve, RenderOpts{}, "W_").Text,
		"compact": NewCompactWireTypePrinter(resolve, RenderOpts{}, "C_").Text,
	} {
		if printed, modules, err := text(root); err == nil || printed != "" || modules != nil {
			t.Errorf("%s: printed %q naming %v, err %v; want an error naming no module", name, printed, modules, err)
		}
	}
}

// An embedded printer would answer a kind the wire never chose, so the wire printer spells all of them.
func TestWireTypePrinters_EmbedsNothing(t *testing.T) {
	for _, typ := range []reflect.Type{reflect.TypeOf(CloneWireTypePrinter{}), reflect.TypeOf(CompactWireTypePrinter{})} {
		for i := range typ.NumField() {
			if typ.Field(i).Anonymous {
				t.Errorf("%s embeds %s", typ.Name(), typ.Field(i).Type)
			}
		}
	}
}

// Union shapes of the layout tests: a union the encoder wraps prints its envelope, one it writes raw prints its arms.
func TestCloneWireTypePrinter_UnionShapesFollowTheLayout(t *testing.T) {
	prop := func(id, name, child string, optional bool) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindProperty, Name: name, IsSafeName: true, Optional: optional, Child: makeRef(child)}
	}
	object := func(id string, members ...string) *reflection.RunType {
		children := make([]*reflection.RunType, len(members))
		for i, member := range members {
			children[i] = makeRef(member)
		}
		return &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral, Children: children}
	}
	union := func(arms ...string) *reflection.RunType {
		refs := make([]*reflection.RunType, len(arms))
		safe := make([]*reflection.RunType, len(arms))
		for i, arm := range arms {
			refs[i], safe[i] = makeRef(arm), makeRef(arm)
		}
		return &reflection.RunType{ID: "uni", Kind: reflection.KindUnion, Children: refs, SafeUnionChildren: safe}
	}
	atoms := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString}, {ID: "num", Kind: reflection.KindNumber},
		{ID: "bln", Kind: reflection.KindBoolean}, {ID: "big", Kind: reflection.KindBigInt},
		{ID: "fn", Kind: reflection.KindFunction},
	}
	for _, shape := range []struct {
		name   string
		nodes  []*reflection.RunType
		paired bool
		want   string
	}{
		{"atomic only", []*reflection.RunType{union("str", "num", "bln")}, false, "boolean | number | string"},
		{"atom and plain object", []*reflection.RunType{prop("pa", "a", "num", false), object("obj", "pa"), union("str", "obj")},
			false, "W_obj | string"},
		{"candidates needing a sub-wrap", []*reflection.RunType{
			prop("paS", "a", "str", false), prop("paB", "a", "big", false), object("obS", "paS"), object("obB", "paB"),
			union("obS", "obB")}, true, "{a: [0, string] | [1, string]}"},
		{"optional on one member", []*reflection.RunType{
			prop("pa", "a", "big", false), prop("pbOpt", "b", "big", true), prop("pb", "b", "big", false),
			object("obA", "pa", "pbOpt"), object("obB", "pb"), union("obA", "obB")}, false, "W_obA | W_obB"},
		{"method sibling strips a candidate", []*reflection.RunType{
			prop("f0o", "f0", "str", true),
			{ID: "f0m", Kind: reflection.KindMethodSignature, Name: "f0", IsSafeName: true},
			prop("f1o", "f1", "big", true), prop("f1f", "f1", "fn", false),
			object("obA", "f0o", "f1o"), object("obB", "f0m", "f1f"), union("obA", "obB")}, false, "W_obA"},
	} {
		nodes := append(append([]*reflection.RunType{}, atoms...), shape.nodes...)
		layout := buildFlatLayout(nodes[len(nodes)-1], layoutCtx(t, nodes))
		paired := layout.NeedsDiscriminator
		for _, prop := range layout.MergedProps {
			paired = paired || prop.NeedsDiscriminator
		}
		if paired != shape.paired {
			t.Errorf("%s: the encoder writes a pair = %v, the fixture says %v", shape.name, paired, shape.paired)
		}
		if got, err := wireTypeText(t, nodes, "uni", RenderOpts{}); err != nil || got != shape.want {
			t.Errorf("%s: wire = %q, %v; want %q", shape.name, got, err, shape.want)
		}
	}
}

func TestCloneWireTypePrinter_DropsIndexSignatureTheEncoderSkips(t *testing.T) {
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "sym", Kind: reflection.KindSymbol},
		{ID: "fn", Kind: reflection.KindFunction},
		{ID: "symRec", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
			{Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("sym")}}},
		{ID: "fnRec", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
			{Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("fn")}}},
	}
	for rootID, want := range map[string]string{"symRec": "{}", "fnRec": "{}"} {
		if got, err := wireTypeText(t, nodes, rootID, RenderOpts{Profile: scriptcProfile()}); err != nil || got != want {
			t.Errorf("%s wire = %q, %v; want %q", rootID, got, err, want)
		}
	}
}

// JSON writes `undefined` as `null` in an array slot and drops a key that holds it: the wire type says both.
func TestCloneWireTypePrinter_FollowsJsonUndefined(t *testing.T) {
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "und", Kind: reflection.KindUndefined},
		{ID: "unk", Kind: reflection.KindUnknown},
		{ID: "arr", Kind: reflection.KindArray, Child: makeRef("und")},
		{ID: "unkArr", Kind: reflection.KindArray, Child: makeRef("unk")},
		{ID: "mUnd", Kind: reflection.KindTupleMember, Child: makeRef("und")},
		{ID: "mOpt", Kind: reflection.KindTupleMember, Optional: true, Child: makeRef("und")},
		{ID: "tuple", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("mUnd"), makeRef("mOpt")}},
		wireArgument("setItem", "und"),
		{ID: "set", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, ClassRef: &reflection.ClassRef{Builtin: "Set"},
			Arguments: []*reflection.RunType{makeRef("setItem")}},
		wireArgument("mapKey", "str"), wireArgument("mapValue", "und"),
		{ID: "map", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, ClassRef: &reflection.ClassRef{Builtin: "Map"},
			Arguments: []*reflection.RunType{makeRef("mapKey"), makeRef("mapValue")}},
		wireProp("pUnd", "u", "und", false, false), wireProp("pUnk", "k", "unk", false, false),
		wireProp("pStr", "s", "str", false, false),
		{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
			makeRef("pUnd"), makeRef("pUnk"), makeRef("pStr")}},
	}
	cases := map[string]string{
		"arr":    "null[]",
		"unkArr": "unknown[]",
		"tuple":  "[null, null?]",
		"set":    "null[]",
		"map":    "[string, null][]",
		"obj":    "{k?: unknown; s: string}",
	}
	for id, want := range cases {
		got, err := wireTypeText(t, nodes, id, RenderOpts{})
		if err != nil || got != want {
			t.Errorf("%s wire = %q, %v; want %q", id, got, err, want)
		}
	}
	if got, err := wireTypeText(t, nodes, "tuple", RenderOpts{FixedTuples: true}); err != nil || !strings.HasPrefix(got, "[null, null | ") {
		t.Errorf("fixed tuple slots take null too, got %q, %v", got, err)
	}
}
