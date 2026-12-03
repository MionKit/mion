package constants

import (
	"strings"
	"testing"
)

func TestOptionSubsetsTakeOneValuePerGroup(t *testing.T) {
	for _, table := range [][]ValidateOption{ValidateOptions} {
		groupOf := map[string]string{}
		for _, opt := range table {
			groupOf[opt.Name] = opt.Group
		}
		for _, subset := range OptionSubsets(table) {
			seen := map[string]bool{}
			for _, name := range subset {
				group := groupOf[name]
				if group != "" && seen[group] {
					t.Errorf("subset %v sets option group %q twice", subset, group)
				}
				seen[group] = true
			}
		}
	}
}

func TestOptionSubsetsDropOnlyImpossibleCombinations(t *testing.T) {
	// T and M are the two non-default numberMode values, so plain, T and M are the only 3 subsets.
	if got := len(OptionSubsets(ValidateOptions)); got != 3 {
		t.Errorf("ValidateOptions subsets = %d, want 3", got)
	}
	for _, subset := range OptionSubsets(ValidateOptions) {
		if suffix := ValidateVariantSuffix(subset); strings.Contains(suffix, "T") && strings.Contains(suffix, "M") {
			t.Errorf("subset %v yields impossible numberMode variant %q", subset, suffix)
		}
	}
}

func TestEmitModeSlots(t *testing.T) {
	cases := []struct {
		mode                                EmitMode
		valid, code, factory, typed, static bool
	}{
		{"", false, true, false, false, false},
		{EmitCode, true, true, false, false, false},
		{EmitFunctions, true, false, true, false, false},
		{EmitBoth, true, true, true, false, false},
		{EmitTS, true, true, true, true, false},
		{EmitStatic, true, false, false, true, true},
		{"typed", false, false, false, false, false},
	}
	for _, c := range cases {
		if c.mode.Valid() != c.valid || c.mode.EmitsCode() != c.code || c.mode.EmitsFactory() != c.factory || c.mode.EmitsTypes() != c.typed ||
			c.mode.EmitsStatic() != c.static {
			t.Errorf("%q: valid=%v code=%v factory=%v typed=%v static=%v", c.mode, c.mode.Valid(), c.mode.EmitsCode(), c.mode.EmitsFactory(),
				c.mode.EmitsTypes(), c.mode.EmitsStatic())
		}
	}
}
