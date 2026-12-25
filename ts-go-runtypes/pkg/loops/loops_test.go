package loops

import (
	"reflect"
	"slices"
	"testing"
)

func TestFind_AGroupComesAfterEveryGroupItPointsAt(t *testing.T) {
	// 0 ⇄ 1 → 2, 2 → 2, 3 → 0
	found := Find([][]int{{1}, {0, 2}, {2}, {0}})
	for _, group := range found {
		slices.Sort(group)
	}
	if want := [][]int{{2}, {0, 1}, {3}}; !reflect.DeepEqual(found, want) {
		t.Fatalf("found %v, want %v", found, want)
	}
}
