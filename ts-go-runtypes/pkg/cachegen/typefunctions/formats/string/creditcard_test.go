package string

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats/formatstest"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

var (
	checkedValue = codenode.Argument("v")
	errorPath    = codenode.Argument("pth")
)

func cardAnnotation(params map[string]any) *reflection.FormatAnnotation {
	return &reflection.FormatAnnotation{Name: "creditCard", Params: params}
}

// A format naming no network must not pull in matchesCardNetwork, which ships the whole per-network prefix table.
func TestCreditCard_NoNetworksSkipsTheNetworkTable(t *testing.T) {
	ctx := formatstest.NewContext()
	got := creditCardEmitter{}.EmitValidateCheck(cardAnnotation(map[string]any{}), checkedValue, ctx).Src()

	// isCreditCard returns the failure MODE, so "valid" is the empty string.
	if got != "isCreditCard(v,{})===''" {
		t.Fatalf("check = %q, want the base check alone", got)
	}
	if len(ctx.PureFns) != 1 || ctx.PureFns[0] != purefnids.IsCreditCard {
		t.Fatalf("pure fns = %v, want exactly [%s]", ctx.PureFns, purefnids.IsCreditCard)
	}
}

func TestCreditCard_NetworksAddTheNetworkCheck(t *testing.T) {
	ctx := formatstest.NewContext()
	params := map[string]any{"networks": []any{"visa", "mastercard"}}
	got := creditCardEmitter{}.EmitValidateCheck(cardAnnotation(params), checkedValue, ctx).Src()

	for _, want := range []string{"isCreditCard(v,", "matchesCardNetwork(v,", `"visa"`, `"mastercard"`, "&&"} {
		if !strings.Contains(got, want) {
			t.Errorf("check missing %q; got %q", want, got)
		}
	}
	if len(ctx.PureFns) != 2 {
		t.Fatalf("pure fns = %v, want both the base and the network fn", ctx.PureFns)
	}
}

// mockSamples are for the mock generator, so they must not be folded into every emitted call site.
func TestCreditCard_ParamsLiteralDropsMockSamples(t *testing.T) {
	ctx := formatstest.NewContext()
	params := map[string]any{"separators": " -", "mockSamples": []any{"4111111111111111"}}
	got := creditCardEmitter{}.EmitValidateCheck(cardAnnotation(params), checkedValue, ctx).Src()

	if strings.Contains(got, "mockSamples") || strings.Contains(got, "4111111111111111") {
		t.Errorf("emitted check must not carry mockSamples; got %q", got)
	}
	if !strings.Contains(got, `"separators":" -"`) {
		t.Errorf("emitted check must carry separators; got %q", got)
	}
}

// The error says which check failed; a network miss names the networks the field takes.
func TestCreditCard_ErrorsLaneReportsTheFailureMode(t *testing.T) {
	ctx := formatstest.NewContext()
	got := creditCardEmitter{}.EmitValidationErrorsCheck(
		cardAnnotation(map[string]any{"networks": []any{"amex"}}), checkedValue, errorPath, formatstest.ErrorsList, ctx).Src()
	for _, want := range []string{`'creditCard'`, `["amex"]`, `errorType:"network"`, "else if(!matchesCardNetwork"} {
		if !strings.Contains(got, want) {
			t.Errorf("errors lane missing %q; got %q", want, got)
		}
	}

	// The mode is computed ONCE, then used as both `val` and `errorType`.
	anyCtx := formatstest.NewContext()
	anyGot := creditCardEmitter{}.EmitValidationErrorsCheck(cardAnnotation(map[string]any{}), checkedValue, errorPath, formatstest.ErrorsList, anyCtx).Src()
	for _, want := range []string{"const ccMode0=isCreditCard(", "val:ccMode0", "errorType:ccMode0"} {
		if !strings.Contains(anyGot, want) {
			t.Errorf("errors lane missing %q; got %q", want, anyGot)
		}
	}
	// No networks declared → no network branch and no network pure fn.
	if strings.Contains(anyGot, "matchesCardNetwork") {
		t.Errorf("a format naming no network must not reach the network table; got %q", anyGot)
	}
}

// strip is the nested `transform: {stripSeparators: …}` block the tests spell.
func strip(on bool) map[string]any { return map[string]any{"stripSeparators": on} }

// `separators` only accepts a grouped number; rewriting it needs `transform: {stripSeparators: true}`.
func TestCreditCard_TransformIsOptIn(t *testing.T) {
	emitter := creditCardEmitter{}
	for _, params := range []map[string]any{
		{},
		{"separators": " -"},
		{"transform": strip(false), "separators": " -"},
		{"transform": strip(true)},
		{"transform": strip(true), "separators": ""},
		// `stripSeparators` outside `transform` is not read.
		{"stripSeparators": true, "separators": " -"},
	} {
		if got := emitter.EmitFormatTransform(cardAnnotation(params), checkedValue, formatstest.NewContext()); got != nil {
			t.Errorf("params %v should emit no transform; got %q", params, got.Src())
		}
	}

	got := emitter.EmitFormatTransform(cardAnnotation(map[string]any{"transform": strip(true), "separators": " -"}), checkedValue, formatstest.NewContext()).Src()
	// The dash is escaped so it cannot act as a range inside the class.
	if got != `v.replace(/[ \-]/g,'')` {
		t.Errorf("transform = %q, want a class over the declared separators", got)
	}
	// Same declaration spelled the other way round must emit the same regex.
	other := emitter.EmitFormatTransform(cardAnnotation(map[string]any{"transform": strip(true), "separators": "- "}), checkedValue, formatstest.NewContext()).Src()
	if other != got {
		t.Errorf("separator order must not change the emitted regex: %q vs %q", got, other)
	}
	// The strip runs first, the shared string rewrites compose after it.
	combined := emitter.EmitFormatTransform(cardAnnotation(map[string]any{
		"transform": map[string]any{"trim": true, "stripSeparators": true}, "separators": " -"}), checkedValue, formatstest.NewContext()).Src()
	if combined != `v.replace(/[ \-]/g,'').trim()` {
		t.Errorf("strip + trim = %q", combined)
	}
	trimOnly := emitter.EmitFormatTransform(cardAnnotation(map[string]any{"transform": map[string]any{"trim": true}}), checkedValue, formatstest.NewContext()).Src()
	if trimOnly != "v.trim()" {
		t.Errorf("trim alone = %q", trimOnly)
	}
}

func TestCreditCard_ValidateParams(t *testing.T) {
	cases := []struct {
		name    string
		params  map[string]any
		wantErr bool
	}{
		{"no params", map[string]any{}, false},
		{"known networks", map[string]any{"networks": []any{"visa", "amex"}}, false},
		{"unknown network", map[string]any{"networks": []any{"visa", "switch"}}, true},
		{"empty networks", map[string]any{"networks": []any{}}, true},
		{"networks not a list", map[string]any{"networks": "visa"}, true},
		{"separators", map[string]any{"separators": " -"}, false},
		// '' is the digits-only opt-out from the ' -' default, not a mistake.
		{"empty separators opts out", map[string]any{"separators": ""}, false},
		{"separators not a string", map[string]any{"separators": 7}, true},
		{"digit separator", map[string]any{"separators": "-0"}, true},
		{"stripSeparators", map[string]any{"transform": strip(true), "separators": " -"}, false},
		{"stripSeparators off", map[string]any{"transform": strip(false)}, false},
		{"stripSeparators not a boolean", map[string]any{"transform": map[string]any{"stripSeparators": "yes"}}, true},
		{"transform not an object", map[string]any{"transform": true}, true},
		{"unknown transform key", map[string]any{"transform": map[string]any{"stripSeparator": true}}, true},
		{"shared rewrite inside transform", map[string]any{"transform": map[string]any{"trim": true, "stripSeparators": true}}, false},
		// Asking to strip when nothing is accepted can never do anything.
		{"stripSeparators with nothing to strip", map[string]any{"transform": strip(true), "separators": ""}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			messages := creditCardEmitter{}.ValidateParams(cardAnnotation(tc.params))
			if tc.wantErr && len(messages) == 0 {
				t.Errorf("params %v should be rejected", tc.params)
			}
			if !tc.wantErr && len(messages) != 0 {
				t.Errorf("params %v should be accepted; got %v", tc.params, messages)
			}
		})
	}
}
