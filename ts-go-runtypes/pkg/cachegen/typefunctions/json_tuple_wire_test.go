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
	big := &reflection.RunType{ID: "big", Kind: reflection.KindBigInt}
	pos0, pos1 := 0, 1
	all := []*reflection.RunType{
		num, str, big,
		{ID: "m1bigRest", Kind: reflection.KindTupleMember, Position: &pos1, Flags: []string{"rest"}, Child: makeRef("big")},
		{ID: "restBig", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("m0num"), makeRef("m1bigRest")}},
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

func compileTupleWire(t *testing.T, family tupleWireFamily, rootID string, fixedTuples bool) (string, bool) {
	t.Helper()
	refTable := tupleWireTypes()
	walker := NewWalker(refTable[rootID], family.name+"_"+rootID, family.emitter)
	walker.InnerPrefix = family.name + "_"
	walker.RefTable = refTable
	walker.FixedTuples = fixedTuples
	compiled := compileText(walker)
	if compiled.unsupported {
		t.Fatalf("%s %s: unsupported", family.name, rootID)
	}
	return compiled.inner.js + compiled.lines.js, compiled.noop
}

// fixedTuples: every family writes and reads the same marker for a slot, 0 when it cannot hold a number, else null.
func TestTupleWire_EveryFamilyAgreesOnTheMarker(t *testing.T) {
	markers := map[string]string{"optStr": "0", "optNum": "null"}
	for rootID, marker := range markers {
		for _, family := range tupleWireFamilies {
			body, noop := compileTupleWire(t, family, rootID, true)
			if noop {
				t.Fatalf("%s %s: an optional tuple is never noop", family.name, rootID)
			}
			want := "===" + marker
			if family.encode {
				want = "===undefined"
			}
			if !strings.Contains(body, want) {
				t.Errorf("%s %s: missing %q in %s", family.name, rootID, want, body)
			}
			written := "=" + marker + "}"
			if family.name != "pj" {
				written = "?" + marker + ":"
			}
			if family.encode && !strings.Contains(body, written) {
				t.Errorf("%s %s: missing marker write %q in %s", family.name, rootID, written, body)
			}
		}
	}
}

// fixedTuples: the rest is one array in its slot, encoders fold or slice it, decoders unfold only the exact form.
func TestTupleWire_RestIsOneSlot(t *testing.T) {
	wants := map[string]string{
		"pj":  "v[1]=v.splice(1)",
		"pjs": "return [v[0],v.slice(1)]",
		"cj":  "return [v[0],v.slice(1)]",
		"rj":  "if(Array.isArray(v)){if(v.length!==2||!Array.isArray(v[1]))throw new Error(tupWireErr);const t",
		"rjs": "if(Array.isArray(v)){if(v.length!==2||!Array.isArray(v[1]))throw new Error(tupWireErr);const t",
		"cjr": "if(Array.isArray(v)){if(v.length!==2||!Array.isArray(v[1]))throw new Error(tupWireErr);const t",
	}
	for _, family := range tupleWireFamilies {
		body, noop := compileTupleWire(t, family, "rest", true)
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

// A tuple with no optional or rest item is its own JSON: validation refuses another length, the decoder stays noop.
func TestTupleWire_FixedTupleStaysNoop(t *testing.T) {
	for _, fixedTuples := range []bool{false, true} {
		for _, family := range tupleWireFamilies {
			if body, noop := compileTupleWire(t, family, "fixed", fixedTuples); !noop {
				t.Errorf("%s fixedTuples=%v: `[number, string]` should be noop, got %s", family.name, fixedTuples, body)
			}
		}
	}
}

// fixedTuples: a union holding a reshaped tuple must use the `[index, value]` envelope, its JSON is not its value.
// Off, every tuple here is its own JSON.
func TestTupleWire_ReshapedTupleIsNotJsonCompatible(t *testing.T) {
	refTable := tupleWireTypes()
	for _, fixedTuples := range []bool{false, true} {
		ctx := &EmitContext{walker: &Walker{RefTable: refTable, FixedTuples: fixedTuples}}
		for id, reshaped := range map[string]bool{"fixed": false, "rest": true, "optStr": true, "optNum": true} {
			want := !(fixedTuples && reshaped)
			if got := isJsonCompatible(refTable[id], ctx); got != want {
				t.Errorf("fixedTuples=%v isJsonCompatible(%s) = %v, want %v", fixedTuples, id, got, want)
			}
			if got := isExtraProof(refTable[id], ctx); got != want {
				t.Errorf("fixedTuples=%v isExtraProof(%s) = %v, want %v", fixedTuples, id, got, want)
			}
		}
	}
}

// Off, the short tuple: a missing optional inside the value is `null`, a rest stays spread, no decoder checks the length.
func TestTupleWire_OffKeepsTheShortTuple(t *testing.T) {
	wants := map[string]string{
		"pj":  "function pj_optStr(v){if(v[1]===undefined){if(v.length>1)v[1]=null}return v}",
		"rj":  "function rj_optStr(v){if(Array.isArray(v)){if(v[1]===null){v[1]=undefined}}return v}",
		"rjs": "function rjs_optStr(v){if(Array.isArray(v)){const t0=[];if(v.length>0){t0.push(v[0])}if(v.length>1){t0.push(v[1]===null?undefined:v[1])}for(let i0=2;i0<v.length;i0++){t0.push(v[i0])}v=t0}return v}",
		"cjr": "function cjr_optStr(v){if(Array.isArray(v)){const t0=[];if(v.length>0){t0.push(v[0])}if(v.length>1){t0.push(v[1]===null?undefined:v[1])}for(let i0=2;i0<v.length;i0++){t0.push(v[i0])}v=t0}return v}",
	}
	for _, family := range tupleWireFamilies {
		body, noop := compileTupleWire(t, family, "optStr", false)
		if want, live := wants[family.name]; live && body != want {
			t.Errorf("%s optStr:\nwant %s\ngot  %s", family.name, want, body)
		} else if !live && !noop {
			t.Errorf("%s optStr: JSON.stringify writes a short tuple as is, want noop, got %s", family.name, body)
		}
		// a rest of strings is the value's own JSON
		if body, noop := compileTupleWire(t, family, "rest", false); !noop {
			t.Errorf("%s rest: want noop, got %s", family.name, body)
		}
	}
}

// Off, a decoder whose only work is the rest loop keeps the loop's own array check alone, as main wrote it.
func TestTupleWire_OffRestDecodeChecksTheArrayOnce(t *testing.T) {
	for _, family := range tupleWireFamilies {
		if family.encode {
			continue
		}
		body, _ := compileTupleWire(t, family, "restBig", false)
		if got := strings.Count(body, "Array.isArray(v)"); got != 1 {
			t.Errorf("%s restBig: want one array check, got %d in %s", family.name, got, body)
		}
	}
}

// The one rule every decoder and parser reads: a marker comes back as `undefined`, unless it is a `null` the slot holds.
func TestWireTupleSlot_RestoresAbsent(t *testing.T) {
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	null := &reflection.RunType{ID: "nul", Kind: reflection.KindNull}
	flag := &reflection.RunType{ID: "flag", Kind: reflection.KindBoolean}
	union := func(members ...*reflection.RunType) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindUnion, Children: members}
	}
	for _, tc := range []struct {
		name         string
		child        *reflection.RunType
		plain, fixed bool
	}{
		{"number", num, true, true},
		{"null", null, false, true},
		{"number or null", union(num, null), false, true},
		{"number, boolean or null", union(num, flag, null), false, false},
		{"unknown", &reflection.RunType{Kind: reflection.KindUnknown}, false, false},
		{"nested null", union(num, union(flag, null)), false, false},
	} {
		ctx := &EmitContext{walker: &Walker{RefTable: map[string]*reflection.RunType{}}}
		optional := &reflection.RunType{Kind: reflection.KindTupleMember, Optional: true, Child: tc.child}
		if got := wireTupleSlotOf(optional, false, ctx).RestoresAbsent; got != tc.plain {
			t.Errorf("%s: plain = %v, want %v", tc.name, got, tc.plain)
		}
		if got := wireTupleSlotOf(optional, true, ctx).RestoresAbsent; got != tc.fixed {
			t.Errorf("%s: fixedTuples = %v, want %v", tc.name, got, tc.fixed)
		}
		required := &reflection.RunType{Kind: reflection.KindTupleMember, Child: tc.child}
		if wireTupleSlotOf(required, false, ctx).RestoresAbsent || wireTupleSlotOf(required, true, ctx).RestoresAbsent {
			t.Errorf("%s: a required slot restores nothing", tc.name)
		}
	}
}
