package reflection

import "strconv"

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

// dataOnlyDepth is DataOnly's recursion budget: a value this many levels below the root is kept as written.
const dataOnlyDepth = 8

// NonDataPositions lists every position below root that `DataOnly<T>` (packages/run-types/src/runtypes/dataOnly.ts)
// drops or turns into `never`, as its compile tests pin.
// A platform class (`Error`, `Blob`) is non-data per NonDataOf: DataOnly keeps it by shape on purpose, emitters skip it.
// A type reached twice is reported once, at the shallowest path the walk meets first; MorePaths counts the rest.
func NonDataPositions(root *RunType, refTable map[string]*RunType) []NonDataPosition {
	walk := &nonDataWalk{refTable: refTable, visited: map[string]int{}, spans: map[string][2]int{}}
	walk.visitChildren(walk.resolve(root), "", 0)
	return walk.found
}

type nonDataWalk struct {
	refTable map[string]*RunType
	// visited holds the shallowest level each type id was walked at; a deeper visit finds nothing new.
	visited map[string]int
	// spans holds the found range each finished type id produced, for MorePaths on a repeat.
	spans map[string][2]int
	found []NonDataPosition
}

func (walk *nonDataWalk) resolve(node *RunType) *RunType {
	return ResolveRef(node, walk.refTable)
}

func (walk *nonDataWalk) report(path string, node *RunType, class NonData) {
	walk.found = append(walk.found, NonDataPosition{Path: path, Node: node, Class: class})
}

// visit leaves a `never` value to the member arms: DataOnly drops a `never` member but keeps a `never` item.
func (walk *nonDataWalk) visit(node *RunType, path string, level int) {
	node = walk.resolve(node)
	if node == nil || level >= dataOnlyDepth {
		return
	}
	if class := NonDataOf(node, walk.resolve); class != Data {
		if class != NonDataNever {
			walk.report(path, node, class)
		}
		return
	}
	walk.visitChildren(node, path, level)
}

// visitChildren: level is steps below the root; a member or tuple slot shares its parent's level, its value one down.
func (walk *nonDataWalk) visitChildren(node *RunType, path string, level int) {
	if node == nil || level >= dataOnlyDepth {
		return
	}
	if node.ID != "" {
		if seen, ok := walk.visited[node.ID]; ok && seen <= level {
			if span, done := walk.spans[node.ID]; done {
				for i := span[0]; i < span[1]; i++ {
					walk.found[i].MorePaths++
				}
			}
			return
		}
		walk.visited[node.ID] = level
	}
	start := len(walk.found)
	if descend, _ := nonDataPositionArm(node.Kind); descend != nil {
		descend(walk, node, path, level)
	}
	if node.ID != "" {
		walk.spans[node.ID] = [2]int{start, len(walk.found)}
	}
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
	if !walk.keyDropped(member, path) {
		walk.visitMemberValue(member.Child, memberPath(path, member.Name), level+1)
	}
}

func visitMethod(walk *nonDataWalk, member *RunType, path string, level int) {
	if !walk.keyDropped(member, path) {
		walk.visit(member, memberPath(path, member.Name), level+1)
	}
}

func visitIndexSignature(walk *nonDataWalk, member *RunType, path string, level int) {
	if NonDataOf(walk.resolve(member.Index), walk.resolve) == NonDataSymbol {
		walk.found = append(walk.found, NonDataPosition{Path: path + "[key: symbol]", Node: member, Class: NonDataSymbol, KeyDropped: true})
		return
	}
	walk.visitMemberValue(member.Child, path+"[key]", level+1)
}

// keyDropped reports a member DataOnly drops for its key: a symbol key or `__proto__`.
func (walk *nonDataWalk) keyDropped(member *RunType, path string) bool {
	if !IsSymbolKeyedName(member.Name) && !IsUnsafePropertyName(member.Name) {
		return false
	}
	walk.found = append(walk.found, NonDataPosition{Path: memberPath(path, member.Name), Node: member, Class: NonDataSymbol, KeyDropped: true})
	return true
}

// visitMemberValue checks a member's value: a `never` value drops the member at any depth the object is mapped at.
func (walk *nonDataWalk) visitMemberValue(value *RunType, path string, level int) {
	if resolved := walk.resolve(value); resolved != nil && NonDataOf(resolved, walk.resolve) == NonDataNever {
		walk.report(path, resolved, NonDataNever)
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
