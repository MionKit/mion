package reflection_test

import (
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures/childslots"
)

// refSlotExcluded lists the RunType / SchemaChecks fields that hold a
// *RunType or []*RunType but are deliberately NOT enumerated by EachRefSlot,
// each with the reason. Empty today: every child-bearing slot is a walk slot.
// A field added here needs a reason a reviewer can check, because every
// standalone pass built on WalkGraph will be blind to it.
var refSlotExcluded = map[string]string{}

// TestEachRefSlot_CoversEveryChildSlot is the slot-coverage gate: it fills
// every *RunType / []*RunType field reachable from a RunType (SchemaChecks and
// its check structs included) with a node named after the field, runs
// EachRefSlot, and fails when any of those nodes was not visited. Adding a
// child slot to the struct without wiring it into EachRefSlot fails here, in
// the 2ms reflection package, before any walker can silently miss it.
func TestEachRefSlot_CoversEveryChildSlot(t *testing.T) {
	root := &reflection.RunType{}
	expected := map[string]bool{}
	childslots.Fill(reflect.ValueOf(root).Elem(), "", expected, func(path string) *reflection.RunType {
		return &reflection.RunType{ID: path}
	})
	if len(expected) == 0 {
		t.Fatal("no child slots found on RunType; the reflect filler is broken")
	}

	visited := map[string]bool{}
	root.EachRefSlot(func(child *reflection.RunType) { visited[child.ID] = true })

	var missing []string
	for id := range expected {
		if !visited[id] && refSlotExcluded[id] == "" {
			missing = append(missing, id)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("child slots not enumerated by EachRefSlot (wire them in refslots.go or list them in refSlotExcluded with a reason): %s", strings.Join(missing, ", "))
	}
	for id, reason := range refSlotExcluded {
		if !expected[id] {
			t.Errorf("refSlotExcluded names %q which is not a child slot any more (stale entry: %s)", id, reason)
		}
		if visited[id] {
			t.Errorf("refSlotExcluded names %q but EachRefSlot visits it; drop the exclusion", id)
		}
	}
}

// TestWalkGraph_ReachesEverySlotThroughRefs pins the three WalkGraph
// contracts a pass relies on: every EachRefSlot slot is reached, a KindRef is
// resolved before it is visited, and a cycle terminates with each node seen
// once.
func TestWalkGraph_ReachesEverySlotThroughRefs(t *testing.T) {
	root := &reflection.RunType{ID: "root", Kind: reflection.KindObjectLiteral}
	expected := map[string]bool{}
	childslots.Fill(reflect.ValueOf(root).Elem(), "", expected, func(path string) *reflection.RunType { return &reflection.RunType{ID: path} })
	// Route every slot through a ref so the walk has to resolve it: the slot
	// holds a ref named after the field, the table holds the real node.
	refTable := map[string]*reflection.RunType{}
	root.EachRefSlot(func(child *reflection.RunType) {
		refTable[child.ID] = &reflection.RunType{ID: child.ID, Kind: reflection.KindString}
		child.Kind = reflection.KindRef
	})
	// One resolved node points back at the root: the cycle guard must stop it.
	first := ""
	for id := range refTable {
		if first == "" || id < first {
			first = id
		}
	}
	refTable[first].Child = reflection.NewRef("root")
	refTable["root"] = root

	visits := map[string]int{}
	reflection.WalkGraph(reflection.NewRef("root"), refTable, func(node *reflection.RunType) reflection.WalkAction {
		if node.Kind == reflection.KindRef {
			t.Errorf("visitor handed an unresolved ref %q", node.ID)
		}
		visits[node.ID]++
		return reflection.WalkContinue
	})
	for id := range expected {
		if visits[id] != 1 {
			t.Errorf("slot %q visited %d times, want exactly once", id, visits[id])
		}
	}
	if visits["root"] != 1 {
		t.Errorf("root visited %d times, want exactly once", visits["root"])
	}
}

// TestWalkGraph_StopAndSkip pins that WalkStop ends the walk and
// WalkSkipChildren prunes a subtree without ending it.
func TestWalkGraph_StopAndSkip(t *testing.T) {
	leafA := &reflection.RunType{ID: "leafA", Kind: reflection.KindString}
	leafB := &reflection.RunType{ID: "leafB", Kind: reflection.KindString}
	skipped := &reflection.RunType{ID: "skipped", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{reflection.NewRef("leafA")}}
	kept := &reflection.RunType{ID: "kept", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{reflection.NewRef("leafB")}}
	root := &reflection.RunType{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{reflection.NewRef("skipped"), reflection.NewRef("kept")}}
	refTable := map[string]*reflection.RunType{"leafA": leafA, "leafB": leafB, "skipped": skipped, "kept": kept}

	var order []string
	reflection.WalkGraph(root, refTable, func(node *reflection.RunType) reflection.WalkAction {
		order = append(order, node.ID)
		if node.ID == "skipped" {
			return reflection.WalkSkipChildren
		}
		return reflection.WalkContinue
	})
	if got := strings.Join(order, ","); got != "root,skipped,kept,leafB" {
		t.Errorf("skip order = %s, want root,skipped,kept,leafB", got)
	}

	order = nil
	reflection.WalkGraph(root, refTable, func(node *reflection.RunType) reflection.WalkAction {
		order = append(order, node.ID)
		if node.ID == "leafA" {
			return reflection.WalkStop
		}
		return reflection.WalkContinue
	})
	if got := strings.Join(order, ","); got != "root,skipped,leafA" {
		t.Errorf("stop order = %s, want root,skipped,leafA", got)
	}
}

// TestWalkGraphResolved_UsesTheResolver pins that a caller holding only a resolver reaches nodes behind refs,
// and that a ref the resolver cannot find is skipped.
func TestWalkGraphResolved_UsesTheResolver(t *testing.T) {
	leaf := &reflection.RunType{ID: "leaf", Kind: reflection.KindString}
	root := &reflection.RunType{ID: "root", Kind: reflection.KindObjectLiteral, Children: []*reflection.RunType{reflection.NewRef("leaf"), reflection.NewRef("missing")}}
	resolve := func(ref *reflection.RunType) *reflection.RunType {
		if ref.ID == "leaf" {
			return leaf
		}
		return nil
	}
	var order []string
	reflection.WalkGraphResolved(root, resolve, func(node *reflection.RunType) reflection.WalkAction {
		order = append(order, node.ID)
		return reflection.WalkContinue
	})
	if got := strings.Join(order, ","); got != "root,leaf" {
		t.Errorf("order = %s, want root,leaf", got)
	}
}

// slotsNoMockFollows: the slots eachMockedSlot skips.
var slotsNoMockFollows = []string{
	"Extends", "ExtendsArguments", "Implements", "Index", "IndexT", "Parameters", "Return", "TypeArguments", "TypeMeta",
}

func TestMockLoopIDs_SkippedSlots(t *testing.T) {
	root := &reflection.RunType{ID: "root"}
	slots := map[string]bool{}
	// Each slot points back at root, so a followed one is on a loop.
	childslots.Fill(reflect.ValueOf(root).Elem(), "", slots, func(path string) *reflection.RunType {
		return &reflection.RunType{ID: path, Child: reflection.NewRef("root")}
	})
	loops := reflection.MockLoopIDs(root, func(*reflection.RunType) *reflection.RunType { return root })
	var skipped []string
	for path := range slots {
		if !loops[path] {
			skipped = append(skipped, path)
		}
	}
	sort.Strings(skipped)
	if !slices.Equal(skipped, slotsNoMockFollows) {
		t.Errorf("slots no mock follows:\n got %v\nwant %v", skipped, slotsNoMockFollows)
	}
}

// WalkSkipBrand visits what a branded type holds, never its brand.
func TestWalkGraph_SkipBrand(t *testing.T) {
	root := &reflection.RunType{ID: "root", Child: &reflection.RunType{ID: "child"}, TypeMeta: []*reflection.RunType{{ID: "brand"}}}
	var visited []string
	reflection.WalkGraph(root, nil, func(node *reflection.RunType) reflection.WalkAction {
		visited = append(visited, node.ID)
		return reflection.WalkSkipBrand
	})
	if got := strings.Join(visited, ","); got != "root,child" || len(root.TypeMeta) != 1 {
		t.Errorf("visited %q and kept %d brands, want root,child and 1", got, len(root.TypeMeta))
	}
}
