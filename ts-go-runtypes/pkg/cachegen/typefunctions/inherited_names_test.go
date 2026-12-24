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
		name, id, want string
		emitter        Emitter
		typed          bool
	}{
		{"clone", "obj", "const r0 = {constructor:" + ownConstructorRead + ",a:v.a};", RestoreFromJsonCloneEmitter{}, false},
		{"compact", "obj", "const r0 = {constructor:" + ownConstructorRead + ",a:v.a};", CompactFromJsonEmitter{}, false},
		{"clone union", "both", "r0.constructor = " + ownConstructorRead + ";", RestoreFromJsonCloneEmitter{}, false},
		{"typed clone", "obj", "{constructor:" + ownConstructorRead + ",a:v.a};", RestoreFromJsonCloneEmitter{}, true},
		{"typed compact", "obj", "{constructor:" + ownConstructorRead + ",a:v.a};", CompactFromJsonEmitter{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			types := inheritedNamesTypes()
			walker := NewWalker(types[tc.id], "x_"+tc.id, tc.emitter)
			walker.RefTable = types
			if tc.typed {
				walker = newTypedWireTestWalker(types[tc.id], "rjs", tc.emitter, types)
				walker.Profile = scriptcProfile()
			}
			compiled := compileText(walker)
			if !strings.Contains(compiled.inner.js, tc.want) {
				t.Errorf("want %q in:\n%s", tc.want, compiled.inner.js)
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
