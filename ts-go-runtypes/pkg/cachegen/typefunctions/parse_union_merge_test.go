package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func laterKeyTypes() map[string]*reflection.RunType {
	types := droppedKeyTypes()
	types["pBool"], types["pDate"] = makeProp("pBool", "c", "bool", true), makeProp("pDate", "d", "date", true)
	object := func(id string, props ...string) {
		types[id] = objectOf(id)
		for _, prop := range props {
			types[id].Children = append(types[id].Children, makeRef(prop))
		}
	}
	object("sameBool", "pA", "pBool")
	object("sameDate", "pA", "pDate")
	for id, members := range map[string][]string{
		"more": {"held", "sameBool"}, "moreDate": {"held", "sameDate"}, "moreEach": {"held", "sameBool", "sameDate"},
		"tellsApart": {"heldTagged", "plainTagged"},
	} {
		types[id] = &reflection.RunType{ID: id, Kind: reflection.KindUnion}
		for _, member := range members {
			types[id].Children = append(types[id].Children, makeRef(member))
		}
	}
	return types
}

// A key only a later fitting member declares is added to the value the first one gives.
func TestParseUnion_KeepsTheKeysOfALaterMember(t *testing.T) {
	types := laterKeyTypes()
	probe := func(id string) string { return operations.PlainHash("parseClone") + "_" + id + "?.fn(v);" }
	for _, tc := range []struct {
		name, id       string
		strategy       parseStrategy
		wants, refuses []string
	}{
		{"clone", "more", parseStrategyClone,
			[]string{"if (!('c' in v)) {v = el0; break u0;}kept0 = el0;", "kept0 = {...kept0};if ('c' in el3) kept0.c = el3.c;"}, []string{"fit1"}},
		{"compact", "more", parseStrategyCompact,
			[]string{"if (!('c' in v)) {v = el0; break u0;}kept0 = el0;", "kept0 = {...kept0};if ('c' in el3) kept0.c = el3.c;"}, []string{"fit1"}},
		{"clone three members", "moreEach", parseStrategyClone,
			[]string{"if (!('c' in v) && !('d' in v)) {", "if (!fit0 && !('d' in v)) {", "if (kept0 === undefined) kept0 = el3;else {kept0 = {...kept0};"}, nil},
		{"mutate, a raw key", "more", parseStrategyMutate,
			[]string{probe("held") + "fit0 = true;if (!('c' in v)) break t0;", probe("sameBool"), "if (!('held' in el0)) el0.held = undefined;"}, []string{"v.c"}},
		{"mutate, a rebuilt key", "moreDate", parseStrategyMutate,
			[]string{probe("held"), probe("sameDate"), "if (fit1 && (fit0)) {if (v.d !== undefined) {", "v.d = el6;"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, unsupported := compileParseWithEmitter(t, types[tc.id], types, ParseEmitter{strategy: tc.strategy})
			if unsupported {
				t.Fatal("expected supported")
			}
			for _, want := range tc.wants {
				if !strings.Contains(code, want) {
					t.Errorf("want %q in:\n%s", want, code)
				}
			}
			for _, refuse := range tc.refuses {
				if strings.Contains(code, refuse) {
					t.Errorf("want no %q in:\n%s", refuse, code)
				}
			}
		})
	}
}

// Nothing to add: the members share no wire, or the parser refuses the undeclared key first.
func TestParseUnion_FirstMemberWinsWithNoKeyToAdd(t *testing.T) {
	types := laterKeyTypes()
	strategies := []parseStrategy{parseStrategyClone, parseStrategyMutate, parseStrategyCompact}
	for _, tc := range []struct {
		name, id string
		keyCheck keyCheckMode
	}{
		{"a required key tells them apart", "tellsApart", keyCheckNone},
		{"a later member declares no more", "unsure", keyCheckNone},
		{"checkUnionUnknowns", "more", keyCheckUnionMembers},
	} {
		for _, strategy := range strategies {
			t.Run(tc.name, func(t *testing.T) {
				code, unsupported := compileParseWithEmitter(t, types[tc.id], types, ParseEmitter{strategy: strategy, keyCheck: tc.keyCheck})
				if unsupported {
					t.Fatal("expected supported")
				}
				if strings.Contains(code, "kept") || strings.Contains(code, "fit0") {
					t.Errorf("want the first member that fits alone:\n%s", code)
				}
			})
		}
	}
	for _, strategy := range strategies {
		walker := NewWalker(types["more"], "prst_more", ParseEmitter{strategy: strategy, keyCheck: keyCheckAll})
		walker.RefTable = types
		if code := compileText(walker).lineList().js; strings.Contains(code, "kept") || strings.Contains(code, "fit0") {
			t.Errorf("checkUnknowns: want the first member that fits alone:\n%s", code)
		}
	}
}
