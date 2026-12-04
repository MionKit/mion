package typefunctions

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
)

// TestStaticSignature_EveryFamilyHasARow: every family tag a build emits has a static row, typed or refused with a
// registered error code, and every row names an emitted family.
func TestStaticSignature_EveryFamilyHasARow(t *testing.T) {
	emitted := map[string]bool{}
	for _, spec := range Families {
		emitted[spec.Settings.Tag] = true
	}
	for _, variant := range operations.AllFnVariants() {
		if variant.Op.FamilyTag != "" {
			continue
		}
		tag, ok := constants.JsonCompositeTag(variant.Op.Name, variant.Strategy)
		if !ok {
			t.Fatalf("composite %s|%s has no tag", variant.Op.Name, variant.Strategy)
		}
		emitted[tag] = true
	}
	for tag := range emitted {
		sig, ok := staticSignatureFor(tag)
		if !ok {
			t.Errorf("family %q has no static row", tag)
			continue
		}
		if sig.result == "" {
			t.Errorf("family %q has no static result type", tag)
		}
		if sig.refused != "" {
			definition, ok := diagnostics.Definitions[sig.refused]
			if !ok || definition.Level != diagnostics.LevelError {
				t.Errorf("family %q is refused with %q, not a registered error code", tag, sig.refused)
			}
		}
	}
	for tag := range staticSignatures {
		if !emitted[tag] {
			t.Errorf("static row %q names no emitted family", tag)
		}
	}
}

// staticRefusalCodes are the codes of the static build's refusal tables, types and features.
var staticRefusalCodes = []string{
	diagnostics.CodeStaticDataUntyped, diagnostics.CodeStaticDataTupleLayout, diagnostics.CodeStaticDataUnionOverlap,
	diagnostics.CodeStaticDataClassInstance, diagnostics.CodeStaticDataNoWire, diagnostics.CodeStaticMarkerTypeNotPrintable,
	diagnostics.CodeStaticJsonPrepareStrategy, diagnostics.CodeStaticJsonRestoreStrategy,
	diagnostics.CodeStaticJsonPrepareClassSerializer, diagnostics.CodeStaticUnknownKeysStrict,
	diagnostics.CodeStaticMarkerCircularGuard, diagnostics.CodeStaticPurefnUntyped, diagnostics.CodeStaticOverrideUnsupported,
	diagnostics.CodeStaticMarkerWrapperSlot, diagnostics.CodeStaticMarkerReflection, diagnostics.CodeStaticMarkerEntryMissing,
}

// TestStaticRefusals_EveryReasonHasACode: every reason the wire printer gives for "no wire", and every code of the
// refusal tables, is a registered error; static-data-untyped is the one a user may downgrade to its untyped code.
func TestStaticRefusals_EveryReasonHasACode(t *testing.T) {
	isError := func(code string) bool {
		definition, ok := diagnostics.Definitions[code]
		want := diagnostics.LevelError
		if code == diagnostics.CodeStaticDataUntyped {
			want = diagnostics.LevelRuntimeError
		}
		return ok && definition.Level == want
	}
	for reason := NoWireNotData; reason < noWireReasonEnd; reason++ {
		if code := reason.Code(); !isError(code) {
			t.Errorf("no wire reason %d maps to %q, not a registered error", reason, code)
		}
	}
	for _, code := range staticRefusalCodes {
		if !isError(code) {
			t.Errorf("%q is not a registered error", code)
		}
	}
}
