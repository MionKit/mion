package typefunctions

import (
	"strings"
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
	diagnostics.CodeStaticDataClassInstance, diagnostics.CodeStaticMarkerTypeNotPrintable, diagnostics.CodeStaticJsonUnsupported,
	diagnostics.CodeStaticUnknownKeysStrict, diagnostics.CodeStaticMarkerCircularGuard, diagnostics.CodeStaticPurefnUntyped,
	diagnostics.CodeStaticOverrideUnsupported, diagnostics.CodeStaticMarkerWrapperSlot, diagnostics.CodeStaticMarkerReflection,
	diagnostics.CodeStaticMarkerEntryMissing,
}

// TestStaticRefusals_EveryCodeIsAnError: every code of the refusal tables is a registered error; static-data-untyped is
// the one a user may downgrade to its untyped code.
func TestStaticRefusals_EveryCodeIsAnError(t *testing.T) {
	for _, code := range staticRefusalCodes {
		definition, ok := diagnostics.Definitions[code]
		want := diagnostics.LevelError
		if code == diagnostics.CodeStaticDataUntyped {
			want = diagnostics.LevelRuntimeError
		}
		if !ok || definition.Level != want {
			t.Errorf("%q is not a registered error", code)
		}
	}
}

// TestStaticSignature_JsonFamiliesRefused: a static build refuses every JSON encode / decode family, and only those,
// with static-json-unsupported. The schema document (jsc) is no encode / decode.
func TestStaticSignature_JsonFamiliesRefused(t *testing.T) {
	json := map[string]bool{}
	for _, spec := range Families {
		if key := strings.ToLower(spec.Key); (strings.Contains(key, "json") || strings.Contains(key, "serializer")) && spec.Settings.Tag != "jsc" {
			json[spec.Settings.Tag] = true
		}
	}
	for _, op := range []string{"jsonEncoder", "jsonDecoder"} {
		for _, strategy := range []string{"clone", "mutate", "compact"} {
			tag, _ := constants.JsonCompositeTag(op, strategy)
			json[tag] = true
		}
	}
	for tag := range json {
		if _, ok := staticSignatures[tag]; !ok {
			t.Errorf("JSON family %q has no static signature", tag)
		}
	}
	for tag, sig := range staticSignatures {
		if refused := sig.refused == diagnostics.CodeStaticJsonUnsupported; refused != json[tag] {
			t.Errorf("family %q: refused with static-json-unsupported = %v, want %v", tag, refused, json[tag])
		}
	}
}
