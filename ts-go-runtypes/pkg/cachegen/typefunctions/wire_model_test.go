package typefunctions

import (
	"strconv"
	"testing"
	"time"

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
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		want, ok := rows[kind]
		if !ok {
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
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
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

// Every kind has a row: the JSON kinds its wire can be, keyed and compact. A node no emitter writes has none.
func TestJsonKindsVisitor_EveryKindHasARow(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	notNull := jsonEveryKind &^ jsonNull
	rows := map[reflection.ReflectionKind]jsonKinds{
		reflection.KindNever: 0, reflection.KindAny: jsonEveryKind, reflection.KindUnknown: jsonEveryKind,
		reflection.KindVoid: jsonNull, reflection.KindObject: jsonObject | jsonArray, reflection.KindString: jsonString,
		reflection.KindNumber: jsonNumber, reflection.KindBoolean: jsonBoolean, reflection.KindSymbol: 0,
		reflection.KindBigInt: jsonString, reflection.KindNull: jsonNull, reflection.KindUndefined: jsonNull,
		reflection.KindRegexp: 0, reflection.KindLiteral: jsonNull, reflection.KindTemplateLiteral: jsonString,
		reflection.KindProperty: jsonString, reflection.KindMethod: 0, reflection.KindFunction: 0,
		reflection.KindParameter: 0, reflection.KindPromise: 0, reflection.KindClass: notNull,
		reflection.KindEnum: jsonString | jsonNumber, reflection.KindEnumMember: 0, reflection.KindUnion: 0,
		reflection.KindIntersection: 0, reflection.KindArray: jsonArray, reflection.KindTuple: jsonArray,
		reflection.KindTupleMember: jsonString, reflection.KindRest: 0, reflection.KindObjectLiteral: jsonObject,
		reflection.KindIndexSignature: jsonString, reflection.KindPropertySignature: jsonString,
		reflection.KindMethodSignature: 0, reflection.KindCallSignature: 0,
		reflection.KindTypeParameter: 0, reflection.KindInfer: 0,
	}
	shapes := map[wireShape]bool{}
	for kind := reflection.KindNever; kind < reflection.NumKinds; kind++ {
		want, ok := rows[kind]
		if !ok {
			t.Errorf("kind %d has no row: say which JSON kinds it writes", kind)
			continue
		}
		node := &reflection.RunType{ID: "n", Kind: kind, Child: str, TypeName: "User"}
		ctx := &EmitContext{walker: &Walker{RefTable: map[string]*reflection.RunType{"str": str, "n": node}}}
		shapes[wireShapeOf(node, ctx)] = true
		if got := jsonKindsVisitor(node, ctx, wireKeyed); got != want {
			t.Errorf("kind %d: json kinds %06b, want %06b", kind, got, want)
		}
	}
	// The one shape a bare node per kind misses: a Map writes its entries as an array.
	mapNode := &reflection.RunType{ID: "m", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, Children: []*reflection.RunType{str, str}}
	mapCtx := &EmitContext{walker: &Walker{RefTable: map[string]*reflection.RunType{"str": str, "m": mapNode}}}
	shapes[wireShapeOf(mapNode, mapCtx)] = true
	if got := jsonKindsVisitor(mapNode, mapCtx, wireKeyed); got != jsonArray {
		t.Errorf("Map: json kinds %06b, want %06b", got, jsonArray)
	}
	for shape := range wireShapeCount {
		if !shapes[shape] {
			t.Errorf("wire shape %d is reached by no row", shape)
		}
	}
}

func TestJsonKindsVisitor_FormsAndClasses(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	date := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{ID: "pa", Kind: reflection.KindPropertySignature, Name: "a", Child: makeRef("str")},
	}}
	union := &reflection.RunType{ID: "uni", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("str"), makeRef("obj")}}
	ctx := &EmitContext{walker: &Walker{RefTable: map[string]*reflection.RunType{"str": str, "dat": date, "obj": obj, "uni": union}}}
	cases := []struct {
		name string
		node *reflection.RunType
		form wireForm
		want jsonKinds
	}{
		{"date writes a string", date, wireKeyed, jsonString},
		{"map writes entries", &reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindMap}, wireKeyed, jsonArray},
		{"string literal", &reflection.RunType{Kind: reflection.KindLiteral, Literal: "a"}, wireKeyed, jsonString},
		{"boolean literal", &reflection.RunType{Kind: reflection.KindLiteral, Literal: true}, wireKeyed, jsonBoolean},
		{"object, keyed", obj, wireKeyed, jsonObject},
		{"object, compact positional", obj, wireCompact, jsonArray},
		{"union: its members' kinds", union, wireKeyed, jsonString | jsonObject},
	}
	for _, tc := range cases {
		if got := jsonKindsVisitor(tc.node, ctx, tc.form); got != tc.want {
			t.Errorf("%s: json kinds %06b, want %06b", tc.name, got, tc.want)
		}
	}
}

func TestDecodeClassOf_ReadBackPerNode(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	cases := []struct {
		name string
		node *reflection.RunType
		want string
	}{
		{"string is raw", str, decodeRaw},
		{"bigint", &reflection.RunType{ID: "big", Kind: reflection.KindBigInt}, "bigint"},
		{"bigint literal decodes as any bigint", &reflection.RunType{ID: "b1n", Kind: reflection.KindLiteral, Literal: "1n", Flags: []string{"bigint"}}, "bigint"},
		{"date", &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}, "text:" + strconv.Itoa(int(reflection.SubKindDate))},
		{"undefined", &reflection.RunType{ID: "und", Kind: reflection.KindUndefined}, "undefined"},
		{"named class", &reflection.RunType{ID: "usr", Kind: reflection.KindClass, TypeName: "User"}, "class:usr"},
		{"map decodes as itself", &reflection.RunType{ID: "map", Kind: reflection.KindClass, SubKind: reflection.SubKindMap}, "member:map"},
	}
	for _, tc := range cases {
		ctx := &EmitContext{walker: &Walker{RefTable: map[string]*reflection.RunType{"str": str, tc.node.ID: tc.node}}}
		if got := decodeClassOf(tc.node, ctx, wireKeyed); got != tc.want {
			t.Errorf("%s: decode class %q, want %q", tc.name, got, tc.want)
		}
	}
}

// A union is tagged only where two arms write the same JSON kind and read it back differently; then every arm is.
func TestNeedsDiscriminator_OnlyOnCollision(t *testing.T) {
	str := unionArm{jsonString, decodeRaw}
	num := unionArm{jsonNumber, decodeRaw}
	date := unionArm{jsonString, "text:date"}
	big := unionArm{jsonString, "bigint"}
	arr := unionArm{jsonArray, decodeRaw}
	obj := unionArm{jsonObject, "member:obj"}
	class := unionArm{jsonEveryKind &^ jsonNull, "class:usr"}
	cases := []struct {
		name string
		arms []unionArm
		want bool
	}{
		{"string | number", []unionArm{str, num}, false},
		{"Date | number", []unionArm{date, num}, false},
		{"Date | string", []unionArm{date, str}, true},
		{"Date | bigint", []unionArm{date, big}, true},
		{"Date | string | number: a partial collision tags them all", []unionArm{date, str, num}, true},
		{"string[] | object", []unionArm{arr, obj}, false},
		{"named class | number", []unionArm{class, num}, true},
		{"named class alone", []unionArm{class}, false},
	}
	for _, tc := range cases {
		if got := needsDiscriminator(tc.arms); got != tc.want {
			t.Errorf("%s: needsDiscriminator = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestUnionKindsOf_NestedNullableObjectsLayOutOnce: nested union kinds memoize inside the outer layout, not 4^depth layouts.
func TestUnionKindsOf_NestedNullableObjectsLayOutOnce(t *testing.T) {
	const depth = 12
	nodes := []*reflection.RunType{
		{ID: "nul", Kind: reflection.KindNull},
		{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
	}
	for level := 0; level <= depth; level++ {
		id := "L" + strconv.Itoa(level)
		props := []*reflection.RunType{{Kind: reflection.KindPropertySignature, Name: "t", IsSafeName: true, Child: makeRef("dat")}}
		if level < depth {
			next := "U" + strconv.Itoa(level+1)
			nodes = append(nodes, &reflection.RunType{ID: next, Kind: reflection.KindUnion,
				Children: []*reflection.RunType{makeRef("L" + strconv.Itoa(level+1)), makeRef("nul")}})
			for _, name := range []string{"a", "b", "c", "d"} {
				props = append(props, &reflection.RunType{Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true,
					Optional: true, Child: makeRef(next)})
			}
		}
		nodes = append(nodes, &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral, Children: props})
	}
	root := &reflection.RunType{ID: "U0", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("L0"), makeRef("nul")}}
	ctx := layoutCtx(t, append(nodes, root))
	done := make(chan jsonKinds, 1)
	go func() { done <- jsonKindsVisitor(root, ctx, wireKeyed) }()
	select {
	case kinds := <-done:
		if kinds != jsonObject|jsonNull {
			t.Fatalf("kinds = %v, want object | null", kinds)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("jsonKindsVisitor took over 10s: nested union layouts are not memoized")
	}
}

// TestUnionKinds_RecursiveUnionSettles: a union read inside its own layout starts from no kinds, so `{a: R} | {a: Date}`
// keeps `a` bare (R writes an object, Date a string) where reading R as every kind would pair it.
func TestUnionKinds_RecursiveUnionSettles(t *testing.T) {
	prop := func(child string) []*reflection.RunType {
		return []*reflection.RunType{{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef(child)}}
	}
	nodes := map[string]*reflection.RunType{
		"dat":  {ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		"nul":  {ID: "nul", Kind: reflection.KindNull},
		"oRec": {ID: "oRec", Kind: reflection.KindObjectLiteral, Children: prop("rec")},
		"oDat": {ID: "oDat", Kind: reflection.KindObjectLiteral, Children: prop("dat")},
		"rec":  {ID: "rec", Kind: reflection.KindUnion, IsCircular: true, Children: []*reflection.RunType{makeRef("oRec"), makeRef("oDat")}},
		"recN": {ID: "recN", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("rec2"), makeRef("nul")}},
		"oNxt": {ID: "oNxt", Kind: reflection.KindObjectLiteral, Children: prop("recN")},
		"rec2": {ID: "rec2", Kind: reflection.KindUnion, IsCircular: true, Children: []*reflection.RunType{makeRef("oNxt"), makeRef("oDat")}},
	}
	for _, id := range []string{"rec", "rec2"} {
		ctx := &EmitContext{walker: &Walker{RefTable: nodes}}
		layout := buildFlatLayoutForm(nodes[id], ctx, wireKeyed, false)
		if layout.NeedsDiscriminator || len(layout.MergedProps) != 1 || layout.MergedProps[0].NeedsDiscriminator {
			t.Errorf("%s: want a bare union and a bare merged prop, got %+v", id, layout)
		}
		if layout.WireKinds != jsonObject {
			t.Errorf("%s: wire kinds %06b, want object", id, layout.WireKinds)
		}
	}
}

// TestUnionWire_SameOnEveryTarget: a named class decides the union's wire by its type alone, so `Tick[] | string[]`
// lays out the same under node, scriptc, and scriptc with Tick registered.
func TestUnionWire_SameOnEveryTarget(t *testing.T) {
	nodes := map[string]*reflection.RunType{
		"str":  {ID: "str", Kind: reflection.KindString},
		"tick": {ID: "tick", Kind: reflection.KindClass, TypeName: "Tick", Children: []*reflection.RunType{{Kind: reflection.KindProperty, Name: "n", IsSafeName: true, Child: makeRef("str")}}},
		"aT":   {ID: "aT", Kind: reflection.KindArray, Child: makeRef("tick")},
		"aS":   {ID: "aS", Kind: reflection.KindArray, Child: makeRef("str")},
		"u":    {ID: "u", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("aT"), makeRef("aS")}},
	}
	walkers := map[string]*Walker{
		"node":            {RefTable: nodes, Profile: typedProfile(false)},
		"scriptc":         {RefTable: nodes, Profile: scriptcProfile()},
		"scriptc + class": {RefTable: nodes, Profile: scriptcProfile(), ClassRegistrations: map[string]ClassRegistration{"tick": {HasSerialize: true}}},
	}
	for name, walker := range walkers {
		layout := buildFlatLayoutForm(nodes["u"], &EmitContext{walker: walker}, wireKeyed, false)
		if !layout.NeedsDiscriminator {
			t.Errorf("%s: Tick[] | string[] writes bare, want [index, value] on every target", name)
		}
	}
}

// TestUnionKindsOf_ChainedRecursiveUnionsLayOutOnce: a nested union that read only its own assumed kinds is memoized,
// so `U_k = {a: U_k; b: U_k+1} | {a: Date}` does not take 2^depth layouts (depth 18 took over 10s).
func TestUnionKindsOf_ChainedRecursiveUnionsLayOutOnce(t *testing.T) {
	const depth = 18
	nodes := []*reflection.RunType{{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}}
	prop := func(name, child string) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindPropertySignature, Name: name, IsSafeName: true, Child: makeRef(child)}
	}
	nodes = append(nodes, &reflection.RunType{ID: "oDat", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{prop("a", "dat")}})
	for level := 0; level <= depth; level++ {
		u, o := "U"+strconv.Itoa(level), "O"+strconv.Itoa(level)
		props := []*reflection.RunType{prop("a", u)}
		if level < depth {
			props = append(props, prop("b", "U"+strconv.Itoa(level+1)))
		}
		nodes = append(nodes,
			&reflection.RunType{ID: o, Kind: reflection.KindObjectLiteral, Children: props},
			&reflection.RunType{ID: u, Kind: reflection.KindUnion, IsCircular: true, Children: []*reflection.RunType{makeRef(o), makeRef("oDat")}})
	}
	ctx := layoutCtx(t, nodes)
	done := make(chan FlatLayout, 1)
	go func() { done <- buildFlatLayoutForm(ctx.ResolveRef(makeRef("U0")), ctx, wireKeyed, false) }()
	select {
	case layout := <-done:
		if layout.NeedsDiscriminator || layout.WireKinds != jsonObject {
			t.Fatalf("want a bare object union, got %+v", layout)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("layout took over 10s: chained recursive unions are not memoized")
	}
}
