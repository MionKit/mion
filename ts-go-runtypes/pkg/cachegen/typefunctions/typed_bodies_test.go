package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

type typedBodyRow struct {
	name      string
	rt        *reflection.RunType
	familyKey string
	// ts must be in the typed body; js is the same code in the untyped one.
	ts, js string
}

// sameBody is a row whose text holds no type.
func sameBody(name string, rt *reflection.RunType, familyKey, want string) typedBodyRow {
	return typedBodyRow{name, rt, familyKey, want, want}
}

// typedBody is every line and the inner fn of rt's compile.
func typedBody(rt *reflection.RunType, familyKey string, typed bool, options ...string) printedText {
	walker := NewWalker(rt, familyKey, FamilyByKey(familyKey).Emitter)
	walker.Typed, walker.FamilyTag = typed, FamilyByKey(familyKey).Settings.Tag
	walker.VariantOptions = map[string]bool{}
	for _, option := range options {
		walker.VariantOptions[option] = true
	}
	return compileText(walker).all()
}

func expectTypedBodies(t *testing.T, rows []typedBodyRow, options ...string) {
	t.Helper()
	for _, row := range rows {
		for _, typed := range []bool{true, false} {
			compiled := typedBody(row.rt, row.familyKey, typed, options...)
			want := row.js
			if typed {
				want = row.ts
				if !strings.Contains(compiled.js, row.js) {
					t.Errorf("%s: the JS half of the typed body has no %q in:\n%s", row.name, row.js, compiled.js)
				}
			}
			if !strings.Contains(compiled.ts, want) {
				t.Errorf("%s (typed %v): no %q in:\n%s", row.name, typed, want, compiled.ts)
			}
		}
	}
}

func objectOf(id string, members ...*reflection.RunType) *reflection.RunType {
	return &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral, Children: members}
}

func collectionOf(id string, subKind reflection.ReflectionSubKind, arguments ...*reflection.RunType) *reflection.RunType {
	collection := &reflection.RunType{ID: id, Kind: reflection.KindClass, SubKind: subKind}
	for _, argument := range arguments {
		collection.Arguments = append(collection.Arguments, &reflection.RunType{Child: argument})
	}
	return collection
}

func formattedString(id, name string, params map[string]any) *reflection.RunType {
	return &reflection.RunType{ID: id, Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: name, Params: params}}
}

func TestValidateLoops_RunOnlyWhenAnEntryCanFail(t *testing.T) {
	anything, str := &reflection.RunType{ID: "a1", Kind: reflection.KindAny}, &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	never := &reflection.RunType{ID: "n1", Kind: reflection.KindNever}
	freeMap, readMap := collectionOf("m1", reflection.SubKindMap, anything, anything), collectionOf("m2", reflection.SubKindMap, anything, str)
	freeSet, readSet := collectionOf("e1", reflection.SubKindSet, anything), collectionOf("e2", reflection.SubKindSet, str)
	emptySet := collectionOf("e3", reflection.SubKindSet, never)
	expectTypedBodies(t, []typedBodyRow{
		sameBody("free Map", freeMap, "validate", "{return v instanceof Map&&v.size>=0}"),
		sameBody("free Set", freeSet, "validate", "{return v instanceof Set&&v.size>=0}"),
		sameBody("empty Set", emptySet, "validate", "{return v instanceof Set&&v.size===0}"),
		sameBody("read Map", readMap, "validate", "for(const entry0 of v.entries()){const val0=entry0[1];if(!(typeof val0==='string'))return false}"),
		sameBody("read Set", readSet, "validate", "for(const item0 of v.values()){if(!(typeof item0==='string'))return false}"),
		sameBody("free Map", freeMap, "validationErrors", "{if(!(v instanceof Map&&v.size>=0))nRT(pth,er,'map');return er}"),
		sameBody("free Set", freeSet, "validationErrors", "{if(!(v instanceof Set&&v.size>=0))nRT(pth,er,'set');return er}"),
		sameBody("read Map", readMap, "validationErrors", "for(const entry0 of v.entries()){"),
		sameBody("read Set", readSet, "validationErrors", "for(const item0 of v.values()){"),
		{"empty Set", emptySet, "validationErrors", "for(const _item0 of v.values()){", "for(const item0 of v.values()){"},
	})
}

func TestRemoveUnknownKeysLoops_NameAnUnreadVariableWithAnUnderscore(t *testing.T) {
	empty, kept := objectOf("o1"), objectOf("o2", &reflection.RunType{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: &reflection.RunType{ID: "s1", Kind: reflection.KindString}})
	expectTypedBodies(t, []typedBodyRow{
		{"unread Set", collectionOf("e1", reflection.SubKindSet, empty), "removeUnknownKeys", "for(const _e0 of v)", "for(const e0 of v)"},
		{"read Set", collectionOf("e2", reflection.SubKindSet, kept), "removeUnknownKeys", "for(const e0 of v)", "for(const e0 of v)"},
		{"unread Map", collectionOf("m1", reflection.SubKindMap, empty, empty), "removeUnknownKeys", "for(const _e0 of v)", "for(const e0 of v)"},
		{"Map read by its value", collectionOf("m2", reflection.SubKindMap, empty, kept), "removeUnknownKeys", "for(const e0 of v)", "for(const e0 of v)"},
	})
}

func TestContainsAndPropertyNames_CountOnlyWhatCanPass(t *testing.T) {
	never, anything := &reflection.RunType{ID: "n1", Kind: reflection.KindNever}, &reflection.RunType{ID: "a1", Kind: reflection.KindAny}
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat", Params: map[string]any{"maxLength": 5.0}}}
	counting := func(child *reflection.RunType, min, max float64) *reflection.RunType {
		set := collectionOf("e1", reflection.SubKindSet, str)
		set.Contains = []*reflection.ContainsCheck{{Child: child, Min: min, Max: max}}
		return set
	}
	containing := func(child *reflection.RunType) *reflection.RunType { return counting(child, 1, -1) }
	emptyEnum := &reflection.RunType{ID: "e2", Kind: reflection.KindEnum}
	named := func(names *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{ID: "o1", Kind: reflection.KindObjectLiteral, SchemaChecks: reflection.SchemaChecks{PropNames: []*reflection.RunType{names}},
			Children: []*reflection.RunType{{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: str}}}
	}
	expectTypedBodies(t, []typedBodyRow{
		{"contains never", containing(never), "validate", "(v)&&false}", "(v)&&false}"},
		{"contains any", containing(anything), "validate", "(v)&&(v.size>=1)}", "(v)&&(v.size>=1)}"},
		sameBody("contains read", containing(str), "validate", "for(const ci0 of x0){if("),
		{"contains never", containing(never), "validationErrors", "if(v instanceof Set){nRT(pth,er,'set',undefined,{name:'contains',formatPath:['minContains'],val:1})}",
			"if(v instanceof Set){nRT(pth,er,'set',undefined,{name:'contains',formatPath:['minContains'],val:1})}"},
		{"contains read", containing(str), "validationErrors", "for(const ci0 of v){", "for(const ci0 of v){"},
		sameBody("at least 0 of never", counting(never, 0, -1), "validate", "{return ctxFn0(v)}"),
		sameBody("at least 0 of never", counting(never, 0, -1), "validationErrors", "i0++}}return er}"),
		sameBody("at least 0 of never", counting(never, 0, -1), "parseClone", "v=s0;return v}"),
		sameBody("1 to 2 of never", counting(never, 1, 2), "validationErrors", "formatPath:['minContains'],val:1})}return er}"),
		sameBody("1 to 2 of never", counting(never, 1, 2), "parseClone", "v=s0;if(0<1||0>2)throw "),
		sameBody("contains no enum value", containing(emptyEnum), "validationErrors", "i0++}}if(v instanceof Set){nRT("),
		{"propertyNames never", named(never), "validate", "for(const _pk0 in o)return false;return true", "for(const pk0 in o)return false;return true"},
		{"propertyNames read", named(str), "validate", "for(const pk0 in o){", "for(const pk0 in o){"},
		{"propertyNames never", named(never), "validationErrors", "for(const _pk0 in v){nRT(pth,er,'object',undefined,{name:'propertyNames',formatPath:['propertyNames'],val:true});break}",
			"for(const pk0 in v){nRT(pth,er,'object',undefined,{name:'propertyNames',formatPath:['propertyNames'],val:true});break}"},
		{"propertyNames read", named(str), "validationErrors", "for(const pk0 in v){", "for(const pk0 in v){"},
	})
}

func TestHoistedHelpers_WriteTheirTypesAndUnderscore(t *testing.T) {
	str, big := &reflection.RunType{ID: "s1", Kind: reflection.KindString}, &reflection.RunType{ID: "b1", Kind: reflection.KindBigInt}
	checked := func(params map[string]any) *reflection.RunType {
		object := objectOf("o1", prop("", "a", false, str))
		object.FormatAnnotation = &reflection.FormatAnnotation{Name: "formattedObject", Params: params}
		return object
	}
	counted, closed := checked(map[string]any{"minProperties": 1.0}), checked(map[string]any{"closed": []any{"a"}})
	empty, twoBounds := checked(map[string]any{"closed": []any{}}), checked(map[string]any{"minProperties": 1.0, "maxProperties": 3.0})
	named := objectOf("o2", prop("", "a", false, str))
	named.PropNames = []*reflection.RunType{formattedString("f1", "stringFormat", map[string]any{"maxLength": 5.0})}
	position := 0
	short := &reflection.RunType{ID: "t1", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{Kind: reflection.KindTupleMember, Optional: true, Position: &position, Child: big}}}
	patterned := objectOf("o3", &reflection.RunType{ID: "x1", Kind: reflection.KindIndexSignature, Index: str, Child: big})
	patterned.PatternProps = []*reflection.PatternPropCheck{{Source: "^x_", Value: str}}
	expectTypedBodies(t, []typedBodyRow{
		{"counting walk", counted, "validate", "function(o:object){let n=0;for(const _k in o){n++}", "function(o){let n=0;for(const k in o){n++}"},
		{"closed walk", closed, "validate", "function(o:object){for(const k in o){if(!(k==='a'))", "function(o){for(const k in o){if(!(k==='a'))"},
		{"closed to every key", empty, "validate", "function(o:object){for(const _k in o)return false;return true}", "function(o){for(const k in o)return false;return true}"},
		{"count alone", counted, "validationErrors", "function(o:object){let n=0;for(const _k in o)n++;return n}", "function(o){let n=0;for(const k in o)n++;return n}"},
		{"count for two bounds", twoBounds, "validationErrors", "const cnt0=cntObj0(v);if(cnt0<1)", "const cnt0=cntObj0(v);if(cnt0<1)"},
		{"closed alone", closed, "validationErrors", "function(o:object){for(const k in o){", "function(o){for(const k in o){"},
		{"property names", named, "validate", "=function(o:object){for(const pk0 in o){", "=function(o){for(const pk0 in o){"},
		{"tuple trim", short, "prepareForJsonClone", "function(tuple:any,length:number){while(tuple.length>length)tuple.pop();return tuple}",
			"function(tuple,length){while(tuple.length>length)tuple.pop();return tuple}"},
		{"sibling patterns", patterned, "validate", "=(k:any)=>re0.test(k)", "=(k)=>re0.test(k)"},
	})
	// A loop's read may be missing under noUncheckedIndexedAccess, and the helpers take an object.
	listOf := func(item *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{ID: "l1", Kind: reflection.KindArray, Child: item}
	}
	expectTypedBodies(t, []typedBodyRow{
		{"counted item", listOf(counted), "validate", "(v[i0]!)", "(v[i0])"},
		{"counted item", listOf(counted), "validationErrors", "(v[i0]!)", "(v[i0])"},
		{"item's property names", listOf(named), "validate", "(v[i0]!)", "(v[i0])"},
	}, constants.TypedInputOption)
}

func TestParse_WritesItsAnyAndUnderscore(t *testing.T) {
	// A union member that needs an item no data can be is a build error, so its other checks may be built for nothing.
	allowLeftOutLines(t)
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	date := &reflection.RunType{ID: "d1", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	big := &reflection.RunType{ID: "b1", Kind: reflection.KindBigInt}
	// Validate refuses a symbol, so a check on one is a constant that reads no item.
	refused, short, shorter := &reflection.RunType{ID: "y1", Kind: reflection.KindSymbol},
		formattedString("f1", "stringFormat", map[string]any{"maxLength": 5.0}), formattedString("f2", "stringFormat", map[string]any{"maxLength": 3.0})
	union := func(members ...*reflection.RunType) *reflection.RunType { return unionOf("u1", members...) }
	containing := func(id string, child *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindArray, Child: str,
			SchemaChecks: reflection.SchemaChecks{Contains: []*reflection.ContainsCheck{{Child: child, Min: 1, Max: -1}}}}
	}
	named := func(id string, names, child *reflection.RunType) *reflection.RunType {
		node := objectOf(id, prop("", "a", false, child))
		node.PropNames = []*reflection.RunType{names}
		return node
	}
	// Objects of one shape told apart only by their checks share an arm that ends in the hoisted predicates.
	grouped := func(child *reflection.RunType) *reflection.RunType {
		return union(named("o1", short, child), named("o2", shorter, child))
	}
	setContaining := func(child *reflection.RunType) *reflection.RunType {
		return collectionOf("e1", reflection.SubKindSet, containing("c1", child))
	}
	none, optional := containing("c1", refused), prop("", "a", true, containing("c1", refused))
	optionals := union(objectOf("o1", optional), objectOf("o2", optional))
	optionals.Children[0].PropNames, optionals.Children[1].PropNames = []*reflection.RunType{short}, []*reflection.RunType{shorter}
	member := func(position int, optional bool, child *reflection.RunType, flags ...string) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindTupleMember, Position: &position, Optional: optional, Child: child, Flags: flags}
	}
	tupleOf := func(members ...*reflection.RunType) *reflection.RunType {
		return &reflection.RunType{ID: "t2", Kind: reflection.KindTuple, Children: members}
	}
	mapContaining := func(child *reflection.RunType) *reflection.RunType {
		return collectionOf("m1", reflection.SubKindMap, str, containing("c1", child))
	}
	index := &reflection.RunType{Kind: reflection.KindIndexSignature, Index: str, Child: date}
	readonly := &reflection.RunType{Kind: reflection.KindPropertySignature, Name: "b", IsSafeName: true, Optional: true, Readonly: true, Child: str}
	tuple := &reflection.RunType{ID: "t1", Kind: reflection.KindTuple, Children: []*reflection.RunType{{Kind: reflection.KindTupleMember, Child: date}}}
	expectTypedBodies(t, []typedBodyRow{
		{"index signature", objectOf("o1", prop("", "a", false, date), index), "parseClone", "const r0:any={};", "const r0={};"},
		{"readonly optional slot", objectOf("o1", prop("", "a", false, date), readonly), "parseCompact", "const r0:any={};", "const r0={};"},
		{"array", &reflection.RunType{ID: "a1", Kind: reflection.KindArray, Child: date}, "parseClone",
			"const r0:unknown[]=new Array(v.length as number);", "const r0=new Array(v.length);"},
		{"tuple", tuple, "parseClone", "const r0:unknown[]=new Array(v.length as number);", "const r0=new Array(v.length);"},
		{"tag", taggedUnion("a", "b"), "parseClone", "kind:'a' as any,", "{kind:'a',"},
		{"tag", taggedUnion("a", "b"), "parseMutate", "el0.kind='a' as any;", "el0.kind='a';"},
		{"merged slots", union(objectOf("o1", prop("", "a", false, date)), objectOf("o2", prop("", "b", false, str))), "parseCompact", "const src0:any={};", "const src0={};"},
		{"merged keys", union(objectOf("o1", prop("", "a", false, date)), objectOf("o2", prop("", "a", false, big))), "parseClone", "const src0:any={...v};", "const src0={...v};"},
		{"try arm", union(objectOf("o1", prop("", "a", false, date)), objectOf("o2", prop("", "a", false, str))), "parseClone", "try{let el0:any=src0;", "try{let el0=src0;"},
		{"names refused", union(named("o1", refused, str), named("o2", short, str)), "parseClone",
			"function(x0:any):any{for(const _pk0 in x0){return false}", "function(x0){for(const pk0 in x0){return false}"},
		{"names read", grouped(str), "parseClone", "function(x0:any):any{for(const pk0 in x0){if", "function(x0){for(const pk0 in x0){if"},
		{"Set refused", grouped(setContaining(refused)), "parseClone", ".size===0", ".size===0"},
		{"Set read", grouped(setContaining(short)), "parseClone", "for(const el4 of x2){if(!ctxFn1(el4))", "for(const el4 of x2){if(!ctxFn1(el4))"},
		sameBody("required refused", grouped(none), "parseClone", "if(!false)throw "),
		sameBody("optional refused", optionals, "parseClone", "&&!(el0.a!==undefined))||"),
		sameBody("array refused", grouped(&reflection.RunType{ID: "a2", Kind: reflection.KindArray, Child: none}), "parseClone", "&&(el0.a.length===0))||"),
		sameBody("optional item refused", grouped(tupleOf(member(0, false, str), member(1, true, none))), "parseClone", "(1>=el0.a.length||el0.a[1]===undefined)"),
		sameBody("rest refused", grouped(tupleOf(member(0, false, str), member(1, false, none, "rest"))), "parseClone", "(el0.a.length<=1)"),
		sameBody("middle rest refused", grouped(tupleOf(member(0, false, str), member(1, false, none, "rest"), member(2, false, str))), "parseClone", "(el0.a.length-1<=1)"),
		{"Map refused", grouped(mapContaining(refused)), "parseClone", ".size===0", ".size===0"},
		{"Map read", grouped(mapContaining(short)), "parseClone", "for(const e1 of x2){if(!ctxFn1(e1[1]))", "for(const e1 of x2){if(!ctxFn1(e1[1]))"},
	})
}

func TestCompact_WritesItsAnyAndUnderscore(t *testing.T) {
	str := &reflection.RunType{ID: "s1", Kind: reflection.KindString}
	date, undefined := &reflection.RunType{ID: "d1", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}, &reflection.RunType{ID: "n1", Kind: reflection.KindUndefined}
	expectTypedBodies(t, []typedBodyRow{
		{"object restore", objectOf("o1", prop("", "a", false, date)), "compactFromJson", "const r0:any={a:p0};", "const r0={a:p0};"},
		{"unread Set", collectionOf("e1", reflection.SubKindSet, undefined), "compactForJson",
			"const a0:C_e1=[];for(const _e0 of v)a0.push(null);return a0", "const a0=[];for(const e0 of v)a0.push(null);return a0"},
		{"read Set", collectionOf("e1", reflection.SubKindSet, date), "compactForJson", "for(const e0 of v)a0.push(e0.toISOString());", "for(const e0 of v)a0.push(e0.toISOString());"},
		{"unread Map", collectionOf("m1", reflection.SubKindMap, undefined, undefined), "compactForJson",
			"for(const _e0 of v)a0.push([null,null]);", "for(const e0 of v)a0.push([null,null]);"},
		{"read Map", collectionOf("m1", reflection.SubKindMap, undefined, date), "compactForJson", "for(const e0 of v)a0.push([null,e0[1]", "for(const e0 of v)a0.push([null,e0[1]"},
		{"Map as is", collectionOf("m1", reflection.SubKindMap, str, str), "compactForJson", "for(const e0 of v)a0.push(e0);", "for(const e0 of v)a0.push(e0);"},
		{"unnamed Set", objectOf("o1", prop("", "a", false, collectionOf("", reflection.SubKindSet, date))), "compactForJson", "const a0:any[]=[];", "const a0=[];"},
	})
}

func TestFormatChecks_NameTheirTypes(t *testing.T) {
	json := formattedString("f1", "stringFormat", map[string]any{"contentMediaType": "application/json"})
	domain := formattedString("f2", "domain", map[string]any{"names": map[string]any{"maxLength": 5.0}, "tld": map[string]any{"maxLength": 3.0}})
	email := formattedString("f3", "email", map[string]any{"localPart": map[string]any{"maxLength": 5.0}, "domain": map[string]any{"maxLength": 9.0}})
	dateTime := formattedString("f4", "dateTime", map[string]any{"min": "2020-01-01T00:00:00Z", "date": map[string]any{"format": "ISO"},
		"time": map[string]any{"format": "ISO"}, "splitChar": "T"})
	dates := formattedString("f5", "date", map[string]any{"format": "ISO", "min": "2020-01-01", "max": "2030-01-01"})
	dateTimes := formattedString("f6", "dateTime", map[string]any{"min": "2020-01-01T00:00:00Z", "max": "2030-01-01T00:00:00Z"})
	expectTypedBodies(t, []typedBodyRow{
		{"JSON content", json, "validate", "=function(s:string){try{", "=function(s){try{"},
		{"JSON content", json, "validationErrors", "=function(s:string){try{", "=function(s){try{"},
		{"domain", domain, "validate", "=function(s:string){let count=1,start=0,pos:number,name:string;", "=function(s){let count=1,start=0,pos,name;"},
		{"domain", domain, "validationErrors", "let count=0,start=0,pos:number,name:string;", "let count=0,start=0,pos,name;"},
		{"email", email, "validate", "=function(e:string){const atPos", "=function(e){const atPos"},
		{"date-time split", dateTime, "validate", "=function(s:string){const dtp=s.search(re0);return dtp!==-1&&", "=function(s){const dtp=s.search(re0);return dtp!==-1&&"},
		sameBody("date-time bound", dateTime, "validate", "(okDateTime0(v)&&(dtKey0(v)>="),
		{"date-time bound", dateTime, "validate", "const dtKey0=function(s:string){const dtp=s.search(re0);return ", "const dtKey0=function(s){const dtp=s.search(re0);return "},
		{"date-time bound", dateTime, "validationErrors", "(v.substring(0,dtSplit),'ISO')+", "(v.substring(0,dtSplit),'ISO')+"},
		{"date bounds", dates, "validate", "=function(s:string){const key=_48oE15DA6j(s,\"ISO\");return (key>=", "=function(s){const key=_48oE15DA6j(s,\"ISO\");return (key>="},
		{"date bounds", dates, "validationErrors", "const bKey0=_48oE15DA6j(v,\"ISO\");if(!(bKey0>=", "const bKey0=_48oE15DA6j(v,\"ISO\");if(!(bKey0>="},
		sameBody("bounds nobody can parse", formattedString("f7", "date", map[string]any{"format": "ISO", "min": "2020-13-01", "max": "2020-13-31"}), "validate",
			"{return typeof v==='string'&&_3RndhrueRD(v)}"),
		{"date-time bounds", dateTimes, "validate", "=function(s:string){const dtp=s.search(re0);const key=", "=function(s){const dtp=s.search(re0);const key="},
	})
}

func TestKeyedPrepare_WritesTheAnyOfItsEmptyList(t *testing.T) {
	date := &reflection.RunType{ID: "d1", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	big := &reflection.RunType{ID: "b1", Kind: reflection.KindBigInt}
	expectTypedBodies(t, []typedBodyRow{
		{"Set", collectionOf("e1", reflection.SubKindSet, big), "prepareForJsonMutate", "const ml0:any[]=[];for(", "const ml0=[];for("},
		{"Map", collectionOf("m1", reflection.SubKindMap, date, big), "prepareForJsonMutate", "const ml0:any[]=[];for(", "const ml0=[];for("},
	})
}

func TestUnknownKeysCopies_WriteTheirAny(t *testing.T) {
	str, date := &reflection.RunType{ID: "s1", Kind: reflection.KindString}, &reflection.RunType{ID: "d1", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	optional := &reflection.RunType{Kind: reflection.KindPropertySignature, Name: "opt", IsSafeName: true, Optional: true, Child: str}
	method := &reflection.RunType{Kind: reflection.KindMethodSignature, Name: "greet", IsSafeName: true}
	index := &reflection.RunType{Kind: reflection.KindIndexSignature, Index: str, Child: date}
	tuple := &reflection.RunType{ID: "t1", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{Kind: reflection.KindTupleMember, Flags: []string{"rest"}, Child: date}}}
	class := &reflection.RunType{ID: "c1", Kind: reflection.KindClass, TypeName: "Acc", Children: []*reflection.RunType{
		{Kind: reflection.KindProperty, Name: "opt", IsSafeName: true, Optional: true, Child: str}}}
	expectTypedBodies(t, []typedBodyRow{
		{"array item", &reflection.RunType{ID: "a1", Kind: reflection.KindArray, Child: date}, "removeUnknownKeys",
			"v.map(function(e0:any){return new Date(", "v.map(function(e0){return new Date("},
		{"rest item", tuple, "removeUnknownKeys", "...(v.slice(0) as T_d1[]).map(function(e0:T_d1):T_d1{return ", "...v.slice(0).map(function(e0){return "},
		{"copy with a shared method", objectOf("o1", optional, method), "removeUnknownKeys", "const _r:any={", "const _r={"},
		{"copy of its own type", objectOf("o2", optional), "removeUnknownKeys", "const _r:T_o2={", "const _r={"},
		{"index signature", objectOf("o3", index), "removeUnknownKeys", "const _r:any={};", "const _r={};"},
		{"index signature on its own", index, "removeUnknownKeys", "const _r:any={};", "const _r={};"},
		{"class", class, "removeUnknownKeys", "const _r=Object.create(", "const _r=Object.create("},
	})
}

func TestPrepareClone_WritesItsAnyAndUnderscore(t *testing.T) {
	str, undefined := &reflection.RunType{ID: "s1", Kind: reflection.KindString}, &reflection.RunType{ID: "u1", Kind: reflection.KindUndefined}
	date, unnamedDate := &reflection.RunType{ID: "d1", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}, &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	array := func(child *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{ID: "a1", Kind: reflection.KindArray, Child: child}
	}
	index := func(child *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{ID: "x1", Kind: reflection.KindIndexSignature, Index: str, Child: child}
	}
	tuple := func(rest *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{ID: "t1", Kind: reflection.KindTuple, Children: []*reflection.RunType{
			{Kind: reflection.KindTupleMember, Flags: []string{"rest"}, Child: rest}}}
	}
	object := func(id, name string, members ...*reflection.RunType) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral, Children: append([]*reflection.RunType{
			{Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true, Child: date}}, members...)}
	}
	openUnion := &reflection.RunType{ID: "un1", Kind: reflection.KindUnion, Children: []*reflection.RunType{
		object("o1", "a"), object("o2", "b", index(&reflection.RunType{ID: "any1", Kind: reflection.KindAny}))}}
	expectTypedBodies(t, []typedBodyRow{
		{"unnamed array item", array(unnamedDate), "prepareForJsonClone", "v.map(function(e0:any){return e0.toISOString()})", "v.map(function(e0){return e0.toISOString()})"},
		{"array item", array(date), "prepareForJsonClone", "v.map(function(e0:T_d1){return ", "v.map(function(e0){return "},
		{"unread array item", array(undefined), "prepareForJsonClone", "v.map(function(){return null})", "v.map(function(){return null})"},
		{"unnamed rest item", tuple(unnamedDate), "prepareForJsonClone", "...v.slice(0).map(function(e0:any){return ", "...v.slice(0).map(function(e0){return "},
		{"rest item", tuple(date), "prepareForJsonClone", "...(v.slice(0) as T_d1[]).map(function(e0:T_d1):W_d1{return ", "...v.slice(0).map(function(e0){return "},
		{"unread rest item", tuple(undefined), "prepareForJsonClone", "map(function():W_u1{return null})", "map(function(){return null})"},
		{"unread Set item", collectionOf("e1", reflection.SubKindSet, undefined), "prepareForJsonClone", "for(const _e0 of v)a0.push(null)", "for(const e0 of v)a0.push(null)"},
		{"unread Map entry", collectionOf("m1", reflection.SubKindMap, undefined, undefined), "prepareForJsonClone", "for(const _e0 of v)a0.push([null,null])", "for(const e0 of v)a0.push([null,null])"},
		{"unnamed Set", objectOf("o4", prop("", "a", false, collectionOf("", reflection.SubKindSet, date))), "prepareForJsonClone", "const a0:any[]=[];", "const a0=[];"},
		{"read Set item", collectionOf("e2", reflection.SubKindSet, date), "prepareForJsonClone", "for(const e0 of v)a0.push(e0", "for(const e0 of v)a0.push(e0"},
		{"index signature with an unnamed value", index(unnamedDate), "prepareForJsonClone", "const _r:any={};", "const _r={};"},
		{"index signature on its own", index(date), "prepareForJsonClone", "const _r:{[k:string]:W_d1}={};", "const _r={};"},
		{"index signature with number keys", &reflection.RunType{ID: "x2", Kind: reflection.KindIndexSignature, Index: &reflection.RunType{Kind: reflection.KindNumber}, Child: date}, "prepareForJsonClone", "const _r:{[k:number]:W_d1}={};", "const _r={};"},
		{"object with an index signature", object("o3", "a", index(date)), "prepareForJsonClone", "const _r:W_o3={a:", "const _r={a:"},
		{"open copy of a merged union", openUnion, "prepareForJsonClone", "const _r:any={};for(const k1 in v){", "const _r={};for(const k1 in v){"},
	})
}

func TestTypedWire_WritesItsWireAndDataTypes(t *testing.T) {
	str, null := &reflection.RunType{ID: "s1", Kind: reflection.KindString}, &reflection.RunType{ID: "n1", Kind: reflection.KindNull}
	date := &reflection.RunType{ID: "d1", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	brand := []*reflection.RunType{{Kind: reflection.KindObjectLiteral}}
	brandedStr := &reflection.RunType{ID: "b1", Kind: reflection.KindString, TypeMeta: brand}
	brandedBig := &reflection.RunType{ID: "b2", Kind: reflection.KindBigInt, TypeMeta: brand}
	tuple := func(member *reflection.RunType) *reflection.RunType {
		member.Kind = reflection.KindTupleMember
		return &reflection.RunType{ID: "t1", Kind: reflection.KindTuple, Children: []*reflection.RunType{member}}
	}
	optional := func(child *reflection.RunType) *reflection.RunType {
		return tuple(&reflection.RunType{Child: child, Optional: true})
	}
	rest := tuple(&reflection.RunType{Child: date, Flags: []string{"rest"}})
	record := &reflection.RunType{ID: "o1", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{{Kind: reflection.KindIndexSignature, Index: str,
		Child: &reflection.RunType{ID: "un1", Kind: reflection.KindUnion, Children: []*reflection.RunType{null, date}}}}}
	// A type that holds itself is called through its own function, so its value travels as a hoisted param.
	node := &reflection.RunType{ID: "o2", Kind: reflection.KindObjectLiteral, IsCircular: true, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "at", IsSafeName: true, Child: date}}}
	node.Children = append(node.Children, &reflection.RunType{Kind: reflection.KindPropertySignature, Name: "next", IsSafeName: true, Optional: true, Child: node})
	literalBig := &reflection.RunType{ID: "l1", Kind: reflection.KindLiteral, Literal: "5", Flags: []string{"bigint"}}
	unchecked := &reflection.RunType{ID: "a1", Kind: reflection.KindArray, Child: &reflection.RunType{ID: "a2", Kind: reflection.KindAny}}
	anything, short := &reflection.RunType{ID: "a2", Kind: reflection.KindAny}, formattedString("f1", "stringFormat", map[string]any{"maxLength": 5})
	capital := formattedString("f2", "stringFormat", map[string]any{"transform": map[string]any{"capitalize": true}})
	capital.TypeMeta = brand
	rows := []typedBodyRow{
		{"hoisted Map key", collectionOf("m1", reflection.SubKindMap, node, node), "parseClone", "function(me0:W_m1[number],i0:number){try{return o2.fn(me0[0])}", "function(me0,i0){try{return o2.fn(me0[0])}"},
		{"hoisted Map value", collectionOf("m1", reflection.SubKindMap, node, node), "parseClone", "function(me0:W_m1[number],i0:number){try{return o2.fn(me0[1])}", "function(me0,i0){try{return o2.fn(me0[1])}"},
		{"Map entry read in place", collectionOf("m1", reflection.SubKindMap, node, node), "parseClone", "m0.set(ctxFn0(me0,i0),ctxFn1(me0,i0))", "m0.set(ctxFn0(me0,i0),ctxFn1(me0,i0))"},
		{"checked Map key", collectionOf("m1", reflection.SubKindMap, str, node), "parseClone", "const mk0=me0[0];if(typeof mk0!=='string')throw ", "const mk0=me0[0];if(typeof mk0!=='string')throw "},
		{"untouched Map value", collectionOf("m1", reflection.SubKindMap, str, anything), "parseClone", "m0.set(mk0,me0[1])", "m0.set(mk0,me0[1])"},
		{"formatted value named once", objectOf("o3", &reflection.RunType{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: short}), "parseClone",
			"const res0=v.a;if(typeof res0!=='string')throw ", "const res0=v.a;if(typeof res0!=='string')throw "},
		{"literal bigint", literalBig, "restoreFromJsonClone", "return BigInt(v) as T_l1;", "return BigInt(v);"},
		{"array item copied as it is", unchecked, "parseClone", "a0[i0]=v[i0] as W_a2", "a0[i0]=v[i0]"},
		{"branded Map", collectionOf("m1", reflection.SubKindMap, brandedStr, brandedBig), "restoreFromJsonClone", "m0.set(me0[0] as T_b1,ctxFn0(me0,e0) as T_b2)", "m0.set(me0[0],ctxFn0(me0,e0))"},
		{"hoisted Map entry", collectionOf("m1", reflection.SubKindMap, brandedStr, brandedBig), "restoreFromJsonClone", "function(me0:W_m1[number],e0:number)", "function(me0,e0)"},
		{"branded bigint", brandedBig, "restoreFromJsonClone", "return BigInt(v) as T_b2;", "return BigInt(v);"},
		{"branded capitalized string", capital, "formatTransform", "slice(1) as T_f2", "slice(1)"},
		{"optional branded slot", optional(brandedStr), "parseClone", "o0=el1 as T_b1", "o0=el1"},
	}
	for _, familyKey := range []string{"restoreFromJsonClone", "parseClone"} {
		rows = append(rows,
			typedBodyRow{"optional slot", optional(date), familyKey, "let o0:T_d1|undefined=undefined;if(0<v.length&&el0!==null){const el1=el0 as W_d1;", "let o0=undefined;if(0<v.length&&el0!==null){const el1=el0;"},
			typedBodyRow{"rest list", rest, familyKey, "const a0:T_d1[]=[];for(let i0=0;i0<v.length;i0++){const el0=v[i0] as W_d1;", "const a0=[];for(let i0=0;i0<v.length;i0++){const el0=v[i0];"},
			typedBodyRow{"Set item", collectionOf("e1", reflection.SubKindSet, date), familyKey, "] as W_d1;", "];"},
			typedBodyRow{"array item", &reflection.RunType{ID: "a1", Kind: reflection.KindArray, Child: date}, familyKey, "const el0=v[i0] as W_d1;", "const el0=v[i0];"},
			typedBodyRow{"index value that may be null", record, familyKey, "=v[k0] as W_un1;", "=v[k0];"})
	}
	expectTypedBodies(t, rows, constants.TypedInputOption)
}

func TestRestoreClone_WritesItsAny(t *testing.T) {
	str, date := &reflection.RunType{ID: "s1", Kind: reflection.KindString}, &reflection.RunType{ID: "d1", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	object := func(id, name string, members ...*reflection.RunType) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral, Children: append([]*reflection.RunType{
			{Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true, Child: date}}, members...)}
	}
	tuple := &reflection.RunType{ID: "t1", Kind: reflection.KindTuple, Children: []*reflection.RunType{{Kind: reflection.KindTupleMember, Optional: true, Child: date}}}
	union := &reflection.RunType{ID: "un1", Kind: reflection.KindUnion, Children: []*reflection.RunType{object("o1", "a"), object("o2", "b")}}
	expectTypedBodies(t, []typedBodyRow{
		{"object", object("o1", "a"), "restoreFromJsonClone", "const r0:T_o1={a:p0};", "const r0={a:p0};"},
		{"object with an index signature", object("o1", "a", &reflection.RunType{Kind: reflection.KindIndexSignature, Index: str, Child: date}), "restoreFromJsonClone", "const r0:any={a:p0};", "const r0={a:p0};"},
		{"merged union object", union, "restoreFromJsonClone", "const r0:any={};", "const r0={};"},
		{"tuple", tuple, "restoreFromJsonClone", "const t0:any[]=[];", "const t0=[];"},
		{"array", &reflection.RunType{ID: "a1", Kind: reflection.KindArray, Child: date}, "restoreFromJsonClone", "const a0:unknown[]=new Array(v.length as number);", "const a0=new Array(v.length);"},
	})
}
