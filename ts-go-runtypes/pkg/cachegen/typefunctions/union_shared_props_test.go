package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// sharedPropTypes: every union holds itself in `next`, except flat, whose `next` ends.
func sharedPropTypes() map[string]*reflection.RunType {
	types := droppedKeyTypes()
	types["pOp"], types["pAmount"] = makeProp("pOp", "op", "str", false), makeProp("pAmount", "amount", "num", false)
	union := func(id, nextID string, members ...[]string) {
		types[id] = &reflection.RunType{ID: id, Kind: reflection.KindUnion}
		next := id + "Next"
		types[next] = makeProp(next, "next", nextID, true)
		for i, props := range members {
			member := objectOf(id + string(rune('0'+i)))
			for _, prop := range props {
				if prop == "next" {
					prop = next
				}
				member.Children = append(member.Children, makeRef(prop))
			}
			types[member.ID] = member
			types[id].Children = append(types[id].Children, makeRef(member.ID))
		}
	}
	union("two", "two", []string{"next", "pOp"}, []string{"next", "pAmount"})
	union("three", "three", []string{"next", "pOp"}, []string{"next", "pAmount"}, []string{"next", "pOp", "pAmount"})
	union("flat", "str", []string{"next", "pOp"}, []string{"next", "pAmount"})
	union("labelFirst", "labelFirst", []string{"pKa", "next"}, []string{"pKb", "next"})
	union("labelLast", "labelLast", []string{"next", "pKa"}, []string{"next", "pKb"})
	union("oneApart", "oneApart", []string{"pKa", "next", "pOp"}, []string{"pKa", "next", "pAmount"}, []string{"pKb", "next"}, []string{"pOp"})
	union("inside", "outside", []string{"next", "pOp"}, []string{"next", "pAmount"})
	types["pInside"] = makeProp("pInside", "held", "inside", false)
	union("outside", "outside", []string{"next", "pInside"}, []string{"next", "pAmount"})
	union("tuples", "tuples")
	for _, id := range []string{"tuples0", "tuples1"} {
		types[id+"Slot"] = &reflection.RunType{ID: id + "Slot", Kind: reflection.KindTupleMember, Name: "next", Child: makeRef("tuples")}
		types[id] = &reflection.RunType{ID: id, Kind: reflection.KindTuple, IsCircular: true, Children: []*reflection.RunType{makeRef(id + "Slot")}}
		types["tuples"].Children = append(types["tuples"].Children, makeRef(id))
	}
	for _, id := range []string{"oneApart", "oneApart0", "oneApart1", "oneApart2", "oneApart3"} {
		types[id].IsCircular = true
	}
	union("judged", "judged", []string{"next", "pOp"}, []string{"next", "pAmount"}, []string{"next", "pOther"})
	types["judged0"].IsCircular, types["judged0"].Overrides = true, map[string]string{"validate": "byUser"}
	return types
}

func TestUnionSharedProperty_Validate(t *testing.T) {
	types := sharedPropTypes()
	first := func(id string) string { return "(" + id + ".fn(v.next)?(s0=true):(s0=false))" }
	again := func(id string) string { return "(s0===undefined?(s0=" + id + ".fn(v.next)):s0)" }
	for _, tc := range []struct {
		name, id       string
		wants, refuses []string
	}{
		{"two members", "two", []string{"let s0;return ", first("two"), again("two")}, nil},
		{"a member between", "three", []string{first("three"), again("three")}, nil},
		{"a type that ends", "flat", []string{"typeof v.next==='string'"}, []string{"s0"}},
		{"a label before it", "labelFirst", []string{"labelFirst.fn(v.next)"}, []string{"s0"}},
		{"a label after it", "labelLast", []string{first("labelLast"), again("labelLast")}, nil},
		{"a member is written here only when it shares", "oneApart", []string{first("oneApart"), "oneApart2.fn(v)", "oneApart3.fn(v)"}, []string{"oneApart0", "oneApart1"}},
		{"a union inside a member has its own answer", "outside", []string{first("outside"), again("outside"), "outside.fn(v.held.next)?(s1=true)", "(s1===undefined?"}, nil},
		{"the name of a tuple slot is no property", "tuples", []string{"tuples0.fn(v)", "tuples1.fn(v)"}, []string{"let s0"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkEmitted(t, restoreBody(types, tc.id, "val", ValidateEmitter{}, false).lineList().js, tc.wants, tc.refuses)
		})
	}
}

func TestUnionSharedProperty_Parse(t *testing.T) {
	types := sharedPropTypes()
	built := []string{"let s0=0,b0;", "s0=2;", "s0=1;b0=", "if(s0===0){", "else if(s0===1)"}
	for _, tc := range []struct {
		name, id       string
		strategy       parseStrategy
		wants, refuses []string
	}{
		{"clone", "two", parseStrategyClone, built, nil},
		{"compact", "two", parseStrategyCompact, built, nil},
		{"a union inside a member has its own answer", "outside", parseStrategyClone, append([]string{"let s1=0,b1;", "s1=2;", "else if(s1===1)"}, built...), nil},
		{"mutate tests each member with its own parser", "two", parseStrategyMutate, nil, []string{"s0"}},
		{"a member the user checks keeps its own function", "judged", parseStrategyClone, append([]string{"judged0.fn("}, built...), nil},
		{"a type that ends", "flat", parseStrategyClone, nil, []string{"s0"}},
		{"a label", "labelLast", parseStrategyClone, []string{"switch("}, []string{"s0"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, unsupported := compileParseWithEmitter(t, types[tc.id], types, ParseEmitter{strategy: tc.strategy})
			if unsupported {
				t.Fatal("expected supported")
			}
			checkEmitted(t, code, tc.wants, tc.refuses)
		})
	}
}

func checkEmitted(t *testing.T, code string, wants, refuses []string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(code, want) {
			t.Errorf("want %q in:\n%s", want, code)
		}
	}
	for _, refuse := range refuses {
		if strings.Contains(code, refuse) {
			t.Errorf("unwanted %q in:\n%s", refuse, code)
		}
	}
}
