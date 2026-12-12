package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func typedVariantRoot(id string) ExtraRoot {
	options := []string{constants.TypedInputOption}
	return ExtraRoot{ID: id, VariantSuffix: constants.ValidateVariantSuffix(options), Options: options}
}

// TestParsePaths_TypedThrowSitesCarryPathAndGot: each typed-wire parse throw names the expected kind, the scriptc
// path of the value and its kind, and a dep call prefixes the child's path with where it read it.
func TestParsePaths_TypedThrowSitesCarryPathAndGot(t *testing.T) {
	opts := RenderOpts{EmitMode: constants.EmitTS}
	rendered := joinEntries(t, FamilyByKey("parseClone").Collect(nestedContainersDump(), opts, []ExtraRoot{typedVariantRoot("root")}))
	for _, want := range []string{
		"utl.invalid('object','$',utl.kindOf(v))",
		"utl.invalid('string','$.obj.name',utl.kindOf(v.obj.name))",
		"utl.invalid('array','$.arr',utl.kindOf(v.arr))",
		"utl.invalid('object','$.arr['+i0+']',utl.kindOf(el0))",
		"utl.invalid('array','$.tup',utl.kindOf(u0))",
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

// TestParsePaths_UnionThrowNamesItsProperty: a union that matches no member reports `union` at its property.
func TestParsePaths_UnionThrowNamesItsProperty(t *testing.T) {
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "num", Kind: reflection.KindNumber},
		{ID: "u", Kind: reflection.KindUnion, Children: []*reflection.RunType{makeRef("str"), makeRef("num")}},
		{ID: "pU", Kind: reflection.KindPropertySignature, Name: "u", IsSafeName: true, Child: makeRef("u")},
		{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pU")}},
	}
	rendered := joinEntries(t, FamilyByKey("parseClone").Collect(protocol.Dump{RunTypes: nodes}, RenderOpts{EmitMode: constants.EmitTS},
		[]ExtraRoot{typedVariantRoot("root")}))
	if !strings.Contains(rendered, "utl.invalid('union','$.u',utl.kindOf(v.u))") {
		t.Errorf("union throw must name $.u:\n%s", rendered)
	}
}

// TestParsePaths_HoistedFnTakesItsCallersIndex: a child body hoisted out of a loop gets the loop index its path reads,
// as an optional number param every caller passes; without it the throw would read an undeclared `e0`.
func TestParsePaths_HoistedFnTakesItsCallersIndex(t *testing.T) {
	rendered := joinEntries(t, FamilyByKey("restoreFromJsonClone").Collect(nestedContainersDump(), RenderOpts{EmitMode: constants.EmitTS},
		[]ExtraRoot{typedVariantRoot("root")}))
	for _, want := range []string{"function(_v: W_map,me0?: any,e0?: number)", "ctxFn0(v,me0,e0)", "'$['+e0+'][1]'"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("missing %s in:\n%s", want, rendered)
		}
	}
}

func TestPassPathReads_ThreadsThroughNestedCallers(t *testing.T) {
	items := map[string]string{
		"a": "const ctxFn0 = function(v,el0){throw utl.invalid('x','$['+i0+']',utl.kindOf(el0));}",
		"b": "const ctxFn1 = function(v){return ctxFn0(v,v[0]);}",
	}
	body := "for (let i0 = 0; i0 < v.length; i0++) {ctxFn1(v);}"
	got := passPathReads(body, items, []string{"a", "b"}, map[string][]string{"a": {"i0"}}, []string{body})
	if !strings.Contains(items["a"], "function(v,el0,i0"+tsMark+"?: number"+tsMark+")") {
		t.Errorf("ctxFn0 must take i0: %s", items["a"])
	}
	if !strings.Contains(items["b"], "function(v,i0"+tsMark+"?: number"+tsMark+")") || !strings.Contains(items["b"], "ctxFn0(v,v[0],i0)") {
		t.Errorf("ctxFn1 must take i0 and pass it on: %s", items["b"])
	}
	if got != "for (let i0 = 0; i0 < v.length; i0++) {ctxFn1(v,i0);}" {
		t.Errorf("the body must pass i0: %s", got)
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
	for _, want := range []string{"const ctxFn0 = function(v){", "index:ctxFn0(v)}", `utl.atPath(de0,\'$.index.\'+k0)`} {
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
			code: "const obj0 = v[1];const src0 = {...obj0};let el0 = src0.data;" + pathPlaceholder("el0"),
			want: "'$[1].data'",
		},
		{
			name: "positional slots",
			code: "const obj0 = v[1];const src0 = {};if (obj0[1] !== 0) {src0.data = obj0[1];}src0['a b'] = obj0[0];let el0 = src0.data;" +
				pathPlaceholder("el0") + pathPlaceholder("src0['a b']"),
			want: "'$[1][1]''$[1][0]'",
		},
		{
			name: "positional object as a whole",
			code: "const obj0 = v[1];const src0 = {};src0.data = obj0[1];" + pathPlaceholder("src0"),
			want: "'$[1]'",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := resolveParsePaths(tc.code, "v", []string{tc.code})
			if !strings.HasSuffix(got, tc.want) {
				t.Errorf("want the path %s at the end of:\n%s", tc.want, got)
			}
		})
	}
}
