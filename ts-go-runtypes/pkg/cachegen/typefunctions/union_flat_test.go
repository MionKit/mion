package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// makeRef returns a KindRef sentinel pointing at the supplied id —
// children inside a union/object live on the wire as refs (see
// pkg/reflection). Tests build the same shape.
func makeRef(id string) *reflection.RunType {
	return &reflection.RunType{Kind: reflection.KindRef, ID: id}
}

// buildBigIntDateUnionFixture builds an objectLiteral union with two
// members:
//
//	{ a: bigint; b: Date }  |  { c: number; d: string }
//
// Every property is required. Two disjoint object members with
// non-overlapping property names exercise the merged-encode path
// without any conflict resolution.
func buildBigIntDateUnionFixture() []*reflection.RunType {
	bigint := &reflection.RunType{ID: "big", Kind: reflection.KindBigInt}
	date := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	number := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}

	propA := &reflection.RunType{ID: "pa", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("big")}
	propB := &reflection.RunType{ID: "pb", Kind: reflection.KindProperty, Name: "b", IsSafeName: true, Child: makeRef("dat")}
	propC := &reflection.RunType{ID: "pc", Kind: reflection.KindProperty, Name: "c", IsSafeName: true, Child: makeRef("num")}
	propD := &reflection.RunType{ID: "pd", Kind: reflection.KindProperty, Name: "d", IsSafeName: true, Child: makeRef("str")}

	obj1 := &reflection.RunType{
		ID: "ob1", Kind: reflection.KindObjectLiteral,
		Children: []*reflection.RunType{makeRef("pa"), makeRef("pb")},
	}
	obj2 := &reflection.RunType{
		ID: "ob2", Kind: reflection.KindObjectLiteral,
		Children: []*reflection.RunType{makeRef("pc"), makeRef("pd")},
	}

	union := &reflection.RunType{
		ID: "uni", Kind: reflection.KindUnion,
		Children:          []*reflection.RunType{makeRef("ob1"), makeRef("ob2")},
		SafeUnionChildren: []*reflection.RunType{makeRef("ob1"), makeRef("ob2")},
	}

	return []*reflection.RunType{
		bigint, date, number, str,
		propA, propB, propC, propD,
		obj1, obj2,
		union,
	}
}

func renderModule(t *testing.T, dump protocol.Dump, familyKey string) string {
	t.Helper()
	// EmitMode 'both' so body assertions match the un-escaped form inside
	// the inline closure — see module_test.go's renderToString rationale.
	return joinEntries(t, FamilyByKey(familyKey).Collect(dump, RenderOpts{EmitMode: "both"}, nil))
}

// renderModuleDefault is the production-default (EmitMode 'code')
// sibling — bodies live only in the quoted `code` string.
func renderModuleDefault(t *testing.T, dump protocol.Dump, familyKey string) string {
	t.Helper()
	return joinEntries(t, FamilyByKey(familyKey).Collect(dump, RenderOpts{}, nil))
}

// TestPrepareForJsonModule_ObjectUnionMergesProps — the rendered
// flat-prepare factory for `{a:bigint;b:Date} | {c:number;d:string}` MUST
// emit a single object branch that walks every merged property, written bare as no other member writes an object.
// The factory MUST NOT emit per-member validate dispatch for the object members (the whole point of the optimisation).
func TestPrepareForJsonModule_ObjectUnionMergesProps(t *testing.T) {
	dump := protocol.Dump{RunTypes: buildBigIntDateUnionFixture()}
	// EmitMode 'both' so the body assertions below match the
	// un-escaped form inside the `function g_pj_uni(utl){…}` closure.
	// See module_test.go's renderToString comment for the rationale.
	out := renderModule(t, dump, "prepareForJsonMutate")

	pjUniFactory := "g_" + operations.PlainHash("prepareForJsonMutate") + "_uni"
	if !strings.Contains(out, pjUniFactory) {
		t.Fatalf("expected the prepareForJson union factory %s in rendered module:\n%s", pjUniFactory, out)
	}
	if strings.Contains(out, "[-1, v]") {
		t.Errorf("expected the object written bare, no `[-1, v]` pair; got:\n%s", out)
	}
	if !strings.Contains(out, "v.a !== undefined") {
		t.Errorf("expected `v.a !== undefined` guard for merged prop a; got:\n%s", out)
	}
	if !strings.Contains(out, "v.a.toString()") {
		t.Errorf("expected bigint prep `v.a.toString()`; got:\n%s", out)
	}
	if !strings.Contains(out, "typeof v === 'object'") {
		t.Errorf("expected object-branch guard `typeof v === 'object'`; got:\n%s", out)
	}
	// No per-object validate dispatch on the union itself.
	if strings.Contains(out, "g_"+valKey("ob1")) || strings.Contains(out, "g_"+valKey("ob2")) {
		t.Errorf("flat encode should bypass per-object validate dispatch; got:\n%s", out)
	}
}

// TestRestoreFromJsonModule_ObjectUnionDecodesFlat — the rendered flat-restore factory reads the bare merged object
// by its JSON kind and restores each merged prop; nothing was paired, so there is no index to unwrap.
func TestRestoreFromJsonModule_ObjectUnionDecodesFlat(t *testing.T) {
	dump := protocol.Dump{RunTypes: buildBigIntDateUnionFixture()}
	out := renderModuleDefault(t, dump, "restoreFromJsonMutate")

	if strings.Contains(out, "const dec0 = v[0]") {
		t.Errorf("a union with no pair must not unwrap an index; got:\n%s", out)
	}
	if !strings.Contains(out, "if (typeof v === \\'object\\' && v !== null && !Array.isArray(v)) {") {
		t.Errorf("expected the object branch guarded by its JSON kind; got:\n%s", out)
	}
	// Only the wire string is restored; the rest is left for validate, so `null` never becomes an epoch Date nor `true` 1n.
	if !strings.Contains(out, "v.a = typeof v.a === \\'string\\' && reBigWire.test(v.a) ? BigInt(v.a) : v.a") {
		t.Errorf("expected bigint restore `v.a = typeof v.a === 'string' && reBigWire.test(v.a) ? BigInt(v.a) : v.a`; got:\n%s", out)
	}
	if !strings.Contains(out, "v.b = typeof v.b === \\'string\\' ? new Date(v.b) : v.b") {
		t.Errorf("expected date restore `v.b = typeof v.b === 'string' ? new Date(v.b) : v.b`; got:\n%s", out)
	}
}

// TestPrepareForJsonModule_MixedUnionWritesEachMemberBare — `string | {a:bigint}`: a string and an object are told
// apart by their JSON kind, so neither is paired.
func TestPrepareForJsonModule_MixedUnionWritesEachMemberBare(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	bigint := &reflection.RunType{ID: "big", Kind: reflection.KindBigInt}
	propA := &reflection.RunType{ID: "pa", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("big")}
	obj := &reflection.RunType{
		ID: "ob1", Kind: reflection.KindObjectLiteral,
		Children: []*reflection.RunType{makeRef("pa")},
	}
	union := &reflection.RunType{
		ID: "uni", Kind: reflection.KindUnion,
		Children:          []*reflection.RunType{makeRef("str"), makeRef("ob1")},
		SafeUnionChildren: []*reflection.RunType{makeRef("str"), makeRef("ob1")},
	}
	dump := protocol.Dump{RunTypes: []*reflection.RunType{str, bigint, propA, obj, union}}
	out := renderModuleDefault(t, dump, "prepareForJsonMutate")

	if strings.Contains(out, "v = [0, v]") || strings.Contains(out, "[-1, v]") {
		t.Errorf("no member may be paired; got:\n%s", out)
	}
	// And the per-merged-prop transform must run on the object branch.
	if !strings.Contains(out, "v.a.toString()") {
		t.Errorf("expected bigint prep on merged prop a; got:\n%s", out)
	}
}

// TestPrepareForJsonModule_ConflictingPropSynthesizesSubUnion — when
// two object members share a property name with different JSON
// transforms ({a: bigint} | {a: Date}), both written as a JSON string, the merged-prop encoder MUST emit an inline
// dispatch and the `[subIdx, value]` pair on each candidate so the decoder can tell them apart.
func TestPrepareForJsonModule_ConflictingPropSynthesizesSubUnion(t *testing.T) {
	bigint := &reflection.RunType{ID: "big", Kind: reflection.KindBigInt}
	date := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	propABig := &reflection.RunType{ID: "pab", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("big")}
	propADat := &reflection.RunType{ID: "pad", Kind: reflection.KindProperty, Name: "a", IsSafeName: true, Child: makeRef("dat")}
	obj1 := &reflection.RunType{ID: "ob1", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pab")}}
	obj2 := &reflection.RunType{ID: "ob2", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pad")}}
	union := &reflection.RunType{
		ID: "uni", Kind: reflection.KindUnion,
		Children:          []*reflection.RunType{makeRef("ob1"), makeRef("ob2")},
		SafeUnionChildren: []*reflection.RunType{makeRef("ob1"), makeRef("ob2")},
	}
	dump := protocol.Dump{RunTypes: []*reflection.RunType{bigint, date, propABig, propADat, obj1, obj2, union}}
	out := renderModuleDefault(t, dump, "prepareForJsonMutate")

	// Both write a JSON string, so both are paired.
	if !strings.Contains(out, "v.a = [0, v.a]") || !strings.Contains(out, "v.a = [1, v.a]") {
		t.Errorf("expected inline sub-union wraps `[0, v.a]` and `[1, v.a]` for conflicting prop; got:\n%s", out)
	}
	if !strings.Contains(out, "v.a.toString()") {
		t.Errorf("expected bigint candidate prep on v.a; got:\n%s", out)
	}
}

// TestRestoreFromJsonModule_PartialCollisionPairsEveryMember — `string | Date | number`: string and Date both write a
// JSON string, so every member is a pair, the number too.
func TestRestoreFromJsonModule_PartialCollisionPairsEveryMember(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	date := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	num := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	members := []*reflection.RunType{makeRef("str"), makeRef("dat"), makeRef("num")}
	union := &reflection.RunType{ID: "uni", Kind: reflection.KindUnion, Children: members, SafeUnionChildren: members}
	dump := protocol.Dump{RunTypes: []*reflection.RunType{str, date, num, union}}

	prepare := unionEntry(t, renderModule(t, dump, "prepareForJsonMutate"), "prepareForJsonMutate")
	for _, want := range []string{"v = [0, v]", "v = [1, v]", "v = [2, v]"} {
		if !strings.Contains(prepare, want) {
			t.Errorf("prepare: want %q; got:\n%s", want, prepare)
		}
	}
	restore := unionEntry(t, renderModule(t, dump, "restoreFromJsonMutate"), "restoreFromJsonMutate")
	for _, want := range []string{
		"if (Array.isArray(v) && v.length === 2) {const dec0 = v[0]; v = v[1];if (dec0 === 0) {}",
		"else if (dec0 === 1) {v = typeof v === 'string' ? new Date(v) : v;}", "else if (dec0 === 2) {}",
	} {
		if !strings.Contains(restore, want) {
			t.Errorf("restore: want %q; got:\n%s", want, restore)
		}
	}
}

// TestRestoreFromJsonModule_PairedArmsKeepMemberText: every arm reads the pair's index local by name, and an object
// member whose key is `%s` comes out as written.
func TestRestoreFromJsonModule_PairedArmsKeepMemberText(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	date := &reflection.RunType{ID: "dat", Kind: reflection.KindClass, SubKind: reflection.SubKindDate}
	prop := &reflection.RunType{Kind: reflection.KindPropertySignature, Name: "%s", Child: makeRef("dat")}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{prop}}
	members := []*reflection.RunType{makeRef("str"), makeRef("dat"), makeRef("obj")}
	union := &reflection.RunType{ID: "uni", Kind: reflection.KindUnion, Children: members, SafeUnionChildren: members}
	dump := protocol.Dump{RunTypes: []*reflection.RunType{str, date, obj, union}}

	restore := unionEntry(t, renderModule(t, dump, "restoreFromJsonMutate"), "restoreFromJsonMutate")
	for _, want := range []string{
		"const dec0 = v[0]; v = v[1];",
		"if (-1 === dec0) {",
		"else if (dec0 === 0) {}",
		"else if (dec0 === 1) {v = typeof v === 'string' ? new Date(v) : v;}",
		"v['%s'] = typeof v['%s'] === 'string' ? new Date(v['%s']) : v['%s']",
	} {
		if !strings.Contains(restore, want) {
			t.Errorf("restore: want %q; got:\n%s", want, restore)
		}
	}
}

func TestClosesAtEnd(t *testing.T) {
	for code, want := range map[string]bool{
		"if (g) {a}":            true,
		"if (g) {a} if (h) {b}": false,
		"if (g) {a = '}';}":     true,
		"if (g) {a} b;":         false,
	} {
		if got := closesAtEnd(code, strings.Index(code, "{")); got != want {
			t.Errorf("closesAtEnd(%q) = %v, want %v", code, got, want)
		}
	}
}
