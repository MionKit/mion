package typefunctions

import (
	"strconv"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func dropsTypes() map[string]*reflection.RunType {
	types := droppedKeyTypes()
	list := func(id, item string) {
		types[id] = &reflection.RunType{ID: id, Kind: reflection.KindArray, Child: makeRef(item)}
	}
	tuple := func(id, slot string) {
		types[id] = &reflection.RunType{ID: id, Kind: reflection.KindTuple, Children: []*reflection.RunType{{Kind: reflection.KindTupleMember, Child: makeRef(slot)}}}
	}
	union := func(id string, arms ...string) {
		types[id] = &reflection.RunType{ID: id, Kind: reflection.KindUnion, Children: makeRefs(arms...)}
	}
	mapOf := func(id, value string) {
		types[id] = collectionOf(id, reflection.SubKindMap, makeRef("str"), makeRef(value))
	}
	// small {b}, big {b; c?}, nested under n.
	types["pCOpt"] = makeProp("pCOpt", "c", "bool", true)
	types["small"], types["big"] = objectOf("small", makeRef("pB")), objectOf("big", makeRef("pB"), makeRef("pCOpt"))
	types["pNSmall"], types["pNBig"] = makeProp("pNSmall", "n", "small", false), makeProp("pNBig", "n", "big", false)
	types["nSmall"], types["nBig"] = objectOf("nSmall", makeRef("pNSmall")), objectOf("nBig", makeRef("pNBig"))
	types["open"] = objectOf("open", &reflection.RunType{Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("any")})
	for id, value := range map[string]string{"smallRecord": "small", "bigRecord": "big", "smallRecords": "smallRecord", "bigRecords": "bigRecord"} {
		types[id] = objectOf(id, &reflection.RunType{Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef(value)})
	}
	list("smalls", "small")
	list("bigs", "big")
	tuple("smallSlot", "small")
	tuple("bigSlot", "big")
	mapOf("smallByName", "small")
	mapOf("bigByName", "big")
	union("smallOrText", "small", "str")
	union("bigOrText", "big", "str")
	union("smallOrAny", "small", "any")
	types["textThenSmalls"] = &reflection.RunType{ID: "textThenSmalls", Kind: reflection.KindTuple, Children: []*reflection.RunType{{Kind: reflection.KindTupleMember, Child: makeRef("str")}, {Kind: reflection.KindTupleMember, Flags: []string{"rest"}, Child: makeRef("small")}}}
	types["textThenBigs"] = &reflection.RunType{ID: "textThenBigs", Kind: reflection.KindTuple, Children: []*reflection.RunType{{Kind: reflection.KindTupleMember, Child: makeRef("str")}, {Kind: reflection.KindTupleMember, Flags: []string{"rest"}, Child: makeRef("big")}}}
	types["byBig"], types["bySmall"] = collectionOf("byBig", reflection.SubKindMap, makeRef("big"), makeRef("str")), collectionOf("bySmall", reflection.SubKindMap, makeRef("small"), makeRef("str"))
	types["cOnly"], types["empty"] = objectOf("cOnly", makeRef("pCOpt")), objectOf("empty")
	union("emptyOrDate", "empty", "date")
	types["pRun"], types["run"] = makeProp("pRun", "run", "run", true), &reflection.RunType{ID: "run", Kind: reflection.KindFunction}
	types["pStatic"], types["pattern"] = makeProp("pStatic", "made", "str", false), objectOf("pattern", makeRef("pB"))
	types["pStatic"].IsStatic, types["pattern"].PatternProps = true, []*reflection.PatternPropCheck{{Source: "^x", Value: makeRef("str")}}
	types["bigRuns"] = objectOf("bigRuns", makeRef("pB"), makeRef("pRun"), makeRef("pStatic"))
	types["pLinkSmall"], types["pLinkBig"] = makeProp("pLinkSmall", "next", "linkSmall", true), makeProp("pLinkBig", "next", "linkBig", true)
	types["linkSmall"], types["linkBig"] = objectOf("linkSmall", makeRef("pLinkSmall")), objectOf("linkBig", makeRef("pLinkBig"), makeRef("pCOpt"))
	return types
}

// cOfV tests an object for the key c.
const cOfV = "typeof v==='object'&&v!==null&&(v.c!==undefined)"

// dropsText is the test of v, then each function it calls: `drops1=` and what it returns.
func dropsText(types map[string]*reflection.RunType, one, other *reflection.RunType) string {
	ctx := dropsContext(types)
	return dropsCallText(ctx, dropsKeyOf(one, other, ctx, codenode.Argument("v")))
}

func dropsContext(types map[string]*reflection.RunType) *EmitContext {
	walker := NewWalker(types["small"], "x", PrepareForJsonCloneEmitter{})
	walker.RefTable = types
	return &EmitContext{walker: walker}
}

func dropsCallText(ctx *EmitContext, test *codenode.Node) string {
	if test == nil {
		return ""
	}
	text := test.Src()
	for _, declared := range ctx.walker.declarations.ordered {
		line := strings.TrimSuffix(strings.TrimPrefix(declared.Node().Src(), "const "), "}")
		text += " " + strings.Replace(line, "function(v){return ", "", 1)
	}
	return text
}

// Every kind has an arm, and its row is the test for a key only the other type declares.
func TestDropsKeyOf_EveryKindHasARow(t *testing.T) {
	types := dropsTypes()
	type row struct {
		one, other, want string
	}
	rows := map[reflection.ReflectionKind]row{
		reflection.KindAny:           {"any", "big", ""},
		reflection.KindArray:         {"smalls", "bigs", "Array.isArray(v)&&v.some((i)=>drops0(i)) drops0=" + cOfV},
		reflection.KindTuple:         {"smallSlot", "bigSlot", "Array.isArray(v)&&drops0(v[0]) drops0=" + cOfV},
		reflection.KindObjectLiteral: {"small", "big", cOfV},
		reflection.KindClass:         {"smallByName", "bigByName", "v instanceof Map&&[...v.values()].some((i)=>drops0(i)) drops0=" + cOfV},
		reflection.KindUnion:         {"smallOrText", "big", "drops0(v) drops0=" + cOfV},
	}
	for _, kind := range []reflection.ReflectionKind{
		reflection.KindUnknown, reflection.KindObject, reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindBigInt, reflection.KindNull, reflection.KindUndefined, reflection.KindVoid, reflection.KindLiteral,
		reflection.KindTemplateLiteral, reflection.KindEnum, reflection.KindNever, reflection.KindSymbol, reflection.KindRegexp,
		reflection.KindFunction, reflection.KindPromise, reflection.KindMethod, reflection.KindMethodSignature,
		reflection.KindCallSignature, reflection.KindProperty, reflection.KindPropertySignature, reflection.KindIndexSignature,
		reflection.KindTupleMember, reflection.KindParameter, reflection.KindRest, reflection.KindEnumMember,
		reflection.KindIntersection, reflection.KindTypeParameter, reflection.KindInfer, reflection.KindRef,
	} {
		rows[kind] = row{"", "any", ""}
	}
	for kind := reflection.KindRef; kind < reflection.NumKinds; kind++ {
		row, ok := rows[kind]
		if !ok {
			t.Errorf("kind %d has no row", kind)
			continue
		}
		one := types[row.one]
		if one == nil {
			// A child of each form, so the arm of another kind finds a key.
			one = &reflection.RunType{ID: "bare", Kind: kind, Child: makeRef("small"), Children: []*reflection.RunType{types["pNSmall"], makeRef("small")}}
		}
		if one.Kind != kind {
			t.Errorf("the row of kind %d asks about kind %d", kind, one.Kind)
		}
		ctx := dropsContext(types)
		got := ""
		if test := dropsWalkOf(ctx, "row").dropsVisitor(one, types[row.other], codenode.Argument("v")); test != nil {
			got = dropsCallText(ctx, test)
		}
		if got != row.want {
			t.Errorf("kind %d: got %q, want %q", kind, got, row.want)
		}
	}
}

// Each level names the one below twice: inline the test would double per level.
func TestDropsKeyOf_SharedPartsStaySmall(t *testing.T) {
	types := dropsTypes()
	types["small0"], types["big0"] = types["small"], types["big"]
	for level := 1; level <= 40; level++ {
		for _, size := range []string{"small", "big"} {
			id, below := size+strconv.Itoa(level), size+strconv.Itoa(level-1)
			types[id+"a"], types[id+"b"] = makeProp(id+"a", "a", below, false), makeProp(id+"b", "b", below, false)
			types[id] = objectOf(id, makeRef(id+"a"), makeRef(id+"b"))
		}
	}
	if length := len(dropsText(types, types["small40"], types["big40"])); length == 0 || length > 8000 {
		t.Errorf("40 levels took %d characters", length)
	}
}

func TestDropsKeyOf(t *testing.T) {
	types := dropsTypes()
	for _, tc := range []struct{ name, one, other, want string }{
		{"the wider type drops nothing", "big", "small", ""},
		{"a key below a shared one", "nSmall", "nBig", "drops1(v) drops0=" + cOfV + " drops1=typeof v==='object'&&v!==null&&drops0(v.n)"},
		{"any key at all", "small", "any", "drops0(v) drops0=typeof v==='object'&&v!==null&&(Object.keys(v).some((k)=>k!=='b'))"},
		{"any key beside named ones", "small", "open", "drops0(v) drops0=typeof v==='object'&&v!==null&&(Object.keys(v).some((k)=>k!=='b'))"},
		{"an index signature drops nothing", "open", "big", ""},
		{"a key below an index signature", "smallRecord", "bigRecord", "drops1(v) drops0=" + cOfV + " drops1=typeof v==='object'&&v!==null&&(Object.keys(v).some((k)=>drops0(v[k])))"},
		{"a key below two index signatures", "smallRecords", "bigRecords", "drops2(v) drops0=" + cOfV + " drops1=typeof v==='object'&&v!==null&&(Object.keys(v).some((k)=>drops0(v[k]))) drops2=typeof v==='object'&&v!==null&&(Object.keys(v).some((k)=>drops1(v[k])))"},
		{"one arm of the other", "small", "bigOrText", "drops1(v) drops0=" + cOfV + " drops1=drops0(v)"},
		{"an arm that keeps all", "smallOrAny", "big", ""},
		{"unlike shapes", "smalls", "big", ""},
		{"an arm no value with keys fits", "emptyOrDate", "cOnly", "drops1(v) drops0=" + cOfV + " drops1=drops0(v)"},
		{"every item of a rest", "textThenSmalls", "textThenBigs", "drops1(v) drops0=" + cOfV + " drops1=Array.isArray(v)&&v.slice(1).some((i)=>drops0(i))"},
		{"a list beside a tuple", "smalls", "bigSlot", "drops1(v) drops0=" + cOfV + " drops1=Array.isArray(v)&&drops0(v[0])"},
		{"a tuple beside a list", "smallSlot", "bigs", "drops1(v) drops0=" + cOfV + " drops1=Array.isArray(v)&&drops0(v[0])"},
		{"a key of a Map's key", "bySmall", "byBig", "drops1(v) drops0=" + cOfV + " drops1=v instanceof Map&&[...v.keys()].some((i)=>drops0(i))"},
		{"a function or a static is no key", "small", "bigRuns", ""},
		{"a key of a pattern", "small", "pattern", "drops0(v) drops0=typeof v==='object'&&v!==null&&(Object.keys(v).some((k)=>k!=='b'))"},
		{"a recursive type, one level", "linkSmall", "linkBig", "drops0(v) drops0=" + cOfV},
	} {
		if got := dropsText(types, types[tc.one], types[tc.other]); got != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", tc.name, got, tc.want)
		}
	}
}
