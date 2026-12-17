package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// layoutCtx mirrors jsonCompatCtx (jsoncompat_test.go:12) — a hollow
// walker with just a RefTable so buildFlatLayout's ResolveRef calls
// succeed.
func layoutCtx(t *testing.T, runTypes []*reflection.RunType) *EmitContext {
	t.Helper()
	refTable := make(map[string]*reflection.RunType, len(runTypes))
	for _, rt := range runTypes {
		if rt == nil || rt.ID == "" {
			continue
		}
		refTable[rt.ID] = rt
	}
	return &EmitContext{walker: &Walker{RefTable: refTable}}
}

// TestBuildFlatLayout_AtomicOnly — `string | number | boolean` has no
// object members; every member writes its own JSON kind as is, so none is paired.
func TestBuildFlatLayout_AtomicOnly(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	boolean := &reflection.RunType{ID: "bln", Kind: reflection.KindBoolean}
	union := &reflection.RunType{
		ID: "uni", Kind: reflection.KindUnion,
		Children:          []*reflection.RunType{makeRef("str"), makeRef("num"), makeRef("bln")},
		SafeUnionChildren: []*reflection.RunType{makeRef("str"), makeRef("num"), makeRef("bln")},
	}
	ctx := layoutCtx(t, []*reflection.RunType{str, num, boolean, union})

	layout := buildFlatLayout(union, ctx)

	if len(layout.ObjectMembers) != 0 {
		t.Fatalf("expected 0 ObjectMembers, got %d", len(layout.ObjectMembers))
	}
	if len(layout.AtomicMembers) != 3 {
		t.Fatalf("expected 3 AtomicMembers, got %d", len(layout.AtomicMembers))
	}
	for i, m := range layout.AtomicMembers {
		if m.OriginalIndex != i {
			t.Errorf("AtomicMembers[%d].OriginalIndex = %d, want %d", i, m.OriginalIndex, i)
		}
	}
	if layout.NeedsDiscriminator || !layout.RoundTripsRaw {
		t.Errorf("expected a raw union with no pair, got %+v", layout)
	}
	if len(layout.MergedProps) != 0 {
		t.Errorf("expected 0 MergedProps, got %d", len(layout.MergedProps))
	}
}

// TestBuildFlatLayout_MixedAtomicAndObject — `string | {a: number}`.
// One of each bucket. Both members are JSON-compatible so the union
// round-trips raw: no pair, identity decode.
func TestBuildFlatLayout_MixedAtomicAndObject(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	propA := &reflection.RunType{ID: "pa", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("num")}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pa")}}
	union := &reflection.RunType{
		ID: "uni", Kind: reflection.KindUnion,
		Children:          []*reflection.RunType{makeRef("str"), makeRef("obj")},
		SafeUnionChildren: []*reflection.RunType{makeRef("str"), makeRef("obj")},
	}
	ctx := layoutCtx(t, []*reflection.RunType{str, num, propA, obj, union})

	layout := buildFlatLayout(union, ctx)

	if len(layout.AtomicMembers) != 1 || layout.AtomicMembers[0].Resolved.ID != "str" {
		t.Fatalf("expected single AtomicMembers={str}, got %+v", layout.AtomicMembers)
	}
	if layout.AtomicMembers[0].OriginalIndex != 0 {
		t.Errorf("expected str at OriginalIndex 0, got %d", layout.AtomicMembers[0].OriginalIndex)
	}
	if len(layout.ObjectMembers) != 1 || layout.ObjectMembers[0].Resolved.ID != "obj" {
		t.Fatalf("expected single ObjectMembers={obj}, got %+v", layout.ObjectMembers)
	}
	if layout.NeedsDiscriminator || !layout.RoundTripsRaw {
		t.Errorf("expected a raw union with no pair (both members JSON-compatible), got %+v", layout)
	}
	if len(layout.MergedProps) != 1 || layout.MergedProps[0].Name != "a" {
		t.Fatalf("expected MergedProps=[{a}], got %+v", layout.MergedProps)
	}
}

// TestBuildFlatLayout_SharedShapeAllRequired —
// `{a: string, b: number} | {a: string, b: number}`. Degenerate
// shared-shape union: every merged prop appears in every member and
// no declaration is optional → Required=true on every prop, one candidate each.
func TestBuildFlatLayout_SharedShapeAllRequired(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	paA := &reflection.RunType{ID: "paA", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("str")}
	pbA := &reflection.RunType{ID: "pbA", Kind: reflection.KindProperty, Name: "b", IsSafeName: true, Child: makeRef("num")}
	paB := &reflection.RunType{ID: "paB", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("str")}
	pbB := &reflection.RunType{ID: "pbB", Kind: reflection.KindProperty, Name: "b", IsSafeName: true, Child: makeRef("num")}
	objA := &reflection.RunType{ID: "obA", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("paA"), makeRef("pbA")}}
	objB := &reflection.RunType{ID: "obB", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("paB"), makeRef("pbB")}}
	union := &reflection.RunType{
		ID: "uni", Kind: reflection.KindUnion,
		Children:          []*reflection.RunType{makeRef("obA"), makeRef("obB")},
		SafeUnionChildren: []*reflection.RunType{makeRef("obA"), makeRef("obB")},
	}
	ctx := layoutCtx(t, []*reflection.RunType{str, num, paA, pbA, paB, pbB, objA, objB, union})

	layout := buildFlatLayout(union, ctx)

	if len(layout.MergedProps) != 2 {
		t.Fatalf("expected 2 MergedProps, got %d", len(layout.MergedProps))
	}
	for _, mp := range layout.MergedProps {
		if !mp.Required {
			t.Errorf("merged prop %q: expected Required=true, got false", mp.Name)
		}
		// child refs share the same ID across the two members → candidates dedupe to 1.
		if len(mp.Candidates) != 1 {
			t.Errorf("merged prop %q: expected 1 candidate after dedupe, got %d", mp.Name, len(mp.Candidates))
		}
	}
}

// TestBuildFlatLayout_CollidingCandidateNeedsDiscriminator —
// `{a: string} | {a: bigint}`. Merged prop `a` has two candidates, both written as a JSON string and read back
// differently, so each is written `[candidateIndex, value]`.
func TestBuildFlatLayout_CollidingCandidateNeedsDiscriminator(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	big := &reflection.RunType{ID: "big", Kind: reflection.KindBigInt}
	paStr := &reflection.RunType{ID: "paS", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("str")}
	paBig := &reflection.RunType{ID: "paB", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("big")}
	objS := &reflection.RunType{ID: "obS", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("paS")}}
	objB := &reflection.RunType{ID: "obB", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("paB")}}
	union := &reflection.RunType{
		ID: "uni", Kind: reflection.KindUnion,
		Children:          []*reflection.RunType{makeRef("obS"), makeRef("obB")},
		SafeUnionChildren: []*reflection.RunType{makeRef("obS"), makeRef("obB")},
	}
	ctx := layoutCtx(t, []*reflection.RunType{str, big, paStr, paBig, objS, objB, union})

	layout := buildFlatLayout(union, ctx)

	if len(layout.MergedProps) != 1 {
		t.Fatalf("expected 1 MergedProp, got %d", len(layout.MergedProps))
	}
	mp := layout.MergedProps[0]
	if len(mp.Candidates) != 2 {
		t.Fatalf("expected 2 candidates (string + bigint), got %d", len(mp.Candidates))
	}
	if !mp.NeedsDiscriminator {
		t.Errorf("expected the candidates to need the discriminator")
	}
	if !mp.Required {
		t.Errorf("expected Required=true (every member declares `a` non-optionally), got false")
	}
}

// TestBuildFlatLayout_SameTypeIDCandidatesDeduped —
// `{a: string} | {a: string}`. Both members carry the same canonical
// child ref → candidates collapse to 1.
func TestBuildFlatLayout_SameTypeIDCandidatesDeduped(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	pa1 := &reflection.RunType{ID: "pa1", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("str")}
	pa2 := &reflection.RunType{ID: "pa2", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("str")}
	objA := &reflection.RunType{ID: "obA", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pa1")}}
	objB := &reflection.RunType{ID: "obB", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pa2")}}
	union := &reflection.RunType{
		ID: "uni", Kind: reflection.KindUnion,
		Children:          []*reflection.RunType{makeRef("obA"), makeRef("obB")},
		SafeUnionChildren: []*reflection.RunType{makeRef("obA"), makeRef("obB")},
	}
	ctx := layoutCtx(t, []*reflection.RunType{str, pa1, pa2, objA, objB, union})

	layout := buildFlatLayout(union, ctx)

	if len(layout.MergedProps) != 1 {
		t.Fatalf("expected 1 MergedProp, got %d", len(layout.MergedProps))
	}
	if len(layout.MergedProps[0].Candidates) != 1 {
		t.Errorf("expected 1 candidate (deduped by ChildRef.ID=str), got %d", len(layout.MergedProps[0].Candidates))
	}
}

// TestBuildFlatLayout_OptionalOnOneMember —
// `{a: string} | {a?: string}`. The optional declaration drives
// Required=false even though every member carries the prop.
func TestBuildFlatLayout_OptionalOnOneMember(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	paReq := &reflection.RunType{ID: "paR", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("str")}
	paOpt := &reflection.RunType{ID: "paO", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Optional: true, Child: makeRef("str")}
	objR := &reflection.RunType{ID: "obR", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("paR")}}
	objO := &reflection.RunType{ID: "obO", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("paO")}}
	union := &reflection.RunType{
		ID: "uni", Kind: reflection.KindUnion,
		Children:          []*reflection.RunType{makeRef("obR"), makeRef("obO")},
		SafeUnionChildren: []*reflection.RunType{makeRef("obR"), makeRef("obO")},
	}
	ctx := layoutCtx(t, []*reflection.RunType{str, paReq, paOpt, objR, objO, union})

	layout := buildFlatLayout(union, ctx)

	if len(layout.MergedProps) != 1 {
		t.Fatalf("expected 1 MergedProp, got %d", len(layout.MergedProps))
	}
	if layout.MergedProps[0].Required {
		t.Errorf("expected Required=false (one member is optional), got true")
	}
}

// TestBuildFlatLayout_IndexSigFallsBackToAtomic —
// `{[k: string]: number} | {b: boolean}`. An indexed object can't be
// merged (its dynamic keys would collide with the merged-set
// discriminator) so it lands in AtomicMembers; the second object is
// the sole ObjectMember.
func TestBuildFlatLayout_IndexSigFallsBackToAtomic(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	boolean := &reflection.RunType{ID: "bln", Kind: reflection.KindBoolean}
	idxSig := &reflection.RunType{ID: "idx", Kind: reflection.KindIndexSignature, IndexT: makeRef("str"), Child: makeRef("num")}
	propB := &reflection.RunType{ID: "pb", Kind: reflection.KindProperty, Name: "b", IsSafeName: true, Child: makeRef("bln")}
	objIdx := &reflection.RunType{ID: "obI", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("idx")}}
	objB := &reflection.RunType{ID: "obB", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pb")}}
	union := &reflection.RunType{
		ID: "uni", Kind: reflection.KindUnion,
		Children:          []*reflection.RunType{makeRef("obI"), makeRef("obB")},
		SafeUnionChildren: []*reflection.RunType{makeRef("obI"), makeRef("obB")},
	}
	ctx := layoutCtx(t, []*reflection.RunType{str, num, boolean, idxSig, propB, objIdx, objB, union})

	layout := buildFlatLayout(union, ctx)

	if len(layout.AtomicMembers) != 1 || layout.AtomicMembers[0].Resolved.ID != "obI" {
		t.Fatalf("expected indexed object in AtomicMembers, got %+v", layout.AtomicMembers)
	}
	if layout.AtomicMembers[0].OriginalIndex != 0 {
		t.Errorf("expected OriginalIndex=0 (preserves SafeUnionChildren position), got %d", layout.AtomicMembers[0].OriginalIndex)
	}
	if len(layout.ObjectMembers) != 1 || layout.ObjectMembers[0].Resolved.ID != "obB" {
		t.Fatalf("expected non-indexed object in ObjectMembers, got %+v", layout.ObjectMembers)
	}
	// Record member + plain object member, both JSON-compatible ⇒ the union round-trips raw with no pair.
	if layout.NeedsDiscriminator || !layout.RoundTripsRaw {
		t.Errorf("expected a raw union with no pair (record + object, both JSON-compatible), got %+v", layout)
	}
}

// TestBuildFlatLayout_ClassWithSubKindFallsBackToAtomic — Date / Map /
// Set / etc carry a non-default SubKind and don't expose a stable
// per-name property surface, so they land in AtomicMembers. A Date writes a string and the
// object an object: no pair, yet the union does not round-trip raw.
func TestBuildFlatLayout_ClassWithSubKindFallsBackToAtomic(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	propB := &reflection.RunType{ID: "pb", Kind: reflection.KindProperty, Name: "b", IsSafeName: true, Child: makeRef("str")}
	date := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pb")}}
	union := &reflection.RunType{
		ID: "uni", Kind: reflection.KindUnion,
		Children:          []*reflection.RunType{makeRef("dat"), makeRef("obj")},
		SafeUnionChildren: []*reflection.RunType{makeRef("dat"), makeRef("obj")},
	}
	ctx := layoutCtx(t, []*reflection.RunType{str, propB, date, obj, union})

	layout := buildFlatLayout(union, ctx)

	if len(layout.AtomicMembers) != 1 || layout.AtomicMembers[0].Resolved.ID != "dat" {
		t.Fatalf("expected Date in AtomicMembers, got %+v", layout.AtomicMembers)
	}
	if len(layout.ObjectMembers) != 1 || layout.ObjectMembers[0].Resolved.ID != "obj" {
		t.Fatalf("expected obj in ObjectMembers, got %+v", layout.ObjectMembers)
	}
	if layout.NeedsDiscriminator || layout.RoundTripsRaw {
		t.Errorf("expected bare members that do not round-trip raw, got %+v", layout)
	}
}

// TestBuildFlatLayout_MethodMemberMarksStrippedCandidate: a method member is dropped like a function-typed property.
// A sibling's same-name survivor needs HasStrippedCandidate, or its string codec runs on the function (both spellings).
func TestBuildFlatLayout_MethodMemberMarksStrippedCandidate(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	fn := &reflection.RunType{ID: "fn", Kind: reflection.KindFunction}
	f0Opt := &reflection.RunType{ID: "f0o", Kind: reflection.KindProperty, Name: "f0", IsSafeName: true, Optional: true, Child: makeRef("str")}
	f0Method := &reflection.RunType{ID: "f0m", Kind: reflection.KindMethodSignature, Name: "f0", IsSafeName: true}
	f1Opt := &reflection.RunType{ID: "f1o", Kind: reflection.KindProperty, Name: "f1", IsSafeName: true, Optional: true, Child: makeRef("str")}
	f1FnProp := &reflection.RunType{ID: "f1f", Kind: reflection.KindProperty, Name: "f1", IsSafeName: true, Child: makeRef("fn")}
	objA := &reflection.RunType{ID: "obA", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("f0o"), makeRef("f1o")}}
	// keep holds data, so objB is not an all-skipped arm the union drops whole.
	keep := &reflection.RunType{ID: "kp", Kind: reflection.KindProperty, Name: "keep", IsSafeName: true, Child: makeRef("str")}
	objB := &reflection.RunType{ID: "obB", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("f0m"), makeRef("f1f"), makeRef("kp")}}
	union := &reflection.RunType{
		ID: "uni", Kind: reflection.KindUnion,
		Children:          []*reflection.RunType{makeRef("obA"), makeRef("obB")},
		SafeUnionChildren: []*reflection.RunType{makeRef("obA"), makeRef("obB")},
	}
	ctx := layoutCtx(t, []*reflection.RunType{str, fn, f0Opt, f0Method, f1Opt, f1FnProp, keep, objA, objB, union})

	layout := buildFlatLayout(union, ctx)

	if len(layout.MergedProps) != 3 {
		t.Fatalf("expected 3 MergedProps (f0, f1, keep), got %d", len(layout.MergedProps))
	}
	for _, mp := range layout.MergedProps {
		if mp.Name == "keep" {
			continue
		}
		if len(mp.Candidates) != 1 {
			t.Errorf("MergedProps[%s]: expected the function candidate dropped (1 surviving), got %d", mp.Name, len(mp.Candidates))
		}
		if !mp.HasStrippedCandidate {
			t.Errorf("MergedProps[%s].HasStrippedCandidate = false, want true (sibling member declares it function-typed)", mp.Name)
		}
		if mp.Required {
			t.Errorf("MergedProps[%s].Required = true, want false (stripped sibling can omit it)", mp.Name)
		}
	}
}

// TestNullableClassCandidate_OnlyNamedUserClasses: the serializer-null check names a user class, never a built-in.
func TestNullableClassCandidate_OnlyNamedUserClasses(t *testing.T) {
	nul := FlatPropCandidate{Resolved: &reflection.RunType{Kind: reflection.KindNull}, Arm: unionArm{kinds: jsonNull}}
	cases := []struct {
		cand *reflection.RunType
		want string
	}{
		{&reflection.RunType{Kind: reflection.KindClass, TypeName: "Tick"}, "Tick"},
		{&reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindDate, TypeName: "Date"}, ""},
		{&reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindUrl, TypeName: "URL"}, ""},
		{&reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindMap, TypeName: "Map"}, ""},
		{&reflection.RunType{Kind: reflection.KindClass, SubKind: reflection.SubKindSet, TypeName: "Set"}, ""},
	}
	for _, tc := range cases {
		mp := FlatMergedProp{Candidates: []FlatPropCandidate{{Resolved: tc.cand, Arm: unionArm{kinds: jsonObject}}, nul}}
		if got := mp.nullableClassCandidate(0); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.cand.TypeName, got, tc.want)
		}
	}
}

// TestUnionMayReachItself: only a union whose ref closure holds a flagged circular node takes the fixpoint path,
// through a walker that has a ref table or only a resolver.
func TestUnionMayReachItself(t *testing.T) {
	prop := func(child string) []*reflection.RunType {
		return []*reflection.RunType{{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef(child)}}
	}
	nodes := map[string]*reflection.RunType{
		"dat":  {ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate},
		"oDat": {ID: "oDat", Kind: reflection.KindObjectLiteral, Children: prop("dat")},
		"oRec": {ID: "oRec", Kind: reflection.KindObjectLiteral, Children: prop("rec")},
		"rec":  {ID: "rec", Kind: reflection.KindUnion, IsCircular: true, Children: []*reflection.RunType{makeRef("oRec"), makeRef("oDat")}},
		"oIn":  {ID: "oIn", Kind: reflection.KindObjectLiteral, Children: prop("rec")},
		"uses": {ID: "uses", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("oIn"), makeRef("oDat")}},
		"flat": {ID: "flat", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("oDat"), makeRef("dat")}},
	}
	want := map[string]bool{"rec": true, "uses": true, "flat": false}
	byTable := &EmitContext{walker: &Walker{RefTable: nodes}}
	byResolver := &EmitContext{walker: &Walker{derefFn: func(rt *reflection.RunType) *reflection.RunType { return nodes[rt.ID] }}}
	for id, reaches := range want {
		for name, ctx := range map[string]*EmitContext{"table": byTable, "resolver": byResolver} {
			if got := unionMayReachItself(nodes[id], ctx); got != reaches {
				t.Errorf("%s via %s: got %v, want %v", id, name, got, reaches)
			}
		}
	}
}

// recursiveArrayUnionShapes builds `U = T | number` for each T that nests itself through arrays or tuples only:
// `T = T[]`, `T = T[][]`, `T = [T, number?]`. Every graph's root (last node) is the union.
func recursiveArrayUnionShapes() map[string][]*reflection.RunType {
	union := func() *reflection.RunType {
		return &reflection.RunType{
			ID: "uni", Kind: reflection.KindUnion,
			Children:          []*reflection.RunType{makeRef("selfT"), makeRef("num")},
			SafeUnionChildren: []*reflection.RunType{makeRef("selfT"), makeRef("num")},
		}
	}
	num := func() *reflection.RunType { return &reflection.RunType{ID: "num", Kind: reflection.KindNumber} }
	pos0, pos1 := 0, 1
	return map[string][]*reflection.RunType{
		"selfArray": {
			num(),
			{ID: "selfT", Kind: reflection.KindArray, IsCircular: true, Child: makeRef("selfT")},
			union(),
		},
		"nestedArray": {
			num(),
			{ID: "selfT", Kind: reflection.KindArray, IsCircular: true, Child: makeRef("innerArr")},
			{ID: "innerArr", Kind: reflection.KindArray, Child: makeRef("selfT")},
			union(),
		},
		"selfTuple": {
			num(),
			{ID: "selfT", Kind: reflection.KindTuple, IsCircular: true, Children: []*reflection.RunType{makeRef("tm0"), makeRef("tm1")}},
			{ID: "tm0", Kind: reflection.KindTupleMember, Position: &pos0, Child: makeRef("selfT")},
			{ID: "tm1", Kind: reflection.KindTupleMember, Position: &pos1, Optional: true, Child: makeRef("num")},
			union(),
		},
	}
}

func TestAtomicMemberExtraProof_CycleTerminates(t *testing.T) {
	for name, runTypes := range recursiveArrayUnionShapes() {
		t.Run(name, func(t *testing.T) {
			ctx := layoutCtx(t, runTypes)
			if atomicMemberExtraProof(ctx.ResolveRef(makeRef("selfT")), ctx) {
				t.Errorf("a self-nesting %s is never extra-proof: re-entry answers false", name)
			}
		})
	}
}

// TestFamilies_RecursiveArrayUnionCompiles: every family lays out the union without overflowing the stack.
func TestFamilies_RecursiveArrayUnionCompiles(t *testing.T) {
	for name, runTypes := range recursiveArrayUnionShapes() {
		for _, family := range Families {
			t.Run(name+"/"+family.Key, func(t *testing.T) {
				family.Collect(protocol.Dump{RunTypes: runTypes}, RenderOpts{}, nil)
			})
		}
	}
}

// TestAtomicMemberExtraProof_RepeatedSiblingStaysTrue: the guard is path-scoped, so `[string[], string[]]` (both
// members one id) answers as before.
func TestAtomicMemberExtraProof_RepeatedSiblingStaysTrue(t *testing.T) {
	pos0, pos1 := 0, 1
	ctx := layoutCtx(t, []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "strArr", Kind: reflection.KindArray, Child: makeRef("str")},
		{ID: "tm0", Kind: reflection.KindTupleMember, Position: &pos0, Child: makeRef("strArr")},
		{ID: "tm1", Kind: reflection.KindTupleMember, Position: &pos1, Child: makeRef("strArr")},
		{ID: "tup", Kind: reflection.KindTuple, Children: []*reflection.RunType{makeRef("tm0"), makeRef("tm1")}},
	})
	if !atomicMemberExtraProof(ctx.ResolveRef(makeRef("tup")), ctx) {
		t.Error("[string[], string[]] must stay extra-proof")
	}
}
