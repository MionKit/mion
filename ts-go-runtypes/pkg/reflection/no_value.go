package reflection

import "slices"

// NoValueIDs lists the nodes no value can exist for, like `{a: never}`.
// Anything that can be empty (`never[]`) counts as having one, and so does a type held only by its own loop.
// ValueNonData asks another question: it reads `{a: never}` as data. What it reads as non-data, `never` aside, is left
// out, so it never stops a value: `{a: string; b: [symbol, never]}` has some.
func NoValueIDs(nodes map[string]*RunType) map[string]bool {
	return NoValueUnderRules(nodes, func(*RunType) bool { return false }, func(*RunType, func(*RunType) bool) bool { return false })
}

// NoValueUnderRules adds the nodes that refuses names; it asks hasNone about the types a node is made of.
// A node that isFree names counts as having a value.
func NoValueUnderRules(nodes map[string]*RunType, isFree func(node *RunType) bool, refuses func(node *RunType, hasNone func(*RunType) bool) bool) map[string]bool {
	walk := &noValueWalk{nodes: nodes, isFree: isFree, refuses: refuses, known: map[string]bool{}}
	// Not a CheckWalk: that reads a loop as an answer, which may turn once the rest of the type is read.
	for grown := true; grown; {
		grown = false
		for id, node := range nodes {
			if node != nil && !walk.known[id] && walk.answer(node) {
				walk.known[id] = true
				grown = true
			}
		}
	}
	return walk.known
}

type noValueWalk struct {
	nodes   map[string]*RunType
	isFree  func(node *RunType) bool
	refuses func(node *RunType, hasNone func(*RunType) bool) bool
	known   map[string]bool
}

func (walk *noValueWalk) answer(node *RunType) bool {
	return (walk.isFree == nil || !walk.isFree(node)) && (walk.noValueVisitor(node) || walk.refuses(node, walk.hasNone)) && !MockLeavesOut(node, walk.resolve)
}

func (walk *noValueWalk) resolve(ref *RunType) *RunType { return ResolveRef(ref, walk.nodes) }

func (walk *noValueWalk) hasNone(node *RunType) bool {
	if node == nil {
		return false
	}
	if node.Kind == KindRef {
		return walk.known[node.ID]
	}
	return walk.answer(node)
}

// noValueVisitor: TestNoValue_EveryKindHasARow runs every kind through it.
//
//mion:visitor TestNoValue_EveryKindHasARow
func (walk *noValueWalk) noValueVisitor(node *RunType) bool {
	switch node.Kind {
	case KindNever:
		return true
	case KindUnion:
		return slices.ContainsFunc(node.Children, walk.hasNone) && !slices.ContainsFunc(node.Children, func(arm *RunType) bool {
			return !walk.hasNone(arm) && !MockLeavesOut(walk.resolve(arm), walk.resolve)
		})
	case KindTuple, KindObjectLiteral:
		return slices.ContainsFunc(node.Children, walk.blocks)
	case KindClass:
		return node.SubKind == SubKindNone && slices.ContainsFunc(node.Children, walk.blocks)
	// The rest hold a value whatever they are made of; a member or slot is read by its owner's arm.
	case KindAny, KindUnknown, KindVoid, KindObject, KindString, KindNumber, KindBoolean, KindSymbol, KindBigInt,
		KindNull, KindUndefined, KindRegexp, KindLiteral, KindTemplateLiteral, KindProperty, KindMethod, KindFunction,
		KindParameter, KindPromise, KindTypeParameter, KindEnum, KindIntersection, KindArray, KindTupleMember,
		KindEnumMember, KindRest, KindIndexSignature, KindPropertySignature, KindMethodSignature, KindInfer,
		KindCallSignature, KindRef:
		return false
	}
	panic("unreachable")
}

// blocks reports a member or slot that must be there and has no value. A member dropped for its key never blocks.
//
//mion:kind-subset
func (walk *noValueWalk) blocks(member *RunType) bool {
	member = ResolveRef(member, walk.nodes)
	if member == nil || member.Optional || member.IsStatic {
		return false
	}
	switch member.Kind {
	case KindProperty, KindPropertySignature:
		return !IsSymbolKeyedName(member.Name) && !IsUnsafePropertyName(member.Name) && walk.hasNone(member.Child)
	case KindTupleMember:
		return !slices.Contains(member.Flags, "rest") && !slices.Contains(member.Flags, "variadic") && walk.hasNone(member.Child)
	default:
		return false
	}
}

// IsNeverMember reports a required member typed `never`, the one that leaves its object with no value.
// A member dropped for its key never does.
func IsNeverMember(member *RunType, resolve func(*RunType) *RunType) bool {
	if member == nil || member.Optional || member.IsStatic || IsSymbolKeyedName(member.Name) || IsUnsafePropertyName(member.Name) ||
		(member.Kind != KindProperty && member.Kind != KindPropertySignature) {
		return false
	}
	value := member.Child
	if resolve != nil {
		value = resolve(value)
	}
	return NonDataOf(value, resolve) == NonDataNever
}
