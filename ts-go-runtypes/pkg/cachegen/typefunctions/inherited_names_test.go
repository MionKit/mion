package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

const ownConstructorRead = "(Object.prototype.propertyIsEnumerable.call(v, 'constructor') ? v.constructor : undefined)"

// inheritedNamesTypes holds the shapes that declare a key every object inherits from Object.prototype.
func inheritedNamesTypes() map[string]*reflection.RunType {
	object := func(id string, props ...string) *reflection.RunType {
		rt := &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral}
		for _, prop := range props {
			rt.Children = append(rt.Children, makeRef(prop))
		}
		return rt
	}
	return map[string]*reflection.RunType{
		"any":   {ID: "any", Kind: reflection.KindAny},
		"num":   {ID: "num", Kind: reflection.KindNumber},
		"la":    {ID: "la", Kind: reflection.KindLiteral, Literal: "a"},
		"lb":    {ID: "lb", Kind: reflection.KindLiteral, Literal: "b"},
		"pCtor": makeProp("pCtor", "constructor", "any", false),
		"pA":    makeProp("pA", "a", "num", false),
		"pKa":   makeProp("pKa", "k", "la", false),
		"pKb":   makeProp("pKb", "k", "lb", false),
		"obj":   object("obj", "pCtor", "pA"),
		"ma":    object("ma", "pKa", "pCtor"),
		"mb":    object("mb", "pKb", "pCtor"),
		"both":  {ID: "both", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("ma"), makeRef("mb")}},
	}
}

func TestRestore_RequiredAnyInheritedNameReadsOwnKey(t *testing.T) {
	for _, tc := range []struct {
		name, tag, id, want string
		emitter             Emitter
		typed               bool
	}{
		{"clone", "rjs", "obj", "const r0 = {constructor:" + ownConstructorRead + ",a:v.a};", RestoreFromJsonCloneEmitter{}, false},
		{"compact", "cjr", "obj", "const r0 = {constructor:" + ownConstructorRead + ",a:v.a};", CompactFromJsonEmitter{}, false},
		{"clone union", "rjs", "both", "r0.constructor = " + ownConstructorRead + ";", RestoreFromJsonCloneEmitter{}, false},
		{"typed clone", "rjs", "obj", "{constructor:" + ownConstructorRead + ",a:v.a};", RestoreFromJsonCloneEmitter{}, true},
		{"typed compact", "cjr", "obj", "{constructor:" + ownConstructorRead + ",a:v.a};", CompactFromJsonEmitter{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			types := inheritedNamesTypes()
			walker := NewWalker(types[tc.id], "x_"+tc.id, tc.emitter)
			walker.RefTable, walker.FamilyTag = types, tc.tag
			if tc.typed {
				walker = newTypedWireTestWalker(types[tc.id], tc.tag, tc.emitter, types)
				walker.Profile = scriptcProfile()
			}
			compiled := compileText(walker)
			if !strings.Contains(compiled.inner.js, tc.want) {
				t.Errorf("want %q in:\n%s", tc.want, compiled.inner.js)
			}
		})
	}
}

// A union member's required any key JSON dropped comes back as undefined, on the member that declares it alone.
func TestUnionRestore_WritesBackADroppedRequiredAnyKey(t *testing.T) {
	types := inheritedNamesTypes()
	object := func(id string, props ...string) {
		types[id] = &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral}
		for _, prop := range props {
			types[id].Children = append(types[id].Children, makeRef(prop))
		}
	}
	union := func(id string, members ...string) {
		types[id] = &reflection.RunType{ID: id, Kind: reflection.KindUnion}
		for _, member := range members {
			types[id].Children = append(types[id].Children, makeRef(member))
		}
	}
	types["pHeld"], types["pB"] = makeProp("pHeld", "held", "any", false), makeProp("pB", "b", "num", false)
	object("heldTagged", "pKa", "pHeld")
	object("plainTagged", "pKb", "pB")
	object("ctorTagged", "pKa", "pCtor")
	object("held", "pHeld", "pA")
	object("plain", "pB")
	object("sameA", "pA")
	union("tagged", "heldTagged", "plainTagged")
	union("ctor", "ctorTagged", "plainTagged")
	union("untagged", "held", "plain")
	union("unsure", "held", "sameA")
	const untagged = "(typeof v.a === 'number') && !(typeof v.b === 'number')"
	for _, tc := range []struct {
		name, tag, id string
		emitter       Emitter
		typed         bool
		want, refuse  string
	}{
		{"clone tagged", "rjs", "tagged", RestoreFromJsonCloneEmitter{}, false, "else if (v.k === 'a') r0.held = undefined;", ""},
		{"compact tagged", "cjr", "tagged", CompactFromJsonEmitter{}, false, "else if (v.k === 'a') r0.held = undefined;", ""},
		{"mutate tagged", "rj", "tagged", RestoreFromJsonEmitter{}, false, "if (!('held' in v) && v.k === 'a') v.held = undefined;", ""},
		{"mutate inherited", "rj", "ctor", RestoreFromJsonEmitter{}, false, "if (!(Object.prototype.propertyIsEnumerable.call(v, 'constructor')) && v.k === 'a') v.constructor = undefined;", ""},
		{"mutate every member", "rj", "both", RestoreFromJsonEmitter{}, false, "v.constructor = " + ownConstructorRead + ";", ""},
		{"typed tagged", "rjs", "tagged", RestoreFromJsonCloneEmitter{}, true, "{const r0 = {k:om0.k,held:om0.held};return r0;}", ""},
		{"clone untagged", "rjs", "untagged", RestoreFromJsonCloneEmitter{}, false, "else if (" + untagged + ") r0.held = undefined;", ""},
		{"mutate untagged", "rj", "untagged", RestoreFromJsonEmitter{}, false, "if (!('held' in v) && " + untagged + ") v.held = undefined;", ""},
		{"clone unsure", "rjs", "unsure", RestoreFromJsonCloneEmitter{}, false, "r0.a = v.a;", "held = undefined"},
		{"mutate unsure", "rj", "unsure", RestoreFromJsonEmitter{}, false, "", "held"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			walker := NewWalker(types[tc.id], "x_"+tc.id, tc.emitter)
			walker.RefTable, walker.FamilyTag = types, tc.tag
			if tc.typed {
				walker = newTypedWireTestWalker(types[tc.id], tc.tag, tc.emitter, types)
				walker.Profile = scriptcProfile()
			}
			js := compileText(walker).inner.js
			if !strings.Contains(js, tc.want) {
				t.Errorf("want %q in:\n%s", tc.want, js)
			}
			if tc.refuse != "" && strings.Contains(js, tc.refuse) {
				t.Errorf("want no %q in:\n%s", tc.refuse, js)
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
	types["shares"] = &reflection.RunType{ID: "shares", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pOptFn"), makeRef("pMethod"), makeRef("pA")}}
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
			walker := NewWalker(types[tc.id], "x_"+tc.id, tc.emitter)
			walker.RefTable = types
			js := compileText(walker).inner.js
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
	types["req"] = &reflection.RunType{ID: "req", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pStr"), makeRef("pA")}}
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
