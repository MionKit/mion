package structural

import (
	"strconv"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsengine"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

var (
	checkedValue = codenode.Argument("v")
	errorPath    = codenode.Argument("pth").Node()
)

// stubCtx is a minimal formats.EmitContext for direct emitter tests: it records
// the prologue items the emitter hoists so the tests can assert on them, and
// hands out collision-free local names the way the walker does.
type stubCtx struct {
	shared   map[string]string
	items    map[string]string
	order    []string
	counters map[string]int
	pureFns  []string
}

func newStubCtx() *stubCtx {
	return &stubCtx{items: map[string]string{}, shared: map[string]string{}, counters: map[string]int{}}
}

func (c *stubCtx) AddPureFnDependency(_ string) {}

func (c *stubCtx) UsePureFn(id string) *codenode.Node {
	c.pureFns = append(c.pureFns, id)
	// Stands in for the alias the real context binds. That alias comes off the
	// id, which is a hash, so the readable name the generator records is what
	// keeps these expectations legible.
	if name := purefnids.NameOf(id); name != "" {
		return codenode.Text(name)
	}
	return codenode.Text(id)
}

func (c *stubCtx) Hoist(prefix, key string, build func() *codenode.Node) *codenode.Node {
	if name, known := c.shared[prefix+key]; known {
		return codenode.Text(name)
	}
	value := build()
	if value == nil {
		return nil
	}
	name := c.NextLocalVar(prefix)
	c.order = append(c.order, name)
	c.items[name] = "const " + name + " = " + value.Src()
	if key != "" {
		c.shared[prefix+key] = name
	}
	return codenode.Text(name)
}

func (c *stubCtx) EmitDiagnostic(_ string, _ ...string) {}
func (c *stubCtx) JSEngine() jsengine.Engine            { return nil }
func (c *stubCtx) PatternSampleCount() int              { return 0 }
func (c *stubCtx) PatternGenFailure(_, _ string) formats.PatternGenFailure {
	return formats.PatternGenFailure{}
}

func (*stubCtx) AnyType() *codenode.TSType { return nil }

func (c *stubCtx) NextLocalVar(prefix string) string {
	name := prefix + strconv.Itoa(c.counters[prefix])
	c.counters[prefix]++
	return name
}

// prologue joins every hoisted declaration in insertion order.
func (c *stubCtx) prologue() string {
	parts := make([]string, 0, len(c.order))
	for _, key := range c.order {
		parts = append(parts, c.items[key])
	}
	return strings.Join(parts, ";")
}

func objAnnotation(params map[string]any) *reflection.FormatAnnotation {
	return &reflection.FormatAnnotation{Name: formattedObjectName, Params: params}
}

func keyList(keys ...string) []any {
	out := make([]any, len(keys))
	for i, key := range keys {
		out[i] = key
	}
	return out
}

// The closed check must allocate nothing per key: no key array, no callback, no `[…]` literal.
func TestFormattedObject_ClosedWalkIsAllocationFree(t *testing.T) {
	ctx := newStubCtx()
	emitter := formattedObjectEmitter{kind: reflection.KindObjectLiteral}
	got := emitter.EmitValidateCheck(objAnnotation(map[string]any{"closed": keyList("id", "name")}), checkedValue, ctx).Src()

	if got != "okObj0(v)" {
		t.Fatalf("check = %q, want a call to the hoisted walk fn", got)
	}
	prologue := ctx.prologue()
	for _, banned := range []string{"Object.keys", ".every(", ".includes(", "new RegExp"} {
		if strings.Contains(prologue, banned) {
			t.Errorf("prologue must not contain %q; got %q", banned, prologue)
		}
	}
	if !strings.Contains(prologue, "for (const k in o)") {
		t.Errorf("prologue must sweep with for…in; got %q", prologue)
	}
	if !strings.Contains(prologue, "k === 'id' || k === 'name'") {
		t.Errorf("small key lists use an identity chain; got %q", prologue)
	}
}

// A pattern regex built inside the walk would recompile once per key per call.
func TestFormattedObject_ClosedPatternsHoistTheRegex(t *testing.T) {
	ctx := newStubCtx()
	emitter := formattedObjectEmitter{kind: reflection.KindObjectLiteral}
	params := map[string]any{"closed": keyList("id"), "closedPatterns": keyList("^col_")}
	emitter.EmitValidateCheck(objAnnotation(params), checkedValue, ctx)

	prologue := ctx.prologue()
	if !strings.Contains(prologue, `const reObj0 = new RegExp("^col_")`) {
		t.Fatalf("pattern regex must hoist into the prologue; got %q", prologue)
	}
	// The loop body may only reference the hoisted var.
	if count := strings.Count(prologue, "new RegExp"); count != 1 {
		t.Errorf("regex constructed %d times, want exactly 1: %q", count, prologue)
	}
	walk := ctx.items["okObj0"]
	if !strings.Contains(walk, "reObj0.test(k)") {
		t.Errorf("walk must reference the hoisted regex; got %q", walk)
	}
}

// Above identityChainMaxKeys the test uses a hoisted Set, as the index-signature sibling skip does (unknownkeys_shared.go).
func TestFormattedObject_LargeKeyListUsesHoistedSet(t *testing.T) {
	keys := make([]string, 0, identityChainMaxKeys+1)
	for i := 0; i <= identityChainMaxKeys; i++ {
		keys = append(keys, "k"+strconv.Itoa(i))
	}
	ctx := newStubCtx()
	emitter := formattedObjectEmitter{kind: reflection.KindObjectLiteral}
	emitter.EmitValidateCheck(objAnnotation(map[string]any{"closed": keyList(keys...)}), checkedValue, ctx)

	prologue := ctx.prologue()
	if !strings.Contains(prologue, "new Set(") {
		t.Fatalf("above the threshold the key list must hoist as a Set; got %q", prologue)
	}
	if !strings.Contains(ctx.items["okObj0"], "ksObj0.has(k)") {
		t.Errorf("walk must probe the hoisted Set; got %q", ctx.items["okObj0"])
	}
}

func TestFormattedObject_BoundsShareTheClosedWalk(t *testing.T) {
	ctx := newStubCtx()
	emitter := formattedObjectEmitter{kind: reflection.KindObjectLiteral}
	params := map[string]any{"minProperties": 1.0, "maxProperties": 3.0, "closed": keyList("a")}
	emitter.EmitValidateCheck(objAnnotation(params), checkedValue, ctx)

	walk := ctx.items["okObj0"]
	if count := strings.Count(walk, "for (const k in"); count != 1 {
		t.Fatalf("expected exactly one sweep, got %d: %q", count, walk)
	}
	if !strings.Contains(walk, "n >= 1 && n <= 3") {
		t.Errorf("both bounds must resolve from the counted sweep; got %q", walk)
	}
	if strings.Contains(walk, "Object.keys") {
		t.Errorf("counting must not allocate a key array; got %q", walk)
	}
}

// A bare `additionalProperties: false` with no `properties` admits only `{}`.
func TestFormattedObject_NoAllowedKeysRejectsEveryKey(t *testing.T) {
	for _, row := range []struct {
		params map[string]any
		empty  string
	}{
		{map[string]any{}, "true"},
		{map[string]any{"minProperties": 1.0}, "false"},
		{map[string]any{"minProperties": 0.0, "maxProperties": 0.0}, "true"},
		{map[string]any{"maxProperties": -1.0}, "false"},
	} {
		ctx := newStubCtx()
		row.params["closed"] = []any{}
		formattedObjectEmitter{kind: reflection.KindObjectLiteral}.EmitValidateCheck(objAnnotation(row.params), checkedValue, ctx)
		if want := "for (const k in o) return false;return " + row.empty; !strings.Contains(ctx.items["okObj0"], want) {
			t.Errorf("%v: want %q, got %q", row.params, want, ctx.items["okObj0"])
		}
	}
}

// One statement per keyword, so each failure reports under its own name; the bounds share one hoisted count fn.
func TestFormattedObject_ErrorsLaneAttributesEachKeyword(t *testing.T) {
	ctx := newStubCtx()
	emitter := formattedObjectEmitter{kind: reflection.KindObjectLiteral}
	params := map[string]any{"minProperties": 1.0, "maxProperties": 3.0, "closed": keyList("a")}
	got := emitter.EmitValidationErrorsCheck(objAnnotation(params), checkedValue, errorPath, "er", ctx).Src()

	for _, keyword := range []string{"minProperties", "maxProperties", "closed"} {
		if !strings.Contains(got, "'"+keyword+"'") {
			t.Errorf("errors lane must report %q; got %q", keyword, got)
		}
	}
	if count := strings.Count(ctx.prologue(), "function(o){let n = 0"); count != 1 {
		t.Errorf("both bounds must share ONE hoisted count fn; prologue = %q", ctx.prologue())
	}
	if strings.Contains(got, "Object.keys") || strings.Contains(got, ".every(") {
		t.Errorf("errors lane must not allocate per key; got %q", got)
	}
}

// Direct emitter callers pass no context: the sweep runs as an IIFE rather than panicking.
func TestFormattedObject_NoContextStillEmits(t *testing.T) {
	emitter := formattedObjectEmitter{kind: reflection.KindObjectLiteral}
	got := emitter.EmitValidateCheck(objAnnotation(map[string]any{"closed": keyList("a")}), checkedValue, nil).Src()
	if !strings.Contains(got, "for (const k in o)") || !strings.HasSuffix(got, "(v)") {
		t.Errorf("context-free emit must still produce the sweep; got %q", got)
	}
}

func TestFormattedObject_EmptyAnnotationEmitsNothing(t *testing.T) {
	ctx := newStubCtx()
	emitter := formattedObjectEmitter{kind: reflection.KindObjectLiteral}
	if got := emitter.EmitValidateCheck(objAnnotation(map[string]any{}), checkedValue, ctx).Src(); got != "" {
		t.Errorf("no keywords should emit no check; got %q", got)
	}
	if len(ctx.order) != 0 {
		t.Errorf("no keywords should hoist nothing; got %v", ctx.order)
	}
}
