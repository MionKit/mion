package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// TestBaseKindGuard_ClassSubKinds — the errors lane gates a format's check on
// the base kind so a wrong-kind value reports only the base error. Every class
// used to take the Date guard, which silently hid the Map / Set size checks
// (`v instanceof Date` is never true for a Map).
func TestBaseKindGuard_ClassSubKinds(t *testing.T) {
	cases := []struct {
		name    string
		subKind reflection.ReflectionSubKind
		want    string
	}{
		{"map", reflection.SubKindMap, "v instanceof Map"},
		{"set", reflection.SubKindSet, "v instanceof Set"},
		{"date", reflection.SubKindDate, "v instanceof Date && !isNaN(v.getTime())"},
	}
	for _, tc := range cases {
		rt := &reflection.RunType{Kind: reflection.KindClass, SubKind: tc.subKind}
		if got := baseKindGuard(rt, "v", ""); got != tc.want {
			t.Errorf("%s: guard = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestValidationErrors_StructuralProbesMarkAndTruncate pins that contains,
// patternProperties, and propertyNames probe child validationErrors by marking
// and truncating er.length rather than passing an untyped scratch [] into an
// IIFE (which scriptc copies when converting to RTValidationError[]).
func TestValidationErrors_StructuralProbesMarkAndTruncate(t *testing.T) {
	numNode := &reflection.RunType{ID: "num", Kind: reflection.KindNumber}
	strNode := &reflection.RunType{ID: "str", Kind: reflection.KindString}
	unknownNode := &reflection.RunType{ID: "unk", Kind: reflection.KindUnknown}

	cases := []struct {
		name string
		root *reflection.RunType
	}{
		{
			name: "contains",
			root: &reflection.RunType{
				ID:    "arr",
				Kind:  reflection.KindArray,
				Child: unknownNode,
				SchemaChecks: reflection.SchemaChecks{
					Contains: []*reflection.ContainsCheck{{Child: numNode, Min: 1, Max: -1}},
				},
			},
		},
		{
			name: "patternProperties",
			root: &reflection.RunType{
				ID:   "obj",
				Kind: reflection.KindObject,
				SchemaChecks: reflection.SchemaChecks{
					PatternProps: []*reflection.PatternPropCheck{{Source: "^a", Key: strNode, Value: numNode}},
				},
			},
		},
		{
			name: "propertyNames",
			root: &reflection.RunType{
				ID:   "obj2",
				Kind: reflection.KindObject,
				SchemaChecks: reflection.SchemaChecks{
					PropNames: []*reflection.RunType{strNode},
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			walker := NewWalker(tc.root, "verr_"+tc.root.ID, ValidationErrorsEmitter{})
			code, _, isUnsupported := walker.Compile()
			if isUnsupported {
				t.Fatalf("%s: unexpected unsupported", tc.name)
			}
			if strings.Contains(code, "((er,pth)=>") {
				t.Errorf("%s: emitted scratch IIFE closure in %s", tc.name, code)
			}
			if !strings.Contains(code, "const em0 = er.length;") || !strings.Contains(code, "er.length = em0") {
				t.Errorf("%s: expected er.length mark/truncate in %s", tc.name, code)
			}
		})
	}
}
