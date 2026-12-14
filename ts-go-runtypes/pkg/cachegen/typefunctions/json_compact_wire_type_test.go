package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/typeprint"
)

// compactTypeText prints rootID's compact wire type over nodes, each `c:<id>` placeholder spelled C_<id>.
func compactTypeText(t *testing.T, nodes []*reflection.RunType, rootID string, opts RenderOpts) (string, error) {
	t.Helper()
	refTable := make(map[string]*reflection.RunType, len(nodes))
	for _, node := range nodes {
		refTable[node.ID] = node
	}
	text, err := NewCompactWireTypeGen(func(id string) *reflection.RunType { return refTable[id] }, opts).Text(refTable[rootID])
	return typeprint.ReplaceDeclRefs(text, func(key string) string {
		id, ok := typeprint.CompactModuleID(key)
		if !ok {
			t.Fatalf("unexpected compact placeholder %q", key)
		}
		return "C_" + id
	}), err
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
	}
	for rootID, want := range map[string]string{
		"inner":    "[number, string | 0]",
		"outer":    "[C_inner, string, undefined | null]",
		"merged":   "[number | string, string | 0]",
		"withAtom": "[number, string | 0] | string",
		"withBig":  "[0, string] | [-1, [number, string | 0]]",
		"keyed":    "C_rec | {a: number; b?: string}",
	} {
		got, err := compactTypeText(t, nodes, rootID, RenderOpts{})
		if err != nil || got != want {
			t.Errorf("%s compact wire = %q, %v; want %q", rootID, got, err, want)
		}
	}
}
