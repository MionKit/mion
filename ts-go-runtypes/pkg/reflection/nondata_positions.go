package reflection

import (
	"strconv"
	"strings"
)

// NonDataPosition is one place below a root that `DataOnly<T>` drops or turns into `never`.
type NonDataPosition struct {
	// Path spells the position from the root: `a.b[]`, `c | arm 2`, `m<value>`, `t[1]`, `[tag]` for a symbol key.
	Path string
	// Node is the non-data value, or the member whose key is dropped.
	Node *RunType
	// Class is why the value is not data; NonDataNever for a member typed `never`.
	Class NonData
	// KeyDropped marks a member dropped for its key (a symbol key, `__proto__`, a symbol index), whatever its value.
	KeyDropped bool
	// MorePaths counts the other paths that reach the same type, which is named once.
	MorePaths int
}

// DefaultDataOnlyDepth is DataOnly's recursion budget: a value this many levels below the root is kept as written.
// MaxDataOnlyDepth is the deepest a `dataOnlyDepth` option may ask for. Mirrors `DataOnlyDefaultDepth` / `DataOnlyDepth`
// in packages/run-types/src/runtypes/dataOnly.ts.
const (
	DefaultDataOnlyDepth = 12
	MaxDataOnlyDepth     = 20
)

// NonDataPositions lists every position below root that `DataOnly<T, depth>` (packages/run-types/src/runtypes/dataOnly.ts)
// drops or turns into `never`, as its compile tests pin, and in pastDepth the non-data it keeps because it sits at
// or past depth. A depth below 1 is the default.
// A platform class (`Error`, `Blob`) is non-data per NonDataOf: DataOnly keeps it by shape on purpose, emitters skip it.
// It is never past the depth: DataOnly keeps it at every level (DataOnlyKeeps).
// Every path is checked: a type repeating on its own path is recursion and stops there, a type shared by two
// branches is checked on each. A position reached again names its first path once, MorePaths counting the others.
func NonDataPositions(root *RunType, refTable map[string]*RunType, depth int) (positions, pastDepth []NonDataPosition) {
	if depth < 1 {
		depth = DefaultDataOnlyDepth
	}
	walk := &nonDataWalk{refTable: refTable, depth: depth, onPath: map[string]bool{}, walked: map[walkKey][2]int{}, named: map[string]int{}}
	walk.visitChildren(ResolveRef(root, refTable), "", 0)
	for _, found := range walk.found {
		if found.past {
			pastDepth = append(pastDepth, found.NonDataPosition)
		} else {
			positions = append(positions, found.NonDataPosition)
		}
	}
	return positions, pastDepth
}

type nonDataWalk struct {
	refTable map[string]*RunType
	depth    int
	// onPath holds the type ids on the current path: meeting one again is recursion.
	onPath map[string]bool
	// walked maps a type id met at a level (any level past the depth is one) to the range of hits its walk made.
	walked map[walkKey][2]int
	// named maps a position, as its innermost type id and the path inside it, to its index in found.
	named map[string]int
	found []foundPosition
	// hits holds the found index of every position the walk reached, repeats included.
	hits []int
	// owner is the innermost type id being walked; ownerPath is the path it was entered at.
	owner, ownerPath string
}

// walkKey: a type met again at the same level, or anywhere past the depth, gives the same positions.
type walkKey struct {
	id    string
	level int
}

type foundPosition struct {
	NonDataPosition
	past bool
}

func (walk *nonDataWalk) resolve(node *RunType) *RunType {
	return ResolveRef(node, walk.refTable)
}

// add records a position at the level DataOnly decides it at: kept below the depth, past it otherwise.
func (walk *nonDataWalk) add(position NonDataPosition, level int) {
	past := level >= walk.depth
	if past && DataOnlyKeeps(position.Node) {
		return
	}
	key := walk.owner + "\x00" + strings.TrimPrefix(position.Path, walk.ownerPath) + "\x00" + strconv.FormatBool(past)
	index, ok := walk.named[key]
	if ok {
		walk.found[index].MorePaths++
	} else {
		index = len(walk.found)
		walk.named[key] = index
		walk.found = append(walk.found, foundPosition{NonDataPosition: position, past: past})
	}
	walk.hits = append(walk.hits, index)
}

func (walk *nonDataWalk) report(path string, node *RunType, class NonData, level int) {
	walk.add(NonDataPosition{Path: path, Node: node, Class: class}, level)
}

// visit leaves a `never` value to the member arms: DataOnly drops a `never` member but keeps a `never` item.
func (walk *nonDataWalk) visit(node *RunType, path string, level int) {
	node = walk.resolve(node)
	if node == nil {
		return
	}
	if class := NonDataOf(node, walk.resolve); class != Data {
		if class != NonDataNever {
			walk.report(path, node, class, level)
		}
		return
	}
	walk.visitChildren(node, path, level)
}

// visitChildren: level is steps below the root; a member or tuple slot shares its parent's level, its value one down.
func (walk *nonDataWalk) visitChildren(node *RunType, path string, level int) {
	if node == nil {
		return
	}
	descend, _ := nonDataPositionArm(node.Kind)
	if descend == nil {
		return
	}
	if node.ID == "" {
		descend(walk, node, path, level)
		return
	}
	if walk.onPath[node.ID] {
		return
	}
	key := walkKey{id: node.ID, level: min(level, walk.depth)}
	if hits, done := walk.walked[key]; done {
		for _, index := range walk.hits[hits[0]:hits[1]] {
			walk.found[index].MorePaths++
		}
		return
	}
	owner, ownerPath, start := walk.owner, walk.ownerPath, len(walk.hits)
	walk.onPath[node.ID], walk.owner, walk.ownerPath = true, node.ID, path
	descend(walk, node, path, level)
	delete(walk.onPath, node.ID)
	walk.owner, walk.ownerPath = owner, ownerPath
	walk.walked[key] = [2]int{start, len(walk.hits)}
}

// nonDataPositionArm: nil is a leaf or non-data NonDataOf reports first; TestNonDataPositions_EveryKindHasARow catches ok false.
// Slots follow DataOnly, not EachRefSlot: a parent interface, type argument, parameter or pattern-keyed value is no slot.
func nonDataPositionArm(kind ReflectionKind) (descend func(walk *nonDataWalk, node *RunType, path string, level int), ok bool) {
	switch kind {
	case KindProperty, KindPropertySignature:
		return visitProperty, true
	case KindMethod, KindMethodSignature:
		return visitMethod, true
	case KindIndexSignature:
		return visitIndexSignature, true
	case KindTupleMember, KindRest:
		return visitTupleSlot, true
	case KindClass:
		return visitClass, true
	case KindObjectLiteral:
		return visitMembers, true
	case KindUnion:
		return visitUnionArms, true
	case KindIntersection:
		return visitIntersection, true
	case KindArray:
		return visitArrayItem, true
	case KindTuple:
		return visitTupleSlots, true
	case KindNever, KindAny, KindUnknown, KindVoid, KindObject, KindString, KindNumber, KindBoolean, KindBigInt, KindNull,
		KindUndefined, KindLiteral, KindTemplateLiteral, KindEnum, KindEnumMember, KindTypeParameter, KindInfer:
		return nil, true
	case KindSymbol, KindRegexp, KindPromise, KindFunction, KindCallSignature, KindParameter:
		return nil, true
	}
	return nil, false
}

// visitUnionArms: DataOnly maps each arm at the union's own level.
func visitUnionArms(walk *nonDataWalk, node *RunType, path string, level int) {
	for i, arm := range node.Children {
		walk.visit(arm, path+" | arm "+strconv.Itoa(i+1), level)
	}
}

func visitIntersection(walk *nonDataWalk, node *RunType, path string, level int) {
	for _, part := range node.Children {
		walk.visitChildren(walk.resolve(part), path, level)
	}
}

func visitArrayItem(walk *nonDataWalk, node *RunType, path string, level int) {
	walk.visit(node.Child, path+"[]", level+1)
}

func visitTupleSlots(walk *nonDataWalk, node *RunType, path string, level int) {
	for i, slot := range node.Children {
		walk.visitChildren(walk.resolve(slot), path+"["+strconv.Itoa(i)+"]", level)
	}
}

func visitTupleSlot(walk *nonDataWalk, slot *RunType, path string, level int) {
	walk.visit(slot.Child, path, level+1)
}

// visitClass reads Map / Set items from their type arguments and a user class's members; other built-ins are leaves.
func visitClass(walk *nonDataWalk, node *RunType, path string, level int) {
	switch node.SubKind {
	case SubKindMap:
		walk.visitArguments(node, path, level, "<key>", "<value>")
	case SubKindSet:
		walk.visitArguments(node, path, level, "<item>")
	case SubKindNone:
		visitMembers(walk, node, path, level)
	}
}

func (walk *nonDataWalk) visitArguments(node *RunType, path string, level int, labels ...string) {
	for i, argument := range node.Arguments {
		if argument = walk.resolve(argument); argument != nil && i < len(labels) {
			walk.visit(argument.Child, path+labels[i], level+1)
		}
	}
}

// visitMembers: statics and non-public members are no instance keys; keys drop at the object's level, values one down.
func visitMembers(walk *nonDataWalk, node *RunType, path string, level int) {
	for _, member := range node.Children {
		member = walk.resolve(member)
		if member == nil || member.IsStatic || (member.Visibility != nil && *member.Visibility != VisibilityPublic) {
			continue
		}
		walk.visitChildren(member, path, level)
	}
}

func visitProperty(walk *nonDataWalk, member *RunType, path string, level int) {
	if !walk.keyDropped(member, path, level) {
		walk.visitMemberValue(member.Child, memberPath(path, member.Name), level+1)
	}
}

func visitMethod(walk *nonDataWalk, member *RunType, path string, level int) {
	if !walk.keyDropped(member, path, level) {
		walk.visit(member, memberPath(path, member.Name), level+1)
	}
}

func visitIndexSignature(walk *nonDataWalk, member *RunType, path string, level int) {
	if NonDataOf(walk.resolve(member.Index), walk.resolve) == NonDataSymbol {
		walk.add(NonDataPosition{Path: path + "[key: symbol]", Node: member, Class: NonDataSymbol, KeyDropped: true}, level)
		return
	}
	walk.visitMemberValue(member.Child, path+"[key]", level+1)
}

// keyDropped reports a member DataOnly drops for its key: a symbol key or `__proto__`.
func (walk *nonDataWalk) keyDropped(member *RunType, path string, level int) bool {
	if !IsSymbolKeyedName(member.Name) && !IsUnsafePropertyName(member.Name) {
		return false
	}
	walk.add(NonDataPosition{Path: memberPath(path, member.Name), Node: member, Class: NonDataSymbol, KeyDropped: true}, level)
	return true
}

// visitMemberValue checks a member's value: a `never` value drops the member wherever the object is mapped, its level.
func (walk *nonDataWalk) visitMemberValue(value *RunType, path string, level int) {
	if resolved := walk.resolve(value); resolved != nil && NonDataOf(resolved, walk.resolve) == NonDataNever {
		walk.report(path, resolved, NonDataNever, level-1)
		return
	}
	walk.visit(value, path, level)
}

func memberPath(path, name string) string {
	if IsSymbolKeyedName(name) {
		return path + SymbolKeyLabel(name)
	}
	if path == "" {
		return name
	}
	return path + "." + name
}
