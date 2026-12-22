package codenode

import (
	"slices"
	"testing"
)

func TestNamed_PrintsItsModulesPrefix(t *testing.T) {
	prints := map[TypeModule]string{ValueType: "T_ab", WireType: "W_ab", CompactType: "C_ab", ClassData: "D_ab", ClassHandler: "__rtcs_ab", RunTypesType: "ab"}
	for module := range typeModuleCount {
		name := TypeName{Module: module, ID: "ab"}
		node := Named(name)
		if got := node.Src(); got != prints[module] {
			t.Errorf("module %d prints %q, want %q", module, got, prints[module])
		}
		if got := TypeNames(node); !slices.Equal(got, []TypeName{name}) {
			t.Errorf("module %d is read back as %v", module, got)
		}
		if other := Named(TypeName{Module: module, ID: "ac"}); !SameBuild(node, Named(name)) || SameBuild(node, other) {
			t.Errorf("module %d: two names are the same build only when they print the same", module)
		}
	}
	if Named(TypeName{Module: WireType}) != nil {
		t.Error("a name with no id is a node")
	}
}

func castTo(id string) *Node { return Code(" as ", Named(TypeName{ValueType, id}), ")") }

func TestTypeNames_WalksWhatTheCodeSpells(t *testing.T) {
	v := Argument("v")
	cast := v.Cast("(", castTo("a"))
	element := Element("el0", cast.Member("x", true))
	declaration := Const("fn", Named(TypeName{ClassData, "line"}))
	shared := Named(TypeName{WireType, "b"})
	seen := map[Step]bool{}
	for _, row := range []struct {
		name string
		root *Node
		want []TypeName
	}{
		{"no tree", nil, nil},
		{"print order, once", Code(shared, "|", Named(TypeName{ValueType, "b"}), "|", shared), []TypeName{{WireType, "b"}, {ValueType, "b"}}},
		{"a hoisted line's value", declaration.Node(), []TypeName{{ClassData, "line"}}},
		{"a use of a hoisted line", declaration.Reference(), nil},
		{"text spelling a name", Text("T_a"), nil},
		{"a cast value", cast.Node(), []TypeName{{ValueType, "a"}}},
		{"a member of one", cast.Member("x", true).Node(), []TypeName{{ValueType, "a"}}},
		{"its position", cast.At(0).Node(), []TypeName{{ValueType, "a"}}},
		{"its last item", cast.FromEnd(1).Node(), []TypeName{{ValueType, "a"}}},
		{"asserted", cast.NonNull(true).Node(), []TypeName{{ValueType, "a"}}},
		{"a typed cast", v.As(NameType(TypeName{ValueType, "a"}), 0).Node(), []TypeName{{ValueType, "a"}}},
		{"a typed cast of a cast", cast.As(NameType(TypeName{ValueType, "b"}), InParens).Node(), []TypeName{{ValueType, "a"}, {ValueType, "b"}}},
		{"unwrapped", cast.Unwrapped().Node(), []TypeName{{ValueType, "a"}}},
		{"replaced, not the new value", cast.Replaced("x", v.Cast("(", castTo("c"))).Node(), []TypeName{{ValueType, "a"}}},
		{"a cast of a cast", cast.Cast("(", castTo("b")).Node(), []TypeName{{ValueType, "a"}, {ValueType, "b"}}},
		{"a cast index", v.Index(Key("k0", v).Cast("(", castTo("k"))).Node(), []TypeName{{ValueType, "k"}}},
		{"a cast object at a cast index", cast.Index(Key("k0", v).Cast("(", castTo("k"))).Node(), []TypeName{{ValueType, "a"}, {ValueType, "k"}}},
		{"at a counter", cast.Index(Counter("i0", 0)).Node(), []TypeName{{ValueType, "a"}}},
		{"at a key", cast.Index(Key("k0", v)).Node(), []TypeName{{ValueType, "a"}}},
		{"plain text around a value", v.View("(", " as any)").Node(), nil},
		{"a local taken from a cast value", element.Node(), nil},
		{"the path of a cast value", Path(cast.Member("x", true)), nil},
	} {
		if got := TypeNames(row.root); !slices.Equal(got, row.want) {
			t.Errorf("%s: names %v, want %v", row.name, got, row.want)
		}
		for step := row.root.Accessor(); step != nil; step = step.base {
			seen[step.step] = true
			if step.index != nil {
				seen[step.index.step] = true
			}
		}
	}
	for step := range stepCount {
		if !seen[step] {
			t.Errorf("step %d has no row", step)
		}
	}
	if v.Cast("(", nil) != v {
		t.Error("no cast built a new value")
	}
	if got := cast.Text(); got != "(v as T_a)" {
		t.Errorf("a cast prints %q", got)
	}
}

// A text built with no tree records its names as the walk does.
func TestNameList_RecordsWhatItSpells(t *testing.T) {
	var names NameList
	if text := names.Spell(RTUtils) + names.Spell(TypeName{WireType, "a"}) + names.Spell(RTUtils); text != "RTUtilsW_aRTUtils" {
		t.Errorf("spelled %q", text)
	}
	names.Add(TypeName{WireType, "a"}, PureFnId)
	if want := []TypeName{RTUtils, {WireType, "a"}, PureFnId}; !slices.Equal(names.All(), want) {
		t.Errorf("recorded %v, want %v", names.All(), want)
	}
}
