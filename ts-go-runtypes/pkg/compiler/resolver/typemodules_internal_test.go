package resolver

import (
	"strconv"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// Modules that all name each other have billions of paths between them: each one is checked once, never once per path.
func TestWirePrinter_AllReachableChecksEachModuleOnce(t *testing.T) {
	const count = 14
	resolve := func(id string) *reflection.RunType { return &reflection.RunType{ID: id} }
	printer := newWirePrinter(resolve, func(node *reflection.RunType) (string, []string, error) {
		var others []string
		for index := range count {
			if id := strconv.Itoa(index); id != node.ID {
				others = append(others, id)
			}
		}
		return "", others, nil
	})
	checked := map[string]int{}
	if !printer.allReachable("0", func(typeID string, _ wireResult) bool {
		checked[typeID]++
		return checked[typeID] == 1
	}) {
		t.Errorf("a module was checked twice: %v", checked)
	}
	if len(checked) != count {
		t.Errorf("want all %d modules checked, got %v", count, checked)
	}
	if printer.allReachable("0", func(typeID string, _ wireResult) bool { return typeID != "9" }) {
		t.Error("one refused module must refuse the whole set")
	}
}
