package typefunctions

import (
	"fmt"
	"slices"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
)

// checkTypeNames: a type module's name is always a leaf, or its cast's node on a value: text spelling one gets no import.
func checkTypeNames(nodes []*codenode.Node, fail func(*codenode.Node, string)) {
	for _, node := range nodes {
		text := codenode.OwnText(node)
		if accessor := node.Accessor(); accessor != nil {
			text = accessor.Text()
		}
		for _, name := range namesSpelledIn(text) {
			if typeName, ok := typeNameOf(name); ok && !slices.Contains(codenode.TypeNames(node), typeName) {
				fail(node, fmt.Sprintf("a text spells the type name %s", name))
			}
		}
	}
}

func typeNameOf(name string) (codenode.TypeName, bool) {
	for _, module := range []codenode.TypeModule{codenode.ValueType, codenode.WireType, codenode.CompactType, codenode.ClassData, codenode.ClassHandler} {
		if prefix := module.Prefix(); len(name) > len(prefix) && name[:len(prefix)] == prefix {
			return codenode.TypeName{Module: module, ID: name[len(prefix):]}, true
		}
	}
	return codenode.TypeName{}, false
}

func TestTreeCheck_FailsOnATypeNameSpelledAsText(t *testing.T) {
	v, walker := codenode.Argument("v"), &Walker{Typed: true}
	name := walker.valueRef("ab")
	leaf := codenode.Code("let x", walker.tsSpan(": ", name), " = ", v.Cast(walker.tsAnn("("), walker.tsSpan(" as ", name, ")")), " + 'T_cd'")
	leaf.Src()
	checkFactoryTree("broken", leaf)
	for _, broken := range []*codenode.Node{
		codenode.Code("let x", walker.tsAnn(": T_ab"), " = ", v),
		codenode.Code("let x = ", v.View(walker.tsAnn("("), walker.tsAnn(" as T_ab)"))),
	} {
		expectTreeCheckPanic(t, broken, "a text spells the type name T_ab")
	}
}
