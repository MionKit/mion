package string

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/purefnids"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/formats"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// untestedParams name no rule: they say how a value is made, or allowedValues, which decides it alone.
var untestedParams = map[string]bool{"allowedValues": true, "generator": true, "mockSamples": true, "transform": true}

// A new string option is a rule or listed above, so no generated value skips it unseen.
func TestRuleKeys_EveryStringParam(t *testing.T) {
	known := schemadoc.FormatParamsByName["stringFormat"]
	rules := map[string]bool{}
	for _, key := range ruleKeys {
		rules[key.name] = true
		param, listed := known[key.name]
		if !listed || (key.fields == nil) != (param.Type != schemadoc.OptionsParam) {
			t.Errorf("%s: no option of a string format, or another type", key.name)
		}
		for _, field := range key.fields {
			if _, listed := param.Params[field]; !listed {
				t.Errorf("%s has no option %s", key.name, field)
			}
		}
	}
	for name := range known {
		if rules[name] == untestedParams[name] {
			t.Errorf("%s: want it in ruleKeys or in untestedParams", name)
		}
	}
}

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
