package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// buildStrippedMergedPropUnionFixture builds a discriminated union whose
// members share a property NAME but one member's version is DataOnly-
// stripped:
//
//	{ kind: "t1"; f2: Date }  |  { kind: "t2"; f2: symbol }
//
// The merge collapses `f2` to its single surviving candidate (Date), but a
// value belonging to the t2 member still carries `f2` (a symbol at runtime).
// Without a guard the surviving Date codec is mis-applied to that foreign
// value (`f2.toISOString()` crashes — G4). The emit must guard
// the surviving codec and DROP the key for a non-matching value.
func buildStrippedMergedPropUnionFixture(strippedKind reflection.ReflectionKind) []*reflection.RunType {
	date := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	stripped := &reflection.RunType{ID: "str", Kind: strippedKind}
	litT1 := &reflection.RunType{ID: "lt1", Kind: reflection.KindLiteral, Literal: "t1"}
	litT2 := &reflection.RunType{ID: "lt2", Kind: reflection.KindLiteral, Literal: "t2"}

	kindT1 := &reflection.RunType{ID: "k1", Kind: reflection.KindProperty, Name: "kind", IsSafeName: true, Child: makeRef("lt1")}
	kindT2 := &reflection.RunType{ID: "k2", Kind: reflection.KindProperty, Name: "kind", IsSafeName: true, Child: makeRef("lt2")}
	f2Date := &reflection.RunType{ID: "f2d", Kind: reflection.KindProperty, Name: "f2", IsSafeName: true, Child: makeRef("dat")}
	f2Stripped := &reflection.RunType{ID: "f2s", Kind: reflection.KindProperty, Name: "f2", IsSafeName: true, Child: makeRef("str")}

	obj1 := &reflection.RunType{ID: "ob1", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("k1"), makeRef("f2d")}}
	obj2 := &reflection.RunType{ID: "ob2", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("k2"), makeRef("f2s")}}

	union := &reflection.RunType{
		ID: "uni", Kind: reflection.KindUnion,
		Children:          []*reflection.RunType{makeRef("ob1"), makeRef("ob2")},
		SafeUnionChildren: []*reflection.RunType{makeRef("ob1"), makeRef("ob2")},
	}
	return []*reflection.RunType{date, stripped, litT1, litT2, kindT1, kindT2, f2Date, f2Stripped, obj1, obj2, union}
}

// TestPrepareForJsonModule_StrippedMergedPropDropsForeignValue — the mutate
// encoder MUST guard the surviving Date codec on `v.f2` and `delete v.f2`
// when the value does not match (it belongs to the stripped member). (G4)
func TestPrepareForJsonModule_StrippedMergedPropDropsForeignValue(t *testing.T) {
	dump := protocol.Dump{RunTypes: buildStrippedMergedPropUnionFixture(reflection.KindSymbol)}
	out := renderModule(t, dump, "prepareForJsonMutate")

	if !strings.Contains(out, "else { delete v.f2 }") {
		t.Errorf("expected guarded `else { delete v.f2 }` drop for a value from the stripped member; got:\n%s", out)
	}
	// The drop is GUARDED by a value-type check (the surviving Date validate),
	// not unconditional — a real Date value is kept (Date prep is a noop in the
	// mutate path since JSON.stringify serializes it natively). The Date member
	// is a leaf-atomic validate, so the guard is INLINED (`v.f2 instanceof Date
	// && !isNaN(v.f2.getTime())`) rather than a cross-family `val_<date>?.fn(v.f2)`
	// cache reference.
	if !strings.Contains(out, "if ((v.kind === 't1') && (") {
		t.Errorf("expected the keep guarded by the surviving member's discriminant first; got:\n%s", out)
	}
	if !strings.Contains(out, "v.f2 instanceof Date && !isNaN(v.f2.getTime())") {
		t.Errorf("expected the drop to be guarded by the inlined surviving Date validate `v.f2 instanceof Date && !isNaN(v.f2.getTime())`; got:\n%s", out)
	}
}

// TestPrepareForJsonCloneModule_StrippedMergedPropGuardsPresence — the clone
// (default) encoder MUST fold a value check into the `f2 !== undefined`
// presence test so the surviving codec runs only for a matching value. (G4)
func TestPrepareForJsonCloneModule_StrippedMergedPropGuardsPresence(t *testing.T) {
	dump := protocol.Dump{RunTypes: buildStrippedMergedPropUnionFixture(reflection.KindSymbol)}
	out := renderModule(t, dump, "prepareForJsonClone")

	if !strings.Contains(out, "v.f2 !== undefined && (") {
		t.Errorf("expected `v.f2 !== undefined && (` presence guard for the stripped sibling; got:\n%s", out)
	}
	// A foreign value passing the Date check still belongs to t2, whose wire type has no f2.
	if !strings.Contains(out, "v.f2 !== undefined && ((v.kind === 't1') && (") {
		t.Errorf("expected the stripped sibling's key gated by the surviving member's discriminant; got:\n%s", out)
	}
}

// TestMergedProp_CleanSiblingHasNoDrop — the guard fires ONLY when a sibling
// is stripped. A clean union sharing a prop name with two SERIALIZABLE types
// keeps the existing multi-candidate sub-dispatch and never emits a `delete`
// drop (the optimisation's common path is unchanged — perf guard).
func TestMergedProp_CleanSiblingHasNoDrop(t *testing.T) {
	date := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	number := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	litT1 := &reflection.RunType{ID: "lt1", Kind: reflection.KindLiteral, Literal: "t1"}
	litT2 := &reflection.RunType{ID: "lt2", Kind: reflection.KindLiteral, Literal: "t2"}
	kindT1 := &reflection.RunType{ID: "k1", Kind: reflection.KindProperty, Name: "kind", IsSafeName: true, Child: makeRef("lt1")}
	kindT2 := &reflection.RunType{ID: "k2", Kind: reflection.KindProperty, Name: "kind", IsSafeName: true, Child: makeRef("lt2")}
	f2Date := &reflection.RunType{ID: "f2d", Kind: reflection.KindProperty, Name: "f2", IsSafeName: true, Child: makeRef("dat")}
	f2Num := &reflection.RunType{ID: "f2n", Kind: reflection.KindProperty, Name: "f2", IsSafeName: true, Child: makeRef("num")}
	obj1 := &reflection.RunType{ID: "ob1", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("k1"), makeRef("f2d")}}
	obj2 := &reflection.RunType{ID: "ob2", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("k2"), makeRef("f2n")}}
	union := &reflection.RunType{
		ID: "uni", Kind: reflection.KindUnion,
		Children:          []*reflection.RunType{makeRef("ob1"), makeRef("ob2")},
		SafeUnionChildren: []*reflection.RunType{makeRef("ob1"), makeRef("ob2")},
	}
	dump := protocol.Dump{RunTypes: []*reflection.RunType{date, number, litT1, litT2, kindT1, kindT2, f2Date, f2Num, obj1, obj2, union}}
	out := renderModule(t, dump, "prepareForJsonMutate")

	if strings.Contains(out, "delete v.f2") {
		t.Errorf("a clean (no stripped sibling) union must NOT emit a `delete v.f2` drop; got:\n%s", out)
	}
}

// JSON.stringify would write an all-non-data union's buffer as `{}`, so mutate must `delete` the property.
func TestPrepareForJsonModule_AllNonDataUnionPropertyIsDeleted(t *testing.T) {
	arrayBuffer := &reflection.RunType{ID: "abf", Kind: reflection.KindClass, SubKind: reflection.SubKindNonSerializable}
	sharedBuffer := &reflection.RunType{ID: "sbf", Kind: reflection.KindClass, SubKind: reflection.SubKindNonSerializable}
	union := &reflection.RunType{ID: "nun", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("abf"), makeRef("sbf")}}
	propX := &reflection.RunType{ID: "px", Kind: reflection.KindProperty, Name: "x", IsSafeName: true, Child: makeRef("nun")}
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	propY := &reflection.RunType{ID: "py", Kind: reflection.KindProperty, Name: "y", IsSafeName: true, Child: makeRef("num")}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("px"), makeRef("py")}}
	dump := protocol.Dump{RunTypes: []*reflection.RunType{arrayBuffer, sharedBuffer, union, propX, num, propY, obj}}
	out := renderModule(t, dump, "prepareForJsonMutate")
	if !strings.Contains(out, "delete v.x") {
		t.Errorf("expected `delete v.x` for an all-non-data union property; got:\n%s", out)
	}
}

// buildAllStrippedPropUnionFixture: `{kind: "t0"; f0: <t0>; extra: <extra>} | {kind: "t1"; f0: <t1>}`, f0 data in no member.
func buildAllStrippedPropUnionFixture(t0, t1, extra *reflection.RunType) ([]*reflection.RunType, *reflection.RunType) {
	litT0 := &reflection.RunType{ID: "lt0", Kind: reflection.KindLiteral, Literal: "t0"}
	litT1 := &reflection.RunType{ID: "lt1", Kind: reflection.KindLiteral, Literal: "t1"}
	kindT0 := &reflection.RunType{ID: "k0", Kind: reflection.KindProperty, Name: "kind", IsSafeName: true, Child: makeRef("lt0")}
	kindT1 := &reflection.RunType{ID: "k1", Kind: reflection.KindProperty, Name: "kind", IsSafeName: true, Child: makeRef("lt1")}
	f0T0 := &reflection.RunType{ID: "f00", Kind: reflection.KindProperty, Name: "f0", IsSafeName: true, Child: makeRef(t0.ID)}
	f0T1 := &reflection.RunType{ID: "f01", Kind: reflection.KindProperty, Name: "f0", IsSafeName: true, Child: makeRef(t1.ID)}
	propExtra := &reflection.RunType{ID: "pe", Kind: reflection.KindProperty, Name: "extra", IsSafeName: true, Child: makeRef(extra.ID)}
	obj0 := &reflection.RunType{ID: "ob0", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("k0"), makeRef("f00"), makeRef("pe")}}
	obj1 := &reflection.RunType{ID: "ob1", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("k1"), makeRef("f01")}}
	union := &reflection.RunType{
		ID: "uni", Kind: reflection.KindUnion,
		Children:          []*reflection.RunType{makeRef("ob0"), makeRef("ob1")},
		SafeUnionChildren: []*reflection.RunType{makeRef("ob0"), makeRef("ob1")},
	}
	return []*reflection.RunType{t0, t1, extra, litT0, litT1, kindT0, kindT1, f0T0, f0T1, propExtra, obj0, obj1, union}, union
}

// JSON.stringify writes a RegExp as `{}` and a typed array as an object, so mutate deletes f0 for either member.
func TestPrepareForJsonModule_AllStrippedMergedPropIsDeleted(t *testing.T) {
	regexp := &reflection.RunType{ID: "rgx", Kind: reflection.KindRegexp}
	bytes := &reflection.RunType{ID: "u8a", Kind: reflection.KindClass, SubKind: reflection.SubKindNonSerializable}
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	runTypes, union := buildAllStrippedPropUnionFixture(regexp, bytes, num)

	ctx := layoutCtx(t, runTypes)
	layout := buildFlatLayout(union, ctx)
	if leaked := leakedStrippedProps(layout.ObjectMembers, layout.MergedProps, ctx); len(leaked) != 1 || leaked[0].Name != "f0" {
		t.Errorf("leakedStrippedProps = %+v, want [f0]", leaked)
	}
	out := familyEntry(t, runTypes, "prepareForJsonMutate", "uni")
	if !strings.Contains(out, "delete v.f0") {
		t.Errorf("expected `delete v.f0` for a property no member declares as data; got:\n%s", out)
	}
}

// JSON.stringify already omits a function, so a function-only name needs no delete.
func TestPrepareForJsonModule_AllFunctionMergedPropIsNotDeleted(t *testing.T) {
	fn0 := &reflection.RunType{ID: "fn0", Kind: reflection.KindFunction}
	fn1 := &reflection.RunType{ID: "fn1", Kind: reflection.KindFunction, Name: "other"}
	// A bigint keeps the object arm transforming, so it compiles.
	big := &reflection.RunType{ID: "big", Kind: reflection.KindBigInt}
	runTypes, union := buildAllStrippedPropUnionFixture(fn0, fn1, big)

	ctx := layoutCtx(t, runTypes)
	layout := buildFlatLayout(union, ctx)
	if leaked := leakedStrippedProps(layout.ObjectMembers, layout.MergedProps, ctx); len(leaked) != 0 {
		t.Errorf("leakedStrippedProps = %+v, want none", leaked)
	}
	out := familyEntry(t, runTypes, "prepareForJsonMutate", "uni")
	if strings.Contains(out, "delete v.f0") {
		t.Errorf("a function-only property must not be deleted; got:\n%s", out)
	}
	if !strings.Contains(out, "v.extra = v.extra.toString()") {
		t.Errorf("expected the object arm encoding its bigint; got:\n%s", out)
	}
}

// An unsafe name (`__proto__`) never reaches the output, so it gets no delete even holding a RegExp.
func TestPrepareForJsonModule_UnsafeNameStrippedPropIsNotDeleted(t *testing.T) {
	regexp := &reflection.RunType{ID: "rgx", Kind: reflection.KindRegexp}
	bytes := &reflection.RunType{ID: "u8a", Kind: reflection.KindClass, SubKind: reflection.SubKindNonSerializable}
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	runTypes, _ := buildAllStrippedPropUnionFixture(regexp, bytes, num)
	proto := &reflection.RunType{ID: "pp", Kind: reflection.KindProperty, Name: "__proto__", Child: makeRef("rgx")}
	for _, rt := range runTypes {
		if rt.ID == "ob0" {
			rt.Children = append(rt.Children, makeRef("pp"))
		}
	}
	out := familyEntry(t, append(runTypes, proto), "prepareForJsonMutate", "uni")
	if strings.Contains(out, "__proto__") {
		t.Errorf("an unsafe name must not be deleted; got:\n%s", out)
	}
	if !strings.Contains(out, "delete v.f0") {
		t.Errorf("expected `delete v.f0`; got:\n%s", out)
	}
}

// A key only one discriminated member declares is written on any member carrying it: every codec pools the keys.
// Only a stripped declaration gates a key by the discriminant (the StrippedMergedProp tests above).
func TestPrepareForJsonCloneModule_MemberOnlyKeyStaysPooled(t *testing.T) {
	date := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	litT1 := &reflection.RunType{ID: "lt1", Kind: reflection.KindLiteral, Literal: "t1"}
	litT2 := &reflection.RunType{ID: "lt2", Kind: reflection.KindLiteral, Literal: "t2"}
	kindT1 := &reflection.RunType{ID: "k1", Kind: reflection.KindProperty, Name: "kind", IsSafeName: true, Child: makeRef("lt1")}
	kindT2 := &reflection.RunType{ID: "k2", Kind: reflection.KindProperty, Name: "kind", IsSafeName: true, Child: makeRef("lt2")}
	at := &reflection.RunType{ID: "at", Kind: reflection.KindProperty, Name: "at", IsSafeName: true, Child: makeRef("dat")}
	obj1 := &reflection.RunType{ID: "ob1", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("k1"), makeRef("at")}}
	obj2 := &reflection.RunType{ID: "ob2", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("k2")}}
	union := &reflection.RunType{
		ID: "uni", Kind: reflection.KindUnion,
		Children:          []*reflection.RunType{makeRef("ob1"), makeRef("ob2")},
		SafeUnionChildren: []*reflection.RunType{makeRef("ob1"), makeRef("ob2")},
	}
	dump := protocol.Dump{RunTypes: []*reflection.RunType{date, litT1, litT2, kindT1, kindT2, at, obj1, obj2, union}}
	out := renderModule(t, dump, "prepareForJsonClone")
	if !strings.Contains(out, "v.at !== undefined") || strings.Contains(out, "v.at !== undefined && (v.kind") {
		t.Errorf("expected the t1-only key written whatever the discriminant; got:\n%s", out)
	}
}
