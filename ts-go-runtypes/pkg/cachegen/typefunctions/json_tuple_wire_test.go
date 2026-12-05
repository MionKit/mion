package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// tupleWireTypes builds `[number, string?]`, `[string, number?]`, `[number, ...string[]]` and `[number, string]`
// the way projectTuple does: the rest member carries the "rest" flag and its element as Child.
func tupleWireTypes() map[string]*reflection.RunType {
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	pos0, pos1 := 0, 1
	all := []*reflection.RunType{
		num, str,
		{ID: "m0num", Kind: reflection.KindTupleMember, Position: &pos0, Child: makeRef("num")},
		{ID: "m0str", Kind: reflection.KindTupleMember, Position: &pos0, Child: makeRef("str")},
		{ID: "m1str", Kind: reflection.KindTupleMember, Position: &pos1, Child: makeRef("str")},
		{ID: "m1strOpt", Kind: reflection.KindTupleMember, Position: &pos1, Optional: true, Child: makeRef("str")},
		{ID: "m1numOpt", Kind: reflection.KindTupleMember, Position: &pos1, Optional: true, Child: makeRef("num")},
		{ID: "m1strRest", Kind: reflection.KindTupleMember, Position: &pos1, Flags: []string{"rest"}, Child: makeRef("str")},
		{ID: "optStr", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("m0num"), makeRef("m1strOpt")}},
		{ID: "optNum", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("m0str"), makeRef("m1numOpt")}},
		{ID: "rest", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("m0num"), makeRef("m1strRest")}},
		{ID: "fixed", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("m0num"), makeRef("m1str")}},
	}
	refTable := make(map[string]*reflection.RunType, len(all))
	for _, rt := range all {
		refTable[rt.ID] = rt
	}
	return refTable
}

type tupleWireFamily struct {
	name    string
	emitter Emitter
	encode  bool
}

var tupleWireFamilies = []tupleWireFamily{
	{"pj", PrepareForJsonEmitter{}, true},
	{"pjs", PrepareForJsonCloneEmitter{}, true},
	{"cj", CompactForJsonEmitter{}, true},
	{"rj", RestoreFromJsonEmitter{}, false},
	{"rjs", RestoreFromJsonCloneEmitter{}, false},
	{"cjr", CompactFromJsonEmitter{}, false},
}

func compileTupleWire(t *testing.T, family tupleWireFamily, rootID string) (string, bool) {
	t.Helper()
	refTable := tupleWireTypes()
	walker := NewWalker(refTable[rootID], family.name+"_"+rootID, family.emitter)
	walker.InnerPrefix = family.name + "_"
	walker.RefTable = refTable
	decl, noop, unsupported := walker.Compile()
	if unsupported {
		t.Fatalf("%s %s: unsupported (%s)", family.name, rootID, decl)
	}
	return decl + walker.ContextLines(), noop
}

// Every family writes and reads the same marker for a slot: 0 when it cannot hold a number, else null.
func TestTupleWire_EveryFamilyAgreesOnTheMarker(t *testing.T) {
	markers := map[string]string{"optStr": "0", "optNum": "null"}
	for rootID, marker := range markers {
		for _, family := range tupleWireFamilies {
			body, noop := compileTupleWire(t, family, rootID)
			if noop {
				t.Fatalf("%s %s: an optional tuple is never noop", family.name, rootID)
			}
			want := "=== " + marker + ")"
			if family.encode {
				want = "=== undefined"
			}
			if !strings.Contains(body, want) {
				t.Errorf("%s %s: missing %q in %s", family.name, rootID, want, body)
			}
			written := " = " + marker + "}"
			if family.name != "pj" {
				written = "? " + marker + " :"
			}
			if family.encode && !strings.Contains(body, written) {
				t.Errorf("%s %s: missing marker write %q in %s", family.name, rootID, written, body)
			}
		}
	}
}

// The rest is one array in its slot: encoders fold or slice it, decoders unfold only the exact form.
func TestTupleWire_RestIsOneSlot(t *testing.T) {
	wants := map[string]string{
		"pj":  "v[1] = v.splice(1)",
		"pjs": "return [v[0],v.slice(1)]",
		"cj":  "return [v[0],v.slice(1)]",
		"rj":  "if (Array.isArray(v)) {if (v.length !== 2 || !Array.isArray(v[1])) throw new Error(tupWireErr);const t",
		"rjs": "if (Array.isArray(v)) {if (v.length !== 2 || !Array.isArray(v[1])) throw new Error(tupWireErr);const t",
		"cjr": "if (Array.isArray(v)) {if (v.length !== 2 || !Array.isArray(v[1])) throw new Error(tupWireErr);const t",
	}
	for _, family := range tupleWireFamilies {
		body, noop := compileTupleWire(t, family, "rest")
		if noop {
			t.Fatalf("%s: a rest tuple is never noop", family.name)
		}
		if !strings.Contains(body, wants[family.name]) {
			t.Errorf("%s: missing %q in %s", family.name, wants[family.name], body)
		}
		if strings.Contains(body, "...") || strings.Contains(body, "trimTuple") {
			t.Errorf("%s: a spread or a trim is left in %s", family.name, body)
		}
	}
}

func TestTupleWire_FixedTupleDecoderChecksLength(t *testing.T) {
	for _, family := range tupleWireFamilies {
		body, noop := compileTupleWire(t, family, "fixed")
		if family.encode {
			if !noop {
				t.Errorf("%s: `[number, string]` should encode as is, got %s", family.name, body)
			}
			continue
		}
		if noop || !strings.Contains(body, "if (v.length !== 2) throw new Error(tupWireErr)") {
			t.Errorf("%s: `[number, string]` should refuse another length, got %s", family.name, body)
		}
	}
}

// A union holding a reshaped tuple must use the `[index, value]` envelope: its JSON is not its value.
func TestTupleWire_ReshapedTupleIsNotJsonCompatible(t *testing.T) {
	refTable := tupleWireTypes()
	ctx := &EmitContext{walker: &Walker{RefTable: refTable}}
	for id, want := range map[string]bool{"fixed": true, "rest": false, "optStr": false, "optNum": false} {
		if got := isJsonCompatible(refTable[id], ctx); got != want {
			t.Errorf("isJsonCompatible(%s) = %v, want %v", id, got, want)
		}
		if got := isExtraProof(refTable[id], ctx); got != want {
			t.Errorf("isExtraProof(%s) = %v, want %v", id, got, want)
		}
	}
}
