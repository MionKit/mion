package typefunctions

import (
	"sort"
	"strconv"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/jsquote"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// circular_skeleton.go computes the compile-time "circular skeleton" baked into an armed
// (`{rejectCircularRefs: true}`) guarded factory: the pruned graph of a type's cycle-capable positions,
// the access paths leading from one circular node to the next. At runtime the built-in pure fn
// `findCycle(value, skeleton)` walks ONLY those edges, with its own descent stack, and needs no RunType
// data. Only cycle-capable positions become nodes; the acyclic intermediates collapse into path segments, except a large
// one that repeats: its edges would be listed again per path to it, so it is an untracked node of its own.
//
// Runtime shape (see packages/run-types/src/runtypes/circular-pure-fns.ts):
//
//	{c: [1|0, …], e: [[{p:[seg,…], t:idx}, …], …]}
//
// Node 0 is always the guarded root. c[i] flags a TRACKED node (a circular type
// whose values ride the descent stack); the root is tracked iff it is itself
// circular. e[i] lists the outgoing circular edges from node i — each an access
// path `p` (segment list) to another node `t`. Segment encodings:
//
//	["k", name]  value[name] (property or fixed tuple index; name string|number)
//	["a"]        iterate array elements
//	["s"]        iterate Set elements
//	["mk"|"mv"]  iterate Map keys / values
//	["i"]        iterate own-enumerable values (index signature)

// circSeg is one navigation step in a circular edge's access path.
type circSeg struct {
	kind    string // "k" | "a" | "s" | "mk" | "mv" | "i"
	keyName string // for "k": the property / tuple-index name
	keyNum  bool   // for "k": whether keyName is a numeric index (tuple slot)
}

// circEdge is one outgoing circular edge: the access path from a node's value to the next node, and its index.
type circEdge struct {
	path []circSeg
	to   int
}

// CircularSkeleton is the baked cycle-capable graph of a guarded root type.
type CircularSkeleton struct {
	tracked []bool       // tracked[i] — node i rides the descent stack (node 0 = root)
	edges   [][]circEdge // edges[i] — outgoing circular edges from node i
}

// BuildCircularSkeleton returns the cycle-edge graph for root, or nil if acyclic (armed factory then emits no guard).
func BuildCircularSkeleton(root *reflection.RunType, refTable map[string]*reflection.RunType) *CircularSkeleton {
	return buildCircularSkeleton(root, refTable, false, false)
}

func buildCircularSkeleton(root *reflection.RunType, refTable map[string]*reflection.RunType, wireMode, compactWireMode bool) *CircularSkeleton {
	if root == nil {
		return nil
	}
	circularIDs := reachableCircularIDs(root, refTable)
	if len(circularIDs) == 0 {
		return nil
	}

	builder := &circSkeletonBuilder{refTable: refTable, circular: circularIDs, wireMode: wireMode, compactWireMode: compactWireMode}
	skeleton := builder.build(root, nil)
	if shared := builder.repeats.Repeated; len(shared) > 0 {
		skeleton = builder.build(root, shared)
	}
	return skeleton
}

func (builder *circSkeletonBuilder) build(root *reflection.RunType, shared map[string]bool) *CircularSkeleton {
	builder.index = map[string]int{}
	builder.repeats = reflection.NewRepeatTracker(shared)
	// Sorted for deterministic indices; node 0 is always root.
	builder.index[root.ID] = 0
	others := make([]string, 0, len(builder.circular)+len(shared))
	for _, ids := range []map[string]bool{builder.circular, shared} {
		for id := range ids {
			if id != root.ID {
				others = append(others, id)
			}
		}
	}
	sort.Strings(others)
	nodeIDs := append([]string{root.ID}, others...)
	for pos, id := range nodeIDs {
		builder.index[id] = pos
	}

	skeleton := &CircularSkeleton{
		tracked: make([]bool, len(nodeIDs)),
		edges:   make([][]circEdge, len(nodeIDs)),
	}
	for pos, id := range nodeIDs {
		node := root
		if id != root.ID {
			node = builder.refTable[id]
		}
		skeleton.tracked[pos] = node != nil && node.IsCircular
		skeleton.edges[pos] = builder.computeEdges(node)
	}
	return skeleton
}

type circSkeletonBuilder struct {
	refTable        map[string]*reflection.RunType
	index           map[string]int
	repeats         *reflection.RepeatTracker
	circular        map[string]bool
	reaches         map[string]bool
	wireMode        bool
	compactWireMode bool
}

// computeEdges lists the start node's children itself, so the start node is never on the guarded path.
func (builder *circSkeletonBuilder) computeEdges(node *reflection.RunType) []circEdge {
	walk := &edgeWalk{builder: builder}
	walk.check = reflection.CheckWalk[struct{}]{Resolve: builder.resolve, Visitor: walk.expand, Known: walk.stops}
	if node = builder.resolve(node); node != nil {
		walk.expand(node)
	}
	return walk.edges
}

// edgeWalk collects one skeleton node's edges; path leads from it to the node being visited.
type edgeWalk struct {
	builder *circSkeletonBuilder
	edges   []circEdge
	path    []circSeg
	check   reflection.CheckWalk[struct{}]
}

func (walk *edgeWalk) expand(node *reflection.RunType) struct{} {
	mark := walk.builder.repeats.Open()
	walk.builder.childPositionVisitor(node, walk.child)
	walk.builder.repeats.Close(node.ID, mark)
	return struct{}{}
}

// stops at a node of the skeleton (it owns its own edges) and at a type that reaches none.
func (walk *edgeWalk) stops(node *reflection.RunType) (struct{}, bool) {
	if walk.builder.circular[node.ID] || walk.builder.repeats.MustRefer(node.ID) {
		walk.builder.repeats.Open()
		walk.edges = append(walk.edges, circEdge{path: walk.path, to: walk.builder.index[node.ID]})
		return struct{}{}, true
	}
	return struct{}{}, !walk.builder.leadsToCircular(node)
}

func (walk *edgeWalk) child(segs []circSeg, childType *reflection.RunType) {
	outer := walk.path
	if len(segs) > 0 {
		walk.path = append(append([]circSeg(nil), outer...), segs...)
	}
	walk.check.Visit(childType)
	walk.path = outer
}

// childPositionVisitor yields navigable children; empty segs mean a transparent step on the same value.
//
//mion:visitor TestCircularSkeleton_EveryKindHasARow
func (builder *circSkeletonBuilder) childPositionVisitor(node *reflection.RunType, visit func(segs []circSeg, childType *reflection.RunType)) {
	switch node.Kind {
	case reflection.KindObject, reflection.KindObjectLiteral, reflection.KindIntersection:
		builder.eachObjectMember(node, visit)
		return
	case reflection.KindClass:
		switch node.SubKind {
		case reflection.SubKindMap:
			key, value := builder.mapElementTypes(node)
			if builder.wireMode {
				visit([]circSeg{{kind: "a"}, {kind: "k", keyName: "0", keyNum: true}}, key)
				visit([]circSeg{{kind: "a"}, {kind: "k", keyName: "1", keyNum: true}}, value)
			} else {
				visit([]circSeg{{kind: "mk"}}, key)
				visit([]circSeg{{kind: "mv"}}, value)
			}
		case reflection.SubKindSet:
			if builder.wireMode {
				visit([]circSeg{{kind: "a"}}, builder.setElementType(node))
			} else {
				visit([]circSeg{{kind: "s"}}, builder.setElementType(node))
			}
		case reflection.SubKindNone:
			// A user-defined class validates structurally, so walk it like an object.
			builder.eachObjectMember(node, visit)
		default:
			// Date / Temporal / RegExp and other atomic builtins have no walkable children.
		}
		return
	case reflection.KindArray:
		visit([]circSeg{{kind: "a"}}, node.Child)
		return
	case reflection.KindTuple:
		afterRest := false
		for i, child := range node.Children {
			resolved := builder.resolve(child)
			if resolved != nil && isRestTupleMember(resolved) {
				if builder.wireMode {
					visit([]circSeg{{kind: "k", keyName: strconv.Itoa(i), keyNum: true}, {kind: "a"}}, child)
				}
				visit([]circSeg{{kind: "a"}}, child)
				afterRest = true
				continue
			}
			if afterRest {
				// A member after a middle rest has no fixed index in the value: any index can hold it.
				visit([]circSeg{{kind: "a"}}, child)
				continue
			}
			visit([]circSeg{{kind: "k", keyName: strconv.Itoa(i), keyNum: true}}, child)
		}
		return
	case reflection.KindUnion:
		for _, arm := range node.Children {
			visit(nil, arm) // transparent — try each arm on the same value
			if builder.wireMode {
				// A paired union member carries its payload at index 1 (`[index, payload]`).
				visit([]circSeg{{kind: "k", keyName: "1", keyNum: true}}, arm)
			}
		}
		return
	case reflection.KindProperty, reflection.KindPropertySignature, reflection.KindParameter,
		reflection.KindTupleMember, reflection.KindRest:
		visit(nil, node.Child) // wrapper — unwrap, no segment
		return
	case reflection.KindNever, reflection.KindAny, reflection.KindUnknown, reflection.KindVoid, reflection.KindString,
		reflection.KindNumber, reflection.KindBoolean, reflection.KindSymbol, reflection.KindBigInt,
		reflection.KindNull, reflection.KindUndefined, reflection.KindRegexp, reflection.KindLiteral,
		reflection.KindTemplateLiteral, reflection.KindMethod, reflection.KindFunction, reflection.KindPromise,
		reflection.KindTypeParameter, reflection.KindEnum, reflection.KindEnumMember, reflection.KindIndexSignature,
		reflection.KindMethodSignature, reflection.KindInfer, reflection.KindCallSignature:
		return
	}
	panic("unreachable")
}

//mion:kind-subset
func (builder *circSkeletonBuilder) eachObjectMember(node *reflection.RunType, visit func(segs []circSeg, childType *reflection.RunType)) {
	for _, raw := range node.Children {
		// Resolve KindRef member slots first, or every property looks nameless and is skipped.
		member := builder.resolve(raw)
		if member == nil {
			continue
		}
		switch member.Kind {
		case reflection.KindMethod, reflection.KindMethodSignature:
			continue
		case reflection.KindIndexSignature:
			visit([]circSeg{{kind: "i"}}, member.Child)
			continue
		}
		if member.NotSupported || member.Name == "" || member.Child == nil {
			continue
		}
		if builder.compactWireMode {
			// Compact wire objects are positional arrays; ["a"] covers standalone and merged unions without slot indices.
			visit([]circSeg{{kind: "a"}}, member.Child)
		}
		visit([]circSeg{{kind: "k", keyName: member.Name}}, member.Child)
	}
}

// resolve dereferences a KindRef slot to its real node via the ref table.
func (builder *circSkeletonBuilder) resolve(node *reflection.RunType) *reflection.RunType {
	if node == nil {
		return nil
	}
	if node.Kind == reflection.KindRef {
		return builder.refTable[node.ID]
	}
	return node
}

// leadsToCircular reports whether node's ref closure contains a circular node: the prune that keeps the
// skeleton to the edges that can reach a cycle.
func (builder *circSkeletonBuilder) leadsToCircular(node *reflection.RunType) bool {
	if builder.reaches == nil {
		builder.reaches = map[string]bool{}
	}
	if cached, ok := builder.reaches[node.ID]; ok {
		return cached
	}
	// Reserve to break the recursion on the (cyclic) type graph.
	builder.reaches[node.ID] = false
	found := false
	node.EachRefSlot(func(slot *reflection.RunType) {
		if found {
			return
		}
		resolved := builder.resolve(slot)
		if resolved == nil {
			return
		}
		if builder.circular[resolved.ID] || builder.leadsToCircular(resolved) {
			found = true
		}
	})
	builder.reaches[node.ID] = found
	return found
}

// reachableCircularIDs collects every node id flagged IsCircular in root's ref closure, memo-free: one
// pass over small graphs.
func reachableCircularIDs(root *reflection.RunType, refTable map[string]*reflection.RunType) map[string]bool {
	circular := map[string]bool{}
	visited := map[string]bool{}
	resolve := func(node *reflection.RunType) *reflection.RunType {
		if node == nil {
			return nil
		}
		if node.Kind == reflection.KindRef {
			return refTable[node.ID]
		}
		return node
	}
	queue := []*reflection.RunType{root}
	for len(queue) > 0 {
		node := resolve(queue[len(queue)-1])
		queue = queue[:len(queue)-1]
		if node == nil || visited[node.ID] {
			continue
		}
		visited[node.ID] = true
		if node.IsCircular {
			circular[node.ID] = true
		}
		node.EachRefSlot(func(slot *reflection.RunType) { queue = append(queue, slot) })
	}
	return circular
}

// mapElementTypes returns a Map class's key and value element types, the `.child` of its two type
// arguments. Those arrive as KindRef slots pointing at KindParameter wrappers (runtype/serialize.go
// newNativeParameter), so each is resolved before its Child is read: an unresolved ref has no Child, the
// Map would contribute no edge, and a cycle through it would be invisible to the guard.
func (builder *circSkeletonBuilder) mapElementTypes(node *reflection.RunType) (key, value *reflection.RunType) {
	if len(node.Arguments) > 0 {
		if wrapper := builder.resolve(node.Arguments[0]); wrapper != nil {
			key = wrapper.Child
		}
	}
	if len(node.Arguments) > 1 {
		if wrapper := builder.resolve(node.Arguments[1]); wrapper != nil {
			value = wrapper.Child
		}
	}
	return key, value
}

// setElementType returns a Set class's element type, the `.child` of its first type argument, resolved
// like mapElementTypes.
func (builder *circSkeletonBuilder) setElementType(node *reflection.RunType) *reflection.RunType {
	if len(node.Arguments) > 0 {
		if wrapper := builder.resolve(node.Arguments[0]); wrapper != nil {
			return wrapper.Child
		}
	}
	return nil
}

// JSLiteral renders the skeleton as the compact JS object literal baked into the armed factory closure
// and passed to findCycle.
func (skeleton *CircularSkeleton) JSLiteral() string {
	var out strings.Builder
	out.WriteString("{c:[")
	for i, tracked := range skeleton.tracked {
		if i > 0 {
			out.WriteString(",")
		}
		if tracked {
			out.WriteString("1")
		} else {
			out.WriteString("0")
		}
	}
	out.WriteString("],e:[")
	for i, edges := range skeleton.edges {
		if i > 0 {
			out.WriteString(",")
		}
		out.WriteString("[")
		for j, edge := range edges {
			if j > 0 {
				out.WriteString(",")
			}
			out.WriteString("{p:[")
			for k, seg := range edge.path {
				if k > 0 {
					out.WriteString(",")
				}
				out.WriteString(seg.jsLiteral())
			}
			out.WriteString("],t:")
			out.WriteString(strconv.Itoa(edge.to))
			out.WriteString("}")
		}
		out.WriteString("]")
	}
	out.WriteString("]}")
	return out.String()
}

// jsLiteral renders one path segment as its JS array literal: ['k','next'], ['k',0] for a tuple index,
// ['a'] for array elements.
func (seg circSeg) jsLiteral() string {
	kind := jsquote.Single(seg.kind)
	if seg.kind != "k" {
		return "[" + kind + "]"
	}
	if seg.keyNum {
		return "[" + kind + "," + seg.keyName + "]"
	}
	return "[" + kind + "," + jsquote.Single(seg.keyName) + "]"
}
