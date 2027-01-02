package reflection

import (
	"strconv"
	"strings"
)

// NonDataPosition is one place below a root that `DataOnly<T>` drops or turns into `never`, or a `never` it keeps.
type NonDataPosition struct {
	// Path spells the position from the root: `a.b[]`, `c | arm 2`, `m<value>`, `t[1]`, `[tag]` for a symbol key.
	Path string
	// Node is the non-data value, or the member whose key is dropped.
	Node *RunType
	// Class is why the value is not data.
	Class NonData
	// KeyDropped marks a member dropped for its key (a symbol key, `__proto__`, a symbol index), whatever its value.
	KeyDropped bool
	// MorePaths counts the other paths that reach the same type, which is named once.
	MorePaths int
}

// A value DefaultDataOnlyDepth levels down is kept as written; MaxDataOnlyDepth caps the `dataOnlyDepth` option.
// Mirrors `DataOnlyDefaultDepth` / `DataOnlyDepth` in packages/run-types/src/runtypes/dataOnly.ts.
const (
	DefaultDataOnlyDepth = 12
	MaxDataOnlyDepth     = 20
)

// NonDataPositions lists what `DataOnly<T, depth>` (packages/run-types/src/runtypes/dataOnly.ts, as its compile tests
// pin) drops or turns into `never`, and in pastDepth the non-data it keeps at or past depth.
// A platform class (`Error`, `Blob`) is non-data per NonDataOf: DataOnly keeps it by shape on purpose, emitters skip it.
// A type repeating on its own path stops there; a shared type is checked per branch, repeats counted in MorePaths.
// impossible lists the required members typed `never`, at any depth: no value has the object they sit in.
// noValue is NoValueIDs: the `never` of a dead union arm is left out when another arm can have a value.
func NonDataPositions(root *RunType, refTable map[string]*RunType, depth int, noValue func() map[string]bool) (positions, pastDepth, impossible []NonDataPosition) {
	if depth < 1 {
		depth = DefaultDataOnlyDepth
	}
	walk := &nonDataWalk{refTable: refTable, noValue: noValue, depth: depth, onPath: map[string]bool{}, walked: map[walkKey][2]int{}, named: map[string]int{}}
	walk.visitChildren(ResolveRef(root, refTable), "", 0)
	for _, found := range walk.found {
		switch {
		case found.Class == NonDataNever:
			impossible = append(impossible, found.NonDataPosition)
		case found.past:
			pastDepth = append(pastDepth, found.NonDataPosition)
		default:
			positions = append(positions, found.NonDataPosition)
		}
	}
	return positions, pastDepth, impossible
}

type nonDataWalk struct {
	refTable map[string]*RunType
	depth    int
	noValue  func() map[string]bool
	// inDeadArm: in a dead union arm beside a live one, whose `never` needs no message.
	inDeadArm bool
	// neverOnly: under a pattern or `contains` rule, which DataOnly does not read.
	neverOnly bool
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
	id        string
	level     int
	inDeadArm bool
	neverOnly bool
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
	if walk.neverOnly || past && DataOnlyKeeps(position.Node) {
		return
	}
	walk.record(foundPosition{NonDataPosition: position, past: past})
}

func (walk *nonDataWalk) record(found foundPosition) {
	key := walk.owner + "\x00" + strings.TrimPrefix(found.Path, walk.ownerPath) + "\x00" + strconv.FormatBool(found.past)
	index, ok := walk.named[key]
	if ok {
		walk.found[index].MorePaths++
	} else {
		index = len(walk.found)
		walk.named[key] = index
		walk.found = append(walk.found, found)
	}
	walk.hits = append(walk.hits, index)
}

func (walk *nonDataWalk) report(path string, node *RunType, class NonData, level int) {
	walk.add(NonDataPosition{Path: path, Node: node, Class: class}, level)
}

// visit leaves a `never` to its property: a `never` slot or item has its own message in each family.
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
	if node.ID == "" {
		walk.nonDataPositionVisitor(node, path, level)
		return
	}
	if walk.onPath[node.ID] {
		return
	}
	key := walkKey{id: node.ID, level: min(level, walk.depth), inDeadArm: walk.inDeadArm, neverOnly: walk.neverOnly}
	if hits, done := walk.walked[key]; done {
		for _, index := range walk.hits[hits[0]:hits[1]] {
			walk.found[index].MorePaths++
		}
		return
	}
	owner, ownerPath, start := walk.owner, walk.ownerPath, len(walk.hits)
	walk.onPath[node.ID], walk.owner, walk.ownerPath = true, node.ID, path
	walk.nonDataPositionVisitor(node, path, level)
	walk.visitRules(node, path, level)
	delete(walk.onPath, node.ID)
	walk.owner, walk.ownerPath = owner, ownerPath
	walk.walked[key] = [2]int{start, len(walk.hits)}
}

func (walk *nonDataWalk) visitRules(node *RunType, path string, level int) {
	was := walk.neverOnly
	walk.neverOnly = true
	for _, rule := range node.PatternProps {
		walk.visit(rule.Value, path+"[/"+rule.Source+"/]", level+1)
	}
	for _, rule := range node.Contains {
		walk.visit(rule.Child, path+"[contains]", level+1)
	}
	walk.neverOnly = was
}

// nonDataPositionVisitor: a leaf, or a non-data value NonDataOf reports first, has no slot to visit.
// Slots follow DataOnly, not EachRefSlot: a parent interface, type argument, parameter or pattern-keyed value is no slot.
//
//mion:visitor TestNonDataPositions_EveryKindHasARow
func (walk *nonDataWalk) nonDataPositionVisitor(node *RunType, path string, level int) {
	switch node.Kind {
	case KindProperty, KindPropertySignature:
		visitProperty(walk, node, path, level)
		return
	case KindMethod, KindMethodSignature:
		visitMethod(walk, node, path, level)
		return
	case KindIndexSignature:
		visitIndexSignature(walk, node, path, level)
		return
	case KindTupleMember, KindRest:
		walk.visit(node.Child, path, level+1)
		return
	case KindClass:
		visitClass(walk, node, path, level)
		return
	case KindObjectLiteral:
		visitMembers(walk, node, path, level)
		return
	case KindUnion:
		visitUnionArms(walk, node, path, level)
		return
	case KindIntersection:
		visitIntersection(walk, node, path, level)
		return
	case KindArray:
		walk.visit(node.Child, path+"[]", level+1)
		return
	case KindTuple:
		visitTupleSlots(walk, node, path, level)
		return
	// KindRef is unreachable today: every caller resolves first.
	case KindNever, KindAny, KindUnknown, KindVoid, KindObject, KindString, KindNumber, KindBoolean, KindBigInt, KindNull,
		KindUndefined, KindLiteral, KindTemplateLiteral, KindEnum, KindEnumMember, KindTypeParameter, KindInfer,
		KindSymbol, KindRegexp, KindPromise, KindFunction, KindCallSignature, KindParameter, KindRef:
		return
	}
	panic("unreachable")
}

// visitUnionArms: DataOnly maps each arm at the union's own level.
func visitUnionArms(walk *nonDataWalk, node *RunType, path string, level int) {
	wasInDeadArm := walk.inDeadArm
	for i, arm := range node.Children {
		walk.inDeadArm = wasInDeadArm || walk.noValue()[arm.ID] && !walk.noValue()[node.ID]
		walk.visit(arm, path+" | arm "+strconv.Itoa(i+1), level)
	}
	walk.inDeadArm = wasInDeadArm
}

func visitIntersection(walk *nonDataWalk, node *RunType, path string, level int) {
	for _, part := range node.Children {
		walk.visitChildren(walk.resolve(part), path, level)
	}
}

func visitTupleSlots(walk *nonDataWalk, node *RunType, path string, level int) {
	for i, slot := range node.Children {
		walk.visitChildren(walk.resolve(slot), path+"["+strconv.Itoa(i)+"]", level)
	}
}

// visitClass reads Map / Set items from their type arguments and a user class's members; other built-ins are leaves.
func visitClass(walk *nonDataWalk, node *RunType, path string, level int) {
	switch node.SubKind {
	case SubKindMap:
		walk.visitArguments(node, path, level, "<key>", "<value>")
	case SubKindSet:
		walk.visitArguments(node, path, level, "<item>")
	case SubKindNone:
		// Its serializer decides the data; without one the build stops with data-object-joined-with-builtin.
		if ExtendedBuiltin(node, walk.resolve) == "" {
			visitMembers(walk, node, path, level)
		}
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
// A private `never` still leaves the class with no value.
func visitMembers(walk *nonDataWalk, node *RunType, path string, level int) {
	for _, member := range node.Children {
		member = walk.resolve(member)
		if member == nil || member.IsStatic {
			continue
		}
		if member.Visibility != nil && *member.Visibility != VisibilityPublic {
			walk.reportNever(member, path)
			continue
		}
		walk.visitChildren(member, path, level)
	}
}

func visitProperty(walk *nonDataWalk, member *RunType, path string, level int) {
	if !walk.keyDropped(member, path, level) {
		walk.reportNever(member, path)
		walk.visit(member.Child, MemberPath(path, member.Name), level+1)
	}
}

func (walk *nonDataWalk) reportNever(member *RunType, path string) {
	if !walk.inDeadArm && IsNeverMember(member, walk.resolve) {
		walk.record(foundPosition{NonDataPosition: NonDataPosition{Path: MemberPath(path, member.Name), Node: member, Class: NonDataNever}})
	}
}

func visitMethod(walk *nonDataWalk, member *RunType, path string, level int) {
	if !walk.keyDropped(member, path, level) {
		walk.visit(member, MemberPath(path, member.Name), level+1)
	}
}

func visitIndexSignature(walk *nonDataWalk, member *RunType, path string, level int) {
	if NonDataOf(walk.resolve(member.Index), walk.resolve) == NonDataSymbol {
		walk.add(NonDataPosition{Path: path + "[key: symbol]", Node: member, Class: NonDataSymbol, KeyDropped: true}, level)
		return
	}
	walk.visit(member.Child, path+"[key]", level+1)
}

// keyDropped reports a member DataOnly drops for its key: a symbol key or `__proto__`.
func (walk *nonDataWalk) keyDropped(member *RunType, path string, level int) bool {
	if !IsSymbolKeyedName(member.Name) && !IsUnsafePropertyName(member.Name) {
		return false
	}
	walk.add(NonDataPosition{Path: MemberPath(path, member.Name), Node: member, Class: NonDataSymbol, KeyDropped: true}, level)
	return true
}

// MemberPath adds a member to a path in a message: `a.b`, or `a[tag]` for a symbol key.
func MemberPath(path, name string) string {
	if IsSymbolKeyedName(name) {
		return path + SymbolKeyLabel(name)
	}
	if path == "" {
		return name
	}
	return path + "." + name
}
