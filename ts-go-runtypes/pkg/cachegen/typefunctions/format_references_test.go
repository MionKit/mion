package typefunctions

import (
	"slices"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// A format check names each line it hoists by reference, and a hoisted helper names the lines its own body uses.
func TestFormatChecks_ReferenceTheLinesTheyHoist(t *testing.T) {
	str := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	formatted := func(node reflection.RunType, name string, params map[string]any) *reflection.RunType {
		node.ID = "root"
		node.FormatAnnotation = &reflection.FormatAnnotation{Name: name, Params: params}
		return &node
	}
	closed := map[string]any{"closed": []any{"a", "b", "c", "d", "e", "f", "g", "h", "i"}, "closedPatterns": []any{"^x_"}}
	for _, row := range []struct {
		name string
		root *reflection.RunType
		// check is what the check itself names; helper, when set, is what the hoisted function named by check[0] names.
		check, helper []string
	}{
		{name: "pattern", root: formatted(reflection.RunType{Kind: reflection.KindString}, "stringFormat",
			map[string]any{"pattern": map[string]any{"source": "^a", "flags": ""}}), check: []string{"reFmt0"}},
		{name: "unique items", root: formatted(reflection.RunType{Kind: reflection.KindArray, Child: makeRef("str")}, "formattedArray",
			map[string]any{"uniqueItems": true}), check: []string{"ctxFn0", "yEiuljnz_g"}},
		{name: "closed object", root: formatted(reflection.RunType{Kind: reflection.KindObjectLiteral}, "formattedObject", closed),
			check: []string{"okObj0"}, helper: []string{"ksObj0", "reObj0"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			walker := NewWalker(row.root, "val_root", ValidateEmitter{})
			walker.RefTable = refTableOf(str, row.root)
			compiled := walker.Compile()
			names := referencesIn(compiled.inner)
			if !slices.Equal(names, row.check) {
				t.Errorf("the check names %v, want %v in:\n%s", names, row.check, compiled.inner.Src())
			}
			if len(row.helper) == 0 {
				return
			}
			helper := slices.IndexFunc(compiled.declarations, func(line *codenode.Node) bool {
				return strings.HasPrefix(line.Src(), "const "+row.check[0]+" = ")
			})
			if helper < 0 || !slices.Equal(referencesIn(compiled.declarations[helper].Children()[0]), row.helper) {
				t.Errorf("want the helper to name %v, lines: %s", row.helper, declaredLines(walker))
			}
		})
	}
}
