package visitorcontract

import (
	"path/filepath"
	"slices"
	"testing"
)

// Each fixture breaks exactly one rule (or none): the check must report that rule and nothing else.
func TestFindings_EachFixtureBreaksOneRule(t *testing.T) {
	exempt := map[string]string{"walkVisitor": "fixture: recursion is the point"}
	cases := []struct {
		fixture string
		exempt  map[string]string
		rules   []string
	}{
		{fixture: "clean"},
		{fixture: "otherenums"},
		{fixture: "reach"},
		{fixture: "frontdoorexempt", exempt: exempt},
		{fixture: "unlabelledswitch", rules: []string{"unlabelled-switch"}},
		{fixture: "unlabelledvisitor", rules: []string{"unlabelled-visitor"}},
		{fixture: "labelnamevisitor", rules: []string{"label-name"}},
		{fixture: "labelnameeverykind", rules: []string{"label-name"}},
		{fixture: "missingkinds", rules: []string{"missing-kinds"}},
		{fixture: "missingmembers", rules: []string{"missing-kinds", "missing-kinds"}},
		{fixture: "defaultcase", rules: []string{"default"}},
		{fixture: "twoswitches", rules: []string{"two-switches"}},
		{fixture: "norowtest", rules: []string{"no-row-test", "no-row-test"}},
		{fixture: "rowtestnoloop", rules: []string{"row-test-no-loop", "row-test-no-loop", "row-test-no-loop"}},
		{fixture: "rowtestnoreach", rules: []string{"row-test-no-reach"}},
		{fixture: "unnamedrowtest", rules: []string{"unnamed-row-test"}},
		{fixture: "subsetcomplete", rules: []string{"subset-complete"}},
		{fixture: "subsetnoswitch", rules: []string{"subset-no-switch"}},
		{fixture: "unknownlabel", rules: []string{"unknown-label"}},
		{fixture: "duplicatelabel", rules: []string{"duplicate-label"}},
		{fixture: "labelargs", rules: []string{"label-args", "label-args", "label-args"}},
		{fixture: "frontdoor", rules: []string{"front-door"}},
		{fixture: "staleexemption", exempt: exempt, rules: []string{"stale-exemption"}},
	}
	_, root := locate(t)
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			found, err := findings(filepath.Join("testdata", tc.fixture), root, tc.exempt)
			if err != nil {
				t.Fatal(err)
			}
			var rules []string
			for _, broken := range found {
				rules = append(rules, broken.rule)
			}
			if !slices.Equal(rules, tc.rules) {
				t.Errorf("want %v, got:", tc.rules)
				for _, broken := range found {
					t.Errorf("  [%s] %s", broken.rule, broken)
				}
			}
		})
	}
}
