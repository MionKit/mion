package datetime

import (
	"encoding/json"
	"os"
	"testing"
)

// clock_texts.json is shared with packages/run-types/test/features/clockTexts.test.ts, which reads each text as a value.
// Here each one is a limit; null is a build error.
func TestClockTexts_LimitsReadAsTheSharedTable(t *testing.T) {
	data, err := os.ReadFile("testdata/clock_texts.json")
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Kind, Layout, Text string
		Limit              *float64
	}
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Fatal("the shared table is empty")
	}
	for _, row := range rows {
		kind, layout := timeKind, boundLayout{time: row.Layout}
		if row.Kind == "dateTime" {
			kind, layout = dateTimeKind, boundLayout{date: "ISO", time: row.Layout, split: "T"}
		}
		problems := validateBound(row.Text, "FormatX", "min", kind, layout)
		if row.Limit == nil {
			if len(problems) == 0 {
				t.Errorf("%s %s %q: builds, want an error", row.Kind, row.Layout, row.Text)
			}
			continue
		}
		got, ok := comparableLiteral(row.Text, kind, layout)
		if len(problems) != 0 || !ok || got != *row.Limit {
			t.Errorf("%s %s %q: got %v (ok %v, %v), want %v", row.Kind, row.Layout, row.Text, got, ok, problems, *row.Limit)
		}
	}
}
