package visitorcontract

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	root, err := findModuleRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// Each fixture breaks exactly one rule (or none): the check must report that rule and nothing else.
func TestFindings_EachFixtureBreaksOneRule(t *testing.T) {
	exempt := Options{FrontDoorExempt: map[string]string{"walkVisitor": "fixture: recursion is the point"}}
	cases := []struct {
		fixture string
		options Options
		rules   []string
	}{
		{fixture: "clean"},
		{fixture: "otherenums"},
		{fixture: "reach"},
		{fixture: "frontdoorexempt", options: exempt},
		{fixture: "unlabelledswitch", rules: []string{"unlabelled-switch"}},
		{fixture: "unlabelledvisitor", rules: []string{"unlabelled-visitor"}},
		{fixture: "labelnamevisitor", rules: []string{"label-name"}},
		{fixture: "labelnameeverykind", rules: []string{"label-name"}},
		{fixture: "missingkinds", rules: []string{"missing-kinds"}},
		{fixture: "defaultcase", rules: []string{"default"}},
		{fixture: "twoswitches", rules: []string{"two-switches"}},
		{fixture: "norowtest", rules: []string{"no-row-test"}},
		{fixture: "rowtestnoloop", rules: []string{"row-test-no-loop"}},
		{fixture: "rowtestnoreach", rules: []string{"row-test-no-reach"}},
		{fixture: "unnamedrowtest", rules: []string{"unnamed-row-test"}},
		{fixture: "subsetcomplete", rules: []string{"subset-complete"}},
		{fixture: "subsetnoswitch", rules: []string{"subset-no-switch"}},
		{fixture: "unknownlabel", rules: []string{"unknown-label"}},
		{fixture: "duplicatelabel", rules: []string{"duplicate-label"}},
		{fixture: "labelargs", rules: []string{"label-args"}},
		{fixture: "frontdoor", rules: []string{"front-door"}},
		{fixture: "staleexemption", options: exempt, rules: []string{"stale-exemption"}},
	}
	root := moduleRoot(t)
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			findings, err := Findings(filepath.Join("testdata", tc.fixture), root, tc.options)
			if err != nil {
				t.Fatal(err)
			}
			var rules []string
			for _, finding := range findings {
				rules = append(rules, finding.Rule)
			}
			if !slices.Equal(rules, tc.rules) {
				t.Errorf("want %v, got:", tc.rules)
				for _, finding := range findings {
					t.Errorf("  [%s] %s", finding.Rule, finding)
				}
			}
		})
	}
}
