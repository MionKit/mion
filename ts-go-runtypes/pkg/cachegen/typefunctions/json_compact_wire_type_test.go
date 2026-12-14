package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

// compactTypeText prints rootID's compact wire type over nodes, each `c:<id>` placeholder spelled C_<id>.
func compactTypeText(t *testing.T, nodes []*reflection.RunType, rootID string, opts RenderOpts) (string, error) {
	t.Helper()
	return printedWireText(t, nodes, rootID, func(resolve func(string) *reflection.RunType) func(*reflection.RunType) (string, error) {
		return NewCompactWireTypeGen(resolve, opts).Text
	}, typeprint.CompactModuleID, "C_")
}

func TestCompactWireTypeGen_Shapes(t *testing.T) {
	prop := func(id, name, child string, optional bool) *reflection.RunType {
		return &reflection.RunType{ID: id, Kind: reflection.KindProperty, Name: name, IsSafeName: true, Optional: optional, Child: makeRef(child)}
	}
	object := func(id string, members ...string) *reflection.RunType {
		children := make([]*reflection.RunType, len(members))
		for i, member := range members {
			children[i] = makeRef(member)
		}
		return &reflection.RunType{ID: id, Kind: reflection.KindObjectLiteral, Children: children}
	}
	union := func(id string, arms ...string) *reflection.RunType {
		refs := make([]*reflection.RunType, len(arms))
		safe := make([]*reflection.RunType, len(arms))
		for i, arm := range arms {
			refs[i], safe[i] = makeRef(arm), makeRef(arm)
		}
		return &reflection.RunType{ID: id, Kind: reflection.KindUnion, Children: refs, SafeUnionChildren: safe}
	}
	nodes := []*reflection.RunType{
		{ID: "str", Kind: reflection.KindString}, {ID: "num", Kind: reflection.KindNumber},
		{ID: "big", Kind: reflection.KindBigInt}, {ID: "und", Kind: reflection.KindUndefined},
		{ID: "date", Kind: reflection.KindClass, SubKind: reflection.SubKindDate, ClassRef: &reflection.ClassRef{Builtin: "Date"}},
		prop("pa", "a", "num", false), prop("pbOpt", "b", "str", true), prop("pInner", "inner", "inner", false),
		prop("pWhen", "when", "date", false), prop("pUnd", "u", "und", false),
		object("inner", "pa", "pbOpt"),
		object("outer", "pInner", "pWhen", "pUnd"),
		prop("pa2", "a", "str", false), object("other", "pa2", "pbOpt"),
		union("merged", "inner", "other"),
		union("withAtom", "str", "inner"),
		union("withBig", "big", "inner"),
		{ID: "rec", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
			{Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("num")}}},
		union("keyed", "rec", "inner"),
		{ID: "list", Kind: reflection.KindArray, Child: makeRef("inner")},
		wireArgument("item", "inner"), wireArgument("key", "str"),
		{ID: "set", Kind: reflection.KindClass, SubKind: reflection.SubKindSet, ClassRef: &reflection.ClassRef{Builtin: "Set"},
			Arguments: []*reflection.RunType{makeRef("item")}},
		{ID: "map", Kind: reflection.KindClass, SubKind: reflection.SubKindMap, ClassRef: &reflection.ClassRef{Builtin: "Map"},
			Arguments: []*reflection.RunType{makeRef("key"), makeRef("item")}},
		{ID: "pair", Kind: reflection.KindTuple, Children: []*reflection.RunType{
			{ID: "pairA", Kind: reflection.KindTupleMember, Child: makeRef("inner")},
			{ID: "pairB", Kind: reflection.KindTupleMember, Child: makeRef("num")}}},
		{ID: "box", Kind: reflection.KindClass, TypeName: "Box", ClassRef: &reflection.ClassRef{Name: "Box"},
			Children: []*reflection.RunType{prop("boxA", "a", "num", false), prop("boxB", "b", "str", true)}},
	}
	for rootID, want := range map[string]string{
		"inner":    "[number, string | 0]",
		"outer":    "[C_inner, string, undefined | null]",
		"merged":   "[number | string, string | 0]",
		"withAtom": "[number, string | 0] | string",
		"withBig":  "[0, string] | [-1, [number, string | 0]]",
		"keyed":    "C_rec | {a: number; b?: string}",
		"list":     "C_inner[]",
		"set":      "C_inner[]",
		"map":      "[string, C_inner][]",
		"pair":     "[C_inner, number]",
		"box":      "[number, string | 0]",
	} {
		got, err := compactTypeText(t, nodes, rootID, RenderOpts{})
		if err != nil || got != want {
			t.Errorf("%s compact wire = %q, %v; want %q", rootID, got, err, want)
		}
	}
}

// A keyed object (index signature) under an optional slot hoists into a ctx fn that lost the caller's presence
// check, so its TS accessor reads the optional member through `!`, as the clone encoder does.
func TestCompactForJson_HoistedKeyedChildNarrowsOptionalParent(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	refs := map[string]*reflection.RunType{"str": str}
	refs["idx"] = &reflection.RunType{ID: "idx", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "a", IsSafeName: true, Child: makeRef("str")},
		{Kind: reflection.KindIndexSignature, Index: makeRef("str"), Child: makeRef("str")},
	}}
	refs["root"] = &reflection.RunType{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{
		{Kind: reflection.KindPropertySignature, Name: "o", IsSafeName: true, Optional: true, Child: makeRef("idx")},
	}}
	walker := newTypedWireTestWalker(refs["root"], "cj", CompactForJsonEmitter{}, refs)
	walker.VariantOptions = nil
	code, _, _ := walker.Compile()
	ts := TsText(walker.ContextLines() + code)
	if !strings.Contains(ts, "v.o!.a") || strings.Contains(ts, "{a:v.o.a") {
		t.Errorf("expected the hoisted keyed child to read `v.o!`:\n%s", ts)
	}
	if js := JsText(walker.ContextLines() + code); strings.Contains(js, "!.") {
		t.Errorf("JS must carry no `!`:\n%s", js)
	}
}
