package typefunctions

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
)

// checkTypeNames fails on a type name spelled as text, which gets no import.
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

// typeNameOf splits name at its last `_`, which no id holds; with none before it, only a run-types type is a type name.
func typeNameOf(name string) (codenode.TypeName, bool) {
	cut := strings.LastIndexByte(name, '_') + 1
	if cut == 0 {
		return entrymodules.RuntimeTypeName(name)
	}
	module, ok := codenode.ModuleOf(name[:cut])
	return codenode.TypeName{Module: module, ID: name[cut:]}, ok && cut < len(name)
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
	runTypes := codenode.Code("function g(utl", utlParamType(true), "){return v.PureFnId === 'JsonSchemaDoc'}")
	runTypes.Src()
	checkFactoryTree("broken", runTypes)
	expectTreeCheckPanic(t, codenode.Code("function g(utl", walker.tsAnn(": RTUtils"), "){", v, "}"), "a text spells the type name RTUtils")
}
