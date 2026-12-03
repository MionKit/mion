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
