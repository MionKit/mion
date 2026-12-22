package typefunctions

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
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
	if strings.Contains(rendered, pathOpen) || strings.Contains(rendered, ",undefined,utl.kindOf") {
		t.Errorf("every placeholder must resolve to a path:\n%s", rendered)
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

func TestPassPathReads_ThreadsThroughNestedCallers(t *testing.T) {
	pieces := []string{
		"for (let i0 = 0; i0 < v.length; i0++) {ctxFn1(v);}",
		"const ctxFn0 = function(v,el0){throw utl.invalid('x','$['+i0+']',utl.kindOf(el0));}",
		"const ctxFn1 = function(v){return ctxFn0(v,v[0]);}",
	}
	rewritten := make([]bool, len(pieces))
	passPathReads(pieces, [][]string{nil, {"i0"}, nil}, slices.Clone(pieces), rewritten)
	if !slices.Equal(rewritten, []bool{true, true, true}) {
		t.Errorf("every piece changed, got %v", rewritten)
	}
	body, reader, caller := pieces[0], pieces[1], pieces[2]
	if !strings.Contains(reader, "function(v,el0,i0"+tsMark+"?: number"+tsMark+")") {
		t.Errorf("ctxFn0 must take i0: %s", reader)
	}
	if !strings.Contains(caller, "function(v,i0"+tsMark+"?: number"+tsMark+")") || !strings.Contains(caller, "ctxFn0(v,v[0],i0)") {
		t.Errorf("ctxFn1 must take i0 and pass it on: %s", caller)
	}
	if body != "for (let i0 = 0; i0 < v.length; i0++) {ctxFn1(v,i0);}" {
		t.Errorf("the body must pass i0: %s", body)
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

// TestParsePaths_UnionMemberCopiesKeepThePath: an enveloped union member read through a shallow copy `{...obj}` or an
// object built empty from positional slots still names where each value came from.
func TestParsePaths_UnionMemberCopiesKeepThePath(t *testing.T) {
	cases := []struct {
		name, code, want string
	}{
		{
			name: "shallow copy",
			code: "const obj0 = v[1];const src0 = {...obj0};let el0 = src0.data;" + pathTo("el0"),
			want: "'$[1].data'",
		},
		{
			name: "positional slots",
			code: "const obj0 = v[1];const src0 = {};if (obj0[1] !== 0) {src0.data = obj0[1];}src0['a b'] = obj0[0];let el0 = src0.data;" +
				pathTo("el0") + pathTo("src0['a b']"),
			want: "'$[1][1]''$[1][0]'",
		},
		{
			name: "sub-wrap unwrap in place",
			code: "const obj0 = v[1];const sw0 = obj0.f0;obj0.f0 = sw0[1];let el0 = obj0.f0;let el1 = obj0;" +
				pathTo("sw0[0]") + pathTo("el0") + pathTo("obj0.f0[i0]") + pathTo("el1.f0"),
			want: "'$[1].f0[0]''$[1].f0[1]''$[1].f0[1]['+i0+']''$[1].f0[1]'",
		},
		{
			name: "sub-wrap unwrap into a shallow copy",
			code: "const obj0 = v[1];const src0 = {...obj0};const sw0 = obj0.f0;src0.f0 = sw0[1];" + pathTo("src0.f0.x"),
			want: "'$[1].f0[1].x'",
		},
		{
			name: "envelope and sub-wrap unwrapped into locals",
			code: "let u0 = v;const dec0 = u0[0]; u0 = u0[1];let p1 = u0.f1;const sub0 = p1[0]; p1 = p1[1];" +
				pathTo("dec0") + pathTo("sub0") + pathTo("p1.x") + pathTo("u0.f0") +
				pathTo("u0"+beforeUnwrap+"dec0"),
			want: "'$[0]''$[1].f1[0]''$[1].f1[1].x''$[1].f0''$'",
		},
		{
			name: "union envelope unwrapped inside a sub-wrap on the same local",
			code: "let p0 = v.f;const sub0 = p0[0]; p0 = p0[1];const dec0 = p0[0]; p0 = p0[1];" + pathTo("sub0") +
				pathTo("dec0") + pathTo("p0"+beforeUnwrap+"dec0") + pathTo("p0.x"),
			want: "'$.f[0]''$.f[1][0]''$.f[1]''$.f[1][1].x'",
		},
		{
			name: "root argument, element and deep member unwrapped in place",
			code: "const dec0 = v[0]; v = v[1];const sub0 = v[i0][0]; v[i0] = v[i0][1];const sub1 = v.a.b[0]; v.a.b = v.a.b[1];" +
				pathTo("dec0") + pathTo("v"+beforeUnwrap+"dec0") + pathTo("sub0") +
				pathTo("v[i0].x") + pathTo("v.a.b.c"),
			want: "'$[0]''$''$[1]['+i0+'][0]''$[1]['+i0+'][1].x''$[1].a.b[1].c'",
		},
		{
			name: "sub-wrap unwrapped on a member",
			code: "const sub0 = v.f0[0]; v.f0 = v.f0[1];" + pathTo("sub0") + pathTo("v.f0.x"),
			want: "'$.f0[0]''$.f0[1].x'",
		},
		{
			name: "escaped key",
			code: `const obj0 = v[1];` + pathTo(`obj0['line\nbreak\r\t\u2028\u12\'s']`),
			want: `'$[1].line\nbreak\r\t\u2028u12\'s'`,
		},
		{
			name: "positional object as a whole",
			code: "const obj0 = v[1];const src0 = {};src0.data = obj0[1];" + pathTo("src0"),
			want: "'$[1]'",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := resolveParsePaths(tc.code, "v", []string{tc.code}, nil)
			if !strings.HasSuffix(got, tc.want) {
				t.Errorf("want the path %s at the end of:\n%s", tc.want, got)
			}
		})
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
	unpack, src, _ := emitUnpackPositionalMerged(ctx, codenode.Element("obj0", nil), layout)
	code := "const obj0 = v[1];" + unpack.Src() + pathTo(src.Text()) + pathTo(src.Text()+".n") + pathTo(src.Text()+".data")
	got, _ := resolveParsePaths(code, "v", []string{code}, ctx.walker.parseOrigins)
	if want := "'$[1]''$[1][1]''$[1][0][1]'"; !strings.HasSuffix(got, want) {
		t.Errorf("want the paths %s at the end of:\n%s", want, got)
	}
}

// pathTo is the placeholder as text, for bodies written by hand.
func pathTo(accessor string) string { return pathOpen + accessor + pathClose }
