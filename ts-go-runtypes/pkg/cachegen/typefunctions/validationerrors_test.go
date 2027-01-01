package typefunctions

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// A format's check is gated on its own base kind: under a Date guard the Map / Set size checks would never run.
func TestBaseKindGuard_ClassSubKinds(t *testing.T) {
	cases := []struct {
		name    string
		subKind reflection.ReflectionSubKind
		want    string
	}{
		{"user class", reflection.SubKindNone, "(typeof v==='object'&&v!==null)"},
		{"map", reflection.SubKindMap, "v instanceof Map"},
		{"set", reflection.SubKindSet, "v instanceof Set"},
		{"date", reflection.SubKindDate, "v instanceof Date&&!isNaN(v.getTime())"},
	}
	for _, tc := range cases {
		rt := &reflection.RunType{Kind: reflection.KindClass, SubKind: tc.subKind}
		if got := baseKindGuard(rt, codenode.Argument("v"), codenode.Argument("v"), "").Src(); got != tc.want {
			t.Errorf("%s: guard = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// The nameless first error is how newRunTypeErr knows the list is dropped.
func TestValidationErrors_StructuralProbesDropTheirErrors(t *testing.T) {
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
			compiled := compileText(walker)
			if compiled.unsupported {
				t.Fatalf("%s: unexpected unsupported", tc.name)
			}
			if want := "{const er=[{path:[],expected:''}];for("; !strings.Contains(compiled.inner.js, want) {
				t.Errorf("%s: want %q in %s", tc.name, want, compiled.inner.js)
			}
		})
	}
}
