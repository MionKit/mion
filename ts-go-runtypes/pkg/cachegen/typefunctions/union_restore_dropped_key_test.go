package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// droppedKeyTypes adds the unions whose members require an any key to inheritedNamesTypes.
func droppedKeyTypes() map[string]*reflection.RunType {
	types := inheritedNamesTypes()
	object := func(id string, props ...string) {
		types[id] = objectOf(id)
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
	array := func(id, child string) {
		types[id] = &reflection.RunType{ID: id, Kind: reflection.KindArray, Child: makeRef(child)}
	}
	types["str"], types["bool"] = &reflection.RunType{ID: "str", Kind: reflection.KindString}, &reflection.RunType{ID: "bool", Kind: reflection.KindBoolean}
	types["date"] = &reflection.RunType{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	types["lc"] = &reflection.RunType{ID: "lc", Kind: reflection.KindLiteral, Literal: "c"}
	types["pOther"] = makeProp("pOther", "other", "any", false)
	types["pHeldOpt"], types["pHeldDate"] = makeProp("pHeldOpt", "held", "any", true), makeProp("pHeldDate", "held", "date", false)
	types["pB"], types["pBOpt"], types["pC"] = makeProp("pB", "b", "num", false), makeProp("pBOpt", "b", "num", true), makeProp("pC", "c", "bool", false)
	types["pKc"] = makeProp("pKc", "k", "lc", false)
	object("held", "pHeld", "pA")
	object("heldOnly", "pHeld")
	object("heldTagged", "pKa", "pHeld")
	object("heldTaggedC", "pKc", "pHeld")
	object("plainTagged", "pKb", "pB")
	object("ctorTagged", "pKa", "pCtor")
	object("plain", "pB")
	object("weak", "pBOpt")
	object("sameA", "pA")
	object("other", "pOther", "pA")
	object("heldOpt", "pHeldOpt", "pB")
	object("heldDate", "pHeldDate", "pB")
	object("flag", "pC")
	array("helds", "held")
	array("plains", "plain")
	types["pNHelds"], types["pNPlains"] = makeProp("pNHelds", "n", "helds", false), makeProp("pNPlains", "n", "plains", false)
	object("nHelds", "pHeld", "pNHelds")
	object("nPlains", "pNPlains")
	object("record", "pHeld")
	types["record"].Children = append(types["record"].Children,
		&reflection.RunType{Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("any")})
	types["nullOrNum"] = &reflection.RunType{ID: "nullOrNum", Kind: reflection.KindUnion, Children: []*reflection.RunType{
		{ID: "nul", Kind: reflection.KindNull}, makeRef("num")}}
	types["nullPair"] = &reflection.RunType{ID: "nullPair", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{ID: "nullPair0", Kind: reflection.KindTupleMember, Child: makeRef("str")},
		{ID: "nullPair1", Kind: reflection.KindTupleMember, Child: makeRef("nullOrNum"), Optional: true}}}
	types["pair"] = &reflection.RunType{ID: "pair", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{ID: "pair0", Kind: reflection.KindTupleMember, Child: makeRef("str")},
		{ID: "pair1", Kind: reflection.KindTupleMember, Child: makeRef("num"), Optional: true}}}
	union("tagged", "heldTagged", "plainTagged")
	union("taggedTwo", "heldTagged", "plainTagged", "heldTaggedC")
	union("ctor", "ctorTagged", "plainTagged")
	union("untagged", "held", "plain")
	union("onlyKey", "heldOnly", "plain")
	union("optional", "held", "heldOpt")
	union("unsure", "held", "sameA")
	union("weakMember", "held", "weak")
	union("eachDrops", "held", "other")
	union("paired", "held", "heldDate", "flag")
	union("lists", "helds", "plains")
	union("listProps", "nHelds", "nPlains")
	union("records", "record", "plain")
	union("optionalItem", "pair", "bool")
	union("optionalNullItem", "nullPair", "bool")
	union("indexed", "heldTagged", "plainTagged", "date", "str")
	return types
}

// A required any key JSON dropped comes back as undefined, only on the union member requiring it.
func TestUnionRestore_WritesBackADroppedRequiredAnyKey(t *testing.T) {
	types := droppedKeyTypes()
	validates := func(id, v string) string {
		return "(typeof " + v + "==='object'&&" + v + "!==null&&(" + operations.PlainHash("validate") + "_" + id + "?.fn(" + v + ")??true))"
	}
	clone, mutate, compact := RestoreFromJsonCloneEmitter{}, RestoreFromJsonEmitter{}, CompactFromJsonEmitter{}
	for _, tc := range []struct {
		name, tag, id string
		emitter       Emitter
		typed         bool
		want, refuse  string
	}{
		{"clone tagged", "rjs", "tagged", clone, false, "else if(v.k==='a')r0.held=undefined;", ""},
		{"compact tagged", "cjr", "tagged", compact, false, "else if(v.k==='a')r0.held=undefined;", ""},
		{"mutate tagged", "rj", "tagged", mutate, false, "if(!('held' in v)&&v.k==='a')v.held=undefined", ""},
		{"clone two tags", "rjs", "taggedTwo", clone, false, "else if(v.k==='a'||v.k==='c')r0.held=undefined;", ""},
		{"mutate inherited", "rj", "ctor", mutate, false, "if(!Object.prototype.propertyIsEnumerable.call(v,'constructor')&&v.k==='a')v.constructor=undefined", ""},
		{"mutate every member", "rj", "both", mutate, false, "v.constructor=" + ownConstructorRead + "}", ""},
		{"mutate index and value", "rj", "indexed", mutate, false, "{if(!('held' in v)&&v.k==='a')v.held=undefined}", ""},
		{"typed tagged", "rjs", "tagged", clone, true, "{const r0={k:om0.k,held:om0.held};return r0}", ""},
		{"clone untagged", "rjs", "untagged", clone, false, "else if(!(typeof v.b==='number'))r0.held=undefined;", ""},
		{"mutate untagged", "rj", "untagged", mutate, false, "if(!('held' in v)&&!(typeof v.b==='number'))v.held=undefined", ""},
		{"clone no other key", "rjs", "onlyKey", clone, false, "else if(!(typeof v.b==='number'))r0.held=undefined;", ""},
		{"clone optional elsewhere", "rjs", "optional", clone, false, "else if(!(typeof v.b==='number'))r0.held=undefined;", ""},
		{"clone unsure", "rjs", "unsure", clone, false, "r0.a=v.a;", "held=undefined"},
		{"mutate unsure", "rj", "unsure", mutate, false, "", "held"},
		{"mutate weak member", "rj", "weakMember", mutate, false,
			"&&!((!(v.b!==undefined)||typeof v.b==='number')&&(('b' in v)||Object.keys(v).length===0)))v.held=undefined", ""},
		{"mutate each drops, first", "rj", "eachDrops", mutate, false,
			"if(!('held' in v)&&(typeof v.a==='number')&&!(typeof v.a==='number'&&v.other!==undefined))v.held=undefined", ""},
		{"mutate each drops, second", "rj", "eachDrops", mutate, false, "", "v.other=undefined"},
		{"clone paired", "rjs", "paired", clone, false,
			"else if(!(Array.isArray(v.held)&&v.held[0]===1&&typeof v.b==='number')&&!(typeof v.c==='boolean'))r0.held=undefined;", ""},
		{"compact paired", "cjr", "paired", compact, false,
			"else if(!(Array.isArray(v[3])&&v[3][0]===1&&typeof v[1]==='number')&&!(typeof v[2]==='boolean'))r0.held=undefined;", ""},
		{"mutate arrays", "rj", "lists", mutate, false,
			"if(" + validates("helds", "v") + "||(!" + validates("plains", "v") + "&&fits0(v))){", ""},
		{"clone array props", "rjs", "listProps", clone, false, "else if(!" + validates("plains", "v.n") + ")r0.held=undefined;", ""},
		{"mutate record beside an object", "rj", "records", mutate, false, "(!(typeof v.b==='number')&&fits0(v))", ""},
		{"compact record beside an object", "cjr", "records", compact, false, "(!(typeof v.b==='number')&&fits0(v))", ""},
		{"mutate optional item", "rj", "optionalItem", mutate, false, "===null){", ""},
		{"clone optional item", "rjs", "optionalItem", clone, false, "===null?undefined:", ""},
		{"mutate optional item holding null", "rj", "optionalNullItem", mutate, false, "", "undefined"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			js := restoreBody(types, tc.id, tc.tag, tc.emitter, tc.typed).inner.js
			if !strings.Contains(js, tc.want) {
				t.Errorf("want %q in:\n%s", tc.want, js)
			}
			if tc.refuse != "" && strings.Contains(js, tc.refuse) {
				t.Errorf("want no %q in:\n%s", tc.refuse, js)
			}
		})
	}
}

func TestUnionRestoreNoop_CountsOnlyDroppedKeys(t *testing.T) {
	types := droppedKeyTypes()
	for id, want := range map[string]bool{"optionalItem": false, "optionalNullItem": true, "unsure": false, "tagged": false, "lists": false} {
		walker := NewWalker(types[id], "rj_"+id, RestoreFromJsonEmitter{})
		walker.RefTable, walker.FamilyTag = types, "rj"
		if got := isNoopForRestoreJson(types[id], &EmitContext{walker: walker}); got != want {
			t.Errorf("%s: noop = %v, want %v", id, got, want)
		}
	}
}

// A raw value is tried against its parser by one function per type.
func TestRawValueFits_IsHoisted(t *testing.T) {
	types := droppedKeyTypes()
	types["listsTwice"] = objectOf("listsTwice", makeProp("pFirst", "first", "lists", false), makeProp("pSecond", "second", "lists", false))
	for _, row := range []struct {
		id, tag string
		emitter Emitter
		parser  string
	}{
		{"lists", "rj", RestoreFromJsonEmitter{}, operations.PlainHash("parseClone") + "_helds"},
		{"listsTwice", "rj", RestoreFromJsonEmitter{}, operations.PlainHash("parseClone") + "_helds"},
		{"records", "cjr", CompactFromJsonEmitter{}, operations.PlainHash("parseCompact") + "_record"},
	} {
		text := restoreBody(types, row.id, row.tag, row.emitter, false).all().js
		want := "const fits0=function(w){try{" + row.parser + "?.fn(w);return true}catch(e){if(!utl.isInvalid(e))throw e;return false}}"
		if strings.Count(text, want) != 1 || strings.Contains(text, "=>{") {
			t.Errorf("%s: want one %q and no other function in:\n%s", row.id, want, text)
		}
	}
}
