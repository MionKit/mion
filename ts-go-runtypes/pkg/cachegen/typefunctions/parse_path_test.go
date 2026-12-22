package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func typedVariantRoot(id string) ExtraRoot {
	options := []string{constants.TypedInputOption}
	return ExtraRoot{ID: id, VariantSuffix: constants.ValidateVariantSuffix(options), Options: options}
}

// TestParsePaths_TypedThrowSitesCarryPathAndGot: a dep call also prefixes the child's path with where it read it.
func TestParsePaths_TypedThrowSitesCarryPathAndGot(t *testing.T) {
	opts := RenderOpts{EmitMode: constants.EmitTS, Profile: typedProfile(false)}
	rendered := joinEntries(t, FamilyByKey("parseClone").Collect(nestedContainersDump(), opts, []ExtraRoot{typedVariantRoot("root")}))
	for _, want := range []string{
		"utl.invalid('object','$',utl.kindOf(v))",
		"utl.invalid('string','$.obj.name',utl.kindOf(v.obj.name))",
		"utl.invalid('array','$.arr',utl.kindOf(v.arr))",
		"utl.invalid('object','$.arr['+i0+']',utl.kindOf(el0))",
		"utl.invalid('array','$.tup',utl.kindOf(v.tup))",
		"utl.invalid('string','$.tup['+i1+']',utl.kindOf(el2))",
		"utl.invalid('tuple','$['+i0+']',utl.kindOf(me0))",
		"utl.invalid('string','$['+i0+'][1].name',utl.kindOf(mv0.name))",
		"utl.invalid('object','$['+i0+']',utl.kindOf(el0))",
		"utl.atPath(de0,'$.map')",
		"utl.atPath(de1,'$.set')",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("missing %s in:\n%s", want, rendered)
		}
	}
}

func TestParsePaths_UnionThrowNamesItsProperty(t *testing.T) {
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "num", Kind: reflection.KindNumber},
		{ID: "u", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("str"), makeRef("num")}},
		{ID: "pU", Kind: reflection.KindPropertySignature, Name: "u", IsSafeName: true, Child: makeRef("u")},
		{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pU")}},
	}
	rendered := joinEntries(t, FamilyByKey("parseClone").Collect(protocol.Dump{RunTypes: nodes}, RenderOpts{EmitMode: constants.EmitTS, Profile: typedProfile(false)},
		[]ExtraRoot{typedVariantRoot("root")}))
	if !strings.Contains(rendered, "utl.invalid('union','$.u',utl.kindOf(v.u))") {
		t.Errorf("union throw must name $.u:\n%s", rendered)
	}
}

// TestParsePaths_HoistedFnTakesItsCallersIndex: without it, the hoisted throw reads an undeclared loop index `e0`.
func TestParsePaths_HoistedFnTakesItsCallersIndex(t *testing.T) {
	rendered := joinEntries(t, FamilyByKey("restoreFromJsonClone").Collect(nestedContainersDump(), RenderOpts{EmitMode: constants.EmitTS, Profile: typedProfile(false)},
		[]ExtraRoot{typedVariantRoot("root")}))
	for _, want := range []string{"function(_v: W_map,me0: W_map[number],e0?: number)", "ctxFn0(v,me0,e0)", "'$['+e0+'][1]'"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("missing %s in:\n%s", want, rendered)
		}
	}
}

// A hoisted ctx fn declaring its own for-in key takes no extra param, and the key reads as `.key` like scriptc prints it.
func TestParsePaths_ForInKeyIsDotKeyAndStaysLocal(t *testing.T) {
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "sig", Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("ci")},
		{ID: "idx", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("sig")}},
		{ID: "pIndex", Kind: reflection.KindPropertySignature, Name: "index", IsSafeName: true, Child: makeRef("idx")},
		{ID: "ci", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pIndex")}},
	}
	rendered := joinEntries(t, FamilyByKey("restoreFromJsonClone").Collect(protocol.Dump{RunTypes: nodes},
		RenderOpts{EmitMode: constants.EmitBoth}, []ExtraRoot{typedVariantRoot("ci")}))
	for _, want := range []string{"const ctxFn1 = function(v){", "index:ctxFn1(v)}", `utl.atPath(de0,\'$.index.\'+k0)`} {
		if !strings.Contains(rendered, want) {
			t.Errorf("missing %s in:\n%s", want, rendered)
		}
	}
}

// TestParsePaths_RestoreDepCallsPrefixThePath: JSON restores throw too (bad union index, tuple length), as parse does.
func TestParsePaths_RestoreDepCallsPrefixThePath(t *testing.T) {
	nodes := []*reflection.RunType{
		{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate, TypeName: "Date"},
		{ID: "pWhen", Kind: reflection.KindPropertySignature, Name: "when", IsSafeName: true, Child: makeRef("date")},
		{ID: "inner", Kind: reflection.KindObjectLiteral, TypeName: "Inner", Children: []*reflection.RunType{makeRef("pWhen")}},
		{ID: "pObj", Kind: reflection.KindPropertySignature, Name: "obj", IsSafeName: true, Child: makeRef("inner")},
		{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pObj")}},
	}
	for _, family := range []string{"restoreFromJsonMutate", "compactFromJson"} {
		rendered := joinEntries(t, FamilyByKey(family).Collect(protocol.Dump{RunTypes: nodes}, RenderOpts{EmitMode: constants.EmitBoth}, []ExtraRoot{{ID: "root"}}))
		if !strings.Contains(rendered, "utl.atPath(de0,") {
			t.Errorf("[%s] the dep call into Inner must prefix its path:\n%s", family, rendered)
		}
	}
}

// TestParsePaths_SubWrapNotAPairNamesTheProperty: the not-a-pair throw runs before the unwrap, so it names no value slot.
func TestParsePaths_SubWrapNotAPairNamesTheProperty(t *testing.T) {
	nodes := []*reflection.RunType{
		{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate, TypeName: "Date"},
		{ID: "big", Kind: reflection.KindBigInt},
		{ID: "pDate", Kind: reflection.KindPropertySignature, Name: "data", IsSafeName: true, Child: makeRef("date")},
		{ID: "pBig", Kind: reflection.KindPropertySignature, Name: "data", IsSafeName: true, Child: makeRef("big")},
		{ID: "withDate", Kind: reflection.KindObjectLiteral, TypeName: "WithDate", Children: []*reflection.RunType{makeRef("pDate")}},
		{ID: "withBig", Kind: reflection.KindObjectLiteral, TypeName: "WithBig", Children: []*reflection.RunType{makeRef("pBig")}},
		{ID: "root", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("withDate"), makeRef("withBig")}},
	}
	cases := []struct{ family, want, wrong string }{
		{"restoreFromJsonMutate", "utl.invalid('union','$.data',", "'$.data[1]',"},
		{"restoreFromJsonClone", "utl.invalid('union','$.data',", "'$.data[1]',"},
		{"compactFromJson", "utl.invalid('union','$[0]',", "'$[0][1]',"},
	}
	for _, tc := range cases {
		rendered := joinEntries(t, FamilyByKey(tc.family).Collect(protocol.Dump{RunTypes: nodes}, RenderOpts{EmitMode: constants.EmitBoth}, []ExtraRoot{{ID: "root"}}))
		if !strings.Contains(rendered, tc.want) || strings.Contains(rendered, tc.wrong) {
			t.Errorf("[%s] the not-a-pair throw must read %s, never %s:\n%s", tc.family, tc.want, tc.wrong, rendered)
		}
	}
}

// TestParsePaths_PositionalObjectWithSubWrappedFirstSlot: the object's path is its slots' array,
// even when the first slot is a `[subIdx, value]` pair read through its own local.
func TestParsePaths_PositionalObjectWithSubWrappedFirstSlot(t *testing.T) {
	nodes := []*reflection.RunType{
		{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate, TypeName: "Date"},
		{ID: "big", Kind: reflection.KindBigInt},
		{ID: "num", Kind: reflection.KindNumber},
		{ID: "pDate", Kind: reflection.KindPropertySignature, Name: "data", IsSafeName: true, Child: makeRef("date")},
		{ID: "pBig", Kind: reflection.KindPropertySignature, Name: "data", IsSafeName: true, Child: makeRef("big")},
		{ID: "pNum", Kind: reflection.KindPropertySignature, Name: "n", IsSafeName: true, Child: makeRef("num")},
		{ID: "withDate", Kind: reflection.KindObjectLiteral, TypeName: "WithDate", Children: []*reflection.RunType{makeRef("pDate"), makeRef("pNum")}},
		{ID: "withBig", Kind: reflection.KindObjectLiteral, TypeName: "WithBig", Children: []*reflection.RunType{makeRef("pBig"), makeRef("pNum")}},
		{ID: "uni", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("withDate"), makeRef("withBig")}},
	}
	ctx := layoutCtx(t, nodes)
	ctx.walker.localVarCounters = map[string]int{}
	layout := wireUnionOf(ctx.walker.RefTable["uni"], ctx, wireCompact)
	if !layout.PositionalMerged || len(layout.MergedProps) == 0 || layout.MergedProps[0].Name != "data" || !layout.MergedProps[0].NeedsDiscriminator {
		t.Fatalf("want a positional layout whose first slot is sub-wrapped, got %+v", layout)
	}
	_, src, _ := emitUnpackPositionalMerged(ctx, codenode.Element("obj0", codenode.Argument("v").At(1)), layout)
	got := codenode.Code(codenode.Path(src), codenode.Path(src.Member("n", true)), codenode.Path(src.Member("data", true))).Src()
	if want := "'$[1]''$[1][1]''$[1][0][1]'"; got != want {
		t.Errorf("paths %s, want %s", got, want)
	}
}

// Each value here is rebuilt or renamed before it is checked, and its error still names where the wire holds it.
func TestParsePaths_ValuesTheCodeRebuildsKeepTheirPath(t *testing.T) {
	for _, row := range []struct {
		name, familyKey, id string
		typed, scriptc      bool
		wants               []string
	}{
		{name: "check on a value just built", familyKey: "parseClone", id: "root", typed: true, wants: []string{
			"utl.invalid('formattedArray','$.arr',utl.kindOf(a0))"}},
		{name: "check on a BigInt just built", familyKey: "parseClone", id: "bigAbove", typed: true, wants: []string{
			"const res0 = BigInt(v);", "utl.invalid('bigintFormat','$',utl.kindOf(res0))"}},
		{name: "check on a Set just built", familyKey: "parseClone", id: "setAbove", typed: true, wants: []string{
			"utl.invalid('formattedSet','$',utl.kindOf(s0))"}},
		{name: "check on a Date just built", familyKey: "parseClone", id: "dateAbove", typed: true, wants: []string{
			"utl.invalid('nativeDate','$',utl.kindOf(d0))"}},
		{name: "pattern key on a rebuilt object", familyKey: "parseClone", id: "rec", typed: true, wants: []string{
			"utl.invalid('object','$.'+pk0,utl.kindOf(r0[pk0]))"}},
		{name: "tagged union member", familyKey: "parseClone", id: "root", typed: true, scriptc: true, wants: []string{
			"utl.invalid('object','$.discMixed',utl.kindOf(om", "utl.invalid('literal','$.discMixed.k',utl.kindOf(om",
			"utl.invalid('date','$.discMixed.date',"}},
		{name: "object beside scalars", familyKey: "parseClone", id: "strOrInner", typed: true, scriptc: true, wants: []string{
			"Exclude<W_strOrInner, string | number | boolean | null> = v;", "utl.invalid('string','$.big',utl.kindOf(obj0.big!))"}},
		{name: "compact union member rebuilt from its slots", familyKey: "parseCompact", id: "uDisc", wants: []string{
			"let el0 = src0;", "utl.invalid('object','$',utl.kindOf(el0))", "let el1 = el0.k;if (el1 !== 'a') throw utl.invalid('literal','$[0]',"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			dump := parseDump()
			dump.RunTypes = append(dump.RunTypes,
				&reflection.RunType{ID: "bigAbove", Kind: reflection.KindBigInt,
					FormatAnnotation: &reflection.FormatAnnotation{Name: "bigintFormat", Params: map[string]any{"min": "0"}}},
				&reflection.RunType{ID: "strOrInner", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("str"), makeRef("inner")}})
			dump.RunTypes = append(dump.RunTypes,
				&reflection.RunType{ID: "setItem", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Child: makeRef("str")},
				&reflection.RunType{ID: "setAbove", Kind: reflection.KindClass, SubKind: reflection.SubKindSet,
					Arguments:        []*reflection.RunType{makeRef("setItem")},
					FormatAnnotation: &reflection.FormatAnnotation{Name: "formattedSet", Params: map[string]any{"minItems": 1}}},
				&reflection.RunType{ID: "dateAbove", Kind: reflection.KindClass, SubKind: reflection.SubKindDate,
					FormatAnnotation: &reflection.FormatAnnotation{Name: "nativeDate", Params: map[string]any{"min": "2020-01-01T00:00:00Z"}}})
			walker := lifetimeWalker(dump, row.familyKey, row.id)
			walker.FamilyTag = FamilyByKey(row.familyKey).Settings.Tag
			walker.Typed = row.typed
			walker.VariantOptions = map[string]bool{constants.TypedInputOption: row.typed}
			if row.scriptc {
				walker.Profile = scriptcProfile()
			}
			text := TsText(compileText(walker).lineList())
			for _, want := range row.wants {
				if !strings.Contains(text, want) {
					t.Errorf("missing %s in:\n%s", want, text)
				}
			}
		})
	}
}
