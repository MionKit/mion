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

func (g *wireGraph) add(node *reflection.RunType) *reflection.RunType {
	if node.ID == "" {
		node.ID = fmt.Sprintf("n%d", len(g.nodes))
	}
	g.nodes = append(g.nodes, node)
	return makeRef(node.ID)
}

func (g *wireGraph) leaf(kind reflection.ReflectionKind) *reflection.RunType {
	return g.add(&reflection.RunType{Kind: kind})
}

func (g *wireGraph) literal(value any, flags ...string) *reflection.RunType {
	return g.add(&reflection.RunType{Kind: reflection.KindLiteral, Literal: value, Flags: flags})
}

func (g *wireGraph) prop(name string, child *reflection.RunType, optional bool) *reflection.RunType {
	return g.add(&reflection.RunType{Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true, Optional: optional, Child: child})
}

func (g *wireGraph) object(props ...*reflection.RunType) *reflection.RunType {
	return g.add(&reflection.RunType{Kind: reflection.KindObjectLiteral, Children: props})
}

func (g *wireGraph) named(ref *reflection.RunType, name string) *reflection.RunType {
	g.node(ref).TypeName = name
	return ref
}

func (g *wireGraph) union(members ...*reflection.RunType) *reflection.RunType {
	return g.add(&reflection.RunType{Kind: reflection.KindUnion, Children: members, SafeUnionChildren: members})
}

func (g *wireGraph) array(item *reflection.RunType) *reflection.RunType {
	return g.add(&reflection.RunType{Kind: reflection.KindArray, Child: item})
}

type slotSpec struct {
	child    *reflection.RunType
	optional bool
	rest     bool
}

func (g *wireGraph) tuple(slots ...slotSpec) *reflection.RunType {
	members := make([]*reflection.RunType, len(slots))
	for i, slot := range slots {
		position := i
		member := &reflection.RunType{Kind: reflection.KindTupleMember, Child: slot.child, Optional: slot.optional, Position: &position}
		if slot.rest {
			member.Flags = []string{"rest"}
		}
		members[i] = g.add(member)
	}
	return g.add(&reflection.RunType{Kind: reflection.KindTuple, Children: members})
}

func (g *wireGraph) class(subKind reflection.ReflectionSubKind, props ...*reflection.RunType) *reflection.RunType {
	return g.add(&reflection.RunType{Kind: reflection.KindClass, SubKind: subKind, Children: props})
}

func (g *wireGraph) mapOf(key, value *reflection.RunType) *reflection.RunType {
	keyWrapper := g.add(&reflection.RunType{Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Child: key})
	valueWrapper := g.add(&reflection.RunType{Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Child: value})
	return g.add(&reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindMap, Arguments: []*reflection.RunType{keyWrapper, valueWrapper}})
}

func (g *wireGraph) setOf(item *reflection.RunType) *reflection.RunType {
	wrapper := g.add(&reflection.RunType{Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Child: item})
	return g.add(&reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindSet, Arguments: []*reflection.RunType{wrapper}})
}

func (g *wireGraph) indexSig(key, value *reflection.RunType) *reflection.RunType {
	return g.add(&reflection.RunType{Kind: reflection.KindIndexSignature, Index: key, Child: value})
}

func (g *wireGraph) date() *reflection.RunType {
	return g.class(reflection.SubKindDate)
}

func (g *wireGraph) node(ref *reflection.RunType) *reflection.RunType {
	for _, node := range g.nodes {
		if node.ID == ref.ID {
			return node
		}
	}
	return nil
}

func (g *wireGraph) refTable() map[string]*reflection.RunType {
	table := make(map[string]*reflection.RunType, len(g.nodes))
	for _, node := range g.nodes {
		table[node.ID] = node
	}
	return table
}

func (g *wireGraph) printer() *WirePrinter {
	return NewWirePrinter(g.refTable(), NewFactsTable(), func(node *reflection.RunType) bool { return node.TypeName != "" })
}

// both prints root in both forms: "" for a form with no text, plus that form's reason.
func (g *wireGraph) both(root *reflection.RunType) (exact, parse string, exactWhy, parseWhy *NoWire) {
	printer := g.printer()
	exact, _, exactWhy, _ = printer.Text(root, WireExact)
	parse, _, parseWhy, _ = printer.Text(root, WireParse)
	return exact, parse, exactWhy, parseWhy
}

// wireRow is one expected answer: a text per form, or a reason.
type wireRow struct {
	name       string
	build      func(g *wireGraph) *reflection.RunType
	exact      string
	exactWhy   NoWireReason
	parse      string // "=" means the exact text
	parseWhy   NoWireReason
	writtenAny bool // the source type writes `any` / `unknown` somewhere
}

func (row wireRow) check(t *testing.T) {
	t.Helper()
	g := &wireGraph{}
	root := row.build(g)
	exact, parse, exactWhy, parseWhy := g.both(root)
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
	if strings.Contains(" "+exact+" ", "any") && regexp.MustCompile(`\bany\b`).MatchString(exact+parse) {
		t.Errorf("%s: a printed text holds `any`: %q / %q", row.name, exact, parse)
	}
	if regexp.MustCompile(`\bunknown\b`).MatchString(parse) {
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
	reflection.KindAny:     {exact: "unknown", parseWhy: NoWireUntyped, writtenAny: true},
	reflection.KindUnknown: {exact: "unknown", parseWhy: NoWireUntyped, writtenAny: true},
	// A root `undefined` or `void` is the encoder's root wrap; as a member or item it is `null`.
	reflection.KindVoid:      {exact: "[null]", parse: "="},
	reflection.KindObject:    {exact: "object", parseWhy: NoWireUntyped},
	reflection.KindString:    {exact: "string", parse: "="},
	reflection.KindNumber:    {exact: "number", parse: "="},
	reflection.KindBoolean:   {exact: "boolean", parse: "="},
	reflection.KindSymbol:    {exactWhy: NoWireNotData},
	reflection.KindBigInt:    {exact: "string", parse: "="},
	reflection.KindNull:      {exact: "null", parse: "="},
	reflection.KindUndefined: {exact: "[null]", parse: "="},
	reflection.KindRegexp:    {exactWhy: NoWireNotData},
	reflection.KindLiteral: {
		build: func(g *wireGraph) *reflection.RunType { return g.literal("a") },
		exact: "'a'", parse: "=",
	},
	reflection.KindTemplateLiteral: {
		build: func(g *wireGraph) *reflection.RunType {
			return g.add(&reflection.RunType{Kind: reflection.KindTemplateLiteral, Literal: templateLiteral([]any{"id_", "-", ""},
				map[string]any{"kind": float64(reflection.KindNumber)}, map[string]any{"kind": float64(reflection.KindAny)})})
		},
		exact: "`id_${number}-${string}`", parse: "=",
	},
	reflection.KindProperty: {
		build: func(g *wireGraph) *reflection.RunType {
			return g.add(&reflection.RunType{Kind: reflection.KindProperty, Name: "a", Child: g.date()})
		},
		exact: "string", parse: "=",
	},
	reflection.KindMethod:    {exactWhy: NoWireNotData},
	reflection.KindFunction:  {exactWhy: NoWireNotData},
	reflection.KindParameter: {exactWhy: NoWireNotData},
	reflection.KindPromise:   {exactWhy: NoWireNotData},
	reflection.KindClass: {
		build: func(g *wireGraph) *reflection.RunType { return g.date() },
		exact: "string", parse: "=",
	},
	reflection.KindTypeParameter: {exactWhy: NoWireNotData},
	reflection.KindEnum: {
		build: func(g *wireGraph) *reflection.RunType {
			return g.add(&reflection.RunType{Kind: reflection.KindEnum, EnumVal: map[string]any{"B": float64(1), "A": float64(0)}})
		},
		exact: "0 | 1", parse: "=",
	},
	reflection.KindUnion: {
		build: func(g *wireGraph) *reflection.RunType { return g.union(g.date(), g.leaf(reflection.KindNumber)) },
		exact: "[0, string] | [1, number]", parse: "[number, string | number]",
	},
	reflection.KindIntersection: {exactWhy: NoWireNotData},
	reflection.KindArray: {
		build: func(g *wireGraph) *reflection.RunType { return g.array(g.leaf(reflection.KindBigInt)) },
		exact: "string[]", parse: "=",
	},
	reflection.KindTuple: {
		build: func(g *wireGraph) *reflection.RunType {
			return g.tuple(slotSpec{child: g.leaf(reflection.KindString)}, slotSpec{child: g.date()})
		},
		exact: "[string, string]", parse: "=",
	},
	reflection.KindTupleMember: {
		build: func(g *wireGraph) *reflection.RunType {
			return g.add(&reflection.RunType{Kind: reflection.KindTupleMember, Child: g.leaf(reflection.KindBigInt)})
		},
		exact: "string", parse: "=",
	},
	reflection.KindEnumMember: {exactWhy: NoWireNotData},
	reflection.KindRest:       {exactWhy: NoWireNotData},
	reflection.KindObjectLiteral: {
		build: func(g *wireGraph) *reflection.RunType {
			return g.object(g.prop("b", g.leaf(reflection.KindNumber), true), g.prop("a", g.date(), false))
		},
		exact: "{a: string; b?: number}", parse: "=",
	},
	reflection.KindIndexSignature: {
		build: func(g *wireGraph) *reflection.RunType {
			return g.indexSig(g.leaf(reflection.KindString), g.date())
		},
		exact: "{[key: string]: string}", parse: "=",
	},
	reflection.KindPropertySignature: {
		build: func(g *wireGraph) *reflection.RunType { return g.prop("a", g.leaf(reflection.KindBigInt), false) },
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
			row.build = func(g *wireGraph) *reflection.RunType { return g.leaf(kind) }
		}
		row.name = fmt.Sprintf("kind %d", kind)
		row.check(t)
	}
}

// TestWireType_ParseFormEveryKindHasARow pins that every kind row says what its parse form is: a text, the exact
// text, or a reason.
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
		{name: "bigint literal", build: func(g *wireGraph) *reflection.RunType { return g.literal("12n", "bigint") }, exact: "'12'", parse: "="},
		{name: "number literal", build: func(g *wireGraph) *reflection.RunType { return g.literal(float64(-3)) }, exact: "-3", parse: "="},
		{name: "true", build: func(g *wireGraph) *reflection.RunType { return g.literal(true) }, exact: "true", parse: "="},
		{name: "symbol literal", build: func(g *wireGraph) *reflection.RunType { return g.literal("s", "symbol") }, exactWhy: NoWireNotData},
		{name: "URL", build: func(g *wireGraph) *reflection.RunType { return g.class(reflection.SubKindUrl) }, exact: "string", parse: "="},
		{name: "Temporal", build: func(g *wireGraph) *reflection.RunType { return g.class(reflection.SubKindTemporalInstant) }, exact: "string", parse: "="},
		{name: "non serializable class", build: func(g *wireGraph) *reflection.RunType { return g.class(reflection.SubKindNonSerializable) }, exactWhy: NoWireNotData},
		{name: "string enum", build: func(g *wireGraph) *reflection.RunType {
			return g.add(&reflection.RunType{Kind: reflection.KindEnum, EnumVal: map[string]any{"Red": "r", "Blue": "b", "Also": "r"}})
		}, exact: "'r' | 'b'", parse: "="},
		{name: "json override", build: func(g *wireGraph) *reflection.RunType {
			return g.add(&reflection.RunType{Kind: reflection.KindString, Overrides: map[string]string{"jsonEncoder": "cfn"}})
		}, exactWhy: NoWireOverride},
	})
}

func TestWireType_Objects(t *testing.T) {
	runRows(t, []wireRow{
		{name: "dropped members", build: func(g *wireGraph) *reflection.RunType {
			fn := g.leaf(reflection.KindFunction)
			method := g.add(&reflection.RunType{Kind: reflection.KindMethodSignature, Name: "m"})
			static := g.add(&reflection.RunType{Kind: reflection.KindProperty, Name: "s", IsStatic: true, Child: g.leaf(reflection.KindString)})
			return g.object(g.prop("f", fn, false), method, static, g.prop("__proto__", g.leaf(reflection.KindString), false),
				g.prop("sym", g.leaf(reflection.KindSymbol), false), g.prop("keep", g.leaf(reflection.KindNumber), false))
		}, exact: "{keep: number}", parse: "="},
		{name: "required undefined and void are left out", build: func(g *wireGraph) *reflection.RunType {
			return g.object(g.prop("u", g.leaf(reflection.KindUndefined), false), g.prop("v", g.leaf(reflection.KindVoid), false))
		}, exact: "{u?: null; v?: null}", parse: "="},
		{name: "guarded member is optional", build: func(g *wireGraph) *reflection.RunType {
			guarded := g.add(&reflection.RunType{Kind: reflection.KindProperty, Name: "constructor", IsSafeName: true, Child: g.leaf(reflection.KindString)})
			return g.object(guarded)
		}, exact: "{constructor?: string}", parse: "="},
		{name: "unsafe name is quoted", build: func(g *wireGraph) *reflection.RunType {
			return g.object(g.add(&reflection.RunType{Kind: reflection.KindPropertySignature, Name: "a-b", Child: g.leaf(reflection.KindString)}))
		}, exact: "{'a-b': string}", parse: "="},
		{name: "index signature beside named keys", build: func(g *wireGraph) *reflection.RunType {
			return g.object(g.prop("fixed", g.leaf(reflection.KindNumber), false), g.indexSig(g.leaf(reflection.KindString), g.date()))
		}, exact: "{fixed: number; [key: string]: string | number}", parse: "="},
		{name: "symbol keyed and function valued signatures dropped", build: func(g *wireGraph) *reflection.RunType {
			return g.object(g.indexSig(g.leaf(reflection.KindSymbol), g.leaf(reflection.KindString)),
				g.indexSig(g.leaf(reflection.KindString), g.leaf(reflection.KindFunction)), g.prop("a", g.leaf(reflection.KindString), false))
		}, exact: "{a: string}", parse: "="},
		{name: "user class prints its data members", build: func(g *wireGraph) *reflection.RunType {
			return g.class(reflection.SubKindNone, g.prop("at", g.date(), false), g.add(&reflection.RunType{Kind: reflection.KindMethod, Name: "run"}))
		}, exact: "{at: string}", parse: "="},
		{name: "empty object is untyped in parse form", build: func(g *wireGraph) *reflection.RunType { return g.object() }, exact: "{}", parseWhy: NoWireUntyped},
		{name: "written unknown member", build: func(g *wireGraph) *reflection.RunType {
			return g.object(g.prop("meta", g.leaf(reflection.KindUnknown), false))
		}, exact: "{meta: unknown}", parseWhy: NoWireUntyped, writtenAny: true},
		{name: "a non data value in an array has no wire", build: func(g *wireGraph) *reflection.RunType {
			return g.object(g.prop("steps", g.array(g.leaf(reflection.KindFunction)), false))
		}, exactWhy: NoWireNotData},
		{name: "callable interface", build: func(g *wireGraph) *reflection.RunType {
			return g.object(g.add(&reflection.RunType{Kind: reflection.KindCallSignature}))
		}, exactWhy: NoWireNotData},
	})
}

func TestWireType_Tuples(t *testing.T) {
	str := func(g *wireGraph) *reflection.RunType { return g.leaf(reflection.KindString) }
	runRows(t, []wireRow{
		{name: "optional slots (P4)", build: func(g *wireGraph) *reflection.RunType {
			return g.tuple(slotSpec{child: g.leaf(reflection.KindNumber)}, slotSpec{child: g.date(), optional: true}, slotSpec{child: str(g), optional: true})
		}, exact: "[number, (string | null)?, (string | null)?]",
			parse: "[number] | [number, string | null] | [number, string | null, string | null]"},
		{name: "rest slot (P5)", build: func(g *wireGraph) *reflection.RunType {
			return g.tuple(slotSpec{child: g.leaf(reflection.KindNumber)}, slotSpec{child: str(g), optional: true}, slotSpec{child: g.date(), rest: true})
		}, exact: "[number, (string | null)?, ...string[]]", parse: "(number | string | null)[]"},
		{name: "one text rest", build: func(g *wireGraph) *reflection.RunType {
			return g.tuple(slotSpec{child: str(g)}, slotSpec{child: str(g), rest: true})
		}, exact: "[string, ...string[]]", parse: "string[]"},
		{name: "rest beside two object slots overlaps", build: func(g *wireGraph) *reflection.RunType {
			a := g.object(g.prop("a", str(g), false))
			b := g.object(g.prop("b", str(g), false))
			return g.tuple(slotSpec{child: a}, slotSpec{child: b, rest: true})
		}, exact: "[{a: string}, ...{b: string}[]]", parseWhy: NoWireOverlap},
		{name: "undefined slot", build: func(g *wireGraph) *reflection.RunType {
			return g.tuple(slotSpec{child: g.leaf(reflection.KindUndefined)})
		}, exact: "[null]", parse: "="},
	})
}

func TestWireType_Iterables(t *testing.T) {
	runRows(t, []wireRow{
		{name: "Map", build: func(g *wireGraph) *reflection.RunType { return g.mapOf(g.leaf(reflection.KindBigInt), g.date()) }, exact: "[string, string][]", parse: "="},
		{name: "Set", build: func(g *wireGraph) *reflection.RunType {
			return g.setOf(g.union(g.leaf(reflection.KindNumber), g.leaf(reflection.KindString)))
		}, exact: "(number | string)[]", parse: "="},
		{name: "Map of an envelope", build: func(g *wireGraph) *reflection.RunType {
			return g.mapOf(g.leaf(reflection.KindString), g.union(g.date(), g.leaf(reflection.KindNumber)))
		}, exact: "[string, [0, string] | [1, number]][]", parse: "[string, [number, string | number]][]"},
	})
}

func TestWireType_Unions(t *testing.T) {
	str := func(g *wireGraph) *reflection.RunType { return g.leaf(reflection.KindString) }
	num := func(g *wireGraph) *reflection.RunType { return g.leaf(reflection.KindNumber) }
	runRows(t, []wireRow{
		{name: "raw (U2)", build: func(g *wireGraph) *reflection.RunType {
			return g.union(str(g), num(g), g.leaf(reflection.KindNull))
		}, exact: "string | number | null", parse: "="},
		{name: "raw with an object member", build: func(g *wireGraph) *reflection.RunType {
			return g.union(str(g), g.object(g.prop("a", str(g), false)))
		}, exact: "string | {a: string}", parse: "="},
		{name: "enveloped, all or nothing (U3, U4)", build: func(g *wireGraph) *reflection.RunType {
			return g.union(g.date(), num(g), g.array(str(g)))
		}, exact: "[0, string] | [1, number] | [2, string[]]", parse: "[number, string | number | string[]]"},
		{name: "undefined member (U6)", build: func(g *wireGraph) *reflection.RunType {
			return g.union(g.leaf(reflection.KindUndefined), str(g))
		}, exact: "[0, null] | [1, string]", parse: "[number, null | string]"},
		{name: "boolean split", build: func(g *wireGraph) *reflection.RunType {
			return g.union(g.literal(false), g.literal(true), g.date())
		}, exact: "[0, false] | [1, true] | [2, string]", parse: "[number, false | true | string]"},
		{name: "object arm and index gaps (U5)", build: func(g *wireGraph) *reflection.RunType {
			wide := g.object(g.prop("a", str(g), false), g.prop("b", num(g), false))
			narrow := g.object(g.prop("a", str(g), false))
			return g.union(wide, narrow, g.date())
		}, exact: "[2, string] | [-1, {a: string; b?: number}]", parse: "[number, string | {a: string; b?: number}]"},
		{name: "sub wrap with a tag (U7)", build: func(g *wireGraph) *reflection.RunType {
			c := g.object(g.prop("kind", g.literal("c"), false), g.prop("v", g.date(), false))
			s := g.object(g.prop("kind", g.literal("s"), false), g.prop("v", g.leaf(reflection.KindBigInt), false))
			return g.union(str(g), c, s)
		}, exact: "[0, string] | [-1, {kind: 'c' | 's'; v: [0, string] | [1, string]}]",
			parse: "[number, string | {kind: 'c' | 's'; v: [number, string]}]"},
		{name: "sub wrap without a tag is optional (F5)", build: func(g *wireGraph) *reflection.RunType {
			a := g.object(g.prop("v", g.date(), false))
			b := g.object(g.prop("v", num(g), false), g.prop("b", num(g), false))
			return g.union(a, b)
		}, exact: "[-1, {b?: number; v?: [0, string] | [1, number]}]", parse: "[number, {b?: number; v?: [number, string | number]}]"},
		{name: "stripped candidate is optional", build: func(g *wireGraph) *reflection.RunType {
			a := g.object(g.prop("f", g.date(), false))
			b := g.object(g.prop("f", g.leaf(reflection.KindFunction), false))
			return g.union(a, b)
		}, exact: "[-1, {f?: string}]", parse: "[number, {f?: string}]"},
		{name: "named class member forces the envelope", build: func(g *wireGraph) *reflection.RunType {
			class := g.add(&reflection.RunType{ID: "acct", TypeName: "Account", Kind: reflection.KindClass, Children: []*reflection.RunType{g.prop("a", str(g), false)}})
			return g.union(class, str(g))
		}, exact: "[0, W_acct] | [1, string]", parse: "[number, WP_acct | string]"},
		{name: "index signature member is atomic", build: func(g *wireGraph) *reflection.RunType {
			record := g.object(g.indexSig(str(g), g.date()))
			return g.union(record, num(g))
		}, exact: "[0, {[key: string]: string}] | [1, number]", parse: "[number, {[key: string]: string} | number]"},
		// A raw union prints its members; the merged clone writes exactly one member's keys for a valid value.
		{name: "nested object union rides raw (F4)", build: func(g *wireGraph) *reflection.RunType {
			inner := g.union(g.object(g.prop("a", str(g), false)), g.object(g.prop("b", num(g), false)))
			return g.union(g.object(g.prop("x", inner, false)), str(g))
		}, exact: "[1, string] | [-1, {x: {a: string} | {b: number}}]", parse: "[number, string | {x: {a: string} | {b: number}}]"},
		{name: "two array arms merge", build: func(g *wireGraph) *reflection.RunType {
			return g.union(g.array(str(g)), g.array(num(g)), g.date())
		}, exact: "[0, string[]] | [1, number[]] | [2, string]", parse: "[number, (string | number)[] | string]"},
		{name: "Map beside Set", build: func(g *wireGraph) *reflection.RunType {
			return g.union(g.mapOf(str(g), g.date()), g.setOf(str(g)), num(g))
		}, exact: "[0, [string, string][]] | [1, string[]] | [2, number]", parse: "[number, ([string, string] | string)[] | number]"},
		{name: "same wire text dropped", build: func(g *wireGraph) *reflection.RunType {
			return g.union(g.date(), g.class(reflection.SubKindUrl), str(g))
		}, exact: "[0, string] | [1, string] | [2, string]", parse: "[number, string]"},
		{name: "class beside object literal overlaps", build: func(g *wireGraph) *reflection.RunType {
			class := g.add(&reflection.RunType{ID: "uc", TypeName: "UserClass", Kind: reflection.KindClass,
				Children: []*reflection.RunType{g.prop("a", str(g), false), g.prop("b", num(g), false)}})
			return g.union(class, g.object(g.prop("a", str(g), false)), g.date())
		}, exact: "[0, W_uc] | [2, string] | [-1, {a: string}]", parseWhy: NoWireOverlap},
		{name: "written unknown member", build: func(g *wireGraph) *reflection.RunType {
			return g.union(g.date(), g.leaf(reflection.KindUnknown))
		}, exact: "[0, string] | [1, unknown]", parseWhy: NoWireUntyped, writtenAny: true},
		{name: "the reason travels up", build: func(g *wireGraph) *reflection.RunType {
			return g.array(g.union(g.date(), g.object(g.prop("m", g.leaf(reflection.KindAny), false))))
		}, exact: "([0, string] | [-1, {m: unknown}])[]", parseWhy: NoWireUntyped, writtenAny: true},
	})
}

// TestWireType_UnionOrderIsTheLayouts pins U1: indexes come from the surviving member list, a stripped member gone.
func TestWireType_UnionOrderIsTheLayouts(t *testing.T) {
	runRows(t, []wireRow{{name: "stripped member", build: func(g *wireGraph) *reflection.RunType {
		return g.union(g.leaf(reflection.KindSymbol), g.date(), g.leaf(reflection.KindBigInt))
	}, exact: "[0, string] | [1, string]", parse: "[number, string]"}})
}

func TestWireType_Recursive(t *testing.T) {
	g := &wireGraph{}
	tree := g.named(g.add(&reflection.RunType{ID: "tree", Kind: reflection.KindObjectLiteral}), "Tree")
	kids := g.named(g.array(tree), "Kids")
	g.node(tree).Children = []*reflection.RunType{g.prop("value", g.date(), false), g.prop("kids", kids, false)}
	printer := g.printer()
	for _, form := range []WireForm{WireExact, WireParse} {
		text, refs, why, ok := printer.Text(tree, form)
		want := "{kids: " + WireRef(kids.ID, form) + "; value: string}"
		if !ok || text != want {
			t.Errorf("form %d: got %q (%+v), want %q", form, text, why, want)
		}
		if len(refs) != 1 || refs[0] != kids.ID {
			t.Errorf("form %d: refs %v, want [%s]", form, refs, kids.ID)
		}
		kidsText, kidsRefs, _, _ := printer.Text(kids, form)
		if kidsText != WireRef("tree", form)+"[]" || len(kidsRefs) != 1 || kidsRefs[0] != "tree" {
			t.Errorf("form %d: kids %q refs %v", form, kidsText, kidsRefs)
		}
	}
}

// TestWireType_RecursiveFailureIsNotCached: a node printed while its failing ancestor was still in progress is
// printed again, so it never names a parse form that does not exist.
func TestWireType_RecursiveFailureIsNotCached(t *testing.T) {
	g := &wireGraph{}
	node := g.named(g.add(&reflection.RunType{ID: "node", Kind: reflection.KindObjectLiteral}), "Node")
	next := g.named(g.object(g.prop("back", node, false)), "Next")
	g.node(node).Children = []*reflection.RunType{g.prop("next", next, false), g.prop("meta", g.leaf(reflection.KindUnknown), false)}
	printer := g.printer()
	if _, _, why, ok := printer.Text(node, WireParse); ok || why.Reason != NoWireUntyped {
		t.Fatalf("node: want NoWireUntyped, got ok=%v why=%+v", ok, why)
	}
	if text, _, why, ok := printer.Text(next, WireParse); ok {
		t.Fatalf("next names WP_node, which does not exist: got %q (%+v)", text, why)
	}
}

func TestWireType_Override(t *testing.T) {
	g := &wireGraph{}
	overridden := g.named(g.add(&reflection.RunType{Kind: reflection.KindObjectLiteral, Overrides: map[string]string{"jsonDecoder": "cfn"}}), "Money")
	parent := g.object(g.prop("price", overridden, false))
	printer := g.printer()
	for _, root := range []*reflection.RunType{overridden, parent} {
		for _, form := range []WireForm{WireExact, WireParse} {
			if _, _, why, ok := printer.Text(root, form); ok || why.Reason != NoWireOverride {
				t.Errorf("%s form %d: want NoWireOverride, got ok=%v why=%+v", root.ID, form, ok, why)
			}
		}
	}
}

func TestWireType_NoDiagnostics(t *testing.T) {
	g := &wireGraph{}
	root := g.union(g.object(g.prop("f", g.leaf(reflection.KindFunction), false), g.prop("a", g.date(), false)),
		g.leaf(reflection.KindSymbol), g.leaf(reflection.KindNumber))
	printer := g.printer()
	if _, _, why, ok := printer.Text(root, WireExact); !ok {
		t.Fatalf("no text: %+v", why)
	}
	if printer.ctx.walker.DiagSink != nil || len(printer.ctx.walker.diagSeen) != 0 {
		t.Errorf("printing recorded a diagnostic: %v", printer.ctx.walker.diagSeen)
	}
}

// TestWireType_NeverUnknownFallback walks every row of every table: `any` never prints, the parse form never holds
// `unknown`, and the exact form holds it only where the source wrote it (wireRow.check asserts it per row).
func TestWireType_NeverUnknownFallback(t *testing.T) {
	g := &wireGraph{}
	for kind, row := range kindRows {
		if row.build == nil {
			row.build = func(g *wireGraph) *reflection.RunType { return g.leaf(kind) }
		}
		root := row.build(g)
		exact, parse, _, _ := g.both(root)
		if regexp.MustCompile(`\bany\b`).MatchString(exact + " " + parse) {
			t.Errorf("kind %d prints `any`: %q / %q", kind, exact, parse)
		}
		if strings.Contains(parse, "unknown") {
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

// TestWireType_IndexesMatchEncoder is the drift guard: the indexes the printer writes are the ones the clone
// encoder writes, read from its emitted code.
func TestWireType_IndexesMatchEncoder(t *testing.T) {
	fixtures := map[string]func(g *wireGraph) *reflection.RunType{
		"atomic": func(g *wireGraph) *reflection.RunType {
			return g.union(g.date(), g.leaf(reflection.KindNumber), g.array(g.leaf(reflection.KindString)))
		},
		"object arm with gaps": func(g *wireGraph) *reflection.RunType {
			wide := g.object(g.prop("a", g.leaf(reflection.KindString), false), g.prop("b", g.leaf(reflection.KindNumber), false))
			return g.union(wide, g.object(g.prop("a", g.leaf(reflection.KindString), false)), g.date(), g.leaf(reflection.KindBigInt))
		},
		"stripped member": func(g *wireGraph) *reflection.RunType {
			return g.union(g.leaf(reflection.KindSymbol), g.date(), g.leaf(reflection.KindUndefined), g.leaf(reflection.KindString))
		},
		"sub wrap": func(g *wireGraph) *reflection.RunType {
			c := g.object(g.prop("kind", g.literal("c"), false), g.prop("v", g.date(), false))
			s := g.object(g.prop("kind", g.literal("s"), false), g.prop("v", g.leaf(reflection.KindBigInt), false))
			return g.union(c, s, g.leaf(reflection.KindNumber))
		},
	}
	for name, build := range fixtures {
		g := &wireGraph{}
		root := build(g)
		node := g.node(root)
		walker := NewWalker(node, "wire_test", PrepareForJsonCloneEmitter{})
		walker.RefTable = g.refTable()
		walker.inlineCtx.InlineAllInternal = true
		code, _, unsupported := walker.Compile()
		if unsupported {
			t.Fatalf("%s: the encoder does not compile", name)
		}
		for _, key := range walker.ContextItems.keys {
			code += "\n" + walker.ContextItems.values[key]
		}
		text, _, why, ok := g.printer().Text(root, WireExact)
		if !ok {
			t.Fatalf("%s: no wire text: %+v", name, why)
		}
		if got, want := envelopeIndexes(text), envelopeIndexes(code); strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s: printed indexes %v, encoder writes %v\n text: %s\n code: %s", name, got, want, text, code)
		}
	}
}

func TestWireType_Payload(t *testing.T) {
	g := &wireGraph{}
	union := g.union(g.array(g.leaf(reflection.KindString)), g.array(g.leaf(reflection.KindNumber)), g.date(),
		g.object(g.prop("a", g.date(), false)))
	arms, merged, ok := g.printer().Payload(union)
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
	if _, _, ok := g.printer().Payload(g.union(g.leaf(reflection.KindString), g.leaf(reflection.KindNumber))); ok {
		t.Error("a raw union has no payload")
	}
}

func TestWireType_KeyPayload(t *testing.T) {
	g := &wireGraph{}
	c := g.object(g.prop("kind", g.literal("c"), false), g.prop("v", g.date(), false))
	s := g.object(g.prop("kind", g.literal("s"), false), g.prop("v", g.leaf(reflection.KindBigInt), false))
	union := g.union(c, s)
	arms, merged, ok := g.printer().KeyPayload(union, "v")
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
	g := &wireGraph{}
	root := g.object(g.prop("big", g.leaf(reflection.KindBigInt), false), g.prop("lit", g.literal("5n", "bigint"), false),
		g.prop("keys", g.mapOf(g.leaf(reflection.KindBigInt), g.leaf(reflection.KindString)), false))
	for name, emitter := range map[string]Emitter{"restore": RestoreFromJsonEmitter{}, "restore clone": RestoreFromJsonCloneEmitter{}, "compact restore": CompactFromJsonEmitter{}} {
		walker := NewWalker(g.node(root), "bigint_test", emitter)
		walker.RefTable = g.refTable()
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
