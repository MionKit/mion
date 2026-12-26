package structural

import (
	"slices"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats/formatstest"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// typedScratch answers the typed unique check with a fixed node, as the scriptc typed path does.
type typedScratch struct {
	*formats.ScratchEmitContext
	check *codenode.Node
}

func (ctx typedScratch) TypedUniqueItemsCheck(*codenode.Accessor) *codenode.Node { return ctx.check }

func (typedScratch) UniqueItemsHelperArg(v *codenode.Accessor) *codenode.Node { return v.Node() }

type uniqueCheckCase struct {
	name       string
	kind       reflection.ReflectionKind
	annotation func(params map[string]any) *reflection.FormatAnnotation
}

var uniqueCheckCases = []uniqueCheckCase{
	{"array", reflection.KindArray, arrAnnotation},
	{"set", reflection.KindClass, setAnnotation},
	{"map", reflection.KindClass, mapAnnotation},
}

func reaches(node, wanted *codenode.Node) bool {
	return node == wanted || slices.ContainsFunc(node.Children(), func(child *codenode.Node) bool { return reaches(child, wanted) })
}

// TestStructuralFormats_UniqueCheckIsAChild: the typed unique check reaches the format's node as a listed child.
func TestStructuralFormats_UniqueCheckIsAChild(t *testing.T) {
	for _, tc := range uniqueCheckCases {
		emitter, _ := formats.Lookup(tc.kind, tc.annotation(nil).Name)
		annotation := tc.annotation(map[string]any{"maxItems": 3.0, "uniqueItems": true})
		check := codenode.Text("typedCheck(v)")
		ctx := typedScratch{ScratchEmitContext: formats.NewScratchEmitContext(), check: check}
		if node := emitter.EmitValidateCheck(annotation, checkedValue, ctx); !reaches(node, check) {
			t.Errorf("%s validate: the unique check is not a child of %q", tc.name, node.Src())
		}
		if node := emitter.EmitValidationErrorsCheck(annotation, checkedValue, errorPath, formatstest.ErrorsList, ctx); !reaches(node, check) {
			t.Errorf("%s errors: the unique check is not a child of %q", tc.name, node.Src())
		}
	}
}
