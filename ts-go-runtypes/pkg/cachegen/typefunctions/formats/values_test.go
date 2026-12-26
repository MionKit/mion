package formats_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// spelledIn returns a text of the tree that holds name, "" when only the listed values spell it.
func spelledIn(node *codenode.Node, name string) string {
	if node == nil || node.Accessor() != nil {
		return ""
	}
	own := codenode.OwnText(node, codenode.TS)
	if strings.Contains(own, name) {
		return own
	}
	for _, child := range node.Children() {
		if text := spelledIn(child, name); text != "" {
			return text
		}
	}
	return ""
}

func TestSpelledIn_FindsAValueWrittenAsText(t *testing.T) {
	v := codenode.Argument("someValue")
	if text := spelledIn(codenode.Code("check(", v, ") && other"), "someValue"); text != "" {
		t.Errorf("a listed value counts as text: %q", text)
	}
	for name, node := range map[string]*codenode.Node{
		"plain text": codenode.Text("check(someValue)"),
		"glued":      codenode.Code("check(", v, ") && someValue.length > 1"),
		"nested":     codenode.Code("(", codenode.Code("check(someValue)"), ")", v),
	} {
		if spelledIn(node, "someValue") == "" {
			t.Errorf("%s: the value written as text is not found", name)
		}
	}
}

// TestFormats_ListTheirValues: a format's nodes spell the checked value, the error path and the errors list only through listed nodes.
func TestFormats_ListTheirValues(t *testing.T) {
	v, path, list := codenode.Argument("someValue"), codenode.Argument("somePath"), codenode.Argument("someList")
	for _, emitter := range formats.Registered() {
		samples := append(formats.ErrorKeySamples(emitter.Name()),
			map[string]any{formats.TransformParamsKey: map[string]any{"trim": true, "capitalize": true}},
			map[string]any{"separators": " -", formats.TransformParamsKey: map[string]any{"stripSeparators": true}})
		for _, params := range samples {
			annotation := &reflection.FormatAnnotation{Name: emitter.Name(), Params: params}
			nodes := map[string]*codenode.Node{
				"validate": emitter.EmitValidateCheck(annotation, v, formats.NewScratchEmitContext()),
				"errors":   emitter.EmitValidationErrorsCheck(annotation, v, path, list, formats.NewScratchEmitContext()),
			}
			if transformer, ok := emitter.(formats.FormatTransformer); ok {
				nodes["transform"] = transformer.EmitFormatTransform(annotation, v, formats.NewScratchEmitContext())
			}
			for lane, node := range nodes {
				for _, name := range []string{"someValue", "somePath", "someList"} {
					if text := spelledIn(node, name); text != "" {
						t.Errorf("format %q (kind %v) %s with %v: %s is written as text in %q", emitter.Name(), emitter.Kind(), lane, params, name, text)
					}
				}
			}
		}
	}
}
