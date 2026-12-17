package reflection

// CheckWalk is the front door of a check visitor: it resolves a ref, answers a nil node, a known node and a
// re-entry, and hands every other node to Visitor. One value per top-level question; not safe for concurrent use.
//
// Visit order: resolve a KindRef → nil gives OnNil → Known → an ID already seen gives OnReentry → Visitor.
// An ID-less node is never guarded. Bind Visitor and Known once, as method values of the walk's state.
type CheckWalk[T any] struct {
	Resolve   func(*RunType) *RunType  // KindRef → node, nil when dangling
	Visitor   func(*RunType) T         // the walk's ...Visitor
	Known     func(*RunType) (T, bool) // optional pre-answer (non-data verdict, memo), asked on every node
	OnNil     T                        // answer for a nil node or a dangling ref
	OnReentry T                        // answer for an ID already seen
	KeepSeen  bool                     // false: seen = the current path; true: every ID visited in this walk
	seen      map[string]struct{}
}

// Visit answers node through the front door, then its Visitor.
func (walk *CheckWalk[T]) Visit(node *RunType) T {
	if node != nil && node.Kind == KindRef {
		node = walk.Resolve(node)
	}
	if node == nil {
		return walk.OnNil
	}
	if walk.Known != nil {
		if answer, known := walk.Known(node); known {
			return answer
		}
	}
	if node.ID != "" {
		if _, seen := walk.seen[node.ID]; seen {
			return walk.OnReentry
		}
		if walk.seen == nil {
			walk.seen = map[string]struct{}{}
		}
		walk.seen[node.ID] = struct{}{}
		if !walk.KeepSeen {
			defer delete(walk.seen, node.ID)
		}
	}
	return walk.Visitor(node)
}
