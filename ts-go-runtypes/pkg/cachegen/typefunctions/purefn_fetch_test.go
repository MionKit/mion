package typefunctions

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// typedFetch is the emitMode ts fetch of the pure fn `id`, typed from the entry its module imports.
func typedFetch(id string) string {
	return "utl.getPureFn<" + entrymodules.PureFnBinding(id) + ">('" + id + "' as PureFnId)"
}

// A typed-input validator types each pure-fn fetch in createRTFn; the code slot keeps the untyped fetch.
func TestUsePureFn_TypedFetch(t *testing.T) {
	uuid := &reflection.RunType{ID: "uid", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "uuid", Params: map[string]any{"version": "4"}}}
	propID := &reflection.RunType{ID: "pid", Kind: reflection.KindPropertySignature, Name: "id", IsSafeName: true, Child: makeRef("uid")}
	obj := &reflection.RunType{ID: "obj", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pid")}}
	dump := protocol.Dump{RunTypes: []*reflection.RunType{uuid, propID, obj}}
	typedInput := []string{constants.TypedInputOption}
	root := []ExtraRoot{{ID: "obj", VariantSuffix: constants.ValidateVariantSuffix(typedInput), Options: typedInput}}
	for _, tc := range []struct{ family, id string }{
		{"validate", purefnids.IsUUID},
		{"validateStrict", purefnids.HasUnknownKeysFromArray},
	} {
		t.Run(tc.family, func(t *testing.T) {
			typed := joinEntries(t, FamilyByKey(tc.family).Collect(dump, RenderOpts{EmitMode: constants.EmitTS, Profile: scriptcProfile()}, root))
			if !strings.Contains(typed, typedFetch(tc.id)+"!") {
				t.Errorf("createRTFn must fetch %s typed:\n%s", tc.id, typed)
			}
			if !strings.Contains(typed, `utl.getPureFn(\'`+tc.id+`\')`) {
				t.Errorf("the code slot must keep the untyped fetch:\n%s", typed)
			}
			plain := joinEntries(t, FamilyByKey(tc.family).Collect(dump, RenderOpts{EmitMode: constants.EmitBoth}, root))
			if strings.Contains(plain, "<"+entrymodules.PureFnBinding(tc.id)) {
				t.Errorf("an untyped emit mode must not type the fetch:\n%s", plain)
			}
		})
	}
}

// The circular guard's fetch is typed, an override's is not: the wrapper passes more args than an override may declare.
func TestPureFnFetch_GuardTypedOverrideNot(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	pName := &reflection.RunType{ID: "pName", Kind: reflection.KindProperty, Name: "name", IsSafeName: true, Child: makeRef("str")}
	pNext := &reflection.RunType{ID: "pNext", Kind: reflection.KindProperty, Name: "next", IsSafeName: true, Optional: true, Child: makeRef("node")}
	node := &reflection.RunType{ID: "node", Kind: reflection.KindObject, IsCircular: true, Children: []*reflection.RunType{makeRef("pName"), makeRef("pNext")}}
	composite, _ := constants.JsonCompositeByTag("jeCL")
	guard := collectJsonCompositeEntry(node, "jeCL", composite, RenderOpts{EmitMode: constants.EmitTS, Profile: typedProfile(false)}, entrymodules.Graph{}, refTableOf(str, pName, pNext, node), nil, true)
	if body := guard.ArgsText(); !strings.Contains(body, typedFetch(purefnids.FindCycle)+"!") {
		t.Errorf("circular guard must fetch findCycle typed:\n%s", body)
	}

	if !slices.Contains(guard.TypeNames, codenode.PureFnId) {
		t.Errorf("the guard's fetch names %v, not PureFnId", guard.TypeNames)
	}

	redirect := buildRedirectEntry("h_x", "val", &reflection.RunType{ID: "x", Kind: reflection.KindString}, "app:cfn1", RenderOpts{EmitMode: constants.EmitTS, Profile: typedProfile(false)})
	if body := redirect.ArgsText(); !strings.Contains(body, "const f = utl.usePureFn('app:cfn1' as PureFnId);") {
		t.Errorf("override must fetch its pure fn untyped:\n%s", body)
	}
	if want := []codenode.TypeName{codenode.RTUtils, {Module: codenode.ValueType, ID: "x"}, codenode.PureFnId}; !slices.Equal(redirect.TypeNames, want) {
		t.Errorf("the redirect names %v, want %v", redirect.TypeNames, want)
	}
}
