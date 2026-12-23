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
		text, recorded := codenode.OwnText(node, codenode.TS), codenode.TypeNames(node)
		if accessor := node.Accessor(); accessor != nil {
			text = accessor.Text()
		} else if len(recorded) != 1 || text != recorded[0].Module.Prefix()+recorded[0].ID {
			// No type name itself, so the names its children record are not in its own text.
			recorded = nil
		}
		for _, name := range namesSpelledIn(text) {
			if typeName, ok := typeNameOf(name); ok && !slices.Contains(recorded, typeName) {
				fail(node, fmt.Sprintf("a text spells the type name %s", name))
			}
		}
	}
}

// typeNameOf splits name at its last `_`, which no id holds; a name with none can only be a run-types type.
func typeNameOf(name string) (codenode.TypeName, bool) {
	cut := strings.LastIndexByte(name, '_') + 1
	if cut == 0 {
		return entrymodules.RuntimeTypeName(name)
	}
	module, ok := codenode.ModuleOf(name[:cut])
	return codenode.TypeName{Module: module, ID: name[cut:]}, ok && cut < len(name)
}

func TestTreeCheck_FailsOnATypeNameSpelledAsText(t *testing.T) {
	v, walker := codenode.Argument("v"), &Walker{FnName: "broken", Typed: true, Emitter: FamilyByKey("validate").Emitter}
	name := codenode.Named(valueName("ab"))
	leaf := codenode.Code("let x", codenode.Annotation(codenode.NameType(valueName("ab")), false), " = ", v.As(codenode.NameType(valueName("ab")), codenode.InParens), " + 'T_cd'")
	leaf.Src()
	frameRecordFor(walker)
	checkFactoryTree("broken", leaf)
	for _, broken := range []*codenode.Node{
		codenode.Code("let x", walker.tsAnn(": T_ab"), " = ", v),
		codenode.Code("let x = ", v.View(walker.tsAnn("("), walker.tsAnn(" as T_ab)"))),
	} {
		expectTreeCheckPanic(t, broken, "a text spells the type name T_ab")
	}
	runTypes := codenode.Code("function g(utl", codenode.Annotation(typeRTUtils, false), "){return v.PureFnId === 'JsonSchemaDoc'}")
	runTypes.Src()
	frameRecordFor(walker)
	checkFactoryTree("broken", runTypes)
	for spelled, of := range map[string]*codenode.TSType{"T_ab": codenode.WordType("T_ab"), "RTUtils": codenode.GenericType("RTUtils", typeAny)} {
		expectTreeCheckPanic(t, codenode.Code("let x", codenode.Annotation(of, false), " = ", v), "a text spells the type name "+spelled)
	}
	// The same name on a neighbour does not record the one written as text.
	expectTreeCheckPanic(t, codenode.Code(walker.tsAnn(": T_ab"), walker.tsSpan(" & ", name)), "a text spells the type name T_ab")
	expectTreeCheckPanic(t, codenode.Code("function g(utl", walker.tsAnn(": RTUtils"), "){", v, "}"), "a text spells the type name RTUtils")
}
