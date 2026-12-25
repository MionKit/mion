package datetime

import (
	"strconv"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsengine"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

var (
	checkedValue = codenode.Argument("v")
	errorPath    = codenode.Argument("pth").Node()
)

// Pins the dateTime separator search in every emitted lane: the error lane once spelled its own
// .indexOf("T"), so RFC 3339's `1963-06-19t08:30:06z` validated true and still drew a splitChar error.
// JS twin: packages/run-types/test/features/datetime-splitchar-lane-disagreement.test.ts.

// splitStubCtx is a minimal formats.EmitContext whose UsePureFn returns the id, the alias these expectations spell.
type splitStubCtx struct {
	shared   map[string]string
	items    map[string]string
	counters map[string]int
}

func newSplitStubCtx() *splitStubCtx {
	return &splitStubCtx{items: map[string]string{}, shared: map[string]string{}, counters: map[string]int{}}
}

func (c *splitStubCtx) AddPureFnDependency(_ string)       {}
func (c *splitStubCtx) UsePureFn(id string) *codenode.Node { return codenode.Text(id) }
func (c *splitStubCtx) Hoist(prefix, key string, build func() *codenode.Node) *codenode.Node {
	if name, known := c.shared[prefix+key]; known {
		return codenode.Text(name)
	}
	value := build()
	if value == nil {
		return nil
	}
	name := c.NextLocalVar(prefix)
	c.items[name] = "const " + name + " = " + value.Src()
	if key != "" {
		c.shared[prefix+key] = name
	}
	return codenode.Text(name)
}
func (c *splitStubCtx) EmitDiagnostic(_ string, _ ...string) {}
func (c *splitStubCtx) JSEngine() jsengine.Engine            { return nil }
func (c *splitStubCtx) PatternSampleCount() int              { return 0 }
func (c *splitStubCtx) PatternGenFailure(_, _ string) formats.PatternGenFailure {
	return formats.PatternGenFailure{}
}
func (*splitStubCtx) AnyType() *codenode.TSType { return nil }

func (c *splitStubCtx) NextLocalVar(prefix string) string {
	name := prefix + strconv.Itoa(c.counters[prefix])
	c.counters[prefix]++
	return name
}

func dateTimeAnnotation(params map[string]any) *reflection.FormatAnnotation {
	return &reflection.FormatAnnotation{Name: "dateTime", Params: params}
}

func TestSplitSearch_CaseInsensitiveOnlyForALetter(t *testing.T) {
	cases := []struct {
		splitChar string
		want      string
		regex     string
	}{
		{"T", "v.search(re0)", `const re0 = new RegExp("[Tt]")`},
		{"t", "v.search(re0)", `const re0 = new RegExp("[Tt]")`},
		{" ", `v.indexOf(" ")`, ""},
		{"_", `v.indexOf("_")`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.splitChar, func(t *testing.T) {
			ctx := newSplitStubCtx()
			if got := splitSearch(ctx, checkedValue, tc.splitChar).Src(); got != tc.want || ctx.items["re0"] != tc.regex {
				t.Fatalf("splitSearch(%q) = %q with %q, want %q with %q", tc.splitChar, got, ctx.items["re0"], tc.want, tc.regex)
			}
		})
	}
}

// A value the validate lane accepts must not draw an error from the error lane.
func TestDateTime_BothLanesUseTheSameSeparatorSearch(t *testing.T) {
	for _, splitChar := range []string{"T", "t", " ", "_"} {
		t.Run(splitChar, func(t *testing.T) {
			params := map[string]any{"splitChar": splitChar}
			annotation := dateTimeAnnotation(params)
			want := splitSearch(newSplitStubCtx(), checkedValue, splitChar).Src()

			ctx := newSplitStubCtx()
			validate, inValidate := dateTimeEmitter{}.EmitValidateCheck(annotation, checkedValue, ctx).Src(), "const dtp = "+splitSearch(ctx, codenode.Argument("s"), splitChar).Src()+";"
			if validate != "okDateTime0(v)" || !strings.Contains(ctx.items["okDateTime0"], inValidate) {
				t.Fatalf("validate lane = %q with %q, want it to locate the separator with %q", validate, ctx.items["okDateTime0"], inValidate)
			}
			errors := dateTimeEmitter{}.EmitValidationErrorsCheck(annotation, checkedValue, errorPath, "errs", newSplitStubCtx()).Src()
			if !strings.Contains(errors, "const dtSplit="+want+";") {
				t.Fatalf("error lane = %q, want it to locate the separator with %q", errors, want)
			}
			// The error lane must not spell out its own search.
			if want != "v.indexOf("+strconv.Quote(splitChar)+")" &&
				strings.Contains(errors, "v.indexOf("+strconv.Quote(splitChar)+")") {
				t.Fatalf("error lane = %q, still carries the case-sensitive indexOf", errors)
			}
		})
	}
}

// The bound key splits too: a case-sensitive search there would reject a lowercase separator.
func TestDateTime_BoundKeyUsesTheSameSeparatorSearch(t *testing.T) {
	for _, splitChar := range []string{"T", "t", " ", "_"} {
		t.Run(splitChar, func(t *testing.T) {
			params := map[string]any{"splitChar": splitChar, "min": "1963-06-19" + splitChar + "08:30:06"}
			annotation := dateTimeAnnotation(params)
			want := splitSearch(newSplitStubCtx(), checkedValue, splitChar).Src()

			ctx := newSplitStubCtx()
			validate, inValidate := dateTimeEmitter{}.EmitValidateCheck(annotation, checkedValue, ctx).Src(), "const dtp = "+splitSearch(ctx, codenode.Argument("s"), splitChar).Src()+";"
			if !strings.Contains(validate, "okDateTime0(v) && (dtKey0(v) >= ") || !strings.Contains(ctx.items["okDateTime0"], inValidate) || !strings.Contains(ctx.items["dtKey0"], inValidate) {
				t.Fatalf("validate lane = %q with %v, want the structural check AND the bound key to split with %q", validate, ctx.items, inValidate)
			}
			errors := dateTimeEmitter{}.EmitValidationErrorsCheck(annotation, checkedValue, errorPath, "errs", newSplitStubCtx()).Src()
			if strings.Count(errors, want) != 1 || !strings.Contains(errors, "v.substring(0,dtSplit),'ISO')") {
				t.Fatalf("error lane = %q, want one split with %q, read by the bound key too", errors, want)
			}
		})
	}
}

// The build-time twin: a bound literal parsed in Go must split where the emitted JS does.
func TestSplitIndex_MatchesSplitSearch(t *testing.T) {
	cases := []struct {
		value     string
		splitChar string
		index     int
		width     int
	}{
		{"1963-06-19T08:30:06", "T", 10, 1},
		{"1963-06-19t08:30:06", "T", 10, 1},
		{"1963-06-19T08:30:06", "t", 10, 1},
		{"1963-06-19t08:30:06", "t", 10, 1},
		{"29-02-2024 23:59", " ", 10, 1},
		{"29-02-2024T23:59", " ", -1, 0},
		{"1963-06-19", "T", -1, 0},
	}
	for _, tc := range cases {
		t.Run(tc.value+"|"+tc.splitChar, func(t *testing.T) {
			index, width := splitIndex(tc.value, tc.splitChar)
			if index != tc.index || width != tc.width {
				t.Fatalf("splitIndex(%q, %q) = (%d, %d), want (%d, %d)", tc.value, tc.splitChar, index, width, tc.index, tc.width)
			}
		})
	}
}

// A bound literal written with a lowercase separator is baked, not rejected.
func TestDateTimeEpochMs_AcceptsALowercaseSeparator(t *testing.T) {
	upper, ok := dateTimeEpochMs("1963-06-19T08:30:06", "T")
	if !ok {
		t.Fatalf("dateTimeEpochMs rejected the upper-case spelling")
	}
	lower, ok := dateTimeEpochMs("1963-06-19t08:30:06", "T")
	if !ok {
		t.Fatalf("dateTimeEpochMs rejected the lowercase spelling RFC 3339 allows")
	}
	if upper != lower {
		t.Fatalf("epoch ms = %v (lowercase) vs %v (upper-case), want the same instant", lower, upper)
	}
}

// The default splitChar is 'T', so an annotation with no splitChar param reaches the same case-insensitive search.
func TestDateTime_DefaultSplitCharSearchesBothCases(t *testing.T) {
	annotation := dateTimeAnnotation(map[string]any{})
	ctx := newSplitStubCtx()
	errors := dateTimeEmitter{}.EmitValidationErrorsCheck(annotation, checkedValue, errorPath, "errs", ctx).Src()
	if !strings.Contains(errors, "const dtSplit=v.search(re0);") || !strings.HasSuffix(ctx.items["re0"], `("[Tt]")`) {
		t.Fatalf("error lane = %q with %q, want the default separator search for [Tt]", errors, ctx.items["re0"])
	}
}
