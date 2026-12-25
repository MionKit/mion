package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// walkShapeNodes adds to accessorShapeNodes the shapes whose reads the clone, parse and typed walks spell their own way.
func walkShapeNodes() []*reflection.RunType {
	position0, position1, position2 := 0, 1, 2
	node := func(id string, kind reflection.ReflectionKind, children ...string) *reflection.RunType {
		rt := &reflection.RunType{ID: id, Kind: kind}
		for _, child := range children {
			rt.Children = append(rt.Children, makeRef(child))
		}
		return rt
	}
	matching := func(id, child string) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindArray, Child: makeRef("num"),
			SchemaChecks: reflection.SchemaChecks{Contains: []*reflection.ContainsCheck{{Child: makeRef(child), Min: 1, Max: -1}}}}
	}
	keyed := node("keyed", reflection.KindObjectLiteral, "pBig")
	keyed.PropNames = []*reflection.RunType{makeRef("lx")}
	named := node("node", reflection.KindObjectLiteral, "pWhen", "pNext")
	named.TypeName, named.IsCircular = "Node", true
	return append(accessorShapeNodes(),
		&reflection.RunType{ID: "undef", Kind: reflection.KindUndefined},
		&reflection.RunType{ID: "undefs", Kind: reflection.KindArray, Child: makeRef("undef")},
		&reflection.RunType{ID: "dates", Kind: reflection.KindArray, Child: makeRef("date")},
		&reflection.RunType{ID: "ot0", Kind: reflection.KindTupleMember, Position: &position0, Optional: true, Child: makeRef("date")},
		&reflection.RunType{ID: "ot1", Kind: reflection.KindTupleMember, Position: &position1, Flags: []string{"rest"}, Child: makeRef("date")},
		node("optRest", reflection.KindTuple, "ot0", "ot1"),
		&reflection.RunType{ID: "rt0", Kind: reflection.KindTupleMember, Position: &position0, Child: makeRef("str")},
		&reflection.RunType{ID: "rt1", Kind: reflection.KindTupleMember, Position: &position1, Optional: true, Child: makeRef("date")},
		&reflection.RunType{ID: "rt2", Kind: reflection.KindTupleMember, Position: &position2, Flags: []string{"rest"}, Child: makeRef("date")},
		node("reqOptRest", reflection.KindTuple, "rt0", "rt1", "rt2"),
		&reflection.RunType{ID: "numIdx", Kind: reflection.KindIndexSignature, Index: makeRef("num"), Child: makeRef("date")},
		node("numRec", reflection.KindObjectLiteral, "numIdx"),
		lifetimeProperty("pUBig", "u", "big", false), lifetimeProperty("pUDate", "u", "date", false),
		node("withBig", reflection.KindObjectLiteral, "pUBig"), node("withDate", reflection.KindObjectLiteral, "pUDate"),
		node("mergedPair", reflection.KindUnion, "withBig", "withDate"),
		&reflection.RunType{ID: "mergedPairs", Kind: reflection.KindArray, Child: makeRef("mergedPair")},
		&reflection.RunType{ID: "mpt1", Kind: reflection.KindTupleMember, Position: &position1, Flags: []string{"rest"}, Child: makeRef("mergedPair")},
		node("restPairs", reflection.KindTuple, "rt0", "mpt1"),
		&reflection.RunType{ID: "lx", Kind: reflection.KindLiteral, Literal: "x"},
		keyed,
		lifetimeProperty("pWhen", "when", "date", false), &reflection.RunType{ID: "nodes", Kind: reflection.KindArray, Child: makeRef("node")}, lifetimeProperty("pNext", "next", "nodes", true), named,
		&reflection.RunType{ID: "l1", Kind: reflection.KindLiteral, Literal: 1}, &reflection.RunType{ID: "l2", Kind: reflection.KindLiteral, Literal: 2},
		matching("has1", "l1"), matching("has2", "l2"),
		node("hasEither", reflection.KindUnion, "has1", "has2"),
		lifetimeProperty("pLate", "late", "date", false), node("kindLate", reflection.KindObjectLiteral, "pKindB", "pLate"),
		lifetimeProperty("pSoleDate", "d", "date", false), node("soleShape", reflection.KindObjectLiteral, "pSoleDate"),
		node("oneShape", reflection.KindUnion, "str", "soleShape"),
		node("shapes", reflection.KindUnion, "kindA", "kindLate"),
		func() *reflection.RunType {
			class := node("acc", reflection.KindClass, "pWhen")
			class.TypeName = "Acc"
			return class
		}(),
		node("holdsMap", reflection.KindObjectLiteral, "pMap"), lifetimeProperty("pMap", "m", "dateMap", false),
		&reflection.RunType{ID: "dmv", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Name: "value", Position: &position1, Child: makeRef("holdsDate")},
		&reflection.RunType{ID: "dateMap", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, Arguments: []*reflection.RunType{makeRef("mk"), makeRef("dmv")}},
		lifetimeProperty("pOptDate", "d", "date", true), node("holdsDate", reflection.KindObjectLiteral, "pOptDate"),
		&reflection.RunType{ID: "brand", Kind: reflection.KindString, TypeMeta: []*reflection.RunType{{Kind: reflection.KindObjectLiteral}}},
		lifetimeProperty("pBrand", "a", "brand", false),
		&reflection.RunType{ID: "pBrandQuoted", Kind: reflection.KindPropertySignature, Name: "a b", Child: makeRef("brand")},
		&reflection.RunType{ID: "pBrandBracket", Kind: reflection.KindPropertySignature, Name: "a]b", Child: makeRef("brand")},
		node("brands", reflection.KindObjectLiteral, "pBrand", "pBrandQuoted", "pBrandBracket"),
		&reflection.RunType{ID: "short", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat", Params: map[string]any{"maxLength": 5}}},
		lifetimeProperty("pShort", "a", "short", false), node("holdsShort", reflection.KindObjectLiteral, "pShort"),
		&reflection.RunType{ID: "shorts", Kind: reflection.KindArray, Child: makeRef("short")},
		lifetimeProperty("pMust", "must", "shapes", false), node("mustShape", reflection.KindObjectLiteral, "pKindA", "pMust"),
		lifetimeProperty("pMay", "may", "shapes", true), node("mayShape", reflection.KindObjectLiteral, "pKindB", "pMay"),
		node("nestedShapes", reflection.KindUnion, "mustShape", "mayShape"),
	)
}

// TestAccessorWalks_SpellTheirReads pins how each walk spells a read, down to a hoisted function's parameters.
func TestAccessorWalks_SpellTheirReads(t *testing.T) {
	for _, row := range []struct {
		familyKey, id  string
		typed, scriptc bool
		wants          []string
		never          string
	}{
		{familyKey: "prepareForJsonClone", id: "holdsMap", wants: []string{
			"function(e0: any){const _r: W_holdsDate={};if (e0[1].d !== undefined) _r.d=e0[1].d!.toISOString();", "a0.push([e0[0],ctxFn0(e0)])"}},
		{familyKey: "prepareForJsonClone", id: "numRec", typed: true, wants: []string{
			"_r[k0 as '${number}'] = v[k0 as '${number}']!.toISOString();continue;",
			"(_r as unknown as Record<string, unknown>)[k0] = (v as unknown as Record<string, unknown>)[k0];"}},
		{familyKey: "prepareForJsonClone", id: "suffixed", wants: []string{
			"...(v.slice(1, -1) as T_str[]).map(function(e0: T_str): W_str{return e0}),(v[v.length - 1] as T_date).toISOString()"}},
		{familyKey: "prepareForJsonClone", id: "shapes", scriptc: true, wants: []string{
			"if (typeof v === 'object' && v !== null && v.kind === 'a')"}},
		// A cast read never narrows, so its tag read takes a `!`; an optional member already has one.
		{familyKey: "prepareForJsonClone", id: "nestedShapes", scriptc: true, wants: []string{
			"(typeof ((v as T_mustShape).must as object | null) === 'object' && (v as T_mustShape).must !== null && (v as T_mustShape).must!.kind === 'a')",
			"(typeof ((v as T_mayShape).may! as object | null) === 'object' && (v as T_mayShape).may! !== null && (v as T_mayShape).may!.kind === 'a')"}, never: "!!"},
		{familyKey: "restoreFromJsonClone", id: "dateMap", typed: true, wants: []string{"const me0 = v[e0]!;"}},
		{familyKey: "restoreFromJsonClone", id: "holdsPair", wants: []string{
			"let p0 = v.u;", "const dec0 = p0[0]; p0 = p0[1];", "'$.u[0]',utl.kindOf(dec0)", "} else {throw utl.invalid('union','$.u',utl.kindOf(p0));}"}},
		{familyKey: "restoreFromJsonClone", id: "mergedPair", wants: []string{
			"const sub0 = p0[0]; p0 = p0[1];", "utl.invalid('union','$.u[0]',utl.kindOf(sub0))", "} else {throw utl.invalid('union','$.u',utl.kindOf(p0));}"}},
		{familyKey: "restoreFromJsonClone", id: "undefs", typed: true, wants: []string{"i0++) {a0[i0] = undefined;}"}, never: "el0"},
		{familyKey: "restoreFromJsonClone", id: "dates", typed: true, wants: []string{
			"function(el0: W_date,i0: number)", "const el0 = v[i0] as W_date;a0[i0] = ctxFn0(el0,i0);", "'$['+i0+']'"}},
		{familyKey: "restoreFromJsonClone", id: "mergedPairs", wants: []string{"let i0 = 0;", "'$['+i0+'].u[0]'"}},
		{familyKey: "restoreFromJsonClone", id: "restPairs", wants: []string{"let i0 = 1;", "'$['+i0+'].u[0]'"}},
		{familyKey: "restoreFromJsonClone", id: "optRest", typed: true, wants: []string{
			"const el0 = v[0];", "if (0 < v.length && el0 !== null) {const el1 = el0 as W_date;o0 = ctxFn0(el1);}",
			"for (let i0 = 1; i0 < v.length; i0++) {const el2 = v[i0] as W_date;a0.push(ctxFn1(el2,i0));}",
			",i0: number)"}, never: "if (v.length"},
		// Only the path reads v: its length is the element's index.
		{familyKey: "restoreFromJsonClone", id: "suffixed", typed: true, wants: []string{
			"function(v: any,el2: any)", "'$['+(v.length - 1)+']'"}},
		{familyKey: "restoreFromJsonClone", id: "numRec", typed: true, wants: []string{
			"const el0 = v[k0 as '${number}']!;r0[k0 as '${number}'] = ctxFn0(el0,k0); continue;",
			"(r0 as unknown as Record<string, unknown>)[k0] = (v as unknown as Record<string, unknown>)[k0];"}},
		{familyKey: "restoreFromJsonClone", id: "shapes", typed: true, scriptc: true, wants: []string{
			"const om0: W_kindA = v;", "{kind:om0.kind,x:ctxFn0(om0)}"}},
		{familyKey: "restoreFromJsonClone", id: "oneShape", typed: true, scriptc: true, wants: []string{
			"const obj0: Exclude<W_oneShape, string | number | boolean | null> = v;", "const el0 = obj0.d!;"}},
		{familyKey: "restoreFromJsonClone", id: "acc", typed: true, wants: []string{"let u0: any = v;"}},
		{familyKey: "parseClone", id: "holdsPair", wants: []string{
			"let el1 = el0[1];if (!Number.isFinite(el1)) throw utl.invalid('number','$.u[1]',utl.kindOf(el1));",
			"default: throw utl.invalid(typeof idx0 === 'number' ? 'union' : 'number','$.u[0]',utl.kindOf(idx0));"}},
		{familyKey: "parseClone", id: "mergedPair", wants: []string{
			"const sw0 = v.u;", "throw utl.invalid('union','$.u[0]',utl.kindOf(sw0[0]));sub0 = sw0[0];src0.u = sw0[1];",
			"let el1 = el0.u;if (typeof el1 !== 'string') throw utl.invalid('string','$.u[1]',utl.kindOf(el1));"}},
		{familyKey: "parseClone", id: "dateMap", typed: true, wants: []string{"const me0 = v[i0]!;"}},
		{familyKey: "parseClone", id: "brands", typed: true, wants: []string{
			"{a:v.a as T_brand,'a b':v['a b'] as T_brand,'a]b':(v['a]b'] as T_brand)}"}},
		// The check reads the value several times, so anything but a name gets a local.
		{familyKey: "parseClone", id: "holdsShort", typed: true, wants: []string{"const res0 = v.a;if (typeof res0 !== 'string') throw utl.invalid('string','$.a',utl.kindOf(res0));if (!(res0.length <= 5 ||"}},
		{familyKey: "parseClone", id: "shorts", typed: true, wants: []string{"utl.kindOf(el0));if (!(el0.length <= 5 ||"}},
		{familyKey: "parseMutate", id: "mergedPair", wants: []string{"'$.u[1]'"}},
		{familyKey: "parseClone", id: "keyed", wants: []string{"throw utl.invalid('string','$.'+pk0,'string');"}},
		{familyKey: "parseClone", id: "node", wants: []string{"try{el2 = w_node(el2);}catch(de0){throw utl.atPath(de0,'$.next['+i0+']');}"}},
		{familyKey: "parseClone", id: "hasEither", typed: true, wants: []string{
			"const ctxFn0 = function(x0: any): any{let cn0 = 0;for (let ci0 = 0; ci0 < x0.length; ci0++) {if (x0[ci0] === 1) cn0++;}",
			"ctxFn0(el0)"}},
		{familyKey: "parseClone", id: "undefs", typed: true, wants: []string{"i0++) {a0[i0] = undefined;}"}, never: "el0"},
		{familyKey: "parseClone", id: "dates", typed: true, wants: []string{
			"const el0 = v[i0] as W_date;if (typeof el0 !== 'string') throw utl.invalid('string','$['+i0+']',utl.kindOf(el0));"}},
		{familyKey: "parseClone", id: "optRest", typed: true, wants: []string{
			"if (0 < v.length && el0 !== null) {const el1 = el0 as W_date;", "const el2 = v[i0] as W_date;", "a0.push(d1);"}, never: "if (v.length"},
		{familyKey: "parseClone", id: "reqOptRest", typed: true, wants: []string{
			"if (v.length < 1) throw utl.invalid('tuple','$',utl.kindOf(v));"}},
		{familyKey: "parseClone", id: "numRec", typed: true, wants: []string{
			"const el0 = v[k0 as '${number}']!;", "'$.'+k0,utl.kindOf(el0)", "r0[k0 as '${number}'] = d0; continue;"}},
		{familyKey: "parseClone", id: "shapes", typed: true, scriptc: true, wants: []string{
			"const om0: W_kindA = v;", "utl.kindOf(om0.kind)"}},
		{familyKey: "parseClone", id: "oneShape", typed: true, scriptc: true, wants: []string{
			"typeof obj0.d! !== 'string'", "utl.kindOf(obj0.d!)"}},
		{familyKey: "parseClone", id: "acc", typed: true, wants: []string{"let u0: any = v;", "utl.kindOf(u0)"}},
	} {
		t.Run(row.familyKey+"_"+row.id, func(t *testing.T) {
			refTable := refTableOf(walkShapeNodes()...)
			spec := FamilyByKey(row.familyKey)
			walker := NewWalker(refTable[row.id], "w_"+row.id, spec.Emitter)
			walker.RefTable, walker.FamilyTag, walker.InnerPrefix = refTable, spec.Settings.Tag, "w_"
			walker.Typed = true
			if row.typed {
				walker.VariantOptions = map[string]bool{constants.TypedInputOption: true}
			}
			if row.scriptc {
				walker.Profile = scriptcProfile()
			}
			text := strings.ReplaceAll(compileText(walker).lineList().ts, "`", "'")
			for _, want := range row.wants {
				if !strings.Contains(text, want) {
					t.Errorf("want %q in:\n%s", want, text)
				}
			}
			if row.never != "" && strings.Contains(text, row.never) {
				t.Errorf("%q must not be in:\n%s", row.never, text)
			}
		})
	}
}

// By its kind, never by its name.
func TestCtxFnParams_TypedByWhatTheLocalIs(t *testing.T) {
	position0, position1 := 0, 1
	keyedBy := func(id, indexID string) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef(indexID)}}
	}
	withContains := func(rt *reflection.RunType, child string) *reflection.RunType {
		rt.Kind = reflection.KindClass
		rt.Contains = []*reflection.ContainsCheck{{Child: makeRef(child), Min: 1, Max: -1}}
		return rt
	}
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString}, {ID: "sym", Kind: reflection.KindSymbol}, {ID: "num", Kind: reflection.KindNumber},
		{ID: "numByStr", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("num")},
		keyedBy("rec", "numByStr"),
		{ID: "recBySym", Kind: reflection.KindIndexSignature, Index: makeRef("sym"), Child: makeRef("rec")},
		{ID: "recByStr", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("rec")},
		{ID: "bySymbol", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("recByStr"), makeRef("recBySym")}},
		keyedBy("byString", "recByStr"),
		{ID: "recs", Kind: reflection.KindArray, Child: makeRef("rec")},
		{ID: "si", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Name: "item", Position: &position0, Child: makeRef("rec")},
		withContains(&reflection.RunType{ID: "set", SubKind: reflection.SubKindSet, Arguments: []*reflection.RunType{makeRef("si")}}, "rec"),
		{ID: "mk", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Name: "key", Position: &position0, Child: makeRef("str")},
		{ID: "mv", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Name: "value", Position: &position1, Child: makeRef("rec")},
		{ID: "t0", Kind: reflection.KindTupleMember, Position: &position0, Child: makeRef("str")},
		{ID: "t1", Kind: reflection.KindTupleMember, Position: &position1, Child: makeRef("rec")},
		{ID: "pair", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("t0"), makeRef("t1")}},
		withContains(&reflection.RunType{ID: "map", SubKind: reflection.SubKindMap, Arguments: []*reflection.RunType{makeRef("mk"), makeRef("mv")}}, "pair"),
	}
	for _, row := range []struct{ name, familyKey, id, want string }{
		{"a counter", "validate", "recs", "(v: T_recs,i0: number)"},
		{"a for-in key", "validate", "byString", "(v: T_byString,k0: string)"},
		{"a symbol, no for-in key", "removeUnknownKeys", "bySymbol", "(v: any,s0: any)"},
		{"a Set's item", "validate", "set", "(ci0: T_rec)"},
		{"a Map's entry", "validate", "map", "(ci0: [T_str, T_rec])"},
	} {
		t.Run(row.name, func(t *testing.T) {
			spec := FamilyByKey(row.familyKey)
			walker := lifetimeWalker(protocol.Dump{RunTypes: nodes}, row.familyKey, row.id)
			walker.FamilyTag, walker.Typed = spec.Settings.Tag, true
			walker.VariantOptions = map[string]bool{constants.TypedInputOption: true}
			if text := compileText(walker).lineList().ts; !strings.Contains(text, row.want) {
				t.Errorf("missing %s in:\n%s", row.want, text)
			}
		})
	}
}
