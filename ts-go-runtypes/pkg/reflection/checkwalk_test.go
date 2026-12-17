package reflection

import "testing"

// countWalk answers true when every child answers true, and counts each node it is handed.
type countWalk struct {
	refs   map[string]*RunType
	visits map[string]int
	known  map[string]bool
	check  CheckWalk[bool]
}

func newCountWalk(refs map[string]*RunType, keepSeen bool) *countWalk {
	walk := &countWalk{refs: refs, visits: map[string]int{}, known: map[string]bool{}}
	walk.check = CheckWalk[bool]{
		Resolve: walk.resolve, Visitor: walk.visitor, Known: walk.lookup,
		OnNil: false, OnReentry: true, KeepSeen: keepSeen,
	}
	return walk
}

func (walk *countWalk) resolve(ref *RunType) *RunType { return walk.refs[ref.ID] }

func (walk *countWalk) lookup(node *RunType) (bool, bool) {
	answer, known := walk.known[node.Name]
	return answer, known
}

func (walk *countWalk) visitor(node *RunType) bool {
	walk.visits[node.Name]++
	for _, child := range node.Children {
		if !walk.check.Visit(child) {
			return false
		}
	}
	return true
}

func ref(id string) *RunType { return &RunType{ID: id, Kind: KindRef} }

func TestCheckWalk_ResolvesARefBeforeTheVisitor(t *testing.T) {
	leaf := &RunType{ID: "a", Name: "a", Kind: KindString}
	walk := newCountWalk(map[string]*RunType{"a": leaf}, false)
	if !walk.check.Visit(ref("a")) || walk.visits["a"] != 1 {
		t.Errorf("ref not resolved before the visitor: visits %v", walk.visits)
	}
}

func TestCheckWalk_NilAndDanglingRefAnswerOnNil(t *testing.T) {
	walk := newCountWalk(map[string]*RunType{}, false)
	if walk.check.Visit(nil) || walk.check.Visit(ref("gone")) {
		t.Error("nil or dangling ref did not answer OnNil (false)")
	}
	if len(walk.visits) != 0 {
		t.Errorf("visitor ran on nil: %v", walk.visits)
	}
}

func TestCheckWalk_KnownAnswersBeforeGuardAndVisitor(t *testing.T) {
	leaf := &RunType{ID: "a", Name: "a", Kind: KindString}
	walk := newCountWalk(nil, true)
	walk.known["a"] = false
	if walk.check.Visit(leaf) || walk.visits["a"] != 0 {
		t.Errorf("Known did not answer first: visits %v", walk.visits)
	}
	if _, marked := walk.check.seen["a"]; marked {
		t.Error("Known answer marked the node seen")
	}
}

func TestCheckWalk_KnownRunsOnAnIDLessNode(t *testing.T) {
	walk := newCountWalk(nil, false)
	walk.known["anon"] = false
	if walk.check.Visit(&RunType{Name: "anon", Kind: KindString}) || walk.visits["anon"] != 0 {
		t.Errorf("Known skipped an ID-less node: visits %v", walk.visits)
	}
}

func TestCheckWalk_CycleAnswersOnReentry(t *testing.T) {
	cycle := &RunType{ID: "t", Name: "t", Kind: KindArray}
	cycle.Children = []*RunType{ref("t")}
	walk := newCountWalk(map[string]*RunType{"t": cycle}, false)
	if !walk.check.Visit(cycle) || walk.visits["t"] != 1 {
		t.Errorf("cycle not answered OnReentry: visits %v", walk.visits)
	}
}

func TestCheckWalk_RepeatedSiblingsPathVersusEverSeen(t *testing.T) {
	leaf := &RunType{ID: "a", Name: "a", Kind: KindString}
	pair := &RunType{ID: "p", Name: "p", Kind: KindTuple, Children: []*RunType{ref("a"), ref("a")}}
	refs := map[string]*RunType{"a": leaf}
	path := newCountWalk(refs, false)
	path.check.Visit(pair)
	if path.visits["a"] != 2 {
		t.Errorf("KeepSeen false: a visited %d times, want 2", path.visits["a"])
	}
	ever := newCountWalk(refs, true)
	ever.check.Visit(pair)
	if ever.visits["a"] != 1 {
		t.Errorf("KeepSeen true: a visited %d times, want 1", ever.visits["a"])
	}
}

func TestCheckWalk_ReentryKeepsTheAncestorMark(t *testing.T) {
	// t → [t, t]: the inner re-entries must not unmark t while t is still on the path.
	cycle := &RunType{ID: "t", Name: "t", Kind: KindTuple}
	cycle.Children = []*RunType{ref("t"), ref("t")}
	walk := newCountWalk(map[string]*RunType{"t": cycle}, false)
	walk.check.Visit(cycle)
	if walk.visits["t"] != 1 {
		t.Errorf("t visited %d times, want 1: a re-entry dropped the ancestor's mark", walk.visits["t"])
	}
	if len(walk.check.seen) != 0 {
		t.Errorf("path marks left after the walk: %v", walk.check.seen)
	}
}

func TestCheckWalk_IDLessNodeVisitedEveryTime(t *testing.T) {
	anon := &RunType{Name: "anon", Kind: KindString}
	pair := &RunType{ID: "p", Name: "p", Kind: KindTuple, Children: []*RunType{anon, anon}}
	walk := newCountWalk(nil, true)
	walk.check.Visit(pair)
	if walk.visits["anon"] != 2 {
		t.Errorf("ID-less node visited %d times, want 2", walk.visits["anon"])
	}
}
