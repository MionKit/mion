package structural

import (
	"slices"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// typedScratch answers the typed unique check with a fixed node, as the scriptc typed path does.
type typedScratch struct {
	*formats.ScratchEmitContext
	check *codenode.Node
}

func (ctx typedScratch) TypedUniqueItemsCheck(string) *codenode.Node { return ctx.check }

func (typedScratch) UniqueItemsHelperArg(vλl string) *codenode.Node { return codenode.Text(vλl) }

type nodeChecksCase struct {
	name       string
	kind       reflection.ReflectionKind
	annotation func(params map[string]any) *reflection.FormatAnnotation
}

var nodeChecksCases = []nodeChecksCase{
	{"array", reflection.KindArray, arrAnnotation},
	{"set", reflection.KindClass, setAnnotation},
	{"map", reflection.KindClass, mapAnnotation},
}

// TestStructuralFormats_UniqueCheckIsAChild: the typed unique check reaches the format's node as a listed child.
func TestStructuralFormats_UniqueCheckIsAChild(t *testing.T) {
	for _, tc := range nodeChecksCases {
		emitter, _ := formats.Lookup(tc.kind, tc.annotation(nil).Name)
		nodeChecks := emitter.(formats.NodeChecks)
		annotation := tc.annotation(map[string]any{"maxItems": 3.0, "uniqueItems": true})
		check := codenode.Glue(func() string { return "typedCheck(v)" })
		ctx := typedScratch{ScratchEmitContext: formats.NewScratchEmitContext(), check: check}
		if node := nodeChecks.EmitValidateCheckNode(annotation, "v", ctx); !slices.Contains(node.Children(), check) {
			t.Errorf("%s validate: the unique check is not a child of %q", tc.name, node.Src())
		}
		if node := nodeChecks.EmitValidationErrorsCheckNode(annotation, "v", "pth", "er", ctx); !slices.Contains(node.Children(), check) {
			t.Errorf("%s errors: the unique check is not a child of %q", tc.name, node.Src())
		}
	}
}
