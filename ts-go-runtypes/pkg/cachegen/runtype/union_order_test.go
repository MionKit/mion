package runtype

import (
	"math/rand"
	"slices"
	"strings"
	"testing"
)

func TestCompareIDTexts_Rows(t *testing.T) {
	ordered := []string{
		"", "05", "5", "9", "10", `13:"V9"`, `13:"v09"`, `13:"v9"`, `13:"v10"`, `13:"é"`, "13:-1", "13:-2",
		"13:1", "13:1.5", "13:1.25", "13:1e+21", "13:1e+22", "13:2", "13:10",
		"13:99999999999999999999", "13:100000000000000000000",
		`30{32:"a":5}`, `30{32:"b":5}`, `30{?32:"a":5}`, "2001",
	}
	got := slices.Clone(ordered)
	slices.Reverse(got)
	slices.SortFunc(got, compareIDTexts)
	if !slices.Equal(got, ordered) {
		t.Errorf("got %q\nwant %q", got, ordered)
	}
}

// Members must never tie or cycle, or two builds could number them apart.
func TestCompareIDTexts_TotalOrder(t *testing.T) {
	source := rand.New(rand.NewSource(1))
	const alphabet = `0012359:-.?"a{é`
	letters := []rune(alphabet)
	draw := func() string {
		var text strings.Builder
		for range source.Intn(7) {
			text.WriteRune(letters[source.Intn(len(letters))])
		}
		return text.String()
	}
	for range 200_000 {
		one, two, three := draw(), draw(), draw()
		if (compareIDTexts(one, two) == 0) != (one == two) {
			t.Fatalf("%q and %q tie", one, two)
		}
		if compareIDTexts(one, two) != -compareIDTexts(two, one) {
			t.Fatalf("%q and %q: the answer depends on the side", one, two)
		}
		sorted := []string{one, two, three}
		slices.SortFunc(sorted, compareIDTexts)
		if compareIDTexts(sorted[0], sorted[2]) > 0 {
			t.Fatalf("%q sort in a circle", sorted)
		}
	}
}
