package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// TestIsInheritedPropertyName_EveryObjectPrototypeMember: `__proto__` is dropped as a member, so it is not inherited.
func TestIsInheritedPropertyName_EveryObjectPrototypeMember(t *testing.T) {
	inherited := []string{
		"__defineGetter__", "__defineSetter__", "__lookupGetter__", "__lookupSetter__", "constructor", "hasOwnProperty",
		"isPrototypeOf", "propertyIsEnumerable", "toLocaleString", "toString", "valueOf",
	}
	for _, name := range inherited {
		if !isInheritedPropertyName(name) {
			t.Errorf("%s: an absent key reads Object.prototype.%s, so it needs the own-key test", name, name)
		}
	}
	for _, name := range []string{"__proto__", "prototype", "name", "length", "a"} {
		if isInheritedPropertyName(name) {
			t.Errorf("%s: not an Object.prototype member read through `({})`", name)
		}
	}
}

const ownConstructorRead = "Object.prototype.propertyIsEnumerable.call(v,'constructor')?v.constructor:undefined"

// inheritedNamesTypes declares `constructor`, which every object inherits, and the ordinary name `held`.
func inheritedNamesTypes() map[string]*reflection.RunType {
	return map[string]*reflection.RunType{
		"any":   {ID: "any", Kind: reflection.KindAny},
		"num":   {ID: "num", Kind: reflection.KindNumber},
		"la":    {ID: "la", Kind: reflection.KindLiteral, Literal: "a"},
		"lb":    {ID: "lb", Kind: reflection.KindLiteral, Literal: "b"},
		"pCtor": makeProp("pCtor", "constructor", "any", false),
		"pA":    makeProp("pA", "a", "num", false),
		"pKa":   makeProp("pKa", "k", "la", false),
		"pKb":   makeProp("pKb", "k", "lb", false),
		"obj":   objectOf("obj", makeRef("pCtor"), makeRef("pA")),
		"ma":    objectOf("ma", makeRef("pKa"), makeRef("pCtor")),
		"mb":    objectOf("mb", makeRef("pKb"), makeRef("pCtor")),
		"pHeld": makeProp("pHeld", "held", "any", false),
		"named": objectOf("named", makeRef("pHeld"), makeRef("pA")),
		"both":  {ID: "both", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("ma"), makeRef("mb")}},
	}
}

func restoreBody(types map[string]*reflection.RunType, id, tag string, emitter Emitter, typed bool) compiledText {
	walker := NewWalker(types[id], "x_"+id, emitter)
	walker.RefTable, walker.FamilyTag = types, tag
	if typed {
		walker = newTypedWireTestWalker(types[id], tag, emitter, types)
		walker.Profile = scriptcProfile()
	}
	return compileText(walker)
}

func TestRestore_RequiredAnyInheritedNameReadsOwnKey(t *testing.T) {
	for _, tc := range []struct {
		name, tag, id, want string
		emitter             Emitter
		typed               bool
	}{
		{"clone", "rjs", "obj", "const r0={constructor:" + ownConstructorRead + ",a:v.a};", RestoreFromJsonCloneEmitter{}, false},
		{"compact", "cjr", "obj", "const r0={constructor:" + ownConstructorRead + ",a:v.a};", CompactFromJsonEmitter{}, false},
		{"clone ordinary name", "rjs", "named", "const r0={held:v.held,a:v.a};", RestoreFromJsonCloneEmitter{}, false},
		{"compact ordinary name", "cjr", "named", "const r0={held:v.held,a:v.a};", CompactFromJsonEmitter{}, false},
		{"clone union", "rjs", "both", "r0.constructor=" + ownConstructorRead + ";", RestoreFromJsonCloneEmitter{}, false},
		{"typed clone", "rjs", "obj", "return {constructor:" + ownConstructorRead + ",a:v.a}", RestoreFromJsonCloneEmitter{}, true},
		{"typed compact", "cjr", "obj", "return {constructor:" + ownConstructorRead + ",a:v.a}", CompactFromJsonEmitter{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			types := inheritedNamesTypes()
			if js := restoreBody(types, tc.id, tc.tag, tc.emitter, tc.typed).inner.js; !strings.Contains(js, tc.want) {
				t.Errorf("want %q in:\n%s", tc.want, js)
			}
		})
	}
}

func TestOptionalInheritedName_WrittenOnlyFromAnOwnKey(t *testing.T) {
	types := inheritedNamesTypes()
	types["fn"] = &reflection.RunType{ID: "fn", Kind: reflection.KindFunction}
	types["pOptFn"] = makeProp("pOptFn", "valueOf", "fn", true)
	types["pMethod"] = &reflection.RunType{ID: "pMethod", Kind: reflection.KindMethodSignature, Name: "toString", IsSafeName: true, Optional: true}
	types["pOptAny"] = makeProp("pOptAny", "toString", "any", true)
	types["shares"] = objectOf("shares", makeRef("pOptFn"), makeRef("pMethod"), makeRef("pA"))
	types["point"] = &reflection.RunType{ID: "point", Kind: reflection.KindClass, TypeName: "Point", Children: []*reflection.RunType{makeRef("pOptAny"), makeRef("pA")}}
	own := "if(Object.prototype.propertyIsEnumerable.call(v,"
	for _, tc := range []struct {
		name, id string
		emitter  Emitter
		want     []string
	}{
		{"remove unknown keys", "shares", RemoveUnknownKeysEmitter{}, []string{own + "'valueOf')&&v.valueOf!==undefined)", own + "'toString')&&v.toString!==undefined)"}},
		{"class rebuild", "point", RestoreFromJsonEmitter{}, []string{own + "'toString')&&v.toString!==undefined)ci0.toString=v.toString;", "if(v.a!==undefined)ci0.a=v.a;"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			js := restoreBody(types, tc.id, "", tc.emitter, false).inner.js
			for _, want := range tc.want {
				if !strings.Contains(js, want) {
					t.Errorf("want %q in:\n%s", want, js)
				}
			}
		})
	}
}

// A required slot has no absent marker: a dropped value is `null`, as for any other name.
func TestCompact_RequiredInheritedNameIsAPlainSlot(t *testing.T) {
	types := inheritedNamesTypes()
	types["pStr"] = makeProp("pStr", "toString", "num", false)
	types["req"] = objectOf("req", makeRef("pStr"), makeRef("pA"))
	compile := func(tag string, emitter Emitter, typed bool) printedText {
		walker := NewWalker(types["req"], tag+"_req", emitter)
		walker.RefTable, walker.FamilyTag = types, tag
		if typed {
			walker = newTypedWireTestWalker(types["req"], tag, emitter, types)
		}
		return compileText(walker).inner
	}
	if js := compile("cj", CompactForJsonEmitter{}, false).js; !strings.Contains(js, "return [v.toString,v.a]") {
		t.Errorf("the writer must not test or mark the slot:\n%s", js)
	}
	for tag, emitter := range map[string]Emitter{"cjr": CompactFromJsonEmitter{}, "prc": ParseEmitter{strategy: parseStrategyCompact}} {
		if ts := compile(tag, emitter, true).ts; !strings.Contains(ts, "):T_req{") || !strings.Contains(ts, "return {toString:v[0],a:v[1]}") || strings.Contains(ts, ":any") {
			t.Errorf("%s: the typed reader must build T_req:\n%s", tag, ts)
		}
	}
}

// restoredNamesTypes pairs each type declaring the inherited `toString` with a twin declaring the ordinary `held`.
func restoredNamesTypes() map[string]*reflection.RunType {
	types := inheritedNamesTypes()
	types["date"] = &reflection.RunType{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	types["undefined"] = &reflection.RunType{ID: "undefined", Kind: reflection.KindUndefined}
	types["maybe"] = &reflection.RunType{ID: "maybe", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("num"), makeRef("undefined")}}
	types["pAnyC"] = makeProp("pAnyC", "c", "any", false)
	types["anyC"] = objectOf("anyC", makeRef("pAnyC"))
	types["pB"] = makeProp("pB", "b", "num", false)
	types["justA"] = objectOf("justA", makeRef("pA"))
	types["armB"] = objectOf("armB", makeRef("pKb"), makeRef("pA"))
	for prefix, name := range map[string]string{"inherited": "toString", "ordinary": "held"} {
		for suffix, child := range map[string]string{"Num": "num", "Date": "date"} {
			types["p"+prefix+suffix] = makeProp("p"+prefix+suffix, name, child, true)
			types[prefix+suffix] = objectOf(prefix+suffix, makeRef("p"+prefix+suffix), makeRef("pA"))
		}
		types["p"+prefix+"Maybe"] = makeProp("p"+prefix+"Maybe", name, "maybe", false)
		types[prefix+"Maybe"] = objectOf(prefix+"Maybe", makeRef("p"+prefix+"Maybe"), makeRef("pA"))
		types["p"+prefix+"Late"] = makeProp("p"+prefix+"Late", name, "num", true)
		types["wide"+prefix] = objectOf("wide"+prefix, makeRef("pA"), makeRef("pB"), makeRef("p"+prefix+"Late"))
		types[prefix+"Subset"] = &reflection.RunType{ID: prefix + "Subset", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("justA"), makeRef("wide" + prefix)}}
		types["only"+prefix] = objectOf("only"+prefix, makeRef("p"+prefix+"Late"))
		types[prefix+"AnyFirst"] = &reflection.RunType{ID: prefix + "AnyFirst", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("anyC"), makeRef("only" + prefix)}}
		types[prefix+"Arm"] = objectOf(prefix+"Arm", makeRef("pKa"), makeRef("p"+prefix+"Num"))
		types[prefix+"Union"] = &reflection.RunType{ID: prefix + "Union", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef(prefix + "Arm"), makeRef("armB")}}
	}
	return types
}

const (
	ownToStringTest = "Object.prototype.propertyIsEnumerable.call(v,'toString')"
	ownToStringRead = ownToStringTest + "?v.toString:undefined"
)

// TestRestore_InheritedNameNeverReadsTheInheritedFunction: a missing key is written as an own `undefined`.
func TestRestore_InheritedNameNeverReadsTheInheritedFunction(t *testing.T) {
	parseCompact := ParseEmitter{strategy: parseStrategyCompact}
	for _, tc := range []struct {
		name, tag, id, want string
		emitter             Emitter
		typed               bool
	}{
		{"mutate", "rj", "inheritedNum", "{v.toString=" + ownToStringRead + ";return v}", RestoreFromJsonEmitter{}, false},
		{"mutate with work", "rj", "inheritedDate", "{if(" + ownToStringTest + "){v.toString=typeof v.toString==='string'?new Date(v.toString):v.toString}else v.toString=undefined;return v}", RestoreFromJsonEmitter{}, false},
		{"mutate required", "rj", "inheritedMaybe", "{v.toString=" + ownToStringRead + ";if(v.toString===null){v.toString=undefined}return v}", RestoreFromJsonEmitter{}, false},
		{"mutate union", "rj", "inheritedUnion", "if(!" + ownToStringTest + "&&v.k==='a')v.toString=undefined", RestoreFromJsonEmitter{}, false},
		{"mutate untagged union", "rj", "inheritedSubset", "if(!" + ownToStringTest + "&&!(typeof v.a==='number'&&!(v.b!==undefined))&&(typeof v.a==='number'&&typeof v.b==='number'&&(!" + ownToStringTest + "||typeof v.toString==='number')))v.toString=undefined", RestoreFromJsonEmitter{}, false},
		{"parse mutate untagged union", "p", "inheritedSubset", "if(fit1&&fit0){if(!" + ownToStringTest + ")v.toString=undefined}", ParseEmitter{strategy: parseStrategyMutate}, false},
		{"clone any beside", "rjs", "inheritedAnyFirst", "&&(" + ownToStringTest + "||" + ownToStringTest + ")))r0.c=undefined;", RestoreFromJsonCloneEmitter{}, false},
		{"parse untagged union", "p", "inheritedSubset", "if(kept0!==undefined){if(fit0&&!('b' in kept0)&&!(Object.prototype.propertyIsEnumerable.call(kept0,'toString')&&kept0.toString!==undefined)){delete kept0.toString}v=kept0", ParseEmitter{}, false},
		{"clone", "rjs", "inheritedNum", "const r0={toString:" + ownToStringRead + ",a:v.a};", RestoreFromJsonCloneEmitter{}, false},
		{"clone with work", "rjs", "inheritedDate", "let p0=" + ownToStringRead + ";if(p0!==undefined){p0=typeof p0==='string'?new Date(p0):p0}const r0={toString:p0,a:v.a};", RestoreFromJsonCloneEmitter{}, false},
		{"clone required", "rjs", "inheritedMaybe", "let p0=" + ownToStringRead + ";if(p0===null){p0=undefined}const r0={toString:p0,a:v.a};", RestoreFromJsonCloneEmitter{}, false},
		{"clone union", "rjs", "inheritedUnion", "if(" + ownToStringTest + "){r0.toString=v.toString}else if(v.k==='a')r0.toString=undefined;", RestoreFromJsonCloneEmitter{}, false},
		{"typed clone", "rjs", "inheritedNum", "return {toString:" + ownToStringRead + ",a:v.a} as T_inheritedNum}", RestoreFromJsonCloneEmitter{}, true},
		{"typed clone with work", "rjs", "inheritedDate", "const el0=" + ownToStringRead + ";return {toString:el0===undefined?undefined:ctxFn0(el0),a:v.a} as T_inheritedDate}", RestoreFromJsonCloneEmitter{}, true},
		{"compact", "cjr", "inheritedNum", "const r0={toString:v[0]===null?undefined:v[0],a:v[1]};", CompactFromJsonEmitter{}, false},
		{"compact with work", "cjr", "inheritedDate", "let p0=v[0]===0?undefined:v[0];if(p0!==undefined){p0=typeof p0==='string'?new Date(p0):p0}const r0={toString:p0,a:v[1]};", CompactFromJsonEmitter{}, false},
		{"compact union", "cjr", "inheritedUnion", "{r0.toString=v[1]}else if(v[0]==='a')r0.toString=undefined;", CompactFromJsonEmitter{}, false},
		// The typeof tests come last: TypeScript refuses to compare a slot they narrowed with its marker.
		{"typed compact untagged union", "cjr", "inheritedSubset", "else if(!(typeof u0[0]==='number'&&!(u0[1]!==undefined&&u0[1]!==null))&&(typeof u0[0]==='number'", CompactFromJsonEmitter{}, true},
		{"typed compact", "cjr", "inheritedNum", "return {toString:v[0]===null?undefined:v[0],a:v[1]} as T_inheritedNum}", CompactFromJsonEmitter{}, true},
		{"parse", "p", "inheritedNum", "let el0=" + ownToStringRead + ";if(el0!==undefined){if(!Number.isFinite(el0))throw utl.invalid('number','$.toString',utl.kindOf(el0))}r0.toString=el0;", ParseEmitter{}, false},
		{"parse compact", "prc", "inheritedNum", "const r0={toString:el0,a:el1};", parseCompact, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if ts := restoreBody(restoredNamesTypes(), tc.id, tc.tag, tc.emitter, tc.typed).inner.ts; !strings.Contains(ts, tc.want) {
				t.Errorf("want %q in:\n%s", tc.want, ts)
			}
		})
	}
}

func TestRestore_OrdinaryOptionalNameStaysMissing(t *testing.T) {
	for _, tc := range []struct {
		name, tag, id, want string
		emitter             Emitter
	}{
		{"mutate with work", "rj", "ordinaryDate", "{if(v.held!==undefined){v.held=typeof v.held==='string'?new Date(v.held):v.held}return v}", RestoreFromJsonEmitter{}},
		{"clone", "rjs", "ordinaryNum", "const r0={a:v.a};if(v.held!==undefined){r0.held=v.held}", RestoreFromJsonCloneEmitter{}},
		{"compact", "cjr", "ordinaryNum", "const r0={a:v[1]};if(v[0]!==undefined&&v[0]!==null){r0.held=v[0]}", CompactFromJsonEmitter{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			js := restoreBody(restoredNamesTypes(), tc.id, tc.tag, tc.emitter, false).inner.js
			if !strings.Contains(js, tc.want) || strings.Contains(js, "propertyIsEnumerable") || strings.Contains(js, "?undefined") {
				t.Errorf("want %q in:\n%s", tc.want, js)
			}
		})
	}
	types := restoredNamesTypes()
	for id, want := range map[string]bool{"ordinaryNum": true, "inheritedNum": false, "inheritedUnion": false} {
		walker := NewWalker(types[id], "rj_"+id, RestoreFromJsonEmitter{})
		walker.RefTable, walker.FamilyTag = types, "rj"
		if got := isNoopForRestoreJson(types[id], walker.getEmitContext(codenode.Argument("v"))); got != want {
			t.Errorf("%s: mutate restore has nothing to do = %v, want %v", id, got, want)
		}
	}
}

func TestValidate_InheritedNameOwnUndefinedCountsAsAbsent(t *testing.T) {
	types := restoredNamesTypes()
	want := "(!" + ownToStringTest + "||v.toString===undefined||Number.isFinite(v.toString))"
	if js := restoreBody(types, "inheritedNum", "val", ValidateEmitter{}, false).inner.js; !strings.Contains(js, want) {
		t.Errorf("want %q in:\n%s", want, js)
	}
	want = "if(" + ownToStringTest + "&&v.toString!==undefined)"
	if js := restoreBody(types, "inheritedNum", "verr", ValidationErrorsEmitter{}, false).inner.js; !strings.Contains(js, want) {
		t.Errorf("want %q in:\n%s", want, js)
	}
}

func TestValidate_KeyCountsSkipARestoredUndefined(t *testing.T) {
	types := restoredNamesTypes()
	for _, prefix := range []string{"inherited", "ordinary"} {
		counted := objectOf(prefix+"Counted", types[prefix+"Num"].Children...)
		counted.FormatAnnotation = &reflection.FormatAnnotation{Name: "formattedObject", Params: map[string]any{"maxProperties": 1.0}}
		types[counted.ID] = counted
	}
	skips := "if(k!=='toString'||o.toString!==undefined)n++"
	for _, tc := range []struct {
		tag     string
		emitter Emitter
	}{{"val", ValidateEmitter{}}, {"verr", ValidationErrorsEmitter{}}} {
		for id, want := range map[string]string{"inheritedCounted": skips, "ordinaryCounted": "for(const k in o){n++}return n<=1"} {
			if tc.tag == "verr" && id == "ordinaryCounted" {
				want = "for(const k in o)n++;return n"
			}
			if js := restoreBody(types, id, tc.tag, tc.emitter, false).lines.js; !strings.Contains(js, want) {
				t.Errorf("%s %s: want %q in:\n%s", tc.tag, id, want, js)
			}
		}
	}
}

// Every loop of propertyNames and patternProperties passes over a restored undefined, and an ordinary name adds nothing.
func TestValidate_KeyRulesSkipARestoredUndefined(t *testing.T) {
	types := restoredNamesTypes()
	types["never"] = &reflection.RunType{ID: "never", Kind: reflection.KindNever}
	types["short"] = &reflection.RunType{ID: "short", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat", Params: map[string]any{"maxLength": 5.0}}}
	for _, prefix := range []string{"inherited", "ordinary"} {
		for suffix, child := range map[string]string{"None": "never", "Some": "short"} {
			names := objectOf(prefix+"Names"+suffix, types[prefix+"Num"].Children...)
			names.PropNames = []*reflection.RunType{makeRef(child)}
			pattern := objectOf(prefix+"Pattern"+suffix, types[prefix+"Num"].Children...)
			pattern.PatternProps = []*reflection.PatternPropCheck{{Source: "^to", Value: makeRef(child)}}
			types[names.ID], types[pattern.ID] = names, pattern
		}
	}
	for tag, emitter := range map[string]Emitter{"val": ValidateEmitter{}, "verr": ValidationErrorsEmitter{}, "p": ParseEmitter{}} {
		for _, rule := range []string{"NamesNone", "NamesSome", "PatternNone", "PatternSome"} {
			if js := restoreBody(types, "inherited"+rule, tag, emitter, false).all().js; !strings.Contains(js, ".toString===undefined)continue;else ") {
				t.Errorf("%s %s reads the restored undefined:\n%s", tag, rule, js)
			}
			if js := restoreBody(types, "ordinary"+rule, tag, emitter, false).all().js; strings.Contains(js, "===undefined)continue;else ") {
				t.Errorf("%s %s changed for an ordinary name:\n%s", tag, rule, js)
			}
		}
	}
}
