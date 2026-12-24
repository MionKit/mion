package typefunctions

import (
	"strings"
	"testing"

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

const ownConstructorRead = "(Object.prototype.propertyIsEnumerable.call(v, 'constructor') ? v.constructor : undefined)"

// inheritedNamesTypes holds the shapes that declare a key every object inherits from Object.prototype.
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

// restoreBody compiles types[id] for a family, typed for scriptc when asked.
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
		{"clone", "rjs", "obj", "const r0 = {constructor:" + ownConstructorRead + ",a:v.a};", RestoreFromJsonCloneEmitter{}, false},
		{"compact", "cjr", "obj", "const r0 = {constructor:" + ownConstructorRead + ",a:v.a};", CompactFromJsonEmitter{}, false},
		{"clone ordinary name", "rjs", "named", "const r0 = {held:v.held,a:v.a};", RestoreFromJsonCloneEmitter{}, false},
		{"compact ordinary name", "cjr", "named", "const r0 = {held:v.held,a:v.a};", CompactFromJsonEmitter{}, false},
		{"clone union", "rjs", "both", "r0.constructor = " + ownConstructorRead + ";", RestoreFromJsonCloneEmitter{}, false},
		{"typed clone", "rjs", "obj", "{constructor:" + ownConstructorRead + ",a:v.a};", RestoreFromJsonCloneEmitter{}, true},
		{"typed compact", "cjr", "obj", "{constructor:" + ownConstructorRead + ",a:v.a};", CompactFromJsonEmitter{}, true},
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
	own := "if (Object.prototype.propertyIsEnumerable.call(v, "
	for _, tc := range []struct {
		name, id string
		emitter  Emitter
		want     []string
	}{
		{"remove unknown keys", "shares", RemoveUnknownKeysEmitter{}, []string{own + "'valueOf') && v.valueOf !== undefined)", own + "'toString') && v.toString !== undefined)"}},
		{"class rebuild", "point", RestoreFromJsonEmitter{}, []string{own + "'toString') && v.toString !== undefined) ci0.toString = v.toString;", "if (v.a !== undefined) ci0.a = v.a;"}},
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
		if ts := compile(tag, emitter, true).ts; !strings.Contains(ts, "T_req = {toString:v[0],a:v[1]}") || strings.Contains(ts, ": any") {
			t.Errorf("%s: the typed reader must build T_req:\n%s", tag, ts)
		}
	}
}
