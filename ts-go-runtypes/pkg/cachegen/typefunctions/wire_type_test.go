package typefunctions

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// wireGraph builds hand made RunType graphs; a node with a TypeName prints as a reference to its own module.
type wireGraph struct {
	nodes []*reflection.RunType
}

func (graph *wireGraph) add(node *reflection.RunType) *reflection.RunType {
	if node.ID == "" {
		node.ID = fmt.Sprintf("n%d", len(graph.nodes))
	}
	graph.nodes = append(graph.nodes, node)
	return makeRef(node.ID)
}

func (graph *wireGraph) leaf(kind reflection.ReflectionKind) *reflection.RunType {
	return graph.add(&reflection.RunType{Kind: kind})
}

func (graph *wireGraph) literal(value any, flags ...string) *reflection.RunType {
	return graph.add(&reflection.RunType{Kind: reflection.KindLiteral, Literal: value, Flags: flags})
}

func (graph *wireGraph) prop(name string, child *reflection.RunType, optional bool) *reflection.RunType {
	return graph.add(&reflection.RunType{Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true, Optional: optional, Child: child})
}

func (graph *wireGraph) object(props ...*reflection.RunType) *reflection.RunType {
	return graph.add(&reflection.RunType{Kind: reflection.KindObjectLiteral, Children: props})
}

func (graph *wireGraph) named(ref *reflection.RunType, name string) *reflection.RunType {
	graph.node(ref).TypeName = name
	return ref
}

func (graph *wireGraph) union(members ...*reflection.RunType) *reflection.RunType {
	return graph.add(&reflection.RunType{Kind: reflection.KindUnion, Children: members, SafeUnionChildren: members})
}

func (graph *wireGraph) array(item *reflection.RunType) *reflection.RunType {
	return graph.add(&reflection.RunType{Kind: reflection.KindArray, Child: item})
}

type slotSpec struct {
	child    *reflection.RunType
	optional bool
	rest     bool
}

func (graph *wireGraph) tuple(slots ...slotSpec) *reflection.RunType {
	members := make([]*reflection.RunType, len(slots))
	for i, slot := range slots {
		position := i
		member := &reflection.RunType{Kind: reflection.KindTupleMember, Child: slot.child, Optional: slot.optional, Position: &position}
		if slot.rest {
			member.Flags = []string{"rest"}
		}
		members[i] = graph.add(member)
	}
	return graph.add(&reflection.RunType{Kind: reflection.KindTuple, Children: members})
}

func (graph *wireGraph) class(subKind reflection.ReflectionSubKind, props ...*reflection.RunType) *reflection.RunType {
	return graph.add(&reflection.RunType{Kind: reflection.KindClass, SubKind: subKind, Children: props})
}

func (graph *wireGraph) mapOf(key, value *reflection.RunType) *reflection.RunType {
	keyWrapper := graph.add(&reflection.RunType{Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Child: key})
	valueWrapper := graph.add(&reflection.RunType{Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Child: value})
	return graph.add(&reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindMap, Arguments: []*reflection.RunType{keyWrapper, valueWrapper}})
}

func (graph *wireGraph) setOf(item *reflection.RunType) *reflection.RunType {
	wrapper := graph.add(&reflection.RunType{Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Child: item})
	return graph.add(&reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindSet, Arguments: []*reflection.RunType{wrapper}})
}

func (graph *wireGraph) indexSig(key, value *reflection.RunType) *reflection.RunType {
	return graph.add(&reflection.RunType{Kind: reflection.KindIndexSignature, Index: key, Child: value})
}

func (graph *wireGraph) date() *reflection.RunType {
	return graph.class(reflection.SubKindDate)
}

func (graph *wireGraph) node(ref *reflection.RunType) *reflection.RunType {
	for _, node := range graph.nodes {
		if node.ID == ref.ID {
			return node
		}
	}
	return nil
}

func (graph *wireGraph) refTable() map[string]*reflection.RunType {
	table := make(map[string]*reflection.RunType, len(graph.nodes))
	for _, node := range graph.nodes {
		table[node.ID] = node
	}
	return table
}

func (graph *wireGraph) printer() *WirePrinter {
	return NewWirePrinter(graph.refTable(), NewFactsTable(), func(node *reflection.RunType) bool { return node.TypeName != "" })
}

// both prints root in both forms: "" for a form with no text, plus that form's reason.
// static uses the emitMode static printer; params makes root a route's params.
func (graph *wireGraph) both(root *reflection.RunType, static, params bool) (exact, parse string, exactWhy, parseWhy *NoWire) {
	printer := graph.printer()
	if static {
		printer = printer.Static(nil, map[string]bool{root.ID: params})
	}
	exact, _, exactWhy, _ = printer.Text(root, WireExact)
	parse, _, parseWhy, _ = printer.Text(root, WireParse)
	return exact, parse, exactWhy, parseWhy
}

// wireRow is one expected answer: a text per form, or a reason.
type wireRow struct {
	name       string
	build      func(graph *wireGraph) *reflection.RunType
	exact      string
	exactWhy   NoWireReason
	parse      string // "=" means the exact text
	parseWhy   NoWireReason
	writtenAny bool // the source type writes an untyped member, which the parse form reads as `unknown`
	// whyPath is where the reason fired: the member or arm a later build error names.
	whyPath string
	// static prints with the emitMode static printer; params makes the root a route's params.
	static, params bool
}

func (row wireRow) check(t *testing.T) {
	t.Helper()
	graph := &wireGraph{}
	root := row.build(graph)
	exact, parse, exactWhy, parseWhy := graph.both(root, row.static, row.params)
	if row.exactWhy != 0 {
		if exactWhy == nil || exactWhy.Reason != row.exactWhy {
			t.Errorf("%s: exact form want reason %v, got text %q why %+v", row.name, row.exactWhy, exact, exactWhy)
		}
	} else if exact != row.exact {
		t.Errorf("%s: exact form\n got %q (why %+v)\nwant %q", row.name, exact, exactWhy, row.exact)
	}
	wantParse := row.parse
	if wantParse == "=" {
		wantParse = row.exact
	}
	if row.parseWhy != 0 {
		if parseWhy == nil || parseWhy.Reason != row.parseWhy {
			t.Errorf("%s: parse form want reason %v, got text %q why %+v", row.name, row.parseWhy, parse, parseWhy)
		}
	} else if row.exactWhy == 0 && parse != wantParse {
		t.Errorf("%s: parse form\n got %q (why %+v)\nwant %q", row.name, parse, parseWhy, wantParse)
	}
	if row.whyPath != "" {
		why := parseWhy
		if row.exactWhy != 0 {
			why = exactWhy
		}
		if why == nil || why.Path != row.whyPath {
			t.Errorf("%s: reason path\n got %+v\nwant %q", row.name, why, row.whyPath)
		}
	}
	if strings.Contains(" "+exact+" ", "any") && regexp.MustCompile(`\bany\b`).MatchString(exact+parse) {
		t.Errorf("%s: a printed text holds `any`: %q / %q", row.name, exact, parse)
	}
	if !row.writtenAny && regexp.MustCompile(`\bunknown\b`).MatchString(parse) {
		t.Errorf("%s: the parse form holds `unknown`: %q", row.name, parse)
	}
	if !row.writtenAny && regexp.MustCompile(`\bunknown\b`).MatchString(exact) {
		t.Errorf("%s: the exact form holds `unknown` the source never wrote: %q", row.name, exact)
	}
}

func templateLiteral(texts []any, spans ...map[string]any) map[string]any {
	placeholders := make([]any, len(spans))
	for i, span := range spans {
		placeholders[i] = span
	}
	return map[string]any{"templateLiteral": map[string]any{"texts": texts, "placeholders": placeholders}}
}

// kindRows has one row per reflection kind: its wire at the root, or why it has none.
var kindRows = map[reflection.ReflectionKind]wireRow{
	reflection.KindNever:   {exactWhy: NoWireNotData},
	reflection.KindAny:     {exact: "unknown", parse: "=", writtenAny: true},
	reflection.KindUnknown: {exact: "unknown", parse: "=", writtenAny: true},
	// A root `undefined` or `void` is the encoder's root wrap; as a member or item it is `null`.
	reflection.KindVoid:      {exact: "[null]", parse: "="},
	reflection.KindObject:    {exact: "object", parse: "="},
	reflection.KindString:    {exact: "string", parse: "="},
	reflection.KindNumber:    {exact: "number", parse: "="},
	reflection.KindBoolean:   {exact: "boolean", parse: "="},
	reflection.KindSymbol:    {exactWhy: NoWireNotData},
	reflection.KindBigInt:    {exact: "string", parse: "="},
	reflection.KindNull:      {exact: "null", parse: "="},
	reflection.KindUndefined: {exact: "[null]", parse: "="},
	reflection.KindRegexp:    {exactWhy: NoWireNotData},
	reflection.KindLiteral: {
		build: func(graph *wireGraph) *reflection.RunType { return graph.literal("a") },
		exact: "'a'", parse: "=",
	},
	reflection.KindTemplateLiteral: {
		build: func(graph *wireGraph) *reflection.RunType {
			return graph.add(&reflection.RunType{Kind: reflection.KindTemplateLiteral, Literal: templateLiteral([]any{"id_", "-", ""},
				map[string]any{"kind": float64(reflection.KindNumber)}, map[string]any{"kind": float64(reflection.KindAny)})})
		},
		exact: "`id_${number}-${string}`", parse: "=",
	},
	reflection.KindProperty: {
		build: func(graph *wireGraph) *reflection.RunType {
			return graph.add(&reflection.RunType{Kind: reflection.KindProperty, Name: "a", Child: graph.date()})
		},
		exact: "string", parse: "=",
	},
	reflection.KindMethod:    {exactWhy: NoWireNotData},
	reflection.KindFunction:  {exactWhy: NoWireNotData},
	reflection.KindParameter: {exactWhy: NoWireNotData},
	reflection.KindPromise:   {exactWhy: NoWireNotData},
	reflection.KindClass: {
		build: func(graph *wireGraph) *reflection.RunType { return graph.date() },
		exact: "string", parse: "=",
	},
	reflection.KindTypeParameter: {exactWhy: NoWireNotData},
	reflection.KindEnum: {
		build: func(graph *wireGraph) *reflection.RunType {
			return graph.add(&reflection.RunType{Kind: reflection.KindEnum, EnumVal: map[string]any{"B": float64(1), "A": float64(0)}})
		},
		exact: "0 | 1", parse: "=",
	},
	reflection.KindUnion: {
		build: func(graph *wireGraph) *reflection.RunType {
			return graph.union(graph.date(), graph.leaf(reflection.KindNumber))
		},
		exact: "[0, string] | [1, number]", parse: "[number, string | number]",
	},
	reflection.KindIntersection: {exactWhy: NoWireNotData},
	reflection.KindArray: {
		build: func(graph *wireGraph) *reflection.RunType { return graph.array(graph.leaf(reflection.KindBigInt)) },
		exact: "string[]", parse: "=",
	},
	reflection.KindTuple: {
		build: func(graph *wireGraph) *reflection.RunType {
			return graph.tuple(slotSpec{child: graph.leaf(reflection.KindString)}, slotSpec{child: graph.date()})
		},
		exact: "[string, string]", parse: "=",
	},
	reflection.KindTupleMember: {
		build: func(graph *wireGraph) *reflection.RunType {
			return graph.add(&reflection.RunType{Kind: reflection.KindTupleMember, Child: graph.leaf(reflection.KindBigInt)})
		},
		exact: "string", parse: "=",
	},
	reflection.KindEnumMember: {exactWhy: NoWireNotData},
	reflection.KindRest:       {exactWhy: NoWireNotData},
	reflection.KindObjectLiteral: {
		build: func(graph *wireGraph) *reflection.RunType {
			return graph.object(graph.prop("b", graph.leaf(reflection.KindNumber), true), graph.prop("a", graph.date(), false))
		},
		exact: "{a: string; b?: number}", parse: "=",
	},
	reflection.KindIndexSignature: {
		build: func(graph *wireGraph) *reflection.RunType {
			return graph.indexSig(graph.leaf(reflection.KindString), graph.date())
		},
		exact: "{[key: string]: string}", parse: "=",
	},
	reflection.KindPropertySignature: {
		build: func(graph *wireGraph) *reflection.RunType {
			return graph.prop("a", graph.leaf(reflection.KindBigInt), false)
		},
		exact: "string", parse: "=",
	},
	reflection.KindMethodSignature: {exactWhy: NoWireNotData},
	reflection.KindInfer:           {exactWhy: NoWireNotData},
	reflection.KindCallSignature:   {exactWhy: NoWireNotData},
}

func TestWireType_EveryKindHasARow(t *testing.T) {
	for kind := reflection.KindNever; kind < 256; kind++ {
		if reflection.FamilyOf(kind) == reflection.FamilyUnknown {
			continue
		}
		row, ok := kindRows[kind]
		if !ok {
			t.Errorf("kind %d has no row in kindRows: give its wire text, or the reason it has none", kind)
			continue
		}
		if row.build == nil {
			row.build = func(graph *wireGraph) *reflection.RunType { return graph.leaf(kind) }
		}
		row.name = fmt.Sprintf("kind %d", kind)
		row.check(t)
	}
}

// TestWireType_ParseFormEveryKindHasARow pins that every kind row gives its parse form: a text, `=` or a reason.
func TestWireType_ParseFormEveryKindHasARow(t *testing.T) {
	for kind, row := range kindRows {
		if row.exactWhy == 0 && row.parse == "" && row.parseWhy == 0 {
			t.Errorf("kind %d: its row gives no parse form", kind)
		}
	}
}

func runRows(t *testing.T, rows []wireRow) {
	t.Helper()
	for _, row := range rows {
		row.check(t)
	}
}

func TestWireType_Leaves(t *testing.T) {
	runRows(t, []wireRow{
		{name: "bigint literal", build: func(graph *wireGraph) *reflection.RunType { return graph.literal("12n", "bigint") }, exact: "'12'", parse: "="},
		{name: "number literal", build: func(graph *wireGraph) *reflection.RunType { return graph.literal(float64(-3)) }, exact: "-3", parse: "="},
		{name: "true", build: func(graph *wireGraph) *reflection.RunType { return graph.literal(true) }, exact: "true", parse: "="},
		{name: "symbol literal", build: func(graph *wireGraph) *reflection.RunType { return graph.literal("s", "symbol") }, exactWhy: NoWireNotData},
		{name: "URL", build: func(graph *wireGraph) *reflection.RunType { return graph.class(reflection.SubKindUrl) }, exact: "string", parse: "="},
		{name: "Temporal", build: func(graph *wireGraph) *reflection.RunType { return graph.class(reflection.SubKindTemporalInstant) }, exact: "string", parse: "="},
		{name: "non serializable class", build: func(graph *wireGraph) *reflection.RunType { return graph.class(reflection.SubKindNonSerializable) }, exactWhy: NoWireNotData},
		{name: "string enum", build: func(graph *wireGraph) *reflection.RunType {
			return graph.add(&reflection.RunType{Kind: reflection.KindEnum, EnumVal: map[string]any{"Red": "r", "Blue": "b", "Also": "r"}})
		}, exact: "'r' | 'b'", parse: "="},
		{name: "json override", build: func(graph *wireGraph) *reflection.RunType {
			return graph.add(&reflection.RunType{Kind: reflection.KindString, Overrides: map[string]string{"jsonEncoder": "cfn"}})
		}, exactWhy: NoWireOverride},
	})
}

func TestWireType_Objects(t *testing.T) {
	runRows(t, []wireRow{
		{name: "dropped members", build: func(graph *wireGraph) *reflection.RunType {
			fn := graph.leaf(reflection.KindFunction)
			method := graph.add(&reflection.RunType{Kind: reflection.KindMethodSignature, Name: "m"})
			static := graph.add(&reflection.RunType{Kind: reflection.KindProperty, Name: "s", IsStatic: true, Child: graph.leaf(reflection.KindString)})
			return graph.object(graph.prop("f", fn, false), method, static, graph.prop("__proto__", graph.leaf(reflection.KindString), false),
				graph.prop("sym", graph.leaf(reflection.KindSymbol), false), graph.prop("r", graph.leaf(reflection.KindRegexp), false),
				graph.prop("keep", graph.leaf(reflection.KindNumber), false))
		}, exact: "{keep: number}", parse: "="},
		{name: "required undefined and void are left out", build: func(graph *wireGraph) *reflection.RunType {
			return graph.object(graph.prop("u", graph.leaf(reflection.KindUndefined), false), graph.prop("v", graph.leaf(reflection.KindVoid), false))
		}, exact: "{u?: null; v?: null}", parse: "="},
		{name: "guarded member is optional", build: func(graph *wireGraph) *reflection.RunType {
			guarded := graph.add(&reflection.RunType{Kind: reflection.KindProperty, Name: "constructor", IsSafeName: true, Child: graph.leaf(reflection.KindString)})
			return graph.object(guarded)
		}, exact: "{constructor?: string}", parse: "="},
		{name: "unsafe name is quoted", build: func(graph *wireGraph) *reflection.RunType {
			return graph.object(graph.add(&reflection.RunType{Kind: reflection.KindPropertySignature, Name: "a-b", Child: graph.leaf(reflection.KindString)}))
		}, exact: "{'a-b': string}", parse: "="},
		{name: "index signature beside named keys", build: func(graph *wireGraph) *reflection.RunType {
			return graph.object(graph.prop("fixed", graph.leaf(reflection.KindNumber), false), graph.indexSig(graph.leaf(reflection.KindString), graph.date()))
		}, exact: "{fixed: number; [key: string]: string | number}", parse: "="},
		{name: "symbol keyed and function valued signatures dropped", build: func(graph *wireGraph) *reflection.RunType {
			return graph.object(graph.indexSig(graph.leaf(reflection.KindSymbol), graph.leaf(reflection.KindString)),
				graph.indexSig(graph.leaf(reflection.KindString), graph.leaf(reflection.KindFunction)), graph.prop("a", graph.leaf(reflection.KindString), false))
		}, exact: "{a: string}", parse: "="},
		{name: "user class prints its data members", build: func(graph *wireGraph) *reflection.RunType {
			return graph.class(reflection.SubKindNone, graph.prop("at", graph.date(), false), graph.add(&reflection.RunType{Kind: reflection.KindMethod, Name: "run"}))
		}, exact: "{at: string}", parse: "="},
		{name: "empty object is untyped in parse form", build: func(graph *wireGraph) *reflection.RunType { return graph.object() }, exact: "{}", parse: "unknown", writtenAny: true},
		{name: "written unknown member", build: func(graph *wireGraph) *reflection.RunType {
			return graph.object(graph.prop("meta", graph.leaf(reflection.KindUnknown), false))
		}, exact: "{meta: unknown}", parse: "=", writtenAny: true},
		{name: "a non data value in an array has no wire", build: func(graph *wireGraph) *reflection.RunType {
			return graph.object(graph.prop("steps", graph.array(graph.leaf(reflection.KindFunction)), false))
		}, exactWhy: NoWireNotData},
		{name: "callable interface", build: func(graph *wireGraph) *reflection.RunType {
			return graph.object(graph.add(&reflection.RunType{Kind: reflection.KindCallSignature}))
		}, exactWhy: NoWireNotData},
	})
}

func TestWireType_Tuples(t *testing.T) {
	str := func(graph *wireGraph) *reflection.RunType { return graph.leaf(reflection.KindString) }
	runRows(t, []wireRow{
		{name: "optional slots (P4)", build: func(graph *wireGraph) *reflection.RunType {
			return graph.tuple(slotSpec{child: graph.leaf(reflection.KindNumber)}, slotSpec{child: graph.date(), optional: true}, slotSpec{child: str(graph), optional: true})
		}, exact: "[number, (string | null)?, (string | null)?]",
			parse: "[number] | [number, string | null] | [number, string | null, string | null]"},
		{name: "rest slot (P5)", build: func(graph *wireGraph) *reflection.RunType {
			return graph.tuple(slotSpec{child: graph.leaf(reflection.KindNumber)}, slotSpec{child: str(graph), optional: true}, slotSpec{child: graph.date(), rest: true})
		}, exact: "[number, (string | null)?, ...string[]]", parse: "(number | string | null)[]"},
		{name: "one text rest", build: func(graph *wireGraph) *reflection.RunType {
			return graph.tuple(slotSpec{child: str(graph)}, slotSpec{child: str(graph), rest: true})
		}, exact: "[string, ...string[]]", parse: "string[]"},
		{name: "rest beside two object slots overlaps", build: func(graph *wireGraph) *reflection.RunType {
			a := graph.object(graph.prop("a", str(graph), false))
			b := graph.object(graph.prop("b", str(graph), false))
			return graph.tuple(slotSpec{child: a}, slotSpec{child: b, rest: true})
		}, exact: "[{a: string}, ...{b: string}[]]", parseWhy: NoWireOverlap, whyPath: "(root): {a: string} and {b: string}"},
		{name: "undefined slot", build: func(graph *wireGraph) *reflection.RunType {
			return graph.tuple(slotSpec{child: graph.leaf(reflection.KindUndefined)})
		}, exact: "[null]", parse: "="},
	})
}

func TestWireType_Iterables(t *testing.T) {
	runRows(t, []wireRow{
		{name: "Map", build: func(graph *wireGraph) *reflection.RunType {
			return graph.mapOf(graph.leaf(reflection.KindBigInt), graph.date())
		}, exact: "[string, string][]", parse: "="},
		{name: "Set", build: func(graph *wireGraph) *reflection.RunType {
			return graph.setOf(graph.union(graph.leaf(reflection.KindNumber), graph.leaf(reflection.KindString)))
		}, exact: "(number | string)[]", parse: "="},
		{name: "Map of an envelope", build: func(graph *wireGraph) *reflection.RunType {
			return graph.mapOf(graph.leaf(reflection.KindString), graph.union(graph.date(), graph.leaf(reflection.KindNumber)))
		}, exact: "[string, [0, string] | [1, number]][]", parse: "[string, [number, string | number]][]"},
	})
}

func TestWireType_Unions(t *testing.T) {
	str := func(graph *wireGraph) *reflection.RunType { return graph.leaf(reflection.KindString) }
	num := func(graph *wireGraph) *reflection.RunType { return graph.leaf(reflection.KindNumber) }
	runRows(t, []wireRow{
		{name: "raw (U2)", build: func(graph *wireGraph) *reflection.RunType {
			return graph.union(str(graph), num(graph), graph.leaf(reflection.KindNull))
		}, exact: "string | number | null", parse: "="},
		{name: "raw with an object member", build: func(graph *wireGraph) *reflection.RunType {
			return graph.union(str(graph), graph.object(graph.prop("a", str(graph), false)))
		}, exact: "string | {a: string}", parse: "="},
		{name: "enveloped, all or nothing (U3, U4)", build: func(graph *wireGraph) *reflection.RunType {
			return graph.union(graph.date(), num(graph), graph.array(str(graph)))
		}, exact: "[0, string] | [1, number] | [2, string[]]", parse: "[number, string | number | string[]]"},
		{name: "undefined member (U6)", build: func(graph *wireGraph) *reflection.RunType {
			return graph.union(graph.leaf(reflection.KindUndefined), str(graph))
		}, exact: "[0, null] | [1, string]", parse: "[number, null | string]"},
		{name: "boolean split", build: func(graph *wireGraph) *reflection.RunType {
			return graph.union(graph.literal(false), graph.literal(true), graph.date())
		}, exact: "[0, false] | [1, true] | [2, string]", parse: "[number, false | true | string]"},
		{name: "object arm and index gaps (U5)", build: func(graph *wireGraph) *reflection.RunType {
			wide := graph.object(graph.prop("a", str(graph), false), graph.prop("b", num(graph), false))
			narrow := graph.object(graph.prop("a", str(graph), false))
			return graph.union(wide, narrow, graph.date())
		}, exact: "[2, string] | [-1, {a: string; b?: number}]", parse: "[number, string | {a: string; b?: number}]"},
		{name: "sub wrap with a tag (U7)", build: func(graph *wireGraph) *reflection.RunType {
			c := graph.object(graph.prop("kind", graph.literal("c"), false), graph.prop("v", graph.date(), false))
			s := graph.object(graph.prop("kind", graph.literal("s"), false), graph.prop("v", graph.leaf(reflection.KindBigInt), false))
			return graph.union(str(graph), c, s)
		}, exact: "[0, string] | [-1, {kind: 'c' | 's'; v: [0, string] | [1, string]}]",
			parse: "[number, string | {kind: 'c' | 's'; v: [number, string]}]"},
		{name: "sub wrap without a tag is optional (F5)", build: func(graph *wireGraph) *reflection.RunType {
			a := graph.object(graph.prop("v", graph.date(), false))
			b := graph.object(graph.prop("v", num(graph), false), graph.prop("b", num(graph), false))
			return graph.union(a, b)
		}, exact: "[-1, {b?: number; v?: [0, string] | [1, number]}]", parse: "[number, {b?: number; v?: [number, string | number]}]"},
		{name: "stripped candidate is optional", build: func(graph *wireGraph) *reflection.RunType {
			a := graph.object(graph.prop("f", graph.date(), false))
			b := graph.object(graph.prop("f", graph.leaf(reflection.KindFunction), false))
			return graph.union(a, b)
		}, exact: "[-1, {f?: string}]", parse: "[number, {f?: string}]"},
		{name: "named class member forces the envelope", build: func(graph *wireGraph) *reflection.RunType {
			class := graph.add(&reflection.RunType{ID: "acct", TypeName: "Account", Kind: reflection.KindClass, Children: []*reflection.RunType{graph.prop("a", str(graph), false)}})
			return graph.union(class, str(graph))
		}, exact: "[0, W_acct] | [1, string]", parse: "[number, WP_acct | string]"},
		{name: "index signature member is atomic", build: func(graph *wireGraph) *reflection.RunType {
			record := graph.object(graph.indexSig(str(graph), graph.date()))
			return graph.union(record, num(graph))
		}, exact: "[0, {[key: string]: string}] | [1, number]", parse: "[number, {[key: string]: string} | number]"},
		// A raw union prints its members; the merged clone writes exactly one member's keys for a valid value.
		{name: "nested object union rides raw (F4)", build: func(graph *wireGraph) *reflection.RunType {
			inner := graph.union(graph.object(graph.prop("a", str(graph), false)), graph.object(graph.prop("b", num(graph), false)))
			return graph.union(graph.object(graph.prop("x", inner, false)), str(graph))
		}, exact: "[1, string] | [-1, {x: {a: string} | {b: number}}]", parse: "[number, string | {x: {a: string} | {b: number}}]"},
		{name: "two array arms merge", build: func(graph *wireGraph) *reflection.RunType {
			return graph.union(graph.array(str(graph)), graph.array(num(graph)), graph.date())
		}, exact: "[0, string[]] | [1, number[]] | [2, string]", parse: "[number, (string | number)[] | string]"},
		{name: "Map beside Set", build: func(graph *wireGraph) *reflection.RunType {
			return graph.union(graph.mapOf(str(graph), graph.date()), graph.setOf(str(graph)), num(graph))
		}, exact: "[0, [string, string][]] | [1, string[]] | [2, number]", parse: "[number, ([string, string] | string)[] | number]"},
		{name: "same wire text dropped", build: func(graph *wireGraph) *reflection.RunType {
			return graph.union(graph.date(), graph.class(reflection.SubKindUrl), str(graph))
		}, exact: "[0, string] | [1, string] | [2, string]", parse: "[number, string]"},
		{name: "class beside object literal overlaps", build: func(graph *wireGraph) *reflection.RunType {
			class := graph.add(&reflection.RunType{ID: "uc", TypeName: "UserClass", Kind: reflection.KindClass,
				Children: []*reflection.RunType{graph.prop("a", str(graph), false), graph.prop("b", num(graph), false)}})
			return graph.union(class, graph.object(graph.prop("a", str(graph), false)), graph.date())
		}, exact: "[0, W_uc] | [2, string] | [-1, {a: string}]", parseWhy: NoWireOverlap, whyPath: "(root): WP_uc and {a: string}"},
		{name: "written unknown member", build: func(graph *wireGraph) *reflection.RunType {
			return graph.union(graph.date(), graph.leaf(reflection.KindUnknown))
		}, exact: "[0, string] | [1, unknown]", parse: "[number, unknown]", writtenAny: true},
		{name: "an untyped member stays where it is written", build: func(graph *wireGraph) *reflection.RunType {
			return graph.array(graph.union(graph.date(), graph.object(graph.prop("m", graph.leaf(reflection.KindAny), false))))
		}, exact: "([0, string] | [-1, {m: unknown}])[]", parse: "[number, string | {m: unknown}][]", writtenAny: true},
		{name: "two plain JSON object shapes read back as written", build: func(graph *wireGraph) *reflection.RunType {
			keyed := graph.object(graph.prop("id", num(graph), false), graph.indexSig(str(graph), num(graph)))
			return graph.union(keyed, graph.object(graph.indexSig(str(graph), num(graph))))
		}, exact: "{id: number; [key: string]: number} | {[key: string]: number}", parse: "="},
		{name: "the reason travels up", build: func(graph *wireGraph) *reflection.RunType {
			a := graph.object(graph.prop("a", str(graph), false))
			b := graph.object(graph.prop("b", str(graph), false))
			slots := graph.tuple(slotSpec{child: a}, slotSpec{child: b, rest: true})
			return graph.array(graph.union(graph.date(), graph.object(graph.prop("m", slots, false))))
		}, exact: "([0, string] | [-1, {m: [{a: string}, ...{b: string}[]]}])[]", parseWhy: NoWireOverlap, whyPath: "[]|-1.m: {a: string} and {b: string}"},
	})
}

// TestWireType_StaticObjectForms: a static build sends envelopes as `{i, v}` with a string index and route params as an
// object keyed by position, the shapes scriptc's fast JSON parser takes. Other builds keep the tuples.
func TestWireType_StaticObjectForms(t *testing.T) {
	str := func(graph *wireGraph) *reflection.RunType { return graph.leaf(reflection.KindString) }
	num := func(graph *wireGraph) *reflection.RunType { return graph.leaf(reflection.KindNumber) }
	runRows(t, []wireRow{
		{name: "Map entries as objects", static: true, build: func(graph *wireGraph) *reflection.RunType {
			return graph.mapOf(graph.leaf(reflection.KindBigInt), graph.date())
		}, exact: "{k: string; v: string}[]", parse: "="},
		{name: "Map beside Set", static: true, build: func(graph *wireGraph) *reflection.RunType {
			return graph.union(graph.mapOf(str(graph), graph.date()), graph.setOf(str(graph)), num(graph))
		}, exact: "{i: '0'; v: {k: string; v: string}[]} | {i: '1'; v: string[]} | {i: '2'; v: number}",
			parse: "{i: '0'; v: {k: string; v: string}[]} | {i: '1'; v: string[]} | {i: '2'; v: number}"},
		{name: "two Maps' entries merge into one", static: true, build: func(graph *wireGraph) *reflection.RunType {
			return graph.tuple(slotSpec{child: graph.mapOf(str(graph), num(graph))}, slotSpec{child: graph.mapOf(str(graph), graph.leaf(reflection.KindBoolean)), rest: true})
		}, exact: "[{k: string; v: number}[], ...{k: string; v: boolean}[][]]", parse: "{k: string; v: number | boolean}[][]"},
		{name: "envelope per index", static: true, build: func(graph *wireGraph) *reflection.RunType {
			return graph.union(graph.date(), num(graph), graph.array(str(graph)))
		}, exact: "{i: '0'; v: string} | {i: '1'; v: number} | {i: '2'; v: string[]}", parse: "="},
		{name: "object arm under -1", static: true, build: func(graph *wireGraph) *reflection.RunType {
			wide := graph.object(graph.prop("a", str(graph), false), graph.prop("b", num(graph), false))
			narrow := graph.object(graph.prop("a", str(graph), false))
			return graph.union(wide, narrow, graph.date())
		}, exact: "{i: '2'; v: string} | {i: '-1'; v: {a: string; b?: number}}", parse: "="},
		{name: "envelopes in one merged payload merge into one", static: true, build: func(graph *wireGraph) *reflection.RunType {
			return graph.tuple(slotSpec{child: graph.union(graph.date(), num(graph)), rest: true})
		}, exact: "[...({i: '0'; v: string} | {i: '1'; v: number})[]]", parse: "{i: string; v: string | number}[]"},
		{name: "params: optional key, rest array", static: true, params: true, build: func(graph *wireGraph) *reflection.RunType {
			return graph.tuple(slotSpec{child: str(graph)}, slotSpec{child: graph.date(), optional: true}, slotSpec{child: num(graph), rest: true})
		}, exact: "{'0': string; '1'?: string; '2'?: number[]}", parse: "="},
		{name: "params: none", static: true, params: true, build: func(graph *wireGraph) *reflection.RunType {
			return graph.tuple()
		}, exact: "{[key: string]: never}", parse: "="},
		{name: "params: an envelope inside", static: true, params: true, build: func(graph *wireGraph) *reflection.RunType {
			return graph.tuple(slotSpec{child: graph.union(graph.date(), num(graph))})
		}, exact: "{'0': {i: '0'; v: string} | {i: '1'; v: number}}", parse: "="},
		{name: "a tuple that is not params keeps its tuple", static: true, build: func(graph *wireGraph) *reflection.RunType {
			return graph.tuple(slotSpec{child: str(graph)}, slotSpec{child: num(graph)})
		}, exact: "[string, number]", parse: "="},
	})
}

// TestWireType_UnionOrderIsTheLayouts pins U1: indexes come from the surviving member list, a stripped member gone.
func TestWireType_UnionOrderIsTheLayouts(t *testing.T) {
	runRows(t, []wireRow{{name: "stripped member", build: func(graph *wireGraph) *reflection.RunType {
		return graph.union(graph.leaf(reflection.KindSymbol), graph.date(), graph.leaf(reflection.KindBigInt))
	}, exact: "[0, string] | [1, string]", parse: "[number, string]"}})
}

func TestWireType_Recursive(t *testing.T) {
	graph := &wireGraph{}
	tree := graph.named(graph.add(&reflection.RunType{ID: "tree", Kind: reflection.KindObjectLiteral}), "Tree")
	kids := graph.named(graph.array(tree), "Kids")
	graph.node(tree).Children = []*reflection.RunType{graph.prop("value", graph.date(), false), graph.prop("kids", kids, false)}
	printer := graph.printer()
	for _, form := range []WireForm{WireExact, WireParse} {
		text, refs, why, ok := printer.Text(tree, form)
		want := "{kids: " + wireRef(kids.ID, form) + "; value: string}"
		if !ok || text != want {
			t.Errorf("form %d: got %q (%+v), want %q", form, text, why, want)
		}
		if len(refs) != 1 || refs[0] != kids.ID {
			t.Errorf("form %d: refs %v, want [%s]", form, refs, kids.ID)
		}
		kidsText, kidsRefs, _, _ := printer.Text(kids, form)
		if kidsText != wireRef("tree", form)+"[]" || len(kidsRefs) != 1 || kidsRefs[0] != "tree" {
			t.Errorf("form %d: kids %q refs %v", form, kidsText, kidsRefs)
		}
	}
}

// TestWireType_RecursiveFailureIsNotCached: a node leaning on a failing ancestor is reprinted, never naming a missing `WP_`.
func TestWireType_RecursiveFailureIsNotCached(t *testing.T) {
	graph := &wireGraph{}
	node := graph.named(graph.add(&reflection.RunType{ID: "node", Kind: reflection.KindObjectLiteral}), "Node")
	next := graph.named(graph.object(graph.prop("back", node, false)), "Next")
	graph.node(node).Children = []*reflection.RunType{graph.prop("next", next, false), graph.prop("price",
		graph.named(graph.add(&reflection.RunType{Kind: reflection.KindObjectLiteral, Overrides: map[string]string{"jsonDecoder": "cfn"}}), "Money"), false)}
	printer := graph.printer()
	if _, _, why, ok := printer.Text(node, WireParse); ok || why.Reason != NoWireOverride {
		t.Fatalf("node: want NoWireOverride, got ok=%v why=%+v", ok, why)
	}
	if text, _, why, ok := printer.Text(next, WireParse); ok {
		t.Fatalf("next names WP_node, which does not exist: got %q (%+v)", text, why)
	}
}

func TestWireType_Override(t *testing.T) {
	graph := &wireGraph{}
	overridden := graph.named(graph.add(&reflection.RunType{Kind: reflection.KindObjectLiteral, Overrides: map[string]string{"jsonDecoder": "cfn"}}), "Money")
	parent := graph.object(graph.prop("price", overridden, false))
	printer := graph.printer()
	for _, root := range []*reflection.RunType{overridden, parent} {
		for _, form := range []WireForm{WireExact, WireParse} {
			if _, _, why, ok := printer.Text(root, form); ok || why.Reason != NoWireOverride {
				t.Errorf("%s form %d: want NoWireOverride, got ok=%v why=%+v", root.ID, form, ok, why)
			}
		}
	}
}

func TestWireType_NoDiagnostics(t *testing.T) {
	graph := &wireGraph{}
	root := graph.union(graph.object(graph.prop("f", graph.leaf(reflection.KindFunction), false), graph.prop("a", graph.date(), false)),
		graph.leaf(reflection.KindSymbol), graph.leaf(reflection.KindNumber))
	printer := graph.printer()
	if _, _, why, ok := printer.Text(root, WireExact); !ok {
		t.Fatalf("no text: %+v", why)
	}
	if printer.ctx.walker.DiagSink != nil || len(printer.ctx.walker.diagSeen) != 0 {
		t.Errorf("printing recorded a diagnostic: %v", printer.ctx.walker.diagSeen)
	}
}

// TestWireType_NeverUnknownFallback: `any` never prints; `unknown` only where the source wrote an untyped member.
func TestWireType_NeverUnknownFallback(t *testing.T) {
	graph := &wireGraph{}
	for kind, row := range kindRows {
		if row.build == nil {
			row.build = func(graph *wireGraph) *reflection.RunType { return graph.leaf(kind) }
		}
		root := row.build(graph)
		exact, parse, _, _ := graph.both(root, false, false)
		if regexp.MustCompile(`\bany\b`).MatchString(exact + " " + parse) {
			t.Errorf("kind %d prints `any`: %q / %q", kind, exact, parse)
		}
		if strings.Contains(parse, "unknown") && !row.writtenAny {
			t.Errorf("kind %d: parse form holds unknown: %q", kind, parse)
		}
		if strings.Contains(exact, "unknown") && kind != reflection.KindAny && kind != reflection.KindUnknown {
			t.Errorf("kind %d: exact form holds unknown it never wrote: %q", kind, exact)
		}
	}
}

// indexPattern finds the `[N,` envelope indexes in a printed text or in emitted encoder code.
var indexPattern = regexp.MustCompile(`\[(-?\d+),`)

func envelopeIndexes(text string) []string {
	seen := map[string]bool{}
	var out []string
	for _, match := range indexPattern.FindAllStringSubmatch(text, -1) {
		if !seen[match[1]] {
			seen[match[1]] = true
			out = append(out, match[1])
		}
	}
	sort.Strings(out)
	return out
}

// TestWireType_IndexesMatchEncoder is the drift guard: printed envelope indexes equal the clone encoder's emitted ones.
func TestWireType_IndexesMatchEncoder(t *testing.T) {
	fixtures := map[string]func(graph *wireGraph) *reflection.RunType{
		"atomic": func(graph *wireGraph) *reflection.RunType {
			return graph.union(graph.date(), graph.leaf(reflection.KindNumber), graph.array(graph.leaf(reflection.KindString)))
		},
		"object arm with gaps": func(graph *wireGraph) *reflection.RunType {
			wide := graph.object(graph.prop("a", graph.leaf(reflection.KindString), false), graph.prop("b", graph.leaf(reflection.KindNumber), false))
			return graph.union(wide, graph.object(graph.prop("a", graph.leaf(reflection.KindString), false)), graph.date(), graph.leaf(reflection.KindBigInt))
		},
		"stripped member": func(graph *wireGraph) *reflection.RunType {
			return graph.union(graph.leaf(reflection.KindSymbol), graph.date(), graph.leaf(reflection.KindUndefined), graph.leaf(reflection.KindString))
		},
		"sub wrap": func(graph *wireGraph) *reflection.RunType {
			c := graph.object(graph.prop("kind", graph.literal("c"), false), graph.prop("v", graph.date(), false))
			s := graph.object(graph.prop("kind", graph.literal("s"), false), graph.prop("v", graph.leaf(reflection.KindBigInt), false))
			return graph.union(c, s, graph.leaf(reflection.KindNumber))
		},
	}
	for name, build := range fixtures {
		graph := &wireGraph{}
		root := build(graph)
		node := graph.node(root)
		walker := NewWalker(node, "wire_test", PrepareForJsonCloneEmitter{})
		walker.RefTable = graph.refTable()
		walker.inlineCtx.InlineAllInternal = true
		code, _, unsupported := walker.Compile()
		if unsupported {
			t.Fatalf("%s: the encoder does not compile", name)
		}
		for _, key := range walker.ContextItems.keys {
			code += "\n" + walker.ContextItems.values[key]
		}
		text, _, why, ok := graph.printer().Text(root, WireExact)
		if !ok {
			t.Fatalf("%s: no wire text: %+v", name, why)
		}
		if got, want := envelopeIndexes(text), envelopeIndexes(code); strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s: printed indexes %v, encoder writes %v\n text: %s\n code: %s", name, got, want, text, code)
		}
	}
}

func TestWireType_Payload(t *testing.T) {
	graph := &wireGraph{}
	union := graph.union(graph.array(graph.leaf(reflection.KindString)), graph.array(graph.leaf(reflection.KindNumber)), graph.date(),
		graph.object(graph.prop("a", graph.date(), false)))
	arms, merged, ok := graph.printer().Payload(union)
	if !ok {
		t.Fatal("no payload")
	}
	want := []PayloadArm{
		{Index: 0, Text: "string[]", Class: PayloadArray, Merged: true},
		{Index: 1, Text: "number[]", Class: PayloadArray, Merged: true},
		{Index: 2, Text: "string", Class: PayloadPrimitive},
		{Index: -1, Text: "{a: string}", Class: PayloadObject},
	}
	if fmt.Sprint(arms) != fmt.Sprint(want) {
		t.Errorf("arms\n got %+v\nwant %+v", arms, want)
	}
	if merged != "(string | number)[] | string | {a: string}" {
		t.Errorf("merged %q", merged)
	}
	if _, _, ok := graph.printer().Payload(graph.union(graph.leaf(reflection.KindString), graph.leaf(reflection.KindNumber))); ok {
		t.Error("a raw union has no payload")
	}
}

func TestWireType_KeyPayload(t *testing.T) {
	graph := &wireGraph{}
	circle := graph.object(graph.prop("kind", graph.literal("c"), false), graph.prop("v", graph.date(), false))
	square := graph.object(graph.prop("kind", graph.literal("s"), false), graph.prop("v", graph.leaf(reflection.KindBigInt), false))
	union := graph.union(circle, square)
	arms, merged, ok := graph.printer().KeyPayload(union, "v")
	if !ok || merged != "string" || len(arms) != 2 || arms[1].Index != 1 {
		t.Errorf("got %+v %q %v", arms, merged, ok)
	}
}

func TestWireSeed(t *testing.T) {
	for _, tag := range []string{"pj", "pjs", "rj", "rjs", "jeCL", "jeMU", "jdCL", "jdMU"} {
		if !wireSeedTags[tag] {
			t.Errorf("%s is on the clone / mutate wire", tag)
		}
		if _, ok := signatureFor(tag); !ok {
			t.Errorf("%s is not a family tag", tag)
		}
	}
	for _, tag := range []string{"jeCO", "jdCO", "cj", "cjr", "val"} {
		if wireSeedTags[tag] {
			t.Errorf("%s is not on the clone / mutate wire", tag)
		}
	}
}

// TestBigintWire_StringOnly: every JSON decoder converts a bigint only from its digit string, never from a number.
func TestBigintWire_StringOnly(t *testing.T) {
	graph := &wireGraph{}
	root := graph.object(graph.prop("big", graph.leaf(reflection.KindBigInt), false), graph.prop("lit", graph.literal("5n", "bigint"), false),
		graph.prop("keys", graph.mapOf(graph.leaf(reflection.KindBigInt), graph.leaf(reflection.KindString)), false))
	for name, emitter := range map[string]Emitter{"restore": RestoreFromJsonEmitter{}, "restore clone": RestoreFromJsonCloneEmitter{}, "compact restore": CompactFromJsonEmitter{}} {
		walker := NewWalker(graph.node(root), "bigint_test", emitter)
		walker.RefTable = graph.refTable()
		walker.inlineCtx.InlineAllInternal = true
		code, _, unsupported := walker.Compile()
		if unsupported {
			t.Fatalf("%s: does not compile", name)
		}
		if !strings.Contains(code, "BigInt(") {
			t.Fatalf("%s: no bigint conversion in\n%s", name, code)
		}
		if strings.Contains(code, "Number.isInteger") {
			t.Errorf("%s: converts a JSON number to a bigint:\n%s", name, code)
		}
	}
}
