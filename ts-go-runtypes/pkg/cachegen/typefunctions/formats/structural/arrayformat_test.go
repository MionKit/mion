package structural

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats/formatstest"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

func arrAnnotation(params map[string]any) *reflection.FormatAnnotation {
	return &reflection.FormatAnnotation{Name: formattedArrayName, Params: params}
}

// The canonical form is built once per module, reached through the array's own predicate, never one shared by a
// runtime kind test.
func TestFormattedArray_UniqueItemsGoesThroughThePureFn(t *testing.T) {
	ctx := formatstest.NewContext()
	emitter := formattedArrayEmitter{kind: reflection.KindArray}
	got := emitter.EmitValidateCheck(arrAnnotation(map[string]any{"uniqueItems": true}), checkedValue, ctx).Src()

	if got != purefnids.NameOf(purefnids.UniqueArrayItems)+"(v)" {
		t.Fatalf("check = %q, want a call to the pure-fn alias", got)
	}
	if len(ctx.PureFns) != 1 || ctx.PureFns[0] != purefnids.UniqueArrayItems {
		t.Fatalf("pure fns = %v, want exactly ["+purefnids.UniqueArrayItems+"]", ctx.PureFns)
	}
	for _, banned := range []string{"const canon", "JSON.stringify", "new Set("} {
		if strings.Contains(got, banned) {
			t.Errorf("emitted body must not inline %q; got %q", banned, got)
		}
	}
}

// TestFormattedArray_UniqueItemsPureFnsAreDistinct — the three uniqueItems walks
// live in pure-fns-utils, which the package entry side-effect imports, so they are
// registered even for a program that never imports `@mionjs/run-types/formats`.
func TestFormattedArray_UniqueItemsPureFnsAreDistinct(t *testing.T) {
	for _, id := range []string{purefnids.UniqueArrayItems, purefnids.UniqueSetMembers, purefnids.UniqueMapEntries} {
		if !purefnids.Has(id) {
			t.Errorf("id = %q, want a package-owned pure fn the entry side-effect registers", id)
		}
	}
	// One pure fn per family, and no two the same: sharing one would put a
	// runtime kind test back in the hot path and make every type import all
	// three walks.
	seen := map[string]bool{}
	for _, id := range []string{purefnids.UniqueArrayItems, purefnids.UniqueSetMembers, purefnids.UniqueMapEntries} {
		if seen[id] {
			t.Errorf("two families share the uniqueItems pure fn %q", id)
		}
		seen[id] = true
	}
}

func TestFormattedArray_BothLanesShareOnePureFnAlias(t *testing.T) {
	ctx := formatstest.NewContext()
	emitter := formattedArrayEmitter{kind: reflection.KindArray}
	got := emitter.EmitValidationErrorsCheck(arrAnnotation(map[string]any{"uniqueItems": true}), checkedValue, errorPath, formatstest.ErrorsList, ctx).Src()

	if !strings.Contains(got, "uniqueArrayItems(v)") {
		t.Errorf("errors lane must use the pure fn; got %q", got)
	}
	if !strings.Contains(got, "'uniqueItems'") {
		t.Errorf("errors lane must report under the uniqueItems keyword; got %q", got)
	}
}

// `v.length` is a field read, so there is nothing to hoist.
func TestFormattedArray_LengthBoundsUnchanged(t *testing.T) {
	ctx := formatstest.NewContext()
	emitter := formattedArrayEmitter{kind: reflection.KindArray}
	got := emitter.EmitValidateCheck(arrAnnotation(map[string]any{"minItems": 1.0, "maxItems": 4.0}), checkedValue, ctx).Src()

	if got != "v.length>=1&&v.length<=4" {
		t.Errorf("check = %q, want the inline length compares", got)
	}
	if len(ctx.Lines) != 0 || len(ctx.PureFns) != 0 {
		t.Errorf("length bounds should hoist nothing; items=%v pureFns=%v", ctx.Lines, ctx.PureFns)
	}
}
