package string

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
)

// TestGeneratorShapes_EveryName: a built-in with no shapes here would be asked for as a registered one, and throw.
func TestGeneratorShapes_EveryName(t *testing.T) {
	if len(generatorShapes) != len(formats.MockGenerators) {
		t.Errorf("%d shapes for %d generators", len(generatorShapes), len(formats.MockGenerators))
	}
	for _, generator := range formats.MockGenerators {
		if got, want := purefnids.NameOf(generatorShapes[generator.Name]), generator.Name+"Shapes"; got != want {
			t.Errorf("%s reads %q, want %q", generator.Name, got, want)
		}
	}
}
