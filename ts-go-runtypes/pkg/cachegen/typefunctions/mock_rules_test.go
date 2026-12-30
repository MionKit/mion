package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func mockHolds(child string, min, max float64) *reflection.ContainsCheck {
	return &reflection.ContainsCheck{Child: makeRef(child), Min: min, Max: max}
}

func mockKeysLike(source, value string) *reflection.PatternPropCheck {
	return &reflection.PatternPropCheck{Source: source, Value: makeRef(value)}
}

// mockRuled puts rules on the first node.
func mockRuled(rules mockRules, nodes ...*reflection.RunType) []*reflection.RunType {
	nodes[0].Contains, nodes[0].PatternProps, nodes[0].PropNames = rules.contains, rules.patterns, rules.names
	return append(mockGraph(nodes...), &reflection.RunType{ID: "str", Kind: reflection.KindString}, &reflection.RunType{ID: "num", Kind: reflection.KindNumber},
		&reflection.RunType{ID: "syms", Kind: reflection.KindArray, Child: makeRef("sym")}, &reflection.RunType{ID: "sym", Kind: reflection.KindSymbol},
		&reflection.RunType{ID: "enum", Kind: reflection.KindEnum})
}

func TestMock_Rules(t *testing.T) {
	for _, row := range []struct {
		name  string
		nodes []*reflection.RunType
		want  string
	}{
		{"boolean[] with one boolean", mockRuled(mockRules{contains: []*reflection.ContainsCheck{mockHolds("boo", 1, -1)}}, mockArrayOf("root", "boo")), "HITP_root(utl){const mockInt=utl.getPureFn('_rt:mockInt');const mockBooleanOf=utl.getPureFn('_rt:mockBooleanOf');const Eq2V_boo=utl.getRT('Eq2V_boo');const mockSamplingError=utl.getPureFn('_rt:mockSamplingError');const mockItemContext=utl.getPureFn('_rt:mockItemContext');function HITP_root(c,v){if(typeof v==='function')return v(c.f.context(c.r));const items0=[];const n0=v?.length??c.o.arrayLength??" + mockListLength + ";const item0=mockItemContext(c);const matched0=[];for(let i0=0;i0<1;i0++){const match0=mockBooleanOf(item0);if(!Eq2V_boo.fn(match0))throw mockSamplingError('Cannot mock contains: the contains child and the items type are contradictory. Supply its values with the `values` option.');matched0.push(match0)};let tries0=0;while((matched0.length>0||items0.length<n0)&&tries0<Math.max(64,(v?.length??0)*32)){if(matched0.length>0){items0.push(...matched0.splice(0,1));continue}tries0++;const filler0=mockBooleanOf(item0,v?.items);if(Eq2V_boo.fn(filler0)&&v?.items===undefined)continue;items0.push(filler0)}if(v)c.f.reached(v,v.length,items0.length);return items0}"},
		{"any[] with one boolean", mockRuled(mockRules{contains: []*reflection.ContainsCheck{mockHolds("boo", 1, -1)}}, mockArrayOf("root", "any")), "HITP_root(utl){const mockInt=utl.getPureFn('_rt:mockInt');const ctxFn0=function(item0){const pool0=item0.o.anyValuesList??item0.d.anyValuesList;return pool0[mockInt(item0.r,0,pool0.length-1)]};const mockBooleanOf=utl.getPureFn('_rt:mockBooleanOf');const Eq2V_boo=utl.getRT('Eq2V_boo');const mockItemContext=utl.getPureFn('_rt:mockItemContext');function HITP_root(c,v){if(typeof v==='function')return v(c.f.context(c.r));const items0=[];const n0=v?.length??c.o.arrayLength??" + mockListLength + ";const item0=mockItemContext(c);const matched0=[];for(let i0=0;i0<1;i0++){const match0=mockBooleanOf(item0);matched0.push(match0)};let tries0=0;while((matched0.length>0||items0.length<n0)&&tries0<Math.max(64,(v?.length??0)*32)){if(matched0.length>0){items0.push(...matched0.splice(0,1));continue}tries0++;const filler0=typeof v?.items==='function'?v.items(item0.f.context(item0.r)):ctxFn0(item0);if(Eq2V_boo.fn(filler0)&&v?.items===undefined)continue;items0.push(filler0)}if(v)c.f.reached(v,v.length,items0.length);return items0}"},
		{"string[] with a number", mockRuled(mockRules{contains: []*reflection.ContainsCheck{mockHolds("num", 1, -1)}}, mockArrayOf("root", "str")), "HITP_root(utl){const mockInt=utl.getPureFn('_rt:mockInt');const mockStringOf=utl.getPureFn('_rt:mockStringOf');const mockNumberOf=utl.getPureFn('_rt:mockNumberOf');const mockSamplingError=utl.getPureFn('_rt:mockSamplingError');const mockItemContext=utl.getPureFn('_rt:mockItemContext');function HITP_root(c,v){if(typeof v==='function')return v(c.f.context(c.r));const items0=[];const n0=v?.length??c.o.arrayLength??" + mockListLength + ";const item0=mockItemContext(c);const matched0=[];for(let i0=0;i0<1;i0++){void(mockNumberOf(item0));throw mockSamplingError('Cannot mock contains: the contains child and the items type are contradictory. Supply its values with the `values` option.')};let tries0=0;while((matched0.length>0||items0.length<n0)&&tries0<Math.max(64,(v?.length??0)*32)){if(matched0.length>0){items0.push(...matched0.splice(0,1));continue}tries0++;const filler0=mockStringOf(item0,v?.items);items0.push(filler0)}if(v)c.f.reached(v,v.length,items0.length);return items0}"},
		{"string[] with never, not needed", mockRuled(mockRules{contains: []*reflection.ContainsCheck{mockHolds("nvr", 0, 0)}}, mockArrayOf("root", "str")), "HITP_root(utl){const mockInt=utl.getPureFn('_rt:mockInt');const mockStringOf=utl.getPureFn('_rt:mockStringOf');const mockItemContext=utl.getPureFn('_rt:mockItemContext');function HITP_root(c,v){if(typeof v==='function')return v(c.f.context(c.r));const items0=[];const n0=v?.length??c.o.arrayLength??" + mockListLength + ";const item0=mockItemContext(c);let tries0=0;while(items0.length<n0&&tries0<Math.max(64,(v?.length??0)*32)){tries0++;const filler0=mockStringOf(item0,v?.items);items0.push(filler0)}if(v)c.f.reached(v,v.length,items0.length);return items0}"},
		{"never[] with one boolean", mockRuled(mockRules{contains: []*reflection.ContainsCheck{mockHolds("boo", 1, -1)}}, mockArrayOf("root", "nvr")), "HITP_root(utl){const mockInt=utl.getPureFn('_rt:mockInt');const ctxFn0=function(){throw new Error('Cannot mock never type.')};const mockBooleanOf=utl.getPureFn('_rt:mockBooleanOf');const mockSamplingError=utl.getPureFn('_rt:mockSamplingError');const Eq2V_boo=utl.getRT('Eq2V_boo');const mockItemContext=utl.getPureFn('_rt:mockItemContext');function HITP_root(c,v){if(typeof v==='function')return v(c.f.context(c.r));const items0=[];v?.length??c.o.arrayLength??" + mockListLength + ";const item0=mockItemContext(c);const matched0=[];for(let i0=0;i0<1;i0++){void(mockBooleanOf(item0));throw mockSamplingError('Cannot mock contains: the contains child and the items type are contradictory. Supply its values with the `values` option.')};let tries0=0;while((matched0.length>0||items0.length<0)&&tries0<Math.max(64,(v?.length??0)*32)){if(matched0.length>0){items0.push(...matched0.splice(0,1));continue}tries0++;const filler0=v?.items===undefined?ctxFn0():c.f.impossible(0);if(Eq2V_boo.fn(filler0)&&v?.items===undefined)continue;items0.push(filler0)}if(v)c.f.reached(v,v.length,items0.length);return items0}"},
		{"boolean[], '^0' a null", mockRuled(mockRules{patterns: []*reflection.PatternPropCheck{mockKeysLike("^0", "nul")}}, mockArrayOf("root", "boo")), `HITP_root(utl){const mockInt=utl.getPureFn('_rt:mockInt');const re0=new RegExp("^0");const mockTryOther=utl.getPureFn('_rt:mockTryOther');const mockBooleanOf=utl.getPureFn('_rt:mockBooleanOf');const fit0=function(k,call0){const is0=re0.test(k);if(is0)for(let attempt0=0;attempt0<16;attempt0++)try{void(null)}catch(e){mockTryOther(e);break}for(let attempt1=0;attempt1<16;attempt1++)try{const value1=mockBooleanOf(call0);if(!is0)return{value:value1}}catch(e){if(!is0)throw e;mockTryOther(e);break}return undefined};const fitNamed0=function(k,call1,part0,held0){for(let attempt2=0;attempt2<(held0&&typeof part0==='function'?1:16);attempt2++){const value2=held0&&attempt2<1?held0.value:mockBooleanOf(call1,part0);if(!re0.test(k))return{value:value2}}return undefined};const mockItemContext=utl.getPureFn('_rt:mockItemContext');function HITP_root(c,v){if(typeof v==='function')return v(c.f.context(c.r));const items0=[];const n0=v?.length??c.o.arrayLength??` + mockListLength + ";const item0=mockItemContext(c);for(let i0=0;i0<n0;i0++){const found0=v?.items===undefined?fit0(String(i0),item0):fitNamed0(String(i0),item0,v?.items);if(found0===undefined){break}items0.push(found0.value)}if(v)c.f.reached(v,v.length,items0.length);return items0}"},
		{"any[], '^0' a boolean", mockRuled(mockRules{patterns: []*reflection.PatternPropCheck{mockKeysLike("^0", "boo")}}, mockArrayOf("root", "any")), `HITP_root(utl){const mockInt=utl.getPureFn('_rt:mockInt');const re0=new RegExp("^0");const mockBooleanOf=utl.getPureFn('_rt:mockBooleanOf');const mockTryOther=utl.getPureFn('_rt:mockTryOther');const ctxFn0=function(call0){const pool0=call0.o.anyValuesList??call0.d.anyValuesList;return pool0[mockInt(call0.r,0,pool0.length-1)]};const Eq2V_boo=utl.getRT('Eq2V_boo');const fit0=function(k,call0){const is0=re0.test(k);if(is0)for(let attempt0=0;attempt0<16;attempt0++)try{const value0=mockBooleanOf(call0);return{value:value0}}catch(e){mockTryOther(e);break}for(let attempt1=0;attempt1<16;attempt1++)try{const value1=ctxFn0(call0);if(!is0||Eq2V_boo.fn(value1))return{value:value1}}catch(e){if(!is0)throw e;mockTryOther(e);break}return undefined};const ctxFn1=function(call1){const pool1=call1.o.anyValuesList??call1.d.anyValuesList;return pool1[mockInt(call1.r,0,pool1.length-1)]};const fitNamed0=function(k,call1,part0,held0){for(let attempt2=0;attempt2<(held0&&typeof part0==='function'?1:16);attempt2++){const value2=held0&&attempt2<1?held0.value:typeof part0==='function'?part0(call1.f.context(call1.r)):ctxFn1(call1);if(!re0.test(k)||Eq2V_boo.fn(value2))return{value:value2}}return undefined};const mockItemContext=utl.getPureFn('_rt:mockItemContext');function HITP_root(c,v){if(typeof v==='function')return v(c.f.context(c.r));const items0=[];const n0=v?.length??c.o.arrayLength??` + mockListLength + ";const item0=mockItemContext(c);for(let i0=0;i0<n0;i0++){const found0=v?.items===undefined?fit0(String(i0),item0):fitNamed0(String(i0),item0,v?.items);if(found0===undefined){break}items0.push(found0.value)}if(v)c.f.reached(v,v.length,items0.length);return items0}"},
		{"boolean[] with string names", mockRuled(mockRules{names: []*reflection.RunType{makeRef("str")}}, mockArrayOf("root", "boo")), "HITP_root(utl){const mockInt=utl.getPureFn('_rt:mockInt');const mockBooleanOf=utl.getPureFn('_rt:mockBooleanOf');const mockItemContext=utl.getPureFn('_rt:mockItemContext');const Eq2V_str=utl.getRT('Eq2V_str');function HITP_root(c,v){if(typeof v==='function')return v(c.f.context(c.r));const items0=[];const n0=v?.length??c.o.arrayLength??" + mockListLength + ";const item0=mockItemContext(c);for(let i0=0;i0<n0;i0++){if(!Eq2V_str.fn(String(i0))){break}items0.push(mockBooleanOf(item0,v?.items))}if(v)c.f.reached(v,v.length,items0.length);return items0}"},
		{"boolean[] with never as name", mockRuled(mockRules{names: []*reflection.RunType{makeRef("nvr")}}, mockArrayOf("root", "boo")), "HITP_root(utl){const mockInt=utl.getPureFn('_rt:mockInt');const mockBooleanOf=utl.getPureFn('_rt:mockBooleanOf');const mockItemContext=utl.getPureFn('_rt:mockItemContext');function HITP_root(c,v){if(typeof v==='function')return v(c.f.context(c.r));const items0=[];const n0=v?.length??c.o.arrayLength??" + mockListLength + ";const item0=mockItemContext(c);for(let i0=0;i0<n0;i0++){if(!false){break}items0.push(mockBooleanOf(item0,v?.items))}if(v)c.f.reached(v,v.length,items0.length);return items0}"},
		{"[boolean] with one boolean", mockRuled(mockRules{contains: []*reflection.ContainsCheck{mockHolds("boo", 1, -1)}}, mockTupleOf("root", "boo")...), "HITP_root(utl){const mockBooleanOf=utl.getPureFn('_rt:mockBooleanOf');const mockSlotContext=utl.getPureFn('_rt:mockSlotContext');const mockSamplingError=utl.getPureFn('_rt:mockSamplingError');function HITP_root(c,v){if(typeof v==='function')return v(c.f.context(c.r));const slot0=mockSlotContext(c,0);let items0=[mockBooleanOf(slot0,v?.['0'])];throw mockSamplingError('Cannot mock contains over a tuple (prefixItems) base. Supply its values with the `values` option.')}"},
		{"[any] with at most 1 boolean", mockRuled(mockRules{contains: []*reflection.ContainsCheck{mockHolds("boo", 0, 1)}}, mockTupleOf("root", "any")...), "HITP_root(utl){const mockInt=utl.getPureFn('_rt:mockInt');const ctxFn0=function(slot0){const pool0=slot0.o.anyValuesList??slot0.d.anyValuesList;return pool0[mockInt(slot0.r,0,pool0.length-1)]};const mockSlotContext=utl.getPureFn('_rt:mockSlotContext');const Eq2V_boo=utl.getRT('Eq2V_boo');const mockSamplingError=utl.getPureFn('_rt:mockSamplingError');function HITP_root(c,v){if(typeof v==='function')return v(c.f.context(c.r));const slot0=mockSlotContext(c,0);let items0=[typeof v?.['0']==='function'?v['0'](slot0.f.context(slot0.r)):ctxFn0(slot0)];const filled0=items0;if(filled0.filter((item0)=>Eq2V_boo.fn(item0)).length>1)throw mockSamplingError('Cannot mock contains over a tuple (prefixItems) base. Supply its values with the `values` option.');return filled0}"},
		{"{a?: any}, '^a' a boolean", mockRuled(mockRules{patterns: []*reflection.PatternPropCheck{mockKeysLike("^a", "boo")}}, mockObjectOf("root", mockMember{name: "a?", item: "any"})...), "HITP_root(utl){const mockIsAbsent=utl.getPureFn('_rt:mockIsAbsent');const mockInt=utl.getPureFn('_rt:mockInt');const ctxFn0=function(c){const pool0=c.o.anyValuesList??c.d.anyValuesList;return pool0[mockInt(c.r,0,pool0.length-1)]};const mockItemContext=utl.getPureFn('_rt:mockItemContext');const mockKeyOrder=utl.getPureFn('_rt:mockKeyOrder');const re0=new RegExp(\"^a\");const mockBooleanOf=utl.getPureFn('_rt:mockBooleanOf');const mockTryOther=utl.getPureFn('_rt:mockTryOther');const ctxFn1=function(call0){const pool1=call0.o.anyValuesList??call0.d.anyValuesList;return pool1[mockInt(call0.r,0,pool1.length-1)]};const Eq2V_boo=utl.getRT('Eq2V_boo');const fit0=function(k,call0){const is0=re0.test(k);if(is0)for(let attempt0=0;attempt0<16;attempt0++)try{const value0=mockBooleanOf(call0);return{value:value0}}catch(e){mockTryOther(e);break}for(let attempt1=0;attempt1<16;attempt1++)try{const value1=ctxFn1(call0);if(!is0||Eq2V_boo.fn(value1))return{value:value1}}catch(e){if(!is0)throw e;mockTryOther(e);break}return undefined};const ctxFn2=function(call1){const pool2=call1.o.anyValuesList??call1.d.anyValuesList;return pool2[mockInt(call1.r,0,pool2.length-1)]};const fitNamed0=function(k,call1,part0,held0){for(let attempt2=0;attempt2<(held0&&typeof part0==='function'?1:16);attempt2++){const value2=held0&&attempt2<1?held0.value:(typeof part0==='function'?part0(call1.f.context(call1.r)):ctxFn2(call1));if(!re0.test(k)||Eq2V_boo.fn(value2))return{value:value2}}return undefined};const mockSamplingError=utl.getPureFn('_rt:mockSamplingError');const fit1=function(k,call2){const is1=re0.test(k);if(is1)return{value:mockBooleanOf(call2)};return undefined};function HITP_root(c,v){if(typeof v==='function')return v(c.f.context(c.r));const record0={a:typeof v?.a==='function'?v.a(c.f.context(c.r)):v?.a===undefined&&mockIsAbsent(c.o,c.r.float(),'a')?undefined:ctxFn0(c)};const indexed0={};const redraw0=mockItemContext({...c,itemLevel:c.itemLevel-1});for(const key0 of mockKeyOrder(Object.keys(record0),Object.keys(indexed0))){if(!re0.test(key0))continue;switch(key0){case 'a':{if(record0.a===undefined){delete record0.a;continue}const found0=v?.a===undefined?fit0(key0,redraw0):fitNamed0(key0,redraw0,v?.a,{value:record0.a});if(found0===undefined){if(v?.a!==undefined&&record0.a!==undefined)throw mockSamplingError('Cannot mock a constrained child (no value found for property \\'a\\' that fits patternProperties and its own type). Supply its values with the `values` option, so that they satisfy it.');delete record0.a}else record0.a=found0.value;continue}}const found0=fit1(key0,redraw0);if(found0===undefined)delete indexed0[key0];else indexed0[key0]=found0.value}for(const key1 of Object.keys(indexed0))Reflect.set(record0,key1,indexed0[key1]);return record0}"},
		{"{a: boolean} with never as name", mockRuled(mockRules{names: []*reflection.RunType{makeRef("nvr")}}, mockObjectOf("root", mockMember{name: "a", item: "boo"})...), `HITP_root(utl){const mockBooleanOf=utl.getPureFn('_rt:mockBooleanOf');const mockKeyOrder=utl.getPureFn('_rt:mockKeyOrder');const mockSamplingError=utl.getPureFn('_rt:mockSamplingError');function HITP_root(c,v){if(typeof v==='function')return v(c.f.context(c.r));const record0={a:mockBooleanOf(c,v?.a)};for(const key0 of mockKeyOrder(Object.keys(record0),[])){switch(key0){case 'a':throw mockSamplingError('Cannot mock a constrained child (closed or propertyNames refuses property \'a\').');continue}}return record0}`},
		{"Record<string, boolean> with string names", mockRuled(mockRules{names: []*reflection.RunType{makeRef("str")}}, mockObjectOf("root", mockMember{item: "boo", change: mockIndexed("str")})...), "HITP_root(utl){const mockInt=utl.getPureFn('_rt:mockInt');const mockBooleanOf=utl.getPureFn('_rt:mockBooleanOf');const mockItemContext=utl.getPureFn('_rt:mockItemContext');const mockStringOf=utl.getPureFn('_rt:mockStringOf');const Eq2V_str=utl.getRT('Eq2V_str');function HITP_root(c,v){if(typeof v==='function')return v(c.f.context(c.r));const indexed0={};const n0=" + mockListLength + ";const item0=mockItemContext(c);for(let i0=0;i0<n0;i0++){indexed0['key'+i0]=mockBooleanOf(item0)};for(const key0 of Object.keys(indexed0)){const held0=indexed0[key0];delete indexed0[key0];for(let attempt0=0;attempt0<8;attempt0++){const drawn0=mockStringOf(c);if(typeof drawn0==='string'){const key1=drawn0;if(!(key1 in indexed0)&&Eq2V_str.fn(key1)){indexed0[key1]=held0;break}}}}return indexed0}"},
	} {
		if got := mockContainerEntry(t, row.nodes, RenderOpts{EmitMode: constants.EmitFunctions}); got != row.want {
			t.Errorf("%s:\n got %s\nwant %s", row.name, got, row.want)
		}
		typed := mockContainerEntry(t, row.nodes, RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()})
		if word := untypedWord.FindString(strings.ReplaceAll(typed, "(v:unknown)=>v is", "")); word != "" {
			t.Errorf("%s: %s in %s", row.name, word, typed)
		}
	}
}

func TestMockTypeof(t *testing.T) {
	kinds := map[string][]reflection.ReflectionKind{
		"string":  {reflection.KindString, reflection.KindTemplateLiteral},
		"number":  {reflection.KindNumber},
		"boolean": {reflection.KindBoolean},
		"bigint":  {reflection.KindBigInt},
		"null":    {reflection.KindNull},
		"object":  {reflection.KindArray, reflection.KindTuple, reflection.KindObjectLiteral, reflection.KindClass},
	}
	want := map[reflection.ReflectionKind]string{}
	for answer, list := range kinds {
		for _, kind := range list {
			want[kind] = answer
		}
	}
	for kind := reflection.KindRef; kind < reflection.NumKinds; kind++ {
		if got := mockTypeof(&reflection.RunType{Kind: kind}); got != want[kind] {
			t.Errorf("kind %v: got %q, want %q", kind, got, want[kind])
		}
	}
	literals := []struct {
		literal any
		flags   []string
		want    string
	}{{"a", nil, "string"}, {1.0, nil, "number"}, {int64(1), nil, "number"}, {true, nil, "boolean"}, {"1", []string{"bigint"}, "bigint"}, {"tag", []string{"symbol"}, ""}, {map[string]any{}, nil, ""}}
	for _, row := range literals {
		if got := mockTypeof(&reflection.RunType{Kind: reflection.KindLiteral, Literal: row.literal, Flags: row.flags}); got != row.want {
			t.Errorf("literal %v %v: got %q, want %q", row.literal, row.flags, got, row.want)
		}
	}
}

// A matched value that must become one of another object type, and one that no native program can turn.
func TestMock_RuleValueOfAnotherType(t *testing.T) {
	set := func(id, item string) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindClass, SubKind: reflection.SubKindSet, TypeName: "Set",
			Arguments: []*reflection.RunType{{Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Child: makeRef(item)}}}
	}
	one := func(child string) mockRules {
		return mockRules{contains: []*reflection.ContainsCheck{mockHolds(child, 1, -1)}}
	}
	with := func(nodes []*reflection.RunType, more ...*reflection.RunType) []*reflection.RunType {
		return append(nodes, more...)
	}
	left := mockObjectOf("left", mockMember{name: "a?", item: "boo"})
	right := mockObjectOf("right", mockMember{name: "a?", item: "str"})
	either := &reflection.RunType{ID: "either", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("boo"), makeRef("left")}}
	const narrowed, collection = "value-of-another-object-type", "value-of-another-collection-type"
	for _, row := range []struct {
		name  string
		nodes []*reflection.RunType
		fixed []string
		want  string
	}{
		{"the same type", with(mockRuled(one("left"), mockArrayOf("root", "left")), left...), nil, "const match0="},
		{"an arm of the item type", with(mockRuled(one("left"), mockArrayOf("root", "either")), append(left, either)...), nil, "const match0="},
		{"an item type that takes all", with(mockRuled(one("left"), mockArrayOf("root", "all")), append(left, &reflection.RunType{ID: "all", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("any"), makeRef("boo")}})...), nil, "mockNarrow(drawn0,Eq2V_"},
		{"another object", with(mockRuled(one("right"), mockArrayOf("root", "left")), append(left, right...)...), nil, "mockNarrow(drawn0,Eq2V_"},
		{"another object, fixed", with(mockRuled(one("right"), mockArrayOf("root", "left")), append(left, right...)...), []string{narrowed}, "const match0="},
		{"another Set", with(mockRuled(one("sb"), mockArrayOf("root", "sa")), set("sa", "str"), set("sb", "boo")), nil, mockGapConversion.what},
		{"another Set, fixed", with(mockRuled(one("sb"), mockArrayOf("root", "sa")), set("sa", "str"), set("sb", "boo")), []string{collection}, "mockNarrow(drawn0,Eq2V_sa.fn)"},
		{"another member", with(mockRuled(one("right"), set("root", "left")), append(left, right...)...), nil, mockGapConversion.what},
	} {
		text := mockContainerEntry(t, row.nodes, RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile().WithFixed(row.fixed...)})
		if !strings.Contains(text, row.want) {
			t.Errorf("%s: no %q in %q", row.name, row.want, text)
		}
		if narrows := strings.Contains(row.want, "mockNarrow"); narrows != strings.Contains(text, "mockNarrow(") {
			t.Errorf("%s: want mockNarrow %v in %q", row.name, narrows, text)
		}
		if word := untypedWord.FindString(strings.ReplaceAll(text, "(v:unknown)=>v is", "")); word != "" {
			t.Errorf("%s: %s in %q", row.name, word, text)
		}
		if untyped := mockContainerEntry(t, row.nodes, RenderOpts{EmitMode: constants.EmitFunctions}); !strings.Contains(untyped, "const match0=") {
			t.Errorf("%s: no match in %q", row.name, untyped)
		}
	}
}
