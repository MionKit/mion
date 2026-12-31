package formats

import (
	"maps"
	"slices"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// A param in only one of the two lists is either refused by the build or missing its error keys.
func TestFormatParams_MatchTheSamples(t *testing.T) {
	if want, got := SampledFormatNames(), slices.Sorted(maps.Keys(schemadoc.FormatParamsByName)); !slices.Equal(got, want) {
		t.Fatalf("formats with a list of options %v, with samples %v", got, want)
	}
	for name, known := range schemadoc.FormatParamsByName {
		sampled := map[string]bool{}
		for param := range excludedParams[name] {
			sampled[param] = true
		}
		for _, sample := range errorKeySamples[name] {
			for param := range sample {
				sampled[param] = true
			}
		}
		for param := range sampled {
			if _, ok := known[param]; !ok {
				t.Errorf("%s: `%s` is sampled but not in FormatParamsByName", name, param)
			}
		}
		for _, param := range known.PublicNames() {
			if !sampled[param] {
				t.Errorf("%s: `%s` is in FormatParamsByName but neither sampled nor excluded", name, param)
			}
		}
	}
}

// The converter spells a collection or object format by its own table of params.
func TestFormatParams_ConverterSpellsEachCollectionParam(t *testing.T) {
	nodes := map[string]reflection.RunType{
		"formattedArray":  {Kind: reflection.KindArray},
		"formattedSet":    {Kind: reflection.KindClass, SubKind: reflection.SubKindSet},
		"formattedMap":    {Kind: reflection.KindClass, SubKind: reflection.SubKindMap},
		"formattedObject": {Kind: reflection.KindObjectLiteral},
	}
	for name, node := range nodes {
		for _, sample := range errorKeySamples[name] {
			node.FormatAnnotation = &reflection.FormatAnnotation{Name: name, Params: sample}
			if !schemadoc.StructuralParamsPubliclySpellable(&node) {
				t.Errorf("%s: %v is not spellable", name, sample)
			}
		}
	}
}
