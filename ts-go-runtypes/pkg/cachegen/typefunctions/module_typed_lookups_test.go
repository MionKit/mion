package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// nestedContainersDump is `{obj: Inner; arr: Inner[]; map: Map<string, Inner>; set: Set<Inner>}` with `Inner = {name: Lowercase}`.
func nestedContainersDump() protocol.Dump {
	position0, position1 := 0, 1
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString},
		{ID: "lower", Kind: reflection.KindString, FormatAnnotation: &reflection.FormatAnnotation{Name: "stringFormat",
			Params: map[string]any{"transform": map[string]any{"lowercase": true}}}},
		{ID: "pName", Kind: reflection.KindPropertySignature, Name: "name", IsSafeName: true, Child: makeRef("lower")},
		{ID: "inner", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pName")}},
		{ID: "arr", Kind: reflection.KindArray, Child: makeRef("inner")},
		{ID: "mk", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapKey, Name: "key", Position: &position0, Child: makeRef("str")},
		{ID: "mv", Kind: reflection.KindParameter, SubKind: reflection.SubKindMapValue, Name: "value", Position: &position1, Child: makeRef("inner")},
		{ID: "map", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, TypeName: "Map", Arguments: []*reflection.RunType{makeRef("mk"), makeRef("mv")}},
		{ID: "si", Kind: reflection.KindParameter, SubKind: reflection.SubKindSetItem, Name: "item", Position: &position0, Child: makeRef("inner")},
		{ID: "set", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, TypeName: "Set", Arguments: []*reflection.RunType{makeRef("si")}},
		{ID: "pObj", Kind: reflection.KindPropertySignature, Name: "obj", IsSafeName: true, Child: makeRef("inner")},
		{ID: "pArr", Kind: reflection.KindPropertySignature, Name: "arr", IsSafeName: true, Child: makeRef("arr")},
		{ID: "pMap", Kind: reflection.KindPropertySignature, Name: "map", IsSafeName: true, Child: makeRef("map")},
		{ID: "pSet", Kind: reflection.KindPropertySignature, Name: "set", IsSafeName: true, Child: makeRef("set")},
		{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{makeRef("pObj"), makeRef("pArr"), makeRef("pMap"), makeRef("pSet")}},
	}
	return protocol.Dump{RunTypes: nodes}
}

// TestRenderFormatTransform_CastsBrandedWrites: a typed format body writes a transformed string back as its branded type.
func TestRenderFormatTransform_CastsBrandedWrites(t *testing.T) {
	opts := RenderOpts{EmitMode: constants.EmitTS, Scriptc: true}
	rendered := joinEntries(t, FamilyByKey("formatTransform").Collect(nestedContainersDump(), opts, []ExtraRoot{{ID: "inner"}}))
	rendered += joinEntries(t, FamilyByKey("formatTransform").Collect(nestedContainersDump(), opts, []ExtraRoot{{ID: "root"}}))
	if !strings.Contains(rendered, "v.name = (v.name.toLowerCase()) as T_lower") || !strings.Contains(rendered, "v.arr[i0]!.name = (v.arr[i0]!.name.toLowerCase()) as T_lower") {
		t.Errorf("format write-back must cast to T_lower:\n%s", rendered)
	}
	if strings.Contains(rendered, "as unknown as") || strings.Contains(rendered, "v: any") {
		t.Errorf("format body must be typed:\n%s", rendered)
	}
}
