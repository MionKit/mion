package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// Every kind has a row: the wire shape it takes, or wireNone for a kind no emitter sees.
func TestWireShapeOf_EveryKindHasARow(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	rows := map[reflection.ReflectionKind]wireShape{
		reflection.KindNever: wireNever, reflection.KindAny: wireAnyValue, reflection.KindUnknown: wireAnyValue,
		reflection.KindVoid:   wireAbsent,
		reflection.KindObject: wireRaw, reflection.KindString: wireRaw,
		reflection.KindNumber: wireRaw, reflection.KindBoolean: wireRaw, reflection.KindSymbol: wireNonData,
		reflection.KindBigInt: wireText, reflection.KindNull: wireRaw, reflection.KindUndefined: wireAbsent,
		reflection.KindRegexp: wireNonData, reflection.KindLiteral: wireRaw, reflection.KindTemplateLiteral: wireRaw,
		reflection.KindProperty: wireMember, reflection.KindMethod: wireNonData, reflection.KindFunction: wireNonData,
		reflection.KindParameter: wireNonData, reflection.KindPromise: wireNonData, reflection.KindClass: wireObject,
		reflection.KindEnum: wireRaw, reflection.KindEnumMember: wireNone, reflection.KindUnion: wireUnion,
		reflection.KindIntersection: wireNone, reflection.KindArray: wireItems, reflection.KindTuple: wireTuple,
		reflection.KindTupleMember: wireMember, reflection.KindRest: wireNone, reflection.KindObjectLiteral: wireObject,
		reflection.KindIndexSignature: wireMember, reflection.KindPropertySignature: wireMember,
		reflection.KindMethodSignature: wireNonData, reflection.KindCallSignature: wireNonData,
		reflection.KindTypeParameter: wireNone, reflection.KindInfer: wireNone,
	}
	ctx := &EmitContext{walker: &Walker{}}
	for kind := reflection.KindNever; kind < 256; kind++ {
		known := reflection.FamilyOf(kind) != reflection.FamilyUnknown || kind == reflection.KindTypeParameter || kind == reflection.KindInfer
		want, ok := rows[kind]
		switch {
		case !known && !ok:
			continue
		case !ok:
			t.Errorf("kind %d has no row: say what its wire is", kind)
			continue
		}
		if got := wireShapeOf(&reflection.RunType{ID: "n", Kind: kind, Child: str}, ctx); got != want {
			t.Errorf("kind %d: wire shape %d, want %d", kind, got, want)
		}
	}
}

func TestWireShapeOf_ClassesAndLiterals(t *testing.T) {
	ctx := &EmitContext{walker: &Walker{}}
	cases := []struct {
		name string
		node *reflection.RunType
		want wireShape
	}{
		{"date", &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindDate}, wireText},
		{"url", &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindUrl}, wireText},
		{"map", &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindMap}, wireEntries},
		{"set", &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindSet}, wireItems},
		{"buffer", &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindNonSerializable}, wireNonData},
		{"bigint literal", &reflection.RunType{Kind: reflection.KindLiteral, Literal: "1n", Flags: []string{"bigint"}}, wireText},
		{"symbol literal", &reflection.RunType{Kind: reflection.KindLiteral, Flags: []string{"symbol"}}, wireNonData},
	}
	for _, tc := range cases {
		if got := wireShapeOf(tc.node, ctx); got != tc.want {
			t.Errorf("%s: wire shape %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestWireObjectOf_RolesAndPositions(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	fn := &reflection.RunType{ID: "fn", Kind: reflection.KindFunction}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{ID: "a", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: str},
		{ID: "b", Kind: reflection.KindProperty, Name: "b", IsSafeName: true, Child: num, Optional: true},
		{ID: "c", Kind: reflection.KindProperty, Name: "c", IsSafeName: true, Child: fn},
		{ID: "d", Kind: reflection.KindMethod, Name: "d"},
		{ID: "e", Kind: reflection.KindProperty, Name: "e", Child: str, IsStatic: true},
		{ID: "f", Kind: reflection.KindProperty, Name: "constructor", Child: str, Optional: true},
	}}
	ctx := &EmitContext{walker: &Walker{}}
	keyed := wireObjectOf(obj, ctx, wireKeyed)
	wantRoles := []memberRole{roleProp, roleProp, roleStripped, roleMethod, roleStatic, roleProp}
	for i, member := range keyed.Members {
		if member.Role != wantRoles[i] {
			t.Errorf("member %d role %d, want %d", i, member.Role, wantRoles[i])
		}
	}
	if keyed.Members[5].EnumGuard != true || keyed.Members[0].EnumGuard {
		t.Errorf("keyed: guards %v / %v", keyed.Members[5].EnumGuard, keyed.Members[0].EnumGuard)
	}
	compact := wireObjectOf(obj, ctx, wireCompact)
	if len(compact.Props()) != 3 || compact.Props()[1].Marker != "null" {
		t.Errorf("compact: props %d, b marker %q", len(compact.Props()), compact.Props()[1].Marker)
	}
	indexed := &reflection.RunType{ID: "rec", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{ID: "idx", Kind: reflection.KindIndexSignature, Index: str, Child: str}}}
	if !objectHasIndexSignature(indexed, ctx) {
		t.Error("an index signature keeps compact keyed")
	}
}

func TestWireTupleOf_FixedAndShort(t *testing.T) {
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	nullable := &reflection.RunType{ID: "nul", Kind: reflection.KindUnion, Children: []*reflection.RunType{num, {ID: "null", Kind: reflection.KindNull}}}
	pos := func(i int) *int { return &i }
	tuple := &reflection.RunType{ID: "tup", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{ID: "t0", Kind: reflection.KindTupleMember, Child: num, Position: pos(0)},
		{ID: "t1", Kind: reflection.KindTupleMember, Child: nullable, Position: pos(1)},
		{ID: "t2", Kind: reflection.KindTupleMember, Child: num, Optional: true, Position: pos(2)},
		{ID: "t3", Kind: reflection.KindTupleMember, Child: num, Flags: []string{"rest"}, Position: pos(3)},
	}}
	short := wireTupleOf(tuple, &EmitContext{walker: &Walker{}})
	if short.Fixed || short.Reshaped() || short.RestIndex != 3 || short.Slots[2].Absent != "null" || short.Slots[0].BatchNull {
		t.Errorf("short tuple: %+v", short)
	}
	fixed := wireTupleOf(tuple, &EmitContext{walker: &Walker{FixedTuples: true}})
	if !fixed.Reshaped() || fixed.Slots[2].Absent != "null" || !fixed.Slots[0].BatchNull || fixed.Slots[1].BatchNull {
		t.Errorf("fixed tuple: %+v", fixed)
	}
	if !fixed.HasOptional() || fixed.AllRequired() || fixed.MiddleRest() {
		t.Errorf("fixed tuple flags: optional %v, all required %v, middle rest %v", fixed.HasOptional(), fixed.AllRequired(), fixed.MiddleRest())
	}
	pair := &reflection.RunType{ID: "pair", Kind: reflection.KindTuple, Children: tuple.Children[:2]}
	if model := wireTupleOf(pair, &EmitContext{walker: &Walker{}}); !model.AllRequired() || model.HasOptional() || model.RestIndex != -1 {
		t.Errorf("pair tuple: %+v", model)
	}
	middle := &reflection.RunType{ID: "mid", Kind: reflection.KindTuple, Children: []*reflection.RunType{tuple.Children[3], tuple.Children[0]}}
	if !wireTupleOf(middle, &EmitContext{walker: &Walker{}}).MiddleRest() {
		t.Error("a rest before a required slot is a middle rest")
	}
	wantRoles := []tupleSlotRole{slotRequired, slotRequired, slotOptional, slotRest}
	for i, slot := range fixed.Slots {
		if slot.Role != wantRoles[i] {
			t.Errorf("slot %d role %d, want %d", i, slot.Role, wantRoles[i])
		}
	}
}

func TestWireRootWrapped_OnlyUndefinedAndVoid(t *testing.T) {
	for kind := reflection.KindNever; kind < 255; kind++ {
		want := kind == reflection.KindUndefined || kind == reflection.KindVoid
		if got := wireRootWrapped(&reflection.RunType{Kind: kind}); got != want {
			t.Errorf("kind %d: wrapped %v, want %v", kind, got, want)
		}
	}
	if wireRootWrapped(nil) {
		t.Error("a nil root is not wrapped")
	}
}

// The model is built once per node and form in a walk: a second read shares the first one's members.
func TestWireModel_Memoised(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	obj := &reflection.RunType{ID: "o", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{ID: "a", Kind: reflection.KindPropertySignature, Name: "a", Child: str}}}
	tuple := &reflection.RunType{ID: "t", Kind: reflection.KindTuple, Children: []*reflection.RunType{
		{ID: "m", Kind: reflection.KindTupleMember, Child: str}}}
	ctx := &EmitContext{walker: &Walker{}}
	if first, again := wireObjectOf(obj, ctx, wireKeyed), wireObjectOf(obj, ctx, wireKeyed); &first.Members[0] != &again.Members[0] {
		t.Error("wireObjectOf rebuilt the model")
	}
	if keyed, compact := wireObjectOf(obj, ctx, wireKeyed), wireObjectOf(obj, ctx, wireCompact); &keyed.Members[0] == &compact.Members[0] {
		t.Error("the keyed and compact forms share one model")
	}
	if first, again := wireTupleOf(tuple, ctx), wireTupleOf(tuple, ctx); &first.Slots[0] != &again.Slots[0] {
		t.Error("wireTupleOf rebuilt the model")
	}
}
