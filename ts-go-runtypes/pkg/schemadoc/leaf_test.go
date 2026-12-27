package schemadoc

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// TestLeafFormat_GeneratorKeepsTheGenericSpelling: public `generator` prints via TF.String; a non-public key demotes.
func TestLeafFormat_GeneratorKeepsTheGenericSpelling(t *testing.T) {
	withGenerator, _, ok := LeafFormat(&reflection.FormatAnnotation{Name: "stringFormat", Params: map[string]any{"generator": "lastName"}})
	if !ok || withGenerator.Exact {
		t.Fatalf("a generator must keep the generic spelling, got %+v ok=%v", withGenerator, ok)
	}
	internal, _, _ := LeafFormat(&reflection.FormatAnnotation{Name: "stringFormat", Params: map[string]any{"isRegex": true}})
	if !internal.Exact {
		t.Fatal("control: a preset-internal key demotes to the exact spelling")
	}
}

func TestFormatTypeName(t *testing.T) {
	for want, annotation := range map[string]*reflection.FormatAnnotation{
		"TF.String":         {Name: "stringFormat"},
		"TF.StringDate":     {Name: "date"},
		"TF.UUIDv7":         {Name: "uuid", Params: map[string]any{"version": "7"}},
		"TFT.PlainDate":     {Name: "temporalPlainDate"},
		"TF.FormattedArray": {Name: "formattedArray"},
		"myFormat":          {Name: "myFormat"},
	} {
		if got := FormatTypeName(annotation); got != want {
			t.Errorf("%s: want %s, got %s", annotation.Name, want, got)
		}
	}
	for name, family := range FormatFamilies {
		if family.TypeAlias == "" {
			t.Errorf("%s has no type name for a message", name)
		}
	}
}
